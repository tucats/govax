package console

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// macroSource is a small module with code, data, and an external call.
const macroSource = "\t.TITLE\tSMALL\ta small module\n" +
	"\t.IDENT\t/V1.0/\n" +
	"\t.PSECT\tDATA,NOEXE,WRT\n" +
	"VALUE:\t.LONG\t1,2,3\n" +
	"\t.PSECT\tCODE,EXE,NOWRT\n" +
	"\t.ENTRY\tSTART,^M<>\n" +
	"\tMOVL\tVALUE,R0\n" +
	"\tCALLS\t#0,G^SYS$EXIT\n" +
	"\tRET\n" +
	"\t.END\tSTART\n"

func writeHostFile(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// readObject reads, decodes, and checks an object module.
func readObject(t *testing.T, c *Console, loc rms.FileLocation) *obj.Module {
	t.Helper()

	records, _, err := c.ContainerSession.ReadRecordFile(loc, rms.VariableRecords)
	if err != nil {
		t.Fatalf("reading %s: %v", loc.Name, err)
	}

	m, err := obj.Decode(records)
	if err != nil {
		t.Fatalf("decoding %s: %v", loc.Name, err)
	}

	if problems := obj.Check(m); len(problems) > 0 {
		t.Errorf("%s: Check found %v", loc.Name, problems)
	}

	return m
}

// dirNames is the names in dir, in their on-disk case.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}

	return names
}

// TestMacro_hostDefaultObjectName checks the default object name: the
// source's, with an OBJ extension in the case of the source's, in the
// default directory (for a host source, the host's current directory),
// not beside the source.
func TestMacro_hostDefaultObjectName(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	cases := []struct{ source, typed, want string }{
		{"hello.mar", "hello.mar", "hello.obj"},
		{"HELLO.MAR", "HELLO.MAR", "HELLO.OBJ"},
		{"Hello.Mar", "Hello.Mar", "Hello.Obj"},
		{"prog.mar", "prog", "prog.obj"}, // the default type
		{"PROG.MAR", "PROG", "PROG.OBJ"},
		{"script", "script", "script.obj"}, // exists as named
	}

	for _, tc := range cases {
		c, _ := newTestConsole(t)
		dir, current := t.TempDir(), t.TempDir()
		t.Chdir(current)
		writeHostFile(t, filepath.Join(dir, tc.source), macroSource)

		if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, tc.typed)}); err != nil {
			t.Errorf("%s: Macro: %v", tc.typed, err)

			continue
		}

		if names := dirNames(t, dir); len(names) != 1 {
			t.Errorf("%s: the source's directory holds %v, want only the source", tc.typed, names)
		}

		if names := dirNames(t, current); len(names) != 1 || names[0] != tc.want {
			t.Errorf("%s: the current directory holds %v, want %s", tc.typed, names, tc.want)

			continue
		}

		readObject(t, c, rms.FileLocation{Host: true, Name: filepath.Join(current, tc.want)})
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}

	return false
}

// TestMacro_headers checks the object's module name, language processor
// (with govax's build), and SRC header (the command line).
func TestMacro_headers(t *testing.T) {
	// It sets dclcmd.BuildVersion, which every LINK and MACRO in the
	// process reads: in a process of its own, so no other test sees it.
	if testproc.Isolate(t) {
		return
	}

	c, _ := newTestConsole(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "small.mar")
	writeHostFile(t, src, macroSource)

	saved := dclcmd.BuildVersion
	dclcmd.BuildVersion = "1.2-34"

	defer func() { dclcmd.BuildVersion = saved }()

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, CommandLine: `MACRO "small.mar"`, Object: beside(src, "obj")}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	m := readObject(t, c, rms.FileLocation{Host: true, Name: filepath.Join(dir, "small.obj")})

	var mhd *obj.MainHeader

	texts := map[obj.HeaderType]string{}

	for _, r := range m.Records {
		switch h := r.(type) {
		case *obj.MainHeader:
			mhd = h
		case *obj.TextHeader:
			texts[h.Type] = h.Text
		}
	}

	if mhd == nil || mhd.Name != "SMALL" || mhd.Version != "V1.0" {
		t.Errorf("main header = %+v, want SMALL V1.0", mhd)
	}

	want := []string{"GOVAX MACRO V1.2-34", `MACRO "small.mar"`, "a small module"}
	for _, w := range want {
		found := false

		for _, text := range texts {
			found = found || text == w
		}

		if !found {
			t.Errorf("text headers %v don't include %q", texts, w)
		}
	}
}

// TestMacro_errorsWriteNothing checks that every error is reported, and that
// the object is still written, as VMS's MACRO writes it, its end record's
// severity an error's (Phase 113, subtask 5; it was once not written, whence
// the name).
func TestMacro_errorsWriteNothing(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "bad.mar")
	objPath := filepath.Join(dir, "bad.obj")

	writeHostFile(t, src, "\t.PSECT\tCODE\n\tBOGUS\n\tRSB\n\tALSO_BOGUS\n")
	writeHostFile(t, objPath, "old object")

	err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: beside(src, "obj")})
	if !macroFailed(err) {
		t.Fatalf("Macro error = %v, want %%X10000002, not shown", err)
	}

	if !strings.Contains(buf.String(), "There were 2 errors, 1 warning") {
		t.Errorf("output = %q, want it to count 2 errors", buf.String())
	}

	out := buf.String()
	if strings.Count(out, "%MACRO-E-UNRECSTMT") != 2 || !strings.Contains(out, "     2 \tBOGUS") ||
		!strings.Contains(out, "     4 \tALSO_BOGUS") {
		t.Errorf("output = %q, want both errors reported", out)
	}

	if severity := objectSeverity(t, objPath); severity != obj.SeverityError {
		t.Errorf("the object's severity is %d, want an error's", severity)
	}
}

// objectSeverity is the end record's severity of the host object file path.
func objectSeverity(t *testing.T, path string) byte {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	records, err := obj.ReadRecords(f)
	if err != nil {
		t.Fatal(err)
	}

	m, err := obj.Decode(records)
	if err != nil {
		t.Fatal(err)
	}

	end, ok := m.Records[len(m.Records)-1].(*obj.EOM)
	if !ok {
		t.Fatalf("%s doesn't end with an end of module record", path)
	}

	return end.Severity
}

// TestMacro_warningsStillWrite checks that a warning is reported and the
// object is still written.
func TestMacro_warningsStillWrite(t *testing.T) {
	t.Parallel()
	c, buf := newTestConsole(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "warn.mar")
	writeHostFile(t, src, "\t.ENABLE\tTRUNCATION\n\t.PSECT\tCODE\n\tRSB\n")

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: beside(src, "obj")}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	if !strings.Contains(buf.String(), "%GOVAX-W-IGNORED, .ENABLE TRUNCATION") {
		t.Errorf("output = %q, want a warning", buf.String())
	}

	if _, err := os.Stat(filepath.Join(dir, "warn.obj")); err != nil {
		t.Errorf("no object after a warning: %v", err)
	}
}

func TestMacro_noObject(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "small.mar")
	writeHostFile(t, src, macroSource)

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, NoObject: true}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	if names := dirNames(t, dir); len(names) != 1 {
		t.Errorf("/NOOBJECT left %v", names)
	}
}

// TestMacro_namedObject checks /OBJECT=: a bare name goes to the default
// directory, as on VMS (for a host source, the host's current directory),
// not next to the source; a host path goes where it says.
func TestMacro_namedObject(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	c, _ := newTestConsole(t)
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go
	src := filepath.Join(dir, "src", "small.mar")
	writeHostFile(t, src, macroSource)

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: "other.obj"}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Host: true, Name: filepath.Join(dir, "other.obj")})

	elsewhere := filepath.Join(dir, "out.obj")
	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: elsewhere}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Host: true, Name: elsewhere})

	// A directory gets the default name.
	outDir := filepath.Join(dir, "objs")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: outDir}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Host: true, Name: filepath.Join(outDir, "small.obj")})

	err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: filepath.Join(dir, "no", "such", "x.obj")})
	if !isOpenFailure(err, "MACRO-E-OPENOUT, error opening \""+filepath.Join(dir, "no", "such", "x.obj")+"\" as output", "-RMS-E-DNF, ") {
		t.Errorf("object in a missing directory: error = %v, want OPENOUT over RMS$_DNF", err)
	}
}

// isOpenFailure reports whether err is a utility's message about a file
// it couldn't use (docs/planning/PHASE-157 - normalized messages.md): its
// first line holding first, and a line under it beginning with rms.
func isOpenFailure(err error, first, rms string) bool {
	if err == nil {
		return false
	}

	lines := strings.Split(err.Error(), "\n")
	if !strings.Contains(lines[0], first) {
		return false
	}

	for _, l := range lines[1:] {
		if strings.HasPrefix(l, rms) {
			return true
		}
	}

	return false
}

func TestMacro_missingSource(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)

	err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(t.TempDir(), "none.mar")})
	if !isOpenFailure(err, "MACRO-E-OPENIN", "-RMS-E-FNF") {
		t.Errorf("Macro error = %v, want OPENIN over RMS$_FNF", err)
	}

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: "DUB0:[X]NONE.MAR"}); !isOpenFailure(err, "MACRO-E-OPENIN, error opening DUB0:[X]NONE.MAR; as input", "-RMS-F-DEV") {
		t.Errorf("Macro error = %v, want OPENIN over RMS$_DEV", err)
	}
}

// TestMacro_defaultDirectory: the outputs of MACRO, LINK, and FORTRAN take
// only their name and type from the input, as RMS's output file parse
// does; their device and directory are the default's, as on VMS, so
// MACRO [SRC]SMALL writes SMALL.OBJ in the default directory, [WORK], not
// in [SRC], and so does /OBJECT= with a bare name. A name with a directory
// goes where it says.
func TestMacro_defaultDirectory(t *testing.T) {
	t.Parallel()
	d, c, _ := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	for _, dir := range []string{"DUA0:[SRC]", "DUA0:[WORK]"} {
		if _, err := c.ContainerSession.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	s := c.ContainerSession
	if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[SRC]SMALL.MAR"}, rms.TextRecords, splitSource(macroSource)); err != nil {
		t.Fatal(err)
	}

	if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[SRC]SQUARES.FOR"}, rms.TextRecords, splitSource(fortranSource)); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().SetDefault("DUA0:[WORK]"); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{
		"MACRO/LIST DUA0:[SRC]SMALL",
		"MACRO DUA0:[SRC]SMALL/OBJECT=NAMED",
		"MACRO DUA0:[SRC]SMALL/OBJECT=[SRC]",
		"LINK/MAP SMALL",
		"FORTRAN/MACRO DUA0:[SRC]SQUARES",
	} {
		if err := d.Dispatch(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}

	for _, name := range []string{"SMALL.OBJ", "SMALL.LIS", "NAMED.OBJ", "SMALL.EXE", "SMALL.MAP", "SQUARES.MAR", "SQUARES.OBJ"} {
		if _, _, err := s.ReadRawFile(rms.FileLocation{Name: "DUA0:[WORK]" + name}); err != nil {
			t.Errorf("%s isn't in the default directory: %v", name, err)
		}
	}

	if _, _, err := s.ReadRawFile(rms.FileLocation{Name: "DUA0:[SRC]SMALL.OBJ;1"}); err != nil {
		t.Errorf("/OBJECT=[SRC]: %v", err)
	}

	for _, name := range []string{"SMALL.LIS", "NAMED.OBJ", "SMALL.EXE", "SMALL.MAP", "SQUARES.MAR", "SMALL.OBJ;2"} {
		if _, _, err := s.ReadRawFile(rms.FileLocation{Name: "DUA0:[SRC]" + name}); err == nil {
			t.Errorf("%s is beside the source", name)
		}
	}
}

// TestMacro_volume assembles a source on a mounted volume: the object
// goes to the default directory (TestMacro_defaultDirectory has one apart
// from the source's), each assembly makes the next version, and the
// source's type defaults to MAR.
func TestMacro_volume(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	s := c.ContainerSession
	if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]SMALL.MAR"}, rms.TextRecords, splitSource(macroSource)); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: "DUA0:[000000]SMALL"}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Name: "DUA0:[000000]SMALL.OBJ;1"})

	// A bare name.

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: "SMALL.MAR"}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Name: "DUA0:[000000]SMALL.OBJ;2"})

	// A directory alone gets the default name.
	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: "SMALL.MAR", Object: "DUA0:[000000]"}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Name: "DUA0:[000000]SMALL.OBJ;3"})

	// A name without a type gets OBJ, as on VMS.
	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: "SMALL.MAR", Object: "OTHER"}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Name: "DUA0:[000000]OTHER.OBJ;1"})

	// To the host.
	hostObj := filepath.Join(t.TempDir(), "small.obj")
	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: "SMALL.MAR", Object: hostObj}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Host: true, Name: hostObj})
}

// TestMacro_hostSourceVolumeObject writes a host source's object onto a
// volume, and checks a read-only volume is refused.
func TestMacro_hostSourceVolumeObject(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	src := filepath.Join(t.TempDir(), "small.mar")
	writeHostFile(t, src, macroSource)

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: "DUA0:[000000]SMALL.OBJ"}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	readObject(t, c, rms.FileLocation{Name: "DUA0:[000000]SMALL.OBJ"})

	path := filepath.Join(t.TempDir(), "ro.dsk")
	if err := c.cmd().InitializeContainer(path, 400, "ROVOL", 0, "RD54"); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Mount("DUA1", path, false); err != nil {
		t.Fatal(err)
	}

	err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: "DUA1:[000000]SMALL.OBJ"})
	if !isOpenFailure(err, "MACRO-E-OPENOUT, error opening DUA1:[000000]SMALL.OBJ;", "-RMS-E-WLK, ") {
		t.Errorf("object on a read-only volume: error = %v, want OPENOUT over RMS$_WLK", err)
	}
}

// TestMacro_include resolves .INCLUDE relative to the source, across host
// and volume files.
func TestMacro_include(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	mountFreshContainer(t, c, "DUA0")

	dir := t.TempDir()
	src := filepath.Join(dir, "main.mar")
	writeHostFile(t, src, "\t.PSECT\tDATA\n\t.INCLUDE \"host.inc\"\n\t.INCLUDE \"DUA0:[000000]VOL.INC\"\n\t.END\n")
	writeHostFile(t, filepath.Join(dir, "host.inc"), "HOSTSYM::\t.LONG\t1\n")

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]VOL.INC"}, rms.TextRecords,
		[][]byte{[]byte("VOLSYM::\t.LONG\t2")}); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: beside(src, "obj")}); err != nil {
		t.Fatalf("Macro: %v", err)
	}

	m := readObject(t, c, rms.FileLocation{Host: true, Name: filepath.Join(dir, "main.obj")})
	names := make([]string, 0, len(m.Symbols()))

	for _, sym := range m.Symbols() {
		names = append(names, sym.Name)
	}

	if !contains(names, "HOSTSYM") || !contains(names, "VOLSYM") {
		t.Errorf("symbols = %v, want HOSTSYM and VOLSYM from the included files", names)
	}

	// A missing include is an error, and the object says so.
	writeHostFile(t, src, "\t.INCLUDE \"none.inc\"\n")

	_ = os.Remove(filepath.Join(dir, "main.obj"))

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: beside(src, "obj")}); err == nil {
		t.Error("Macro with a missing include succeeded")
	}

	if severity := objectSeverity(t, filepath.Join(dir, "main.obj")); severity != obj.SeverityError {
		t.Errorf("the object's severity is %d, want an error's", severity)
	}
}

// TestMacro_fixtureLadder assembles every testdata/mar fixture with the
// MACRO command and checks each object reads back and passes Check.
func TestMacro_fixtureLadder(t *testing.T) {
	t.Parallel()
	sources, err := filepath.Glob(filepath.Join("..", "..", "testdata", "mar", "*.mar"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}

	for _, src := range sources {
		c, _ := newTestConsole(t)
		objPath := filepath.Join(t.TempDir(), "out.obj")

		if err := c.cmd().Macro(dclcmd.MacroOptions{Source: src, Object: objPath}); err != nil {
			t.Errorf("%s: %v", src, err)

			continue
		}

		readObject(t, c, rms.FileLocation{Host: true, Name: objPath})
	}
}

// TestDispatch_macroViaDCL runs MACRO through the DCL grammar: a quoted
// host path with /HOST, /OBJECT with and without a value, and /NOOBJECT.
func TestDispatch_macroViaDCL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	d, _ := newTestDispatcher(t)
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go
	src := filepath.Join(dir, "small.mar")
	writeHostFile(t, src, macroSource)

	if err := d.Dispatch(`MACRO "` + src + `"/HOST/NOOBJECT`); err != nil {
		t.Fatalf("MACRO/NOOBJECT: %v", err)
	}

	if names := dirNames(t, dir); len(names) != 1 {
		t.Errorf("/NOOBJECT left %v", names)
	}

	if err := d.Dispatch(`MACRO "` + src + `" /OBJECT`); err != nil {
		t.Fatalf("MACRO/OBJECT: %v", err)
	}

	m := readObject(t, d.Console, rms.FileLocation{Host: true, Name: filepath.Join(dir, "small.obj")})

	found := false

	for _, r := range m.Records {
		if h, ok := r.(*obj.TextHeader); ok && h.Text == `MACRO "`+src+`" /OBJECT` {
			found = true
		}
	}

	if !found {
		t.Error("the SRC header isn't the command line")
	}

	if err := d.Dispatch(`MACRO "` + src + `"/OBJECT="named.obj"`); err != nil {
		t.Fatalf("MACRO/OBJECT=: %v", err)
	}

	readObject(t, d.Console, rms.FileLocation{Host: true, Name: filepath.Join(dir, "named.obj")})
}

// splitSource splits source text into lines.
func splitSource(text string) [][]byte {
	splits := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	out := make([][]byte, 0, len(splits))

	for _, l := range splits {
		out = append(out, []byte(l))
	}

	return out
}

// TestDispatch_macroTraceback checks which choices of /DEBUG, /NODEBUG,
// /ENABLE, and /DISABLE write traceback records, as the Phase 29 probe's
// objects show (testdata/mar/list/README.md): all but /DEBUG=SYMBOLS,
// /DEBUG=NONE, /NODEBUG, and /DISABLE=TRACEBACK. The source's .ENABLE
// still has the last word.
func TestDispatch_macroTraceback(t *testing.T) {
	t.Parallel()
	d, _ := newTestDispatcher(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "tb.mar")

	writeHostFile(t, src, "\t.TITLE\tTB\n\t.PSECT\tCODE\n\t.ENTRY\tGO, ^M<>\n\tRET\n\t.END\tGO\n")

	again := filepath.Join(dir, "tbon.mar")

	writeHostFile(t, again, "\t.TITLE\tTB\n\t.ENABLE\tTRACEBACK\n\t.PSECT\tCODE\n\t.ENTRY\tGO, ^M<>\n\tRET\n\t.END\tGO\n")

	for _, tc := range []struct {
		source, qualifiers string
		traceback, debug   bool
	}{
		{src, "", true, false},
		{src, "/DEBUG", true, true},
		{src, "/DEBUG=TRACEBACK", true, false},
		{src, "/DEBUG=ALL", true, true},
		{src, "/ENABLE=DEBUG", true, true},
		{src, "/DEBUG=SYMBOLS", false, true},
		{src, "/DEBUG=NONE", false, false},
		{src, "/NODEBUG", false, false},
		{src, "/DISABLE=TRACEBACK", false, false},
		{src, "/DISABLE=TBK", false, false},
		{src, "/NODEBUG/ENABLE=TRACEBACK", true, false},
		{again, "/DISABLE=TRACEBACK", true, false},
	} {
		object := filepath.Join(dir, "tb.obj")
		if err := d.Dispatch(`MACRO "` + tc.source + `"/OBJECT="` + object + `"` + tc.qualifiers); err != nil {
			t.Fatalf("MACRO%s: %v", tc.qualifiers, err)
		}

		m := readObject(t, d.Console, rms.FileLocation{Host: true, Name: object})

		tbt, dbg := 0, 0

		for _, r := range m.Records {
			switch r.RecordType() {
			case obj.RecTBT:
				tbt++
			case obj.RecDBG:
				dbg++
			}
		}

		if got := dbg > 0; got != tc.debug {
			t.Errorf("%s%s: %d debugger records", filepath.Base(tc.source), tc.qualifiers, dbg)
		}

		if got := tbt > 0; got != tc.traceback {
			t.Errorf("%s%s: %d traceback records", filepath.Base(tc.source), tc.qualifiers, tbt)
		}
	}

	for _, bad := range []string{"/DEBUG=BOGUS", "/ENABLE=BOGUS", "/DISABLE=LOCAL_BLOCK"} {
		if err := d.Dispatch(`MACRO "` + src + `"/NOOBJECT` + bad); err == nil {
			t.Errorf("MACRO%s: no error", bad)
		}
	}
}

// TestMacro_debugSourceFile checks the source file a /DEBUG object's
// source correlation record describes: a host file's absolute path, its
// size as an end of file block and first free byte, and stream-LF.
func TestMacro_debugSourceFile(t *testing.T) {
	t.Parallel()
	d, _ := newTestDispatcher(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "dbg.mar")
	text := "\t.TITLE\tDBG\n\t.PSECT\tCODE\n\t.ENTRY\tGO, ^M<>\n\tRET\n\t.END\tGO\n"
	writeHostFile(t, src, text)

	object := filepath.Join(dir, "dbg.obj")
	if err := d.Dispatch(`MACRO "` + src + `"/OBJECT="` + object + `"/DEBUG`); err != nil {
		t.Fatal(err)
	}

	m := readObject(t, d.Console, rms.FileLocation{Host: true, Name: object})

	var groups [][]obj.Command

	for _, r := range m.Records {
		if tir, ok := r.(*obj.TIR); ok && tir.Type == obj.RecDBG {
			groups = append(groups, tir.Commands)
		}
	}

	recs, _, err := obj.DecodeDST(groups)
	if err != nil || len(recs) == 0 || recs[0].Type != obj.DSTSourceFile {
		t.Fatalf("DST records %v, %v; want the source file's first", recs, err)
	}

	abs, err := filepath.Abs(src)
	if err != nil {
		t.Fatal(err)
	}

	data := recs[0].Data
	spec := string(data[22 : 22+int(data[21])])
	eof, ffb := binary.LittleEndian.Uint32(data[14:]), binary.LittleEndian.Uint16(data[18:])

	if spec != abs || eof != 1 || int(ffb) != len(text) || data[20] != obj.RecordFormatStreamLF {
		t.Errorf("source file %q, end of file %d/%d, format %d; want %q, 1/%d, %d",
			spec, eof, ffb, data[20], abs, len(text), obj.RecordFormatStreamLF)
	}
}

// macroFailed says err is how the MACRO command ends an assembly with
// errors: %X10000002, an error with the inhibit bit set, its message not
// shown (the lines with errors and the summary have said it).
func macroFailed(err error) bool {
	var cond vmserrors.ConditionError

	return vmserrors.MessageInhibited(err) && errors.As(err, &cond) && cond.Status == 0x10000002
}
