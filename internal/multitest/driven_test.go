package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDCLOnDrivenTerminal is the four rules of VMS's DCL at a terminal
// that Phase 143's probe saw and that govax's DCL first meets at a
// session's terminal (testdata/tt143/vax/tt143.raw, VMS's bytes with
// their carriage returns and fill characters taken out):
//
//   - A17: a read ended by an escape sequence that is no editing key
//     (PF1, CSI 31~) starts again on a new line, with its prompt and the
//     line typed so far;
//   - A21: Ctrl/Z on an empty line writes Exit and prompts again, and
//     Ctrl/Z after text runs the command, with no end of file after it;
//   - B03: with line editing off, Left ends the read as A17's keys do,
//     and Up still recalls from DCL's buffer;
//   - C07: RECALL text that names no command, no verb, and no symbol is
//     an undefined symbol.
func TestDCLOnDrivenTerminal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	exit := "\x1b7\x1b[7m Exit \x1b[m\x1b8\n"

	l.Type(
		"W :== WRITE SYS$OUTPUT",
		"W \"p\x1bOPq\x1b[31~r\"",
		"\x1a",
		"W \"z\"\x1a",
		"SET TERMINAL/NOLINE_EDITING",
		"W \"ab\x1b[Dc\"",
		"\x1b[A",
		"SET TERMINAL/LINE_EDITING",
		"RECALL ZZZ",
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%q", err, l.Transcript())
	}

	got := strings.ReplaceAll(l.Transcript(), "\x00", "")

	for _, want := range []struct{ id, text string }{
		{"A17", "$ W \"p\n$ W \"pq\n$ W \"pqr\"\npqr\n$ "},
		{"A21 empty", "$ " + exit + "$ "},
		{"A21 text", "$ W \"z\"" + exit + "z\n$ "},
		{"B03 Left", "$ W \"ab\n$ W \"abc\"\nabc\n$ "},
		{"B03 Up", "$ \r\x1b[K$ W \"abc\"\nabc\n$ "},
		{"C07", "$ RECALL ZZZ\n%DCL-W-UNDSYM, undefined symbol - check validity and spelling\n \\ZZZ\\\n$ "},
	} {
		if !strings.Contains(got, strings.ReplaceAll(want.text, "\r", "")) {
			t.Errorf("%s: the transcript lacks\n%q\n", want.id, want.text)
		}
	}

	if t.Failed() {
		t.Logf("transcript:\n%q", got)
	}
}
