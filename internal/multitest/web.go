package multitest

import (
	"fmt"
	"net"
	"path/filepath"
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

	srv     *webline.Server
	checker *breakin.Checker

	// lines are the web lines, one a connection, the latest last, each
	// with the Terminal its session is on once it has logged in and the
	// machine has made it. Their keys and bytes are counted together, as
	// the page counts them over its connections.
	mu    sync.Mutex
	lines []*heldLine
	held  map[*webline.Line]*heldLine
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
// isn't asked for a new one. Call it before the system runs in the
// background (RunInBackground).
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
// with VMS's login dialog, its passwords checked as cmd/govax's listener
// checks them: the authorization file read at each try, a failure counted
// in the account (its next login's "failures since last successful
// login"), and the break-in database, the System's (SHOW INTRUSION), with
// the LGI_BRK parameters' rules. For that the system's authorization file
// becomes a host file, its contents what they were. The System must be in
// system mode, with web units (Options.WebUnits), and not yet running in
// the background. The listener closes when the test ends.
func (s *System) StartWeb() *Web {
	s.t.Helper()

	if !s.system {
		s.t.Fatal("multitest: StartWeb is a system mode's (Options.System)")
	}

	sys := s.C.RTL.System

	// The Checker runs on the server's goroutines, so it reads the file
	// from the host, as cmd/govax's does, never the machine's copy.
	path := sys.AuthorizationFile()
	if path == "" {
		f, err := sys.Authorization()
		if err != nil {
			s.t.Fatal(err)
		}

		path = filepath.Join(s.t.TempDir(), "SYSUAF.JSON")
		if err := f.Save(path); err != nil {
			s.t.Fatal(err)
		}

		sys.SetAuthorizationFile(path)
	}

	sg := sys.Sysgen

	checker, err := breakin.New(breakin.Config{
		Delay:        time.Millisecond,
		Authenticate: authenticate(path),
		Rules: breakin.Rules{
			Limit:  int(sg.LGIBrkLim),
			Window: time.Duration(sg.LGIBrkTmo) * time.Second,
			Hide:   time.Duration(sg.LGIHidTim) * time.Second,
		},
	})
	if err != nil {
		s.t.Fatal(err)
	}

	sys.SetIntrusionDatabase(checker)

	w := &Web{sys: s, held: map[*webline.Line]*heldLine{}}

	srv, err := webline.New(webline.Config{
		Checker:      checker,
		Announcement: sys.Announcement,
		Connected: func(l *webline.Line) {
			w.mu.Lock()
			defer w.mu.Unlock()

			held := &heldLine{Line: l}
			w.lines = append(w.lines, held)
			w.held[l] = held
		},
		Login: func(l *webline.Line) error {
			w.mu.Lock()
			held := w.held[l]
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

	w.srv, w.checker = srv, checker
	w.URL = "http://" + listener.Addr().String() + "/"

	return w
}

// Checker is the listener's break-in Checker, the System's intrusion
// database: another listener of the system (an SSH server) is given it
// too, as cmd/govax gives every listener the one Checker.
func (w *Web) Checker() *breakin.Checker { return w.checker }

// Close closes the listener, as a multiuser govax closes its listeners
// once its loop has stopped for a shutdown: no new connection is taken,
// and a line not yet logged in is told the system is going away. The
// sessions logged in end as the shutdown deletes their processes.
func (w *Web) Close() { _ = w.srv.Close() }

// authenticate checks a login against the authorization file at path,
// read at each try, and counts a failure in the account, as cmd/govax's
// listeners do.
func authenticate(path string) func(username, password string) breakin.Result {
	return func(username, password string) breakin.Result {
		f, err := uaf.Load(path)
		if err != nil {
			return breakin.Refused
		}

		check := corevms.CheckRemoteLogin(f, username, password, time.Now())
		if check.Failed() {
			_ = uaf.Update(path, func(f *uaf.File) error {
				f.NoteLoginFailure(username)

				return nil
			})
		}

		switch check {
		case corevms.RemoteOK:
			return breakin.OK
		case corevms.RemoteWrongPassword:
			return breakin.WrongPassword
		case corevms.RemoteUnknownUser:
			return breakin.UnknownUser
		}

		return breakin.Refused
	}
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
// read armed, its output sent, the machine idle; or, before the login,
// its dialog waits for a key; or the line has hung up (a logout, a
// refusal), when the page waits for a key to connect again.
func (w *Web) Reading() bool {
	w.mu.Lock()

	var latest *heldLine
	if n := len(w.lines); n > 0 {
		latest = w.lines[n-1]
	}

	w.mu.Unlock()

	idle := w.sys.C.RTL.System.Idle()

	switch {
	case latest == nil:
		return false
	case latest.HungUp():
		return idle
	}

	if t := latest.term.Load(); t != nil {
		return t.ReadArmed() && t.OutputDrained() && idle
	}

	return latest.DialogReading()
}

// RunInBackground runs the system loop on a goroutine of its own until
// the test ends, or until a shutdown is asked for (SHUTDOWN NODE's end,
// the console's LOGOUT), so that the test may drive a browser while the
// system runs, as cmd/govax's main goroutine runs a multiuser govax's.
// The test mustn't call the system itself (Dispatch, Run, ShutDown)
// until the loop has stopped: the channel it returns is closed then.
// The Lines' scripts are typed as RunUntil types them.
func (s *System) RunInBackground() <-chan struct{} {
	var stop atomic.Bool

	done := make(chan struct{})
	sys := s.C.RTL.System
	over := func() bool { return stop.Load() || sys.ShutdownRequested() }

	go func() {
		defer close(done)

		// A run ends when its budget passes; the loop goes on until the
		// test ends or the system is to shut down.
		for !over() {
			_ = s.RunUntil(over)
		}
	}()

	s.t.Cleanup(func() {
		stop.Store(true)
		<-done
	})

	return done
}
