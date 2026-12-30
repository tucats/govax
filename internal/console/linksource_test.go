package console

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmsdef"
)

// vmsLibDir is testdata/vmslib, where files copied from a VAX are kept
// (only its README is in git).
var vmsLibDir = filepath.Join(testdataDir, "vmslib")

// vmsLibFile reads a file from testdata/vmslib, or skips the test.
func vmsLibFile(t *testing.T, name string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(vmsLibDir, name))
	if err != nil {
		t.Skipf("no %s: %v", name, err)
	}

	return data
}

// TestShimOffsetsMatchCapturedImages checks each shim for a routine in a
// captured shareable image (vmsdef.SharedImages: LIBRTL, say) against the
// image's global symbol table: a real image calls the routine at that
// offset, and RUN connects the call to the shim registered for it.
func TestShimOffsetsMatchCapturedImages(t *testing.T) {
	t.Parallel()
	checked := 0

	for _, e := range machine.ShimTable {
		if _, ok := vmsdef.SharedImages[e.Library]; !ok {
			continue
		}

		checked++

		if s, ok := vmsdef.ImageSymbols[e.Name]; !ok || s.Image != e.Library || s.Value != e.Offset {
			t.Errorf("%s's shim is at %s+^X%X; the captured table has %+v, %v", e.Name, e.Library, e.Offset, s, ok)
		}
	}

	if checked == 0 {
		t.Error("no shim is for a captured image")
	}
}

// TestCapturedLIBRTLMatchesImage checks the captured LIBRTL against
// LIBRTL.EXE itself: govax's own tables describe the image, and define
// each of its symbols, as the image's header and global symbol table do.
// The tables don't keep the image's ident, or its global symbol table's
// creation time and creator (a full map's), which only an image read
// from its file gives a link. Each symbol's place in the table is checked
// once the tables have places (vmsdef's ImageSymbols, regenerated from
// LIBRTL.EXE since Phase 68's subtask 7 added them).
func TestCapturedLIBRTLMatchesImage(t *testing.T) {
	t.Parallel()
	src, name, err := link.ReadShareableImage(vmsLibFile(t, "librtl.exe"))
	if err != nil {
		t.Fatal(err)
	}

	govax := dclcmd.GovaxSymbols(machine.ShimTable)

	want, _ := src.Image(name)
	want.Ident, want.Created, want.Creator = "", "", ""

	if got, ok := govax.Image(name); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("govax's %s is %+v, %v; the image's header says %+v", name, got, ok, want)
	}

	places := vmsdef.ImageSymbols["LIB$PUT_OUTPUT"].Order != 0

	for sym, d := range src.Symbols {
		if !places {
			d.Order = 0
		}

		if got, ok, _ := govax.Lookup(sym); !ok || got != d {
			t.Errorf("govax's %s is %+v, %v; the image has %+v", sym, got, ok, d)
		}
	}
}

// TestLibrarySymbolsMatchP1Vector checks the system services' addresses
// STARLET's SYS$P1_VECTOR gives (vmsdef.LibrarySymbols) against govax's
// own P1 vector, which LINK's own tables use and RUN implements. One
// spare slot differs (docs/DEVIATIONS.md).
func TestLibrarySymbolsMatchP1Vector(t *testing.T) {
	t.Parallel()
	checked := 0

	for _, e := range vmsdef.P1VectorTable {
		v, ok := vmsdef.LibrarySymbols[e.Name]
		if !ok {
			continue
		}

		checked++

		if v != e.Addr && e.Name != "SYS$SS_VECTOR_SPARE" {
			t.Errorf("%s is %#x in govax's P1 vector, %#x in STARLET", e.Name, e.Addr, v)
		}
	}

	if checked < 300 {
		t.Errorf("only %d services are in both", checked)
	}
}

// TestLink_capturedRoutineWithoutLibraries links a call to LIB$GET_INPUT,
// a LIBRTL routine govax has no shim for, and a use of SS$_NORMAL, which
// STARLET.OLB's SYS$SSDEF defines, with no VMS files at all: the captured
// tables define both, so neither is undefined. With the VMS libraries
// present, the image is the one they give.
func TestLink_capturedRoutineWithoutLibraries(t *testing.T) {
	t.Parallel()
	c := newBootableConsole(t)
	out := &bytes.Buffer{}
	c.Out = out
	c.HostLibrary = t.TempDir()

	dir := t.TempDir()
	writeHostFile(t, filepath.Join(dir, "getin.mar"), "\t.PSECT\tC,NOWRT,EXE\n\t.ENTRY\tGO,^M<>\n"+
		"\tCALLS\t#0,G^LIB$GET_INPUT\n\tMOVL\t#SS$_NORMAL,R0\n\tRET\n\t.END\tGO\n")

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, "getin.mar"), Object: filepath.Join(dir, "getin.obj")}); err != nil {
		t.Fatal(err)
	}

	linkGetin := func() []byte {
		t.Helper()

		out.Reset()

		if err := c.cmd().Link(dclcmd.LinkOptions{Objects: []string{filepath.Join(dir, "getin")}, Executable: filepath.Join(dir, "getin.exe")}); err != nil {
			t.Fatalf("LINK: %v", err)
		}

		if strings.Contains(out.String(), "UDFSYM") {
			t.Errorf("LINK reported an undefined symbol:\n%s", out.String())
		}

		data, err := os.ReadFile(filepath.Join(dir, "getin.exe"))
		if err != nil {
			t.Fatal(err)
		}

		return data
	}

	without := linkGetin()

	vmsLibFile(t, "imagelib.olb")
	vmsLibFile(t, "starlet.olb")
	vmsLibFile(t, "librtl.exe")

	c.HostLibrary = vmsLibDir

	if !sameImage(linkGetin(), without) {
		t.Error("the image linked from the VMS libraries differs from the one govax's own tables give")
	}
}

// linkHello assembles and links hello with c's LINK, and returns the
// image.
func linkHello(t *testing.T, c *Console, opts dclcmd.LinkOptions) []byte {
	t.Helper()

	dir := t.TempDir()
	assembleFixture(t, c, "hello", dir)

	opts.Objects = []string{filepath.Join(dir, "hello")}
	opts.Executable = filepath.Join(dir, "hello.exe")

	if err := c.cmd().Link(opts); err != nil {
		t.Fatalf("LINK: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "hello.exe"))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// sameImage reports whether two images of one program are the same apart
// from their header's link time and ident.
func sameImage(a, b []byte) bool {
	if len(a) != len(b) || len(a) < 512 {
		return false
	}

	a, b = bytes.Clone(a), bytes.Clone(b)

	for _, img := range [][]byte{a, b} {
		clear(img[0x24:0x28]) // IHD$L_IDENT: from the link time
		clear(img[0x98:0xA0]) // IHI$Q_LINKTIME
	}

	return bytes.Equal(a, b)
}

// TestLink_libraryDirectory links hello with IMAGELIB.OLB, STARLET.OLB,
// and LIBRTL.EXE in the host library directory. The image is the one
// govax's own tables give (/NOSYSLIB), and it runs.
func TestLink_libraryDirectory(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	vmsLibFile(t, "imagelib.olb")
	vmsLibFile(t, "starlet.olb")
	vmsLibFile(t, "librtl.exe")

	c := newBootableConsole(t)
	out := &bytes.Buffer{}
	c.Out = out
	c.HostLibrary = vmsLibDir

	withLibs := linkHello(t, c, dclcmd.LinkOptions{})
	without := linkHello(t, c, dclcmd.LinkOptions{NoSysLib: true})

	if !sameImage(withLibs, without) {
		t.Error("the image linked from the VMS libraries differs from /NOSYSLIB's")
	}

	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go
	exe := filepath.Join(dir, "hello.exe")

	if err := os.WriteFile(exe, withLibs, 0o644); err != nil {
		t.Fatal(err)
	}

	if got := runImage(t, c, exe); got != 1 || !strings.Contains(out.String(), "Hello, world!") {
		t.Errorf("R0 = %d, output %q", got, out.String())
	}
}

// TestLink_libraryMissingImage has IMAGELIB.OLB but no shareable images
// in the host directory. LIB$PUT_OUTPUT comes from LIBRTL.EXE built into
// govax, described as VMS's LINK saw VMS's, so the image is /NOSYSLIB's; a
// routine in an image with no file and no shim is an error naming the
// image.
func TestLink_libraryMissingImage(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	dir := t.TempDir()
	t.Chdir(dir) // where default outputs go
	if err := os.WriteFile(filepath.Join(dir, "IMAGELIB.OLB"), vmsLibFile(t, "imagelib.olb"), 0o644); err != nil {
		t.Fatal(err)
	}

	c := newBootableConsole(t)
	c.HostLibrary = dir

	withLib := linkHello(t, c, dclcmd.LinkOptions{})
	if !sameImage(withLib, linkHello(t, c, dclcmd.LinkOptions{NoSysLib: true})) {
		t.Error("hello linked through the shim differs from /NOSYSLIB's")
	}

	writeHostFile(t, filepath.Join(dir, "smg.mar"), "\t.PSECT\tC,NOWRT,EXE\n\t.ENTRY\tGO,^M<>\n"+
		"\tCALLS\t#0,G^SMG$CREATE_PASTEBOARD\n\tRET\n\t.END\tGO\n")

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: filepath.Join(dir, "smg.mar"), Object: filepath.Join(dir, "smg.obj")}); err != nil {
		t.Fatal(err)
	}

	err := c.cmd().Link(dclcmd.LinkOptions{Objects: []string{filepath.Join(dir, "smg")}, Executable: filepath.Join(dir, "smg.exe")})
	if err == nil || !strings.Contains(err.Error(), "SMGSHR.EXE") {
		t.Errorf("err = %v, want one naming SMGSHR.EXE", err)
	}
}

// TestLink_libraryLogicalNames finds IMAGELIB.OLB and LIBRTL.EXE through
// SYS$LIBRARY and SYS$SHARE on a mounted volume, not the host directory.
func TestLink_libraryLogicalNames(t *testing.T) {
	t.Parallel()
	imagelib := vmsLibFile(t, "imagelib.olb")
	librtl := vmsLibFile(t, "librtl.exe")

	c, _ := newTestConsole(t)

	path := filepath.Join(t.TempDir(), "lib.dsk")
	if err := c.cmd().InitializeContainer(path, 2000, "LIBVOL", 0, "RD54"); err != nil {
		t.Fatal(err)
	}

	if err := c.cmd().Mount("DUA1", path, true); err != nil {
		t.Fatal(err)
	}

	// A COPY/BINARY copy ends at the end-of-file byte; the volume file is
	// whole blocks.
	librtl = append(librtl, make([]byte, (512-len(librtl)%512)%512)...)

	for name, data := range map[string][]byte{"IMAGELIB.OLB": imagelib, "LIBRTL.EXE": librtl} {
		var blocks [][]byte
		for i := 0; i < len(data); i += 512 {
			blocks = append(blocks, data[i:i+512])
		}

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + name}, rms.ImageBlocks, blocks); err != nil {
			t.Fatal(err)
		}
	}

	// With the logical names undefined, and no host directory, IMAGELIB
	// isn't found: SMG$ routines are undefined.
	c.HostLibrary = t.TempDir()

	src, err := c.cmd().LinkSources(true)
	if err != nil || len(src) != 7 {
		t.Fatalf("sources %d, %v; want govax's CLI$INTERFACE module's, FTNRTL's, PLIGRTL's, DCLSHR's, JSONRTL's, govax's, and its LIB$INITIALIZE module's alone", len(src), err)
	}

	for _, name := range []string{"SYS$LIBRARY", "SYS$SHARE"} {
		if err := c.cmd().DefineLogicalName("LNM$PROCESS", name, []string{"DUA1:[000000]"}, lnm.Supervisor, 0, false); err != nil {
			t.Fatal(err)
		}
	}

	src, err = c.cmd().LinkSources(true)
	if err != nil || len(src) != 8 {
		t.Fatalf("sources %d, %v; want govax's CLI$INTERFACE module's, IMAGELIB's, FTNRTL's, PLIGRTL's, DCLSHR's, JSONRTL's, govax's, and its LIB$INITIALIZE module's", len(src), err)
	}

	d, ok, err := src[1].Lookup("LIB$GET_INPUT")
	if err != nil || !ok || d.Image != "LIBRTL" {
		t.Errorf("LIB$GET_INPUT = %+v, %v, %v", d, ok, err)
	}

	if i, ok := src[1].Image("LIBRTL"); !ok || i.Pages != 264 {
		t.Errorf("LIBRTL: %+v, %v", i, ok)
	}
}
