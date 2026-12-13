package machine

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"

	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/disasm"
)

// TestSharedImageReference: DBGDIS's CALLS #1,G^LIB$PUT_OUTPUT (line 93)
// goes through a fixup cell at SUB2+0F0. By default it's shown as VMS's
// debugger showed it; with the console as the cell namer, as the source
// wrote it. Both real LINK's image and govax's are checked.
func TestSharedImageReference(t *testing.T) {
	for _, image := range []string{"dbgdis.exe", "gvdbgdis.exe"} {
		c, _ := runStepped(t, dbgImagePath(t, image))

		main := c.FindMainICB()
		if main == nil || main.Debug == nil {
			t.Fatalf("%s: no main image with debug symbols", image)
		}

		var addr uint32

		for _, m := range main.Debug.Modules {
			if m.Name == "DBGDIS" {
				addr, _ = m.AddressOfLine(93)
			}
		}

		if addr == 0 {
			t.Fatalf("%s: no line 93 in DBGDIS", image)
		}

		dec, err := c.decodeInstruction(memByteReader{m: c}, addr)
		if err != nil {
			t.Fatalf("%s: decoding line 93: %v", image, err)
		}

		names := dbgsym.Names{Program: main.Debug}

		cell := dec.Operands[1].Target
		if _, ok := main.Cells[cell]; !ok {
			t.Errorf("%s: %08X isn't among the image's fixup cells %v", image, cell, main.Cells)
		}

		for _, tc := range []struct {
			opts disasm.Options
			want string
		}{
			{disasm.Options{Style: disasm.StyleDebugger, Symbolizer: names}, "CALLS    S^#01,@L^SUB2+0F0"},
			{disasm.Options{Style: disasm.StyleDebugger, Symbolizer: names, Cells: c}, "CALLS    S^#01,G^LIB$PUT_OUTPUT"},
			{disasm.Options{Cells: c}, "CALLS S^#1,G^LIB$PUT_OUTPUT"},
		} {
			if got := dec.Format(tc.opts); got != tc.want {
				t.Errorf("%s: line 93 is %q, want %q", image, got, tc.want)
			}
		}

		// The cell holds LIB$PUT_OUTPUT's entry in LIBRTL.EXE's transfer
		// vector, which the shareable images' symbolizer names by
		// LIBRTL's own global symbol table.
		target, err := c.loadLong(cell)
		if err != nil {
			t.Fatalf("%s: reading the cell: %v", image, err)
		}

		if name, ok := (sharedSymbolizer{m: c, radix: 16}).Symbolize(target); !ok || name != "LIB$PUT_OUTPUT" {
			t.Errorf("%s: the cell holds %08X, named %q (%v), want LIB$PUT_OUTPUT's vector entry", image, target, name, ok)
		}

		// Two names share the entry at ^X958, COB$CVTDP_R9 first in
		// LIBRTL's GST, as in VMS's; the GST names it, not govax's
		// tables (OTS$CVTDP_R9, the shim's name).
		lib := libraryICB(c, "LIBRTL")
		if lib == nil {
			t.Fatalf("%s: LIBRTL isn't loaded", image)
		}

		if name, ok := (sharedSymbolizer{m: c, radix: 16}).Symbolize(lib.Base + 0x958); !ok || name != "COB$CVTDP_R9" {
			t.Errorf("%s: LIBRTL+958 is named %q (%v), want COB$CVTDP_R9", image, name, ok)
		}
	}
}

// libraryICB is the loaded shareable image called name, or nil.
func libraryICB(m *Machine, name string) *ICB {
	for _, icb := range m.debugImages().ICBList {
		if icb.Name == name {
			return icb
		}
	}

	return nil
}

// TestSharedName: an offset in a shareable image is named by the shim
// that stands in for it, else by VMS's image's own symbols.
func TestSharedName(t *testing.T) {
	cases := []struct {
		image  string
		offset uint32
		want   string
	}{
		{"LIBRTL", 0x0478, "LIB$PUT_OUTPUT"},       // a shim
		{"LIBRTL", 0x0A20, "OTS$DIV_PK_LONG"},      // a missing routine's stub
		{"LIBRTL", 0x0308, "LIB$ANALYZE_SDESC_R2"}, // no stub (JSB): vmsdef.ImageSymbols
		{"DECC$SHR", 0x0380, "DECC$PRINTF"},        // a shim for an image vmsdef lacks
		{"LIBRTL", 0x0001, ""},                     // not an entry
		{"NOSUCH", 0x0478, ""},
	}

	for _, tc := range cases {
		got, ok := sharedName(tc.image, tc.offset)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("sharedName(%s, %X) = %q, %v; want %q", tc.image, tc.offset, got, ok, tc.want)
		}
	}
}

// TestSharedSymbolizer: an address in a loaded shareable image (here a
// stand-in ICB, as a real LIBRTL.EXE would be loaded) is named by the
// image's symbol at its offset; the main image's addresses aren't.
func TestSharedSymbolizer(t *testing.T) {
	c := &Machine{}
	c.images().ICBList = []*ICB{
		{Name: "MAIN", Base: 0, End: 0x1FFF, Flags: icbMain},
		{Name: "LIBRTL", Base: 0x10000, End: 0x30FFF},
	}

	s := sharedSymbolizer{m: c}

	if got, ok := s.Symbolize(0x10478); !ok || got != "LIB$PUT_OUTPUT" {
		t.Errorf("Symbolize(10478) = %q, %v; want LIB$PUT_OUTPUT", got, ok)
	}

	if got, ok := s.Symbolize(0x478); ok {
		t.Errorf("Symbolize(478), in the main image, = %q; want nothing", got)
	}

	if got, ok := s.Symbolize(0x40478); ok {
		t.Errorf("Symbolize(40478), outside every image, = %q; want nothing", got)
	}

	// An address no symbol names is the image's name and an offset, as
	// the VMS debugger writes them (SHARE$VMSRTL+28D0, SHARE$MTHRTL).
	// VMSRTL has no universal symbols; an image the shims stand for (no
	// pages) names nothing.
	c.images().ICBList = append(c.images().ICBList,
		&ICB{Name: "VMSRTL", Base: 0x50000, End: 0x53FFF},
		&ICB{Name: "COBRTL"})

	for addr, want := range map[uint32]string{
		0x50000: "SHARE$VMSRTL",
		0x50B90: "SHARE$VMSRTL+0B90",
		0x528D0: "SHARE$VMSRTL+28D0",
	} {
		if got, ok := s.Symbolize(addr); !ok || got != want {
			t.Errorf("Symbolize(%X) = %q, %v; want %s", addr, got, ok, want)
		}
	}

	if got, ok := (sharedSymbolizer{m: c, radix: 10}).Symbolize(0x50B90); !ok || got != "SHARE$VMSRTL+2960" {
		t.Errorf("Symbolize(50B90) in decimal = %q, %v; want SHARE$VMSRTL+2960", got, ok)
	}
}

// TestRTLKeyRoutineFromImage: an unimplemented entry govax's tables lack
// is named in its NOTIMPL message by the library image's own global
// symbol table, DECC$ABORT, not "at DECC$SHR+^X510"; a spare slot no
// table names still gets the image and offset.
func TestRTLKeyRoutineFromImage(t *testing.T) {
	key, ok := corevms.RTLKey("DECC$SHR", 0x510)
	if !ok {
		t.Fatal("no key for DECC$SHR")
	}

	if got := rtlKeyRoutine(key); got != "DECC$ABORT" {
		t.Errorf("DECC$SHR+510 is named %q, want DECC$ABORT", got)
	}

	if got := rtlKeyRoutine(key + 4); !strings.HasPrefix(got, "at ") {
		t.Errorf("DECC$SHR+514, inside an entry, is named %q, want the image and offset", got)
	}
}
