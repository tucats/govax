package termscript

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// testProbe is a probe file holding every kind of line.
const testProbe = `! exit175.probe: Phase 175's exit probe.
PROBE exit175
    SCRIPT "exit175.script"
    SCRIPT "more.script"
    SEND "exit175.com"
    SEND "src/ex175.mar" AS "ex175.mar"
    SEND "data.bin" BINARY
    FETCH "EX175.EXE" AS "vax/ex175.exe" BINARY
    FETCH "*.txt" AS "vax/"
    CAPTURE "vax/run.capture"
    ACCOUNT tester
END PROBE
`

// TestParseProbe: each line's parts, in order, names at VMS in capitals.
func TestParseProbe(t *testing.T) {
	t.Parallel()

	p, err := ParseProbe(ProbeFile{Name: "testdata/exit175/exit175.probe", Src: testProbe})
	if err != nil {
		t.Fatal(err)
	}

	if p.Name != "exit175" || p.File != "testdata/exit175/exit175.probe" || p.Capture != "vax/run.capture" || p.Account != "TESTER" {
		t.Errorf("the probe: %+v", p)
	}

	if want := []string{"exit175.script", "more.script"}; !slices.Equal(p.Scripts, want) {
		t.Errorf("Scripts %q, want %q", p.Scripts, want)
	}

	wantSends := []ProbeSend{
		{Host: "exit175.com", VMS: "EXIT175.COM", Line: 5},
		{Host: "src/ex175.mar", VMS: "EX175.MAR", Line: 6},
		{Host: "data.bin", VMS: "DATA.BIN", Binary: true, Line: 7},
	}
	if !slices.Equal(p.Sends, wantSends) {
		t.Errorf("Sends %+v, want %+v", p.Sends, wantSends)
	}

	wantFetches := []ProbeFetch{
		{VMS: "EX175.EXE", Host: "vax/ex175.exe", Binary: true, Line: 8},
		{VMS: "*.TXT", Host: "vax/", Line: 9},
	}
	if !slices.Equal(p.Fetches, wantFetches) {
		t.Errorf("Fetches %+v, want %+v", p.Fetches, wantFetches)
	}

	if !p.NeedsContainer() {
		t.Error("NeedsContainer false with BINARY lines")
	}

	if p.Fetches[0].Wildcard() || !p.Fetches[1].Wildcard() {
		t.Error("Wildcard wrong")
	}
}

// TestParseProbeDefaults: a probe with no SCRIPT runs NAME.script, with
// no CAPTURE writes vax/NAME.capture, with no ACCOUNT uses SYSTEM, and
// with no BINARY line needs no container.
func TestParseProbeDefaults(t *testing.T) {
	t.Parallel()

	p, err := ParseProbe(ProbeFile{Name: "msg157.probe", Src: "PROBE msg157\n  FETCH \"*.TXT\" AS \"vax/\"\nEND PROBE\n! the end\n"})
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(p.Scripts, []string{"msg157.script"}) || p.Capture != "vax/msg157.capture" || p.Account != "SYSTEM" ||
		p.NeedsContainer() || len(p.Sends) != 0 {
		t.Errorf("the probe: %+v", p)
	}
}

// TestParseProbeErrors: each mistake is a SyntaxError at its line.
func TestParseProbeErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, file, src string
		line            int
		reason          string
	}{
		{"empty", "p.probe", "! nothing\n", 1, "has none"},
		{"no end", "p.probe", "PROBE p\n  SCRIPT \"a\"\n", 1, "no END PROBE"},
		{"two blocks", "p.probe", "PROBE p\nEND PROBE\nPROBE q\nEND PROBE\n", 3, "one PROBE block"},
		{"outside", "p.probe", "TYPE \"X\"\nPROBE p\nEND PROBE\n", 1, "comments, not"},
		{"bad name", "p.probe", "PROBE \"p\"\nEND PROBE\n", 1, "PROBE is written"},
		{"directory", "dir/other/p.probe", "PROBE p\nEND PROBE\n", 1, "named other"},
		{"unknown", "p.probe", "PROBE p\n  RUN \"x\"\nEND PROBE\n", 2, "not \"RUN\""},
		{"script word", "p.probe", "PROBE p\n  SCRIPT x\nEND PROBE\n", 2, "SCRIPT is written"},
		{"send form", "p.probe", "PROBE p\n  SEND \"a.com\" TEXT\nEND PROBE\n", 2, "SEND is written"},
		{"send name", "p.probe", "PROBE p\n  SEND \"a.b.c\"\nEND PROBE\n", 2, "NAME.TYPE"},
		{"send no type", "p.probe", "PROBE p\n  SEND \"makefile\"\nEND PROBE\n", 2, "NAME.TYPE"},
		{"send twice", "p.probe", "PROBE p\n  SEND \"a.com\"\n  SEND \"x/A.COM\"\nEND PROBE\n", 3, "at line 2"},
		{"send wild", "p.probe", "PROBE p\n  SEND \"*.com\"\nEND PROBE\n", 2, "NAME.TYPE"},
		{"fetch form", "p.probe", "PROBE p\n  FETCH \"A.EXE\"\nEND PROBE\n", 2, "FETCH is written"},
		{"fetch long", "p.probe", "PROBE p\n  FETCH \"" + strings.Repeat("A", 40) + ".EXE\" AS \"a\"\nEND PROBE\n", 2, "NAME.TYPE"},
		{"fetch dir", "p.probe", "PROBE p\n  FETCH \"*.TXT\" AS \"vax\"\nEND PROBE\n", 2, "ends with"},
		{"capture twice", "p.probe", "PROBE p\n  CAPTURE \"a\"\n  CAPTURE \"b\"\nEND PROBE\n", 3, "at line 2"},
		{"account", "p.probe", "PROBE p\n  ACCOUNT \"SYSTEM\"\nEND PROBE\n", 2, "ACCOUNT is followed"},
		{"account twice", "p.probe", "PROBE p\n  ACCOUNT A\n  ACCOUNT B\nEND PROBE\n", 3, "at line 2"},
	}

	for _, c := range cases {
		_, err := ParseProbe(ProbeFile{Name: c.file, Src: c.src})

		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("%s: %v, want a SyntaxError", c.name, err)

			continue
		}

		if se.Script != c.file || se.Line != c.line || !strings.Contains(se.Reason, c.reason) {
			t.Errorf("%s: %s:%d %q, want line %d with %q", c.name, se.Script, se.Line, se.Reason, c.line, c.reason)
		}
	}
}

// probeFiles is a ReadFile over a map of host paths.
func probeFiles(files map[string]string) Includer {
	return func(name, _ string) (string, string, error) {
		src, ok := files[name]
		if !ok {
			return "", "", errors.New("the file " + name + " can't be read")
		}

		return name, src, nil
	}
}

// TestLoadProbe: a probe's scripts loaded in order with the run's
// connection, which is the loaded probe's.
func TestLoadProbe(t *testing.T) {
	t.Parallel()

	src := "PROBE p\n  SCRIPT \"one.script\"\n  SCRIPT \"two.script\"\nEND PROBE\n"
	lp, err := LoadProbe(ProbeFile{Name: "p.probe", Src: src}, LoadOptions{
		Connection: &ConnectionFile{Name: "test.connection", Src: testConnection},
		Include:    noHostFiles,
		ReadFile: probeFiles(map[string]string{
			"one.script": "TYPE \"ONE\"\n",
			"two.script": "TYPE \"TWO\"\nTYPE \"MORE\"\n",
		}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if len(lp.Scripts) != 2 || lp.Scripts[0].Name != "one.script" || lp.Scripts[1].Name != "two.script" ||
		len(lp.Scripts[1].Statements) != 2 {
		t.Fatalf("the scripts: %+v", lp.Scripts)
	}

	if lp.Connection == nil || lp.Connection.Name != "test" {
		t.Errorf("the connection: %+v", lp.Connection)
	}
}

// TestLoadProbeErrors: a script that can't be read is an error at its
// SCRIPT line, and an error in a script names the script.
func TestLoadProbeErrors(t *testing.T) {
	t.Parallel()

	read := probeFiles(map[string]string{"bad.script": "TYPE \"OK\"\nFROB\n"})

	_, err := LoadProbe(ProbeFile{Name: "p.probe", Src: "PROBE p\n\n  SCRIPT \"gone.script\"\nEND PROBE\n"},
		LoadOptions{Include: noHostFiles, ReadFile: read})

	var se *SyntaxError
	if !errors.As(err, &se) || se.Script != "p.probe" || se.Line != 3 || !strings.Contains(se.Reason, "gone.script") {
		t.Errorf("a missing script: %v", err)
	}

	_, err = LoadProbe(ProbeFile{Name: "p.probe", Src: "PROBE p\n  SCRIPT \"bad.script\"\nEND PROBE\n"},
		LoadOptions{Include: noHostFiles, ReadFile: read})
	if !errors.As(err, &se) || se.Script != "bad.script" || se.Line != 2 {
		t.Errorf("a script's error: %v", err)
	}

	// The default script, NAME.script, is named at line 1.
	_, err = LoadProbe(ProbeFile{Name: "p.probe", Src: "PROBE p\nEND PROBE\n"},
		LoadOptions{Include: noHostFiles, ReadFile: read})
	if !errors.As(err, &se) || se.Line != 1 || !strings.Contains(se.Reason, "p.script") {
		t.Errorf("the default script: %v", err)
	}
}

// labConnection is a connection with a container exchange: a host
// program that logs in itself, its exchange given to its command.
const labConnection = `CONNECTION lab
    TRANSPORT COMMAND "vax vax.ini <$EXCHANGE>"
    LOGGED IN
    ACCOUNT SYSTEM
    EXCHANGE CONTAINER "dua1"
    CONNECT
        WAIT "$ "
    END CONNECT
    DISCONNECT
        TYPE "LOGOUT"
    END DISCONNECT
END CONNECTION
`

// loadLab loads a probe with the lab connection, the exchange at the
// path given, and its scripts from files.
func loadLab(probe, exchange string, files map[string]string) (*LoadedProbe, error) {
	return LoadProbe(ProbeFile{Name: "lab/lab.probe", Src: probe}, LoadOptions{
		Connection: &ConnectionFile{Name: "lab.connection", Src: labConnection},
		Include:    noHostFiles,
		ReadFile:   probeFiles(files),
		Exchange:   exchange,
	})
}

// TestProbeSteps: probe in mounts the exchange and makes the probe's
// directory the default; probe out dismounts it; both are labelled with
// the probe file's name, and <$EXCHANGE> is the run's volume, quoted for
// the shell in TRANSPORT COMMAND.
func TestProbeSteps(t *testing.T) {
	t.Parallel()

	lp, err := loadLab("PROBE lab\n  SEND \"a.com\"\nEND PROBE\n", "/x/it's.dsk",
		map[string]string{"lab.script": "TYPE \"<$EXCHANGE>\"\n", "a.com": "$ EXIT\n"})
	if err != nil {
		t.Fatal(err)
	}

	c := lp.Connection
	if c.Exchange != ExchangeContainer || c.ExchangeDevice != "DUA1:" || c.ExchangeBlocks != 0 ||
		c.Command != `vax vax.ini '/x/it'\''s.dsk'` {
		t.Errorf("the connection: %+v", c)
	}

	if got := lp.Scripts[0].Statements[0].Text; got != `TYPE "/x/it's.dsk"` {
		t.Errorf("the script's <$EXCHANGE>: %s", got)
	}

	shown := func(sts []*Statement) []string {
		var out []string
		for _, st := range sts {
			out = append(out, st.Label+" "+st.Text)
		}

		return out
	}

	// The four lists, numbered on from one another.
	lists := []struct {
		name string
		sts  []*Statement
		want []string
	}{
		{"mount", lp.Mount, []string{
			`lab.probe:1 LOGIN SYSTEM`,
			`lab.probe:2 EXCHANGE_MOUNT "DUA1:" "PROBES" "/x/it's.dsk"`,
			`lab.probe:2.1 TYPE "MOUNT/SYSTEM/NOASSIST DUA1: PROBES"`,
		}},
		{"probe in", lp.In, []string{
			`lab.probe:3 LOGIN SYSTEM`,
			`lab.probe:4 PROBE_DIRECTORY "DUA1:[LAB]"`,
			`lab.probe:4.1 TYPE "DEFINE/SYSTEM PROBE_DIR DUA1:[LAB]"`,
			`lab.probe:4.3 TYPE "SET DEFAULT PROBE_DIR"`,
		}},
		{"probe out", lp.Out, []string{
			`lab.probe:5 LOGIN SYSTEM`,
			`lab.probe:6 PROBE_DONE`,
			`lab.probe:6.1 TYPE "SET DEFAULT SYS$LOGIN"`,
			`lab.probe:6.3 TYPE "DEASSIGN/SYSTEM PROBE_DIR"`,
		}},
		{"dismount", lp.Dismount, []string{
			`lab.probe:7 LOGIN SYSTEM`,
			`lab.probe:8 EXCHANGE_DISMOUNT "DUA1:"`,
			`lab.probe:8.1 TYPE "DISMOUNT DUA1:"`,
		}},
	}

	var all []*Statement

	for _, l := range lists {
		got := shown(l.sts)
		for _, want := range l.want {
			if !slices.Contains(got, want) {
				t.Errorf("%s has no %q:\n%s", l.name, want, strings.Join(got, "\n"))
			}
		}

		all = append(all, l.sts...)
	}

	for _, st := range all {
		if st.Source != "lab/lab.probe" {
			t.Errorf("%s: Source %q", st.Label, st.Source)
		}
	}

	// No exchange: TRANSPORT COMMAND has nothing where <$EXCHANGE> was.
	lp, err = loadLab("PROBE lab\nEND PROBE\n", "", map[string]string{"lab.script": "TYPE \"X\"\n"})
	if err != nil {
		t.Fatal(err)
	}

	if lp.Connection.Command != "vax vax.ini " {
		t.Errorf("the command with no exchange: %q", lp.Connection.Command)
	}
}

// TestProbeStepsErrors: a probe with files and no exchange, a BINARY file
// over a typed one, a typed one (not there yet), an account the
// connection doesn't name, and a connection replacing only some of
// probe.inc's procedures, each an error of the probe file's.
func TestProbeStepsErrors(t *testing.T) {
	t.Parallel()

	typed := strings.Replace(labConnection, `EXCHANGE CONTAINER "dua1"`, "EXCHANGE TYPED", 1)
	none := strings.Replace(labConnection, `    EXCHANGE CONTAINER "dua1"`+"\n", "", 1)
	partial := "PROCEDURE EXCHANGE_MOUNT d l c\n    TYPE \"M\"\nEND PROCEDURE\n" + labConnection

	cases := []struct {
		name, conn, probe string
		line              int
		reason            string
	}{
		{"no exchange", none, "! x\nPROBE lab\n  FETCH \"A.LIS\" AS \"a.lis\"\nEND PROBE\n", 2,
			"the probe sends or fetches files, and the connection lab has no exchange (an EXCHANGE line) to move them"},
		{"binary typed", typed, "PROBE lab\n  SEND \"a.com\"\n  FETCH \"A.EXE\" AS \"a.exe\" BINARY\nEND PROBE\n", 3,
			"a BINARY file travels in a container exchange, and the connection lab's is typed"},
		{"a file to send", typed, "PROBE lab\n  SEND \"a.com\"\n  SEND \"gone.com\"\nEND PROBE\n", 3, "the file gone.com can't be read"},
		{"account", labConnection, "PROBE lab\n  ACCOUNT TESTER\nEND PROBE\n", 1, "the probe's own steps: "},
		{"partial", partial, "PROBE lab\nEND PROBE\n", 1,
			"EXCHANGE_MOUNT is defined at line 1 of lab.connection, but not PROBE_DIRECTORY, PROBE_DONE, and EXCHANGE_DISMOUNT"},
	}

	for _, c := range cases {
		_, err := LoadProbe(ProbeFile{Name: "lab.probe", Src: c.probe}, LoadOptions{
			Connection: &ConnectionFile{Name: "lab.connection", Src: c.conn},
			Include:    noHostFiles,
			ReadFile:   probeFiles(map[string]string{"lab.script": "TYPE \"X\"\n", "a.com": "$ EXIT\n"}),
		})

		var se *SyntaxError
		if !errors.As(err, &se) || se.Script != "lab.probe" || se.Line != c.line || !strings.Contains(se.Reason, c.reason) {
			t.Errorf("%s: %v (%+v), want line %d with %q", c.name, err, se, c.line, c.reason)
		}
	}
}

// TestProbeRun: CONNECT, probe in, each script with its CLEANUP, probe
// out, and DISCONNECT, in that order; the cases are both scripts'. Then a
// MOUNT that fails: no script runs, and probe out still does.
func TestProbeRun(t *testing.T) {
	t.Parallel()

	lp, err := loadLab("PROBE lab\n  SCRIPT \"one.script\"\n  SCRIPT \"two.script\"\nEND PROBE\n", "/x/run.dsk", map[string]string{
		"one.script": "CASE A01\n    TYPE \"ONE\"\nEND CASE\n",
		"two.script": "CASE B01\n    TYPE \"TWO\"\nEND CASE\nCLEANUP\n    TYPE \"TIDY\"\nEND CLEANUP\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	const prompt = "\r\x00$ "

	f := newFake("$ ", true,
		cue{on: "PROBES\r", send: "%MOUNT-I-MOUNTED, PROBES mounted on _DUA1:\r\n" + prompt, waiting: true},
		cue{on: "[LAB]\r", send: prompt, waiting: true},
		cue{on: "PROBE_DIR\r", send: prompt, waiting: true},
		cue{on: "ONE\r", send: prompt, waiting: true},
		cue{on: "TWO\r", send: prompt, waiting: true},
		cue{on: "TIDY\r", send: prompt, waiting: true},
		cue{on: "SYS$LOGIN\r", send: prompt, waiting: true},
		cue{on: "PROBE_DIR\r", send: prompt, waiting: true},
		cue{on: "DUA1:\r", send: prompt, waiting: true},
		cue{on: "LOGOUT\r", send: "logged out\r\n", end: true})

	sess := NewSession(f, Options{Name: "lab.probe"})
	sess.SetTimeout(5 * time.Second)

	res := lp.Run(sess)

	want := "MOUNT/SYSTEM/NOASSIST DUA1: PROBES\rDEFINE/SYSTEM PROBE_DIR DUA1:[LAB]\rSET DEFAULT PROBE_DIR\rONE\rTWO\rTIDY\r" +
		"SET DEFAULT SYS$LOGIN\rDEASSIGN/SYSTEM PROBE_DIR\rDISMOUNT DUA1:\rLOGOUT\r"
	if got := f.typed(); got != want {
		t.Errorf("typed %q,\n want %q", got, want)
	}

	if len(res.Failures) != 0 || len(res.Cases) != 2 || res.Cases[0].Case.ID != "A01" || res.Cases[1].Case.ID != "B01" ||
		res.Cases[0].Outcome != Passed || res.Cases[1].Outcome != Passed {
		t.Errorf("the result: failures %+v, cases %+v", res.Failures, res.Cases)
	}

	for _, note := range []string{"# probe lab.probe started\n", "# script one.script started\n", "# script two.script started\n",
		"# lab.probe:2.1 TYPE \"MOUNT/SYSTEM/NOASSIST DUA1: PROBES\"\n"} {
		if !strings.Contains(res.Capture, note) {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}

	// MOUNT fails: probe in stops there, no script runs, probe out does.
	f = newFake("$ ", true,
		cue{on: "PROBES\r", send: "%MOUNT-F-NOSUCHDEV, no such device\r\n" + prompt, waiting: true},
		cue{on: "SYS$LOGIN\r", send: prompt, waiting: true},
		cue{on: "PROBE_DIR\r", send: "%SYSTEM-F-NOLOGNAM, no logical name match\r\n" + prompt, waiting: true},
		cue{on: "LOGOUT\r", send: "logged out\r\n", end: true})

	sess = NewSession(f, Options{Name: "lab.probe"})
	sess.SetTimeout(5 * time.Second)

	res = lp.Run(sess)

	if got, want := f.typed(), "MOUNT/SYSTEM/NOASSIST DUA1: PROBES\rSET DEFAULT SYS$LOGIN\rDEASSIGN/SYSTEM PROBE_DIR\rLOGOUT\r"; got != want {
		t.Errorf("after a failed MOUNT, typed %q, want %q", got, want)
	}

	if len(res.Failures) != 2 || res.Failures[0].Reason != "the exchange volume can't be mounted on DUA1:" ||
		res.Failures[1].Reason != "PROBE_DIR can't be deassigned" || res.Cases[0].Outcome != NotRun {
		t.Errorf("the failures: %+v, cases %+v", res.Failures, res.Cases)
	}

	for _, note := range []string{"# the probe's steps before its scripts failed, so its scripts don't run\n",
		"# the probe's steps after its scripts failed\n"} {
		if !strings.Contains(res.Capture, note) {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}
}

// TestProbeRunHalted: a connection's WATCH ... HALTED seen in a probe's
// first script ends the run's typing at the target: the second script,
// the CLEANUP, probe out, and the exchange's dismount don't run, and the
// connection's HALTED block runs in DISCONNECT's place.
func TestProbeRunHalted(t *testing.T) {
	t.Parallel()

	conn := strings.Replace(labConnection, "    DISCONNECT\n", "    WATCH \"%SIM-ERROR:\" HALTED\n"+
		"    HALTED\n        TYPE \"EXIT\"\n    END HALTED\n    DISCONNECT\n", 1)

	lp, err := LoadProbe(ProbeFile{Name: "lab/lab.probe", Src: "PROBE lab\n  SCRIPT \"one.script\"\n  SCRIPT \"two.script\"\nEND PROBE\n"},
		LoadOptions{
			Connection: &ConnectionFile{Name: "lab.connection", Src: conn},
			Include:    noHostFiles,
			ReadFile: probeFiles(map[string]string{
				"one.script": "CASE A01\n    TYPE \"ONE\"\n    WAIT \"$ \"\nEND CASE\nCLEANUP\n    TYPE \"TIDY\"\nEND CLEANUP\n",
				"two.script": "CASE B01\n    TYPE \"TWO\"\nEND CASE\n",
			}),
			Exchange: "/x/run.dsk",
		})
	if err != nil {
		t.Fatal(err)
	}

	const prompt = "\r\x00$ "

	f := newFake("$ ", true,
		cue{on: "PROBES\r", send: "%MOUNT-I-MOUNTED, PROBES mounted on _DUA1:\r\n" + prompt, waiting: true},
		cue{on: "[LAB]\r", send: prompt, waiting: true},
		cue{on: "PROBE_DIR\r", send: prompt, waiting: true},
		cue{on: "ONE\r", send: "%SIM-ERROR: Unexpected internal error\r\nsim> ", waiting: true},
		cue{on: "EXIT\r", send: "Goodbye\r\n", end: true})

	sess := NewSession(f, Options{Name: "lab.probe"})
	sess.SetTimeout(5 * time.Second)

	res := lp.Run(sess)

	want := "MOUNT/SYSTEM/NOASSIST DUA1: PROBES\rDEFINE/SYSTEM PROBE_DIR DUA1:[LAB]\rSET DEFAULT PROBE_DIR\rONE\rEXIT\r"
	if got := f.typed(); got != want {
		t.Errorf("typed %q,\n want %q", got, want)
	}

	for _, note := range []string{
		"# the target has halted, so the CLEANUP doesn't run\n",
		"# the target has halted, so the script two.script doesn't run\n",
		"# the target has halted, so the probe's steps after its scripts don't run\n",
	} {
		if !strings.Contains(res.Capture, note) {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}

	if len(res.Cases) != 2 || res.Cases[0].Outcome != Failed || res.Cases[1].Outcome != NotRun {
		t.Errorf("cases: %+v", res.Cases)
	}
}

// TestProbeRunSeveral: two probes in one session, CONNECT before the
// first and DISCONNECT after the last; each mounts its own exchange, or,
// shared, the first mounts it and the last dismounts it. Each probe's
// Result has its own capture, cases, and failures, and Begin comes before
// each probe's first event.
func TestProbeRunSeveral(t *testing.T) {
	t.Parallel()

	load := func(name, script string) *LoadedProbe {
		t.Helper()

		lp, err := LoadProbe(ProbeFile{Name: name + "/" + name + ".probe", Src: "PROBE " + name + "\nEND PROBE\n"}, LoadOptions{
			Connection: &ConnectionFile{Name: "lab.connection", Src: labConnection},
			Include:    noHostFiles,
			ReadFile:   probeFiles(map[string]string{name + ".script": script}),
			Exchange:   "/x/probes.dsk",
		})
		if err != nil {
			t.Fatal(err)
		}

		return lp
	}

	const prompt = "\r\x00$ "

	ok := func(on string) cue { return cue{on: on, send: prompt, waiting: true} }

	for _, shared := range []bool{false, true} {
		one := load("one", "CASE A01\n    TYPE \"ONE\"\nEND CASE\n")
		two := load("two", "CASE B01\n    TYPE \"TWO\"\n    WAIT \"never\" TIMEOUT 0.2\nEND CASE\n")

		mount := cue{on: "PROBES\r", send: "%MOUNT-I-MOUNTED, PROBES mounted on _DUA1:\r\n" + prompt, waiting: true}
		dirs := func(name string) []cue {
			return []cue{ok("[" + name + "]\r"), ok("PROBE_DIR\r")}
		}
		done := []cue{ok("SYS$LOGIN\r"), ok("PROBE_DIR\r")}

		cues := []cue{mount}
		cues = append(cues, dirs("ONE")...)
		cues = append(cues, ok("ONE\r"))
		cues = append(cues, done...)

		if !shared {
			cues = append(cues, ok("DUA1:\r"), mount)
		}

		cues = append(cues, dirs("TWO")...)
		cues = append(cues, ok("TWO\r"))
		cues = append(cues, done...)
		cues = append(cues, ok("DUA1:\r"), cue{on: "LOGOUT\r", send: "logged out\r\n", end: true})

		f := newFake("$ ", true, cues...)

		var began []int

		sess := NewSession(f, Options{})
		sess.SetTimeout(5 * time.Second)

		pr := &ProbeRun{Probes: []*LoadedProbe{one, two}, Shared: shared, Begin: func(i int) { began = append(began, i) }}
		res := pr.Run(sess)

		dir := func(name string) string {
			return "DEFINE/SYSTEM PROBE_DIR DUA1:[" + name + "]\rSET DEFAULT PROBE_DIR\r"
		}

		const put = "SET DEFAULT SYS$LOGIN\rDEASSIGN/SYSTEM PROBE_DIR\r"

		want := "MOUNT/SYSTEM/NOASSIST DUA1: PROBES\r" + dir("ONE") + "ONE\r" + put
		if !shared {
			want += "DISMOUNT DUA1:\rMOUNT/SYSTEM/NOASSIST DUA1: PROBES\r"
		}

		want += dir("TWO") + "TWO\r" + put + "DISMOUNT DUA1:\rLOGOUT\r"

		if got := f.typed(); got != want {
			t.Errorf("shared %v: typed %q,\n want %q", shared, got, want)
		}

		if !slices.Equal(began, []int{0, 1}) || len(res) != 2 {
			t.Fatalf("shared %v: began %v, %d results", shared, began, len(res))
		}

		if r := res[0]; r.Script != "one/one.probe" || !r.OK() || len(r.Cases) != 1 || r.Cases[0].Outcome != Passed ||
			!strings.HasPrefix(r.Capture, "# probe one/one.probe started\n") ||
			!strings.HasSuffix(r.Capture, "# probe one/one.probe ended, 0 failures\n# 1 case: 1 passed\n") ||
			strings.Contains(r.Capture, `TYPE "TWO"`) {
			t.Errorf("shared %v: the first probe's result: %+v\n%s", shared, r.Failures, r.Capture)
		}

		if r := res[1]; r.Script != "two/two.probe" || len(r.Failures) != 1 || len(r.Cases) != 1 || r.Cases[0].Outcome != Failed ||
			!strings.HasPrefix(r.Capture, "# probe two/two.probe started\n") || !strings.Contains(r.Capture, "TYPE \"LOGOUT\"") ||
			!strings.HasSuffix(r.Capture, "# probe two/two.probe ended, 1 failure\n# 1 case: 1 failed\n") ||
			strings.Contains(r.Capture, `TYPE "ONE"`) {
			t.Errorf("shared %v: the second probe's result: %+v\n%s", shared, r.Failures, r.Capture)
		}

		// The session is finished: Finish adds nothing more.
		if all := sess.Finish(); strings.Count(all.Capture, "ended,") != 2 {
			t.Errorf("shared %v: the session's capture:\n%s", shared, all.Capture)
		}
	}
}

// TestProbeTypedSteps: a typed exchange's steps: the probe's directory
// made, each file typed into CREATE (a line wider than the screen among
// them, which TYPE FILE takes in a probe's steps), each fetch received
// into its host path from FetchDir, and the exchange ended.
func TestProbeTypedSteps(t *testing.T) {
	t.Parallel()

	typed := strings.Replace(labConnection, `EXCHANGE CONTAINER "dua1"`, "EXCHANGE TYPED", 1)
	long := strings.Repeat("x", 200)

	lp, err := LoadProbe(ProbeFile{Name: "lab/lab.probe", Src: "PROBE lab\n  SEND \"a.com\"\n  FETCH \"A.LIS\" AS \"vax/a.lis\"\n  FETCH \"*.TXT\" AS \"vax/\"\nEND PROBE\n"},
		LoadOptions{
			Connection: &ConnectionFile{Name: "lab.connection", Src: typed},
			Include:    noHostFiles,
			ReadFile:   probeFiles(map[string]string{"lab.script": "TYPE \"X\"\n", "a.com": "$ WRITE SYS$OUTPUT \"" + long + "\"\n"}),
			FetchDir:   "/out",
		})
	if err != nil {
		t.Fatal(err)
	}

	shown := func(sts []*Statement) []string {
		var out []string
		for _, st := range sts {
			out = append(out, st.Label+" "+st.Text)
		}

		return out
	}

	in, out := shown(lp.In), shown(lp.Out)

	for _, want := range []string{
		`lab.probe:1 LOGIN SYSTEM`,
		`lab.probe:2 TYPED_DIRECTORY "LAB"`,
		`lab.probe:2.3 TYPE "CREATE/DIRECTORY/PROTECTION=(W:RWED) [.LAB]"`,
		`lab.probe:3 TYPED_SEND "A.COM" "a.com"`,
		`lab.probe:3.3.1 TYPE "$ WRITE SYS$OUTPUT ""` + long + `"""`,
	} {
		if !slices.Contains(in, want) {
			t.Errorf("probe in has no %q:\n%s", want, strings.Join(in, "\n"))
		}
	}

	for _, want := range []string{
		`lab.probe:4 LOGIN SYSTEM`,
		`lab.probe:5 RECEIVE FILE "A.LIS" INTO "/out/vax/a.lis"`,
		`lab.probe:6 RECEIVE FILE "*.TXT" INTO "/out/vax"`,
		`lab.probe:7 TYPED_DONE`,
	} {
		if !slices.Contains(out, want) {
			t.Errorf("probe out has no %q:\n%s", want, strings.Join(out, "\n"))
		}
	}

	// RECEIVE FILE is a probe's own: a script can't write host files.
	_, err = ParseWith("probe.script", "RECEIVE FILE \"A.LIS\" INTO \"a.lis\"\n", LoadOptions{Include: noHostFiles})

	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 1 || !strings.Contains(se.Reason, "only a probe's own steps may") {
		t.Errorf("RECEIVE FILE in a script: %v", err)
	}
}

// TestReceiveFile: RECEIVE FILE at a fake VMS: the settings read and put
// back, a file's records written as lines (a tab and a form feed as they
// came, VMS's CR before the first record dropped), a wildcard's matches
// each into the directory, and a file TYPE couldn't type a failure that
// doesn't stop the others.
func TestReceiveFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	const (
		prompt = "\r\x00$ "
		show   = "Terminal: _OPA0:      Device_Type: VT100         Owner: SYSTEM\r\n\r\n" +
			"   Input:     300     LFfill:  0      Width:  80      Parity: None\r\n\r\n" +
			"   Interactive        Echo               Type_ahead         No Escape\r\n" +
			"   No Hostsync        TTsync             Lowercase          No Tab\r\n" +
			"   Wrap               Scope              No Remote          No Eightbit\r\n" +
			"   Broadcast          No Readsync        No Form            Fulldup\r\n"
		good = "  $STATUS == \"%X10000001\"\r\n"
		bad  = "  $STATUS == \"%X10951238\"\r\n"
	)

	echo := func(command, output string) cue {
		return cue{on: command + "\r", send: command + "\r\n" + output + prompt, waiting: true}
	}

	sc, err := ParseWith("library:test", "RECEIVE FILE \"A.LIS\" INTO \""+filepath.Join(dir, "a.lis")+"\"\n"+
		"RECEIVE FILE \"*.TXT\" INTO \""+filepath.Join(dir, "all")+"\"\n", LoadOptions{Include: noHostFiles})
	if err != nil {
		t.Fatal(err)
	}

	f := newFake("", true,
		echo("SHOW TERMINAL", "\r"+show),
		echo("SET TERMINAL/TAB/NOWRAP/FORM/WIDTH=255", "\x1b[?3h\x1b>"),
		echo("TYPE A.LIS", "\rone\r\n\ttab\r\n\f\r\nlast  \r\n"),
		echo("SHOW SYMBOL $STATUS", "\r"+good),
		echo("SET TERMINAL/WIDTH=80/NOTAB/WRAP/NOFORM", "\x1b[?3l\x1b>"),
		echo("SHOW TERMINAL", "\r"+show),
		echo("SET TERMINAL/TAB/NOWRAP/FORM/WIDTH=255", ""),
		echo("DIRECTORY/NOHEADING/NOTRAILING *.TXT", "\rDUA1:[PROBES]B.TXT;2\r\nDUA1:[PROBES]C.TXT;1\r\n"),
		echo("TYPE B.TXT", "\rbee\r\n"),
		echo("SHOW SYMBOL $STATUS", "\r"+bad),
		echo("TYPE C.TXT", "\rsea\r\n"),
		echo("SHOW SYMBOL $STATUS", "\r"+good),
		echo("SET TERMINAL/WIDTH=80/NOTAB/WRAP/NOFORM", ""))

	sess := NewSession(f, Options{Name: "receive"})
	sess.SetTimeout(5 * time.Second)
	sess.SetFailureStop(false)

	res := sc.Run(sess)

	if got, err := os.ReadFile(filepath.Join(dir, "a.lis")); err != nil || string(got) != "one\n\ttab\n\f\nlast  \n" {
		t.Errorf("a.lis: %q, %v", got, err)
	}

	if got, err := os.ReadFile(filepath.Join(dir, "all", "c.txt")); err != nil || string(got) != "sea\n" {
		t.Errorf("c.txt: %q, %v", got, err)
	}

	if _, err := os.Stat(filepath.Join(dir, "all", "b.txt")); err == nil {
		t.Error("b.txt was written")
	}

	if len(res.Failures) != 1 || res.Failures[0].Line != 2 || res.Failures[0].Reason != "not received: B.TXT (TYPE's status was %X10951238)" {
		t.Errorf("failures: %+v\n%s", res.Failures, res.Capture)
	}

	if got := f.typed(); !strings.HasSuffix(got, "SET TERMINAL/WIDTH=80/NOTAB/WRAP/NOFORM\r") {
		t.Errorf("the settings weren't put back last: %q", got)
	}
}

// TestProbeSelect: a probe's cases are its scripts', in order: a range
// may run from one script into the next, --from starts in either, and an
// id none of them has is an error naming the probe's scripts.
func TestProbeSelect(t *testing.T) {
	t.Parallel()

	lp, err := loadLab("PROBE lab\n  SCRIPT \"one.script\"\n  SCRIPT \"two.script\"\nEND PROBE\n", "/x/sel.dsk", map[string]string{
		"one.script": "CASE A01\nEND CASE\nCASE A02\nEND CASE\n",
		"two.script": "CASE B01\nEND CASE\nCASE B02\nEND CASE\n",
	})
	if err != nil {
		t.Fatal(err)
	}

	chosen := func() string {
		var ids []string

		for _, sc := range lp.Scripts {
			for i, c := range sc.Cases() {
				if sc.isSelected(i) {
					ids = append(ids, c.ID)
				}
			}
		}

		return strings.Join(ids, ",")
	}

	for _, c := range []struct {
		sel  Selection
		want string
	}{
		{Selection{Cases: "A02-B01"}, "A02,B01"},
		{Selection{From: "B01"}, "B01,B02"},
		{Selection{Cases: "A01,B02"}, "A01,B02"},
	} {
		if err := lp.Select(c.sel); err != nil || chosen() != c.want {
			t.Errorf("%+v: %v, chose %s, want %s", c.sel, err, chosen(), c.want)
		}
	}

	if err := lp.Select(Selection{Cases: "C01"}); err == nil || err.Error() != "case C01 is not in the probe's scripts" {
		t.Errorf("an id not there: %v", err)
	}
}
