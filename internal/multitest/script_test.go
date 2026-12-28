package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// TestRunScriptConsole is the phase doc's Decision 10 example
// (docs/planning/PHASE-165 - terminal scripts.md): a script at the
// console's driven line, SHOW TERMINAL's answer waited for, and the
// session ended by LOGOUT.
func TestRunScriptConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})
	r := s.RunScript(`
		WAIT INPUT
		TYPE "SHOW TERMINAL"
		WAIT "Device_Type: VT100"
		WAIT INPUT
		EXPECT SCREEN "Device_Type: VT100"
		TYPE "LOGOUT"
		WAIT END
	`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if !strings.Contains(r.Capture, "# 3 TYPE \"SHOW TERMINAL\"\n| SHOW TERMINAL\n") {
		t.Errorf("capture:\n%s", r.Capture)
	}
}

// TestRunScriptCases runs a script's chosen case at the console
// (docs/planning/PHASE-176 - script language.md, Decision 6): SETUP runs
// first, so the case finds the symbol it set; the case not chosen is
// noted as skipped and its command never typed.
func TestRunScriptCases(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})
	r := s.RunScriptWith(`SETUP
    WAIT INPUT
    TYPE "X = ""SET UP"""
END SETUP
CASE C01 "one"
    WAIT INPUT
    TYPE "WRITE SYS$OUTPUT ""ONE"""
    WAIT INPUT
    EXPECT "ONE"
END CASE
CASE C02 "two"
    WAIT INPUT
    TYPE "WRITE SYS$OUTPUT X"
    WAIT INPUT
    EXPECT "SET UP"
END CASE
WAIT INPUT
TYPE "LOGOUT"
WAIT END
`, termscript.Selection{Cases: "C02"})

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if len(r.Cases) != 2 || r.Cases[0].Outcome != termscript.Skipped || r.Cases[1].Outcome != termscript.Passed {
		t.Errorf("cases %v", r.Cases)
	}

	// The capture's notes of the statements, without the session's
	// output between them: the prompt comes when it comes, and on a slow
	// host it came between the skipped case's note and SETUP's.
	var notes strings.Builder

	for line := range strings.Lines(r.Capture) {
		if strings.HasPrefix(line, "# ") {
			notes.WriteString(line)
		}
	}

	for _, want := range []string{"# 5 CASE C01 \"one\" skipped\n# 1 SETUP\n", "# 16 END CASE C02 passed\n", "# 2 cases: 1 passed, 1 skipped\n"} {
		if !strings.Contains(notes.String(), want) {
			t.Errorf("the capture's notes lack %q:\n%s", want, r.Capture)
		}
	}

	if strings.Contains(r.Capture, "ONE") {
		t.Errorf("the skipped case's command was typed:\n%s", r.Capture)
	}
}

// TestRunScriptConsoleHangsUp: a script that ends with the session still
// going hangs the console's line up, which ends the console's loop, as
// govax's --script does; a failed WAIT is in the Result.
func TestRunScriptConsoleHangsUp(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})
	r := s.RunScript(`
		WAIT INPUT
		WAIT "never written" TIMEOUT 0.2
	`)

	want := []termscript.Failure{{Line: 3, Reason: `"never written" not seen within 0.2 seconds`}}
	if len(r.Failures) != 1 || r.Failures[0] != want[0] {
		t.Errorf("failures %v, want %v", r.Failures, want)
	}

	if !s.ConsoleLine().HungUp() {
		t.Error("the line wasn't hung up")
	}
}

// TestLineRunScript is a script at a user's line: the session's commands
// typed when it waits for them, its output checked, and LOGOUT ending it
// (the line hung up). TestSystemMode runs it again with the system loop.
func TestLineRunScript(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	r := l.RunScript(`
		WAIT INPUT
		TYPE "WRITE SYS$OUTPUT ""HI "", F$GETJPI("""",""USERNAME"")"
		WAIT INPUT
		EXPECT "HI ALICE"
		TYPE "LOGOUT"
		WAIT END
	`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if !strings.Contains(r.Capture, "| <CR>HI ALICE") || !strings.Contains(r.Capture, "logged out at") {
		t.Errorf("capture:\n%s", r.Capture)
	}
}

// TestLineScriptsInTurn: a Line's session goes on after a script that
// doesn't end it, so a second script picks up where the first left off.
func TestLineScriptsInTurn(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	r := l.RunScript(`
		WAIT INPUT
		TYPE "X = 41"
		WAIT INPUT
	`)
	if !r.OK() {
		t.Fatalf("first: %v\n%s", r.Failures, r.Capture)
	}

	r = l.RunScript(`
		TYPE "WRITE SYS$OUTPUT X + 1"
		WAIT "42"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)
	if !r.OK() {
		t.Fatalf("second: %v\n%s", r.Failures, r.Capture)
	}
}

// TestDriveScreen is a Go test calling the steps itself (Drive) and
// reading the screen model: a program's cursor addressing, drawn by DCL
// with an escape character, is where the screen says.
func TestDriveScreen(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})

	var row5 string

	r := s.Drive(func(sess *termscript.Session) error {
		for _, cmd := range []string{
			`E[0,8] = 27`,
			`WRITE SYS$OUTPUT E, "[2J", E, "[5;10HMIDDLE", E, "[1;1H"`,
		} {
			if err := sess.WaitInput(termscript.DefaultTimeout); err != nil {
				return err
			}

			if err := sess.Type(cmd); err != nil {
				return err
			}
		}

		if err := sess.WaitInput(termscript.DefaultTimeout); err != nil {
			return err
		}

		row5 = sess.ScreenModel().Row(5)

		// WRITE ends its line with CR LF after the cursor went home, and
		// the prompt follows on row 2.
		if err := sess.ExpectCursor(2, 3); err != nil {
			return err
		}

		return sess.Type("LOGOUT")
	})

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	if want := "         MIDDLE"; !strings.HasPrefix(row5, want) {
		t.Errorf("row 5 %q, want it to start %q", row5, want)
	}
}

// TestCompareCaptureFile: a capture compared with an expected one,
// checked line by line by hand (testdata/script165/README.md), and the
// comparison's report when they differ.
func TestCompareCaptureFile(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true})
	r := s.RunScript(`! The console's dialog for TestCompareCaptureFile.
WAIT INPUT
TYPE "WRITE SYS$OUTPUT ""ONE"""
WAIT INPUT
CAPTURE OFF
TYPE "WRITE SYS$OUTPUT ""LEFT OUT"""
WAIT INPUT
CAPTURE ON
SEND "WRITE SYS$OUTPUT 1+1<CR>"
WAIT INPUT
TYPE "LOGOUT"
WAIT END
`)

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	want := filepath.Join("..", "..", "testdata", "script165", "compare.capture")
	multitest.CompareCapture(t, r.Capture, want)

	// A changed line is caught.
	data, err := os.ReadFile(want)
	if err != nil {
		t.Fatal(err)
	}

	changed := strings.Replace(string(data), "| <CR>ONE", "| <CR>TWO", 1)
	if err := termscript.CompareCapture(r.Capture, changed); err == nil || !strings.Contains(err.Error(), "- | <CR>TWO\n") {
		t.Errorf("a changed line not caught: %v", err)
	}
}

// TestKeypadScript is the full-screen check before EDT exists
// (docs/planning/PHASE-165 - terminal scripts.md, subtask 9):
// testdata/script165's KEYPAD.MAR draws a screen with a scrolling
// region, cursor addressing, reverse video, and the keypad in
// application mode, and shows each key it reads with a $QIO read that
// neither echoes nor takes an escape sequence for data; keypad.script
// drives it with KEY and checks each screen, worked out by hand, with
// EXPECT SCREEN and EXPECT CURSOR.
func TestKeypadScript(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "script165")

	source, err := os.ReadFile(filepath.Join(dir, "keypad.mar"))
	if err != nil {
		t.Fatal(err)
	}

	script, err := os.ReadFile(filepath.Join(dir, "keypad.script"))
	if err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})
	s.WriteFile("DUA1:[000000]KEYPAD.MAR", strings.Split(strings.TrimRight(string(source), "\n"), "\n")...)

	r := s.RunScript(string(script))
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}
}

// TestSyncTypeFile runs a script written for any VMS (SYNC on DCL's
// prompt, a host file typed into CREATE with TYPE FILE) at govax twice,
// each on a fresh system, and checks the captures are the same: on govax
// SYNC is WAIT INPUT, and each line of a TYPE FILE is typed when CREATE
// reads (docs/planning/PHASE-176 - script language.md, Decisions 7 and
// 11).
func TestSyncTypeFile(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// CREATE at the console writes a host file in the directory govax
	// runs in.
	t.Chdir(t.TempDir())

	file := filepath.Join(t.TempDir(), "lines.txt")
	if err := os.WriteFile(file, []byte("alpha\nbeta <gamma>\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	src := `SYNC "<NUL>$ "
TYPE "CREATE T.TXT"
TYPE FILE "` + file + `"
SYNC QUIET 1
KEY CTRL/Z
SYNC "<NUL>$ "
TYPE "TYPE T.TXT"
SYNC "<NUL>$ "
`

	var captures []string

	for range 2 {
		s := multitest.New(t, multitest.Options{DrivenConsole: true})

		r := s.RunScript(src)
		if !r.OK() {
			t.Fatalf("%v\n%s", r.Failures, r.Capture)
		}

		captures = append(captures, r.Capture)
	}

	if captures[0] != captures[1] {
		t.Errorf("the captures differ:\n%s\n---\n%s", captures[0], captures[1])
	}

	for _, want := range []string{`# 3.2 TYPE "beta <LT>gamma>"`, "| <CR>alpha\n| beta <LT>gamma>\n"} {
		if !strings.Contains(captures[0], want) {
			t.Errorf("capture lacks %q:\n%s", want, captures[0])
		}
	}
}
