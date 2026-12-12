package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The milestone's recovery (docs/planning/PHASE-172 - EDT milestone.md,
// Part A.5, milestone 4): a keypad session over the journal, its line
// hung up partway, recovered by EDIT/EDT/RECOVER and finished, gives the
// file the same keys give typed in one session.

// edt172Source is SORT.FOR's first lines, as testdata/edt172 makes them.
var edt172Source = []string{
	"C     SORT.FOR - sorts a list of numbers",
	"C     A small program for the EDT milestone",
	"      PROGRAM SORT",
	"      INTEGER N, I, J, T",
	"      PARAMETER (N = 10)",
	"      INTEGER LIST(N)",
	"      DATA LIST /42, 7, 19, 3, 88, 51, 26, 64, 15, 30/",
	"C",
	"C     Sort the list into ascending order",
	"      DO 20 I = 1, N - 1",
	"         DO 10 J = I + 1, N",
	"            IF (LIST(J) .LT. LIST(I)) THEN",
	"               T = LIST(I)",
	"               LIST(I) = LIST(J)",
	"               LIST(J) = T",
	"            END IF",
	"   10    CONTINUE",
	"   20 CONTINUE",
}

// The keys of the session, in two halves: the line hangs up between them.
// Each key is typed when the terminal reads.
const (
	edt172FirstHalf = `
		WAIT INPUT
		KEY PF1
		WAIT INPUT
		SEND "3"
		WAIT INPUT
		KEY KP0
		WAIT INPUT
		KEY KPPERIOD
		WAIT INPUT
		KEY KP0 KP0
		WAIT INPUT
		KEY KP6
		WAIT INPUT
		KEY PF1 KP4
		WAIT INPUT
		KEY PF1 KP6
		WAIT INPUT
		KEY PF1 KP5
		WAIT INPUT
		SEND "C     Recovered after a hang-up"
		WAIT INPUT
		KEY RETURN
		WAIT INPUT
		KEY PF1 PF3
		WAIT INPUT
		SEND "LIST"
		WAIT INPUT
		KEY ENTER
		WAIT INPUT
	`
	edt172SecondHalf = `
		KEY PF4
		WAIT INPUT
		KEY DOWN*2
		WAIT INPUT
		KEY PF1 KP2
		WAIT INPUT
		SEND "! the rest deleted"
		WAIT INPUT
		KEY PF1 KP7
		WAIT INPUT
		SEND "S/LIST/ITEMS/ WHOLE"
		WAIT INPUT
		KEY ENTER
		WAIT INPUT
		KEY CTRL/W
		WAIT INPUT
		KEY CTRL/Z
		WAIT INPUT
	`
)

// TestEDT172Recover runs the session whole, then again lost after its
// first half and recovered, and compares the files the two EXITs write.
func TestEDT172Recover(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]SORT.FOR", edt172Source...)

	login := func() *multitest.Line {
		t.Helper()

		l, err := s.Login("ALICE")
		if err != nil {
			t.Fatal(err)
		}

		return l
	}

	run := func(l *multitest.Line, script string) {
		t.Helper()

		if r := l.RunScript(script); !r.OK() {
			t.Fatalf("%v\n%s", r.Failures, r.Capture)
		}
	}

	// The whole session, written to WHOLE.FOR.
	a := login()
	run(a, `
		WAIT INPUT
		TYPE "EDIT/EDT/NOJOURNAL SORT.FOR"
		WAIT INPUT
		TYPE "CHANGE"
		`+edt172FirstHalf+edt172SecondHalf+`
		TYPE "EXIT WHOLE.FOR"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)

	// The same keys, the line hung up after the first half.
	b := login()
	run(b, `
		WAIT INPUT
		TYPE "EDIT/EDT SORT.FOR"
		WAIT INPUT
		TYPE "CHANGE"
		`+edt172FirstHalf)

	b.HangUp()

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if got := s.Dispatch("DIRECTORY/NOHEADING/NOTRAILING DUA1:[ALICE]SORT.JOU"); got != "DUA1:[ALICE]SORT.JOU;1\n" {
		t.Fatalf("the lost session's journal: %q", got)
	}

	// Recovered: the journal replayed, the screen entered again, and the
	// second half typed.
	c := login()
	run(c, `
		WAIT INPUT
		TYPE "EDIT/EDT/RECOVER SORT.FOR"
		WAIT INPUT
		`+edt172SecondHalf+`
		TYPE "EXIT RECOVERED.FOR"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)

	whole := s.Dispatch("TYPE DUA1:[ALICE]WHOLE.FOR")
	recovered := s.Dispatch("TYPE DUA1:[ALICE]RECOVERED.FOR")

	if whole != recovered {
		t.Errorf("the recovered session's file:\n%s\nthe whole session's:\n%s", recovered, whole)
	}

	// The keys did what they say, so the comparison means something.
	for _, want := range []string{"C     Recovered after a hang-up\n", "ITEMS", "! the rest deleted\n"} {
		if !strings.Contains(whole, want) {
			t.Errorf("no %q in the whole session's file:\n%s", want, whole)
		}
	}

	// EXIT deleted the journal.
	if got := s.Dispatch("DIRECTORY/NOHEADING/NOTRAILING DUA1:[ALICE]SORT.JOU"); strings.Contains(got, "SORT.JOU;") {
		t.Errorf("the journal left after EXIT: %q", got)
	}
}
