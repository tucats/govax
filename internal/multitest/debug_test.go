package multitest_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// countLines is a program that counts R2 down from 5, adding 1 to R3 each
// time round LOOP, and exits with SS$_NORMAL.
var countLines = []string{
	"        .TITLE  COUNT",
	"        .ENTRY  START,^M<>",
	"        MOVL    #5,R2",
	"        CLRL    R3",
	"LOOP:   INCL    R3",
	"        SOBGTR  R2,LOOP",
	"        MOVL    #1,R0",
	"        RET",
	"        .END    START",
}

// TestMultiuserDebugSessions is the debugger in two sessions at once
// (docs/planning/PHASE-149 - debugger in any process.md, subtask 4):
// ALICE's breakpoint stops her image, at DBG>, while BOB's run of the
// same program, not debugged, runs to its end; Ctrl/C during ALICE's GO
// of an image that loops brings her back to DBG>, and EXIT ends it.
func TestMultiuserDebugSessions(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice, bob}})

	s.WriteFile("DUA1:[ALICE]COUNT.MAR", countLines...)
	s.WriteFile("DUA1:[BOB]COUNT.MAR", countLines...)
	s.WriteFile("DUA1:[ALICE]LOOP.MAR",
		"        .TITLE  LOOP",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MACRO/DEBUG COUNT", "LINK/DEBUG COUNT", "RUN COUNT",
		"SET BREAK LOOP", "GO", "EXAMINE R2", "GO", "EXAMINE R2", "EXAMINE R3")

	// BOB runs his while ALICE's image waits at her breakpoint.
	b.Type("MACRO COUNT", "LINK COUNT", "RUN COUNT", `WRITE SYS$OUTPUT "BOB RAN ", $STATUS`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, a.Transcript(), b.Transcript())
	}

	a.Type("CANCEL BREAK/ALL", "GO", "EXIT", `WRITE SYS$OUTPUT "ALICE RAN ", $STATUS`,
		"MACRO LOOP", "LINK LOOP", "RUN/DEBUG LOOP", "GO")
	a.Press("\x03")
	a.Type("EXIT", `WRITE SYS$OUTPUT "LOOP ENDED ", $STATUS`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		"break at COUNT\\START\\LOOP",
		"DBG> EXAMINE R2\nCOUNT\\START\\%R2:        00000005\n",
		"DBG> EXAMINE R2\nCOUNT\\START\\%R2:        00000004\n",
		"DBG> EXAMINE R3\nCOUNT\\START\\%R3:        00000001\n",
		"%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'\n",
		"\nALICE RAN %X10000001\n",
		// Ctrl/C during GO: the prompt again, on the next row (VMS V7.1,
		// testdata/mu151's D02).
		"DBG> GO\nDBG> EXIT\n",
		"\nLOOP ENDED %X10028009\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ALICE's transcript lacks %q", want)
		}
	}

	if t.Failed() {
		t.Logf("ALICE:\n%s", got)
	}

	if got := b.Transcript(); !strings.Contains(got, "\nBOB RAN %X00000001\n") || strings.Contains(got, "DBG>") {
		t.Errorf("BOB's transcript:\n%s", got)
	}
}

// TestBatchJobDebug is the debugger in a batch job: RUN of an image linked
// /DEBUG runs it under the job's own session, which reads its commands
// from the job's file as an image reads SYS$INPUT, and the job's log has
// the session (Phase 149, subtask 4).
func TestBatchJobDebug(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]COUNT.MAR", countLines...)
	s.WriteFile("DUA1:[ALICE]JOB.COM",
		"$ SET DEFAULT DUA1:[ALICE]",
		"$ MACRO/DEBUG COUNT",
		"$ LINK/DEBUG COUNT",
		"$ RUN COUNT",
		"SET BREAK LOOP",
		"GO",
		"EXAMINE R2",
		"EXIT",
		`$ WRITE SYS$OUTPUT "JOB RAN ", $STATUS`)

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START DBG149_Q",
		"SUBMIT/QUEUE=DBG149_Q/NOPRINTER/USER=ALICE/LOG=DUA1:[ALICE]JOB.LOG DUA1:[ALICE]JOB.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	// The job has run when no process but process 1 is left, after a
	// moment for the queue manager to start it.
	sys := s.C.RTL.System
	settle := time.Now().Add(500 * time.Millisecond)

	if err := s.RunUntil(func() bool { return time.Now().After(settle) && sys.ProcessesLeft(nil) == 0 }); err != nil {
		t.Fatal(err)
	}

	log := s.Dispatch("TYPE DUA1:[ALICE]JOB.LOG")

	for _, want := range []string{
		"%DEBUG-I-INITIAL, Language: MACRO, Module: COUNT",
		"break at COUNT\\START\\LOOP",
		"COUNT\\START\\%R2:",
		"JOB RAN %X10028009",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the job's log lacks %q:\n%s", want, log)
		}
	}
}

// TestDebugRecall: at a session's DBG>, the terminal's recall keys go
// through the debugger's commands, not DCL's (Phase 149, the author's
// hands-on check of subtask 4). The first DBG> has nothing to recall: Up
// draws an empty line, as DCL's does with its buffer empty (unconfirmed
// for the debugger's own; testdata/tt143's C08 for DCL's); the
// up arrow after EXAMINE R2 recalls EXAMINE R2; and back at DCL's prompt
// it recalls DCL's last command, RUN, which no DBG> line displaced.
func TestDebugRecall(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]COUNT.MAR", countLines...)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	const up = "\x1b[A"

	a.Type("MACRO/DEBUG COUNT", "LINK/DEBUG COUNT", "RUN COUNT",
		up, "EXAMINE R2", up, "EXIT", up, "EXIT", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q", err, a.Transcript())
	}

	got := strings.ReplaceAll(a.Transcript(), "\x00", "")

	for _, want := range []struct{ what, text string }{
		{"nothing to recall", "%DEBUG-I-INITIAL, Language: MACRO, Module: COUNT\n\nDBG> \x02\x1b[KDBG> \nDBG> EXAMINE R2\n"},
		{"the debugger's command", "\x1b[KDBG> EXAMINE R2\nCOUNT\\START\\%R2:"},
		{"DCL's command", "\x1b[K$ RUN COUNT\n"},
	} {
		if !strings.Contains(got, want.text) {
			t.Errorf("%s: no %q in:\n%q", want.what, want.text, got)
		}
	}
}

// spinLines is a program that counts in R3 forever, round LOOP.
var spinLines = []string{
	"        .TITLE  SPIN",
	"        .ENTRY  START,^M<>",
	"        CLRL    R3",
	"LOOP:   INCL    R3",
	"        BRB     LOOP",
	"        .END    START",
}

// TestDebugAfterControlY is DEBUG at the Ctrl/Y level (Phase 149, subtask
// 7; the DCL Dictionary's DEBUG/RESUME): a Ctrl/Y interrupts ALICE's
// image, which waits, paused, while DCL reads commands at command level
// 0; CONTINUE lets it go on; after a second Ctrl/Y, DEBUG brings it under
// her debugger, stopped where it was, its registers its own, and a
// breakpoint stops it again; EXIT ends it. The image isn't linked /DEBUG:
// its traceback names its routine, not its labels.
func TestDebugAfterControlY(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]SPIN.MAR", spinLines...)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MACRO/DEBUG SPIN", "LINK SPIN", "RUN SPIN")
	a.Press("\x19")
	a.Type(`WRITE SYS$OUTPUT "PAUSED"`, "CONTINUE")
	a.Press("\x19")
	a.Type("DEBUG", "SHOW CALLS", "SET BREAK START+4", "GO", "EXAMINE R3", "EXIT",
		`WRITE SYS$OUTPUT "ENDED ", $STATUS`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		"\n$ WRITE SYS$OUTPUT \"PAUSED\"\nPAUSED\n$ CONTINUE\n",
		"$ DEBUG\n\n         GOVAX DEBUG\n\n%DEBUG-I-INITIAL, Language: MACRO, Module: SPIN\n\nDBG> SHOW CALLS\n",
		"SPIN\\START",
		"DBG> GO\nbreak at SPIN\\START+4\n",
		"DBG> EXAMINE R3\nSPIN\\START\\%R3:",
		"DBG> EXIT\n$ WRITE SYS$OUTPUT \"ENDED \", $STATUS\nENDED %X1",
		"logged out at",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

// TestDebuggersSideBySide is the phase's multiuser test (docs/planning/
// PHASE-149 - debugger in any process.md, subtask 8). ALICE and BOB debug
// two images at once, each stopped at a breakpoint of their own while the
// other's stops and goes on, and CAROL's commands and an undebugged run
// meanwhile are unaffected. ALICE's breakpoint is in a shareable image
// all three run, SHR's BUMP: it stops ALICE alone, as CAROL's run of the
// same image goes through it to its end. ALICE's EXAMINE of the
// operator's hardware PCB, a kernel-only page of system space, is
// refused, and the operator's SYSDEBUG EXAMINE of the same address reads
// it.
func TestDebuggersSideBySide(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	cmkrnl, _ := corevms.PrivilegeMask("CMKRNL")
	oper := corevms.UserAccount{Name: "OPER", UIC: 0o1<<16 | 0o4, Privileges: cmkrnl}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{oper, alice, bob, carol}})

	// The shareable image SHR, whose BUMP returns its argument plus 1,
	// and MAIN, which returns BUMP(%X10000000) as its status: %X10000001,
	// SS$_NORMAL with its message inhibited. Built at the console, in a
	// directory all may read.
	s.Dispatch("CREATE/DIRECTORY DUA1:[SHR]")
	s.Dispatch("SET SECURITY/PROTECTION=(W:RE) DUA1:[000000]SHR.DIR")
	s.WriteFile("DUA1:[SHR]SHR.MAR",
		"        .TITLE  SHR",
		"        .PSECT  $CODE,PIC,SHR,NOWRT,EXE",
		"        .ENTRY  BUMP,^M<>",
		"        ADDL3   #1,4(AP),R0",
		"        RET",
		"        .END")
	s.WriteFile("DUA1:[SHR]SHR.OPT", "UNIVERSAL=BUMP")
	s.WriteFile("DUA1:[SHR]MAIN.MAR",
		"        .TITLE  MAIN",
		"        .ENTRY  START,^M<>",
		"        PUSHL   #^X10000000",
		"        CALLS   #1,G^BUMP",
		"        RET",
		"        .END    START")
	s.WriteFile("DUA1:[SHR]MAIN.OPT", "DUA1:[SHR]SHR/SHAREABLE")

	for _, cmd := range []string{
		"SET DEFAULT DUA1:[SHR]",
		"MACRO/DEBUG SHR", "LINK/SHAREABLE/DEBUG SHR,SHR/OPTIONS",
		"MACRO/DEBUG MAIN", "LINK/DEBUG MAIN,MAIN/OPTIONS",
		"SET SECURITY/PROTECTION=(W:RE) DUA1:[SHR]*.EXE;*",
		"DEFINE/SYSTEM SHR DUA1:[SHR]SHR.EXE",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	s.WriteFile("DUA1:[BOB]COUNT.MAR", countLines...)

	op, err := s.LoginConsole("OPER")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.Login("CAROL")
	if err != nil {
		t.Fatal(err)
	}

	pcb := fmt.Sprintf("%08X", op.Env.Stacks.PCB)

	stopped := func(l *multitest.Line, at string) func() bool {
		return func() bool { return strings.Contains(l.Transcript(), at) }
	}

	aliceAtBump := stopped(a, "break at routine SHR\\BUMP")
	bobAtLoop := stopped(b, "break at COUNT\\START\\LOOP")

	// ALICE stops in BUMP and waits there until BOB has stopped too, and
	// CAROL has run MAIN through BUMP; BOB waits at LOOP until ALICE has
	// stopped.
	a.Type("RUN/DEBUG DUA1:[SHR]MAIN", "SET IMAGE SHR", "SET BREAK BUMP", "GO")
	a.TypeWhen(func() bool {
		return bobAtLoop() && strings.Contains(c.Transcript(), "CAROL RAN")
	}, "EXAMINE R0")
	a.Type("EXAMINE "+pcb, "GO", "EXIT", `WRITE SYS$OUTPUT "ALICE RAN ", $STATUS`, "LOGOUT")

	b.Type("MACRO/DEBUG COUNT", "LINK/DEBUG COUNT", "RUN COUNT", "SET BREAK LOOP", "GO")
	b.TypeWhen(aliceAtBump, "EXAMINE R2")
	b.Type("CANCEL BREAK/ALL", "GO", "EXIT", `WRITE SYS$OUTPUT "BOB RAN ", $STATUS`, "LOGOUT")

	c.TypeWhen(aliceAtBump, "SHOW TIME")
	c.Type("RUN DUA1:[SHR]MAIN/NODEBUG", `WRITE SYS$OUTPUT "CAROL RAN ", $STATUS`, "LOGOUT")

	op.Type("SET PROCESS/PRIVILEGES=CMKRNL")
	op.TypeWhen(func() bool {
		return strings.Contains(a.Transcript(), "ALICE RAN") && strings.Contains(b.Transcript(), "BOB RAN")
	}, "SYSDEBUG")
	op.Type("EXAMINE "+pcb, "EXIT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\nALICE:\n%s\nBOB:\n%s\nCAROL:\n%s", err, a.Transcript(), b.Transcript(), c.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	for _, check := range []struct {
		who   string
		l     *multitest.Line
		wants []string
	}{
		{"ALICE", a, []string{
			"break at routine SHR\\BUMP",
			"DBG> EXAMINE " + pcb + "\n%DEBUG-E-NOACCESSR, no read access to address " + pcb + "\n",
			"DBG> EXAMINE R0\nSHR\\BUMP\\%R0:   00000000\n",
			"%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'\n",
			"\nALICE RAN %X10000001\n",
		}},
		{"BOB", b, []string{
			"break at COUNT\\START\\LOOP",
			"DBG> EXAMINE R2\nCOUNT\\START\\%R2:        00000005\n",
			"%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'\n",
			"\nBOB RAN %X10000001\n",
		}},
		{"CAROL", c, []string{"$ RUN DUA1:[SHR]MAIN/NODEBUG\n$ WRITE SYS$OUTPUT \"CAROL RAN \", $STATUS\nCAROL RAN %X10000001\n"}},
		{"the operator", op, []string{"SYSDBG> EXAMINE " + pcb + "\n" + pcb + ":"}},
	} {
		got := check.l.Transcript()

		for _, want := range check.wants {
			if !strings.Contains(got, want) {
				t.Errorf("%s's transcript lacks %q:\n%s", check.who, want, got)
			}
		}
	}

	if got := c.Transcript(); strings.Contains(got, "DBG>") || strings.Contains(got, "break at") {
		t.Errorf("CAROL's run stopped:\n%s", got)
	}
}
