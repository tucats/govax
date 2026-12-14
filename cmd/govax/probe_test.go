package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The tests of `govax probe --check` (docs/planning/PHASE-178 - running
// probes.md, subtask 4).

// probeConnection is a connection file for the tests: a host program,
// with a container exchange and a CONNECT and a DISCONNECT of a statement
// each.
const probeConnection = `CONNECTION lab
    TRANSPORT COMMAND "playvax <$EXCHANGE>"
    EXCHANGE CONTAINER "DUA1:"
    CONNECT
        WAIT "Username: "
    END CONNECT
    DISCONNECT
        TYPE "LOGOUT"
    END DISCONNECT
END CONNECTION
`

// writeProbe makes a probe directory named name in a temporary directory,
// with the files given (name to text), and returns its path.
func writeProbe(t *testing.T, name string, files map[string]string) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for file, text := range files {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// withProbeCheck gives one test --check (and --expand when asked), with
// the test connection, and returns scriptMessages' buffer.
func withProbeCheck(t *testing.T, expand bool) *bytes.Buffer {
	t.Helper()

	conn := filepath.Join(t.TempDir(), "lab.connection")
	if err := os.WriteFile(conn, []byte(probeConnection), 0o600); err != nil {
		t.Fatal(err)
	}

	saved, savedMessages := probeOptions, scriptMessages

	probeOptions.connection, probeOptions.check, probeOptions.expand = conn, true, expand

	var messages bytes.Buffer

	scriptMessages = &messages

	t.Cleanup(func() { probeOptions, scriptMessages = saved, savedMessages })

	return &messages
}

// TestProbeCheck: a probe's scripts with the connection's statements
// around them, each script's labelled with its file's name, and
// PROBECHECKED counting them.
func TestProbeCheck(t *testing.T) {
	withProbeCheck(t, true)

	dir := writeProbe(t, "demo", map[string]string{
		"demo.probe":   "PROBE demo\n    SCRIPT \"demo.script\"\n    SCRIPT \"more.script\"\n    SEND \"demo.com\"\nEND PROBE\n",
		"demo.script":  "TYPE \"SHOW TIME\"\n",
		"more.script":  "! more\nTYPE \"SHOW DEFAULT\"\n",
		"demo.com":     "$ EXIT\n",
		"unrelated.md": "",
	})

	var buf bytes.Buffer
	if err := runProbes([]string{dir}, &buf); err != nil {
		t.Fatal(err)
	}

	got := buf.String()

	// The statements, each a label and its text, in this order among the
	// others.
	var shown []string
	for line := range strings.SplitSeq(got, "\n") {
		if label, text, ok := strings.Cut(line, "  "); ok {
			shown = append(shown, label+" "+strings.TrimSpace(text))
		}
	}

	at := 0
	for _, want := range []string{
		`lab.connection:5 WAIT "Username: "`,
		`demo.probe:1 LOGIN SYSTEM`,
		`demo.probe:2 EXCHANGE_MOUNT "DUA1:" "PROBES" "` + filepath.Join(rootOverride, "exchange", "demo.dsk") + `"`,
		`demo.probe:3 PROBE_DIRECTORY "DUA1:[DEMO]"`,
		`demo.script:1 TYPE "SHOW TIME"`,
		`more.script:2 TYPE "SHOW DEFAULT"`,
		`demo.probe:2 EXCHANGE_DISMOUNT "DUA1:"`,
		`lab.connection:8 TYPE "LOGOUT"`,
	} {
		i := slices.Index(shown[at:], want)
		if i < 0 {
			t.Errorf("no %q after %d in\n%s", want, at, strings.Join(shown, "\n"))

			continue
		}

		at += i + 1
	}

	if want := "%GOVAX-I-PROBECHECKED, probe " + filepath.Join(dir, "demo.probe") + " checked, 2 scripts, " +
		strconv.Itoa(len(shown)) + " statements, 0 warnings\n"; !strings.HasSuffix(got, want) {
		t.Errorf("got\n%s\nwant it to end %q", got, want)
	}
}

// TestProbeFind: a probe named by its file, a directory with none or two,
// and a name that isn't there.
func TestProbeFind(t *testing.T) {
	messages := withProbeCheck(t, false)

	two := writeProbe(t, "two", map[string]string{
		"a.probe":    "PROBE two\nEND PROBE\n",
		"b.probe":    "PROBE two\nEND PROBE\n",
		"two.script": "TYPE \"X\"\n",
	})

	var buf bytes.Buffer
	if err := runProbes([]string{filepath.Join(two, "a.probe")}, &buf); err != nil {
		t.Fatalf("the file named: %v", err)
	}

	cases := []struct {
		param, want string
	}{
		{two, "more than one probe file (a.probe, b.probe)"},
		{t.TempDir(), "has no probe file, NAME.probe"},
		{filepath.Join(two, "gone"), "isn't there"},
	}

	for _, c := range cases {
		messages.Reset()

		if err := runProbes([]string{c.param}, &buf); err == nil || !strings.Contains(messages.String(), c.want) {
			t.Errorf("%s: %v, messages %q, want %q", c.param, err, messages.String(), c.want)
		}
	}
}

// TestProbeCheckErrors: PROBESYNTAX for the probe file, SCRIPTSYNTAX for
// a script, each stopping the check with nothing written; and a run,
// which isn't there yet, refused after the probes load.
func TestProbeCheckErrors(t *testing.T) {
	messages := withProbeCheck(t, false)

	good := writeProbe(t, "good", map[string]string{"good.probe": "PROBE good\nEND PROBE\n", "good.script": "TYPE \"X\"\n"})
	badProbe := writeProbe(t, "bad", map[string]string{"bad.probe": "PROBE bad\n  RUN \"X\"\nEND PROBE\n"})
	badScript := writeProbe(t, "worse", map[string]string{"worse.probe": "PROBE worse\nEND PROBE\n", "worse.script": "FROB\n"})

	cases := []struct {
		params []string
		want   string
	}{
		{[]string{good, badProbe}, "%GOVAX-F-PROBESYNTAX, syntax error in probe " + filepath.Join(badProbe, "bad.probe") + " at line 2"},
		{[]string{badScript}, "%GOVAX-F-SCRIPTSYNTAX, syntax error in script " + filepath.Join(badScript, "worse.script") + " at line 1"},
	}

	for _, c := range cases {
		messages.Reset()

		var buf bytes.Buffer
		if err := runProbes(c.params, &buf); err == nil || !strings.Contains(messages.String(), c.want) || buf.Len() != 0 {
			t.Errorf("%q: %v, messages %q, output %q, want %q", c.params, err, messages.String(), buf.String(), c.want)
		}
	}

	probeOptions.check = false
	if err := runProbes([]string{good}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "--check") {
		t.Errorf("a run: %v", err)
	}

	probeOptions.expand = true
	if err := runProbes([]string{good}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "--expand is for --check") {
		t.Errorf("--expand alone: %v", err)
	}
}

// TestProbeCheckTyped: a probe through the built-in telnet connection,
// whose exchange is typed: its files typed in and received back, a
// FETCH's host path from the probe's directory; a BINARY file refused.
func TestProbeCheckTyped(t *testing.T) {
	messages := withProbeCheck(t, true)
	probeOptions.connection = "telnet"

	dir := writeProbe(t, "demo", map[string]string{
		"demo.probe":  "PROBE demo\n    SEND \"demo.com\"\n    FETCH \"DEMO.LIS\" AS \"vax/demo.lis\"\nEND PROBE\n",
		"demo.script": "TYPE \"@DEMO\"\n",
		"demo.com":    "$ EXIT\n",
	})

	var buf bytes.Buffer
	if err := runProbes([]string{dir}, &buf); err != nil {
		t.Fatalf("%v: %s", err, messages)
	}

	for _, want := range []string{
		`TYPED_SEND "DEMO.COM" "demo.com"`,
		`RECEIVE FILE "DEMO.LIS" INTO "` + filepath.Join(dir, "vax", "demo.lis") + `"`,
		"TYPED_DONE",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("no %q in\n%s", want, buf.String())
		}
	}

	bin := writeProbe(t, "bin", map[string]string{
		"bin.probe":  "PROBE bin\n    FETCH \"BIN.EXE\" AS \"vax/bin.exe\" BINARY\nEND PROBE\n",
		"bin.script": "TYPE \"X\"\n",
	})

	messages.Reset()

	if err := runProbes([]string{bin}, &bytes.Buffer{}); err == nil ||
		!strings.Contains(messages.String(), "a BINARY file travels in a container exchange, and the connection telnet's is typed") {
		t.Errorf("a BINARY fetch through telnet: %v, %s", err, messages)
	}
}
