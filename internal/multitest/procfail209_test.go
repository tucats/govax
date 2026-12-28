package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestProcessFailure209: a failure of govax's own, in something it did
// for an unprivileged user's program, ends that program's image and no
// more (docs/planning/PHASE-209 - a process's failure.md, Decision 4;
// VAX/VMS Internals and Data Structures, 8.2.2.1, a bugcheck from user
// mode). Each program here had stopped the whole system:
//
//   - XSRCH jumps to SYS$SRCHANDLER, the condition handler search, with
//     no condition being dispatched: the search returned a Go error
//     ("rtl: SYS$SRCHANDLER reached at SP ... with no condition being
//     dispatched there"), which the system loop took for the system's
//     failure.
//   - XCLI gives SYS$CLI a request it doesn't know, for which the
//     service asked the machine to halt.
//
// Now ALICE sees VMS's message for SS$_BUGCHECK and her next prompt.
// What failed is told to the operator's console, where its text, Go's
// own, names govax's internals; ALICE is shown none of it. A program
// run again and again is reported once.
func TestProcessFailure209(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	security1Program(s, "XSRCH", nil, "\tJMP\tG^SYS$SRCHANDLER")
	security1Program(s, "XCLI", []string{"REQ:\t.BYTE\t99,99,0,0", "\t.LONG\t0,0"},
		"\tPUSHAL\tREQ",
		"\tCALLS\t#1,G^SYS$CLI")

	programs := []string{"XSRCH", "XCLI"}

	got, op, _ := security1Sessions(t, s, programs, "RUN XSRCH", "RUN XSRCH", "RUN XSRCH")

	for _, p := range programs {
		_, after, _ := strings.Cut(got, "$ RUN "+p+"\n")
		run, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if run != "%SYSTEM-F-BUGCHECK, internal consistency failure\n" || !strings.Contains(status, "%X000002A4") {
			t.Errorf("RUN %s wrote %q and left%s", p, run, status)
		}
	}

	for _, leak := range []string{"rtl:", "PROCFAIL", "GOVAX-I-CAUSE", "LIB-", "HALT"} {
		if strings.Contains(got, leak) {
			t.Errorf("ALICE is shown %q:\n%s", leak, got)
		}
	}

	// The operator is told of each failure once: XSRCH's, though it ran
	// four times, and XCLI's.
	if n := strings.Count(op, "%GOVAX-E-PROCFAIL, process "); n != 2 {
		t.Errorf("the console has %d reports, want 2:\n%s", n, op)
	}

	for _, want := range []string{
		" of user ALICE failed at PC ",
		"-GOVAX-I-REASON, its image was ended in user mode with SS$_BUGCHECK",
		"-GOVAX-I-CAUSE, rtl: SYS$SRCHANDLER reached at SP ",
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

	security1Program(s, "XSRCH", nil, "\tJMP\tG^SYS$SRCHANDLER")

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON", "MACRO XSRCH", "LINK XSRCH", "RUN/DETACHED/PROCESS_NAME=X209 DUA1:[ALICE]XSRCH",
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
