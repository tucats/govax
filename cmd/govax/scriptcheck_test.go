package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// The tests of `govax script --check` and of choosing a script's cases
// on the command line (docs/planning/PHASE-176 - script language.md,
// subtask 6).

// checkDemo has a procedure with its comment, one never called, two
// cases, and a SYNC its command's echo can meet.
const checkDemo = `! Types a DCL command and waits for the prompt.
PROCEDURE DCL command TIMEOUT=60
    TYPE "<$command>"
    SYNC "<NUL>$ " TIMEOUT <$TIMEOUT>
END PROCEDURE

PROCEDURE UNUSED
END PROCEDURE

CASE A01 "one"
    DCL "SHOW TIME"
    TYPE "WRITE SYS$OUTPUT ""$ X"""
    SYNC "$ "
END CASE
CASE A02
    DCL "SHOW DEFAULT" TIMEOUT 5
END CASE
`

// withCheck gives one test --check and the options given, with the
// script in a file of its own, and returns its path. scriptMessages is
// the returned buffer.
func withCheck(t *testing.T, text string, set func()) (string, *bytes.Buffer) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "demo.script")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	saved, savedMessages := hostScriptOptions, scriptMessages

	// What an earlier call in the same test set is cleared.
	hostScriptOptions.choice, hostScriptOptions.target = caseChoice{}, ""
	hostScriptOptions.expand, hostScriptOptions.procedures = false, false
	hostScriptOptions.check, hostScriptOptions.library = true, false

	set()

	var messages bytes.Buffer

	scriptMessages = &messages

	t.Cleanup(func() { hostScriptOptions, scriptMessages = saved, savedMessages })

	return path, &messages
}

// TestScriptCheck: --procedures, --expand, the lint's warnings, and the
// closing SCRIPTCHECKED, with status 0.
func TestScriptCheck(t *testing.T) {
	path, _ := withCheck(t, checkDemo, func() {
		hostScriptOptions.expand = true
		hostScriptOptions.procedures = true
	})

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatal(err)
	}

	want := "DCL command TIMEOUT=60  (line 2 of " + path + ")\n" +
		"    Types a DCL command and waits for the prompt.\n" +
		"UNUSED  (line 7 of " + path + ")\n" +
		"10    CASE A01 \"one\"\n" +
		"11    DCL \"SHOW TIME\"\n" +
		"11.1  TYPE \"SHOW TIME\"\n" +
		"11.2  SYNC \"<NUL>$ \" TIMEOUT 60\n" +
		"12    TYPE \"WRITE SYS$OUTPUT \"\"$ X\"\"\"\n" +
		"13    SYNC \"$ \"\n" +
		"14    END CASE\n" +
		"15    CASE A02\n" +
		"16    DCL \"SHOW DEFAULT\" TIMEOUT 5\n" +
		"16.1  TYPE \"SHOW DEFAULT\"\n" +
		"16.2  SYNC \"<NUL>$ \" TIMEOUT 5\n" +
		"17    END CASE\n" +
		"%GOVAX-W-SCRIPTWARN, possible error in script " + path + " at line 13\n" +
		"-GOVAX-I-REASON, SYNC waits for \"$ \", which is in the keys typed before it, so their echo can meet it\n" +
		"%GOVAX-W-SCRIPTWARN, possible error in script " + path + " at line 7\n" +
		"-GOVAX-I-REASON, procedure UNUSED is defined and never called\n" +
		"%GOVAX-I-SCRIPTCHECKED, script " + path + " checked, 12 statements, 2 warnings\n"

	if buf.String() != want {
		t.Errorf("--check wrote:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// TestScriptCheck_singular: SCRIPTCHECKED counts one statement and one
// warning in the singular.
func TestScriptCheck_singular(t *testing.T) {
	path, _ := withCheck(t, "SYNC \"$ \"\n", func() {})

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatal(err)
	}

	want := "%GOVAX-I-SCRIPTCHECKED, script " + path + " checked, 1 statement, 0 warnings\n"
	if buf.String() != want {
		t.Errorf("--check wrote:\n%s\nwant:\n%s", buf.String(), want)
	}
}

// TestScriptCheck_refusals: a syntax error and a choice of cases the
// script can't meet are shown, with status 1; --target must be GOVAX or
// VMS, and IF TARGET follows it; --expand is for --check.
func TestScriptCheck_refusals(t *testing.T) {
	path, messages := withCheck(t, "WAITT\n", func() {})

	err := runHostScript([]string{path}, &bytes.Buffer{})
	if !vmserrors.MessageInhibited(err) || reportFailure(&bytes.Buffer{}, err) != 1 {
		t.Errorf("syntax: %v", err)
	}

	want := "%GOVAX-F-SCRIPTSYNTAX, syntax error in script " + path + " at line 1\n-GOVAX-I-REASON, \"WAITT\" is not a statement\n"
	if messages.String() != want {
		t.Errorf("syntax: %q, want %q", messages.String(), want)
	}

	path, messages = withCheck(t, checkDemo, func() { hostScriptOptions.choice.cases = "A01-A09" })

	if err := runHostScript([]string{path}, &bytes.Buffer{}); !vmserrors.MessageInhibited(err) {
		t.Errorf("case: %v", err)
	}

	want = "%GOVAX-F-SCRIPTSEL, cases can't be chosen from script " + path + "\n-GOVAX-I-REASON, case A09 is not in the script\n"
	if messages.String() != want {
		t.Errorf("case: %q, want %q", messages.String(), want)
	}

	path, _ = withCheck(t, "IF TARGET GOVAX\nWATCH \"x\" HALT\nEND IF\n", func() {})

	if err := runHostScript([]string{path}, &bytes.Buffer{}); err != nil {
		t.Errorf("VMS by default: %v", err)
	}

	hostScriptOptions.target = "govax"

	if err := runHostScript([]string{path}, &bytes.Buffer{}); !vmserrors.MessageInhibited(err) {
		t.Errorf("--target govax: %v", err)
	}

	hostScriptOptions.target = "simh"

	if err := runHostScript([]string{path}, &bytes.Buffer{}); err == nil || err.Error() != "script: --target is GOVAX or VMS" {
		t.Errorf("--target simh: %v", err)
	}

	hostScriptOptions.target, hostScriptOptions.check = "", false
	hostScriptOptions.expand = true

	if err := runHostScript([]string{path}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "are for --check") {
		t.Errorf("--expand alone: %v", err)
	}
}

// hostCases's first case fails when it waits for "nothing".
const hostCases = `SET FAILURE CONTINUE
WAIT "ready" TIMEOUT 10
CASE A
    TYPE "one"
    WAIT "<$WANT>" TIMEOUT 1
END CASE
CASE B
    TYPE "two"
    WAIT "got two" TIMEOUT 10
END CASE
`

// TestHostScript_cases: --case runs the cases chosen, SCRIPTEND is
// followed by the cases' counts, and --rerun runs again only the case an
// earlier capture doesn't record as passed.
func TestHostScript_cases(t *testing.T) {
	src := strings.ReplaceAll(hostCases, "<$WANT>", "nothing")
	path := withHostScript(t, src, `echo ready; while read x; do echo "got $x"; done`)

	hostScriptOptions.choice.cases = "B"

	var buf bytes.Buffer
	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}

	want := "%GOVAX-I-SCRIPTEND, script " + path + " ended, 0 failures\n-GOVAX-I-SCRIPTCASES, 2 cases: 1 passed, 1 skipped\n"
	if buf.String() != want {
		t.Errorf("the operator saw %q, want %q", buf.String(), want)
	}

	// A whole run: A fails, B passes.
	hostScriptOptions.choice.cases = ""
	buf.Reset()

	if err := runHostScript([]string{path}, &buf); !vmserrors.MessageInhibited(err) {
		t.Fatalf("%v\n%s", err, buf.String())
	}

	capture := strings.TrimSuffix(path, ".script") + ".out"
	first := filepath.Join(t.TempDir(), "first.out")

	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(first, data, 0o600); err != nil {
		t.Fatal(err)
	}

	// --rerun: A, which failed, runs again and passes now; B is skipped.
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(hostCases, "<$WANT>", "got one")), 0o600); err != nil {
		t.Fatal(err)
	}

	hostScriptOptions.choice.rerun = first
	buf.Reset()

	if err := runHostScript([]string{path}, &buf); err != nil {
		t.Fatalf("%v\n%s", err, buf.String())
	}

	if !strings.Contains(buf.String(), "-GOVAX-I-SCRIPTCASES, 2 cases: 1 passed, 1 skipped\n") {
		t.Errorf("the operator saw %q", buf.String())
	}

	if c := readCapture(t, capture); !strings.Contains(c, "# 7 CASE B skipped\n") || !strings.Contains(c, "# 6 END CASE A passed\n") {
		t.Errorf("capture:\n%s", c)
	}
}

// TestScriptCheck_library: --check --library lists each file of the
// library, its first comment line, and its procedures as --procedures
// shows them, never a file of the same name in the current directory;
// with a file named, it writes the file. The refusals: more than one
// file, one not in the library, --library without --check or with
// another of --check's options.
func TestScriptCheck_library(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := os.WriteFile("dcl.inc", []byte("PROCEDURE MINE\nEND PROCEDURE\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	withCheck(t, "", func() { hostScriptOptions.library = true })

	var buf bytes.Buffer
	if err := runHostScript(nil, &buf); err != nil {
		t.Fatal(err)
	}

	// The listing, from the files' own text: the first line without its
	// "!", then each PROCEDURE line's words, by name, with its line.
	var want strings.Builder

	for i, name := range termscript.LibraryFiles() {
		src, _ := termscript.LibraryFile(name)
		lines := strings.Split(src, "\n")

		if i > 0 {
			want.WriteString("\n")
		}

		want.WriteString(strings.TrimPrefix(lines[0], "! ") + "\n")

		var procs []string

		for n, line := range lines {
			if header, ok := strings.CutPrefix(line, "PROCEDURE "); ok {
				summary := strings.TrimPrefix(lines[n-findCommentStart(lines, n)], "! ")
				procs = append(procs, fmt.Sprintf("%s  (line %d of library:%s)\n    %s\n", header, n+1, name, summary))
			}
		}

		slices.Sort(procs)
		want.WriteString(strings.Join(procs, ""))
	}

	// The connections come after the files (connection_test.go's
	// TestScriptConnection_check).
	got, _, _ := strings.Cut(buf.String(), "\ngovax.connection:")
	if got != want.String() {
		t.Errorf("--library wrote:\n%s\nwant:\n%s", buf.String(), want.String())
	}

	if strings.Contains(buf.String(), "MINE") {
		t.Error("--library listed the current directory's dcl.inc")
	}

	buf.Reset()

	if err := runHostScript([]string{"EDT.INC"}, &buf); err != nil {
		t.Fatal(err)
	}

	if src, _ := termscript.LibraryFile("edt.inc"); buf.String() != src {
		t.Errorf("--library EDT.INC wrote:\n%s", buf.String())
	}

	for _, c := range []struct {
		params []string
		set    func()
		want   string
	}{
		{[]string{"dcl.inc", "edt.inc"}, func() {}, "script: --library shows one file of the library at a time"},
		{[]string{"nosuch.inc"}, func() {}, "script: nosuch.inc isn't in the library, which has dcl.inc, edt.inc, probe.inc, utility.inc, vms.inc"},
		{nil, func() { hostScriptOptions.check = false }, "script: --library is for --check"},
		{nil, func() { hostScriptOptions.expand = true }, "script: --library is used with --check alone"},
		{nil, func() { hostScriptOptions.choice.cases = "A01" }, "script: --library is used with --check alone"},
	} {
		withCheck(t, "", func() {
			hostScriptOptions.library = true
			c.set()
		})

		if err := runHostScript(c.params, &bytes.Buffer{}); err == nil || err.Error() != c.want {
			t.Errorf("%v: %v, want %q", c.params, err, c.want)
		}
	}
}

// findCommentStart returns how many lines above line n its comment's
// first line is: the comment is the run of "!" lines just above it.
func findCommentStart(lines []string, n int) int {
	k := 0
	for n-k-1 >= 0 && strings.HasPrefix(lines[n-k-1], "!") {
		k++
	}

	return k
}
