package dclcmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// These tests run the PLI command on a Context of its own, without a
// console, so they stay quick (docs/planning/PHASE-119 - PLI support.md,
// Decision 20). newFortranContext serves: a fresh volume, DUA0: and the
// default, holding the files given.

// metricProgram is a small PL/I program for the tests.
var metricProgram = []string{
	"METRIC: PROCEDURE OPTIONS(MAIN);",
	"    PUT SKIP LIST('Hello');",
	"END METRIC;",
}

// readVolumeFile returns the lines of a file on the test volume, or fails.
func readVolumeFile(t *testing.T, c *Context, name string) []string {
	t.Helper()

	records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: name}, rms.TextRecords)
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}

	return recordLines(records)
}

// volumeFileExists reports whether a file is on the test volume.
func volumeFileExists(c *Context, name string) bool {
	_, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: name}, rms.TextRecords)

	return err == nil
}

// statusOf returns a SetStatus that records the status set, and where.
func statusOf(c *Context) *uint32 {
	var status uint32

	c.SetStatus = func(s uint32) { status = s }

	return &status
}

// TestPLIVolumeSource checks a source on a volume, named without its
// type: .PLI is read, and METRIC.MAR written beside it with the source's
// lines as comments, the compiler saying nothing.
func TestPLIVolumeSource(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})
	status := statusOf(c)

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), CommandLine: "PLI METRIC"}); err != nil {
		t.Fatal(err)
	}

	if out.Len() != 0 {
		t.Errorf("the compiler said:\n%s", out)
	}

	if *status != ssNormal|stsInhibitMsg {
		t.Errorf("status %#x", *status)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]METRIC.MAR"), "\n")

	for _, want := range []string{
		"\t.TITLE\tMETRIC\n",
		"; from DUA0:[000000]METRIC.PLI;1\n",
		"; by the command PLI METRIC\n",
		";    2      PUT SKIP LIST('Hello');\n",
		"\n\t.END",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("METRIC.MAR lacks %q:\n%s", want, text)
		}
	}
}

// TestPLIMacroQualifier checks /MACRO=file and /NOMACRO.
func TestPLIMacroQualifier(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), Macro: "OTHER"}); err != nil {
		t.Fatal(err)
	}

	if !volumeFileExists(c, "DUA0:[000000]OTHER.MAR") || volumeFileExists(c, "DUA0:[000000]METRIC.MAR") {
		t.Error("/MACRO=OTHER didn't write OTHER.MAR alone")
	}

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), NoMacro: true}); err != nil {
		t.Fatal(err)
	}

	if volumeFileExists(c, "DUA0:[000000]METRIC.MAR") {
		t.Error("/NOMACRO wrote METRIC.MAR")
	}
}

// TestPLIJoinedAndListed checks + (one compilation of both files, named
// for the first, the second's missing parts from the first's name) and ,
// (a compilation each).
func TestPLIJoinedAndListed(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{
		"A.PLI": {"A: PROC OPTIONS(MAIN);"},
		"B.PLI": {"END A;"},
		"C.PLI": {"C: PROC OPTIONS(MAIN); END C;"},
	})

	sources := []FortranSource{{Name: "A", Joined: true}, {Name: "B"}, {Name: "C"}}
	if err := c.PLI(PLIOptions{Sources: sources}); err != nil {
		t.Fatal(err)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]A.MAR"), "\n")
	if !strings.Contains(text, "; and DUA0:[000000]B.PLI;1") || !strings.Contains(text, ";    1  END A;") {
		t.Errorf("A.MAR isn't A and B:\n%s", text)
	}

	if volumeFileExists(c, "DUA0:[000000]B.MAR") || !volumeFileExists(c, "DUA0:[000000]C.MAR") {
		t.Error("+ or , made the wrong MACRO files")
	}
}

// TestPLIMissingSource checks a source that isn't there: RMS's message, and
// no MACRO file.
func TestPLIMissingSource(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, nil)

	err := c.PLI(PLIOptions{Sources: FortranSources("NOSUCH")})
	if err == nil || !strings.Contains(err.Error(), "NOSUCH.PLI") {
		t.Errorf("err = %v", err)
	}
}

// TestPLIHostFiles checks host files: the source by /HOST, the MACRO file
// beside it by default, and a .MAR source refused rather than overwritten.
func TestPLIHostFiles(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, nil)
	dir := t.TempDir()

	src := filepath.Join(dir, "hello.pli")
	if err := os.WriteFile(src, []byte(strings.Join(metricProgram, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mar := filepath.Join(dir, "hello.mar")
	if err := c.PLI(PLIOptions{Sources: FortranSources(src), SourceHost: true, Macro: mar}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(mar)
	if err != nil || !strings.Contains(string(data), "; from "+src) {
		t.Fatalf("hello.mar: %v\n%s", err, data)
	}

	// A source that is itself a .MAR file would be its own MACRO file.
	err = c.PLI(PLIOptions{Sources: FortranSources(mar), SourceHost: true, Macro: mar})

	var vmsErr vmserrors.VMSError
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLISAMEFILE {
		t.Errorf("err = %v, want PLISAMEFILE", err)
	}
}

// TestPLILibraries checks /LIBRARY: a text library is read and named in the
// header; anything else is refused, and so is a compilation of libraries
// alone.
func TestPLILibraries(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})
	dir := t.TempDir()

	b, err := lbr.Create(lbr.TypeText)
	if err != nil {
		t.Fatal(err)
	}

	if err := b.Insert(lbr.TextModule("DEFS", [][]byte{[]byte("DCL X FIXED;")})); err != nil {
		t.Fatal(err)
	}

	tlb := filepath.Join(dir, "defs.tlb")
	if err := os.WriteFile(tlb, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	sources := []FortranSource{{Name: "METRIC", Joined: true}, {Name: tlb, Library: true}}
	if err := c.PLI(PLIOptions{Sources: sources}); err != nil {
		t.Fatal(err)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]METRIC.MAR"), "\n")
	if !strings.Contains(text, "; with the text library "+tlb) {
		t.Errorf("METRIC.MAR doesn't name the library:\n%s", text)
	}

	// The source isn't a library.
	sources = []FortranSource{{Name: "METRIC", Joined: true}, {Name: "METRIC.PLI", Library: true}}

	var vmsErr vmserrors.VMSError
	if err := c.PLI(PLIOptions{Sources: sources}); !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_LIBRARY {
		t.Errorf("a source as a library: err = %v", err)
	}

	// A library with no source.
	sources = []FortranSource{{Name: tlb, Library: true}}
	if err := c.PLI(PLIOptions{Sources: sources}); !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLINOSOURCE {
		t.Errorf("a library alone: err = %v", err)
	}
}

// TestPLIIncludeVolume checks %INCLUDE of volume files: a bare name is in the
// including file's directory, not the default one, with the type PLI; an
// included file's own %INCLUDE is relative to it; a file named in full is
// found where it says; and the included lines are in the MACRO file.
func TestPLIIncludeVolume(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, nil)
	s := c.ContainerSession

	for _, dir := range []string{"[SRC]", "[SRC.DEFS]", "[OTHER]"} {
		if _, err := s.CreateDirectory("DUA0:"+dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	write := func(name string, lines ...string) {
		if _, err := s.CreateRecordFile(rms.FileLocation{Name: name}, rms.TextRecords, linesToRecords(lines)); err != nil {
			t.Fatal(name, err)
		}
	}

	write("DUA0:[SRC]MAIN.PLI", "MAIN: PROC OPTIONS(MAIN);", "%INCLUDE 'STATE';", "%INCLUDE '[SRC.DEFS]LIMITS.SYM';", "END MAIN;")
	write("DUA0:[SRC]STATE.PLI", "DECLARE STATE FIXED;")
	write("DUA0:[SRC.DEFS]LIMITS.SYM", "%INCLUDE 'INNER';")
	write("DUA0:[SRC.DEFS]INNER.PLI", "DECLARE INNER FIXED;")
	// A file of the same name in the default directory isn't the one read.
	write("DUA0:[000000]STATE.PLI", "WRONG FILE;")

	if err := c.PLI(PLIOptions{Sources: FortranSources("[SRC]MAIN"), Macro: "[OTHER]MAIN"}); err != nil {
		t.Fatal(err)
	}

	if out.Len() != 0 {
		t.Errorf("the compiler said:\n%s", out)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[OTHER]MAIN.MAR"), "\n")

	for _, want := range []string{
		"; %INCLUDE file 1 deep: DUA0:[SRC]STATE.PLI;1\n;1   1  DECLARE STATE FIXED;\n",
		"; %INCLUDE file 1 deep: DUA0:[SRC.DEFS]LIMITS.SYM;1\n",
		"; %INCLUDE file 2 deep: DUA0:[SRC.DEFS]INNER.PLI;1\n;2   1  DECLARE INNER FIXED;\n",
		"; Continuing DUA0:[SRC]MAIN.PLI;1\n;    4  END MAIN;\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("MAIN.MAR lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, "WRONG") {
		t.Errorf("the default directory's STATE.PLI was read:\n%s", text)
	}
}

// TestPLIIncludeMissing checks a %INCLUDE file that isn't there: the
// compiler's fatal message naming the file, its summary, no MACRO file, and
// the command's status PLIERRORS.
func TestPLIIncludeMissing(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{
		"MAIN.PLI": {"MAIN: PROC OPTIONS(MAIN);", "  %INCLUDE 'GONE';", "END;"},
	})

	err := c.PLI(PLIOptions{Sources: FortranSources("MAIN")})

	var vmsErr vmserrors.VMSError
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLIERRORS {
		t.Errorf("err = %v, want PLIERRORS", err)
	}

	got := out.String()
	for _, want := range []string{
		"%PLIG-F-INCLOPEN, can't read the %INCLUDE file 'GONE': ",
		"File DUA0:[000000]GONE.PLI not found",
		"  at line 2 of DUA0:[000000]MAIN.PLI;1\n    %INCLUDE 'GONE';\n    ^\n",
		"%PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 0 informational message(s)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}

	if volumeFileExists(c, "DUA0:[000000]MAIN.MAR") {
		t.Error("a MACRO file was written")
	}
}

// TestPLIIncludeHost checks %INCLUDE from a host source: a bare name and a
// relative path are both relative to the including file's directory.
func TestPLIIncludeHost(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, nil)
	dir := t.TempDir()

	files := map[string]string{
		"main.pli":       "MAIN: PROC OPTIONS(MAIN);\n%INCLUDE 'state';\n%INCLUDE 'inc/limits.pli';\nEND MAIN;\n",
		"state.pli":      "DECLARE STATE FIXED;\n",
		"inc/limits.pli": "DECLARE LIMIT FIXED;\n",
	}

	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mar := filepath.Join(t.TempDir(), "main.mar")
	if err := c.PLI(PLIOptions{Sources: FortranSources(filepath.Join(dir, "main.pli")), SourceHost: true, Macro: mar}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(mar)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{";1   1  DECLARE STATE FIXED;", ";1   1  DECLARE LIMIT FIXED;"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("main.mar lacks %q:\n%s", want, data)
		}
	}
}
