package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// EDT's key reads (docs/planning/PHASE-169 - EDT screen.md, subtask 2):
// one key at a time, unechoed, at a session's terminal and at the driven
// console, the other processes running while EDT waits.

// edtKeyReadsScript is the key reads' script, the same at either
// terminal, in hardcopy change mode, whose DEFK and HELP read keys: DEFK
// takes Up, an escape sequence, whole; DEFK takes HELP's H, and ELP,
// left typed ahead, is the next command, as on VMS (testdata/edt168b's
// X01; LETTER.TXT is missing, so it errs as in an empty buffer); HELP
// reads keys until the space bar; a Ctrl/C at DEFK's key read is echoed
// Cancel and ends it, "CTRL/C ignored" after; a Ctrl/Y there gives DCL's
// Ctrl/Y level, and CONTINUE ends the read.
const edtKeyReadsScript = `
	WAIT INPUT
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	TYPE "SET TERMINAL HCPY"
	WAIT INPUT
	TYPE "CHANGE"
	WAIT INPUT
	TYPE "DEFK"
	WAIT "Press the key you wish to define"
	WAIT INPUT
	KEY UP
	WAIT "That key is not definable"
	WAIT INPUT
	TYPE "DEFK"
	WAIT "Press the key you wish to define"
	WAIT INPUT
	TYPE "HELP"
	WAIT "C*ELP"
	WAIT INPUT
	TYPE "HELP"
	WAIT INPUT
	TYPE "a"
	WAIT INPUT
	KEY SPACE
	WAIT INPUT
	TYPE "DEFK"
	WAIT "Press the key you wish to define"
	WAIT INPUT
	KEY CTRL/C
	WAIT "CTRL/C ignored"
	WAIT INPUT
	TYPE "DEFK"
	WAIT "Press the key you wish to define"
	WAIT INPUT
	KEY CTRL/Y
	WAIT "$ "
	WAIT INPUT
	TYPE "CONTINUE"
	WAIT INPUT
	TYPE "EX"
	WAIT INPUT
	TYPE "QUIT"
	WAIT "$ "
	WAIT INPUT
	TYPE "LOGOUT"
	WAIT END
`

// checkEDTKeyReads checks the key reads' script's capture.
func checkEDTKeyReads(t *testing.T, r *termscript.Result) {
	t.Helper()

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	out := decodeCapture(t, r.Capture)

	for _, want := range []string{
		"\r\n\a" + "That key is not definable", // DEFK's answer to Up, which isn't echoed
		"\rC*ELP\r\n",                          // HELP's H the key, ELP typed ahead, echoed after the prompt
		" Cancel ",                             // the driver's echo of a Ctrl/C EDT takes
		" Interrupt ",                          // and of a Ctrl/Y
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the output:\n%s", want, r.Capture)
		}
	}

	// A key read echoes nothing: not Up, nor HELP's a (TYPE types it and
	// Return, two keys).
	if got := decodeCapture(t, afterStatement(r.Capture, "KEY UP")); strings.Contains(got, "\x1b[A") {
		t.Errorf("after KEY UP: %q echoes the key", got)
	}

	if got := decodeCapture(t, afterStatement(r.Capture, `TYPE "a"`)); strings.HasPrefix(got, "a") {
		t.Errorf(`after TYPE "a": %q echoes the key`, got)
	}

	// HELP's line mode message for each key but the space bar: when HELP
	// starts, then for a and for Return.
	if n := strings.Count(out, "Help file could not be opened"); n != 3 {
		t.Errorf("HELP's message written %d times, want 3:\n%s", n, r.Capture)
	}
}

// TestEDTKeyReadsSession is the key reads' script at a user's terminal:
// EDT in a session's DCL (the subprocess CLI's reads).
func TestEDTKeyReadsSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	checkEDTKeyReads(t, l.RunScript(edtKeyReadsScript))
}

// TestEDTKeyReadsConsole is the key reads' script at single-user govax's
// driven console: EDT in process 1's DCL.
func TestEDTKeyReadsConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	checkEDTKeyReads(t, s.RunScript(edtKeyReadsScript))
}
