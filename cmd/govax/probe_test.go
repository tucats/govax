package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/termscript"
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
		`demo.probe:3 LOGIN SYSTEM`,
		`demo.probe:4 PROBE_DIRECTORY "DUA1:[DEMO]"`,
		`demo.script:1 TYPE "SHOW TIME"`,
		`more.script:2 TYPE "SHOW DEFAULT"`,
		`demo.probe:6 PROBE_DONE`,
		`demo.probe:8 EXCHANGE_DISMOUNT "DUA1:"`,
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
// a script, each stopping the check with nothing written; a run with no
// one at a terminal to give its passwords, refused after the probes load
// with PROBEPWD; --case over two probes; and a probe named twice.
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
	messages.Reset()

	if err := runProbes([]string{good}, &bytes.Buffer{}); err == nil || !strings.Contains(messages.String(), "%GOVAX-F-PROBEPWD, probe "+
		filepath.Join(good, "good.probe")+" can't be run without its passwords") {
		t.Errorf("a run: %v, messages %q", err, messages.String())
	}

	probeOptions.cases = "A01"
	if err := runProbes([]string{good, badScript}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "name one probe") {
		t.Errorf("--case over two probes: %v", err)
	}

	probeOptions.cases = ""
	messages.Reset()

	if err := runProbes([]string{good, good}, &bytes.Buffer{}); err == nil || !strings.Contains(messages.String(), "the probe GOOD is named twice") {
		t.Errorf("a probe named twice: %v, messages %q", err, messages.String())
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

// fakeVMS is a host program that answers as DCL does, for a run's tests:
// every line typed is echoed (by the pseudo-terminal) and followed by
// DCL's prompt, CR NUL "$ ", and LOGOUT ends it.
const fakeVMS = `printf '\r\000$ '
while IFS= read -r line; do
    case "$line" in
    LOGOUT) printf 'logged out\r\n'; exit 0;;
    esac
    printf '\r\000$ '
done
`

// fakeConnection is a connection to fakeVMS (%s, its file), logged in
// as SYSTEM from the start, with a container exchange.
const fakeConnection = `CONNECTION fake
    TRANSPORT COMMAND "sh %s"
    TARGET VMS
    LOGGED IN
    ACCOUNT SYSTEM
    EXCHANGE CONTAINER "DUA1:"
    CONNECT
        WAIT "<NUL>$ " TIMEOUT 10
    END CONNECT
    DISCONNECT
        TYPE "LOGOUT"
        WAIT END TIMEOUT 10
    END DISCONNECT
END CONNECTION
`

// withFakeRun gives one test a run through fakeConnection, and returns
// scriptMessages' buffer.
func withFakeRun(t *testing.T) *bytes.Buffer {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("a host program needs pseudo-terminals")
	}

	dir := t.TempDir()
	program := filepath.Join(dir, "fakevms.sh")
	conn := filepath.Join(dir, "fake.connection")

	if err := os.WriteFile(program, []byte(fakeVMS), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(conn, []byte(fmt.Sprintf(fakeConnection, program)), 0o600); err != nil {
		t.Fatal(err)
	}

	saved, savedMessages := probeOptions, scriptMessages

	probeOptions = saved
	probeOptions.connection, probeOptions.check, probeOptions.expand = conn, false, false

	var messages bytes.Buffer

	scriptMessages = &messages

	t.Cleanup(func() { probeOptions, scriptMessages = saved, savedMessages })

	return &messages
}

// TestProbeRunHost: `govax probe` through a host program. One probe:
// its exchange volume built and, nothing to fetch, removed; its capture
// written; PROBEEND with its cases. Then two probes with
// --keep-connected: one session, the shared volume mounted by the first
// and dismounted by the last, each probe's capture its own; the second's
// FETCH of a file the program never made is PROBEFETCH, the volume kept,
// and the run's status 1, with PROBESRUN's counts.
func TestProbeRunHost(t *testing.T) {
	withFakeRun(t)

	demo := writeProbe(t, "demo", map[string]string{
		"demo.probe":  "PROBE demo\n    SEND \"demo.com\"\nEND PROBE\n",
		"demo.script": "CASE A01\n    TYPE \"SHOW TIME\"\n    WAIT \"<NUL>$ \"\nEND CASE\n",
		"demo.com":    "$ EXIT\n",
	})

	var out bytes.Buffer
	if err := runProbes([]string{demo}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	file := filepath.Join(demo, "demo.probe")

	if want := "%GOVAX-I-PROBEEND, probe " + file + " ended, 0 failures\n-GOVAX-I-SCRIPTCASES, 1 case: 1 passed\n"; out.String() != want {
		t.Errorf("the output %q, want %q", out.String(), want)
	}

	if _, err := os.Stat(exchangePath("demo")); !os.IsNotExist(err) {
		t.Errorf("the exchange volume is still there: %v", err)
	}

	capture, err := os.ReadFile(filepath.Join(demo, "vax", "demo.capture"))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"# probe " + file + " started\n", "MOUNT/SYSTEM/NOASSIST DUA1: PROBES", "DISMOUNT DUA1:",
		"# probe " + file + " ended, 0 failures\n# 1 case: 1 passed\n"} {
		if !strings.Contains(string(capture), want) {
			t.Errorf("the capture has no %q:\n%s", want, capture)
		}
	}

	// --output: the run's capture goes there, and the earlier one stays.
	probeOptions.output = filepath.Join(t.TempDir(), "again", "demo2.capture")

	out.Reset()

	if err := runProbes([]string{demo}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	if again, err := os.ReadFile(probeOptions.output); err != nil || !strings.Contains(string(again), "# probe "+file+" ended") {
		t.Errorf("--output's capture: %v\n%s", err, again)
	}

	if kept, _ := os.ReadFile(filepath.Join(demo, "vax", "demo.capture")); string(kept) != string(capture) {
		t.Errorf("--output wrote over the probe's capture:\n%s", kept)
	}

	probeOptions.check = true
	if err := runProbes([]string{demo}, &out); err == nil || !strings.Contains(err.Error(), "--output is for a run") {
		t.Errorf("--output with --check: %v", err)
	}

	probeOptions.check = false
	probeOptions.output = ""

	// Two probes in one session.
	other := writeProbe(t, "other", map[string]string{
		"other.probe":  "PROBE other\n    FETCH \"OUT.TXT\" AS \"vax/out.txt\"\nEND PROBE\n",
		"other.script": "TYPE \"SHOW DEFAULT\"\nWAIT \"<NUL>$ \"\n",
	})

	probeOptions.output = "x.capture"
	if err := runProbes([]string{demo, other}, &out); err == nil || !strings.Contains(err.Error(), "--output names one probe's capture") {
		t.Errorf("--output with two probes: %v", err)
	}

	probeOptions.output = ""
	probeOptions.keep = true

	out.Reset()

	if err := runProbes([]string{demo, other}, &out); err == nil {
		t.Errorf("a run with a fetch that failed passed:\n%s", out.String())
	}

	shared := exchangePath(sharedExchange)
	for _, want := range []string{
		"%GOVAX-I-PROBEEND, probe " + file + " ended, 0 failures\n",
		"%GOVAX-E-PROBEFETCH, probe " + filepath.Join(other, "other.probe") + "'s files can't all be fetched; the exchange volume " +
			shared + " is kept\n",
		"%GOVAX-I-PROBEEND, probe " + filepath.Join(other, "other.probe") + " ended, 0 failures\n",
		"%GOVAX-I-PROBESRUN, 2 probes run: 1 passed, 1 failed\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output has no %q:\n%s", want, out.String())
		}
	}

	if _, err := os.Stat(shared); err != nil {
		t.Errorf("the shared volume isn't kept: %v", err)
	}

	_ = os.Remove(shared) // the root is the other tests' too

	first, _ := os.ReadFile(filepath.Join(demo, "vax", "demo.capture"))
	second, _ := os.ReadFile(filepath.Join(other, "vax", "other.capture"))

	switch {
	case !strings.Contains(string(first), "MOUNT/SYSTEM/NOASSIST DUA1: PROBES") || strings.Contains(string(first), "DISMOUNT DUA1:"):
		t.Errorf("the first probe's capture mounts, and doesn't dismount:\n%s", first)
	case strings.Contains(string(second), "MOUNT/SYSTEM") || !strings.Contains(string(second), "DISMOUNT DUA1:") ||
		!strings.Contains(string(second), "LOGOUT"):
		t.Errorf("the second probe's capture dismounts and disconnects, and doesn't mount:\n%s", second)
	case strings.Contains(string(second), "SHOW TIME") || strings.Contains(string(first), "SHOW DEFAULT"):
		t.Errorf("a capture holds the other probe's statements")
	}
}

// fakeTapeVMS is fakeVMS with a tape drive: ATTACH unit file writes a
// record on the reel (VOL1, four bytes), as a VAX writing on it would.
const fakeTapeVMS = `printf '\r\000$ '
while IFS= read -r line; do
    case "$line" in
    LOGOUT) printf 'logged out\r\n'; exit 0;;
    ATTACH*) printf '\004\000\000\000VOL1\004\000\000\000' >> "${line##* }";;
    esac
    printf '\r\000$ '
done
`

// TestProbeRunHostTapes: a probe's reels through a host program: a
// fixture's working copy loaded by the connection's TAPE_LOAD, written
// on, and brought back to its AS path as the VAX left it, the fixture
// untouched; a blank reel with no AS made and removed.
func TestProbeRunHostTapes(t *testing.T) {
	withFakeRun(t)

	dir := t.TempDir()
	program, conn := filepath.Join(dir, "fakevms.sh"), filepath.Join(dir, "fake.connection")

	procs := "PROCEDURE TAPE_LOAD unit file LOCKED=NO\n    TYPE \"ATTACH <$unit> <$file>\"\n    WAIT \"<NUL>$ \"\nEND PROCEDURE\n" +
		"PROCEDURE TAPE_UNLOAD unit\n    TYPE \"DETACH <$unit>\"\n    WAIT \"<NUL>$ \"\nEND PROCEDURE\n"

	if err := os.WriteFile(program, []byte(fakeTapeVMS), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(conn, []byte(fmt.Sprintf(fakeConnection, program)+procs), 0o600); err != nil {
		t.Fatal(err)
	}

	probeOptions.connection = conn

	tm := []byte{0, 0, 0, 0}
	reel := writeProbe(t, "reel", map[string]string{
		"reel.probe": "PROBE reel\n    TAPE fixed FROM \"fix.tap\" AS \"vax/fixed.tap\"\n    TAPE blank\n" +
			"    LOAD fixed ON \"MUA0:\"\nEND PROBE\n",
		"reel.script": "TYPE \"SHOW DEVICE MU\"\nWAIT \"<NUL>$ \"\n",
		"fix.tap":     string(tm),
	})

	var out bytes.Buffer
	if err := runProbes([]string{reel}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	file := filepath.Join(reel, "reel.probe")
	if want := "%GOVAX-I-PROBEFETCHED, probe " + file + " fetched 1 file\n"; !strings.Contains(out.String(), want) {
		t.Errorf("the output has no %q:\n%s", want, out.String())
	}

	want := append(slices.Clone(tm), 4, 0, 0, 0, 'V', 'O', 'L', '1', 4, 0, 0, 0)
	if got, err := os.ReadFile(filepath.Join(reel, "vax", "fixed.tap")); err != nil || !bytes.Equal(got, want) {
		t.Errorf("the reel brought back: %q, %v; want %q", got, err, want)
	}

	if got, _ := os.ReadFile(filepath.Join(reel, "fix.tap")); !bytes.Equal(got, tm) {
		t.Errorf("the fixture was written: %q", got)
	}

	work := filepath.Dir(exchangePath(sharedExchange))
	for _, name := range []string{"reel-fixed.tap", "reel-blank.tap"} {
		if _, err := os.Stat(filepath.Join(work, name)); !os.IsNotExist(err) {
			t.Errorf("the reel %s is still there: %v", name, err)
		}
	}

	capture, _ := os.ReadFile(filepath.Join(reel, "vax", "reel.capture"))
	for _, want := range []string{"ATTACH 0 " + filepath.Join(work, "reel-fixed.tap"), "DETACH 0"} {
		if !strings.Contains(string(capture), want) {
			t.Errorf("the capture has no %q:\n%s", want, capture)
		}
	}
}

// TestProbeRunGovax: `govax probe` through the built-in govax connection:
// govax boots in this process, the probe's file goes in on its exchange
// volume, the script copies it, and the copy comes back into the probe's
// vax/ directory; the volume is then removed.
func TestProbeRunGovax(t *testing.T) {
	saved, savedMessages := probeOptions, scriptMessages

	var messages bytes.Buffer

	probeOptions = saved
	probeOptions.connection, probeOptions.check, probeOptions.expand = "govax", false, false
	scriptMessages = &messages

	t.Cleanup(func() { probeOptions, scriptMessages = saved, savedMessages })

	dir := writeProbe(t, "copier", map[string]string{
		"copier.probe": "PROBE copier\n    SEND \"in.txt\"\n    FETCH \"OUT.TXT\" AS \"vax/out.txt\"\nEND PROBE\n",
		"copier.script": "CASE C01\n    TYPE \"COPY IN.TXT OUT.TXT\"\n    WAIT INPUT TIMEOUT 60\n" +
			"    TYPE \"SHOW DEFAULT\"\n    WAIT INPUT TIMEOUT 60\n    EXPECT \"DUA1:[COPIER]\"\nEND CASE\n",
		"in.txt": "first line\nsecond line\n",
	})

	var out bytes.Buffer
	if err := runProbes([]string{dir}, &out); err != nil {
		t.Fatalf("%v\n%s%s", err, out.String(), messages.String())
	}

	file := filepath.Join(dir, "copier.probe")
	for _, want := range []string{
		"%GOVAX-I-PROBEFETCHED, probe " + file + " fetched 1 file\n",
		"%GOVAX-I-PROBEEND, probe " + file + " ended, 0 failures\n-GOVAX-I-SCRIPTCASES, 1 case: 1 passed\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output has no %q:\n%s", want, out.String())
		}
	}

	got, err := os.ReadFile(filepath.Join(dir, "vax", "out.txt"))
	if err != nil || string(got) != "first line\nsecond line\n" {
		t.Errorf("the file fetched: %q, %v", got, err)
	}

	if _, err := os.Stat(exchangePath("copier")); !os.IsNotExist(err) {
		t.Errorf("the exchange volume is still there: %v", err)
	}

	if t.Failed() {
		capture, _ := os.ReadFile(filepath.Join(dir, "vax", "copier.capture"))
		t.Logf("capture:\n%s", capture)
	}

	// Two probes in the one boot share one volume, which the boot puts
	// in its drive (sharedExchangeRun): with or without --keep-connected,
	// the first mounts it and the second dismounts it.
	second := writeProbe(t, "second", map[string]string{
		"second.probe":  "PROBE second\n    SEND \"data.txt\"\n    FETCH \"COPY.TXT\" AS \"vax/copy.txt\"\nEND PROBE\n",
		"second.script": "TYPE \"COPY DATA.TXT COPY.TXT\"\nWAIT INPUT TIMEOUT 60\n",
		"data.txt":      "first line\nsecond line\n",
	})

	for _, keep := range []bool{false, true} {
		probeOptions.keep = keep

		out.Reset()

		if err := runProbes([]string{dir, second}, &out); err != nil {
			t.Fatalf("keep %v: %v\n%s%s", keep, err, out.String(), messages.String())
		}

		if want := "%GOVAX-I-PROBESRUN, 2 probes run: 2 passed, 0 failed\n"; !strings.HasSuffix(out.String(), want) {
			t.Errorf("keep %v: the output:\n%s", keep, out.String())
		}

		first, _ := os.ReadFile(filepath.Join(dir, "vax", "copier.capture"))
		next, _ := os.ReadFile(filepath.Join(second, "vax", "second.capture"))

		if got, _ := os.ReadFile(filepath.Join(second, "vax", "copy.txt")); string(got) != "first line\nsecond line\n" {
			t.Errorf("keep %v: the second probe's file: %q", keep, got)
		}

		// What the two sessions were sent, not the captures' lines: a
		// capture breaks its lines where the script's statements are
		// noted, and the note of the statement after the mount's TYPE
		// can fall in the middle of the command's echo (": M", then
		// "| OUNT/SYSTEM...") when the host is busy.
		mounts := 0

		for name, capture := range map[string][]byte{"copier": first, "second": next} {
			sent, err := termscript.DecodeCapture(string(capture))
			if err != nil {
				t.Fatalf("keep %v: %s's capture: %v", keep, name, err)
			}

			mounts += strings.Count(string(sent), "$ MOUNT/SYSTEM/NOASSIST DUA1: PROBES\r\n")
		}

		if mounts != 1 {
			t.Errorf("keep %v: %d mounts, want 1\nthe first probe's capture:\n%s\nthe second's:\n%s", keep, mounts, first, next)
		}

		for _, name := range []string{"copier", "second", sharedExchange} {
			if _, err := os.Stat(exchangePath(name)); !os.IsNotExist(err) {
				t.Errorf("keep %v: the exchange volume %s is still there: %v", keep, name, err)
			}
		}
	}
}
