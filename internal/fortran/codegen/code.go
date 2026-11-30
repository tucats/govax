package codegen

import "github.com/tucats/govax/internal/macgen"

// A routine's code is a macgen.Code (internal/macgen): the instruction list
// the optimizer's instruction passes work on, shared with the PL/I compiler.
// What this file adds is FORTRAN's: what the list says about a routine's
// symbols, by FORTRAN's rules.
//
// Only a routine's body is in its list. Its entry points but the first, and
// the start of each FORMAT's routine, are written after it (writeEntry,
// writeVFE), and the labels they go to are the list's Outside.

// facts fills in what the list says about the routine's symbols, for an
// instruction pass.
func (g *routineGen) facts() {
	c := &g.code
	c.Outside = map[string]bool{}
	c.Displacements = map[string]int{}
	c.Variables = map[string]*macgen.Variable{}

	for _, e := range g.r.Entries {
		if e.First != nil {
			c.Outside[g.blockLabel(e.First)] = true
		}
	}

	for _, v := range g.r.VFEs {
		for _, b := range v.Cases {
			c.Outside[g.blockLabel(b)] = true
		}
	}

	for _, p := range g.r.Params {
		// A dummy argument overlaps nothing that is changed, the standard's
		// rule (PHASE-84's first question).
		c.Variables["@"+g.argumentPlace(p)] = &macgen.Variable{
			Volatile: p.Sym != nil && p.Sym.Volatile,
			Overlap:  macgen.Apart,
		}

		if p.Through == nil {
			c.Displacements[g.names.symbol(p.Name)] = 4 * p.Index
		}
	}

	for _, cell := range g.r.Cells {
		if cell.Register != 0 {
			continue
		}

		if cell.Frame {
			c.Displacements[g.names.symbol(cell.Name)] = cell.Offset - g.frameSize()
		} else {
			// A cell's region is its common block, nil for $LOCAL.
			c.Variables[g.names.symbol(cell.Name)] = &macgen.Variable{
				Volatile: cell.Sym != nil && cell.Sym.Volatile,
				Region:   cell.Common,
				Offset:   cell.Offset,
				Size:     cell.Size,
			}
		}
	}

	// A spill cell in the frame is a displacement too; one in $LOCAL is no
	// variable's.
	for _, cell := range g.spills {
		if cell.Frame {
			c.Displacements[g.names.symbol(cell.Name)] = cell.Offset - g.frameSize()
		}
	}
}
