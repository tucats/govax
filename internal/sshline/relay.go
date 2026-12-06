package sshline

import (
	"errors"
	"os"
	"os/exec"
	"time"

	"github.com/tucats/govax/internal/hostpty"
)

// A host program at the line (docs/planning/PHASE-147 - SSH.md, Decision
// 10): EDIT's editor, for a user logged in over SSH.
//
// The program runs on a pseudo-terminal of the host's (internal/hostpty),
// the size of the client's window, with the client's TERM. While it runs,
// the line relays: the keys the client types go to the program as they
// came, not to the Terminal; what the program writes goes to the client;
// a window change resizes the pseudo-terminal. When the program ends, the
// keys go back to the Terminal. If the line hangs up meanwhile (the
// connection lost, or the session ended), the program's process group
// gets SIGHUP, and SIGKILL after hangUpGrace, as a terminal's hang-up
// would have it.

// hangUpGrace is how long a program has after SIGHUP to end before
// SIGKILL.
const hangUpGrace = 2 * time.Second

// ErrNoTerminal is RunHostProgram's error at a line where no host program
// can run: the client asked for no terminal (ssh -T), or the host has no
// pseudo-terminals.
var ErrNoTerminal = errors.New("the line has no terminal for a host program")

// errRelayBusy is RunHostProgram's error while another program runs at
// the line.
var errRelayBusy = errors.New("a host program is already running at the line")

// CanRunHostProgram reports whether a host program can run at the line:
// the client asked for a terminal, and the host has pseudo-terminals.
func (l *Line) CanRunHostProgram() bool { return l.pty && hostpty.Supported }

// RunHostProgram runs cmd at the line (see above), and returns when it
// has ended, with cmd.Wait's error. cmd's standard input, output, and
// error are the pseudo-terminal's, whatever it had. Any goroutine may
// call it; while it runs, the Terminal gets no keys.
func (l *Line) RunHostProgram(cmd *exec.Cmd) error {
	if !l.CanRunHostProgram() {
		return ErrNoTerminal
	}

	if l.hung.Load() {
		return os.ErrClosed
	}

	l.mu.Lock()
	columns, rows, term, busy := l.columns, l.rows, l.termType, l.relay != nil
	l.mu.Unlock()

	if busy {
		return errRelayBusy
	}

	if columns <= 0 || rows <= 0 {
		columns, rows = 80, 24
	}

	if term != "" {
		if cmd.Env == nil {
			cmd.Env = os.Environ()
		}

		cmd.Env = append(cmd.Env, "TERM="+term)
	}

	p, err := hostpty.Start(cmd, columns, rows)
	if err != nil {
		return err
	}

	// A window change since the size was read is the program's too.
	l.mu.Lock()
	l.relay = p

	if l.columns > 0 && l.rows > 0 && (l.columns != columns || l.rows != rows) {
		_ = p.SetSize(l.columns, l.rows)
	}

	l.mu.Unlock()

	// What the program writes goes to the client, until the master ends.
	copied := make(chan struct{})

	go func() {
		defer close(copied)

		buf := make([]byte, 4096)

		for {
			n, err := p.Master.Read(buf)
			if n > 0 {
				_, _ = l.Write(buf[:n])
			}

			if err != nil {
				return
			}
		}
	}()

	// A hang-up ends the program.
	done := make(chan struct{})

	go func() {
		select {
		case <-l.hungUp:
			p.HangUp(hangUpGrace, done)
		case <-done:
		}
	}()

	err = p.Wait()
	close(done)

	l.mu.Lock()
	l.relay = nil
	l.mu.Unlock()

	// The master ends when nothing holds the slave open; a program left
	// running in the background by the one that ended may, so the master
	// is closed after a moment regardless.
	select {
	case <-copied:
	case <-time.After(100 * time.Millisecond):
	}

	_ = p.Close()
	<-copied

	return err
}
