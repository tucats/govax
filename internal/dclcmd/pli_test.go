package dclcmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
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
// type: .PLI is read, and with /MACRO, METRIC.MAR written beside it with
// the source's lines as comments, and METRIC.OBJ, the compiler saying
// nothing.
func TestPLIVolumeSource(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})
	status := statusOf(c)

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), MacroGiven: true, CommandLine: "PLI METRIC/MACRO"}); err != nil {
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
		"; by the command PLI METRIC/MACRO\n",
		";    2      PUT SKIP LIST('Hello');\n",
		"\n\t.END",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("METRIC.MAR lacks %q:\n%s", want, text)
		}
	}

	if !volumeFileExists(c, "DUA0:[000000]METRIC.OBJ") {
		t.Error("no METRIC.OBJ")
	}
}

// TestPLIMacroQualifier checks the outputs: by default the object alone;
// /MACRO the MACRO file too, /MACRO=file named so; /OBJECT=file the
// object named so; /NOOBJECT none; and /NOOBJECT without /MACRO nothing.
func TestPLIMacroQualifier(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})

	exists := func(name string) bool { return volumeFileExists(c, "DUA0:[000000]"+name) }

	compile := func(opts PLIOptions) {
		t.Helper()

		opts.Sources = FortranSources("METRIC")
		if err := c.PLI(opts); err != nil {
			t.Fatal(err)
		}
	}

	compile(PLIOptions{})

	if !exists("METRIC.OBJ") || exists("METRIC.MAR") {
		t.Error("PLI didn't write METRIC.OBJ alone")
	}

	compile(PLIOptions{Macro: "OTHER", MacroGiven: true, Object: "THING"})

	if !exists("OTHER.MAR") || !exists("THING.OBJ") || exists("METRIC.MAR") {
		t.Error("/MACRO=OTHER/OBJECT=THING didn't write OTHER.MAR and THING.OBJ")
	}

	compile(PLIOptions{MacroGiven: true, NoObject: true})

	if !exists("METRIC.MAR") || exists("METRIC.OBJ;2") {
		t.Error("/MACRO/NOOBJECT didn't write METRIC.MAR alone")
	}

	compile(PLIOptions{NoObject: true})

	if exists("METRIC.MAR;2") || exists("METRIC.OBJ;2") {
		t.Error("/NOOBJECT wrote a file")
	}
}

// TestPLIGFloat checks /G_FLOAT: without it, FLOAT BINARY(60) is made 53
// with FLOATPREC, a warning, and the MACRO file is written; with it, there
// is nothing to say.
func TestPLIGFloat(t *testing.T) {
	t.Parallel()

	program := []string{
		"WIDE: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE X FLOAT BINARY(60);",
		"END WIDE;",
	}

	c, out := newFortranContext(t, map[string][]string{"WIDE.PLI": program})

	if err := c.PLI(PLIOptions{Sources: FortranSources("WIDE")}); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), "PLIG-W-FLOATPREC") || !volumeFileExists(c, "DUA0:[000000]WIDE.OBJ") {
		t.Errorf("without /G_FLOAT, said:\n%s", out)
	}

	out.Reset()

	if err := c.PLI(PLIOptions{Sources: FortranSources("WIDE"), GFloat: true}); err != nil {
		t.Fatal(err)
	}

	if out.Len() != 0 {
		t.Errorf("with /G_FLOAT, said:\n%s", out)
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
	if err := c.PLI(PLIOptions{Sources: sources, MacroGiven: true}); err != nil {
		t.Fatal(err)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]A.MAR"), "\n")
	if !strings.Contains(text, "; and DUA0:[000000]B.PLI;1") || !strings.Contains(text, ";    2  END A;") {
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

	c, out := newFortranContext(t, nil)
	dir := t.TempDir()

	src := filepath.Join(dir, "hello.pli")
	if err := os.WriteFile(src, []byte(strings.Join(metricProgram, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mar := filepath.Join(dir, "hello.mar")
	// The object goes beside the source here, not to the default
	// directory, which for a test is the package's.
	object := filepath.Join(dir, "hello.obj")
	if err := c.PLI(PLIOptions{Sources: FortranSources(src), SourceHost: true, Macro: mar, MacroGiven: true, Object: object}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(object); err != nil {
		t.Errorf("no object: %v", err)
	}

	data, err := os.ReadFile(mar)
	if err != nil || !strings.Contains(string(data), "; from "+src) {
		t.Fatalf("hello.mar: %v\n%s", err, data)
	}

	// A source that is itself a .MAR file would be its own MACRO file.
	err = c.PLI(PLIOptions{Sources: FortranSources(mar), SourceHost: true, Macro: mar, MacroGiven: true})

	var vmsErr vmserrors.VMSError
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLISAMEFILE {
		t.Errorf("err = %v, want PLISAMEFILE", err)
	}

	// A message names a host source file by its path in quotes.
	bad := filepath.Join(dir, "bad.pli")
	if err := os.WriteFile(bad, []byte("BAD: PROC OPTIONS(MAIN);\n  X = ;\nEND;\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_ = c.PLI(PLIOptions{Sources: FortranSources(bad), SourceHost: true, NoObject: true})

	if want := "  at line 2 of \"" + bad + "\"\n"; !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, out)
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
	if err := c.PLI(PLIOptions{Sources: sources, MacroGiven: true}); err != nil {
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

// textLibrary returns a text library's bytes, a module of each name given
// holding the one line given for it.
func textLibrary(t *testing.T, modules map[string]string) []byte {
	t.Helper()

	b, err := lbr.Create(lbr.TypeText)
	if err != nil {
		t.Fatal(err)
	}

	for name, line := range modules {
		if err := b.Insert(lbr.TextModule(name, [][]byte{[]byte(line)})); err != nil {
			t.Fatal(err)
		}
	}

	return b.Bytes()
}

// TestPLIIncludeModules checks %INCLUDE module; through the whole search
// (the 1983 manual's 3.3): the /LIBRARY libraries in their order, wherever
// they stand in the + list, then PLI$LIBRARY's (a search list), then
// SYS$LIBRARY:PLISYSDEF.TLB, each module from the first that has it; a
// module in none is INCLMODULE, a PLI$LIBRARY that is no text library
// INCLLIBRARY, both fatal; and a module's own %INCLUDE 'file' is in the
// library's directory.
func TestPLIIncludeModules(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, nil)
	s := c.ContainerSession

	for _, dir := range []string{"[SRC]", "[LIB]", "[SYSLIB]"} {
		if _, err := s.CreateDirectory("DUA0:"+dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	write := func(name string, lines ...string) {
		if _, err := s.CreateRecordFile(rms.FileLocation{Name: name}, rms.TextRecords, linesToRecords(lines)); err != nil {
			t.Fatal(name, err)
		}
	}

	writeRaw := func(name string, data []byte) {
		if _, err := s.CreateRecordFile(rms.FileLocation{Name: name}, rms.ImageBlocks, libraryBlocks(data)); err != nil {
			t.Fatal(name, err)
		}
	}

	// Each library has A; only later ones have B, C, D, and E.
	writeRaw("DUA0:[LIB]FIRST.TLB", textLibrary(t, map[string]string{"A": "DECLARE A_FIRST FIXED;"}))
	writeRaw("DUA0:[LIB]SECOND.TLB", textLibrary(t, map[string]string{"A": "WRONG;", "B": "DECLARE B_SECOND FIXED;"}))
	writeRaw("DUA0:[LIB]USER1.TLB", textLibrary(t, map[string]string{"A": "WRONG;", "B": "WRONG;", "C": "DECLARE C_USER1 FIXED;"}))
	writeRaw("DUA0:[LIB]USER2.TLB", textLibrary(t, map[string]string{"A": "WRONG;", "D": "DECLARE D_USER2 FIXED;"}))
	writeRaw("DUA0:[SYSLIB]PLISYSDEF.TLB", textLibrary(t, map[string]string{
		"A": "WRONG;", "D": "WRONG;", "$STSDEF": "%INCLUDE 'STS';",
	}))
	write("DUA0:[SYSLIB]STS.PLI", "DECLARE STS$K_SUCCESS FIXED;")
	write("DUA0:[SRC]MAIN.PLI", "MAIN: PROC OPTIONS(MAIN);", "%INCLUDE A;", "%INCLUDE B;", "%include c;",
		"%INCLUDE D;", "%INCLUDE $STSDEF;", "END MAIN;")

	define := func(name string, values ...string) {
		var eqs []lnm.Equivalence
		for _, v := range values {
			eqs = append(eqs, lnm.Equivalence{Value: v})
		}

		if _, err := s.Logicals.Define(lnm.ProcessTableName, name, lnm.User, 0, eqs); err != nil {
			t.Fatal(err)
		}
	}

	define("SYS$LIBRARY", "DUA0:[SYSLIB]")
	define("PLI$LIBRARY", "DUA0:[LIB]USER1", "DUA0:[LIB]USER2")

	// The libraries before and after the source: the order is theirs.
	sources := []FortranSource{
		{Name: "[LIB]FIRST", Library: true, Joined: true},
		{Name: "[SRC]MAIN", Joined: true},
		{Name: "[LIB]SECOND", Library: true},
	}
	if err := c.PLI(PLIOptions{Sources: sources, Macro: "[SRC]MAIN", MacroGiven: true}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if out.Len() != 0 {
		t.Errorf("the compiler said:\n%s", out)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[SRC]MAIN.MAR"), "\n")

	for _, want := range []string{
		"; %INCLUDE file 1 deep: DUA0:[LIB]FIRST.TLB;1(A)\n;1   3  DECLARE A_FIRST FIXED;\n",
		"; %INCLUDE file 1 deep: DUA0:[LIB]SECOND.TLB;1(B)\n;1   5  DECLARE B_SECOND FIXED;\n",
		"; %INCLUDE file 1 deep: DUA0:[LIB]USER1.TLB;1(C)\n;1   7  DECLARE C_USER1 FIXED;\n",
		"; %INCLUDE file 1 deep: DUA0:[LIB]USER2.TLB;1(D)\n;1   9  DECLARE D_USER2 FIXED;\n",
		"; %INCLUDE file 1 deep: DUA0:[SYSLIB]PLISYSDEF.TLB;1($STSDEF)\n",
		"; %INCLUDE file 2 deep: DUA0:[SYSLIB]STS.PLI;1\n;2  12  DECLARE STS$K_SUCCESS FIXED;\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("MAIN.MAR lacks %q:\n%s", want, text)
		}
	}

	if strings.Contains(text, "WRONG") {
		t.Errorf("a module came from a library later in the search:\n%s", text)
	}

	// A module in no library.
	out.Reset()
	write("DUA0:[SRC]GONE.PLI", "GONE: PROC OPTIONS(MAIN);", "  %INCLUDE $NOSUCH;", "END;")

	if err := c.PLI(PLIOptions{Sources: FortranSources("[SRC]GONE"), NoObject: true}); conditionOf(err, 0) != compilationEnd(vmsdef.PLIGFacility, true, false) {
		t.Errorf("a missing module: err = %v, want PLIG-E-ENDDIAGS", err)
	}

	if want := "%PLIG-F-INCLMODULE, no text library searched has the %INCLUDE module $NOSUCH\n" +
		"  at line 2 of DUA0:[SRC]GONE.PLI;1\n    %INCLUDE $NOSUCH;\n    ^\n"; !strings.Contains(out.String(), want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}

	// PLI$LIBRARY naming something that isn't a text library.
	out.Reset()
	define("PLI$LIBRARY", "DUA0:[SRC]MAIN.PLI")

	if err := c.PLI(PLIOptions{Sources: FortranSources("[SRC]GONE"), NoObject: true}); err == nil {
		t.Error("a bad PLI$LIBRARY: no error")
	}

	if !strings.Contains(out.String(), "%PLIG-F-INCLLIBRARY, can't search for the %INCLUDE module $NOSUCH: ") {
		t.Errorf("a bad PLI$LIBRARY:\n%s", out)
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

	if err := c.PLI(PLIOptions{Sources: FortranSources("[SRC]MAIN"), Macro: "[OTHER]MAIN", MacroGiven: true}); err != nil {
		t.Fatal(err)
	}

	if out.Len() != 0 {
		t.Errorf("the compiler said:\n%s", out)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[OTHER]MAIN.MAR"), "\n")

	for _, want := range []string{
		"; %INCLUDE file 1 deep: DUA0:[SRC]STATE.PLI;1\n;1   3  DECLARE STATE FIXED;\n",
		"; %INCLUDE file 1 deep: DUA0:[SRC.DEFS]LIMITS.SYM;1\n",
		"; %INCLUDE file 2 deep: DUA0:[SRC.DEFS]INNER.PLI;1\n;2   6  DECLARE INNER FIXED;\n",
		"; Continuing DUA0:[SRC]MAIN.PLI;1\n;    7  END MAIN;\n",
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
// the command's status ENDNOOBJ.
func TestPLIIncludeMissing(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, map[string][]string{
		"MAIN.PLI": {"MAIN: PROC OPTIONS(MAIN);", "  %INCLUDE 'GONE';", "END;"},
	})

	err := c.PLI(PLIOptions{Sources: FortranSources("MAIN")})

	if conditionOf(err, 0) != compilationEnd(vmsdef.PLIGFacility, true, true) || !vmserrors.MessageInhibited(err) {
		t.Errorf("err = %v, want PLIG-E-ENDNOOBJ, not shown", err)
	}

	got := out.String()
	for _, want := range []string{
		"%PLIG-F-INCLOPEN, can't read the %INCLUDE file 'GONE': ",
		"error opening DUA0:[000000]GONE.PLI; as input\n-RMS-E-FNF, file not found\n",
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
	if err := c.PLI(PLIOptions{Sources: FortranSources(filepath.Join(dir, "main.pli")), SourceHost: true, Macro: mar, MacroGiven: true, NoObject: true}); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(mar)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{";1   3  DECLARE STATE FIXED;", ";1   5  DECLARE LIMIT FIXED;"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("main.mar lacks %q:\n%s", want, data)
		}
	}
}

// TestPLIObject checks the object the PLI command writes: an object module
// MACRO would make of the MACRO file, but for its headers, which name the
// PL/I compiler as the language processor and the PLI command as the
// source.
func TestPLIObject(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), CommandLine: "PLI METRIC"}); err != nil {
		t.Fatal(err)
	}

	records, _, err := c.ContainerSession.ReadRecordFile(rms.FileLocation{Name: "DUA0:[000000]METRIC.OBJ"}, rms.VariableRecords)
	if err != nil {
		t.Fatal(err)
	}

	module, err := obj.Decode(records)
	if err != nil {
		t.Fatal(err)
	}

	headers := map[obj.HeaderType]string{}

	for _, r := range module.Records {
		if h, ok := r.(*obj.TextHeader); ok {
			headers[h.Type] = h.Text
		}
	}

	if got := headers[obj.HdrLNM]; got != pliCompilerName() {
		t.Errorf("the language processor is %q, want %q", got, pliCompilerName())
	}

	if got := headers[obj.HdrSRC]; got != "PLI METRIC" {
		t.Errorf("the source header is %q", got)
	}
}

// TestPLICompilerBug checks that MACRO the assembler refuses, which the
// compiler should never write, is the compiler's fault: COMPILERBUG and a
// failed compilation (before anything is written).
func TestPLICompilerBug(t *testing.T) {
	t.Parallel()

	c, out := newFortranContext(t, nil)
	_, problems := c.assembleCompiled([]string{"\t.TITLE\tBAD", "\tNOSUCHOP\tR0", "\t.END"}, false)
	err := c.assemblyProblems(problems)

	if conditionOf(err, 0) != compilationEnd(vmsdef.PLIGFacility, true, true) || !vmserrors.MessageInhibited(err) {
		t.Errorf("err = %v, want PLIG-E-ENDNOOBJ, not shown", err)
	}

	if !strings.HasPrefix(out.String(), "%PLIG-F-COMPILERBUG, the compiler failed on this program (MACRO: ") {
		t.Errorf("said:\n%s", out)
	}

}

// TestPLIListing checks /LIST and /SHOW: METRIC.LIS written beside the
// source, after errors too; /SHOW=NOTERMINAL keeping the messages to the
// listing; a /SHOW keyword that isn't one refused; and no listing in an
// interactive process without /LIST.
func TestPLIListing(t *testing.T) {
	t.Parallel()

	bad := []string{"BAD: PROCEDURE OPTIONS(MAIN);", "    CALL;", "END BAD;"}
	c, out := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram, "BAD.PLI": bad})

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC")}); err != nil {
		t.Fatal(err)
	}

	if volumeFileExists(c, "DUA0:[000000]METRIC.LIS") {
		t.Error("PLI without /LIST wrote a listing")
	}

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), List: true}); err != nil {
		t.Fatal(err)
	}

	listed := readVolumeFile(t, c, "DUA0:[000000]METRIC.LIS")
	if len(listed) < 6 || !strings.HasPrefix(listed[0], "\fMETRIC ") || !strings.Contains(listed[4], "PUT SKIP LIST('Hello');") {
		t.Errorf("METRIC.LIS is\n%s", strings.Join(listed, "\n"))
	}

	out.Reset()

	err := c.PLI(PLIOptions{Sources: FortranSources("BAD"), List: true, ListFile: "ERRS", Show: []string{"NOTERMINAL"}, ShowGiven: true})
	if err == nil {
		t.Fatal("BAD compiled")
	}

	if out.Len() != 0 {
		t.Errorf("/SHOW=NOTERMINAL printed\n%s", out.String())
	}

	if text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]ERRS.LIS"), "\n"); !strings.Contains(text, "%PLIG-E-") {
		t.Errorf("ERRS.LIS has no error:\n%s", text)
	}

	// /CROSS_REFERENCE alone: a listing, with the map, the object's
	// psects, and the cross reference.
	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), CrossReference: true}); err != nil {
		t.Fatal(err)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]METRIC.LIS;2"), "\n")
	for _, part := range []string{"Procedure METRIC, on line 1", "PSECT SYNOPSIS", "$CODE", "PROCEDURE DEFINITION MAP"} {
		if !strings.Contains(text, part) {
			t.Errorf("PLI/CROSS_REFERENCE's listing has no %q:\n%s", part, text)
		}
	}

	err = c.PLI(PLIOptions{Sources: FortranSources("METRIC"), List: true, Show: []string{"BOGUS"}, ShowGiven: true})

	var vmsErr vmserrors.VMSError
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLIKEYWORD {
		t.Errorf("/SHOW=BOGUS: %v", err)
	}

	err = c.PLI(PLIOptions{Sources: FortranSources("METRIC"), Check: []string{"OVERFLOW"}, CheckGiven: true})
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLIKEYWORD {
		t.Errorf("/CHECK=OVERFLOW: %v", err)
	}
}

// TestPLIMessagesQualifiers checks /NOWARNINGS (warnings off the terminal,
// informational messages and the summary still there, the status still a
// warning, the listing still holding them), /ERROR_LIMIT (the compilation
// stopped at the limit by ERRLIMIT; a bad value refused), and
// /MACHINE_CODE (the code in the listing with the assembler's offsets and
// bytes, implying /LIST, with /NOOBJECT too).
func TestPLIMessagesQualifiers(t *testing.T) {
	t.Parallel()

	warned := []string{"W: PROCEDURE OPTIONS(MAIN);", "    %INFORM 'note';", "    K = 1;", "    L = 2;", "END W;"}
	c, out := newFortranContext(t, map[string][]string{"W.PLI": warned, "METRIC.PLI": metricProgram})
	status := statusOf(c)

	if err := c.PLI(PLIOptions{Sources: FortranSources("W"), NoWarnings: true, List: true}); err != nil {
		t.Fatal(err)
	}

	if text := out.String(); strings.Contains(text, "-W-") || !strings.Contains(text, "-I-USERDIAG") ||
		!strings.Contains(text, "2 warning(s)") {
		t.Errorf("/NOWARNINGS printed\n%s", text)
	}

	if *status != compilationEnd(vmsdef.PLIGFacility, false, false) {
		t.Errorf("/NOWARNINGS's status is %%X%08X, want PLIG-W-ENDDIAGS", *status)
	}

	if text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]W.LIS"), "\n"); !strings.Contains(text, "%PLIG-W-IMPLICIT") {
		t.Errorf("W.LIS has no warning:\n%s", text)
	}

	out.Reset()

	err := c.PLI(PLIOptions{Sources: FortranSources("W"), ErrorLimit: "1", NoObject: true})
	if err == nil || !strings.Contains(out.String(), "%PLIG-F-ERRLIMIT") || strings.Count(out.String(), "-W-IMPLICIT") != 1 {
		t.Errorf("/ERROR_LIMIT=1: %v, printed\n%s", err, out.String())
	}

	var vmsErr vmserrors.VMSError

	for _, bad := range []PLIOptions{{ErrorLimit: "0"}, {ErrorLimit: "40000"}, {MachineCode: "SIDEWAYS", MachineCodeGiven: true}} {
		bad.Sources = FortranSources("METRIC")
		if err := c.PLI(bad); !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLIKEYWORD {
			t.Errorf("%+v: %v", bad, err)
		}
	}

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), MachineCodeGiven: true, NoObject: true}); err != nil {
		t.Fatal(err)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]METRIC.LIS"), "\n")
	if !strings.Contains(text, "00000000  ") || !strings.Contains(text, ".ENTRY  METRIC") || volumeFileExists(c, "DUA0:[000000]METRIC.OBJ") {
		t.Errorf("PLI/MACHINE_CODE/NOOBJECT's listing is\n%s", text)
	}
}

// TestPLIDebug checks /DEBUG: with SYMBOLS (and /DEBUG alone) the MACRO
// file is written beside the object, with .ENABLE DEBUG and the table, and
// the object names it as its debugger records' source; a keyword that
// isn't one is refused.
func TestPLIDebug(t *testing.T) {
	t.Parallel()

	c, _ := newFortranContext(t, map[string][]string{"METRIC.PLI": metricProgram})

	if err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), DebugGiven: true}); err != nil {
		t.Fatal(err)
	}

	text := strings.Join(readVolumeFile(t, c, "DUA0:[000000]METRIC.MAR"), "\n")
	if !strings.Contains(text, ".ENABLE\tDEBUG") || !strings.Contains(text, ";DBG$ PLI R METRIC METRIC - - 1") {
		t.Errorf("PLI/DEBUG's MACRO file is\n%s", text)
	}

	if !volumeFileExists(c, "DUA0:[000000]METRIC.OBJ") {
		t.Error("PLI/DEBUG wrote no object")
	}

	var vmsErr vmserrors.VMSError

	err := c.PLI(PLIOptions{Sources: FortranSources("METRIC"), Debug: []string{"LINES"}, DebugGiven: true})
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_PLIKEYWORD {
		t.Errorf("/DEBUG=LINES: %v", err)
	}
}
