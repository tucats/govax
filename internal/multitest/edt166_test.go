package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// EDIT/EDT's command and its terminal (docs/planning/PHASE-166 - EDT plan
// and core.md, subtask 2): EDT's reads at a session's terminal and at the
// driven console, its Ctrl/C, Ctrl/Y, and Ctrl/Z, and its image name.

// edtKeysScript is the keys' script, the same at either terminal: an
// unknown command, a Ctrl/C at the prompt (echoed Cancel, and "CTRL/C
// ignored"), a Ctrl/Y and DCL at its Ctrl/Y level, which shows EDT as the
// image, CONTINUE, three Ctrl/Z to leave, and then a session ended at the
// Ctrl/Y level by STOP, $STATUS success after it.
const edtKeysScript = `
	WAIT INPUT
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	TYPE "FROB"
	WAIT "Unrecognized command"
	WAIT INPUT
	KEY CTRL/C
	WAIT "CTRL/C ignored"
	WAIT INPUT
	KEY CTRL/Y
	WAIT "$ "
	WAIT INPUT
	TYPE "WRITE SYS$OUTPUT F$PARSE(F$GETJPI("""",""IMAGNAME""),,,""NAME"")"
	WAIT "EDT"
	WAIT INPUT
	TYPE "CONTINUE"
	WAIT INPUT
	TYPE "TYPE"
	WAIT "[EOB]"
	WAIT INPUT
	KEY CTRL/Z
	WAIT INPUT
	KEY CTRL/Z
	WAIT INPUT
	KEY CTRL/Z
	WAIT "$ "
	WAIT INPUT
	TYPE "EDIT/EDT LETTER.TXT"
	WAIT INPUT
	KEY CTRL/Y
	WAIT "$ "
	WAIT INPUT
	TYPE "STOP"
	WAIT INPUT
	TYPE "SHOW SYMBOL $STATUS"
	WAIT "$STATUS =="
	WAIT INPUT
	TYPE "LOGOUT"
	WAIT END
`

// checkEDTKeys checks the keys' script's capture.
func checkEDTKeys(t *testing.T, r *termscript.Result) {
	t.Helper()

	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	out := decodeCapture(t, r.Capture)

	for _, want := range []string{
		" Cancel ",                                 // the driver's echo of a Ctrl/C EDT takes
		" Interrupt ",                              // and of a Ctrl/Y
		"\"IMAGNAME\"),,,\"NAME\")\r\n\rEDT\r\n",   // the image at the Ctrl/Y level
		"$STATUS == \"%X00000001\"",                // after STOP at the Ctrl/Y level
		"FROB\r\n\r ^\r\nUnrecognized command\r\n", // EDT's answer
		"CONTINUE\r\n\r[EOB]\r\n\r*",               // CONTINUE: an empty line, nothing said
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the output:\n%s", want, r.Capture)
		}
	}

	// A Ctrl/C's read is an empty line, and then "CTRL/C ignored", and
	// isn't armed again, its prompt written over; nor is a Ctrl/Y's.
	for key, want := range map[string]string{"KEY CTRL/C": "CTRL/C ignored\r\n\r*", "KEY CTRL/Y": "$ "} {
		next := afterStatement(r.Capture, key)

		if got := decodeCapture(t, next); !strings.HasSuffix(got, want) || strings.Count(got, "*") > strings.Count(want, "*") {
			t.Errorf("after %s: %q, want it to end %q, with no other prompt", key, got, want)
		}
	}

	// The first two Ctrl/Z only echo Exit, EDT prompting again; the third
	// ends it, writing CR LF and the leaving sequence.
	_, zs, _ := strings.Cut(out, "TYPE\r\n\r[EOB]\r\n")
	if strings.Count(zs, " Exit ") < 3 {
		t.Errorf("no three Ctrl/Z after TYPE:\n%s", r.Capture)
	}
}

// decodeCapture is the output a capture (or a part of one) holds.
func decodeCapture(t *testing.T, capture string) string {
	t.Helper()

	out, err := termscript.DecodeCapture(capture)
	if err != nil {
		t.Fatalf("%v\n%s", err, capture)
	}

	return string(out)
}

// afterStatement is the part of a capture between the script's
// statement and the next statement that types (KEY, TYPE), the WAITs
// between left out.
func afterStatement(capture, statement string) string {
	_, after, _ := strings.Cut(capture, statement+"\n")

	var kept []string

	for _, line := range strings.SplitAfter(after, "\n") {
		if strings.HasPrefix(line, "# ") {
			if fields := strings.Fields(line); len(fields) > 2 && (fields[2] == "KEY" || fields[2] == "TYPE") {
				break
			}

			continue
		}

		kept = append(kept, line)
	}

	return strings.Join(kept, "")
}

// TestEDTKeysSession is the keys' script at a user's terminal: EDT in a
// session's DCL (the subprocess CLI's reads).
func TestEDTKeysSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	checkEDTKeys(t, l.RunScript(edtKeysScript))
}

// TestEDTKeysConsole is the keys' script at single-user govax's driven
// console: EDT in process 1's DCL.
func TestEDTKeysConsole(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// The console's default directory is the host's working directory,
	// where the lost sessions' journals are left.
	t.Chdir(t.TempDir())

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	checkEDTKeys(t, s.RunScript(edtKeysScript))
}

// TestEDTInProcedure: in a command procedure EDT reads the procedure's
// lines, writes no prompt, and with SET VERIFY DCL shows each line it
// reads, once;
// the procedure goes on after QUIT.
func TestEDTInProcedure(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]E.COM",
		"$ EDIT/EDT LETTER.TXT",
		"FROB",
		"QUIT",
		`$ WRITE SYS$OUTPUT "AFTER EDT"`,
		"$ SET VERIFY",
		"$ EDIT/EDT LETTER.TXT",
		"BLAH",
		"QUIT",
		"$ SET NOVERIFY")

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	r := l.RunScript(`
		WAIT INPUT
		TYPE "@E"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	_, run, _ := strings.Cut(r.Capture, "TYPE \"@E\"\n")
	run, _, _ = strings.Cut(run, "TYPE \"LOGOUT\"")

	for _, want := range []string{
		"| <CR>Input file does not exist\n| [EOB]\n|  ^\n| Unrecognized command\n| AFTER EDT\n",
		"| $ EDIT/EDT LETTER.TXT\n| Input file does not exist\n| [EOB]\n| BLAH\n|  ^\n| Unrecognized command\n| QUIT\n| $ SET NOVERIFY\n",
	} {
		if !strings.Contains(run, want) {
			t.Errorf("no %q in the procedure's output:\n%s", want, run)
		}
	}

	if strings.Contains(run, "*") {
		t.Errorf("EDT prompted in a procedure:\n%s", run)
	}
}

// TestEditChoosesEditor: a bare EDIT runs EDT by default (Phase 172), and
// the host editor once SET EDITOR/DEFAULT names it, which refuses EDT's
// qualifiers but /READ_ONLY; SHOW EDITOR says which; EDIT/EDT/RECOVER
// with no journal is EDT's OPENIN. SET EDITOR is the operator's on a
// multiuser system (TestSystemMode), so the console gives it.
func TestEditChoosesEditor(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	r := l.RunScript(`
		WAIT INPUT
		TYPE "SHOW EDITOR"
		WAIT "Default editor:     EDT (the default)"
		WAIT INPUT
		TYPE "EDIT/OUTPUT=X.TXT LETTER.TXT"
		WAIT INPUT
		TYPE "QUIT"
		WAIT INPUT
		TYPE "EDIT/EDT/RECOVER LETTER.TXT"
		WAIT "OPENIN"
		WAIT INPUT
	`)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	out := decodeCapture(t, r.Capture)

	for _, want := range []string{
		// EDT, by default: its start on a new file, its prompt, and QUIT
		// taken.
		"EDIT/OUTPUT=X.TXT LETTER.TXT\r\n\rInput file does not exist\r\n[EOB]\r\n\r*QUIT",
		"%EDT-F-OPENIN, error opening DUA1:[ALICE]LETTER.JOU; as input\r\n-RMS-E-FNF, file not found",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the capture:\n%s", want, r.Capture)
		}
	}

	if got := s.Dispatch("SET EDITOR/DEFAULT=EDX"); !strings.Contains(got,
		"%DCL-W-IVKEYW, unrecognized keyword - check validity and spelling\n \\EDX\\") {
		t.Errorf("SET EDITOR/DEFAULT=EDX said %q", got)
	}

	if got := s.Dispatch("SET EDITOR/DEFAULT=host"); got != "" {
		t.Errorf("SET EDITOR/DEFAULT=host said %q", got)
	}

	r = l.RunScript(`
		TYPE "SHOW EDITOR"
		WAIT "Default editor:     HOST"
		WAIT INPUT
		TYPE "EDIT/OUTPUT=X.TXT LETTER.TXT"
		WAIT "IVQUAL"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	// The host editor refuses EDT's qualifiers.
	if out := decodeCapture(t, r.Capture); !strings.Contains(out,
		"%DCL-W-IVQUAL, unrecognized qualifier - check validity, spelling, and placement\r\n \\OUTPUT\\") {
		t.Errorf("EDIT/OUTPUT under HOST:\n%s", r.Capture)
	}
}

// TestEDTLineModeBytes is line mode's bytes at a session's terminal, as
// VMS 7.1's EDT wrote them (testdata/edt166's T03, I02, I03): a line wider
// than the terminal broken by EDT at its width (the driver adding no break
// of its own), a tab to the screen's next stop, INSERT's insert state, and
// EXIT's summary and the leaving sequence.
func TestEDTLineModeBytes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})
	s.WriteFile("DUA1:[ALICE]LONG.TXT",
		"A line of one hundred characters, to see how EDT's line mode shows a line longer than the screen 100",
		"Tab\tbetween",
		"Last")

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	r := l.RunScript(`
		WAIT INPUT
		TYPE "EDIT/EDT LONG.TXT"
		WAIT INPUT
		TYPE "T 2"
		WAIT INPUT
		TYPE "INSERT"
		WAIT INPUT
		TYPE "one"
		WAIT INPUT
		TYPE "two"
		WAIT INPUT
		KEY CTRL/Z
		WAIT INPUT
		TYPE "EXIT"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	out := decodeCapture(t, r.Capture)
	blanks := strings.Repeat(" ", 12)

	for _, want := range []string{
		"EDIT/EDT LONG.TXT\r\n\r    1       A line of one hundred characters, to see how EDT's line mode shows a\r\n" +
			"\r line longer than the screen 100\r\n\r*",
		"T 2\r\n\r    2       Tab between\r\n\r*",
		"INSERT\r\n\r" + blanks + "one\r\n\r" + blanks + "two\r\n\r" + blanks,
		" Exit ",
		"\r    2       Tab between\r\n\r*EXIT\r\n\rDUA1:[ALICE]LONG.TXT;2 5 lines\r\n\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the output:\n%s", want, r.Capture)
		}
	}
}
