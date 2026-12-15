package sshline

import (
	"bytes"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tucats/govax/internal/hostpty"
)

// Line is an SSH session as a terminal line: the keys typed at the client
// come in, and what is written goes out to it. It has the methods of
// internal/corevms's KeyLine (a Line whose keys are pushed to the terminal
// driver), so a Terminal made on it is driven by govax's own driver,
// which echoes and edits.
//
// Three goroutines use a Line: the connection's, which reads the
// channel's data and pushes the keys (pump) and serves the channel's
// requests; the terminal driver's drain, which writes; and the machine's,
// which hangs it up and asks its size. Everything they share is under mu
// or atomic.
type Line struct {
	username, address string

	ch   ssh.Channel
	conn io.Closer

	// pty is whether the client asked for a terminal (pty-req). A session
	// without one is a script's: its LF ends a line, as the driver's CR does.
	pty bool

	// pushing is held while keys go to the driver, so the keys SetKeys
	// hands over (those that came before it) reach the driver before any
	// the pump delivers afterwards.
	pushing sync.Mutex

	mu       sync.Mutex
	columns  int
	rows     int
	termType string

	// keys and hangUp are the driver's functions (SetKeys); held, the keys
	// that came before them; ended, that the connection has gone.
	keys   func([]byte)
	hangUp func()
	held   []byte
	ended  bool

	// lastCR is the no-pty translation's state: the last key was a CR, so a
	// LF just after it belongs to it. The pump's alone.
	lastCR bool

	// wake is the System's wake-up (SetWakeUp).
	wake atomic.Pointer[func()]

	// resized is set by a window-change, until the machine takes it
	// (TakeResize).
	resized atomic.Bool

	// hung is set once the line has hung up, from either end. Output is
	// thrown away from then on. hungUp is closed then too, for a host
	// program's relay (relay.go).
	hung   atomic.Bool
	hungUp chan struct{}

	// relay is the host program running at the line (RunHostProgram), nil
	// when none is: while one runs, the keys are its. Under mu.
	relay *hostpty.PTY

	// status is the exit status the client is sent when govax hangs the
	// line up: 0 for a logout, 1 for a refused login.
	status atomic.Uint32

	closeOnce sync.Once
}

// newLine returns the Line of a session on ch, for username from address,
// with the terminal the client asked for (none if pty is false).
func newLine(username, address string, ch ssh.Channel, conn io.Closer, pty bool, termType string, columns, rows int) *Line {
	return &Line{
		username: username, address: address, ch: ch, conn: conn,
		pty: pty, termType: termType, columns: columns, rows: rows,
		hungUp: make(chan struct{}),
	}
}

// Username is the account the client authenticated as, uppercased.
func (l *Line) Username() string { return l.username }

// Address is the client's address, without its port.
func (l *Line) Address() string { return l.address }

// Echo reports whether the terminal echoes what is typed: a session with
// a pty does, and a script's session (ssh -T) doesn't.
func (l *Line) Echo() bool { return l.pty }

// Read is the end of the input: a driven terminal's keys come through
// SetKeys's function, and nothing reads the line itself.
func (l *Line) Read([]byte) (int, error) { return 0, io.EOF }

// Write sends p to the client, until the line hangs up. A write that
// fails (the connection has gone) is a hang-up, which the connection's
// goroutine also sees.
func (l *Line) Write(p []byte) (int, error) {
	if l.hung.Load() {
		return len(p), nil
	}

	// What is written to a dropped line is lost.
	_, _ = l.ch.Write(p)

	return len(p), nil
}

// Size is the client's window: its width and height, or 0, 0 when it
// gave none.
func (l *Line) Size() (columns, rows int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.columns, l.rows
}

// resize is a window-change: the client's window is now columns by rows.
func (l *Line) resize(columns, rows int) {
	l.mu.Lock()
	l.columns, l.rows = columns, rows

	// A host program running at the line learns of it by SIGWINCH. Its
	// terminal has the size before Size reports it.
	if l.relay != nil {
		_ = l.relay.SetSize(columns, rows)
	}

	l.mu.Unlock()

	l.resized.Store(true)
	l.wakeUp()
}

// TakeResize reports whether the window has changed size since the last
// call: the machine gives the terminal its new size when it does.
func (l *Line) TakeResize() bool { return l.resized.Swap(false) }

// Type is the client's TERM ("xterm-256color"), or "".
func (l *Line) Type() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.termType
}

// SetWakeUp gives the line the System's wake-up, called after keys come,
// when the window changes, and when the connection goes.
func (l *Line) SetWakeUp(wake func()) {
	if wake == nil {
		l.wake.Store(nil)

		return
	}

	l.wake.Store(&wake)
}

func (l *Line) wakeUp() {
	if wake := l.wake.Load(); wake != nil {
		(*wake)()
	}
}

// SetKeys gives the line its Terminal's key and hang-up handlers, with
// the keys that came before, and the hang-up if the connection has gone.
func (l *Line) SetKeys(keys func([]byte), hangUp func()) {
	l.pushing.Lock()
	l.mu.Lock()
	l.keys, l.hangUp = keys, hangUp
	held, ended := l.held, l.ended
	l.held = nil
	l.mu.Unlock()

	if len(held) > 0 && keys != nil {
		keys(held)
	}

	l.pushing.Unlock()

	if ended && hangUp != nil {
		hangUp()
	}
}

// deliver gives keys to the driver, or holds them until it has a keys
// function; while a host program runs at the line, it types them at the
// program instead, as they came. The pump's.
func (l *Line) deliver(keys []byte) {
	l.mu.Lock()
	relay := l.relay
	l.mu.Unlock()

	if relay != nil {
		// A program that has ended, or doesn't read, loses them.
		_, _ = relay.Master.Write(keys)

		return
	}

	if !l.pty {
		keys = l.translate(keys)
		if len(keys) == 0 {
			return
		}
	}

	l.pushing.Lock()
	l.mu.Lock()

	push := l.keys
	if push == nil {
		l.held = append(l.held, keys...)
	}

	l.mu.Unlock()

	if push != nil {
		push(keys)
	}

	l.pushing.Unlock()

	l.wakeUp()
}

// translate is a script's keys as a terminal's: each LF, or CR LF, is one
// CR, the key that ends a line at a VMS terminal.
func (l *Line) translate(keys []byte) []byte {
	out := make([]byte, 0, len(keys))

	for _, k := range keys {
		switch {
		case k == '\n' && l.lastCR:
			// The LF of a CR LF: the CR has ended the line.
		case k == '\n':
			out = append(out, '\r')
		default:
			out = append(out, k)
		}

		l.lastCR = k == '\r'
	}

	return out
}

// pump reads the keys from the channel until the client sends no more,
// pushing each run of them to the driver. The end of the client's input
// (EOF) is not a hang-up: a script's session sends it after its last line,
// and the commands typed before it still run. The connection's end is
// (lost).
func (l *Line) pump() {
	buf := make([]byte, 4096)

	for {
		n, err := l.ch.Read(buf)
		if n > 0 {
			l.deliver(bytes.Clone(buf[:n]))
		}

		if err != nil {
			return
		}
	}
}

// lost is the connection's end, seen by the connection's goroutine: the
// line hangs up, and the driver is told.
func (l *Line) lost() {
	l.mu.Lock()
	l.ended = true
	hangUp := l.hangUp
	l.mu.Unlock()

	// govax's own hang-up came first: the driver has been told.
	if l.hung.Swap(true) {
		return
	}

	close(l.hungUp)

	l.close()

	if hangUp != nil {
		hangUp()
	}

	l.wakeUp()
}

// HangUp drops the line from govax's end (the session on it is over, or
// its login was refused): the client is sent the exit status, the channel
// and the connection close, and the driver is told.
func (l *Line) HangUp() {
	if l.hung.Swap(true) {
		return
	}

	close(l.hungUp)

	l.close()

	l.mu.Lock()
	hangUp := l.hangUp
	l.mu.Unlock()

	if hangUp != nil {
		hangUp()
	}

	l.wakeUp()
}

// HungUp reports whether the line has hung up, from either end.
func (l *Line) HungUp() bool { return l.hung.Load() }

// closeGrace is how long the client has, once the channel is closed, to
// close the connection itself before the line does.
const closeGrace = 2 * time.Second

// close sends the exit status and closes the channel and, once, the
// connection. The client closes the connection when it sees the channel
// close, as it would from any SSH server; the line closes it only if the
// client hasn't after closeGrace. (OpenSSH reports a connection the
// server closes first as "closed by remote host".)
//
// Nothing here waits on the client. HangUp is called on the machine's
// goroutine, and a client that has stopped reading its socket would
// hold each write to it until the network gave up, the whole system with
// it (the security review of docs/planning/PHASE-184 - web terminal
// milestone.md). So the farewell is written on a goroutine of its own,
// and the connection is closed at closeGrace whatever the client has
// done: closing it ends the writes still waiting, the farewell's and
// the session's output's.
func (l *Line) close() {
	l.closeOnce.Do(func() {
		said := make(chan struct{})

		go func() {
			defer close(said)

			status := struct{ Status uint32 }{l.status.Load()}
			_, _ = l.ch.SendRequest("exit-status", false, ssh.Marshal(&status))
			_ = l.ch.CloseWrite()
			_ = l.ch.Close()
		}()

		if l.conn == nil {
			return
		}

		// The client's end of the connection, when the connection can
		// tell it; otherwise the farewell's end.
		gone := said

		if w, ok := l.conn.(interface{ Wait() error }); ok {
			ended := make(chan struct{})
			gone = ended

			go func() {
				_ = w.Wait()
				close(ended)
			}()
		}

		go func() {
			select {
			case <-gone:
			case <-time.After(closeGrace):
			}

			_ = l.conn.Close()
		}()
	})
}

// refuse ends a session whose login was refused: text, on a line of its
// own, then exit status 1 and the line hung up.
func (l *Line) refuse(text string) {
	_, _ = l.ch.Write([]byte(text + "\r\n"))
	l.status.Store(1)
	l.HangUp()
}
