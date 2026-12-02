package codegen

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/sema"
)

// /DEBUG's table (docs/planning/PHASE-132 - PLI compiler usability.md,
// subtask 9; the format is internal/dbgtable's plitable.go): for each
// routine, an R line saying which block it is and how to reach the block
// around it, then a V line for each variable it declares, saying its type
// and where it is, and M lines for a structure's members. The debugger
// reads it from the MACRO file, which /DEBUG writes for that reason.

// writeTable writes the routine's part of the table. An external
// procedure's part starts with the variables declared outside every
// procedure (11.1.4), which every procedure of the file sees: the reader
// keeps a name's last line, so the routine's own, written after them, hide
// them as its declarations do.
func (g *routineGen) writeTable(w *macgen.Writer, prog *ir.Program) {
	r := g.r
	block := &dbgtable.PLIBlock{Name: r.Name, PLIName: dbgtable.PLIRoutine(r.Name)}

	if r.Parent != nil {
		block.Parent = r.Parent.Name
	}

	if r.Link != nil {
		block.Link, block.HasLink = r.Link.Offset, true
	}

	if r.Pos.Line != nil {
		block.Line = r.Pos.Line.Listing
	}

	w.AddLines(dbgtable.PLIBlockLine(block))

	if r.Parent == nil && r.Block != nil && r.Block.Parent != nil && r.Block.Parent.Kind == sema.FileBlock {
		for _, s := range prog.Statics {
			if s.Sym.Block == r.Block.Parent {
				g.writeVar(w, s.Sym, dbgtable.Place{Kind: dbgtable.Static, Symbol: staticSymbol(g.module, s)})
			}
		}

		g.writeBased(w, r.Block.Parent)
	}

	// A variable's frame slot, then where /OPTIMIZE moved its parameter's
	// address, then a register it is kept in (which the reader takes over
	// the slot, the last line for a name being the one it keeps).
	for _, s := range r.Slots {
		if g.isVariable(s) {
			g.writeVar(w, s.Sym, frameOrThrough(s))
		}
	}

	for _, s := range r.Params {
		g.writeVar(w, s.Sym, dbgtable.Place{Kind: dbgtable.Argument, N: s.Arg})
	}

	for _, s := range r.Registers {
		// An array whose bounds are computed is found by its descriptor,
		// in the frame, wherever its first element's address is kept.
		if !g.isVariable(s) || s.Sym.Array != nil && s.Sym.Array.Dynamic {
			continue
		}

		kind := dbgtable.InRegister
		if s.Indirect {
			kind = dbgtable.ThroughRegister
		}

		g.writeVar(w, s.Sym, dbgtable.Place{Kind: kind, N: s.Register})
	}

	for _, s := range r.Statics {
		g.writeVar(w, s.Sym, dbgtable.Place{Kind: dbgtable.Static, Symbol: staticSymbol(g.module, s)})
	}

	if r.Block != nil {
		g.writeBased(w, r.Block)
	}
}

// writeBased writes the block's names that have no slot: a BASED
// variable, found through its declared pointer when that is a name, and
// one with none (a template, used as P->NODE) placed only by the pointer
// a reference gives; CONTROLLED and DEFINED ones, which the table can't
// place.
func (g *routineGen) writeBased(w *macgen.Writer, b *sema.Block) {
	for _, sym := range b.Symbols {
		if sym.Class != sema.Variable || sym.Attributes == nil || (sym.Member != nil && sym.Member.Parent != nil) {
			continue
		}

		switch sym.Attributes.Storage {
		case sema.BasedStorage:
			if name, ok := sym.Attributes.Locator.(*ast.Name); ok {
				g.writeVar(w, sym, dbgtable.Place{Kind: dbgtable.Based, Symbol: name.Name})
			} else {
				g.writeVar(w, sym, dbgtable.Place{})
			}
		case sema.ControlledStorage, sema.DefinedStorage:
			g.writeVar(w, sym, dbgtable.Place{})
		}
	}
}

// isVariable reports whether a slot is a variable's own, a name the
// program declared, not a temporary.
func (g *routineGen) isVariable(s *ir.Slot) bool {
	return s.Kind == ir.Variable && s.Sym != nil && !strings.HasPrefix(s.Name, "$")
}

// frameOrThrough is a frame slot's place: the variable there, or at the
// address there (a parameter's, a run-time length string's), or described
// by the class A descriptor its block made for it (an array whose bounds
// are computed at its block's entry).
func frameOrThrough(s *ir.Slot) dbgtable.Place {
	if s.Described != nil {
		return dbgtable.Place{Kind: dbgtable.DescribedFrame, N: s.Described.Offset}
	}

	if s.Indirect {
		return dbgtable.Place{Kind: dbgtable.ThroughFrame, N: s.Offset}
	}

	return dbgtable.Place{Kind: dbgtable.Frame, N: s.Offset}
}

// writeVar writes a variable's V line, and a structure's members' M lines.
// The zero Place is a place the table can't give.
func (g *routineGen) writeVar(w *macgen.Writer, sym *sema.Symbol, place dbgtable.Place) {
	v := tableVar(sym)
	v.Routine, v.Name, v.Place, v.Reachable = g.r.Name, sym.Name, place, place.Kind != 0

	// A run-time extent or * bounds the table can't describe yet; an
	// array whose bounds are computed at its block's entry is described
	// by its descriptor.
	described := sym.Array != nil && sym.Array.Dynamic && place.Kind == dbgtable.DescribedFrame
	if a := sym.Attributes; a != nil && (a.RunTimeExtent || a.RunTimeBounds && !described) || sym.Array != nil && sym.Array.Star {
		v.Reachable = false
	}

	// A BASED structure with a REFER'd array in it: the array's bounds
	// are its objects', which the table can't say yet.
	if sym.Member != nil && !described {
		eachName(sym, func(m *sema.Symbol) {
			if m.Array != nil && m.Array.Dynamic {
				v.Reachable = false
			}
		})
	}

	w.AddLines(dbgtable.PLIVarLine(v))

	if sym.Member == nil {
		return
	}

	var members func(s *sema.Symbol)

	members = func(s *sema.Symbol) {
		for _, m := range s.Member.Members {
			mv := tableVar(m)
			mv.Path, mv.Offset = m.QualifiedName(), int(m.Member.Offset)
			w.AddLines(dbgtable.PLIMemberLine(g.r.Name, sym.Name, mv))

			if m.Member.Members != nil {
				members(m)
			}
		}
	}

	members(sym)
}

// eachName calls visit on each name of a structure below sym, at any
// depth.
func eachName(sym *sema.Symbol, visit func(*sema.Symbol)) {
	for _, m := range sym.Member.Members {
		visit(m)

		if m.Member != nil {
			eachName(m, visit)
		}
	}
}

// tableVar is a name's type, element size, bounds, and strides, as the
// table has them.
func tableVar(sym *sema.Symbol) *dbgtable.PLIVar {
	v := &dbgtable.PLIVar{Type: typeCode(sym), Size: elementSize(sym)}

	// A dimension whose bounds are computed at its block's entry is ?:?,
	// its stride 0: the debugger finds both in the array's descriptor.
	if a := sym.Array; a != nil && !a.Star {
		for i, b := range a.Bounds {
			known := a.ConstantDim(i)
			v.Bounds = append(v.Bounds, dbgtable.Bound{Lower: int(b.Lower), Upper: int(b.Upper), Known: known})

			switch {
			case !known:
				v.Strides = append(v.Strides, 0)
			case i < len(a.Strides):
				v.Strides = append(v.Strides, int(a.Strides[i]))
			}
		}
	}

	return v
}

// elementSize is one element's bytes: a structure's (or a member
// structure's) every member's, a string's maximum; 0 for a string of *
// length.
func elementSize(sym *sema.Symbol) int {
	if sym.Type.Star || sym.Type.MaxStar {
		return 0 // a parameter's length is its argument's
	}

	if m := sym.Member; m != nil {
		return int((m.Bits + 7) / 8)
	}

	return sym.Type.Size()
}

// typeCode is a name's type as the table writes it (plitable.go).
func typeCode(sym *sema.Symbol) string {
	t := sym.Type

	switch t.Kind {
	case sema.FixedBinary:
		return fmt.Sprintf("FB%d", t.Size())
	case sema.FixedDecimal:
		return fmt.Sprintf("FD%d,%d", t.Precision, t.Scale)
	case sema.FloatBinary, sema.FloatDecimal:
		return "FL" + t.Format.String()
	case sema.Character:
		switch {
		case t.MaxStar:
			return "CV*"
		case t.Star:
			return "C*"
		case t.Varying:
			return fmt.Sprintf("CV%d", t.Length)
		}

		return fmt.Sprintf("C%d", t.Length)
	case sema.Bit:
		if sym.Array != nil && sym.Array.Bits {
			return fmt.Sprintf("BP%d", t.Length)
		}

		return fmt.Sprintf("B%d", t.Length)
	case sema.Picture:
		return "PIC:" + strings.ReplaceAll(t.Picture, " ", "")
	case sema.PointerValue:
		return "P"
	case sema.OffsetValue:
		return "O"
	case sema.AreaValue:
		return fmt.Sprintf("A%d", t.Length)
	case sema.LabelValue:
		return "L"
	case sema.EntryValue:
		return "E"
	case sema.FileValue:
		return "F"
	case sema.Structure:
		return "S"
	}

	return "?"
}
