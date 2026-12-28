package multitest_test

import (
	"path/filepath"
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
// by SHOW USERS; and its LOGOUT asks to shut the system down (Decision
// 7): No goes back to the prompt, Yes shuts down, the console session
// deleted last with no LOGOUT report, the console's record staying.
func TestConsoleSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dclcmd.BuildVersion = "1.1-9999"

	s := multitest.New(t, multitest.Options{System: true, ConsoleLogout: true})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(
		`WRITE SYS$OUTPUT F$GETJPI("","TERMINAL")+"|"+F$GETJPI("","MODE")+"|"+F$GETJPI("","PRCNAM")`,
		`WRITE SYS$OUTPUT F$GETDVI("OPA0:","EXISTS")`,
		"SHOW USERS/FULL/NOHEADING",
		"LOGOUT",
		"N",
		`WRITE SYS$OUTPUT "STILL UP"`,
		"LOGOUT",
		"Y")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if !s.C.RTL.System.ShutdownRequested() {
		t.Fatalf("the operator's LOGOUT, answered Y, asked for no shutdown:\n%s", op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got := op.Transcript()

	const question = "$ LOGOUT\nThis will shut down the system and log out 1 user. Shut down? (Y or N) [N]: "

	for _, want := range []string{
		"\tWelcome to GOVAX 1.1-9999 Emulating OpenVMS 7.1\n",
		"\nOPA0:|INTERACTIVE|SYSTEM\n",
		"\nTRUE\n",
		"SYSTEM   SYSTEM        ",
		question + "N\n$ WRITE SYS$OUTPUT \"STILL UP\"\nSTILL UP\n",
		question + "Y\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console session's transcript has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "JOB_CONTROL") {
		t.Errorf("SHOW USERS listed JOB_CONTROL:\n%s", got)
	}

	if strings.Contains(got, "logged out at") || strings.HasSuffix(got, "$ ") {
		t.Errorf("the console session wrote a LOGOUT report, or prompted again, as it shut down:\n%s", got)
	}

	if !op.Env.Deleted {
		t.Error("the console session is still there after the shutdown")
	}

	if term := s.C.RTL.System.Terminal("OPA0"); term != nil {
		t.Error("OPA0 still has a Terminal after the shutdown")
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

// TestProcessS0Pages: with STARTUP.COM's sizes a process takes 206 pages
// of the S0 pool (its table area, its kernel and executive stacks, and
// its PCB; its supervisor stack is in its own P1), the figure the pool's
// notes work out, and the pool has
// room for the default eight users, the console, and their CLIs.
func TestProcessS0Pages(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{})

	per := s.C.RTL.ProcessS0Pages()
	if per != 206 {
		t.Errorf("a process takes %d S0 pages, want 206", per)
	}

	if free := s.C.RTL.S0Pool().FreePages(); free/(per+1) < 9 {
		t.Errorf("the pool's %d free pages hold %d sessions, want at least 9", free, free/(per+1))
	}
}

// TestConsoleLogoutShutdown is LOGOUT/SHUTDOWN, govax's own: refused in
// a user's session, which stays logged in; at the console, refused while
// the operator's process hasn't SYSPRV enabled, LOGOUT as well as
// LOGOUT/SHUTDOWN, with no question asked, and once it has, the shutdown
// with no question, the console saying so. While the sessions last each
// terminal's owner is its process and its UIC, OPA0's the operator's
// (ALICE, here, authorized SYSPRV but not given it by default) as VMS
// shows it, and SHOW DEVICE TT shows the session's own terminal alone;
// after the shutdown OPA0's owner UIC is SYSTEM's again.
func TestConsoleLogoutShutdown(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	sysprv, _ := corevms.PrivilegeMask("SYSPRV")
	oper := alice
	oper.Privileges = sysprv

	s := multitest.New(t, multitest.Options{System: true, ConsoleLogout: true, Accounts: []corevms.UserAccount{oper, bob}})

	op, err := s.LoginConsole("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	user, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	user.Type("SHOW DEVICE/FULL TT", "LOGOUT/SHUTDOWN", `WRITE SYS$OUTPUT "STILL HERE"`)
	op.Type("SHOW DEVICE/FULL TT")
	op.TypeWhen(func() bool { return strings.Contains(user.Transcript(), "\nSTILL HERE\n") }, "LOGOUT/SHUTDOWN")
	op.Type("LOGOUT", `WRITE SYS$OUTPUT "OPERATOR HERE ", $STATUS`, "SET PROCESS/PRIVILEGES=SYSPRV", "LOGOUT/SHUTDOWN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), user.Transcript())
	}

	if !s.C.RTL.System.ShutdownRequested() {
		t.Fatalf("LOGOUT/SHUTDOWN asked for no shutdown:\n%s", op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got, theirs := op.Transcript(), user.Transcript()

	for _, want := range []string{
		"Terminal OPA0:,", `"ALICE"`, "[ALICE]",
		"$ LOGOUT/SHUTDOWN\n%GOVAX-E-SHUTPRIV, a shutdown needs SYSPRV: SET PROCESS/PRIVILEGES=SYSPRV first\n" +
			"$ LOGOUT\n%GOVAX-E-SHUTPRIV,",
		"\nOPERATOR HERE %X",
		"$ SET PROCESS/PRIVILEGES=SYSPRV\n$ LOGOUT/SHUTDOWN\nShutting down VMS and logging out 2 users.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "Shut down?") || strings.Contains(got, "TTA0") {
		t.Errorf("the console asked, or showed another's terminal:\n%s", got)
	}

	for _, want := range []string{
		"Terminal TTA0:,", `"BOB"`, "[BOB]",
		"%GOVAX-E-NOTOPER, LOGOUT/SHUTDOWN is an operator command - use the console\n",
		"\nSTILL HERE\n",
	} {
		if !strings.Contains(theirs, want) {
			t.Errorf("the user's transcript has no %q:\n%s", want, theirs)
		}
	}

	if d, ok := s.C.Devices.Find("OPA0"); !ok || d.PID != 0 || d.OwnUIC != 1<<16|4 {
		t.Errorf("OPA0's owner after the shutdown: %+v", d)
	}
}

// TestConsoleLogoutRefused: without vax.console.logout.shutdown (the
// default, Options.ConsoleLogout false), the console's LOGOUT and
// LOGOUT/SHUTDOWN are refused, with no question asked, the operator sent
// to SYSMAN's SHUTDOWN NODE; the session stays logged in, $STATUS the
// refusal's, and no shutdown is asked for. A user's LOGOUT is a logout
// as ever.
func TestConsoleLogoutRefused(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	user, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("LOGOUT", `WRITE SYS$OUTPUT "STATUS ", $STATUS`, "LOGOUT/SHUTDOWN", "EXIT", `WRITE SYS$OUTPUT "STILL UP"`)
	user.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if s.C.RTL.System.ShutdownRequested() {
		t.Fatalf("the refused LOGOUT asked for a shutdown:\n%s", op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got := op.Transcript()

	const refusal = "%GOVAX-E-USESYSMAN, LOGOUT can't shut down the system - use SYSMAN SHUTDOWN NODE\n" +
		"-GOVAX-I-REASON, vax.console.logout.shutdown isn't true\n"

	for _, want := range []string{
		"$ LOGOUT\n" + refusal + "$ WRITE SYS$OUTPUT \"STATUS \", $STATUS\nSTATUS %X",
		"$ LOGOUT/SHUTDOWN\n" + refusal,
		"\nSTILL UP\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the console's transcript has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "Shut down?") || strings.Contains(got, "Shutting down") {
		t.Errorf("the console asked, or shut down:\n%s", got)
	}

	if theirs := user.Transcript(); !strings.Contains(theirs, "ALICE        logged out at ") {
		t.Errorf("the user's LOGOUT:\n%s", theirs)
	}
}

// TestConsoleLogoutShutdownJobs: LOGOUT/SHUTDOWN with a batch job
// executing ends it without asking, and its line counts it.
func TestConsoleLogoutShutdownJobs(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, ConsoleLogout: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]LONG.COM", "$ WAIT 00:10:00")

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START SHUT147_Q",
		"SUBMIT/QUEUE=SHUT147_Q/NOPRINTER/NOLOG DUA1:[ALICE]LONG.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	sys := s.C.RTL.System
	op.TypeWhen(func() bool { return sys.ExecutingJobs() == 1 }, "LOGOUT/SHUTDOWN")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	got := op.Transcript()
	if want := "$ LOGOUT/SHUTDOWN\nShutting down VMS, logging out 1 user, and ending 1 batch job.\n"; !strings.Contains(got, want) {
		t.Errorf("the console's transcript has no %q:\n%s", want, got)
	}

	if strings.Contains(got, "(Y or N)") {
		t.Errorf("LOGOUT/SHUTDOWN asked:\n%s", got)
	}
}
