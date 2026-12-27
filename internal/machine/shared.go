package machine

import (
	"sort"
	"sync"

	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/vmsdef"
)

// Naming references to shareable images (docs/planning/PHASE-41 - symbolic
// disassembly.md, subtask 10).
//
// A program reaches a shareable image's routine through a G^ reference:
// MACRO writes CALLS #1,G^LIB$PUT_OUTPUT, and LINK, finding the routine in
// LIBRTL.EXE, turns the operand into @L^cell, a longword in the image's
// fixup section that holds the routine's offset in LIBRTL's transfer
// vector. The image activator (imageFixup) overwrites the offset with the
// routine's address: LIBRTL's load base plus the offset when a real
// LIBRTL.EXE is loaded, or else the SHIM$LIBRTL_<offset> stub govax
// stands in with (shim.go).
//
// The VMS debugger names the operand by the cell's own address
// (CALLS S^#01,@L^SUB2+0F0, the GST's nearest global), not the routine,
// even with LIBRTL's symbols on hand. So the disassembler does the same
// by default, and naming the routine (G^LIB$PUT_OUTPUT) is an option, as
// naming constants is (Decision 5): the console is a disasm.CellNamer.

// fixupCell is what a G^ fixup cell asked for: a shareable image, by the
// name the image's dependency list gives it, and an offset there.
type fixupCell struct {
	Image  string
	Offset uint32
}

// addCell records that the longword at addr is a G^ fixup cell for
// offset in the shareable image named image.
func (icb *ICB) addCell(addr uint32, image string, offset uint32) {
	if icb.Cells == nil {
		icb.Cells = map[uint32]fixupCell{}
	}

	icb.Cells[addr] = fixupCell{Image: image, Offset: offset}
}

// Cell implements disasm.CellNamer: if addr is a loaded image's G^ fixup
// cell, it returns the name of the routine (or data) the cell's reference
// asked for, LIB$PUT_OUTPUT. The name comes from the reference itself, not
// from what the cell now holds, so it's the same whether a real shareable
// image or a shim answers the call.
func (m *Machine) Cell(addr uint32) (string, bool) {
	images := m.debugImages()

	for _, icb := range images.ICBList {
		cell, ok := icb.Cells[addr]
		if !ok {
			continue
		}

		for _, lib := range images.ICBList {
			if lib.Name == cell.Image {
				if name, ok := m.globalNameAt(lib, cell.Offset); ok {
					return name, true
				}
			}
		}

		return sharedName(cell.Image, cell.Offset)
	}

	return "", false
}

// globalNameAt names offset in icb, a loaded run-time library, from the
// library's own global symbol table: the first symbol there (in the
// table's order) whose address it is, a routine's entry before any
// other. Where two names share an entry (COB$CVTDP_R9 and OTS$CVTDP_R9),
// the table's first is the one shown. Unconfirmed: which of two such
// names VMS's debugger shows. false for an image with no global symbol
// table of its own (the shims' stand-ins, a user's /DEBUG image), and
// for an offset it names nothing at.
func (m *Machine) globalNameAt(icb *ICB, offset uint32) (string, bool) {
	g := m.libraryGlobals(icb)
	if g == nil || g.Globals == nil {
		return "", false
	}

	addr := icb.Base + offset
	other := ""

	for _, name := range g.GlobalOrder {
		s, ok := g.Globals.Get(name)

		// A constant (a LIB$_ condition value) isn't an address in the
		// image, whatever its value.
		if !ok || s.Value != addr || addr < imageLow(icb) || addr > icb.End {
			continue
		}

		if s.IsEntry() {
			return s.Name, true
		}

		if other == "" {
			other = s.Name
		}
	}

	return other, other != ""
}

// sharedSymbolizer is a disasm.Symbolizer for addresses in the shareable
// images a program loaded: an address that is one of an image's universal
// symbols (a transfer-vector entry, say) is named by it, and any other
// address in the image by the image, SHARE$name+offset, as the VMS
// debugger names an image it has no symbols for (SHARE$VMSRTL+28D0,
// SHARE$MTHRTL, in testdata/legacy72/vax/dun72b.dlg). It doesn't name
// shim stubs, which the console's own symbol table already does
// (ensureShims), or anything in the main image. radix is the offsets'.
type sharedSymbolizer struct {
	m     *Machine
	radix int
}

// Symbolize returns the universal symbol at addr in a loaded shareable
// image, if there is one, else the image's name and addr's offset in it.
func (s sharedSymbolizer) Symbolize(addr uint32) (string, bool) {
	main := s.m.debugImages().FindMainICB()

	for _, icb := range s.m.debugImages().ICBList {
		if icb == main || addr < icb.Base || addr > icb.End {
			continue
		}

		if name, ok := s.m.globalNameAt(icb, addr-icb.Base); ok {
			return name, true
		}

		if name, ok := sharedName(icb.Name, addr-icb.Base); ok {
			return name, true
		}

		// An image the shims stand for has no pages of its own to name.
		if icb.End <= icb.Base {
			continue
		}

		return "SHARE$" + icb.Name + dbgsym.Offset(addr-icb.Base, s.radix), true
	}

	return "", false
}

// sharedName names offset in the shareable image called image when the
// image's own global symbol table isn't at hand (globalNameAt): the
// routine a shim stands in for there (shimTable), else the universal
// symbol VMS's image defines at that offset (vmsdef.ImageSymbols, as LINK
// read them from the image).
func sharedName(image string, offset uint32) (string, bool) {
	for _, e := range ShimTable {
		if e.Library == image && e.Offset == offset {
			return e.Name, true
		}
	}

	name, ok := imageSymbolNames()[fixupCell{Image: image, Offset: offset}]

	return name, ok
}

var (
	imageSymbolsOnce   sync.Once
	imageSymbolsByAddr map[fixupCell]string
)

// imageSymbolNames is vmsdef.ImageSymbols turned around: each shareable
// image's symbols by offset. Where two names share an offset, the first in
// alphabetical order wins, so the answer doesn't depend on map order.
// Built on first use.
func imageSymbolNames() map[fixupCell]string {
	imageSymbolsOnce.Do(func() {
		names := make([]string, 0, len(vmsdef.ImageSymbols))
		for name := range vmsdef.ImageSymbols {
			names = append(names, name)
		}

		sort.Strings(names)

		imageSymbolsByAddr = make(map[fixupCell]string, len(names))

		for _, name := range names {
			sym := vmsdef.ImageSymbols[name]
			if sym.Image == "" {
				continue // an absolute value, such as a LIB$_ condition
			}

			key := fixupCell{Image: sym.Image, Offset: sym.Value}
			if _, taken := imageSymbolsByAddr[key]; !taken {
				imageSymbolsByAddr[key] = name
			}
		}
	})

	return imageSymbolsByAddr
}
