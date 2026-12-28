package multitest_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// errTest209 is a failure of govax's own, as a service returns one for
// what its author thought couldn't happen: Go's text, naming govax's
// internals.
var errTest209 = errors.New("rtl: the test's table at 7FDF0010 can't be so")

// failingServices209 makes two system services fail in s for whoever
// calls them, as no program can make one fail now that each known case
// has VMS's answer: SYS$CLI returns a Go error, and SYS$SETRWM asks the
// machine to halt.
func failingServices209(t *testing.T, s *multitest.System) {
	t.Helper()

	sys := s.C.RTL.System

	t.Cleanup(sys.ReplaceService("SYS$CLI", func(*corevms.Environment, []uint32) (uint32, error) {
		return 0, errTest209
	}))
	t.Cleanup(sys.ReplaceService("SYS$SETRWM", func(*corevms.Environment, []uint32) (uint32, error) {
		return 0, corevms.ErrHalt
	}))
}

// TestProcessFailure209: a failure of govax's own, in something it did
// for an unprivileged user's program, ends that program's image and no
// more (docs/planning/PHASE-209 - a process's failure.md, Decision 4;
// VAX/VMS Internals and Data Structures, 8.2.2.1, a bugcheck from user
// mode). Two such failures had stopped the whole system, a jump to
// SYS$SRCHANDLER with no condition being dispatched (a Go error) and a
// SYS$CLI request the service didn't know (a halt); each has VMS's own
// answer now (TestCond209Oracle; corevms's
// TestServiceSysCliUnknownRequest), so the test makes two services fail
// in those two ways (failingServices209):
//
//   - XFAIL calls the one that returns a Go error, which the system loop
//     took for the system's failure;
//   - XSTOP calls the one that asks the machine to halt.
//
// ALICE sees VMS's message for SS$_BUGCHECK and her next prompt. What
// failed is told to the operator's console, where its text, Go's own,
// names govax's internals; ALICE is shown none of it. A program run
// again and again is reported once.
func TestProcessFailure209(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	failingServices209(t, s)

	security1Program(s, "XFAIL", []string{"REQ:\t.BYTE\t99,99,0,0", "\t.LONG\t0,0"},
		"\tPUSHAL\tREQ",
		"\tCALLS\t#1,G^SYS$CLI")
	security1Program(s, "XSTOP", nil,
		"\tCLRL\t-(SP)",
		"\tCLRL\t-(SP)",
		"\tCALLS\t#2,G^SYS$SETRWM")

	programs := []string{"XFAIL", "XSTOP"}

	got, op, _ := security1Sessions(t, s, programs, "RUN XFAIL", "RUN XFAIL", "RUN XFAIL")

	for _, p := range programs {
		_, after, _ := strings.Cut(got, "$ RUN "+p+"\n")
		run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if run != "%SYSTEM-F-BUGCHECK, internal consistency failure\n" || !strings.Contains(status, "%X000002A4") {
			t.Errorf("RUN %s wrote %q and left%s", p, run, status)
		}
	}

	for _, leak := range []string{"rtl:", "the test's table", "PROCFAIL", "GOVAX-I-CAUSE", "LIB-", "HALT"} {
		if strings.Contains(got, leak) {
			t.Errorf("ALICE is shown %q:\n%s", leak, got)
		}
	}

	// The operator is told of each failure once: XFAIL's, though it ran
	// four times, and XSTOP's.
	if n := strings.Count(op, "%GOVAX-E-PROCFAIL, process "); n != 2 {
		t.Errorf("the console has %d reports, want 2:\n%s", n, op)
	}

	for _, want := range []string{
		" of user ALICE failed at PC ",
		"-GOVAX-I-REASON, its image was ended in user mode with SS$_BUGCHECK",
		"-GOVAX-I-CAUSE, rtl: the test's table at 7FDF0010 can't be so",
		"-GOVAX-I-CAUSE, GOVAX-S-HALTED, CPU halted",
	} {
		if !strings.Contains(strings.ReplaceAll(op, "\n", ""), strings.ReplaceAll(want, "\n", "")) {
			t.Errorf("the console lacks %q:\n%s", want, op)
		}
	}
}

// TestProcessFailure209Detached: the same failure in a process with no
// CLI to go back to, a detached process running only the image, deletes
// the process (the Internals book's "a single image"), and the system
// and the user who created it go on.
func TestProcessFailure209Detached(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	failingServices209(t, s)

	security1Program(s, "XFAIL", []string{"REQ:\t.BYTE\t99,99,0,0", "\t.LONG\t0,0"},
		"\tPUSHAL\tREQ",
		"\tCALLS\t#1,G^SYS$CLI")

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON", "MACRO XFAIL", "LINK XFAIL", "RUN/DETACHED/PROCESS_NAME=X209 DUA1:[ALICE]XFAIL",
		"WAIT 0:00:02", "SHOW SYSTEM", "LOGOUT")
	op.Type("WAIT 0:00:03", "SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got, console := remote.Transcript(), strings.ReplaceAll(op.Transcript(), "\n", "")

	if !strings.Contains(got, "%RUN-S-PROC_ID") || !strings.Contains(got, "logged out at") {
		t.Errorf("ALICE's session:\n%s", got)
	}

	if _, after, _ := strings.Cut(got, "$ SHOW SYSTEM\n"); strings.Contains(after, "X209") {
		t.Errorf("the detached process is still there:\n%s", after)
	}

	if !strings.Contains(console, "-GOVAX-I-REASON, the process was deleted in user mode with SS$_BUGCHECK") ||
		!strings.Contains(console, "$ SHOW TIME") {
		t.Errorf("the console:\n%s", op.Transcript())
	}
}

// TestProcessFailure209Debugged: the same failures in an image run under
// the debugger of ALICE's own process. A debugged process's session is
// told of each step's result before anything else acts on it, and had
// shown ALICE the Go error's text at DBG>, the operator told nothing;
// a halt it had reported as the machine's. Now the session is told that
// the image ended, as after $EXIT, and shows its status, SS$_BUGCHECK;
// the operator has the report.
func TestProcessFailure209Debugged(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	failingServices209(t, s)

	security1Program(s, "XFAIL", []string{"REQ:\t.BYTE\t99,99,0,0", "\t.LONG\t0,0"},
		"\tPUSHAL\tREQ",
		"\tCALLS\t#1,G^SYS$CLI")
	security1Program(s, "XSTOP", nil,
		"\tCLRL\t-(SP)",
		"\tCLRL\t-(SP)",
		"\tCALLS\t#2,G^SYS$SETRWM")

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// XFAIL is run to its end; XSTOP is stepped into its failure.
	remote.Type("SET NOON",
		"MACRO/DEBUG XFAIL", "LINK/DEBUG XFAIL", "RUN XFAIL", "GO", "EXIT", "SHOW SYMBOL $STATUS",
		"MACRO/DEBUG XSTOP", "LINK/DEBUG XSTOP", "RUN XSTOP", "STEP", "STEP", "STEP", "EXIT", "SHOW SYMBOL $STATUS",
		"SHOW TIME", "LOGOUT")
	op.Type("WAIT 0:00:02", "SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got, console := remote.Transcript(), strings.ReplaceAll(op.Transcript(), "\n", "")

	const ended = "%DEBUG-I-EXITSTATUS, is '%SYSTEM-F-BUGCHECK, internal consistency failure'\n"

	if strings.Count(got, ended) != 2 || strings.Count(got, `$STATUS == "%X100002A4"`) != 2 {
		t.Errorf("the two sessions don't each end with SS$_BUGCHECK:\n%s", got)
	}

	for _, leak := range []string{"rtl:", "the test's table", "PROCFAIL", "GOVAX-I-CAUSE", "HALT"} {
		if strings.Contains(got, leak) {
			t.Errorf("ALICE is shown %q:\n%s", leak, got)
		}
	}

	if !strings.Contains(got, "logged out at") {
		t.Errorf("ALICE didn't log out:\n%s", got)
	}

	for _, want := range []string{
		"-GOVAX-I-CAUSE, rtl: the test's table at 7FDF0010 can't be so",
		"-GOVAX-I-CAUSE, GOVAX-S-HALTED, CPU halted",
		"$ SHOW TIME",
	} {
		if !strings.Contains(console, want) {
			t.Errorf("the console lacks %q:\n%s", want, op.Transcript())
		}
	}

	if n := strings.Count(console, "-GOVAX-I-REASON, its image was ended in user mode with SS$_BUGCHECK"); n != 2 {
		t.Errorf("the console has %d reports, want 2:\n%s", n, op.Transcript())
	}
}
