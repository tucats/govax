package multitest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/termscript"
)

// Terminal scripts (docs/planning/PHASE-165 - terminal scripts.md,
// Decision 10): a script in termscript's grammar, or a Go function
// calling a termscript.Session's steps, typed at the console's line
// (Options.DrivenConsole) or at a user's Line. The script runs on a
// goroutine of its own, as it does under cmd/govax's --script, while the
// machine runs on the test's: the console's reading loop for the console,
// and the scheduler (or the system loop) for a Line. WAIT INPUT holds
// when the line's read is armed, its output sent, and the machine idle,
// so a script that waits with it before each command types exactly as
// Run's scripts do, and its capture is the same from run to run.

// scriptTimeout bounds how long a script's goroutine is waited for after
// the machine stops (its session over), so a script stuck in a wait the
// session's end didn't end can't hang the test.
const scriptTimeout = 30 * time.Second

// RunScript parses src and runs it at the console's line, which needs
// Options.DrivenConsole. A syntax error fails the test at once. The
// console's reading loop runs until the session ends; when the script
// ends first, the line is hung up, which ends it, as at the end of
// govax's --script. The Result has the failures and the capture.
func (s *System) RunScript(src string) *termscript.Result {
	s.t.Helper()

	return s.RunScriptWith(src, termscript.Selection{})
}

// RunScriptWith is RunScript running only the cases sel chooses
// (docs/planning/PHASE-176 - script language.md, Decision 6), as
// --case, --from, and --rerun choose them. A selection naming a case the
// script doesn't have fails the test at once.
func (s *System) RunScriptWith(src string, sel termscript.Selection) *termscript.Result {
	s.t.Helper()

	sc := s.parseScript(src, sel)

	return s.Drive(func(sess *termscript.Session) error {
		sc.Run(sess)

		return nil
	})
}

// Drive runs steps at the console's line, as RunScript runs a script:
// steps calls the Session's methods itself (Type, WaitInput, ...), and
// can read its screen model between them. An error steps returns that
// isn't one of the Session's own failures is added to them. steps runs
// on a goroutine of its own: it must not call t.Fatal.
func (s *System) Drive(steps func(*termscript.Session) error) *termscript.Result {
	s.t.Helper()

	return s.drive(s.t.Name(), steps)
}

// RunScriptFile runs the script in a host file at the console's line, as
// RunScriptWith runs src: an INCLUDE or a TYPE FILE in it is found beside
// it, and the capture names it by the file's name alone, so that an
// expected capture doesn't depend on where the tree is or on the test's
// name (TestScriptCorpus, docs/planning/PHASE-176 - script language.md,
// Decision 14).
func (s *System) RunScriptFile(path string, sel termscript.Selection) *termscript.Result {
	s.t.Helper()

	src, err := os.ReadFile(path)
	if err != nil {
		s.t.Fatal(err)
	}

	sc := s.parseNamed(path, string(src), sel, "")

	return s.drive(filepath.Base(path), func(sess *termscript.Session) error {
		sc.Run(sess)

		return nil
	})
}

// drive is Drive with the name the capture gives the session.
func (s *System) drive(name string, steps func(*termscript.Session) error) *termscript.Result {
	s.t.Helper()

	if s.consoleLine == nil {
		s.t.Fatal("multitest: RunScript and Drive need Options.DrivenConsole")
	}

	st := corevms.NewScriptTerminal(s.C.RTL.System, s.consoleLine)
	defer st.Close()

	st.SetTerminal(s.C.RTL.Terminal())

	results := s.startScript(st, name, steps, true)

	s.C.RunDriven(s.D, nil, nil)
	st.End()

	return s.awaitScript(st, results)
}

// RunScript parses src and runs it at l's line, the machine running
// until the script ends (or the System's budget passes, which hangs the
// line up). The line is left as the script leaves it: a session the
// script didn't end goes on, for Run or another script.
func (l *Line) RunScript(src string) *termscript.Result {
	l.sys.t.Helper()

	return l.RunScriptWith(src, termscript.Selection{})
}

// RunScriptWith is RunScript running only the cases sel chooses, as
// System.RunScriptWith runs them.
func (l *Line) RunScriptWith(src string, sel termscript.Selection) *termscript.Result {
	l.sys.t.Helper()

	sc := l.sys.parseNamed(l.sys.t.Name(), src, sel, l.account())

	return l.Drive(func(sess *termscript.Session) error {
		sc.Run(sess)

		return nil
	})
}

// Drive runs steps at l's line, as RunScript runs a script, and as
// System.Drive runs them at the console's.
func (l *Line) Drive(steps func(*termscript.Session) error) *termscript.Result {
	s := l.sys
	s.t.Helper()

	st := corevms.NewScriptTerminal(s.C.RTL.System, l.line)
	defer st.Close()

	st.SetTerminal(l.term)

	results := s.startScript(st, s.t.Name(), steps, false)

	// The script's end is the run's: done is closed when the goroutine
	// has its Result.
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

// parseScript parses a script for RunScript and chooses its cases,
// failing the test on a syntax error or a selection it can't make.
func (s *System) parseScript(src string, sel termscript.Selection) *termscript.Script {
	s.t.Helper()

	return s.parseNamed(s.t.Name(), src, sel, "")
}

// parseNamed is parseScript for a script named name: a host file's path,
// beside which its INCLUDEs and TYPE FILEs are found. account is the
// account logged in at the terminal it runs at, which LOGIN finds logged
// in (docs/planning/PHASE-177 - connections.md, Decision 7): "" for the
// console's, SYSTEM.
func (s *System) parseNamed(name, src string, sel termscript.Selection, account string) *termscript.Script {
	s.t.Helper()

	if account == "" {
		account = "SYSTEM"
	}

	sc, err := termscript.ParseWith(name, src, termscript.LoadOptions{Target: termscript.TargetGovax, Console: account})
	if err != nil {
		var se *termscript.SyntaxError
		if errors.As(err, &se) {
			s.t.Fatalf("%v: %s", err, se.Reason)
		}

		s.t.Fatal(err)
	}

	if err := sc.Select(sel); err != nil {
		s.t.Fatalf("multitest: %v", err)
	}

	return sc
}

// startScript runs steps on a goroutine of its own, against st, and
// returns the channel its Result comes on; name is the session's name in
// the capture. With hangUp, a session still going when steps return is
// hung up, ending the console's loop.
func (s *System) startScript(st *corevms.ScriptTerminal, name string, steps func(*termscript.Session) error, hangUp bool) <-chan *termscript.Result {
	return s.startScriptWith(st, name, termscript.Options{Name: name}, steps, hangUp)
}

// LiveCaptureVariable names the environment variable that, set to a
// host file's path, has every script that a System runs write its capture
// there as it goes, appended: for a person watching a long probe's
// oracle (tail -f), or finding where one that stalls is waiting, since
// the Result's capture comes only at the end.
const LiveCaptureVariable = "GOVAX_LIVE_CAPTURE"

// startScriptWith is startScript with the Session's options.
func (s *System) startScriptWith(st *corevms.ScriptTerminal, name string, opts termscript.Options, steps func(*termscript.Session) error, hangUp bool) <-chan *termscript.Result {
	results := make(chan *termscript.Result, 1)
	opts.Name = name

	if path := os.Getenv(LiveCaptureVariable); path != "" && opts.Capture == nil {
		if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			s.t.Cleanup(func() { _ = f.Close() })
			opts.Capture = f
		}
	}

	sess := termscript.NewSession(st, opts)
	deadline := time.Now().Add(s.budget)

	// The budget: a script that stalls hangs the line up when it has
	// passed, which ends every wait.
	timer := time.AfterFunc(time.Until(deadline), st.HangUp)

	go func() {
		defer timer.Stop()

		err := steps(sess)

		var f *termscript.Failure
		if err != nil && !errors.As(err, &f) {
			_ = sess.Fail(err.Error())
		}

		if hangUp && !st.Ended() {
			st.HangUp()
		}

		results <- sess.Finish()
	}()

	return results
}

// awaitScript waits for a script's Result once the machine has stopped.
func (s *System) awaitScript(st *corevms.ScriptTerminal, results <-chan *termscript.Result) *termscript.Result {
	s.t.Helper()

	select {
	case r := <-results:
		return r
	case <-time.After(scriptTimeout):
		st.HangUp()
		s.t.Fatal("multitest: the script didn't end after its session did")

		return nil
	}
}

// runUntilScript runs the machine until over reports true, typing the
// other Lines' scripts as Run does meanwhile: with the system loop in
// system mode (RunUntil), and otherwise by lending process 1's CPU,
// waiting in the host when every process waits. It returns an error when
// the budget passes first.
func (s *System) runUntilScript(over func() bool) error {
	if s.system {
		return s.RunUntil(over)
	}

	deadline := time.Now().Add(s.budget)
	sched := s.C.RTL.Scheduler()
	sys := s.C.RTL.System

	for !over() {
		if time.Now().After(deadline) {
			return fmt.Errorf("multitest: the budget of %s passed with the script running", s.budget)
		}

		s.C.LendUntil(func() bool { return over() || time.Now().After(deadline) })
		sys.PollEvents()

		idle := len(sched.Computable()) == 0

		for _, l := range s.lines {
			if l.ready(idle) {
				l.typeNext()
			}
		}

		// Every process waits: the host waits for the System's wake-up
		// (a key the script typed, a line's output drained), marking the
		// machine idle for the script's WAIT INPUT.
		if idle && !over() {
			s.C.RTL.HostIdle(s.C.Engine, sys.IdleWait)
		}
	}

	return nil
}

// CompareCapture compares a script's capture with the expected one in
// wantFile, a host file (by convention of type .capture, since *.out is
// ignored by git), and fails the test at the first line that differs,
// showing it with its neighbours. With the environment variable
// GOVAX_SHOW_CAPTURE set, the whole capture is logged too, for a person
// checking a new expected capture by hand (an expected capture is never
// copied from a run unchecked).
func CompareCapture(t testing.TB, got, wantFile string) {
	t.Helper()

	want, err := os.ReadFile(wantFile)
	if err != nil {
		t.Fatalf("expected capture: %v", err)
	}

	if os.Getenv("GOVAX_SHOW_CAPTURE") != "" {
		t.Logf("capture:\n%s", got)
	}

	// GOVAX_DUMP_CAPTURE=dir writes the capture made to dir, under the
	// expected one's name, to be compared with it by hand: a capture is
	// never copied from a run unchecked (testdata/scripts/README.md).
	if dir := os.Getenv("GOVAX_DUMP_CAPTURE"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(wantFile)), []byte(got), 0o644); err != nil {
			t.Errorf("dumping the capture: %v", err)
		}
	}

	if err := termscript.CompareCapture(got, strings.ReplaceAll(string(want), "\r\n", "\n")); err != nil {
		t.Errorf("%s: %v", wantFile, err)
	}
}

// account is the account logged in on l, SYSTEM if no process is.
func (l *Line) account() string {
	if l.Env != nil && l.Env.Process != nil && l.Env.Process.Username != "" {
		return l.Env.Process.Username
	}

	return "SYSTEM"
}
