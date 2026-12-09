package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// refusedCommands are the commands a multiuser system refuses in every
// session (docs/planning/PHASE-145 - the system loop.md, Decision 6), and
// the name each refusal gives (ASSEMBLE is ASM's abbreviation). VMINIT,
// GO, and CALL never reach the refusal in a session: VMINIT isn't a verb
// of a session's DCL, and GO and CALL are DCL's own (GOTO's and GOSUB's
// abbreviation, and CALL of a subroutine).
var refusedCommands = []struct{ command, name string }{
	{"ASM", "ASM"},
	{"ASSEMBLE X.MAR", "ASM"},
	{"INITIALIZE/MEMORY", "INITIALIZE"},
	{"INITIALIZE/VAX", "INITIALIZE"},
	{"SET QUANTUM 1000", "SET"},
}

// TestMultiuserRefusals: each command that works the machine itself, or
// makes the system again, is refused with GOVAX-E-NOTMULTI in the
// operator's session and a user's alike, and the session goes on.
func TestMultiuserRefusals(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	for _, l := range []*multitest.Line{op, a} {
		for _, rc := range refusedCommands {
			l.Type(rc.command)
		}

		// DEBUG is the session's own debugger's: with no image
		// interrupted, nothing happens (Phase 149, Decision 11).
		l.Type("DEBUG", `WRITE SYS$OUTPUT "STILL HERE"`, "LOGOUT")
	}

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), a.Transcript())
	}

	for _, l := range []*multitest.Line{op, a} {
		got := l.Transcript()

		for _, rc := range refusedCommands {
			want := "$ " + rc.command + "\n%GOVAX-E-NOTMULTI, " + rc.name + " is not available in multiuser mode\n"
			if !strings.Contains(got, want) {
				t.Errorf("%s: no refusal of %s:\n%s", l.Terminal().Device(), rc.command, got)
			}
		}

		if !strings.Contains(got, "$ DEBUG\n$ WRITE") {
			t.Errorf("%s: DEBUG did something:\n%s", l.Terminal().Device(), got)
		}

		if !strings.Contains(got, "\nSTILL HERE\n") {
			t.Errorf("%s: the session didn't go on after the refusals:\n%s", l.Terminal().Device(), got)
		}
	}
}

// TestMultiuserDebugImage: an image linked /DEBUG runs under the
// session's own debugger in a multiuser system (Phase 149, subtask 4):
// DBG> at the session's terminal, GO running the image to its end, and
// EXIT back to DCL, RUN's status the image's.
func TestMultiuserDebugImage(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]QUIET.MAR",
		"        .TITLE  QUIET",
		"        .ENTRY  START,^M<>",
		"        MOVL    #1,R0",
		"        RET",
		"        .END    START")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("MACRO/DEBUG QUIET", "LINK/DEBUG QUIET", "RUN QUIET", "GO", "EXIT", `WRITE SYS$OUTPUT "RAN ", $STATUS`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		"%DEBUG-I-INITIAL, Language: MACRO, Module: QUIET\n",
		"DBG> GO\n%DEBUG-I-EXITSTATUS, is '%SYSTEM-S-NORMAL, normal successful completion'\n",
		"DBG> EXIT\n",
		"\nRAN %X10000001\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}
