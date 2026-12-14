package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// The --script option's tests (docs/planning/PHASE-165 - terminal
// scripts.md, subtask 8): a script against a scratch system volume of the
// test's own, its capture, its messages, and govax's exit status.

// withScript gives one test --script's options, the script's text in a
// file of the test's own, and a system volume and authorization file of
// its own. It returns the script's path. scriptMessages is the returned
// buffer for the test.
func withScript(t *testing.T, text, output string) (string, *bytes.Buffer) {
	t.Helper()

	dir := t.TempDir()
	withAuthorizationFile(t, filepath.Join(dir, "sysuaf.json"))
	withSystemVolume(t, systemFlags{file: filepath.Join(dir, "govax-system.dsk")})

	path := filepath.Join(dir, "demo.script")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	saved, savedMessages := scriptOptions, scriptMessages
	scriptOptions.file, scriptOptions.output = path, output

	var messages bytes.Buffer

	scriptMessages = &messages

	t.Cleanup(func() { scriptOptions, scriptMessages = saved, savedMessages })

	return path, &messages
}

// readCapture is the capture's text.
func readCapture(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// TestScript_runs: a script that logs out runs to its end, its capture
// written beside it (the script's name with the type .out) from the
// boot's first byte, the operator shown SAY and SCRIPTEND, and govax
// exits with status 0.
func TestScript_runs(t *testing.T) {
	path, _ := withScript(t, `! --script's test
SAY "booting"
WAIT INPUT TIMEOUT 60
TYPE "WRITE SYS$OUTPUT ""HELLO"""
WAIT INPUT
EXPECT "HELLO"
EXPECT SCREEN "HELLO"
TYPE "LOGOUT"
WAIT END
`, "")

	var buf bytes.Buffer

	err := run(nil, 0, 0, &buf, nil, nil)
	if err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	if want := "booting\n%GOVAX-I-SCRIPTEND, script " + path + " ended, 0 failures\n"; buf.String() != want {
		t.Errorf("the operator saw:\n%q\nwant:\n%q", buf.String(), want)
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")

	// The capture starts with the script, and has the boot from its first
	// byte: the banner and SAY's note both come before the first WAIT.
	// Which of those two comes first is a race (the boot may have written
	// its banner before the script's first statement is noted), as
	// SCRIPTING.md's section 10 says of a script that doesn't begin with a
	// SYNC.
	if !strings.HasPrefix(capture, "# script "+path+" started\n") {
		t.Errorf("the capture doesn't start with the script's start")
	}

	wait := strings.Index(capture, "# 3 WAIT INPUT TIMEOUT 60\n")
	for _, before := range []string{"# 2 SAY \"booting\"\n", "| govax "} {
		if i := strings.Index(capture, before); i < 0 || wait < 0 || i > wait {
			t.Errorf("the capture lacks %q before the first WAIT", before)
		}
	}

	for _, want := range []string{
		"# 4 TYPE \"WRITE SYS$OUTPUT \"\"HELLO\"\"\"\n| WRITE SYS$OUTPUT \"HELLO\"\n| <CR>HELLO\n: <CR><NUL>$<SP>\n# 5 WAIT INPUT\n",
		"# 8 TYPE \"LOGOUT\"\n| LOGOUT\n",
		"# script " + path + " ended, 0 failures\n",
	} {
		if !strings.Contains(capture, want) {
			t.Errorf("the capture lacks %q", want)
		}
	}

	if t.Failed() {
		t.Logf("capture:\n%s", capture)
	}
}

// TestScript_fails: a WAIT that isn't met is SCRIPTFAIL with its reason,
// the script stops there, the line is hung up, which ends the session,
// and govax's exit status is 1 with no further message.
func TestScript_fails(t *testing.T) {
	path, _ := withScript(t, `WAIT INPUT TIMEOUT 60
WAIT "never written" TIMEOUT 0.2
TYPE "WRITE SYS$OUTPUT ""NOT TYPED"""
`, "")

	capturePath := filepath.Join(t.TempDir(), "named.capture")
	scriptOptions.output = capturePath

	var buf bytes.Buffer

	err := run(nil, 0, 0, &buf, nil, nil)
	if !vmserrors.MessageInhibited(err) || reportFailure(&buf, err) != 1 {
		t.Fatalf("run: %v", err)
	}

	want := "%GOVAX-E-SCRIPTFAIL, script " + path + " failed at line 2\n" +
		"-GOVAX-I-REASON, \"never written\" not seen within 0.2 seconds\n" +
		"%GOVAX-I-SCRIPTEND, script " + path + " ended, 1 failure\n"
	if buf.String() != want {
		t.Errorf("the operator saw:\n%q\nwant:\n%q", buf.String(), want)
	}

	capture := readCapture(t, capturePath)
	if !strings.Contains(capture, "# FAILED at line 2: \"never written\" not seen within 0.2 seconds\n") ||
		strings.Contains(capture, "NOT TYPED") {
		t.Errorf("capture:\n%s", capture)
	}
}

// TestScript_endsSession: a script that ends with the session going hangs
// the line up, which ends the session as LOGOUT would; that is no
// failure.
func TestScript_endsSession(t *testing.T) {
	path, _ := withScript(t, "WAIT INPUT TIMEOUT 60\nTYPE \"X = 1\"\nWAIT INPUT\n", "")

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, nil, nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	if !strings.HasSuffix(buf.String(), "%GOVAX-I-SCRIPTEND, script "+path+" ended, 0 failures\n") {
		t.Errorf("the operator saw:\n%s", buf.String())
	}
}

// TestScript_syntax: a script that can't be read stops govax before
// anything boots, with SCRIPTSYNTAX and its reason, and no capture.
func TestScript_syntax(t *testing.T) {
	path, messages := withScript(t, "WAIT INPUT\nWAITT \"$ \"\n", "")

	var buf bytes.Buffer

	err := run(nil, 0, 0, &buf, nil, nil)
	if !vmserrors.MessageInhibited(err) || reportFailure(&buf, err) != 1 {
		t.Fatalf("run: %v", err)
	}

	want := "%GOVAX-F-SCRIPTSYNTAX, syntax error in script " + path + " at line 2\n" +
		"-GOVAX-I-REASON, \"WAITT\" is not a statement\n"
	if messages.String() != want || buf.Len() != 0 {
		t.Errorf("messages:\n%q\nwant:\n%q\noutput: %q", messages.String(), want, buf.String())
	}

	if _, err := os.Stat(strings.TrimSuffix(path, ".script") + ".out"); !os.IsNotExist(err) {
		t.Errorf("a capture was made: %v", err)
	}
}

// TestScript_refusals: --script with --multiuser or a command, a script
// that isn't there, and --script-output alone are refused before
// anything boots.
func TestScript_refusals(t *testing.T) {
	_, messages := withScript(t, "EXIT\n", "")

	check := func(args []string, want string) {
		t.Helper()

		messages.Reset()

		var buf bytes.Buffer

		err := run(nil, 0, 0, &buf, nil, args)
		if !vmserrors.MessageInhibited(err) || messages.String() != want+"\n" || buf.Len() != 0 {
			t.Errorf("%v: %v\nmessages %q, want %q\noutput %q", args, err, messages.String(), want, buf.String())
		}
	}

	check([]string{"SHOW TIME"}, "%GOVAX-F-SCRIPTOPT, --script cannot be used with a command or a subcommand")

	savedMultiuser := multiuser
	multiuser.set = true

	check(nil, "%GOVAX-F-SCRIPTOPT, --script cannot be used with --multiuser")

	multiuser = savedMultiuser

	missing := filepath.Join(t.TempDir(), "missing.script")
	scriptOptions.file = missing

	check(nil, `govax: the script "`+missing+`" can't be read`)

	scriptOptions.file, scriptOptions.output = "", "x.out"

	check(nil, "govax: --script-output is for --script: give --script too")

	scriptOptions.output, scriptOptions.choice.from = "", "A01"

	check(nil, "govax: --script-case, --script-from, and --script-rerun are for --script: give --script too")
}

// TestScript_cases: --script-case runs the case chosen, the other noted
// as skipped and its command never typed, and SCRIPTEND is followed by
// the cases' counts (docs/planning/PHASE-176 - script language.md,
// subtask 6).
func TestScript_cases(t *testing.T) {
	path, _ := withScript(t, `WAIT INPUT TIMEOUT 60
CASE A
    TYPE "WRITE SYS$OUTPUT ""AAA"""
    WAIT INPUT
END CASE
CASE B
    TYPE "WRITE SYS$OUTPUT ""BBB"""
    WAIT INPUT
END CASE
TYPE "LOGOUT"
WAIT END
`, "")

	scriptOptions.choice.cases = "b"

	var buf bytes.Buffer

	if err := run(nil, 0, 0, &buf, nil, nil); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	want := "%GOVAX-I-SCRIPTEND, script " + path + " ended, 0 failures\n-GOVAX-I-SCRIPTCASES, 2 cases: 1 passed, 1 skipped\n"
	if buf.String() != want {
		t.Errorf("the operator saw:\n%q\nwant:\n%q", buf.String(), want)
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")
	if !strings.Contains(capture, "| <CR>BBB\n") || strings.Contains(capture, "AAA") || !strings.Contains(capture, "# 2 CASE A skipped\n") {
		t.Errorf("capture:\n%s", capture)
	}
}

// TestDefaultCaptureName: the script's type is replaced by .out, or .out
// added to a name with none.
func TestDefaultCaptureName(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"demo.script", "demo.out"},
		{"dir/demo.script", "dir/demo.out"},
		{"demo", "demo.out"},
		{"dir.d/demo", "dir.d/demo.out"},
		{"a.b.script", "a.b.out"},
	} {
		if got := defaultCaptureName(filepath.FromSlash(c.name)); got != filepath.FromSlash(c.want) {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestScriptExamples runs testdata/script165's two examples for users as
// the README says to: from a copy of the directory, by the script's name,
// and compares each capture with the one worked by hand (session.capture,
// fullscreen.capture). The count of the boot's bytes left out changes with
// govax's version, the date, and the system volume, so that one line is
// compared as any count.
func TestScriptExamples(t *testing.T) {
	source := filepath.Join("..", "..", "testdata", "script165")

	for _, c := range []struct {
		name  string
		files []string
	}{
		{"session", nil},
		{"fullscreen", []string{"keypad.mar"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()

			for _, f := range append([]string{c.name + ".script"}, c.files...) {
				data, err := os.ReadFile(filepath.Join(source, f))
				if err != nil {
					t.Fatal(err)
				}

				if err := os.WriteFile(filepath.Join(dir, f), data, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			want, err := os.ReadFile(filepath.Join(source, c.name+".capture"))
			if err != nil {
				t.Fatal(err)
			}

			withScript(t, "", "")
			t.Chdir(dir)

			scriptOptions.file = c.name + ".script"

			var buf bytes.Buffer
			if err := run(nil, 0, 0, &buf, nil, nil); err != nil {
				t.Fatalf("run: %v\n%s", err, buf.String())
			}

			got := readCapture(t, c.name+".out")
			if err := termscript.CompareCapture(leftOutAnyCount(got), leftOutAnyCount(string(want))); err != nil {
				t.Errorf("%v\ncapture:\n%s", err, got)
			}
		})
	}
}

// leftOutCount is CAPTURE ON's note of the bytes left out.
var leftOutCount = regexp.MustCompile(`(?m)^# [0-9]+ bytes of output left out$`)

// leftOutAnyCount writes every note of bytes left out with the count N.
func leftOutAnyCount(capture string) string {
	return leftOutCount.ReplaceAllString(capture, "# N bytes of output left out")
}
