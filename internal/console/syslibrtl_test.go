package console

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/testproc"
)

// LIBRTL.EXE on the system volume (docs/planning/PHASE-175 - RTL
// images.md, subtask 5): STARTUP.COM installs SYS$SHARE:LIBRTL.EXE, which
// RUN maps ahead of the copy built into govax; BUILDLIBRTL.COM builds it
// again from SYS$SOURCES, as a new version there, which is then the one
// programs use; and a routine a site adds to the sources, in VAX code at
// a new vector entry, links (LINK reads it from the file) and runs.

// libCaller writes a line with LIB$PUT_OUTPUT.
const libCaller = `	.TITLE	LIBCALL
	.PSECT	DATA,NOEXE,NOWRT
TEXT:	.ASCID	/LIBRTL says hello/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<>
	PUSHAQ	TEXT
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
	.END	START
`

// libCallerRun is what running LIBCALL shows.
const libCallerRun = "LIBRTL says hello\n  $STATUS == \"%X00000001\"\n"

// siteCaller calls LIB$SITE_HELLO, the routine TestSystemLIBRTL adds to
// LIBRTL's sources, and ends with its R0, a success status of its own
// (^X10000029, its message inhibited).
const siteCaller = `	.TITLE	SITECALL
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<>
	CALLS	#0,G^LIB$SITE_HELLO
	RET
	.END	START
`

// librtlSpec is the file the image activator mapped LIBRTL from for the
// last image process 1 ran.
func librtlSpec(c *Console) string {
	for _, icb := range c.ImageState(nil).ICBList {
		if icb.Name == "LIBRTL" {
			return icb.Spec.Name
		}
	}

	return ""
}

// sourceText is one of LIBRTL's committed sources, as lines.
func sourceText(t *testing.T, name string) []string {
	t.Helper()

	data, err := fs.ReadFile(rtlimage.Files, name)
	if err != nil {
		t.Fatal(err)
	}

	return sourceLines(string(data))
}

// TestSystemLIBRTL: a program linked against LIBRTL runs against
// SYS$SHARE:LIBRTL.EXE; BUILDLIBRTL.COM makes a new version from
// SYS$SOURCES, the committed image but for its times and linker's name,
// installs it in the old one's place, and cleans up after itself; the
// program then runs against it. A routine added to the sources (a module
// in VAX code, and an entry at the vector's end) is built in by the
// procedure, found by LINK in the file, and called.
func TestSystemLIBRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	const (
		first  = "_DUA0:[SYSTEM.][SYSLIB]LIBRTL.EXE;1"
		second = "_DUA0:[SYSTEM.][SYSLIB]LIBRTL.EXE;2"
		third  = "_DUA0:[SYSTEM.][SYSLIB]LIBRTL.EXE;3"
	)

	writeText(t, c, "[TEST]LIBCALL.MAR", sourceLines(libCaller)...)
	quietly(t, run, "MACRO LIBCALL", "LINK LIBCALL")

	if got := libraryRun(run, "LIBCALL"); got != libCallerRun {
		t.Errorf("LIBCALL:\n%s\nwant:\n%s", got, libCallerRun)
	}

	if spec := librtlSpec(c); spec != first {
		t.Errorf("LIBRTL came from %q, want %q", spec, first)
	}

	out := run("@SYS$SOURCES:BUILDLIBRTL")
	if !strings.HasSuffix(out, "LIBRTL.EXE built and put in SYS$SHARE\n") {
		t.Fatalf("BUILDLIBRTL:\n%s", out)
	}

	committed, _ := rtlimage.Image("LIBRTL")
	built := readVolume(t, c, second)

	if len(built) != len(committed) {
		t.Fatalf("BUILDLIBRTL's LIBRTL is %d bytes, the committed one %d", len(built), len(committed))
	}

	differ := 0

	for i := range built {
		if built[i] != committed[i] {
			differ++
		}
	}

	// The link time (8 bytes), the linker's name (up to 15), and the
	// global symbol table's creation time account for the differences;
	// anything more would mean the procedure builds another image.
	if differ > 32 {
		t.Errorf("BUILDLIBRTL's LIBRTL differs from the committed one in %d bytes", differ)
	}

	for _, spec := range []string{"SYS$SOURCES:*.OBJ;*", "SYS$SOURCES:*.EXE;*", "SYS$SOURCES:*.MLB;*"} {
		if names, err := c.ContainerSession.Search(spec); err == nil && len(names) > 0 {
			t.Errorf("BUILDLIBRTL left %v", names)
		}
	}

	if got := run("SHOW DEFAULT"); got != "  SYS$SYSDEVICE:[TEST]\n" {
		t.Errorf("after BUILDLIBRTL, the default is %q", got)
	}

	if got := run("INSTALL LIST SYS$SHARE:LIBRTL"); !strings.Contains(got, "LIBRTL;2 ") {
		t.Errorf("INSTALL LIST after the build:\n%s\nwant version 2 installed", got)
	}

	if got := libraryRun(run, "LIBCALL"); got != libCallerRun {
		t.Errorf("LIBCALL after the build:\n%s", got)
	}

	if spec := librtlSpec(c); spec != second {
		t.Errorf("after the build, LIBRTL came from %q, want %q", spec, second)
	}

	// A site's routine, LIB$SITE_HELLO, in VAX code, at the next free
	// entry, ^XC10.
	vector := sourceText(t, "src/lib_vector.mar")
	vector = append(vector[:len(vector)-1], "\t$RTL_CALL\tLIB$SITE_HELLO,0C10", "\t.END")
	writeText(t, c, "[SYSTEM.SOURCES]LIB_VECTOR.MAR", vector...)
	writeText(t, c, "[SYSTEM.SOURCES]LIB_HELLO.MAR",
		"\t.TITLE\tLIB_HELLO", "\t$RTL_LIBRARY\t1", "\t$RTL_CODE",
		"\t.ENTRY\tLIB$SITE_HELLO,^M<>", "\tMOVL\t#^X10000029,R0", "\tRET", "\t.END")

	var opt, com []string

	for _, line := range sourceText(t, "librtl.opt") {
		opt = append(opt, line)
		if line == "LIB_CALLG.OBJ" {
			opt = append(opt, "LIB_HELLO.OBJ")
		}
	}

	for _, line := range sourceText(t, "buildlibrtl.com") {
		com = append(com, line)
		if line == "$ macro/nolist lib_callg+rtlshim/library" {
			com = append(com, "$ macro/nolist lib_hello+rtlshim/library")
		}
	}

	writeText(t, c, "[SYSTEM.SOURCES]LIBRTL.OPT", opt...)
	writeText(t, c, "[SYSTEM.SOURCES]BUILDLIBRTL.COM", com...)

	if out := run("@SYS$SOURCES:BUILDLIBRTL"); !strings.HasSuffix(out, "LIBRTL.EXE built and put in SYS$SHARE\n") {
		t.Fatalf("BUILDLIBRTL with LIB$SITE_HELLO:\n%s", out)
	}

	writeText(t, c, "[TEST]SITECALL.MAR", sourceLines(siteCaller)...)
	quietly(t, run, "MACRO SITECALL", "LINK SITECALL")

	if got, want := libraryRun(run, "SITECALL"), "  $STATUS == \"%X10000029\"\n"; got != want {
		t.Errorf("SITECALL:\n%s\nwant:\n%s", got, want)
	}

	if spec := librtlSpec(c); spec != third {
		t.Errorf("SITECALL's LIBRTL came from %q, want %q", spec, third)
	}
}
