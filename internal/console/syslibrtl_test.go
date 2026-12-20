package console

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/dclcmd"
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
func librtlSpec(c *Console) string { return librarySpec(c, "LIBRTL") }

// librarySpec is the file the image activator mapped the shareable image
// name from for the last image process 1 ran.
func librarySpec(c *Console, name string) string {
	for _, icb := range c.ImageState(nil).ICBList {
		if icb.Name == name {
			return icb.Spec.Name
		}
	}

	return ""
}

// rebuildLibrary runs the library's build procedure from SYS$SOURCES
// (BUILDLIBRTL.COM for LIBRTL) and checks what it did: the image it
// made, spec, is the committed one but for its times and the linker's
// name; it left nothing behind in SYS$SOURCES nor changed the default
// directory; and it installed the new version in the old one's place.
func rebuildLibrary(t *testing.T, c *Console, run func(string) string, name, spec string) {
	t.Helper()

	committed, _ := rtlimage.Image(name)
	restore := asBuiltBy(committed)

	out := run("@SYS$SOURCES:BUILD" + name)
	restore()

	if !strings.HasSuffix(out, name+".EXE built and put in SYS$SHARE\n") {
		t.Fatalf("BUILD%s:\n%s", name, out)
	}

	built := readVolume(t, c, spec)

	if len(built) != len(committed) {
		t.Fatalf("BUILD%s's image is %d bytes, the committed one %d", name, len(built), len(committed))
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
		t.Errorf("BUILD%s's image differs from the committed one in %d bytes", name, differ)
	}

	for _, spec := range []string{"SYS$SOURCES:*.OBJ;*", "SYS$SOURCES:*.EXE;*", "SYS$SOURCES:*.MLB;*"} {
		if names, err := c.ContainerSession.Search(spec); err == nil && len(names) > 0 {
			t.Errorf("BUILD%s left %v", name, names)
		}
	}

	if got := run("SHOW DEFAULT"); got != "  SYS$SYSDEVICE:[TEST]\n" {
		t.Errorf("after BUILD%s, the default is %q", name, got)
	}

	// INSTALL LIST names the file NAME;VERSION, its type in the heading.
	version := name + spec[strings.LastIndex(spec, ";"):]
	if got := run("INSTALL LIST SYS$SHARE:" + name); !strings.Contains(got, version+" ") {
		t.Errorf("INSTALL LIST after the build:\n%s\nwant %s installed", got, version)
	}
}

// asBuiltBy sets dclcmd.BuildVersion to the govax version image names,
// so that a library built again at the prompt names its linker as the
// generator named the committed image's (internal/buildver), and
// returns a function that sets it back. The linker's name is in the
// global symbol table's header, where a longer name moves what follows.
// Only a test in a process of its own (testproc.Isolate) may use it.
func asBuiltBy(image []byte) func() {
	saved := dclcmd.BuildVersion
	dclcmd.BuildVersion = buildver.FromImage(image)

	return func() { dclcmd.BuildVersion = saved }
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

	rebuildLibrary(t, c, run, "LIBRTL", second)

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

// tableCaller lowercases a string through LIBRTL2's LIB$AB_LOWERCASE, a
// table in the library's writable section that the program addresses
// directly, and writes it with LIB$PUT_OUTPUT.
const tableCaller = `	.TITLE	TABCALL
	.PSECT	DATA,NOEXE,WRT
TEXT:	.ASCID	/LIBRTL2 SAYS HELLO/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<R2,R3,R4,R5>
	MOVQ	TEXT,R0
	MOVTC	R0,@4+TEXT,#0,G^LIB$AB_LOWERCASE,R0,@4+TEXT
	PUSHAQ	TEXT
	CALLS	#1,G^LIB$PUT_OUTPUT
	RET
	.END	START
`

// TestSystemLIBRTL2: a program linked against LIBRTL2 reads one of its
// tables from SYS$SHARE:LIBRTL2.EXE, and BUILDLIBRTL2.COM makes a new
// version from SYS$SOURCES, the committed image but for its times, which
// the program then uses.
func TestSystemLIBRTL2(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	const (
		first  = "_DUA0:[SYSTEM.][SYSLIB]LIBRTL2.EXE;1"
		second = "_DUA0:[SYSTEM.][SYSLIB]LIBRTL2.EXE;2"
		want   = "librtl2 says hello\n  $STATUS == \"%X00000001\"\n"
	)

	writeText(t, c, "[TEST]TABCALL.MAR", sourceLines(tableCaller)...)
	quietly(t, run, "MACRO TABCALL", "LINK TABCALL")

	if got := libraryRun(run, "TABCALL"); got != want {
		t.Errorf("TABCALL:\n%s\nwant:\n%s", got, want)
	}

	if spec := librarySpec(c, "LIBRTL2"); spec != first {
		t.Errorf("LIBRTL2 came from %q, want %q", spec, first)
	}

	rebuildLibrary(t, c, run, "LIBRTL2", second)

	if got := libraryRun(run, "TABCALL"); got != want {
		t.Errorf("TABCALL after the build:\n%s", got)
	}

	if spec := librarySpec(c, "LIBRTL2"); spec != second {
		t.Errorf("after the build, LIBRTL2 came from %q, want %q", spec, second)
	}
}

// sqrtCaller takes MTH$SQRT of 4.0 and ends with 1 if it is 2.0, or 3
// (an error status, but one with no message) if not.
const sqrtCaller = `	.TITLE	SQRTCALL
	.PSECT	DATA,NOEXE,WRT
FOUR:	.FLOAT	4.0
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<>
	PUSHAF	FOUR
	CALLS	#1,G^MTH$SQRT
	CMPF	R0,#2.0
	BNEQ	10$
	MOVL	#1,R0
	RET
10$:	MOVL	#^X10000002,R0
	RET
	.END	START
`

// TestSystemMTHRTL: STARTUP.COM defines MTHRTL as SYS$SHARE:MTHRTL.EXE,
// as VMS does, and installs it; a program linked against MTHRTL runs
// against that file; and BUILDMTHRTL.COM makes a new version from
// SYS$SOURCES, the committed image but for its times, which the logical
// name then finds.
func TestSystemMTHRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	const (
		first  = "_DUA0:[SYSTEM.][SYSLIB]MTHRTL.EXE;1"
		second = "_DUA0:[SYSTEM.][SYSLIB]MTHRTL.EXE;2"
		want   = "  $STATUS == \"%X00000001\"\n"
	)

	if got := run("SHOW LOGICAL MTHRTL"); !strings.Contains(got, `"MTHRTL" = "SYS$SHARE:MTHRTL.EXE" (LNM$SYSTEM_TABLE)`) {
		t.Errorf("SHOW LOGICAL MTHRTL:\n%s", got)
	}

	writeText(t, c, "[TEST]SQRTCALL.MAR", sourceLines(sqrtCaller)...)
	quietly(t, run, "MACRO SQRTCALL", "LINK SQRTCALL")

	if got := libraryRun(run, "SQRTCALL"); got != want {
		t.Errorf("SQRTCALL:\n%s\nwant:\n%s", got, want)
	}

	if spec := librarySpec(c, "MTHRTL"); spec != first {
		t.Errorf("MTHRTL came from %q, want %q", spec, first)
	}

	rebuildLibrary(t, c, run, "MTHRTL", second)

	if got := libraryRun(run, "SQRTCALL"); got != want {
		t.Errorf("SQRTCALL after the build:\n%s", got)
	}

	if spec := librarySpec(c, "MTHRTL"); spec != second {
		t.Errorf("after the build, MTHRTL came from %q, want %q", spec, second)
	}
}

// lbrCaller opens SYS$HELP:HELPLIB.HLB for reading with LBR$INI_CONTROL
// and LBR$OPEN, closes it with LBR$CLOSE, and ends with LBR$_NORMAL, a
// value LINK takes from LBRSHR's absolute symbols; or with the first
// failing routine's status.
const lbrCaller = `	.TITLE	LBRCALL
	.PSECT	DATA,NOEXE,WRT,LONG
INDEX:	.LONG	0
READ:	.LONG	1
TYPE:	.LONG	0
NAME:	.ASCID	/SYS$HELP:HELPLIB.HLB/
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<>
	PUSHAL	TYPE
	PUSHAL	READ
	PUSHAL	INDEX
	CALLS	#3,G^LBR$INI_CONTROL
	BLBC	R0,10$
	PUSHAQ	NAME
	PUSHAL	INDEX
	CALLS	#2,G^LBR$OPEN
	BLBC	R0,10$
	PUSHAL	INDEX
	CALLS	#1,G^LBR$CLOSE
	BLBC	R0,10$
	MOVL	#LBR$_NORMAL,R0
10$:	RET
	.END	START
`

// TestSystemLBRSHR: a program linked against LBRSHR runs against
// SYS$SHARE:LBRSHR.EXE, which STARTUP.COM installs, and
// BUILDLBRSHR.COM makes a new version from SYS$SOURCES, the committed
// image but for its times, which the program then uses.
func TestSystemLBRSHR(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	const (
		first  = "_DUA0:[SYSTEM.][SYSLIB]LBRSHR.EXE;1"
		second = "_DUA0:[SYSTEM.][SYSLIB]LBRSHR.EXE;2"
		want   = "  $STATUS == \"%X00268001\"\n"
	)

	if got := run("INSTALL LIST SYS$SHARE:LBRSHR"); !strings.Contains(got, "LBRSHR;1 ") {
		t.Errorf("INSTALL LIST SYS$SHARE:LBRSHR:\n%s", got)
	}

	writeText(t, c, "[TEST]LBRCALL.MAR", sourceLines(lbrCaller)...)
	quietly(t, run, "MACRO LBRCALL", "LINK LBRCALL")

	if got := libraryRun(run, "LBRCALL"); got != want {
		t.Errorf("LBRCALL:\n%s\nwant:\n%s", got, want)
	}

	if spec := librarySpec(c, "LBRSHR"); spec != first {
		t.Errorf("LBRSHR came from %q, want %q", spec, first)
	}

	rebuildLibrary(t, c, run, "LBRSHR", second)

	if got := libraryRun(run, "LBRCALL"); got != want {
		t.Errorf("LBRCALL after the build:\n%s", got)
	}

	if spec := librarySpec(c, "LBRSHR"); spec != second {
		t.Errorf("after the build, LBRSHR came from %q, want %q", spec, second)
	}
}

// uaiCaller calls SYS$GETUAI, which LINK finds only in SECURESHR.EXE's
// file (govax's tables lack it, and govax has no $GETUAI): its routine
// signals LIB$_NOTIMPL, and the program ends with the condition.
const uaiCaller = `	.TITLE	UAICALL
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<>
	CALLS	#0,G^SYS$GETUAI
	RET
	.END	START
`

// TestSystemSECURESHR: a program linked against SECURESHR runs against
// SYS$SHARE:SECURESHR.EXE and SECURESHRP.EXE, which STARTUP.COM
// installs (SECURESHRP /PROTECTED, as on VMS); LINK finds SYS$GETUAI in
// the file; and each library's build procedure makes a new version from
// SYS$SOURCES.
func TestSystemSECURESHR(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	if got := run("INSTALL LIST/FULL SYS$SHARE:SECURESHRP"); !strings.Contains(got, "SECURESHRP;1 ") || !strings.Contains(got, "Prot") {
		t.Errorf("INSTALL LIST/FULL SYS$SHARE:SECURESHRP:\n%s\nwant it installed /PROTECTED", got)
	}

	writeText(t, c, "[TEST]UAICALL.MAR", sourceLines(uaiCaller)...)
	quietly(t, run, "MACRO UAICALL", "LINK UAICALL")

	if got := libraryRun(run, "UAICALL"); !strings.Contains(got, "NOTIMPL") || !strings.Contains(got, "SYS$GETUAI") {
		t.Errorf("UAICALL:\n%s\nwant SYS$GETUAI's NOTIMPL", got)
	}

	for _, name := range []string{"SECURESHR", "SECURESHRP"} {
		if spec, want := librarySpec(c, name), "_DUA0:[SYSTEM.][SYSLIB]"+name+".EXE;1"; spec != want {
			t.Errorf("%s came from %q, want %q", name, spec, want)
		}
	}

	rebuildLibrary(t, c, run, "SECURESHRP", "_DUA0:[SYSTEM.][SYSLIB]SECURESHRP.EXE;2")
	rebuildLibrary(t, c, run, "SECURESHR", "_DUA0:[SYSTEM.][SYSLIB]SECURESHR.EXE;2")

	libraryRun(run, "UAICALL")

	for _, name := range []string{"SECURESHR", "SECURESHRP"} {
		if spec, want := librarySpec(c, name), "_DUA0:[SYSTEM.][SYSLIB]"+name+".EXE;2"; spec != want {
			t.Errorf("after the builds, %s came from %q, want %q", name, spec, want)
		}
	}
}

// TestSystemHFSRTL: TYPE.EXE, which uses HFSRTL, runs against
// SYS$SHARE:HFSRTL.EXE, which STARTUP.COM installs, and BUILDHFSRTL.COM
// makes a new version from SYS$SOURCES, the committed image but for its
// times, which TYPE then uses.
func TestSystemHFSRTL(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	const (
		first  = "_DUA0:[SYSTEM.][SYSLIB]HFSRTL.EXE;1"
		second = "_DUA0:[SYSTEM.][SYSLIB]HFSRTL.EXE;2"
		want   = "HFSRTL is a library\n"
	)

	writeText(t, c, "[TEST]NOTE.TXT", "HFSRTL is a library")

	if got := run("TYPE NOTE.TXT"); got != want {
		t.Errorf("TYPE NOTE.TXT:\n%s\nwant:\n%s", got, want)
	}

	if spec := librarySpec(c, "HFSRTL"); spec != first {
		t.Errorf("HFSRTL came from %q, want %q", spec, first)
	}

	rebuildLibrary(t, c, run, "HFSRTL", second)

	if got := run("TYPE NOTE.TXT"); got != want {
		t.Errorf("TYPE NOTE.TXT after the build:\n%s", got)
	}

	if spec := librarySpec(c, "HFSRTL"); spec != second {
		t.Errorf("after the build, HFSRTL came from %q, want %q", spec, second)
	}
}

// deccCaller uses DECC$SHR's routines in VAX code (strcpy, strcat,
// strlen), its data (the character class table DECC$$GA___CTYPET points
// to), one in Go (DECC$DPRINTF, which LINK finds only in the file, as
// govax's tables call it DECC$PRINTF), and CMA$TIS_SHR's errno, set and
// read back through two calls of CMA$TIS_ERRNO_GET_ADDR.
const deccCaller = `	.TITLE	DECCALL
	.PSECT	DATA,NOEXE,WRT
BUF:	.BLKB	64
HELLO:	.ASCIZ	/HELLO, /
WORLD:	.ASCIZ	/WORLD/
FMT:	.ASCIZ	/%s %d %d %d/<10>
	.PSECT	CODE,EXE,NOWRT
	.ENTRY	START,^M<R2>
	CALLS	#0,G^CMA$TIS_ERRNO_GET_ADDR
	MOVL	#42,(R0)
	CALLS	#0,G^CMA$TIS_ERRNO_GET_ADDR
	MOVL	(R0),R2
	PUSHAB	HELLO
	PUSHAB	BUF
	CALLS	#2,G^DECC$STRCPY
	PUSHAB	WORLD
	PUSHL	R0
	CALLS	#2,G^DECC$STRCAT
	PUSHL	R0
	CALLS	#1,G^DECC$STRLEN
	MOVL	G^DECC$$GA___CTYPET,R1
	PUSHL	^X104(R1)
	PUSHL	R0
	PUSHL	R2
	PUSHAB	BUF
	PUSHAB	FMT
	CALLS	#5,G^DECC$DPRINTF
	MOVL	#1,R0
	RET
	.END	START
`

// TestSystemDECCSHR: a program linked against DECC$SHR and CMA$TIS_SHR
// runs against SYS$SHARE's files, which STARTUP.COM installs
// (CMA$TIS_SHR without /SHARED, as on VMS); and each library's build
// procedure makes a new version from SYS$SOURCES, which the program then
// uses. 'A”s class bits are 961 (^X3C1).
func TestSystemDECCSHR(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	c, run := libraryConsole(t, true)

	const want = "HELLO, WORLD 42 12 961\n  $STATUS == \"%X00000001\"\n"

	if got := run("INSTALL LIST/FULL SYS$SHARE:CMA$TIS_SHR"); !strings.Contains(got, "CMA$TIS_SHR;1 ") || strings.Contains(got, "Shar") {
		t.Errorf("INSTALL LIST/FULL SYS$SHARE:CMA$TIS_SHR:\n%s\nwant it installed, not /SHARED", got)
	}

	writeText(t, c, "[TEST]DECCALL.MAR", sourceLines(deccCaller)...)
	quietly(t, run, "MACRO DECCALL", "LINK DECCALL")

	if got := libraryRun(run, "DECCALL"); got != want {
		t.Errorf("DECCALL:\n%s\nwant:\n%s", got, want)
	}

	for _, name := range []string{"DECC$SHR", "CMA$TIS_SHR"} {
		if spec, want := librarySpec(c, name), "_DUA0:[SYSTEM.][SYSLIB]"+name+".EXE;1"; spec != want {
			t.Errorf("%s came from %q, want %q", name, spec, want)
		}
	}

	for _, name := range []string{"DECC$SHR", "CMA$TIS_SHR"} {
		rebuildLibrary(t, c, run, name, "_DUA0:[SYSTEM.][SYSLIB]"+name+".EXE;2")
	}

	if got := libraryRun(run, "DECCALL"); got != want {
		t.Errorf("DECCALL after the builds:\n%s", got)
	}

	for _, name := range []string{"DECC$SHR", "CMA$TIS_SHR"} {
		if spec, want := librarySpec(c, name), "_DUA0:[SYSTEM.][SYSLIB]"+name+".EXE;2"; spec != want {
			t.Errorf("after the build, %s came from %q, want %q", name, spec, want)
		}
	}
}
