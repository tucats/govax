package termscript

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Tapes in probes (Phase 197, subtask 6): a probe's TAPE and LOAD lines,
// its reels made and brought back, and the connection's TAPE_LOAD and
// TAPE_UNLOAD, which may type the key the connection forbids.

// TestParseProbeTapes: TAPE's FROM and AS in either order, LOAD's drive
// in any of its spellings, and LOCKED.
func TestParseProbeTapes(t *testing.T) {
	t.Parallel()

	src := `PROBE tp
    LOAD scratch ON "_mua1:"
    TAPE scratch AS "vax/scratch.tap"
    TAPE Labelled AS "vax/l.tap" FROM "fixtures/ansi.tap"
    TAPE blank
    LOAD LABELLED ON "MUA0" LOCKED
END PROBE
`

	p, err := ParseProbe(ProbeFile{Name: "tp/tp.probe", Src: src})
	if err != nil {
		t.Fatal(err)
	}

	wantTapes := []ProbeTape{
		{Name: "SCRATCH", As: "vax/scratch.tap", Line: 3},
		{Name: "LABELLED", From: "fixtures/ansi.tap", As: "vax/l.tap", Line: 4},
		{Name: "BLANK", Line: 5},
	}
	if !slices.Equal(p.Tapes, wantTapes) {
		t.Errorf("Tapes %+v,\n want %+v", p.Tapes, wantTapes)
	}

	wantLoads := []ProbeLoad{
		{Tape: "SCRATCH", Device: "MUA1:", Unit: 1, Line: 2},
		{Tape: "LABELLED", Device: "MUA0:", Unit: 0, Locked: true, Line: 6},
	}
	if !slices.Equal(p.Loads, wantLoads) {
		t.Errorf("Loads %+v,\n want %+v", p.Loads, wantLoads)
	}

	if p.Tape("labelled") != &p.Tapes[1] || p.Tape("none") != nil {
		t.Error("Tape finds the wrong reel")
	}
}

// TestParseProbeTapeErrors: each mistake in a TAPE or LOAD is a
// SyntaxError at its line.
func TestParseProbeTapeErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, src string
		line      int
		reason    string
	}{
		{"tape quoted", "PROBE p\n  TAPE \"a\"\nEND PROBE\n", 2, "TAPE is written"},
		{"tape name", "PROBE p\n  TAPE a-b\nEND PROBE\n", 2, "TAPE is written"},
		{"tape long", "PROBE p\n  TAPE " + strings.Repeat("A", 32) + "\nEND PROBE\n", 2, "TAPE is written"},
		{"tape word", "PROBE p\n  TAPE a INTO \"x\"\nEND PROBE\n", 2, "TAPE is written"},
		{"tape from twice", "PROBE p\n  TAPE a FROM \"x\" FROM \"y\"\nEND PROBE\n", 2, "TAPE is written"},
		{"tape no path", "PROBE p\n  TAPE a AS\nEND PROBE\n", 2, "TAPE is written"},
		{"tape twice", "PROBE p\n  TAPE a\n  TAPE A\nEND PROBE\n", 3, "TAPE A already, at line 2"},
		{"load form", "PROBE p\n  TAPE a\n  LOAD a \"MUA0:\"\nEND PROBE\n", 3, "LOAD is written"},
		{"load word", "PROBE p\n  TAPE a\n  LOAD a ON \"MUA0:\" RING\nEND PROBE\n", 3, "LOAD is written"},
		{"load disk", "PROBE p\n  TAPE a\n  LOAD a ON \"DUA1:\"\nEND PROBE\n", 3, "a tape drive"},
		{"load no unit", "PROBE p\n  TAPE a\n  LOAD a ON \"MUA:\"\nEND PROBE\n", 3, "a tape drive"},
		{"load drive twice", "PROBE p\n  TAPE a\n  TAPE b\n  LOAD a ON \"MUA0:\"\n  LOAD b ON \"mua0\"\nEND PROBE\n", 5,
			"the drive MUA0: is loaded already, at line 4"},
		{"load reel twice", "PROBE p\n  TAPE a\n  LOAD a ON \"MUA0:\"\n  LOAD a ON \"MUA1:\"\nEND PROBE\n", 4,
			"the reel A is loaded already, at line 3"},
		{"load no tape", "PROBE p\n  TAPE a\n  LOAD b ON \"MUA0:\"\nEND PROBE\n", 3, "no TAPE B to load"},
	}

	for _, c := range cases {
		_, err := ParseProbe(ProbeFile{Name: "p.probe", Src: c.src})

		var se *SyntaxError
		if !errors.As(err, &se) || se.Line != c.line || !strings.Contains(se.Reason, c.reason) {
			t.Errorf("%s: %v (%+v), want line %d with %q", c.name, err, se, c.line, c.reason)
		}
	}
}

// tapeConnection is the lab connection with simh's way of loading reels:
// Ctrl/E to sim>, which the connection forbids the script.
const tapeConnection = labConnection + `
PROCEDURE TAPE_LOAD unit file LOCKED=NO
    KEY CTRL/E
    WAIT "sim> "
    IF "<$LOCKED>" EQ "YES"
        TYPE "ATTACH -R TQ<$unit> <$file>"
    ELSE
        TYPE "ATTACH TQ<$unit> <$file>"
    END IF
    WAIT "sim> "
    TYPE "CONTINUE"
END PROCEDURE

PROCEDURE TAPE_UNLOAD unit
    KEY CTRL/E
    WAIT "sim> "
    TYPE "DETACH TQ<$unit>"
    WAIT "sim> "
    TYPE "CONTINUE"
END PROCEDURE
`

// tapeLab is the lab connection with TAPE_LOAD and TAPE_UNLOAD, and
// FORBID KEY CTRL/E.
var tapeLab = strings.Replace(tapeConnection, "    ACCOUNT SYSTEM\n", "    ACCOUNT SYSTEM\n    FORBID KEY CTRL/E\n", 1)

// loadTapeLab loads a probe file in dir (written there, with files) with
// the tape lab connection, its reels made in tapes.
func loadTapeLab(t *testing.T, dir, tapes, probe string, files map[string]string) (*LoadedProbe, error) {
	t.Helper()

	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	read := func(name, _ string) (string, string, error) {
		b, err := os.ReadFile(filepath.Join(dir, name))

		return name, string(b), err
	}

	return LoadProbe(ProbeFile{Name: filepath.Join(dir, "lab.probe"), Src: probe}, LoadOptions{
		Connection: &ConnectionFile{Name: "lab.connection", Src: tapeLab},
		Include:    noHostFiles,
		ReadFile:   read,
		Exchange:   "/x/lab.dsk",
		TapeDir:    tapes,
	})
}

// TestProbeTapeSteps: probe in loads each LOAD's reel after its LOGIN,
// probe out unloads them at its end; each reel is named in the tape
// directory and is <$TAPE_name> to the scripts; the connection's
// procedures may type Ctrl/E, which it forbids the script.
func TestProbeTapeSteps(t *testing.T) {
	t.Parallel()

	dir, tapes := filepath.Join(t.TempDir(), "lab"), t.TempDir()

	lp, err := loadTapeLab(t, dir, tapes, `PROBE lab
    TAPE scratch AS "vax/scratch.tap"
    TAPE ansi FROM "ansi.tap"
    LOAD scratch ON "MUA0:"
    LOAD ansi ON "MUA1:" LOCKED
END PROBE
`, map[string]string{
		"lab.script": "TYPE \"<$TAPE_SCRATCH>\"\nTAPE_LOAD 2 \"<$TAPE_ANSI>\"\n",
		"ansi.tap":   "\x00\x00\x00\x00",
	})
	if err != nil {
		t.Fatal(err)
	}

	scratch, ansi := filepath.Join(tapes, "lab-scratch.tap"), filepath.Join(tapes, "lab-ansi.tap")
	if lp.Probe.Tapes[0].Work != scratch || lp.Probe.Tapes[1].Work != ansi {
		t.Errorf("the reels: %+v", lp.Probe.Tapes)
	}

	if got := lp.Scripts[0].Statements[0].Text; got != `TYPE "`+scratch+`"` {
		t.Errorf("<$TAPE_SCRATCH>: %s", got)
	}

	shown := func(sts []*Statement) string {
		var out []string
		for _, st := range sts {
			out = append(out, st.Label+" "+st.Text)
		}

		return strings.Join(out, "\n")
	}

	in, out := shown(lp.In), shown(lp.Out)

	for _, want := range []string{
		"lab.probe:3 LOGIN SYSTEM\n" +
			`lab.probe:4 TAPE_LOAD 0 "` + scratch + `"` + "\n" +
			"lab.probe:4.1 KEY CTRL/E\n",
		`lab.probe:4.6 TYPE "ATTACH TQ0 ` + scratch + `"`,
		`lab.probe:5 TAPE_LOAD 1 "` + ansi + `" LOCKED YES`,
		`lab.probe:5.4 TYPE "ATTACH -R TQ1 ` + ansi + `"`,
		`lab.probe:6 PROBE_DIRECTORY "DUA1:[LAB]"`,
	} {
		if !strings.Contains(in, want) {
			t.Errorf("probe in has no %q:\n%s", want, in)
		}
	}

	for _, want := range []string{
		"lab.probe:8 PROBE_DONE\n",
		"lab.probe:9 TAPE_UNLOAD 0\n",
		`lab.probe:9.3 TYPE "DETACH TQ0"`,
		"lab.probe:10 TAPE_UNLOAD 1\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("probe out has no %q:\n%s", want, out)
		}
	}

	// The script's own call of TAPE_LOAD is the connection's: its KEY
	// CTRL/E loads, and is marked so the run lets it type the key.
	var key *Statement

	for _, st := range lp.Scripts[0].Statements {
		if st.Text == "KEY CTRL/E" {
			key = st
		}
	}

	if key == nil || !key.fromConn || key.Source != "" {
		t.Errorf("the script's TAPE_LOAD's KEY CTRL/E: %+v", key)
	}

	// The script's own Ctrl/E is still refused.
	_, err = loadTapeLab(t, dir, tapes, "PROBE lab\nEND PROBE\n", map[string]string{"lab.script": "KEY CTRL/E\n"})

	var se *SyntaxError
	if !errors.As(err, &se) || !strings.Contains(se.Reason, "forbids") {
		t.Errorf("the script's own Ctrl/E: %v", err)
	}
}

// TestProbeTapeStepsErrors: a fixture that isn't there, and a LOAD
// through a connection with no TAPE_LOAD, are errors of the probe file.
func TestProbeTapeStepsErrors(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "lab")

	_, err := loadTapeLab(t, dir, t.TempDir(), "PROBE lab\n  TAPE a FROM \"gone.tap\"\nEND PROBE\n",
		map[string]string{"lab.script": "TYPE \"X\"\n"})

	var se *SyntaxError
	if !errors.As(err, &se) || se.Line != 2 || !strings.Contains(se.Reason, "the tape gone.tap can't be read") {
		t.Errorf("a missing fixture: %v", err)
	}

	_, err = LoadProbe(ProbeFile{Name: "lab.probe", Src: "PROBE lab\n  TAPE a\n\n  LOAD a ON \"MUA0:\"\nEND PROBE\n"}, LoadOptions{
		Connection: &ConnectionFile{Name: "lab.connection", Src: labConnection},
		Include:    noHostFiles,
		ReadFile:   probeFiles(map[string]string{"lab.script": "TYPE \"X\"\n"}),
	})
	if !errors.As(err, &se) || se.Script != "lab.probe" || se.Line != 4 ||
		!strings.Contains(se.Reason, "TAPE_LOAD, and the connection lab doesn't define it") {
		t.Errorf("no TAPE_LOAD: %v", err)
	}
}

// TestProbeTapeRun: the steps at a VAX that stops at sim>: the reel
// attached and the VAX continued, Ctrl/E typed though the connection
// forbids it, and the reel detached at the end.
func TestProbeTapeRun(t *testing.T) {
	t.Parallel()

	dir, tapes := filepath.Join(t.TempDir(), "lab"), t.TempDir()

	lp, err := loadTapeLab(t, dir, tapes, "PROBE lab\n  TAPE scratch\n  LOAD scratch ON \"MUA0:\"\nEND PROBE\n",
		map[string]string{"lab.script": "TYPE \"ONE\"\n"})
	if err != nil {
		t.Fatal(err)
	}

	const prompt, stopped = "\r\x00$ ", "\r\nSimulation stopped, PC: 8000A000\r\nsim> "

	scratch := filepath.Join(tapes, "lab-scratch.tap")
	f := newFake("$ ", true,
		cue{on: "PROBES\r", send: prompt, waiting: true},
		cue{on: "\x05", send: stopped},
		cue{on: "scratch.tap\r", send: "sim> "},
		cue{on: "CONTINUE\r", send: "", waiting: true},
		cue{on: "[LAB]\r", send: prompt, waiting: true},
		cue{on: "PROBE_DIR\r", send: prompt, waiting: true},
		cue{on: "ONE\r", send: prompt, waiting: true},
		cue{on: "SYS$LOGIN\r", send: prompt, waiting: true},
		cue{on: "PROBE_DIR\r", send: prompt, waiting: true},
		cue{on: "\x05", send: stopped},
		cue{on: "TQ0\r", send: "sim> "},
		cue{on: "CONTINUE\r", send: "", waiting: true},
		cue{on: "DUA1:\r", send: prompt, waiting: true},
		cue{on: "LOGOUT\r", send: "logged out\r\n", end: true})

	sess := NewSession(f, Options{Name: "lab.probe"})
	sess.SetTimeout(5 * time.Second)

	res := lp.Run(sess)

	want := "MOUNT/SYSTEM/NOASSIST DUA1: PROBES\r\x05ATTACH TQ0 " + scratch + "\rCONTINUE\r" +
		"DEFINE/SYSTEM PROBE_DIR DUA1:[LAB]\rSET DEFAULT PROBE_DIR\rONE\r" +
		"SET DEFAULT SYS$LOGIN\rDEASSIGN/SYSTEM PROBE_DIR\r\x05DETACH TQ0\rCONTINUE\rDISMOUNT DUA1:\rLOGOUT\r"
	if got := f.typed(); got != want {
		t.Errorf("typed %q,\n want %q", got, want)
	}

	if len(res.Failures) != 0 {
		t.Errorf("the failures: %+v", res.Failures)
	}
}

// TestProbeReels: MakeReels makes a blank reel and a fixture's copy,
// anew each time; FetchReels copies each reel with an AS, every byte,
// and removes them all.
func TestProbeReels(t *testing.T) {
	t.Parallel()

	dir, tapes, fetch := filepath.Join(t.TempDir(), "lab"), t.TempDir(), t.TempDir()
	fixture := []byte{4, 0, 0, 0, 'V', 'O', 'L', '1', 4, 0, 0, 0, 0, 0, 0, 0}

	lp, err := loadTapeLab(t, dir, tapes, `PROBE lab
    TAPE blank AS "vax/blank.tap"
    TAPE ansi FROM "fix/ansi.tap" AS "vax/ansi.tap"
    TAPE scratch
END PROBE
`, map[string]string{"lab.script": "TYPE \"X\"\n", "fix/ansi.tap": string(fixture)})
	if err != nil {
		t.Fatal(err)
	}

	p := lp.Probe

	// A reel left by an earlier run is made anew.
	if err := os.WriteFile(p.Tapes[0].Work, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := p.MakeReels(); err != nil {
		t.Fatal(err)
	}

	for i, want := range [][]byte{{}, fixture, {}} {
		got, err := os.ReadFile(p.Tapes[i].Work)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("reel %s: %q, %v; want %q", p.Tapes[i].Name, got, err, want)
		}
	}

	// The VAX writes on the reels; the fixture stays as it was.
	written := append(slices.Clone(fixture), 0xFF, 0xFF, 0xFF, 0xFF)
	if err := os.WriteFile(p.Tapes[1].Work, written, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := p.FetchReels(fetch)
	if err != nil {
		t.Fatal(err)
	}

	blank, ansi := filepath.Join(fetch, "vax", "blank.tap"), filepath.Join(fetch, "vax", "ansi.tap")
	if !slices.Equal(got, []string{blank, ansi}) {
		t.Errorf("fetched %q", got)
	}

	if b, _ := os.ReadFile(ansi); !bytes.Equal(b, written) {
		t.Errorf("the fetched reel: %q", b)
	}

	if b, _ := os.ReadFile(filepath.Join(dir, "fix", "ansi.tap")); !bytes.Equal(b, fixture) {
		t.Errorf("the fixture was written: %q", b)
	}

	for _, tp := range p.Tapes {
		if _, err := os.Stat(tp.Work); !os.IsNotExist(err) {
			t.Errorf("reel %s is still there: %v", tp.Name, err)
		}
	}
}

// TestConnectionLinesWidth: a line a connection's procedure types, as
// TAPE_LOAD with a long host path, isn't held to the screen's width; the
// script's own line is.
func TestConnectionLinesWidth(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 90)

	sc, err := ParseWith("w.script", "TAPE_LOAD 0 \"/"+long+"\"\nTYPE \""+long+"\"\n", LoadOptions{
		Connection: &ConnectionFile{Name: "lab.connection", Src: tapeLab},
		Include:    noHostFiles,
	})
	if err != nil {
		t.Fatal(err)
	}

	var labels []string
	for _, w := range sc.Warnings() {
		labels = append(labels, w.Label)
	}

	if !slices.Equal(labels, []string{"2"}) {
		t.Errorf("the warnings: %+v, want only line 2's", sc.Warnings())
	}
}
