package termscript

import (
	"errors"
	"slices"
	"strings"
	"testing"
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
