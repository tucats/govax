package termscript

import (
	"os/exec"
	"sync"
	"time"

	"github.com/tucats/govax/internal/hostpty"
)

// HostTerminal is a Terminal over a host program on a pseudo-terminal of
// the host's (internal/hostpty): `govax script --command`'s, which can
// script simh's VAX, or any other program, with the same notation,
// capture, and screen as govax's own lines (the phase doc's Decision 12).
//
// A pseudo-terminal can't tell when the program wants keys, so
// WaitingForInput is always false, and KnowsInput says so: a script
// waits for text, for the screen, or for quiet (WAIT QUIET) instead of
// WAIT INPUT.
type HostTerminal struct {
	pty *hostpty.PTY

	mu      sync.Mutex
	out     []byte
	changed chan struct{} // closed, and replaced, at each change
	ended   bool          // the program has ended and its output is all read
	exitErr error         // the program's end, cmd.Wait's error

	done chan struct{} // closed when ended is set
}

// hangUpGrace is how long a hung-up program has to end before it is
// killed.
const hangUpGrace = 5 * time.Second

// StartHost starts cmd on a new pseudo-terminal of columns by rows, and
// returns the Terminal over it. It fails with hostpty.ErrUnsupported on a
// host with no pseudo-terminals govax can open.
func StartHost(cmd *exec.Cmd, columns, rows int) (*HostTerminal, error) {
	p, err := hostpty.Start(cmd, columns, rows)
	if err != nil {
		return nil, err
	}

	t := &HostTerminal{pty: p, changed: make(chan struct{}), done: make(chan struct{})}

	go t.read()

	return t, nil
}

// read takes the program's output until the pseudo-terminal's master
// reports its end (EOF, or EIO once the program has closed the slave),
// then waits for the program and marks the session ended.
func (t *HostTerminal) read() {
	buf := make([]byte, 4096)

	for {
		n, err := t.pty.Master.Read(buf)
		if n > 0 {
			t.mu.Lock()
			t.out = append(t.out, buf[:n]...)
			t.signal()
			t.mu.Unlock()
		}

		if err != nil {
			break
		}
	}

	exitErr := t.pty.Wait()

	t.mu.Lock()
	t.ended = true
	t.exitErr = exitErr
	t.signal()
	t.mu.Unlock()

	close(t.done)
}

// signal wakes whoever waits on Changed; t.mu is held.
func (t *HostTerminal) signal() {
	close(t.changed)
	t.changed = make(chan struct{})
}

// Feed types keys at the program.
func (t *HostTerminal) Feed(keys []byte) {
	_, _ = t.pty.Master.Write(keys)
}

// Output is everything the program has written so far. The slice is the
// terminal's own, capped at its length: later output is appended beyond
// it, never over it.
func (t *HostTerminal) Output() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.out[:len(t.out):len(t.out)]
}

// Changed returns a channel closed at the next change.
func (t *HostTerminal) Changed() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.changed
}

// WaitingForInput is always false: a pseudo-terminal can't tell.
func (t *HostTerminal) WaitingForInput() bool { return false }

// KnowsInput reports that WaitingForInput can't be known here, so WAIT
// INPUT fails at once rather than at its timeout.
func (t *HostTerminal) KnowsInput() bool { return false }

// Ended reports that the program has ended.
func (t *HostTerminal) Ended() bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.ended
}

// HangUp hangs up the pseudo-terminal: the program's process group gets
// SIGHUP, and SIGKILL if it hasn't ended within hangUpGrace.
func (t *HostTerminal) HangUp() {
	if t.Ended() {
		return
	}

	t.pty.HangUp(hangUpGrace, t.done)
}

// Resize sets the pseudo-terminal's window size (a script's SET SIZE):
// the program is sent SIGWINCH, as at a terminal window's resize.
func (t *HostTerminal) Resize(columns, rows int) error {
	return t.pty.SetSize(columns, rows)
}

// Done returns a channel closed when the program has ended.
func (t *HostTerminal) Done() <-chan struct{} { return t.done }

// Close waits for the program to end and closes the pseudo-terminal. It
// returns the program's end, as exec.Cmd's Wait reports it.
func (t *HostTerminal) Close() error {
	<-t.done

	_ = t.pty.Close()

	t.mu.Lock()
	defer t.mu.Unlock()

	return t.exitErr
}
