package build

import (
	"io/fs"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
)

// expectFor is what library's image must hold (B.7): every universal
// symbol VMS's image defines, at VMS's offset (vmsdef.ImageSymbols); and
// each of govax's routines and tables in the library (machine's
// ShimTable), a stub for each routine with a shim code, VAX code for
// each without, and each table's bytes.
func expectFor(library string) Expect {
	key, _ := corevms.RTLKey(library, 0)
	want := Expect{Number: key >> 16, Symbols: map[string]uint32{}}

	for _, lib := range rtlimage.Libraries {
		if lib.Name == library {
			want.Signals = lib.Signals
		}
	}

	for name, sym := range vmsdef.ImageSymbols {
		if sym.Image == library {
			want.Symbols[name] = sym.Value
		}
	}

	for _, e := range machine.ShimTable {
		if e.Library != library {
			continue
		}

		entry := Entry{Name: e.Name, Offset: e.Offset, JSB: e.JSB, KeepR0: e.KeepR0, Data: e.Data}
		if e.Code == 0 && e.Data == nil {
			entry.Code = Native
		}

		want.Entries = append(want.Entries, entry)
	}

	return want
}

// TestLibrariesMatchGovax holds each library's committed image to VMS's
// vector and govax's routines (expectFor). A routine moved to VAX code in
// the sources whose Go version is still in govax's tables fails here, as
// does a Go routine added without its stub.
func TestLibrariesMatchGovax(t *testing.T) {
	t.Parallel()

	for _, lib := range rtlimage.Libraries {
		image, err := fs.ReadFile(rtlimage.Files, lib.ImageFile())
		if err != nil {
			t.Errorf("%s: %v", lib.Name, err)

			continue
		}

		for _, err := range Check(image, expectFor(lib.Name)) {
			t.Errorf("%s: %v", lib.Name, err)
		}
	}
}

// TestExpectForKnowsVMS: expectFor finds VMS's symbols and govax's
// routines for a library, so TestLibrariesMatchGovax can't pass by
// checking nothing.
func TestExpectForKnowsVMS(t *testing.T) {
	t.Parallel()

	want := expectFor("LIBRTL")

	if want.Number != 1 {
		t.Errorf("LIBRTL's number = %d, want 1", want.Number)
	}

	if off, ok := want.Symbols["LIB$PUT_OUTPUT"]; !ok || off != 0x0478 {
		t.Errorf("LIB$PUT_OUTPUT at %#x, %v; want VMS's ^X478", off, ok)
	}

	shims, natives := 0, 0

	for _, e := range want.Entries {
		switch {
		case e.Data != nil:
		case e.Code == Native:
			natives++
		default:
			shims++
		}
	}

	if shims < 200 || natives == 0 {
		t.Errorf("LIBRTL: %d stubs and %d native routines, want hundreds and LIB$CALLG", shims, natives)
	}
}

// TestHFSRTLMatchControl: HFSRTL is govax's own library, whose GSMATCH
// minor id rises by one with each entry its vector gains (HFSRTL.OPT),
// from 1 for its first 20 (docs/planning/PHASE-175 - RTL images.md,
// B.6). A routine added to internal/hfsrtl and the sources without the
// minor id raised fails here.
func TestHFSRTLMatchControl(t *testing.T) {
	t.Parallel()

	data, err := fs.ReadFile(rtlimage.Files, "hfsrtl.exe")
	if err != nil {
		t.Fatal(err)
	}

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		t.Fatal(err)
	}

	entries := 0

	for _, e := range machine.ShimTable {
		if e.Library == "HFSRTL" {
			entries++
		}
	}

	major, minor := img.Ident>>24, img.Ident&0xFFFFFF
	if want := uint32(entries - 19); major != 1 || minor != want {
		t.Errorf("HFSRTL's ident is %d,%d; with %d entries it must be 1,%d", major, minor, entries, want)
	}
}
