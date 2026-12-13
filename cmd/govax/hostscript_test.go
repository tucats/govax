package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/hostpty"
	"github.com/tucats/govax/internal/vmserrors"
)

// The script subcommand's tests (docs/planning/PHASE-165 - terminal
// scripts.md, subtask 13): a script against a host program on a
// pseudo-terminal, its capture, its messages, and its status.

// withHostScript gives one test the subcommand's options, with the script
// in a file of its own and the command given, and returns the script's
// path.
func withHostScript(t *testing.T, text, command string) string {
	t.Helper()

	if !hostpty.Supported {
		t.Skip("no pseudo-terminals on this host")
	}

	path := filepath.Join(t.TempDir(), "host.script")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	saved := hostScriptOptions
	hostScriptOptions.command, hostScriptOptions.output = command, ""

	t.Cleanup(func() { hostScriptOptions = saved })

	return path
}

// TestHostScript_runs: a script types at a shell script on a
// pseudo-terminal and waits for its answers; the capture holds the
// program's output from its first byte, and the status is 0.
func TestHostScript_runs(t *testing.T) {
	path := withHostScript(t, `WAIT "Name: " TIMEOUT 10
TYPE "vax"
WAIT "Hello, vax." TIMEOUT 10
EXPECT SCREEN "Hello, vax." ROW 2
WAIT END TIMEOUT 10
`, `printf 'Name: '; read n; echo "Hello, $n."`)

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}

	if want := "%GOVAX-I-SCRIPTEND, script " + path + " ended, 0 failures\n"; buf.String() != want {
		t.Errorf("the operator saw %q, want %q", buf.String(), want)
	}

	capture := readCapture(t, strings.TrimSuffix(path, ".script")+".out")
	want := "# script " + path + " started\n" +
		": Name:<SP>\n" +
		"# 1 WAIT \"Name: \" TIMEOUT 10\n" +
		"# 2 TYPE \"vax\"\n" +
		"| vax\n" +
		": Hello, vax.\n" +
		"# 3 WAIT \"Hello, vax.\" TIMEOUT 10\n" +
		"|\n" +
		"# 4 EXPECT SCREEN \"Hello, vax.\" ROW 2\n" +
		"# 5 WAIT END TIMEOUT 10\n" +
		"# script " + path + " ended, 0 failures\n"

	if capture != want {
		t.Errorf("capture:\n%s\nwant:\n%s", capture, want)
	}
}

// TestHostScript_fails: WAIT INPUT can't be known on a pseudo-terminal and
// fails at once; INTERACT with no one at a keyboard fails; a script that
// ends with the program running hangs it up; the status is 1.
func TestHostScript_fails(t *testing.T) {
	path := withHostScript(t, `SET FAILURE CONTINUE
WAIT "ready" TIMEOUT 10
WAIT INPUT TIMEOUT 10
INTERACT "log in"
`, `echo ready; while read x; do :; done`)

	var buf bytes.Buffer

	err := runHostScript([]string{path}, &buf)
	if !vmserrors.MessageInhibited(err) || reportFailure(&buf, err) != 1 {
		t.Fatalf("run: %v", err)
	}

	want := "%GOVAX-E-SCRIPTFAIL, script " + path + " failed at line 3\n" +
		"-GOVAX-I-REASON, this terminal can't tell when the session waits for input: wait for text, or use WAIT QUIET\n" +
		"%GOVAX-E-SCRIPTFAIL, script " + path + " failed at line 4\n" +
		"-GOVAX-I-REASON, no operator at a keyboard to hand it to\n" +
		"%GOVAX-I-SCRIPTEND, script " + path + " ended, 2 failures\n"
	if buf.String() != want {
		t.Errorf("the operator saw:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// TestHostScript_refusals: no script, a syntax error, and a connection
// nowhere when there is no command.
func TestHostScript_refusals(t *testing.T) {
	path := withHostScript(t, "WAITT \"x\"\n", "true")

	if err := runHostScript(nil, &bytes.Buffer{}); err == nil || err.Error() != "script: expected one script file" {
		t.Errorf("no script: %v", err)
	}

	saved, savedMessages := hostScriptOptions.command, scriptMessages

	var messages bytes.Buffer

	scriptMessages = &messages

	t.Cleanup(func() { scriptMessages = savedMessages })

	err := runHostScript([]string{path}, &bytes.Buffer{})
	if !vmserrors.MessageInhibited(err) || !strings.Contains(messages.String(), "SCRIPTSYNTAX") {
		t.Errorf("syntax: %v, %q", err, messages.String())
	}

	// With no --command, the run is by a connection (connection.go): one
	// that isn't anywhere is refused before anything starts.
	hostScriptOptions.command, hostScriptOptions.connection = "", "nowhere"
	messages.Reset()

	if err := runHostScript([]string{path}, &bytes.Buffer{}); !vmserrors.MessageInhibited(err) ||
		!strings.Contains(messages.String(), "the connection nowhere isn't in") {
		t.Errorf("no command: %v, %q", err, messages.String())
	}

	hostScriptOptions.command, hostScriptOptions.connection = saved, ""
}
