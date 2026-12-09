package console

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// linkMap links with a brief map and returns the map's text.
func linkMap(t *testing.T, c *Console, dir string, opts dclcmd.LinkOptions) string {
	t.Helper()

	opts.Map, opts.Brief, opts.MapFile = true, true, filepath.Join(dir, "link.map")

	if err := c.cmd().Link(opts); err != nil {
		t.Fatalf("LINK: %v", err)
	}

	data, err := os.ReadFile(opts.MapFile)
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

// TestLink_optionsFile links a program whose subroutine an options file
// names, with STACK=, IDENTIFICATION=, NAME=, and a SYMBOL= the subroutine
// uses. The image has the options' name, ident, and stack, and returns
// the symbol's value plus one.
func TestLink_optionsFile(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	c := newBootableConsole(t)
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go

	writeHostFile(t, filepath.Join(dir, "main.mar"), "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSTART,^M<>\n\tCALLS\t#0,SUB\n\tRET\n\t.END\tSTART\n")
	writeHostFile(t, filepath.Join(dir, "sub.mar"), "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSUB,^M<>\n\tMOVL\t#LIMIT,R0\n\tINCL\tR0\n\tRET\n\t.END\n")
	writeHostFile(t, filepath.Join(dir, "prog.opt"), "! The program's options\n"+
		"sub\t\t! the subroutine\nSTACK=30\nIDENTIFICATION=\"V9\"\n"+
		"NAME=PROGRAM\nSYMBOL=LIMIT,%X29\n")

	for _, name := range []string{"main", "sub"} {
		if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, name+".mar"), Object: filepath.Join(dir, name+".obj")}); err != nil {
			t.Fatal(err)
		}
	}

	text := linkMap(t, c, dir, dclcmd.LinkOptions{Files: []link.InputFile{
		{Name: filepath.Join(dir, "main")},
		{Name: "prog", Options: true},
	}})

	for _, want := range []string{
		"Stack size:                                             30. pages",
		"Image name and identification:                    PROGRAM V9",
		" sub.obj ",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the map:\n%s", want, text)
		}
	}

	if got := runImage(t, c, filepath.Join(dir, "main.exe")); got != 0x2A {
		t.Errorf("R0 = %d, want 42", got)
	}

	// An options file named first names the image.
	if err := c.cmd().Link(dclcmd.LinkOptions{Files: []link.InputFile{{Name: filepath.Join(dir, "prog"), Options: true}, {Name: "main"}}}); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "prog.exe")); err != nil {
		t.Errorf("no prog.exe: %v", err)
	}
}

// TestLink_clusters links a program laid out by options (docs/planning/PHASE-68's
// subtask 4): the default cluster at BASE=, its subroutine in a cluster
// of its own at another base, read first, and a psect made read-only by
// PSECT_ATTR=. The image runs, each routine at its cluster's address, and
// the map shows the clusters' addresses. Two clusters with one base are
// real LINK's CONFMEM, and no image.
func TestLink_clusters(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	c := newBootableConsole(t)
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go

	writeHostFile(t, filepath.Join(dir, "main.mar"), "\t.PSECT\tDATA,WRT,NOEXE\nVALUE:\t.LONG\t41\n"+
		"\t.PSECT\tCODE,NOWRT,EXE\n\t.ENTRY\tSTART,^M<>\n\tCALLS\t#0,SUB\n\tADDL2\tVALUE,R0\n\tRET\n\t.END\tSTART\n")
	writeHostFile(t, filepath.Join(dir, "sub.mar"), "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSUB,^M<>\n\tMOVL\t#1,R0\n\tRET\n\t.END\n")
	writeHostFile(t, filepath.Join(dir, "layout.opt"), "BASE=%X10000\n"+
		"CLUSTER=SUBS,%X20000,,sub\nPSECT_ATTR=DATA,NOWRT\n")
	writeHostFile(t, filepath.Join(dir, "clash.opt"), "BASE=%X10000\nCLUSTER=SUBS,%X10000,,sub\n")

	for _, name := range []string{"main", "sub"} {
		if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, name+".mar"), Object: filepath.Join(dir, name+".obj")}); err != nil {
			t.Fatal(err)
		}
	}

	opts := dclcmd.LinkOptions{Files: []link.InputFile{{Name: filepath.Join(dir, "main")}, {Name: "layout", Options: true}}}
	opts.Map, opts.MapFile = true, filepath.Join(dir, "link.map")

	if err := c.cmd().Link(opts); err != nil {
		t.Fatalf("LINK: %v", err)
	}

	data, err := os.ReadFile(opts.MapFile)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"SUB             00020000-R",
		"START           00010200-R",
		"DATA                            00010000 00010003 00000004 (          4.) BYTE  0 NOPIC,USR,CON,REL,LCL,NOSHR,NOEXE,  RD,NOWRT,NOVEC",
		"Virtual memory allocated:                         00010000 000203FF 00010400 (66560. bytes, 130. pages)",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("no %q in the map:\n%s", want, data)
		}
	}

	if got := runImage(t, c, filepath.Join(dir, "main.exe")); got != 42 {
		t.Errorf("R0 = %d, want 42", got)
	}

	err = c.cmd().Link(dclcmd.LinkOptions{Files: []link.InputFile{{Name: filepath.Join(dir, "main")}, {Name: "clash", Options: true}}, NoExecutable: true})

	want := "LINK-E-CONFMEM, conflicting virtual memory requirement\n\tat %X00010000 for 2. pages in cluster DEFAULT_CLUSTER\n%LINK-E-NOIMGFIL, image file not created"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}

	var ce vmserrors.ConditionError
	if !errors.As(err, &ce) || ce.Status != 0x106482B2 {
		t.Errorf("status %X, want %X", ce.Status, 0x106482B2)
	}
}

// TestLink_inputErrors checks what an input file can't be.
func TestLink_inputErrors(t *testing.T) {
	t.Parallel()
	c, _ := newTestConsole(t)
	dir := t.TempDir()
	obj := assembleFixture(t, c, "entry", dir)

	writeHostFile(t, filepath.Join(dir, "bad.opt"), "entry\nCLUSTERS=A,,,ENTRY\n")
	writeHostFile(t, filepath.Join(dir, "later.opt"), "UNSUPPORTED=1\n")
	writeHostFile(t, filepath.Join(dir, "none.opt"), "STACK=10\n")

	cases := []struct {
		files []link.InputFile
		want  string
	}{
		{[]link.InputFile{{Name: obj}, {Name: "bad", Options: true}}, "options line in error\n\t'CLUSTERS'=A,,,ENTRY"},
		{[]link.InputFile{{Name: obj}, {Name: "later", Options: true}}, "the option UNSUPPORTED= isn't supported yet"},
		{[]link.InputFile{{Name: filepath.Join(dir, "none"), Options: true}}, "LINK-F-NOMODS, no input modules specified (or found)"},
		{[]link.InputFile{{Name: obj}, {Name: "x", Shareable: true}}, "are named in an options file"},
		{[]link.InputFile{{Name: obj}, {Name: "entry.obj", Library: true}}, "entry.obj"},
	}

	for _, c2 := range cases {
		err := c.cmd().Link(dclcmd.LinkOptions{Files: c2.files, NoExecutable: true})
		if err == nil || !strings.Contains(err.Error(), c2.want) {
			t.Errorf("%+v: err = %v, want %q", c2.files, err, c2.want)
		}
	}
}

// TestLink_userLibraries links with the VMS libraries named as the user's
// own: STARLET.OLB searched with /LIBRARY, one of its modules added with
// /INCLUDE, IMAGELIB.OLB searched with /LIBRARY, and LIBRTL.EXE named in
// an options file with /SHAREABLE. Each image is the one govax's own
// tables give.
func TestLink_userLibraries(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	vmsLibFile(t, "starlet.olb")
	vmsLibFile(t, "imagelib.olb")
	vmsLibFile(t, "librtl.exe")

	starlet, _ := filepath.Abs(filepath.Join(vmsLibDir, "starlet.olb"))
	imagelib, _ := filepath.Abs(filepath.Join(vmsLibDir, "imagelib.olb"))
	librtl, _ := filepath.Abs(filepath.Join(vmsLibDir, "librtl.exe"))

	c := newBootableConsole(t)
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go

	writeHostFile(t, filepath.Join(dir, "exit.mar"), "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSTART,^M<>\n\tPUSHL\t#1\n\tCALLS\t#1,G^SYS$EXIT\n\tRET\n\t.END\tSTART\n")

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, "exit.mar"), Object: filepath.Join(dir, "exit.obj")}); err != nil {
		t.Fatal(err)
	}

	exit := filepath.Join(dir, "exit")
	exe := filepath.Join(dir, "exit.exe")

	image := func(opts dclcmd.LinkOptions) []byte {
		t.Helper()

		if err := c.cmd().Link(opts); err != nil {
			t.Fatalf("LINK: %v", err)
		}

		data, err := os.ReadFile(exe)
		if err != nil {
			t.Fatal(err)
		}

		return data
	}

	own := image(dclcmd.LinkOptions{Objects: []string{exit}, NoSysLib: true, Executable: beside(exit, "exe")})

	if lib := image(dclcmd.LinkOptions{Files: []link.InputFile{{Name: exit}, {Name: starlet, Library: true}}, NoSysLib: true}); !sameImage(own, lib) {
		t.Error("the image linked with STARLET/LIBRARY differs from govax's tables'")
	}

	text := linkMap(t, c, dir, dclcmd.LinkOptions{Files: []link.InputFile{{Name: exit}, {Name: starlet, Include: []string{"SYS$SSDEF"}}}, NoSysLib: true})
	if !strings.Contains(text, "\nSYS$SSDEF ") {
		t.Errorf("the included module isn't in the map:\n%s", text)
	}

	hello := linkHello(t, c, dclcmd.LinkOptions{NoSysLib: true})

	c.HostLibrary = vmsLibDir
	withImagelib := linkHello(t, c, dclcmd.LinkOptions{Files: []link.InputFile{{Name: imagelib, Library: true}}, NoSysLib: true})
	c.HostLibrary = ""

	if !sameImage(hello, withImagelib) {
		t.Error("the image linked with IMAGELIB/LIBRARY differs from govax's tables'")
	}

	opt := filepath.Join(dir, "corevms.opt")
	writeHostFile(t, opt, `"`+librtl+`"/SHAREABLE`+"\n") // a host path is quoted, for its slashes

	if withImage := linkHello(t, c, dclcmd.LinkOptions{Files: []link.InputFile{{Name: opt, Options: true}}, NoSysLib: true}); !sameImage(hello, withImage) {
		t.Error("the image linked with LIBRTL/SHAREABLE differs from govax's tables'")
	}
}

// TestDispatch_linkPositionalQualifiers runs LINK through DCL with an
// options file named by a positional /OPTIONS.
func TestDispatch_linkPositionalQualifiers(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	d, c := newTestDispatcher(t)
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go
	entry := assembleFixture(t, c, "entry", dir)
	assembleFixture(t, c, "data", dir)

	writeHostFile(t, filepath.Join(dir, "more.opt"), "data\nIDENT=V5\n")

	mapFile := filepath.Join(dir, "entry.map")
	if err := d.Dispatch(`LINK "` + entry + `","more"/OPTIONS/MAP="` + mapFile + `"/BRIEF`); err != nil {
		t.Fatalf("LINK: %v", err)
	}

	data, err := os.ReadFile(mapFile)
	if err != nil {
		t.Fatal(err)
	}

	if text := string(data); !strings.Contains(text, "\nDATA ") || !strings.Contains(text, "ENTRY V5\n") {
		t.Errorf("map:\n%s", text)
	}
}

// TestLink_warnings links an object whose symbols nothing defines, and
// one with no transfer address: real LINK's warnings are printed, and the
// images are written.
func TestLink_warnings(t *testing.T) {
	t.Parallel()
	c, out := newTestConsole(t)
	dir := t.TempDir()

	writeHostFile(t, filepath.Join(dir, "undef.mar"), "\t.PSECT\tCODE,NOWRT,EXE\n"+
		"\t.ENTRY\tSTART,^M<>\n\tCALLS\t#0,NOWHERE\n\tRET\n\t.END\tSTART\n")
	writeHostFile(t, filepath.Join(dir, "notfr.mar"), "\t.PSECT\tDATA,NOEXE\n\t.LONG\t1\n\t.END\n")

	for _, name := range []string{"undef", "notfr"} {
		if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, name+".mar"), Object: filepath.Join(dir, name+".obj")}); err != nil {
			t.Fatal(err)
		}

		out.Reset()

		if err := c.cmd().Link(dclcmd.LinkOptions{Objects: []string{filepath.Join(dir, name)}, Executable: filepath.Join(dir, name+".exe")}); err != nil {
			t.Fatalf("LINK %s: %v", name, err)
		}

		if _, err := os.Stat(filepath.Join(dir, name+".exe")); err != nil {
			t.Errorf("no image: %v", err)
		}

		want := "%LINK-W-NUDFSYMS, 1 undefined symbol:\n%LINK-I-UDFSYM, \tNOWHERE \n%LINK-W-USEUNDEF, undefined symbol NOWHERE referenced\n\tin psect CODE offset %X00000004\n"
		if name == "notfr" {
			want = "%LINK-W-USRTFR, image " + filepath.Join(dir, "notfr.exe") + " has no user transfer address\n"
		}

		if !strings.Contains(out.String(), want) {
			t.Errorf("%s: output %q, want %q", name, out.String(), want)
		}
	}
}

// TestRun_addressFixup runs the image real LINK made of addr.mar
// (testdata/link/vax/addr.exe), which calls LIB$PUT_OUTPUT through a
// longword a .ADDRESS fixup fills in. With no LIBRTL.EXE, the fixup
// reaches govax's shim, and the message is printed.
func TestRun_addressFixup(t *testing.T) {
	t.Parallel()
	c := newBootableConsole(t)
	out := &bytes.Buffer{}
	c.Out = out

	exe := filepath.Join("..", "..", "testdata", "link", "vax", "addr.exe")

	if got := runImage(t, c, exe); got != 1 || !strings.Contains(out.String(), "Called through .ADDRESS") {
		t.Errorf("R0 = %d, output %q", got, out.String())
	}
}
