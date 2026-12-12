package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// A Ctrl/C in a long TYPE (docs/planning/PHASE-167 - EDT line mode.md,
// subtask 2; testdata/edt167's N01). EDT's output waits at the terminal's
// output queue as an image's does, so a Ctrl/C typed while it scrolls
// comes while EDT is still writing: TYPE stops, and EDT says "Aborted by
// CTRL/C". The script holds the output with Ctrl/S, so that EDT is still
// writing when the Ctrl/C comes, whatever the host's speed.

// bigLines is the long file's lines: far more than the output queue holds.
func bigLines() []string {
	lines := make([]string, 3000)
	for i := range lines {
		lines[i] = fmt.Sprintf("big file line %d", i+1)
	}

	return lines
}

// edtAbortScript types TYPE WHOLE on file with the output stopped, then
// Ctrl/C, then lets the output go.
func edtAbortScript(file string) string {
	return `
	WAIT INPUT
	TYPE "EDIT/EDT ` + file + `"
	WAIT INPUT
	KEY CTRL/S
	TYPE "TYPE WHOLE"
	SLEEP 1
	KEY CTRL/C
	KEY CTRL/Q
	WAIT INPUT
	TYPE "TYPE ."
	WAIT INPUT
	TYPE "QUIT"
	WAIT INPUT
	TYPE "LOGOUT"
	WAIT END
`
}

// checkEDTAbort checks the abort script's capture.
func checkEDTAbort(t *testing.T, r *termscript.Result) {
	t.Helper()

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	out := decodeCapture(t, r.Capture)

	for _, want := range []string{
		" Cancel ",                     // the driver's echo
		"\r\nAborted by CTRL/C\r\n\r*", // EDT's message, and its prompt
		"TYPE .\r\n\r    1       big file line 1\r\n", // the range's first is current
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the output:\n%s", want, r.Capture)
		}
	}

	if strings.Contains(out, "big file line 3000") {
		t.Errorf("TYPE wasn't stopped:\n%s", r.Capture)
	}

	if strings.Contains(out, "CTRL/C ignored") {
		t.Errorf("the Ctrl/C came after TYPE:\n%s", r.Capture)
	}
}

// TestEDTTypeAbortedSession is the abort at a user's terminal.
func TestEDTTypeAbortedSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]BIG.TXT", bigLines()...)

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	checkEDTAbort(t, l.RunScript(edtAbortScript("BIG.TXT")))
}

// TestEDTTypeAbortedConsole is the abort at single-user govax's driven
// console, EDT in process 1's DCL.
func TestEDTTypeAbortedConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})
	s.WriteFile("DUA1:[000000]BIG.TXT", bigLines()...)

	checkEDTAbort(t, s.RunScript(edtAbortScript("DUA1:[000000]BIG.TXT")))
}
