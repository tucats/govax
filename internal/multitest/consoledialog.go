package multitest

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/consoledialog"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/uaf"
)

// The console with VMS's login dialog (Options.ConsoleDialog;
// docs/planning/PHASE-185 - console logins.md): a multiuser govax's
// console with the key vax.console.logout.shutdown absent, as cmd/govax
// runs it, on a driven virtual line standing in for the host terminal.
// No one is logged in at the start; a Return typed there starts the
// dialog, whose login starts a session on OPA0: (console.LoginAtConsole),
// and whose session's end gives the line back to a new dialog.

// Console is the console's line with its login dialog.
type Console struct {
	sys    *System
	line   *corevms.DrivenVirtualLine
	dialog *consoledialog.Dialog
}

// Console is the System's console with its login dialog
// (Options.ConsoleDialog), or nil.
func (s *System) Console() *Console { return s.console }

// Checker is the System's break-in Checker, its intrusion database, made
// when first asked for, as cmd/govax's newChecker makes it: a remote
// login's rules, the console's (SYSTEM exempt from evasion, and let past
// DISUSER), and the LGI_BRK parameters, with a delay of a millisecond.
// For that the system's authorization file becomes a host file, its
// contents what they were, since the Checker reads it on the
// listeners' goroutines, never the machine's copy. Every listener of
// the System (StartWeb, the console's dialog) shares it.
func (s *System) Checker() *breakin.Checker {
	s.t.Helper()

	if s.checker != nil {
		return s.checker
	}

	sys := s.C.RTL.System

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
		Delay:               time.Millisecond,
		Authenticate:        authenticate(path, corevms.CheckRemoteLogin),
		ConsoleAuthenticate: authenticate(path, corevms.CheckConsoleLogin),
		ConsoleExempt:       corevms.IsSystemAccount,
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
	s.checker = checker

	return checker
}

// startConsoleDialog makes the console's line and dialog, as cmd/govax's
// runMultiuser does with no account at boot, and starts the dialog with
// the line its own.
func (s *System) startConsoleDialog() {
	s.t.Helper()

	sys := s.C.RTL.System
	checker := s.Checker()
	path := sys.AuthorizationFile()
	source := "_" + sys.ConsoleDevice() + ":"

	line := corevms.NewDrivenVirtualLine("VT100", 80, 24)

	dialog := consoledialog.New(line, consoledialog.Config{
		Announcement: sys.Announcement,
		RetryLimit:   int(sys.Sysgen.LGIRetryLim),
		RetryTimeout: time.Duration(sys.Sysgen.LGIRetryTmo) * time.Second,
		Check: func(username, password string) bool {
			return checker.CheckConsole(username, source, password)
		},
		NeedsPassword: func(username string) bool {
			f, err := uaf.Load(path)
			if err != nil {
				return true
			}

			return corevms.ConsoleNeedsPassword(f, username)
		},
		Login: func(username string) error {
			return sys.PostConsoleLogin(func() error {
				_, err := s.C.LoginAtConsole(line, username, "")

				return err
			})
		},
		ShutDown: sys.RequestShutdown,
		// A script waiting for input looks again, and so does the system
		// loop (RunUntil's condition).
		Waiting: func() {
			line.Poke()
			sys.Wake()
		},
	})

	sys.SetIdleConsole(dialog)
	line.SetOnRelease(dialog.Released)

	go dialog.Run(true)

	s.t.Cleanup(dialog.Stop)

	s.console = &Console{sys: s, line: line, dialog: dialog}
}

// Line is the console's driven virtual line.
func (c *Console) Line() *corevms.DrivenVirtualLine { return c.line }

// Dialog is the console's login dialog.
func (c *Console) Dialog() *consoledialog.Dialog { return c.dialog }

// Type types keys at the console, to the dialog or to the session logged
// in there.
func (c *Console) Type(keys string) { c.line.Feed(keys) }

// Output is everything the console's line has been sent, as sent.
func (c *Console) Output() string { return c.line.Output() }

// Text is Output without its carriage returns and NULs.
func (c *Console) Text() string {
	return strings.NewReplacer("\r", "", "\x00", "").Replace(c.line.Output())
}

// Reading reports whether the console waits for keys: the session logged
// in there reads, its output sent; or, with no one logged in, the dialog
// waits for a key. The machine's idleness is the caller's to ask.
func (c *Console) Reading() bool {
	if t := c.line.Session(); t != nil {
		return t.ReadArmed() && t.OutputDrained()
	}

	return c.dialog.Reading()
}

// RunUntil runs the system loop until cond holds with the console
// reading (Reading) and no process to run, or the budget passes.
func (c *Console) RunUntil(cond func() bool) error {
	sched := c.sys.C.RTL.Scheduler()

	return c.sys.RunUntil(func() bool {
		_, current := sched.Current()

		return cond() && c.Reading() && !current && len(sched.Computable()) == 0
	})
}

// Drive runs steps at the console, as System.Drive runs them at a
// single-user console: a terminal script's WAIT INPUT waits for the
// dialog's read between sessions and the session's while one is logged
// in (corevms.ScriptTerminal.SetDialog). The system loop runs until
// steps return.
func (c *Console) Drive(steps func(*termscript.Session) error) *termscript.Result {
	s := c.sys
	s.t.Helper()

	return c.drive(s.t.Name(), steps)
}

// RunScript parses src and runs it at the console, no one logged in at
// its start: a LOGIN runs the login dialog (the library's vms.inc), and
// a TYPE PASSWORD types from passwords.
func (c *Console) RunScript(src string, passwords termscript.Passwords) *termscript.Result {
	s := c.sys
	s.t.Helper()

	sc, err := termscript.ParseWith(s.t.Name(), src, termscript.LoadOptions{Target: termscript.TargetGovax})
	if err != nil {
		s.t.Fatal(err)
	}

	return c.driveWith(s.t.Name(), termscript.Options{Name: s.t.Name(), Passwords: passwords}, func(sess *termscript.Session) error {
		sc.Run(sess)

		return nil
	})
}

// drive is Drive with the name the capture gives the session.
func (c *Console) drive(name string, steps func(*termscript.Session) error) *termscript.Result {
	return c.driveWith(name, termscript.Options{Name: name}, steps)
}

// driveWith is drive with the Session's options.
func (c *Console) driveWith(name string, opts termscript.Options, steps func(*termscript.Session) error) *termscript.Result {
	s := c.sys
	s.t.Helper()

	st := corevms.NewScriptTerminal(s.C.RTL.System, c.line)
	defer st.Close()

	st.SetDialog(c.dialog.Reading)

	results := s.startScriptWith(st, name, opts, steps, false)

	done := make(chan struct{})
	finished := make(chan *termscript.Result, 1)

	go func() {
		finished <- <-results
		close(done)
	}()

	over := func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	}

	if err := s.runUntilScript(over); err != nil {
		st.HangUp()

		r := s.awaitScript(st, finished)
		r.Failures = append(r.Failures, termscript.Failure{Reason: err.Error()})

		return r
	}

	return <-finished
}
