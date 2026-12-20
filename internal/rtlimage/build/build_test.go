package build

import (
	"io/fs"
	"os"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsimage"
)

// tstLibrary is the test library in testdata: one entry of each form
// RTLSHIM.MAR makes (testdata/src/tst_vector.mar).
var tstLibrary = rtlimage.Library{Name: "TSTRTL", Prefix: "tst"}

// tstFiles is the test library's sources with the real RTLSHIM.MAR, laid
// out as rtlimage.Files are; edit, if it isn't nil, changes a source's
// text first.
func tstFiles(t *testing.T, edit func(name, text string) string) fs.FS {
	t.Helper()

	files := fstest.MapFS{}

	shim, err := fs.ReadFile(rtlimage.Files, path.Join(rtlimage.SourceDir, rtlimage.MacroSource))
	if err != nil {
		t.Fatal(err)
	}

	files[path.Join(rtlimage.SourceDir, rtlimage.MacroSource)] = &fstest.MapFile{Data: shim}

	for _, name := range []string{"tstrtl.opt", "src/tst_vector.mar", "src/tst_shims.mar"} {
		data, err := os.ReadFile(path.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}

		if edit != nil {
			data = []byte(edit(name, string(data)))
		}

		files[name] = &fstest.MapFile{Data: data}
	}

	return files
}

// tstExpect is what the test library's image holds.
var tstExpect = Expect{
	Number: 2,
	Symbols: map[string]uint32{
		"TST$AB_TABLE": 0x00, "TST$ONE": 0x08, "TST$TWO_R1": 0x10,
		"TST$NATIVE": 0x20, "TST$SIGNAL": 0x28, "TST$SHORT": 0x38,
	},
	Entries: []Entry{
		{Name: "TST$AB_TABLE", Offset: 0x00, Data: []byte{1, 2, 3, 4, 5, 6, 7, 8}},
		{Name: "TST$ONE", Offset: 0x08},
		{Name: "TST$TWO_R1", Offset: 0x10, JSB: true},
		{Name: "spare", Offset: 0x18},
		{Name: "TST$NATIVE", Offset: 0x20, Code: Native},
		{Name: "TST$SIGNAL", Offset: 0x28, KeepR0: true},
		{Name: "TST$SHORT", Offset: 0x38},
	},
}

// TestBuildTestLibrary: the macros make a shareable image linked
// position-independent and without traceback, whose every entry Check
// finds as the sources wrote it.
func TestBuildTestLibrary(t *testing.T) {
	t.Parallel()

	image, err := Build(tstFiles(t, nil), tstLibrary, "")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	img, err := vmsimage.ReadImage(image)
	if err != nil {
		t.Fatal(err)
	}

	if img.Type != vmsimage.TypeShareable {
		t.Errorf("image type %d, want shareable", img.Type)
	}

	const picimg, lnkdebug = 1 << 3, 1 << 0
	if img.LinkFlags&picimg == 0 {
		t.Error("the image isn't marked position-independent (IHD$V_PICIMG)")
	}

	if img.LinkFlags&lnkdebug != 0 || img.DSTBlockCount() != 0 {
		t.Error("the image has debug or traceback records, want none (/NOTRACEBACK)")
	}

	for _, err := range Check(image, tstExpect) {
		t.Error(err)
	}

	// The same sources make the same image.
	again, err := Build(tstFiles(t, nil), tstLibrary, "")
	if err != nil {
		t.Fatal(err)
	}

	if string(again) != string(image) {
		t.Error("two builds of the same sources differ")
	}
}

// TestCheckFindsMistakes: Check reports each kind of mistake it's for.
func TestCheckFindsMistakes(t *testing.T) {
	t.Parallel()

	image, err := Build(tstFiles(t, nil), tstLibrary, "")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	cases := []struct {
		name   string
		change func(e *Expect)
		want   string
	}{
		{"a symbol VMS has that the image doesn't", func(e *Expect) { e.Symbols["TST$THREE"] = 0x40 }, "TST$THREE: not a universal symbol"},
		{"a symbol at another offset", func(e *Expect) { e.Symbols["TST$ONE"] = 0x18 }, "TST$ONE: at ^X8, VMS's is at ^X18"},
		{"a native routine with a stub", func(e *Expect) { e.Entries[1].Code = Native }, "a stub, but the routine is in VAX code"},
		{"a Go routine with VAX code", func(e *Expect) { e.Entries[4].Code = Shim }, "not a stub, but govax has the routine in Go"},
		{"a CALL routine that's a JSB one", func(e *Expect) { e.Entries[1].JSB = true }, "JSB entry false, want true"},
		{"a routine that keeps R0", func(e *Expect) { e.Entries[1].KeepR0 = true }, "keeps R0 false, want true"},
		{"another library's number", func(e *Expect) { e.Number = 3 }, "the stub's key is ^X20008, want ^X30008"},
		{"a table's bytes", func(e *Expect) { e.Entries[0].Data = []byte{9} }, "the table's bytes aren't govax's"},
	}

	for _, c := range cases {
		want := Expect{Number: tstExpect.Number, Symbols: map[string]uint32{}, Entries: append([]Entry(nil), tstExpect.Entries...)}
		for k, v := range tstExpect.Symbols {
			want.Symbols[k] = v
		}

		c.change(&want)

		var text []string
		for _, err := range Check(image, want) {
			text = append(text, err.Error())
		}

		if !strings.Contains(strings.Join(text, "\n"), c.want) {
			t.Errorf("%s: Check said %q, want %q", c.name, text, c.want)
		}
	}
}

// TestCheckFindsAStubWithAnotherKey: a stub line copied without its
// offset changed is caught, though no Entry names the routine.
func TestCheckFindsAStubWithAnotherKey(t *testing.T) {
	t.Parallel()

	image, err := Build(tstFiles(t, func(name, text string) string {
		return strings.Replace(text, "$RTL_SHIM	TST$SHORT,0038", "$RTL_SHIM	TST$SHORT,0008", 1)
	}), tstLibrary, "")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	errs := Check(image, Expect{Number: 2})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "TST$SHORT (^X38): its stub's key is ^X20008") {
		t.Errorf("Check = %v, want TST$SHORT's wrong key", errs)
	}
}

// TestCheckFindsErrorPaths: Check tells a stub with an error path
// ($RTL_SHIM_SIGNAL, $RTL_JSB_SHIM_SIGNAL) from one without, and holds
// each to whether its library raises its routines' conditions.
func TestCheckFindsErrorPaths(t *testing.T) {
	t.Parallel()

	image, err := Build(tstFiles(t, func(name, text string) string {
		if name != "src/tst_shims.mar" {
			return text
		}

		text = strings.Replace(text, "$RTL_SHIM	TST$ONE,0008", "$RTL_SHIM_SIGNAL	TST$ONE,0008,TST$ERROR", 1)
		text = strings.Replace(text, "$RTL_JSB_SHIM	TST$TWO_R1,0010", "$RTL_JSB_SHIM_SIGNAL	TST$TWO_R1,0010,TST$ERROR", 1)

		return strings.Replace(text, "\t.END", "\t.ENTRY\tTST$ERROR,^M<>\n\tRET\n\t.END", 1)
	}), tstLibrary, "")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	errorText := func(signals bool) string {
		want := tstExpect
		want.Signals = signals

		var text []string
		for _, err := range Check(image, want) {
			text = append(text, err.Error())
		}

		return strings.Join(text, "\n")
	}

	got := errorText(false)
	for _, want := range []string{"TST$ONE (^X8): an error path true, want false", "TST$TWO_R1 (^X10): an error path true, want false"} {
		if !strings.Contains(got, want) {
			t.Errorf("without Signals, Check said %q, want %q", got, want)
		}
	}

	if got := errorText(true); strings.Contains(got, "TST$ONE") || strings.Contains(got, "TST$TWO_R1") ||
		!strings.Contains(got, "TST$SHORT (^X38): an error path false, want true") {
		t.Errorf("with Signals, Check said %q", got)
	}
}

// TestBuildRefusesAMisplacedEntry: a vector entry at another offset than
// its line says is an assembly error, so no image is built.
func TestBuildRefusesAMisplacedEntry(t *testing.T) {
	t.Parallel()

	_, err := Build(tstFiles(t, func(name, text string) string {
		return strings.Replace(text, "$RTL_CALL	TST$NATIVE,0020", "$RTL_CALL	TST$NATIVE,0028", 1)
	}), tstLibrary, "")
	if err == nil || !strings.Contains(err.Error(), "isn't at ^X0028") {
		t.Errorf("Build = %v, want the misplaced entry's error", err)
	}
}
