package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestConsoleSession is the operator's session of a multiuser system
// (docs/planning/PHASE-145 - the system loop.md, Decision 4): an
// interactive process on OPA0, a local login, whose DCL starts as any
// session's does; STARTUP.COM gave OPA0 its device record; it is listed
// by SHOW USERS; and its LOGOUT ends it, the console's record staying.
func TestConsoleSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dclcmd.BuildVersion = "1.1-9999"

	s := multitest.New(t, multitest.Options{System: true})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(
		`WRITE SYS$OUTPUT F$GETJPI("","TERMINAL")+"|"+F$GETJPI("","MODE")+"|"+F$GETJPI("","PRCNAM")`,
		`WRITE SYS$OUTPUT F$GETDVI("OPA0:","EXISTS")`,
		"SHOW USERS/FULL/NOHEADING",
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := op.Transcript()

	for _, want := range []string{
		"\tWelcome to GOVAX 1.1-9999 Emulating OpenVMS 7.1\n",
		"\nOPA0:|INTERACTIVE|SYSTEM\n",
		"\nTRUE\n",
		"SYSTEM   SYSTEM        ",
		"  SYSTEM       logged out at ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console session's transcript has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "JOB_CONTROL") {
		t.Errorf("SHOW USERS listed JOB_CONTROL:\n%s", got)
	}

	if term := s.C.RTL.System.Terminal("OPA0"); term != nil {
		t.Error("OPA0 still has a Terminal after the operator's LOGOUT")
	}

	if _, ok := s.C.Devices.Find("OPA0"); !ok {
		t.Error("OPA0's device record went with the session")
	}
}

// TestConsoleSessionLimit: the interactive limit counts the users besides
// the console, so with a limit of 1 the operator and one user are logged
// in, and a second user is refused.
func TestConsoleSessionLimit(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Limit: 1, Accounts: []corevms.UserAccount{alice, bob}})

	if _, err := s.LoginConsole("SYSTEM"); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Login("ALICE"); err != nil {
		t.Fatalf("the first user beside the console: %v", err)
	}

	if _, err := s.Login("BOB"); err == nil || !strings.Contains(err.Error(), "EXQUOTA") {
		t.Errorf("the second user beside the console: %v, want LOGIN-F-EXQUOTA", err)
	}
}

// TestConsoleSessionSingleUser: there is no console session in a
// single-user system, whose console is process 1's.
func TestConsoleSessionSingleUser(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{})
	if s.SystemMode() {
		t.Skip("the harness runs in system mode")
	}

	if _, err := s.LoginConsole("SYSTEM"); err == nil {
		t.Error("a console session started in single-user mode")
	}
}

// TestProcessS0Pages: with STARTUP.COM's sizes a process takes 215 pages
// of the S0 pool, the figure the pool's notes work out, and the pool has
// room for the default eight users, the console, and their CLIs.
func TestProcessS0Pages(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{})

	per := s.C.RTL.ProcessS0Pages()
	if per != 215 {
		t.Errorf("a process takes %d S0 pages, want 215", per)
	}

	if free := s.C.RTL.S0Pool().FreePages(); free/(per+1) < 9 {
		t.Errorf("the pool's %d free pages hold %d sessions, want at least 9", free, free/(per+1))
	}
}
