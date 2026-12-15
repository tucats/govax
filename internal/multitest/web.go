package multitest

import (
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/webline"
)

// A web listener for a test's system (docs/planning/PHASE-184 - web
// terminal milestone.md, subtask 6): webline's server with VMS's login
// dialog, its passwords checked against the system's authorization file
// as cmd/govax's listener checks them, so that a browser (internal/
// browsertest) logs in as a person would. The Web is also the web line's
// far end as browsertest's Terminal asks about it (its Host): what the
// line has taken and sent, and whether the session on it reads, so that
// a terminal script through the browser waits for DCL's read as one at
// the console does.

// Web is a System's web listener (StartWeb), for one page at a time.
type Web struct {
	sys *System

	// URL is the page's address.
	URL string

	srv *webline.Server

	// lines are the web lines logged in, the latest last, each with the
	// Terminal its session is on once the machine has made it. Their
	// keys and bytes are counted together, as the page counts them over
	// its connections.
	mu    sync.Mutex
	lines []*heldLine
}

// heldLine is a web line that is told its session's Terminal
// (corevms.TerminalHolder).
type heldLine struct {
	*webline.Line

	term atomic.Pointer[corevms.Terminal]
}

// HoldTerminal is told the Terminal the session is made on.
func (l *heldLine) HoldTerminal(t *corevms.Terminal) { l.term.Store(t) }

// SetPassword gives an account a password, dated now (as AUTHORIZE's
// /PASSWORD/NOPWDEXPIRED), so that a login through a listener's dialog
// isn't asked for a new one. Call it before StartWeb, which reads the
// authorization file once.
func (s *System) SetPassword(account, password string) {
	s.t.Helper()

	hash, err := uaf.HashPassword(password)
	if err != nil {
		s.t.Fatal(err)
	}

	sys := s.C.RTL.System

	if err := sys.UpdateAuthorization(func(f *uaf.File) error {
		r, ok := f.Find(account)
		if !ok {
			return fmt.Errorf("no account %s", account)
		}

		r.SetPasswordHash(hash, sys.Now(), uaf.PasswordChange{})

		return nil
	}); err != nil {
		s.t.Fatal(err)
	}
}

// StartWeb starts a web listener for the system at a free loopback port,
// with VMS's login dialog, the passwords SetPassword gave. The System
// must be in system mode, with web units (Options.WebUnits). The listener
// closes when the test ends.
func (s *System) StartWeb() *Web {
	s.t.Helper()

	if !s.system {
		s.t.Fatal("multitest: StartWeb is a system mode's (Options.System)")
	}

	sys := s.C.RTL.System

	// The Checker runs on the server's goroutines, so it reads a copy of
	// the file of its own, taken now.
	f, err := sys.Authorization()
	if err != nil {
		s.t.Fatal(err)
	}

	checker, err := breakin.New(breakin.Config{
		Delay: time.Millisecond,
		Authenticate: func(username, password string) breakin.Result {
			switch corevms.CheckRemoteLogin(f, username, password, time.Now()) {
			case corevms.RemoteOK:
				return breakin.OK
			case corevms.RemoteWrongPassword:
				return breakin.WrongPassword
			case corevms.RemoteUnknownUser:
				return breakin.UnknownUser
			}

			return breakin.Refused
		},
	})
	if err != nil {
		s.t.Fatal(err)
	}

	w := &Web{sys: s}

	srv, err := webline.New(webline.Config{
		Checker:      checker,
		Announcement: sys.Announcement,
		Login: func(l *webline.Line) error {
			held := &heldLine{Line: l}

			w.mu.Lock()
			w.lines = append(w.lines, held)
			w.mu.Unlock()

			return sys.PostLogin(held, l.Username())
		},
	})
	if err != nil {
		s.t.Fatal(err)
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.t.Fatal(err)
	}

	go func() { _ = srv.Serve(listener) }()

	s.t.Cleanup(func() {
		_ = srv.Close()
		sys.CloseLogins()
	})

	w.srv = srv
	w.URL = "http://" + listener.Addr().String() + "/"

	return w
}

// KeysReceived is how many bytes of keys the web lines have taken.
func (w *Web) KeysReceived() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()

	var n int64
	for _, l := range w.lines {
		n += l.KeysReceived()
	}

	return n
}

// BytesSent is how many bytes of output the web lines have sent.
func (w *Web) BytesSent() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()

	var n int64
	for _, l := range w.lines {
		n += l.BytesSent()
	}

	return n
}

// Reading reports whether the latest line's session waits for keys: its
// read armed, its output sent, the machine idle. Before a session is
// made (the login dialog), it doesn't.
func (w *Web) Reading() bool {
	w.mu.Lock()

	var latest *heldLine
	if n := len(w.lines); n > 0 {
		latest = w.lines[n-1]
	}

	w.mu.Unlock()

	if latest == nil || latest.HungUp() {
		return false
	}

	t := latest.term.Load()

	return t != nil && t.ReadArmed() && t.OutputDrained() && w.sys.C.RTL.System.Idle()
}

// RunInBackground runs the system loop on a goroutine of its own until
// the test ends, so that the test may drive a browser while the system
// runs, as cmd/govax's main goroutine runs a multiuser govax's. The test
// mustn't call the system itself (Dispatch, Run) meanwhile; the Lines'
// scripts are typed as RunUntil types them.
func (s *System) RunInBackground() {
	var stop atomic.Bool

	done := make(chan struct{})

	go func() {
		defer close(done)

		// A run ends when its budget passes; the loop goes on until the
		// test ends.
		for !stop.Load() {
			_ = s.RunUntil(stop.Load)
		}
	}()

	s.t.Cleanup(func() {
		stop.Store(true)
		<-done
	})
}
