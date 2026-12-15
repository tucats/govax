package multitest_test

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The console as a terminal like the others (docs/planning/PHASE-185 -
// console logins.md): its session's LOGOUT logs it out, its line is given
// back to be logged in at again, the system stays up, and what the
// console is sent while no one is logged in goes to the idle console's
// writer.

// idleWriter is an idle console's writer for a test: what it was given.
type idleWriter struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (w *idleWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.buf.Write(p)
}

func (w *idleWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.buf.String()
}

// returningConsole is a System whose console returns (Options.
// ConsoleReturns), with accounts, SYSTEM logged in at the console, and
// an idle console's writer.
func returningConsole(t *testing.T, accounts ...corevms.UserAccount) (*multitest.System, *multitest.Line, *idleWriter) {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, ConsoleReturns: true, Accounts: accounts})

	idle := &idleWriter{}
	s.C.RTL.System.SetIdleConsole(idle)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	return s, op, idle
}

// TestConsoleReturnsLogout: LOGOUT at the console writes its report and
// gives the line back, with no shutdown asked for and OPA0: free; the
// next login there is another user's, on the same line, and its LOGOUT
// gives it back again. LOGOUT/SHUTDOWN is still refused.
func TestConsoleReturnsLogout(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t, alice)
	sys := s.C.RTL.System

	op.Type("LOGOUT/SHUTDOWN", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if sys.ShutdownRequested() {
		t.Fatalf("the console's LOGOUT asked for a shutdown:\n%s", op.Transcript())
	}

	first := op.Env

	if n, _ := op.Released(); n != 1 || !first.Deleted || op.Line().HungUp() {
		t.Fatalf("after LOGOUT: released %d times, deleted %v, hung up %v, want 1, true, false",
			n, first.Deleted, op.Line().HungUp())
	}

	if sys.Terminal("OPA0") != nil || sys.ConsoleSession() != nil {
		t.Error("OPA0 still has a Terminal or a session after its LOGOUT")
	}

	got := op.Transcript()

	for _, want := range []string{
		"$ LOGOUT/SHUTDOWN\n%GOVAX-E-USESYSMAN, LOGOUT can't shut down the system - use SYSMAN SHUTDOWN NODE\n",
		"SYSTEM       logged out at ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	if err := op.LoginAgain("ALICE"); err != nil {
		t.Fatal(err)
	}

	op.Type(`WRITE SYS$OUTPUT "AT ", F$GETJPI("","TERMINAL"), " AS ", F$GETJPI("","USERNAME")`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if n, _ := op.Released(); n != 2 || sys.ShutdownRequested() {
		t.Errorf("after ALICE's LOGOUT: released %d times, shutdown %v, want 2, false", n, sys.ShutdownRequested())
	}

	got = op.Transcript()

	for _, want := range []string{"\nAT OPA0: AS ALICE", "ALICE        logged out at "} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleReturnsTypeAhead: keys typed while LOGOUT's report goes out
// are kept for the next login at the console, as VMS kept them (opa185's
// L02).
func TestConsoleReturnsTypeAhead(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t, alice)

	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	op.Feed(`WRITE SYS$OUTPUT "TYPED AHEAD"` + "\r")

	if err := op.LoginAgain("ALICE"); err != nil {
		t.Fatal(err)
	}

	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if got := op.Transcript(); !strings.Contains(got, "\nTYPED AHEAD\n") {
		t.Errorf("the keys typed between the sessions weren't read:\n%s", got)
	}
}

// TestConsoleReturnsStop: the console's process stopped gives the line
// back too, with no report, and the system stays up (D.8); the cursor's
// column is passed on, for the dialog's first bytes (opa185's K01).
func TestConsoleReturnsStop(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t, alice)

	op.Type(`WRITE SYS$OUTPUT "BEFORE"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if out := s.Dispatch(fmt.Sprintf("STOP/IDENTIFICATION=%08X", op.Env.Process.PID)); out != "" {
		t.Errorf("STOP: %s", out)
	}

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	n, column := op.Released()
	if n != 1 || s.C.RTL.System.ShutdownRequested() {
		t.Fatalf("after the STOP: released %d times, shutdown %v, want 1, false", n, s.C.RTL.System.ShutdownRequested())
	}

	// The stopped session's prompt was the last thing written: "$ ".
	if column != 2 {
		t.Errorf("the cursor was left at column %d, want 2, after the prompt", column)
	}

	if got := op.Transcript(); strings.Contains(got, "logged out") {
		t.Errorf("a stopped console session wrote a logout report:\n%s", got)
	}
}

// TestConsoleReturnsIdleMessages: with no one logged in at the console,
// a REPLY/ALL, a REPLY to OPA0: by name, and an OPCOM request reach the
// idle console's writer (opa185's B01 and B04), and a REPLY/ALL counts
// it among the terminals notified.
func TestConsoleReturnsIdleMessages(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := operAccount(t)
	s, op, idle := returningConsole(t, carol)

	user, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	user.Type(
		"SET PROCESS/PRIVILEGE=OPER",
		`REPLY/ALL "TO EVERYONE"`,
		`REPLY/TERMINAL=OPA0: "TO THE CONSOLE"`,
		`REQUEST "PLEASE MOUNT A TAPE"`,
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, user.Transcript())
	}

	got := idle.String()

	for _, want := range []string{"TO EVERYONE", "TO THE CONSOLE", "OPCOM", "PLEASE MOUNT A TAPE"} {
		if !strings.Contains(got, want) {
			t.Errorf("the idle console was given no %q:\n%s", want, got)
		}
	}

	if theirs := user.Transcript(); !strings.Contains(theirs, "2 terminals have been notified") {
		t.Errorf("REPLY/ALL didn't count the idle console:\n%s", theirs)
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleReturnsShutdown: a shutdown with someone at the console
// deletes that session last and hangs its line up, not giving it back
// (D.8).
func TestConsoleReturnsShutdown(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t)

	op.Type(`WRITE SYS$OUTPUT "UP"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	s.C.RTL.System.RequestShutdown()

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	if n, _ := op.Released(); n != 0 || !op.Line().HungUp() || !op.Env.Deleted {
		t.Errorf("after the shutdown: released %d times, hung up %v, deleted %v; want 0, true, true",
			n, op.Line().HungUp(), op.Env.Deleted)
	}
}

// TestConsoleReturnsPostLogin: a login at an idle console posted from
// another goroutine (corevms.System.PostConsoleLogin, as the console's
// dialog posts it) is started by the machine on its own goroutine.
func TestConsoleReturnsPostLogin(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t, alice)

	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	sys := s.C.RTL.System
	done := make(chan error, 1)

	var env *corevms.Environment

	go func() {
		done <- sys.PostConsoleLogin(func() error {
			var err error
			env, err = s.C.StartConsoleSession(op.Line(), "ALICE", "")

			return err
		})
	}()

	var posted error

	answered := false

	if err := s.RunUntil(func() bool {
		select {
		case posted = <-done:
			answered = true
		default:
		}

		return answered
	}); err != nil {
		t.Fatal(err)
	}

	if posted != nil || env == nil || sys.ConsoleSession() != env {
		t.Fatalf("the posted login: %v, its session %v, the console's %v", posted, env, sys.ConsoleSession())
	}

	sys.RequestShutdown()

	if err := s.C.ShutDown(env); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleReturnsOperatorPrivilege: at a console anyone may log in
// at, the operator's commands need SYSPRV as well (D.11): SYSTEM gives
// SET RADIX, and is refused it without the privilege; ALICE, logged in
// at the console next, is refused it too.
func TestConsoleReturnsOperatorPrivilege(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t, alice)

	const refused = "%GOVAX-E-OPERPRIV, SET RADIX is an operator command and needs SYSPRV\n"

	op.Type("SET RADIX HEXADECIMAL", "SHOW RADIX",
		"SET PROCESS/PRIVILEGES=NOSYSPRV", "SET RADIX DECIMAL", "SHOW RADIX", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := op.Transcript()
	if strings.Count(got, "Radix = 16") != 2 || strings.Count(got, refused) != 1 {
		t.Errorf("SYSTEM with SYSPRV and without:\n%s", got)
	}

	if err := op.LoginAgain("ALICE"); err != nil {
		t.Fatal(err)
	}

	op.Type("SET RADIX DECIMAL", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if got := op.Transcript(); strings.Count(got, refused) != 2 {
		t.Errorf("ALICE at the console:\n%s", got)
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleReturnsLoginsOff: a login at the console's dialog is held
// to the interactive limit (D.15): at 0, ALICE is refused with what VMS
// 7.1 told the console (opa185's I01), and SYSTEM, with OPER, logs in.
func TestConsoleReturnsLoginsOff(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, op, _ := returningConsole(t, alice)

	op.Type("SET LOGINS/INTERACTIVE=0", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	err := op.LoginAgain("ALICE")

	var le *corevms.LoginError
	if !errors.As(err, &le) || le.Shown() != "Logins are currently disabled; try again later" {
		t.Fatalf("ALICE at the console with logins at 0: %v", err)
	}

	if s.C.RTL.System.ConsoleSession() != nil {
		t.Fatal("ALICE's refused login left a session at the console")
	}

	if err := op.LoginAgain("SYSTEM"); err != nil {
		t.Fatalf("SYSTEM, with OPER, at 0: %v", err)
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}
