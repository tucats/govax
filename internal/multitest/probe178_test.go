package multitest

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestProbeAtGovax: a probe run at govax as `govax probe` runs it
// through the govax connection (docs/planning/PHASE-178 - running
// probes.md, subtask 5): the exchange volume built with the files it
// sends, mounted /SYSTEM on DUA1: by probe in, its directory the
// script's default; the script's files made there; probe out putting
// it away; and the files fetched copied off it, one by name and the
// rest by a wildcard.
func TestProbeAtGovax(t *testing.T) {
	testproc.Parallel(t)

	dir := filepath.Join(t.TempDir(), "demo")
	files := map[string]string{
		"demo.probe": `! demo.probe: a probe of the container exchange at govax.
PROBE demo
    SEND "make.com"
    SEND "data/in.txt" AS "IN.TXT"
    FETCH "OUT.TXT" AS "vax/out.txt"
    FETCH "*.LIS" AS "vax/"
END PROBE
`,
		"demo.script": `INCLUDE "dcl.inc"
LOGIN SYSTEM
CASE D01 "the probe's files"
    DCL "SHOW DEFAULT"
    DCL "@MAKE"
    DCL "DIRECTORY"
END CASE
`,
		"make.com": `$ COPY IN.TXT OUT.TXT
$ OPEN/WRITE F A.LIS
$ WRITE F "alpha"
$ CLOSE F
$ OPEN/WRITE F B.LIS
$ WRITE F "beta"
$ CLOSE F
`,
		"data/in.txt": "one\n\ttwo\nthree\n",
	}

	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	s := New(t, Options{DrivenConsole: true, SystemVolume: true})
	out := t.TempDir()

	res, written := s.RunProbe(filepath.Join(dir, "demo.probe"), out)

	if len(res.Failures) != 0 {
		t.Fatalf("failures %+v:\n%s", res.Failures, res.Capture)
	}

	want := []string{filepath.Join(out, "vax", "out.txt"), filepath.Join(out, "vax", "a.lis"), filepath.Join(out, "vax", "b.lis")}
	if !slices.Equal(written, want) {
		t.Errorf("fetched %q, want %q", written, want)
	}

	for path, text := range map[string]string{want[0]: files["data/in.txt"], want[1]: "alpha\n", want[2]: "beta\n"} {
		if got, err := os.ReadFile(path); err != nil || string(got) != text {
			t.Errorf("%s: %q (%v), want %q", path, got, err, text)
		}
	}

	for _, note := range []string{
		"# demo.probe:2.2 TYPE \"MOUNT/SYSTEM DUA1: \"\"",
		"# demo.probe:3 PROBE_DIRECTORY \"DUA1:[DEMO]\"\n",
		"# 3 CASE D01 \"the probe's files\"\n",
		"# demo.probe:2.5 TYPE \"DISMOUNT DUA1:\"\n",
		"# 1 case: 1 passed\n",
	} {
		if !strings.Contains(res.Capture, note) {
			t.Errorf("the capture has no %q:\n%s", note, res.Capture)
		}
	}
}
