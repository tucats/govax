package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

const smallSource = "\t.TITLE\tSMALL\n\t.PSECT\tDATA\n\t.LONG\t1,2,3\n\t.END\n"

func TestMacroCommand(t *testing.T) {
	cases := []struct {
		source string
		flags  macroFlags
		want   string
	}{
		{"hello.mar", macroFlags{}, `MACRO "hello.mar"`},
		{"/abs/Hello.mar", macroFlags{}, `MACRO "/abs/Hello.mar"`},
		{"hello.mar", macroFlags{object: "out/x.obj"}, `MACRO "hello.mar"/OBJECT="out/x.obj"`},
		{"hello.mar", macroFlags{noObject: true}, `MACRO "hello.mar"/NOOBJECT`},
		{"hello.mar", macroFlags{list: true}, `MACRO "hello.mar"/LIST`},
		{"hello.mar", macroFlags{list: true, listFile: "out/x.lis"}, `MACRO "hello.mar"/LIST="out/x.lis"`},
		{"hello.mar", macroFlags{noObject: true, list: true}, `MACRO "hello.mar"/NOOBJECT/LIST`},
		{"hello.mar", macroFlags{list: true, show: []string{"ME", "MEB"}}, `MACRO "hello.mar"/LIST/SHOW=(ME,MEB)`},
		{"hello.mar", macroFlags{list: true, noShow: []string{"CALLS"}}, `MACRO "hello.mar"/LIST/NOSHOW=(CALLS)`},
		{"hello.mar", macroFlags{list: true, xref: true}, `MACRO "hello.mar"/LIST/CROSS_REFERENCE`},
		{"hello.mar", macroFlags{enable: []string{"DEBUG"}, disable: []string{"GLOBAL", "TBK"}}, `MACRO "hello.mar"/ENABLE=(DEBUG)/DISABLE=(GLOBAL,TBK)`},
		{"hello.mar", macroFlags{debug: []string{"TRACEBACK"}}, `MACRO "hello.mar"/DEBUG=(TRACEBACK)`},
		{"hello.mar", macroFlags{noDebug: true}, `MACRO "hello.mar"/NODEBUG`},
		{"hello.mar", macroFlags{list: true, xref: true, xrefKinds: []string{"ALL"}}, `MACRO "hello.mar"/LIST/CROSS_REFERENCE=(ALL)`},
		{"DUA0:[X]HELLO.MAR", macroFlags{}, `MACRO "DUA0:[X]HELLO.MAR"`},
		{"p", macroFlags{libraries: []string{"a.mlb", "/x/B"}}, `MACRO "p"/LIBRARY=("a.mlb","/x/B")`},
	}

	for _, c := range cases {
		if got := macroCommand(c.source, c.flags); got != c.want {
			t.Errorf("macroCommand(%q, %+v) = %q, want %q", c.source, c.flags, got, c.want)
		}
	}
}

// TestMacroListCommand: each argument is an element of the list, and a + in one
// joins files into one assembly.
func TestMacroListCommand(t *testing.T) {
	got := macroListCommand([]string{"a.mar", "b+c.mar", "d"}, macroFlags{noObject: true})
	if want := `MACRO "a.mar","b"+"c.mar","d"/NOOBJECT`; got != want {
		t.Errorf("macroListCommand = %q, want %q", got, want)
	}
}

func TestLinkCommand(t *testing.T) {
	cases := []struct {
		objects []string
		flags   linkFlags
		want    string
	}{
		{[]string{"a.obj"}, linkFlags{}, `LINK "a.obj"`},
		{[]string{"a.obj", "/x/b"}, linkFlags{}, `LINK "a.obj","/x/b"`},
		{[]string{"a"}, linkFlags{executable: "out.exe", noTraceback: true}, `LINK "a"/EXECUTABLE="out.exe"/NOTRACEBACK`},
		{[]string{"a"}, linkFlags{debug: true}, `LINK "a"/DEBUG`},
		{[]string{"a"}, linkFlags{noExecutable: true}, `LINK "a"/NOEXECUTABLE`},
		{[]string{"a"}, linkFlags{executable: "s.exe", shareable: true}, `LINK "a"/EXECUTABLE="s.exe"/SHAREABLE`},
		{[]string{"a"}, linkFlags{shareable: true, symbolTable: "s.stb"}, `LINK "a"/SHAREABLE/SYMBOL_TABLE="s.stb"`},
		{[]string{"a"}, linkFlags{noSysLib: true}, `LINK "a"/NOSYSLIB`},
		{[]string{"a"}, linkFlags{noUserLib: true}, `LINK "a"/NOUSERLIBRARY`},
		{[]string{"a"}, linkFlags{mapWanted: true}, `LINK "a"/MAP`},
		{[]string{"a"}, linkFlags{mapWanted: true, mapFile: "a.lst", brief: true}, `LINK "a"/MAP="a.lst"/BRIEF`},
		{[]string{"a"}, linkFlags{mapWanted: true, full: true}, `LINK "a"/MAP/FULL`},
		{[]string{"a"}, linkFlags{libraries: []string{"x.olb", "y"}, options: []string{"p.opt"}}, `LINK "a","x.olb"/LIBRARY,"y"/LIBRARY,"p.opt"/OPTIONS`},
	}

	for _, c := range cases {
		if got := linkCommand(c.objects, c.flags); got != c.want {
			t.Errorf("linkCommand(%v, %+v) = %q, want %q", c.objects, c.flags, got, c.want)
		}
	}
}

// TestRun_macroLinkRunOneShot assembles, links, and runs a program with
// three one-shot commands, as govax macro, link, and run would.
func TestRun_macroLinkRunOneShot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	src := filepath.Join(dir, "prog.mar")

	if err := os.WriteFile(src, []byte("\t.PSECT\tC,NOWRT,EXE\n\t.ENTRY\tGO,^M<>\n\tMOVL\t#1,R0\n\tRET\n\t.END\tGO\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{macroCommand(src, macroFlags{}), linkCommand([]string{filepath.Join(dir, "prog")}, linkFlags{}), "RUN " + dclQuote(filepath.Join(dir, "prog.exe"))} {
		var buf bytes.Buffer
		if err := run(nil, 0, 0, &buf, emptyStdin(), []string{command}); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, buf.String())
		}
	}
}

// TestRun_macroLibrariesOneShot makes a macro library, assembles a
// program that calls its macro and STARLET.MLB's $EXIT_S, then links and
// runs it, all as one-shot commands.
func TestRun_macroLibrariesOneShot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	macros := filepath.Join(dir, "mine.mar")
	src := filepath.Join(dir, "prog.mar")

	files := map[string]string{
		macros: "\t.MACRO\tSETR0\tVALUE\n\tMOVL\t#VALUE,R0\n\t.ENDM\tSETR0\n",
		src:    "\t.PSECT\tC,NOWRT,EXE\n\t.ENTRY\tGO,^M<>\n\tSETR0\t1\n\t$EXIT_S\tR0\n\t.END\tGO\n",
	}

	for name, text := range files {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	lib := filepath.Join(dir, "mine.mlb")

	for _, command := range []string{
		libraryCommand(lib, []string{macros}, libraryFlags{create: true, macro: true}),
		macroCommand(src, macroFlags{libraries: []string{lib}}),
		linkCommand([]string{filepath.Join(dir, "prog")}, linkFlags{}),
		"RUN " + dclQuote(filepath.Join(dir, "prog.exe")),
	} {
		var buf bytes.Buffer
		if err := run(nil, 0, 0, &buf, emptyStdin(), []string{command}); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, buf.String())
		}
	}
}

// TestRun_macroOneShot runs the macro subcommand's console command as a
// one-shot command: a host source, keeping the case of its path.
func TestRun_macroOneShot(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	src := filepath.Join(dir, "Small.Mar")

	if err := os.WriteFile(src, []byte(smallSource), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, emptyStdin(), []string{macroCommand(src, macroFlags{})}); err != nil {
		t.Fatalf("run: %v\n%s", err, buf.String())
	}

	if _, err := os.Stat(filepath.Join(dir, "Small.Obj")); err != nil {
		t.Errorf("no Small.Obj: %v", err)
	}
}

// TestRun_failedOneShotEndsWithItsError checks that a one-shot command
// that fails ends the session and run returns its failure.
func TestRun_failedOneShotEndsWithItsError(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	src := filepath.Join(dir, "bad.mar")

	if err := os.WriteFile(src, []byte("\tBOGUS\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer

	// Input that would run if the session went on to the prompt.
	in := strings.NewReader("SHOW VERSION\n")

	err := run(nil, 0, 0, &buf, readCloser{in}, []string{macroCommand(src, macroFlags{})})
	// MACRO has shown its errors and summary; its status says no more.
	if err == nil || !vmserrors.MessageInhibited(err) || !strings.Contains(buf.String(), "%MACRO-E-UNRECSTMT") {
		t.Fatalf("run error = %v, want the MACRO failure:\n%s", err, buf.String())
	}

	// The object is written all the same, as VMS's MACRO writes one, its end
	// record saying the module had errors (Phase 113, subtask 5).
	if _, err := os.Stat(filepath.Join(dir, "bad.obj")); err != nil {
		t.Errorf("no object for the module with errors: %v", err)
	}
}

type readCloser struct{ *strings.Reader }

func (readCloser) Close() error { return nil }

// TestRun_mountWrite mounts a container for a one-shot MACRO whose source
// and object are on it, and checks the volume is dismounted cleanly (its
// allocation bitmaps written) when the session ends, so a later session
// can create files on it.
func TestRun_mountWrite(t *testing.T) {
	disk := filepath.Join(t.TempDir(), "x.dsk")
	if err := rms.InitializeContainer(disk, 1000, "MACVOL", 0, "RD54"); err != nil {
		t.Fatal(err)
	}

	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA0", disk, true); err != nil {
		t.Fatal(err)
	}

	s := rms.NewSession(mounts)
	if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]SMALL.MAR"}, rms.TextRecords,
		[][]byte{[]byte("\t.PSECT\tDATA"), []byte("\t.LONG\t1"), []byte("\t.END")}); err != nil {
		t.Fatal(err)
	}

	if err := mounts.DismountAll(); err != nil {
		t.Fatal(err)
	}

	saved := mountRequests
	defer func() { mountRequests = saved }()

	for i := 1; i <= 2; i++ {
		mountRequests = []mountRequest{{device: "DUA0", path: disk, write: true}}

		var buf bytes.Buffer
		if err := run(nil, 0, 0, &buf, emptyStdin(), []string{macroCommand("DUA0:[000000]SMALL", macroFlags{object: "DUA0:[000000]"})}); err != nil {
			t.Fatalf("run %d: %v\n%s", i, err, buf.String())
		}
	}

	if err := mounts.Mount("DUA0", disk, false); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"DUA0:[000000]SMALL.OBJ;1", "DUA0:[000000]SMALL.OBJ;2"} {
		records, _, err := s.ReadRecordFile(rms.FileLocation{Name: name}, rms.VariableRecords)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if _, err := obj.Decode(records); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestRun_mountFailure checks that a --mount that fails ends run with
// its error.
func TestRun_mountFailure(t *testing.T) {
	saved := mountRequests
	defer func() { mountRequests = saved }()

	mountRequests = []mountRequest{{device: "DUA0", path: filepath.Join(t.TempDir(), "none.dsk")}}

	var buf bytes.Buffer
	if err := run(nil, 0, 0, &buf, emptyStdin(), nil); err == nil {
		t.Error("run with a missing container succeeded")
	}
}

// TestFortranCommand checks the console FORTRAN command the fortran
// subcommand runs (docs/planning/PHASE-74 - FORTRAN plan.md).
func TestFortranCommand(t *testing.T) {
	cases := []struct {
		sources []string
		flags   fortranFlags
		want    string
	}{
		{[]string{"sq.for"}, fortranFlags{}, `FORTRAN "sq.for"`},
		{[]string{"a.for", "/x/B"}, fortranFlags{}, `FORTRAN "a.for","/x/B"`},
		{[]string{"a+b+lib/library", "c"}, fortranFlags{}, `FORTRAN "a"+"b"+"lib"/LIBRARY,"c"`},
		{[]string{"sq"}, fortranFlags{macro: "out/sq.mar"}, `FORTRAN "sq"/MACRO="out/sq.mar"`},
		{[]string{"sq"}, fortranFlags{noMacro: true, macro: "ignored"}, `FORTRAN "sq"/NOMACRO`},
		{[]string{"sq"}, fortranFlags{extendSource: true, dLines: true}, `FORTRAN "sq"/EXTEND_SOURCE/D_LINES`},
		{[]string{"sq"}, fortranFlags{continuations: 40, continuationsGiven: true}, `FORTRAN "sq"/CONTINUATIONS=40`},
		{[]string{"sq"}, fortranFlags{continuationsGiven: true}, `FORTRAN "sq"/CONTINUATIONS=0`},
		{[]string{"sq"}, fortranFlags{align: "records=natural,commons=packed"}, `FORTRAN "sq"/ALIGN=(records=natural,commons=packed)`},
		{[]string{"sq"}, fortranFlags{noAlign: true, align: "ignored"}, `FORTRAN "sq"/NOALIGN`},
		{[]string{"sq"}, fortranFlags{list: true}, `FORTRAN "sq"/LIST`},
		{[]string{"sq"}, fortranFlags{list: true, listFile: "out/sq.lis", show: "all,nomap"}, `FORTRAN "sq"/LIST="out/sq.lis"/SHOW=(all,nomap)`},
		{[]string{"sq"}, fortranFlags{list: true, crossRef: true}, `FORTRAN "sq"/LIST/CROSS_REFERENCE`},
		{[]string{"sq"}, fortranFlags{check: "bounds,nooverflow"}, `FORTRAN "sq"/CHECK=(bounds,nooverflow)`},
		{[]string{"sq"}, fortranFlags{warnings: "nogeneral,unused"}, `FORTRAN "sq"/WARNINGS=(nogeneral,unused)`},
		{[]string{"sq"}, fortranFlags{standard: "syntax"}, `FORTRAN "sq"/STANDARD=(syntax)`},
		{[]string{"sq"}, fortranFlags{debug: "symbols"}, `FORTRAN "sq"/DEBUG=(symbols)`},
		{[]string{"sq"}, fortranFlags{object: true}, `FORTRAN "sq"/OBJECT`},
		{[]string{"sq"}, fortranFlags{object: true, objectFile: "out/sq.obj"}, `FORTRAN "sq"/OBJECT="out/sq.obj"`},
		{[]string{"sq"}, fortranFlags{noObject: true, objectFile: "ignored"}, `FORTRAN "sq"/NOOBJECT`},
		{[]string{"sq"}, fortranFlags{noObject: true, macro: "sq.mar"}, `FORTRAN "sq"/MACRO="sq.mar"/NOOBJECT`},
		{[]string{"sq"}, fortranFlags{noF77: true}, `FORTRAN "sq"/NOF77`},
		{[]string{"sq"}, fortranFlags{recursive: true}, `FORTRAN "sq"/RECURSIVE`},
		{[]string{"sq"}, fortranFlags{f90: true}, `FORTRAN "sq"/F90`},
		{[]string{"sq"}, fortranFlags{noF90: true, f90: true}, `FORTRAN "sq"/NOF90`},
		{[]string{"sq"}, fortranFlags{sourceForm: "free"}, `FORTRAN "sq"/SOURCE_FORM=FREE`},
		{[]string{"sq"}, fortranFlags{module: "mods", modulePath: "a,/b/c"}, `FORTRAN "sq"/MODULE="mods"/MODULE_PATH=("a","/b/c")`},
	}

	for _, c := range cases {
		if got := fortranCommand(c.sources, c.flags); got != c.want {
			t.Errorf("fortranCommand(%q, %+v) = %q, want %q", c.sources, c.flags, got, c.want)
		}
	}
}

// TestFortranThenMacro runs the fortran subcommand's command, which
// writes the object in the default directory, as a user would; and then
// with --macro and --no-object, the MACRO file alone, which the macro
// subcommand's command assembles without a message.
func TestFortranThenMacro(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir) // outputs go to the default directory, as on VMS
	source := filepath.Join(dir, "squares.for")
	object := filepath.Join(dir, "squares.obj")
	mar := filepath.Join(dir, "squares.mar")

	program := "      PROGRAM SQUARES\n      INCLUDE 'limits'\n      DO 10 I = 1, N\n10    PRINT *, I, I*I\n      END\n"
	if err := os.WriteFile(source, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}

	// An INCLUDE file beside the source, found with the default type.
	if err := os.WriteFile(filepath.Join(dir, "limits.for"), []byte("      INTEGER N\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runQuietly := func(command string) {
		t.Helper()

		var out bytes.Buffer
		if err := run(nil, 0, 0, &out, emptyStdin(), []string{command}); err != nil {
			t.Fatalf("%s: %v\n%s", command, err, out.String())
		}

		if out.Len() != 0 {
			t.Errorf("%s said:\n%s", command, out.String())
		}
	}

	runQuietly(fortranCommand([]string{source}, fortranFlags{}))

	if _, err := os.Stat(object); err != nil {
		t.Errorf("no object file: %v", err)
	}

	if _, err := os.Stat(mar); err == nil {
		t.Error("a MACRO file without --macro")
	}

	if err := os.Remove(object); err != nil {
		t.Fatal(err)
	}

	runQuietly(fortranCommand([]string{source}, fortranFlags{macro: mar, noObject: true}))

	if _, err := os.Stat(object); err == nil {
		t.Error("--no-object wrote an object")
	}

	runQuietly(macroCommand(mar, macroFlags{}))

	if _, err := os.Stat(object); err != nil {
		t.Errorf("MACRO wrote no object file: %v", err)
	}
}
