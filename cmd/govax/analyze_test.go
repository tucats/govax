package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/obj"
)

func TestAnalyzeCommand(t *testing.T) {
	cases := []struct {
		files []string
		flags analyzeFlags
		want  string
	}{
		{[]string{"a.obj"}, analyzeFlags{}, `ANALYZE/OBJECT "a.obj"`},
		{[]string{"a", "b"}, analyzeFlags{output: true, records: []string{"gsd", "eom"}}, `ANALYZE/OBJECT/GSD/EOM/OUTPUT "a","b"`},
		{[]string{"x.olb"}, analyzeFlags{output: true, outputFile: "x.anl", include: []string{"M*"}}, `ANALYZE/OBJECT/OUTPUT="x.anl"/INCLUDE=("M*") "x.olb"`},
		{[]string{"p.exe"}, analyzeFlags{image: true}, `ANALYZE/IMAGE "p.exe"`},
		{[]string{"p"}, analyzeFlags{image: true, header: true, output: true}, `ANALYZE/IMAGE/HEADER/OUTPUT "p"`},
		{[]string{"p"}, analyzeFlags{image: true, fixups: true}, `ANALYZE/IMAGE/FIXUP_SECTION "p"`},
	}

	for _, c := range cases {
		got, err := analyzeCommand(c.files, c.flags)
		if err != nil || got != c.want {
			t.Errorf("analyzeCommand(%v, %+v) = %q, %v, want %q", c.files, c.flags, got, err, c.want)
		}
	}

	// Options of the other kind of analysis.
	for _, f := range []analyzeFlags{
		{image: true, records: []string{"gsd"}},
		{image: true, include: []string{"M"}},
		{header: true},
		{fixups: true},
	} {
		if got, err := analyzeCommand([]string{"a"}, f); err == nil {
			t.Errorf("analyzeCommand(%+v) = %q, want an error", f, got)
		}
	}
}

// TestRun_analyzeOneShot analyzes a real VMS object with a one-shot
// command, as govax analyze would.
func TestRun_analyzeOneShot(t *testing.T) {
	out := filepath.Join(t.TempDir(), "Hello.Anl")
	
	command, err := analyzeCommand([]string{"../../testdata/mar/vax/hello.obj"}, analyzeFlags{output: true, outputFile: out})
	if err != nil {
		t.Fatal(err)
	}

	if err := run(nil, 0, 0, os.Stdout, nil, []string{command}); err != nil {
		t.Fatalf("%s: %v", command, err)
	}

	text, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(text), "The analysis uncovered NO errors.") {
		t.Errorf("the report:\n%s", text)
	}
}

// TestRun_analyzeImageOneShot analyzes a real VMS image with a one-shot
// command, as govax analyze --image would.
func TestRun_analyzeImageOneShot(t *testing.T) {
	out := filepath.Join(t.TempDir(), "Prog.Ani")

	command, err := analyzeCommand([]string{"../../testdata/link/vax/prog.exe"}, analyzeFlags{image: true, output: true, outputFile: out})
	if err != nil {
		t.Fatal(err)
	}

	if err := run(nil, 0, 0, os.Stdout, nil, []string{command}); err != nil {
		t.Fatalf("%s: %v", command, err)
	}

	text, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"\f\nAnalyze Image ", "IMAGE ACTIVATOR FIXUP SECTION", "The analysis uncovered NO errors."} {
		if !strings.Contains(string(text), want) {
			t.Errorf("no %q in the report:\n%s", want, text)
		}
	}
}

// TestAnalyzeDiskStructure runs --disk-structure on a container with a
// lost file, then with --list (Phase 163, Decision 5).
func TestAnalyzeDiskStructure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	v, err := damage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := v.RemoveEntry(damage.SampleSmall1); err != nil {
		t.Fatal(err)
	}

	if err := v.Close(); err != nil {
		t.Fatal(err)
	}

	want := "%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS\n" +
		"-SYSTEM-W-NOSUCHFILE, no such file\n" +
		"%ANALDISK-W-LOSTHEADER, file (15,1,1) SMALL.TXT;1\n" +
		"\tnot found in a directory\n"

	var out bytes.Buffer
	if err := analyzeDiskStructure([]string{path}, analyzeFlags{diskStructure: true}, &out); err != nil {
		t.Fatal(err)
	}

	if out.String() != want {
		t.Errorf("--disk-structure:\n%s\nwant\n%s", out.String(), want)
	}

	out.Reset()
	if err := analyzeDiskStructure([]string{path}, analyzeFlags{diskStructure: true, list: true}, &out); err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(out.String(), want+"Listing of index file on sample.dsk\n") {
		t.Errorf("--list:\n%s", out.String())
	}

	// --repair: the same report, the file entered in [SYSLOST], and the
	// next run clean.
	out.Reset()
	if err := analyzeDiskStructure([]string{path}, analyzeFlags{diskStructure: true, repair: true}, &out); err != nil {
		t.Fatal(err)
	}

	if out.String() != want {
		t.Errorf("--repair:\n%s\nwant\n%s", out.String(), want)
	}

	out.Reset()
	if err := analyzeDiskStructure([]string{path}, analyzeFlags{diskStructure: true}, &out); err != nil {
		t.Fatal(err)
	}

	if clean := want[:strings.Index(want, "%ANALDISK-W")]; out.String() != clean {
		t.Errorf("after --repair:\n%s", out.String())
	}

	// --usage: the usage file, its records as a volume file's lie in its
	// blocks; the first the identification record, then one per file.
	usage := filepath.Join(t.TempDir(), "usage.dat")

	out.Reset()
	if err := analyzeDiskStructure([]string{path}, analyzeFlags{diskStructure: true, usage: usage, homeBlocks: true}, &out); err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(out.String(), "%ANALDISK-I-ENDHMSCAN, home block scan completed RVN 1\n") {
		t.Errorf("--homeblocks:\n%s", out.String())
	}

	data, err := os.ReadFile(usage)
	if err != nil {
		t.Fatal(err)
	}

	records, err := obj.ReadRecords(bytes.NewReader(data))
	if err != nil || len(records) < 2 || len(records[0]) != 61 || records[0][0] != 1 || records[1][0] != 2 {
		t.Errorf("--usage's file: %d records, %v", len(records), err)
	}

	// A file that is no volume: FINDHOME.
	junk := filepath.Join(t.TempDir(), "junk.dsk")
	if err := os.WriteFile(junk, make([]byte, 100*512), 0o600); err != nil {
		t.Fatal(err)
	}

	err = analyzeDiskStructure([]string{junk}, analyzeFlags{diskStructure: true}, &out)
	if err == nil || !strings.Contains(err.Error(), "%ANALDISK-F-FINDHOME, no valid home block, RVN 1") {
		t.Errorf("a container with no volume: %v", err)
	}

	if err := analyzeDiskStructure([]string{path}, analyzeFlags{diskStructure: true, image: true}, &out); err == nil {
		t.Error("--disk-structure took --image")
	}
}
