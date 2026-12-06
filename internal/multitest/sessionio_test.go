package multitest_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// tenLines makes DUA1:[ALICE]TEN.TXT, lines L1 to L10.
func tenLines(s *multitest.System) {
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = "L" + strconv.Itoa(i+1)
	}

	s.WriteFile("DUA1:[ALICE]TEN.TXT", lines...)
}

// TestSessionTypePage: a session's TYPE/PAGE pages by its own terminal's
// page length (SET TERMINAL/PAGE) and reads its "Press RETURN" replies
// from its own terminal (docs/planning/PHASE-146 - commands in Go.md,
// Decision 5): with a page of 5 lines, a screen is 4 of the file's lines
// and the prompt, and the whole file is shown after two Returns.
func TestSessionTypePage(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	tenLines(s)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET TERMINAL/PAGE=5", "TYPE/PAGE TEN.TXT", "", "", `WRITE SYS$OUTPUT "AFTER"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	_, shown, ok := strings.Cut(got, "$ TYPE/PAGE TEN.TXT\n")
	if !ok {
		t.Fatalf("no TYPE/PAGE in the transcript:\n%s", got)
	}

	shown, _, _ = strings.Cut(shown, "$ WRITE")

	want := "L1\nL2\nL3\nL4\nPress RETURN to continue\nL5\nL6\nL7\nL8\nPress RETURN to continue\nL9\nL10\n"
	if !strings.HasSuffix(strings.TrimLeft(shown, "\n"), want) || !strings.Contains(got, "\nAFTER\n") {
		t.Errorf("TYPE/PAGE showed\n%q\nwant\n%q\nin:\n%s", shown, want, got)
	}
}

// TestSessionTypePageCtrlZ: a Ctrl/Z typed at the session's "Press RETURN"
// ends the display, and the session goes on.
func TestSessionTypePageCtrlZ(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	tenLines(s)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET TERMINAL/PAGE=5", "TYPE/PAGE TEN.TXT", "\x1a", `WRITE SYS$OUTPUT "AFTER"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	if !strings.Contains(got, "L4\n") || strings.Contains(got, "L5\n") {
		t.Errorf("TYPE/PAGE didn't end at the first screen's Ctrl/Z:\n%s", got)
	}

	if !strings.Contains(got, "\nAFTER\n") {
		t.Errorf("the session didn't go on:\n%s", got)
	}
}
