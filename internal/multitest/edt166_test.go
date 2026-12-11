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
	WAIT "Unrecognized command"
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
		" Cancel ",                             // the driver's echo of a Ctrl/C EDT takes
		" Interrupt ",                          // and of a Ctrl/Y
		"\"IMAGNAME\"),,,\"NAME\")\r\nEDT\r\n", // the image at the Ctrl/Y level
		"$STATUS == \"%X00000001\"",            // after STOP at the Ctrl/Y level
		"FROB\r\nUnrecognized command\r\n",     // EDT's answer
		"CONTINUE\r\n*",                        // CONTINUE: an empty line, nothing said
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the output:\n%s", want, r.Capture)
		}
	}

	// A Ctrl/C's read is an empty line, and then "CTRL/C ignored", and
	// isn't armed again, its prompt written over; nor is a Ctrl/Y's.
	for key, want := range map[string]string{"KEY CTRL/C": "CTRL/C ignored\r\n*", "KEY CTRL/Y": "$ "} {
		next := afterStatement(r.Capture, key)

		if got := decodeCapture(t, next); !strings.HasSuffix(got, want) || strings.Count(got, "*") > strings.Count(want, "*") {
			t.Errorf("after %s: %q, want it to end %q, with no other prompt", key, got, want)
		}
	}

	// The first two Ctrl/Z only echo Exit, EDT prompting again; the third
	// ends it.
	_, zs, _ := strings.Cut(out, "TYPE\r\nUnrecognized command\r\n")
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

	s := multitest.New(t, multitest.Options{DrivenConsole: true, Homes: true})

	checkEDTKeys(t, s.RunScript(edtKeysScript))
}

// TestEDTInProcedure: in a command procedure EDT reads the procedure's
// lines, writes no prompt, and with SET VERIFY writes each line it reads;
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
		"| Unrecognized command\n| AFTER EDT\n",
		"| BLAH\n| Unrecognized command\n| QUIT\n",
	} {
		if !strings.Contains(run, want) {
			t.Errorf("no %q in the procedure's output:\n%s", want, run)
		}
	}

	if strings.Contains(run, "*") {
		t.Errorf("EDT prompted in a procedure:\n%s", run)
	}
}

// TestEditChoosesEditor: a bare EDIT runs the host editor by default,
// which refuses EDT's qualifiers but /READ_ONLY, and EDT once SET
// EDITOR/DEFAULT names it; SHOW EDITOR says which; /RECOVER is refused
// while EDT writes no journal. SET EDITOR is the operator's on a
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
		TYPE "EDIT/OUTPUT=X.TXT LETTER.TXT"
		WAIT "IVQUAL"
		WAIT INPUT
		TYPE "EDIT/EDT/RECOVER LETTER.TXT"
		WAIT "NORECOVER"
		WAIT INPUT
		TYPE "SHOW EDITOR"
		WAIT "Default editor:     HOST (the default)"
		WAIT INPUT
	`)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	out := decodeCapture(t, r.Capture)

	for _, want := range []string{
		"%DCL-W-IVQUAL, unrecognized qualifier - check validity, spelling, and placement\r\n \\OUTPUT\\",
		"%EDT-E-NORECOVER, journal recovery is not supported",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in the capture:\n%s", want, r.Capture)
		}
	}

	if got := s.Dispatch("SET EDITOR/DEFAULT=EDX"); !strings.Contains(got,
		"%DCL-W-IVKEYW, unrecognized keyword - check validity and spelling\n \\EDX\\") {
		t.Errorf("SET EDITOR/DEFAULT=EDX said %q", got)
	}

	if got := s.Dispatch("SET EDITOR/DEFAULT=edt"); got != "" {
		t.Errorf("SET EDITOR/DEFAULT=edt said %q", got)
	}

	r = l.RunScript(`
		TYPE "SHOW EDITOR"
		WAIT "Default editor:     EDT"
		WAIT INPUT
		TYPE "EDIT/OUTPUT=X.TXT LETTER.TXT"
		WAIT INPUT
		TYPE "QUIT"
		WAIT INPUT
		TYPE "LOGOUT"
		WAIT END
	`)
	if !r.OK() {
		t.Fatalf("%v\n%s", r.Failures, r.Capture)
	}

	// EDT, by default now: its start on a new file, its prompt, and QUIT
	// taken.
	if out := decodeCapture(t, r.Capture); !strings.Contains(out,
		"EDIT/OUTPUT=X.TXT LETTER.TXT\r\nInput file does not exist\r\n[EOB]\r\n*QUIT") {
		t.Errorf("EDIT didn't run EDT:\n%s", r.Capture)
	}
}
