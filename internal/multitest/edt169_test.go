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

	// HELP's keypad diagram when it starts and for Return, and GOLD A's
	// page for a (EDTHELP.HLB, Phase 171).
	if n := strings.Count(out, "Press a key for help on that key."); n != 2 {
		t.Errorf("HELP's diagram written %d times, want 2:\n%s", n, r.Capture)
	}

	if n := strings.Count(out, "TAB COMPUTE  (GOLD A)"); n != 1 {
		t.Errorf("GOLD A's page written %d times, want 1:\n%s", n, r.Capture)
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

// sizesScript resizes the terminal (termscript's SET SIZE, subtask 3):
// the terminal's width and page follow, and so does EDT's screen, which
// SHOW SCREEN shows in line mode.
const sizesScript = `
	WAIT INPUT
	SET SIZE 132 50
	TYPE "WRITE SYS$OUTPUT F$GETDVI(""TT"",""DEVBUFSIZ""), ""x"", F$GETDVI(""TT"",""TT_PAGE"")"
	WAIT "132x50"
	WAIT INPUT
	SET SIZE 100 30
	TYPE "WRITE SYS$OUTPUT F$GETDVI(""TT"",""DEVBUFSIZ""), ""x"", F$GETDVI(""TT"",""TT_PAGE"")"
	WAIT "100x30"
	WAIT INPUT
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	TYPE "SHOW SCREEN"
	WAIT "100"
	WAIT INPUT
	TYPE "QUIT"
	WAIT INPUT
	EXPECT CURSOR 30 3
	TYPE "LOGOUT"
	WAIT END
`

// TestScriptSizesSession is sizesScript at a user's terminal.
func TestScriptSizesSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	checkSizes(t, l.RunScript(sizesScript))
}

// TestScriptSizesConsole is sizesScript at single-user govax's driven
// console.
func TestScriptSizesConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	checkSizes(t, s.RunScript(sizesScript))
}

// checkSizes checks sizesScript's run: nothing failed, the screen model
// ended at 100 × 30, and EDT's leaving sequence addressed row 30, the
// terminal's last.
func checkSizes(t *testing.T, r *termscript.Result) {
	t.Helper()

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if c, rows := r.Screen.Size(); c != 100 || rows != 30 {
		t.Errorf("screen %d x %d", c, rows)
	}

	if out := decodeCapture(t, r.Capture); !strings.Contains(out, "\x1b[30H") {
		t.Errorf("no ESC [30H in EDT's leaving:\n%s", r.Capture)
	}
}

// screenScript is nokeypad mode on the screen at a govax terminal
// (subtask 5): CHANGE draws the window, keys typed at row 23 echo there,
// I's insert state takes text until Ctrl/Z, a Ctrl/C stops a typed line
// and throws away the key after one at an empty line (subtask 7), EXT's
// longer output waits for a key, Ctrl/Y and CONTINUE leave DCL's lines
// until REF, EX goes back to line mode, and QUIT leaves.
const screenScript = `
	WAIT INPUT
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	TYPE "SET NOKEYPAD"
	WAIT INPUT
	TYPE "CHANGE"
	WAIT INPUT
	EXPECT SCREEN "[EOB]" ROW 1
	EXPECT CURSOR 1 1
	TYPE "I"
	WAIT INPUT
	EXPECT SCREEN "I" ROW 23
	SEND "Hello"
	WAIT INPUT
	KEY RETURN
	WAIT INPUT
	SEND "world"
	WAIT INPUT
	KEY CTRL/Z
	WAIT INPUT
	EXPECT SCREEN "Hello" ROW 1
	EXPECT SCREEN "world" ROW 2
	EXPECT SCREEN "[EOB]" ROW 3
	EXPECT CURSOR 2 6
	TYPE "XYZ"
	WAIT INPUT
	EXPECT SCREEN "Invalid subcommand" ROW 24
	SEND "4C"
	WAIT INPUT
	KEY CTRL/C
	WAIT INPUT
	SEND "L"
	WAIT INPUT
	KEY RETURN
	WAIT INPUT
	EXPECT CURSOR 2 6
	EXPECT SCREEN "world" ROW 2
	KEY CTRL/C
	WAIT INPUT
	SEND "L"
	WAIT INPUT
	EXPECT SCREEN "CTRL/C ignored" ROW 24
	EXPECT CURSOR 2 6
	KEY RETURN
	WAIT INPUT
	TYPE "EXT TYPE WHOLE"
	WAIT INPUT
	EXPECT SCREEN "Press return to continue" ROW 24
	KEY SPACE
	WAIT INPUT
	EXPECT SCREEN "Hello" ROW 1
	EXPECT CURSOR 1 1
	KEY CTRL/Y
	WAIT "$ "
	WAIT INPUT
	TYPE "CONTINUE"
	WAIT INPUT
	TYPE "REF"
	WAIT INPUT
	EXPECT SCREEN "Hello" ROW 1
	EXPECT SCREEN "world" ROW 2
	EXPECT CURSOR 1 1
	TYPE "EX"
	WAIT INPUT
	EXPECT SCREEN "*" ROW 24
	TYPE "QUIT"
	WAIT INPUT
	EXPECT CURSOR 24 3
	TYPE "LOGOUT"
	WAIT END
`

// TestEDTScreenSession is the screen script at a user's terminal.
func TestEDTScreenSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	if r := l.RunScript(screenScript); !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}
}

// TestEDTScreenConsole is the screen script at the driven console.
func TestEDTScreenConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	if r := s.RunScript(screenScript); !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}
}

// screenSizesScript is the screen at other sizes (Decision 12): at 132 by
// 50 the window is 48 rows, SET CURSOR 16:32, the command and message rows
// 49 and 50, and 132 columns wide; at 100 by 30, 28 rows, 9:18, and 100
// columns, a width with no DECCOLM.
const screenSizesScript = `
	WAIT INPUT
	SET SIZE 132 50
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	TYPE "SET NOKEYPAD"
	WAIT INPUT
	TYPE "CHANGE"
	WAIT INPUT
	TYPE "I"
	WAIT INPUT
	SEND "a line of text that runs past the eightieth column of the screen, as a screen 132 wide shows whole"
	WAIT INPUT
	KEY CTRL/Z
	WAIT INPUT
	EXPECT SCREEN "as a screen 132 wide shows whole" ROW 1
	EXPECT SCREEN "[EOB]" ROW 2
	TYPE "XYZ"
	WAIT INPUT
	EXPECT SCREEN "XYZ" ROW 49
	EXPECT SCREEN "Invalid subcommand" ROW 50
	EXPECT CURSOR 1 99
	TYPE "EXT SHOW CURSOR"
	WAIT INPUT
	EXPECT SCREEN "16:32" ROW 50
	TYPE "QUIT"
	WAIT INPUT
	EXPECT CURSOR 50 3
	SET SIZE 100 30
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	TYPE "SET NOKEYPAD"
	WAIT INPUT
	TYPE "CHANGE"
	WAIT INPUT
	TYPE "EXT SHOW CURSOR"
	WAIT INPUT
	EXPECT SCREEN "9:18" ROW 30
	EXPECT SCREEN "EXT SHOW CURSOR" ROW 29
	EXPECT SCREEN "[EOB]" ROW 1
	TYPE "QUIT"
	WAIT INPUT
	EXPECT CURSOR 30 3
	TYPE "LOGOUT"
	WAIT END
`

// TestEDTScreenSizes is the sizes' script at a user's terminal.
func TestEDTScreenSizes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	if r := l.RunScript(screenSizesScript); !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}
}
