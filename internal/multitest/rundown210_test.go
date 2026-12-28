package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestProcessEnd210: an exit that DCL's termination handler doesn't
// see is the end of the process, not only of its image
// (docs/planning/PHASE-210 - DCL in supervisor mode.md, subtask 8).
//
// VMS's $EXIT deletes the process when no exit handler is left in the
// caller's mode or a more privileged one (VAX/VMS Internals and Data
// Structures, 21.2.2). DCL's handler is supervisor mode's, so an exit
// from executive or kernel mode passes it by: $EXIT called by a routine
// that $CMEXEC or $CMKRNL runs (XEXEC, XKRNL), and the exit for a
// condition that nothing handled there (AVEXEC, AVKRNL). $DELPRC of the
// process itself deletes it too (DELSELF), under the debugger as well.
//
// Each program runs in a subprocess, from a procedure whose next command
// must not run, and the parent's session goes on. Then the session's own
// image deletes its process: the session ends there, and the system and
// the operator's session run on.
func TestProcessEnd210(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	user := alice
	user.Privileges = privilegeMask(t, "TMPMBX", "NETMBX", "CMEXEC", "CMKRNL")

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{user}})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	security1Program(s, "DELSELF", nil, "\t$DELPRC_S")

	for name, service := range map[string]string{"XEXEC": "$CMEXEC_S", "XKRNL": "$CMKRNL_S"} {
		security1Program(s, name, nil,
			"\t"+service+" ROUTIN=R",
			"\tRET",
			"\t.ENTRY\tR,^M<>",
			"\t$EXIT_S #1")
	}

	for name, service := range map[string]string{"AVEXEC": "$CMEXEC_S", "AVKRNL": "$CMKRNL_S"} {
		security1Program(s, name, nil,
			"\t"+service+" ROUTIN=R",
			"\tRET",
			"\t.ENTRY\tR,^M<>",
			"\tCLRL\t@#0")
	}

	names := []string{"DELSELF", "XEXEC", "XKRNL", "AVEXEC", "AVKRNL"}
	for _, n := range names {
		s.WriteFile("DUA1:[ALICE]P"+n+".COM", "$ RUN "+n, `$ WRITE SYS$OUTPUT "after `+n+`"`)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SET NOON", "SET PROCESS/PRIVILEGES=(CMEXEC,CMKRNL)")

	for _, n := range names {
		remote.Type("MACRO "+n, "LINK "+n)
	}

	for _, n := range names {
		remote.Type("SPAWN @P"+n, "SHOW SYMBOL $STATUS")
	}

	// Under the subprocess's debugger, whose GO lets the image delete
	// its process.
	remote.Type("SPAWN RUN/DEBUG DELSELF", "GO", "SHOW TIME")

	// The session's own image, last: the session ends with it.
	remote.Type("RUN DELSELF")

	// The operator looks once ALICE's session has ended.
	op.TypeWhen(func() bool { return remote.Env.Deleted }, "SHOW SYSTEM")
	op.Type("SHOW TIME")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got, console := remote.Transcript(), op.Transcript()

	for _, bad := range []string{"HALT", "BUGCHECK", "PROCFAIL"} {
		if strings.Contains(got, bad) || strings.Contains(console, bad) || strings.Contains(s.Out.String(), bad) {
			t.Errorf("%q is shown:\n%s\n%s\n%s", bad, got, console, s.Out.String())
		}
	}

	for _, n := range names {
		out := security1Output(got, "SPAWN @P"+n)

		if !strings.Contains(out, "%DCL-S-RETURNED") {
			t.Errorf("%s: the parent didn't get its terminal back:\n%s", n, out)
		}

		if strings.Contains(out, "after "+n) {
			t.Errorf("%s: the subprocess went on to its next command:\n%s", n, out)
		}
	}

	// A condition in an inner mode is still reported before the process
	// ends.
	for _, n := range []string{"AVEXEC", "AVKRNL"} {
		if out := security1Output(got, "SPAWN @P"+n); !strings.Contains(out, "%SYSTEM-F-ACCVIO") {
			t.Errorf("%s: the access violation wasn't reported:\n%s", n, out)
		}
	}

	if out := security1Output(got, "SPAWN RUN/DEBUG DELSELF"); !strings.Contains(out, "%DCL-S-RETURNED") {
		t.Errorf("the debugged subprocess didn't end:\n%s", out)
	}

	if !strings.Contains(got, "$ SHOW TIME\n  ") {
		t.Errorf("the parent's session didn't go on after its subprocesses:\n%s", got)
	}

	if !strings.HasSuffix(got, "$ RUN DELSELF\n") {
		t.Errorf("the session went on after its image deleted its process:\n%s", got)
	}

	system := security1Output(console, "SHOW SYSTEM")
	if strings.Contains(system, "ALICE") || !strings.Contains(console, "$ SHOW TIME\n  ") {
		t.Errorf("ALICE's process is still there, or the operator's session didn't go on:\n%s", console)
	}
}
