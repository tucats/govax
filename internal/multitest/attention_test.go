package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// interrupt is the driver's echo of Ctrl/C and Ctrl/Y on a VT100, with
// the transcript's carriage returns taken out: a blank row follows it, as
// on VMS V7.1, whose prompt after it started with a line feed
// (testdata/mu151's T08).
const interrupt = "\x1b7\x1b[7m Interrupt \x1b[m\x1b8\n\n"

// TestSessionKeyBeforeCommand: Ctrl/C or Ctrl/Y typed at a session's
// terminal straight after a command's Return, before DCL has read the
// line, is that command's. The terminal echoes Interrupt for it, and the
// command doesn't then run on as if nothing had been typed: an image
// that loops is interrupted as it begins (also when the RUN was typed at
// the Ctrl/Y level, an image's or a procedure's), a WAIT ends, and a
// procedure is at its Ctrl/Y level. The key doesn't reach past its
// command: the command after it runs.
func TestSessionKeyBeforeCommand(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]W.COM",
		`$ WAIT 0:5:0`,
		`$ WRITE SYS$OUTPUT "AFTER THE WAIT"`)
	s.WriteFile("DUA1:[ALICE]R.COM",
		`$ RUN LOOP`,
		`$ WRITE SYS$OUTPUT "AFTER THE IMAGE"`)
	s.WriteFile("DUA1:[ALICE]LOOP.MAR",
		"        .TITLE  LOOP",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// A line that ends in a control character is typed as it is: the
	// Return and the key are typed together.
	l.Type("MACRO LOOP", "LINK LOOP", "RUN LOOP\r\x03")
	l.Type(`WRITE SYS$OUTPUT "BACK ONE"`, "RUN LOOP\r\x19")
	l.Type(`WRITE SYS$OUTPUT "BACK TWO"`, "STOP", "WAIT 0:5:0\r\x19")
	l.Type(`WRITE SYS$OUTPUT "BACK THREE"`, "@W\r\x19")
	l.Type("EXIT", `WRITE SYS$OUTPUT "BACK FOUR"`, "@W")
	l.Press("\x19")
	l.Type("RUN LOOP\r\x03")
	l.Type(`WRITE SYS$OUTPUT "BACK FIVE"`, "STOP", "@R")
	l.Press("\x19")
	l.Type("RUN LOOP\r\x03")
	l.Type(`WRITE SYS$OUTPUT "BACK SIX"`, "STOP", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q", err, l.Transcript())
	}

	got := l.Transcript()

	for _, want := range []string{
		"$ RUN LOOP\n" + interrupt + "$ WRITE SYS$OUTPUT \"BACK ONE\"\nBACK ONE\n",
		"$ RUN LOOP\n" + interrupt + "$ WRITE SYS$OUTPUT \"BACK TWO\"\nBACK TWO\n$ STOP\n",
		"$ WAIT 0:5:0\n" + interrupt + "$ WRITE SYS$OUTPUT \"BACK THREE\"\nBACK THREE\n",
		"$ @W\n" + interrupt + "$ EXIT\n$ WRITE SYS$OUTPUT \"BACK FOUR\"\nBACK FOUR\n",
		"$ @W\n" + interrupt + "$ RUN LOOP\n" + interrupt + "$ WRITE SYS$OUTPUT \"BACK FIVE\"\nBACK FIVE\n$ STOP\n",
		"$ @R\n" + interrupt + "$ RUN LOOP\n" + interrupt + "$ WRITE SYS$OUTPUT \"BACK SIX\"\nBACK SIX\n$ STOP\n",
		"logged out at",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the transcript lacks %q", want)
		}
	}

	if strings.Contains(got, "AFTER THE WAIT") || strings.Contains(got, "AFTER THE IMAGE") {
		t.Error("a procedure went on after its Ctrl/Y level was left")
	}

	if t.Failed() {
		t.Logf("transcript:\n%q", got)
	}
}

// TestSessionControlY is Ctrl/Y at a session's terminal, taken by the
// session's DCL: at the prompt, the line typed so far is dropped and the
// prompt comes again (VMS 7.1's echo, testdata/tt143's case A22); in a
// procedure's WAIT, the Ctrl/Y level, whose EXIT ends the procedure; and
// in an image that loops, the Ctrl/Y level at command level 0, the image
// paused while a command of DCL's own runs, and LOGOUT ending it.
func TestSessionControlY(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]W.COM",
		`$ WAIT 0:5:0`,
		`$ WRITE SYS$OUTPUT "AFTER THE WAIT"`)
	s.WriteFile("DUA1:[ALICE]LOOP.MAR",
		"        .TITLE  LOOP",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	l.Type("W \"y\x19")
	l.Type("@W")
	l.Press("\x19")
	l.Type("EXIT", "MACRO LOOP", "LINK LOOP", "RUN LOOP")
	l.Press("\x19")
	l.Type(`WRITE SYS$OUTPUT "BACK AT THE PROMPT"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q", err, l.Transcript())
	}

	got := l.Transcript()

	for _, want := range []string{
		"$ W \"y\n" + interrupt + "$ @W\n",
		"@W\n" + interrupt + "$ EXIT\n",
		"$ RUN LOOP\n" + interrupt + "$ WRITE",
		"BACK AT THE PROMPT\n",
		"logged out at",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the transcript lacks %q", want)
		}
	}

	if strings.Contains(got, "AFTER THE WAIT") {
		t.Error("the procedure went on after EXIT at the Ctrl/Y level")
	}

	if t.Failed() {
		t.Logf("transcript:\n%q", got)
	}
}

// TestSessionNoControlY is SET NOCONTROL=Y in a session: Ctrl/Y at the
// prompt is ignored, neither echoed nor dropping the line typed; SET
// CONTROL=T reaches the session's terminal, and its own setting alone.
func TestSessionNoControlY(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice, bob}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET NOCONTROL=Y", "SET CONTROL=T", "WRITE SYS$OUTPUT \"A\x19B\"", "LOGOUT")
	b.Type("SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q", err, a.Transcript())
	}

	got := a.Transcript()

	if strings.Contains(got, "Interrupt") || !strings.Contains(got, "\nAB\n") {
		t.Errorf("Ctrl/Y after SET NOCONTROL=Y:\n%q", got)
	}

	if !a.Terminal().ControlT() || b.Terminal().ControlT() {
		t.Errorf("Ctrl/T at ALICE's terminal %v, BOB's %v; want true, false", a.Terminal().ControlT(), b.Terminal().ControlT())
	}
}

// TestSessionControlYLevel is the Ctrl/Y level at a session's command
// level 0 (Phase 149, subtask 7): the image a Ctrl/Y interrupted waits,
// paused, while DCL's own commands run; a command that runs an image
// ends it first, then runs; and STOP ends it, $STATUS SS$_NORMAL (VMS
// 7.1, testdata/mode210's Y1: the command before had left %X00010001).
func TestSessionControlYLevel(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]LOOP.MAR",
		"        .TITLE  LOOP",
		"        .ENTRY  START,^M<>",
		"10$:    BRB     10$",
		"        .END    START")
	s.WriteFile("DUA1:[ALICE]QUIET.MAR",
		"        .TITLE  QUIET",
		"        .ENTRY  START,^M<>",
		"        MOVL    #1,R0",
		"        RET",
		"        .END    START")

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	l.Type("MACRO LOOP", "LINK LOOP", "MACRO QUIET", "LINK QUIET", "RUN LOOP")
	l.Press("\x19")
	l.Type(`X = 7`, "RUN QUIET", `WRITE SYS$OUTPUT "QUIET RAN ", $STATUS, " X ", X`, "RUN LOOP")
	l.Press("\x19")
	l.Type("STOP", `WRITE SYS$OUTPUT "STOPPED ", $STATUS`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q", err, l.Transcript())
	}

	got := l.Transcript()

	for _, want := range []string{
		"$ RUN LOOP\n" + interrupt + "$ X = 7\n$ RUN QUIET\n$ WRITE",
		"\nQUIET RAN %X00000001 X 7\n",
		// The WRITE before RUN LOOP left %X00010001, RMS$_NORMAL: STOP's
		// $STATUS is SS$_NORMAL.
		"$ STOP\n$ WRITE SYS$OUTPUT \"STOPPED \", $STATUS\nSTOPPED %X00000001\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the transcript lacks %q", want)
		}
	}

	if t.Failed() {
		t.Logf("transcript:\n%q", got)
	}
}
