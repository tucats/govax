//go:build darwin || linux

package main

import (
	"errors"
	"io"
	"sync"

	"golang.org/x/sys/unix"
)

// vmsTerminalMode gives the host terminal on fd VMS's control keys for
// the time it is in its ordinary ("cooked") mode: for a one-shot command
// whose output isn't the terminal (cookedVMSMode), and beneath the raw
// mode of a driven console (hostKeyTerminal), so that the host's keys
// come back only for a host program it lends the terminal to. The
// terminal driver still edits lines, echoes, and turns keys into signals,
// but with VMS's keys:
//
//   - CTRL/C is the interrupt character (SIGINT), as before.
//   - CTRL/Y is the quit character (SIGQUIT), which govax takes as VMS's
//     CTRL/Y: it interrupts the program running (attention.go).
//   - CTRL/Z is the end-of-file character. Typed at the start of a line, a
//     read returns nothing, which attentionStdin turns into VMS's CTRL/Z.
//   - Nothing suspends govax: the host's suspend (CTRL/Z) and delayed
//     suspend (CTRL/Y, on macOS) characters are off.
//   - Control characters aren't echoed as ^X: govax echoes VMS's
//     *Interrupt* and *Exit* itself.
//
// It returns a func that puts the terminal back as it was (safe to call
// more than once), and false, with nothing changed, if fd isn't a
// terminal. hostMode gives a host program the terminal as govax found it,
// with the host's keys, until the func it returns puts govax's back.
func vmsTerminalMode(fd int) (restore func(), hostMode func() (back func()), ok bool) {
	unchanged := func() (back func()) { return func() {} }

	saved, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return func() {}, unchanged, false
	}

	t := *saved
	t.Cc[unix.VINTR] = charCtrlC
	t.Cc[unix.VQUIT] = charCtrlY
	t.Cc[unix.VEOF] = charCtrlZ
	t.Cc[unix.VSUSP] = posixVDisable
	disableDelayedSuspend(&t)

	t.Lflag |= unix.ISIG
	t.Lflag &^= unix.ECHOCTL

	if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &t); err != nil {
		return func() {}, unchanged, false
	}

	var once sync.Once

	restore = func() {
		once.Do(func() { _ = unix.IoctlSetTermios(fd, ioctlSetTermios, saved) })
	}

	hostMode = func() (back func()) {
		_ = unix.IoctlSetTermios(fd, ioctlSetTermios, saved)

		return func() { _ = unix.IoctlSetTermios(fd, ioctlSetTermios, &t) }
	}

	return restore, hostMode, true
}

// terminalInput reads the terminal for a pump (hostKeyLine's, or
// attentionStdin's), in a way that can
// stop so that a host program gets the keys. A plain read would not do: the pump
// is nearly always waiting in one, and that read would take a key from the
// program as readily as any other reader on the terminal, and only a key typed
// could end it. So terminalInput waits with select(2), which takes nothing, and
// reads only what select said is there.
type terminalInput struct {
	fd int

	// mu is held for each read, and paused is changed under it, so that when
	// pause has returned no read is going on and none will start. resumed is
	// closed by resume, for a Read waiting at pause's request.
	mu      sync.Mutex
	paused  bool
	resumed chan struct{}
}

// newTerminalInput returns a reader of the terminal on fd.
func newTerminalInput(fd int) *terminalInput { return &terminalInput{fd: fd} }

// Read returns what the terminal has as soon as it has any. It behaves as the
// file's read does, but that it doesn't read while paused.
func (t *terminalInput) Read(p []byte) (int, error) {
	for {
		// select may see a key that the program it was paused for is about
		// to read, and may see it before a pause: ready is asked again below.
		if _, err := t.ready(nil); err != nil {
			return 0, err
		}

		n, read, err := t.readIfAllowed(p)
		if read {
			return n, err
		}
	}
}

// readIfAllowed reads, if the terminal isn't lent and still has something; read
// says whether it did. While the terminal is lent it waits for its return.
func (t *terminalInput) readIfAllowed(p []byte) (n int, read bool, err error) {
	t.mu.Lock()

	if t.paused {
		resumed := t.resumed
		t.mu.Unlock()
		<-resumed

		return 0, false, nil
	}

	defer t.mu.Unlock()

	// Nothing else reads now, so what is still there will be there for the read.
	ready, err := t.ready(&unix.Timeval{})
	if err != nil {
		return 0, true, err
	}

	if !ready {
		return 0, false, nil
	}

	for {
		n, err := unix.Read(t.fd, p)

		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case err != nil:
			return 0, true, err
		case n == 0:
			return 0, true, io.EOF
		}

		return n, true, nil
	}
}

// ready waits for the terminal to have something to read, as long as timeout
// says (nil is for as long as it takes), and says whether it has.
func (t *terminalInput) ready(timeout *unix.Timeval) (bool, error) {
	for {
		var fds unix.FdSet

		fds.Set(t.fd)

		n, err := unix.Select(t.fd+1, &fds, nil, nil, timeout)
		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil {
			return false, err
		}

		return n > 0, nil
	}
}

// pause stops the reads. When it returns, the terminal's keys are left for a
// host program.
func (t *terminalInput) pause() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.paused = true
	t.resumed = make(chan struct{})
}

// resume starts the reads again.
func (t *terminalInput) resume() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.paused {
		t.paused = false

		close(t.resumed)
	}
}

// terminalEcho is DCL's Interpreter.TerminalEcho for the terminal on fd:
// it turns the terminal driver's echo off (or on), keeping the Return's
// echo so the next output starts on a line of its own, and returns what
// puts the terminal back as it was. A terminal it can't change is left
// alone.
func terminalEcho(fd int) func(on bool) (restore func()) {
	return func(on bool) (restore func()) {
		saved, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
		if err != nil {
			return func() {}
		}

		t := *saved
		if on {
			t.Lflag |= unix.ECHO
		} else {
			t.Lflag &^= unix.ECHO
			t.Lflag |= unix.ECHONL
		}

		if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &t); err != nil {
			return func() {}
		}

		return func() { _ = unix.IoctlSetTermios(fd, ioctlSetTermios, saved) }
	}
}

// rawTerminal is a driven console's raw mode on the terminal at fd:
// makeRaw switches it, keeping what it was, and restore puts that back.
// It is cfmakeraw(3)'s mode but for output processing, which
// noOutputProcessing turns off as a step of its own (hostKeyTerminal).
func rawTerminal(fd int) (makeRaw, restore func() error) {
	var (
		mu    sync.Mutex
		saved *unix.Termios
	)

	makeRaw = func() error {
		mu.Lock()
		defer mu.Unlock()

		t, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
		if err != nil {
			return err
		}

		old := *t

		t.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
		t.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
		t.Cflag &^= unix.CSIZE | unix.PARENB
		t.Cflag |= unix.CS8
		t.Cc[unix.VMIN] = 1
		t.Cc[unix.VTIME] = 0

		if err := unix.IoctlSetTermios(fd, ioctlSetTermios, t); err != nil {
			return err
		}

		saved = &old

		return nil
	}

	restore = func() error {
		mu.Lock()
		defer mu.Unlock()

		if saved == nil {
			return nil
		}

		err := unix.IoctlSetTermios(fd, ioctlSetTermios, saved)
		if err == nil {
			saved = nil
		}

		return err
	}

	return makeRaw, restore
}

// cookedVMSMode is the terminal on fd for a one-shot command whose output
// isn't the terminal (main.go): its ordinary mode, with VMS's control
// keys (vmsTerminalMode).
func cookedVMSMode(fd int) (restore func(), hostMode func() (back func()), ok bool) {
	return vmsTerminalMode(fd)
}

// noOutputProcessing turns the terminal's output processing off, after
// rawTerminal's makeRaw: a multiuser system's console is written by
// govax's terminal driver, which sends each line's carriage return
// itself, so the host's turning a newline into a return and a newline
// would double the returns (hostKeyTerminal).
func noOutputProcessing(fd int) {
	t, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
	if err != nil {
		return
	}

	t.Oflag &^= unix.OPOST
	_ = unix.IoctlSetTermios(fd, ioctlSetTermios, t)
}

// foregroundTerminal reports whether govax is in the foreground at the
// terminal on fd: the terminal's foreground process group is govax's
// own. A process started in the background ("govax ... &", which
// macOS's nohup leaves at the terminal) isn't, and would be stopped
// (SIGTTIN, SIGTTOU) the moment it read the terminal or made it raw
// (docs/planning/PHASE-185 - console logins.md, D.10).
func foregroundTerminal(fd int) bool {
	group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)

	return err == nil && group == unix.Getpgrp()
}
