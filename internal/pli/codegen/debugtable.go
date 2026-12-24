package codegen

import (
	"fmt"
	"strconv"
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
// procedure's block is inside the file's (writeFileTable), whose
// declarations every procedure of the file sees, its own hiding them.
func (g *routineGen) writeTable(w *macgen.Writer, prog *ir.Program) {
	r := g.r
	block := &dbgtable.PLIBlock{Name: r.Name, PLIName: dbgtable.PLIRoutine(r.Name)}
	g.debug = prog.Debug

	switch {
	case r.Parent != nil:
		block.Parent = r.Parent.Name
	case fileBlock(r) != nil:
		block.Parent = dbgtable.PLIFileBlock
	}

	if r.Link != nil {
		block.Link, block.HasLink = r.Link.Offset, true
	}

	if r.Pos.Line != nil {
		block.Line = r.Pos.Line.Listing
	}

	w.AddLines(dbgtable.PLIBlockLine(block))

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
		// in the frame or the argument list, wherever its first
		// element's address is kept.
		if !g.isVariable(s) || s.Sym.Array != nil && (s.Sym.Array.Dynamic || s.Sym.Array.Star) {
			continue
		}

		// A register that holds the variable in only some places isn't
		// where the debugger should look for it.
		if s.Partial {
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

// fileBlock is the block of declarations outside every procedure that
// external procedure r is in, when it declares a variable; nil for an
// internal routine or a file with none, whose table has no file block.
func fileBlock(r *ir.Routine) *sema.Block {
	if r.Parent != nil || r.Block == nil || r.Block.Parent == nil || r.Block.Parent.Kind != sema.FileBlock {
		return nil
	}

	for _, sym := range r.Block.Parent.Symbols {
		if sym.Class == sema.Variable {
			return r.Block.Parent
		}
	}

	return nil
}

// writeFileTable writes the file's block of the table, once, before the
// routines': the variables declared outside every procedure (11.1.4),
// written as g's routine's are, under dbgtable.PLIFileBlock. g is any
// external procedure's generator; it writes nothing if there is none.
func (g *routineGen) writeFileTable(w *macgen.Writer, prog *ir.Program) {
	file := fileBlock(g.r)
	if file == nil {
		return
	}

	g.debug = prog.Debug
	g.tableRoutine = dbgtable.PLIFileBlock

	defer func() { g.tableRoutine = "" }()

	w.AddLines(dbgtable.PLIBlockLine(&dbgtable.PLIBlock{Name: dbgtable.PLIFileBlock, PLIName: dbgtable.PLIFileBlock}))

	for _, s := range prog.Statics {
		if s.Sym.Block == file {
			g.writeVar(w, s.Sym, dbgtable.Place{Kind: dbgtable.Static, Symbol: staticSymbol(g.module, s)})
		}
	}

	g.writeBased(w, file)
}

// tableName is the routine the table's V and M lines being written are
// the block of: g's, or while writeFileTable runs, the file's.
func (g *routineGen) tableName() string {
	if g.tableRoutine != "" {
		return g.tableRoutine
	}

	return g.r.Name
}

// writeBased writes the block's names that have no slot: a BASED
// variable, found through its declared pointer when that is a name, and
// one with none (a template, used as P->NODE) placed only by the pointer
// a reference gives; a DEFINED one by its base. (A CONTROLLED one's
// anchor is a STATIC longword, written with the statics.)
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
		case sema.DefinedStorage:
			g.writeVar(w, sym, g.definedPlace(sym))
		}
	}
}

// definedPlace is a DEFINED variable's place (9.7): its base reference,
// written as the debugger reads a name (BASE, S.X, A(2,3)), and how many
// bits on from the base's start its POSITION puts it; for an array whose
// bounds are computed, the descriptor its block's entry made. The zero
// Place for a base the table can't write: one through a pointer, one
// whose subscripts or POSITION are computed (an iSUB's among them), or
// a member of an array of structures, whose elements aren't next to
// each other.
func (g *routineGen) definedPlace(sym *sema.Symbol) dbgtable.Place {
	base, ok := baseText(sym.Defined)
	if !ok {
		return dbgtable.Place{}
	}

	place := dbgtable.Place{Kind: dbgtable.Defined, Symbol: base}

	if sym.Position != nil {
		pos, ok := constantInt(sym.Position)
		if !ok {
			return dbgtable.Place{}
		}

		place.N = int(pos - 1)
		if !bitsOnly(sym) {
			place.N *= 8
		}
	}

	if sym.Array != nil && sym.Array.Dynamic {
		d := g.debug[sym]
		if d == nil || d.Descriptor == nil {
			return dbgtable.Place{}
		}

		place.Desc, place.HasDesc = d.Descriptor.Offset, true
	}

	return place
}

// baseText is a DEFINED variable's base reference as the debugger reads
// a name, if the table can write it.
func baseText(e sema.Expr) (string, bool) {
	switch e := e.(type) {
	case *sema.Ref:
		if e.Locator != nil || inArrayOfStructures(e.Sym) {
			return "", false
		}

		return e.Sym.QualifiedName(), true
	case *sema.Elem:
		if e.Locator != nil {
			return "", false
		}

		subs := make([]string, len(e.Subscripts))

		for i, sub := range e.Subscripts {
			n, ok := constantInt(sub)
			if !ok {
				return "", false
			}

			subs[i] = strconv.FormatInt(n, 10)
		}

		return e.Sym.QualifiedName() + "(" + strings.Join(subs, ",") + ")", true
	}

	return "", false
}

// inArrayOfStructures reports whether a name is a member of a structure
// that has dimensions, its own or a containing one's.
func inArrayOfStructures(sym *sema.Symbol) bool {
	for m := sym; m.Member != nil && m.Member.Parent != nil; m = m.Member.Parent {
		if m.Member.Parent.Array != nil {
			return true
		}
	}

	return false
}

// constantInt is an integer constant's value, through any conversion.
func constantInt(e sema.Expr) (int64, bool) {
	for {
		c, ok := e.(*sema.Convert)
		if !ok {
			break
		}

		e = c.Operand
	}

	c, ok := e.(*sema.Const)
	if !ok || c.Value == nil || c.T.Scale != 0 || !c.Value.IsInt64() {
		return 0, false
	}

	return c.Value.Int64(), true
}

// bitsOnly reports whether a name is an unaligned bit string, or a
// structure of nothing else, so that a POSITION in it counts bits.
func bitsOnly(sym *sema.Symbol) bool {
	if !sym.IsStructure() {
		return sym.Type.Kind == sema.Bit
	}

	for _, m := range sym.Member.Members {
		if !bitsOnly(m) {
			return false
		}
	}

	return true
}

// cellPlace is a longword slot's place while the routine runs: its
// register cell's, if /OPTIMIZE gave it one, otherwise its frame
// slot's; through, the place of what the address in it points to.
func cellPlace(s *ir.Slot, through bool) dbgtable.Place {
	if s.Cell != nil {
		if through {
			return dbgtable.Place{Kind: dbgtable.ThroughRegister, N: s.Cell.Register}
		}

		return dbgtable.Place{Kind: dbgtable.InRegister, N: s.Cell.Register}
	}

	if through {
		return dbgtable.Place{Kind: dbgtable.ThroughFrame, N: s.Offset}
	}

	return dbgtable.Place{Kind: dbgtable.Frame, N: s.Offset}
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
	switch {
	case sym.Home() == sema.ControlledHome && place.Kind == dbgtable.Static:
		// Its STATIC longword is the anchor of its generations.
		place.Kind = dbgtable.Controlled
	case sym.Array != nil && sym.Array.Star:
		// Its descriptor, in the argument list.
		place = dbgtable.Place{}
		if d := g.debug[sym]; d != nil && d.Arg > 0 {
			place = dbgtable.Place{Kind: dbgtable.DescribedArgument, N: d.Arg}
		}
	}

	v := tableVar(sym)
	v.Routine, v.Name, v.Place, v.Reachable = g.tableName(), sym.Name, place, place.Kind != 0

	if !reachable(sym, place) {
		v.Reachable = false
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

			if sym.Member.Sized {
				g.sizedBase(m, mv)
			}

			w.AddLines(dbgtable.PLIMemberLine(g.tableName(), sym.Name, mv))

			if m.Member.Members != nil {
				members(m)
			}
		}
	}

	members(sym)
}

// reachable reports whether the debugger can find a name at the place
// the table gives it, when its extents are found as the program runs:
// an array whose bounds are computed, or * bounds, by a descriptor
// (in the frame, the argument list, a CONTROLLED generation, or for a
// DEFINED one its block's); a string of a computed length through the
// frame's longwords of its address and length, or a CONTROLLED
// generation's header; a structure whose members' sizes are found at
// its block's entry through its address in the frame, its members by
// their bases (sizedBase).
func reachable(sym *sema.Symbol, place dbgtable.Place) bool {
	if place.Kind == 0 {
		return false
	}

	a := sym.Attributes
	if a == nil {
		return true
	}

	if sym.Member != nil && sym.Member.Sized {
		return place.Kind == dbgtable.ThroughFrame || place.Kind == dbgtable.ThroughRegister
	}

	array := sym.Array != nil && (sym.Array.Dynamic || sym.Array.Star)
	if array {
		switch place.Kind {
		case dbgtable.DescribedFrame, dbgtable.DescribedArgument, dbgtable.Controlled:
		case dbgtable.Defined:
			if !place.HasDesc {
				return false
			}
		default:
			return false
		}
	}

	if a.RunTimeExtent && !array {
		// A scalar string: its address and length in the frame, or its
		// generation's.
		return place.Kind == dbgtable.ThroughFrame || place.Kind == dbgtable.Controlled
	}

	// A BASED structure with a REFER'd array in it: the array's bounds
	// are its objects', which the table can't say yet.
	if sym.Member != nil && !array {
		ok := true

		eachName(sym, func(m *sema.Symbol) {
			if m.Array != nil && m.Array.Dynamic {
				ok = false
			}
		})

		return ok
	}

	return true
}

// sizedBase sets the base an M line counts a member of a structure whose
// members' sizes are found at its block's entry from (lowersized.go): a
// sized array's descriptor, a sized string's address and length, or for
// a name after a sized member, the address past that member's storage,
// its constant offset counted from there.
func (g *routineGen) sizedBase(m *sema.Symbol, mv *dbgtable.PLIVar) {
	if m.IsStructure() {
		return
	}

	slots := func(s *sema.Symbol) *ir.DebugSlots {
		if d := g.debug[s]; d != nil {
			return d
		}

		return &ir.DebugSlots{}
	}

	switch {
	case m.IsSized() && m.Array != nil:
		if d := slots(m); d.Descriptor != nil {
			mv.Base, mv.HasBase, mv.Offset = dbgtable.Place{Kind: dbgtable.DescribedFrame, N: d.Descriptor.Offset}, true, 0
		}
	case m.IsSized():
		if d := slots(m); d.Place != nil {
			mv.Base, mv.HasBase, mv.Offset = dbgtable.Place{Kind: dbgtable.ThroughFrame, N: d.Place.Offset}, true, 0
		}
	case m.Member.After != nil:
		if d := slots(m.Member.After); d.Past != nil {
			mv.Base, mv.HasBase = cellPlace(d.Past, true), true
		}
	}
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

	// A dimension whose bounds are computed at its block's entry, or are
	// a parameter's *, is ?:?, its stride 0: the debugger finds both in
	// the array's descriptor.
	if a := sym.Array; a != nil {
		for i, b := range a.Bounds {
			known := !a.Star && a.ConstantDim(i)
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

// arithmeticCode is a real arithmetic type as the table writes it: FB and
// its bytes, FD and its precision and scale, FL and its format.
func arithmeticCode(t sema.Type) string {
	switch t.Kind {
	case sema.FixedBinary:
		return fmt.Sprintf("FB%d", t.Size())
	case sema.FixedDecimal:
		return fmt.Sprintf("FD%d,%d", t.Precision, t.Scale)
	}

	return "FL" + t.Format.String()
}

// typeCode is a name's type as the table writes it (plitable.go).
func typeCode(sym *sema.Symbol) string {
	t := sym.Type

	switch t.Kind {
	case sema.FixedBinary, sema.FixedDecimal, sema.FloatBinary, sema.FloatDecimal:
		return arithmeticCode(t)
	case sema.Complex:
		// Its part's code after an X: XFLG, XFD7,2, XFB2.
		return "X" + arithmeticCode(t.Real())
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
