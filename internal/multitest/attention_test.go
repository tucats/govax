package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// interrupt is the driver's echo of Ctrl/C and Ctrl/Y on a VT100, with
// the transcript's carriage returns taken out.
const interrupt = "\x1b7\x1b[7m Interrupt \x1b[m\x1b8\n"

// TestSessionControlY is Ctrl/Y at a session's terminal, taken by the
// session's DCL: at the prompt, the line typed so far is dropped and the
// prompt comes again (VMS 7.1's echo, testdata/tt143's case A22); in a
// procedure's WAIT, the Ctrl/Y level, whose EXIT ends the procedure; and
// in an image that loops, the image ends and DCL goes on.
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
		"$ W \"y\n" + interrupt + "\n$ @W\n",
		"@W\n\n" + interrupt + "$ EXIT\n",
		"$ RUN LOOP\n\n" + interrupt + "$ WRITE",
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
