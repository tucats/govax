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

// TestSessionProcedureOutputMessages: a session's command procedure run
// with /OUTPUT writes each message once to the file and once to the
// terminal, its SYS$ERROR, as DCL sends a message to both when they
// differ; and a SYS$ERROR of NL: keeps the terminal's copy away. Found by
// the Phase 148 probe's rehearsal, where a session's DCL wrote both
// copies to the file: its terminal output is its SYS$OUTPUT, which the
// /OUTPUT file names while the procedure runs.
func TestSessionProcedureOutputMessages(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	const message = "%SYSTEM-F-DEVNOTMOUNT, Device DUA9 not mounted"

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]M.COM", "$ SET NOON", "$ DISMOUNT DUA9:", "$ WRITE SYS$OUTPUT \"DONE\"")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("@M/OUTPUT=M1.LOG", "TYPE M1.LOG", "DEFINE SYS$ERROR NL:", "@M/OUTPUT=M2.LOG", "TYPE M2.LOG")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	transcript := a.Transcript()
	parts := strings.Split(transcript, "$ TYPE ")

	if len(parts) != 3 {
		t.Fatalf("want two TYPEs:\n%s", transcript)
	}

	run1, log1 := parts[0][strings.LastIndex(parts[0], "$ @M/OUTPUT=M1.LOG"):], parts[1]
	run2 := log1[strings.Index(log1, "$ @M/OUTPUT=M2.LOG"):]
	log1 = log1[:strings.Index(log1, "$ DEFINE")]

	for _, c := range []struct {
		what, text string
		want       int
	}{
		{"the terminal, running the procedure", run1, 1},
		{"its /OUTPUT file", log1, 1},
		{"the terminal, with SYS$ERROR NL:", run2, 0},
		{"the second /OUTPUT file", parts[2], 1},
	} {
		if got := strings.Count(c.text, message); got != c.want {
			t.Errorf("%s has the message %d times, want %d:\n%s", c.what, got, c.want, transcript)
		}
	}
}
