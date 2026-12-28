package dbgsym

import (
	"bytes"
	"fmt"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/symtab"
	"github.com/tucats/govax/internal/vmsimage"
)

// The global symbol table (GST) an image linked /DEBUG carries is an
// object module named for the image (docs/planning/PHASE-29 - MACRO 32
// listings.md, "What real LINK/DEBUG writes"): a main header, the linker's
// name, a GSD record defining one absolute psect, GSD records of the image's
// global symbols, each with its final value, and an end of module record. It
// holds every global the link defined but those in shareable images:
// the modules' own, and the system services and other symbols the
// libraries supplied (SYS$OPEN). It's the debugger's fallback where no
// module's DST names an address (docs/DEBUG-RECORDS.md 1.3): the probe's
// sessions show globals naming addresses no data record covers
// (L^GLIMIT+24D, @#SYS$OPEN).
//
// Its records are in the variable-length layout of a record file, from
// the GST's first block (IHS$L_GSTVBN) on; the IHS gives their count.
// They run to the end of the file, which real LINK ends mid-block.
// Only the counted records are read (gstRecords), so what a file has
// after them doesn't matter: govax's LINK pads the table to a block, and
// a copy that treated the image as text adds a line terminator.

// readGST reads the image's global symbol table into p.Globals, adding
// base to each value.
//
// Unconfirmed: whether the debugger relocates a shareable image's
// globals by where it's loaded. A GST records no relocatability (its
// symbols are all absolute), so a constant (GLIMIT) and an address
// (GLOBDATA) look alike; every value is relocated here, which changes
// nothing for a main image (base 0), the only kind the fixtures have.
func (p *Program) readGST(img *vmsimage.Image, data []byte, base uint32) error {
	records, err := gstRecords(img, data)
	if err != nil {
		return err
	}

	mod, err := obj.Decode(records)
	if err != nil {
		return fmt.Errorf("global symbol table: %w", err)
	}

	p.Globals = symtab.New()

	for _, r := range mod.Records {
		gsd, ok := r.(*obj.GSD)
		if !ok {
			continue
		}

		for _, sub := range gsd.Subrecords {
			s, ok := sub.(*obj.Symbol)
			if !ok || !s.Defined() {
				continue // the psect, or (in no GST seen) a reference
			}

			flags := symtab.Global
			if isEntry(s.Type) {
				flags |= symtab.Entry
			}

			p.Globals.Set(symtab.Symbol{Name: s.Name, Value: s.Value + base, Flags: flags})
			p.GlobalOrder = append(p.GlobalOrder, s.Name)
		}
	}

	return nil
}

// gstRecords returns the records of the image's global symbol table: as
// many as the image header counts, from the table's first block. What
// the file holds after them isn't read. The table's block and the count
// are the header's, which a damaged image can make anything, so a table
// that isn't in the file, or that ends before its last record, is an
// error and never a read past the data.
func gstRecords(img *vmsimage.Image, data []byte) ([][]byte, error) {
	if img.GSTVBN == 0 {
		return nil, fmt.Errorf("the image has no global symbol table")
	}

	start := uint64(img.GSTVBN-1) * vmsimage.BlockSize
	if start >= uint64(len(data)) {
		return nil, fmt.Errorf("the global symbol table (VBN %d) isn't in the file", img.GSTVBN)
	}

	count := int(img.GSTRecordCount())

	records, err := obj.ReadCountedRecords(bytes.NewReader(data[start:]), count)
	if err != nil {
		return nil, fmt.Errorf("global symbol table: %w", err)
	}

	if len(records) < count {
		return nil, fmt.Errorf("global symbol table: %d records, not %d", len(records), count)
	}

	return records, nil
}

// isEntry reports whether a GSD subrecord type defines an entry point
// (a CALLS/CALLG routine, with its register-save mask) or a procedure.
func isEntry(t obj.GSDType) bool {
	switch t {
	case obj.GSDEntry, obj.GSDEntryW, obj.GSDEntryV, obj.GSDEntryM,
		obj.GSDProcedure, obj.GSDProcedureW, obj.GSDProcedureV, obj.GSDProcedureM:
		return true
	}

	return false
}

// ReadGlobals returns a Program holding only the global symbol table of
// a shareable image with no debug symbols of its own (a run-time library
// such as LIBRTL.EXE), its symbols placed for the image loaded at base.
// Such an image's GST, unlike a /DEBUG image's, says which symbols are
// relocatable (GSY$M_REL): those are addresses in the image, base added;
// the rest (LIBRTL's LIB$_ condition values) are constants, kept as they
// are. It is what the debugger knows of the image once SET IMAGE makes
// it the current one: its routines and data by name, and nothing of
// modules or lines (testdata/rtl175's D01 and D02).
func ReadGlobals(data []byte, base uint32) (*Program, error) {
	img, err := vmsimage.ReadImage(data)
	if err != nil {
		return nil, err
	}

	if img.GSTVBN == 0 {
		return nil, fmt.Errorf("the image has no global symbol table")
	}

	p := &Program{}
	if err := p.readGST(img, data, 0); err != nil {
		return nil, err
	}

	mod, err := gstModule(img, data)
	if err != nil {
		return nil, err
	}

	for _, s := range mod {
		if s.Flags&obj.SymREL == 0 {
			continue
		}

		g, ok := p.Globals.Get(s.Name)
		if !ok {
			continue
		}

		moved := *g
		moved.Value += base
		p.Globals.Set(moved)
	}

	return p, nil
}

// gstModule is the image's global symbol table's defined symbols, as
// its GSD records give them.
func gstModule(img *vmsimage.Image, data []byte) ([]*obj.Symbol, error) {
	records, err := gstRecords(img, data)
	if err != nil {
		return nil, err
	}

	mod, err := obj.Decode(records)
	if err != nil {
		return nil, err
	}

	var syms []*obj.Symbol

	for _, r := range mod.Records {
		gsd, ok := r.(*obj.GSD)
		if !ok {
			continue
		}

		for _, sub := range gsd.Subrecords {
			if s, ok := sub.(*obj.Symbol); ok && s.Defined() {
				syms = append(syms, s)
			}
		}
	}

	return syms, nil
}
