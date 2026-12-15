package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/term"
)

// hostKeyLine is the terminal govax was started at as a driven line
// (corevms.KeyLine): the single-user console's (drivenconsole.go,
// docs/planning/PHASE-152 - one footing.md) and a multiuser system's
// console session's (docs/planning/PHASE-145 - the system loop.md,
// Decision 4). govax's own terminal driver edits and echoes it (Phase
// 143), so the terminal is raw for the whole session, on every host, and
// every key, Ctrl/C and Ctrl/Y among them, goes as it is to the driver.
// What the driver sends goes straight to the host's standard output.
//
// A pump goroutine reads the keys and pushes them to the driver (the
// keys function SetKeys gives); when the input ends, the line hangs up.
type hostKeyLine struct {
	in       io.Reader
	out      io.Writer
	outFd    int
	termType string

	// mu guards keys, hangUp, held, and ended: the driver's functions,
	// the keys that came before them, and whether the input has ended.
	mu     sync.Mutex
	keys   func([]byte)
	hangUp func()
	held   []byte
	ended  bool

	// wake is the System's wake-up (SetWakeUp); hung, that the line has
	// been hung up, after which output is thrown away.
	wake atomic.Pointer[func()]
	hung atomic.Bool

	// released, when set, is told of each Release, with the column the
	// session left the cursor at: the console's dialog
	// (consolelogin.go), which takes the line back. Set before the line
	// is first used.
	released func(column int)
}

// newHostKeyLine returns the host terminal as a driven line whose keys
// are read from in and whose output goes to out; outFd is out's file
// descriptor, for the window's size, or -1. Its pump starts at once.
func newHostKeyLine(in io.Reader, out io.Writer, outFd int) *hostKeyLine {
	l := &hostKeyLine{in: in, out: out, outFd: outFd, termType: os.Getenv("TERM")}

	go l.pump()

	return l
}

// pump reads the keys until the input ends, pushing each run of them to
// the driver.
func (l *hostKeyLine) pump() {
	buf := make([]byte, 4096)

	for {
		n, err := l.in.Read(buf)
		if n > 0 {
			l.deliver(bytes.Clone(buf[:n]))
		}

		if err != nil {
			l.end()

			return
		}
	}
}

// deliver gives keys to the driver, or holds them until it has a keys
// function.
func (l *hostKeyLine) deliver(keys []byte) {
	l.mu.Lock()

	push := l.keys
	if push == nil {
		l.held = append(l.held, keys...)
	}

	l.mu.Unlock()

	if push != nil {
		push(keys)
	}

	l.wakeUp()
}

// end is the end of the input: the line hangs up, and the driver is told.
// Once only.
func (l *hostKeyLine) end() {
	l.mu.Lock()
	if l.ended { // a signal's end (drivenConsole.terminate), then the pump's
		l.mu.Unlock()

		return
	}

	l.ended = true
	hangUp := l.hangUp
	l.mu.Unlock()

	if hangUp != nil {
		hangUp()
	}

	l.wakeUp()
}

// SetKeys gives the line its Terminal's key and hang-up handlers
// (corevms.KeyLine), with the keys that came before, and the hang-up if
// the input has already ended.
func (l *hostKeyLine) SetKeys(keys func([]byte), hangUp func()) {
	l.mu.Lock()
	l.keys, l.hangUp = keys, hangUp
	held, ended := l.held, l.ended
	l.held = nil
	l.mu.Unlock()

	if len(held) > 0 && keys != nil {
		keys(held)
	}

	if ended && hangUp != nil {
		hangUp()
	}
}

// Release is the line given back when the console's session ends, in a
// system whose console is a terminal like the others
// (corevms.ReturnableLine; docs/planning/PHASE-185 - console logins.md,
// D.3): the session's driver takes no more keys, which the line holds,
// its type-ahead goes before them, and the console's dialog is told.
func (l *hostKeyLine) Release(finish func() (typeAhead []byte, column int)) {
	l.Detach()

	typeAhead, column := finish()
	l.Unread(typeAhead)

	if l.released != nil {
		l.released(column)
	}
}

// Detach takes the line's keys and hang-up away from whoever had them:
// keys are held until the next SetKeys, and an end of the input is kept
// for it (consoledialog.Line).
func (l *hostKeyLine) Detach() {
	l.mu.Lock()
	l.keys, l.hangUp = nil, nil
	l.mu.Unlock()
}

// Unread puts keys back on the line, before any it holds, for the next
// SetKeys; while something has the keys, they go to it at once
// (consoledialog.Line).
func (l *hostKeyLine) Unread(keys []byte) {
	if len(keys) == 0 {
		return
	}

	l.mu.Lock()

	push := l.keys
	if push == nil {
		l.held = append(slices.Clone(keys), l.held...)
	}

	l.mu.Unlock()

	if push != nil {
		push(keys)
	}
}

// Read is the end of the input: a driven terminal's keys come through
// SetKeys's function, and nothing reads the line itself.
func (l *hostKeyLine) Read([]byte) (int, error) { return 0, io.EOF }

// Write sends p to the host's standard output, until the line hangs up.
func (l *hostKeyLine) Write(p []byte) (int, error) {
	if l.hung.Load() {
		return len(p), nil
	}

	return l.out.Write(p)
}

// Size is the host terminal window's width and height, or 0, 0 when the
// output isn't a terminal.
func (l *hostKeyLine) Size() (columns, rows int) {
	if l.outFd < 0 {
		return 0, 0
	}

	w, h, err := term.GetSize(l.outFd)
	if err != nil {
		return 0, 0
	}

	return w, h
}

// Type is the host's TERM, or "".
func (l *hostKeyLine) Type() string { return l.termType }

// HangUp drops the line (the session that wrote it is over): output is
// thrown away from now on, and the Terminal is told, as when the input
// ends.
func (l *hostKeyLine) HangUp() {
	if l.hung.Swap(true) {
		return
	}

	l.mu.Lock()
	hangUp := l.hangUp
	l.mu.Unlock()

	if hangUp != nil {
		hangUp()
	}
}

// awaitHangUp waits until the line has hung up (the console session's
// deletion hangs it up once what it was sent has gone out), or for
// limit at most.
func (l *hostKeyLine) awaitHangUp(limit time.Duration) {
	deadline := time.Now().Add(limit)

	for !l.hung.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
}

// SetWakeUp gives the line the System's wake-up, called after keys come
// and when the input ends.
func (l *hostKeyLine) SetWakeUp(wake func()) {
	if wake == nil {
		l.wake.Store(nil)

		return
	}

	l.wake.Store(&wake)
}

// wakeUp calls the wake-up, if there is one.
func (l *hostKeyLine) wakeUp() {
	if wake := l.wake.Load(); wake != nil {
		(*wake)()
	}
}

// hostKeyTerminal is the host terminal on fd set up as a driven console: raw for the whole session (vmsTerminalMode, then
// rawTerminal's mode with output processing off, since govax's driver
// sends each line's return; the Windows console is raw already), read
// through a terminalInput that can stop for
// a host program. It returns the line; lend, Console.LendTerminal's, which
// gives a host program (EDIT, SPAWN/HOST) the terminal in the host's
// ordinary mode and takes it back raw; and restore, which puts the
// terminal back as govax found it. ok is false, with nothing changed,
// when fd isn't a terminal.
func hostKeyTerminal(fd int) (line *hostKeyLine, lend func(*exec.Cmd) error, restore func(), ok bool) {
	restoreMode, hostMode, ok := vmsTerminalMode(fd)
	if !ok {
		return nil, nil, func() {}, false
	}

	makeRaw, restoreRaw := rawTerminal(fd)

	// Raw, with no output processing: govax's driver sends each line's
	// return itself.
	enterRaw := func() error {
		if err := makeRaw(); err != nil {
			return err
		}

		noOutputProcessing(fd)

		return nil
	}

	if err := enterRaw(); err != nil {
		restoreMode()

		return nil, nil, func() {}, false
	}

	restore = func() {
		_ = restoreRaw()
		restoreMode()
	}

	keys := newTerminalInput(fd)
	line = newHostKeyLine(keys, os.Stdout, int(os.Stdout.Fd()))

	lend = func(cmd *exec.Cmd) error {
		if cmd.Stdin == nil {
			cmd.Stdin = os.Stdin
		}

		if cmd.Stdout == nil {
			cmd.Stdout = os.Stdout
		}

		if cmd.Stderr == nil {
			cmd.Stderr = os.Stderr
		}

		keys.pause()
		defer keys.resume()

		_ = restoreRaw()
		back := hostMode()

		defer func() {
			back()
			_ = enterRaw()
		}()

		return cmd.Run()
	}

	return line, lend, restore, true
}
