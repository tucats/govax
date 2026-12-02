package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// Pointers and based variables (9.5; Phase 126's A.2 and A.3).
//
// A POINTER is a longword, an address, NULL() 0. A BASED variable has no
// storage of its own: each reference to it (or to a member or element of
// it) carries a Locator, the pointer its storage is at, either written
// before it, P->X, or the one its declaration names, BASED(P), evaluated
// at each reference. P->Q->X is X at the pointer Q found at P.
//
//	LOCNEED     a based variable with no locator, declared or written
//	NOLOCNEED   a locator written before a variable that isn't based
//	NOTLOCATOR  a locator that isn't a pointer
//
// ADDR(x) is x's address: x a variable that starts on a byte (not a VALUE
// one, nor a bit string inside a byte), any element or member of one, or a
// whole array or structure.

// pointerType is a POINTER's type.
var pointerType = Type{Kind: PointerValue}

// locate gives a reference to a based variable its locator: q, written
// with ->, or else the declaration's; LOCNEED without either, NOLOCNEED
// for q before a variable that isn't based. Any other expression is
// returned as it is.
func (a *analyzer) locate(e Expr, q Expr) Expr {
	var sym *Symbol

	switch r := e.(type) {
	case *Ref:
		sym = r.Sym
	case *Elem:
		sym = r.Sym
	default:
		if q != nil && e.Type().Kind != Invalid {
			a.report("NOLOCNEED", e.Position(), Expression(e))

			return &broken{pos: e.Position()}
		}

		return e
	}

	if sym.Home() != BasedHome {
		if q != nil {
			a.report("NOLOCNEED", e.Position(), sym.Name)

			return &broken{pos: e.Position()}
		}

		// A defined variable's base is analyzed at its first use.
		if sym.Home() == DefinedHome {
			major := sym
			if sym.Member != nil {
				major = sym.Member.Major
			}

			if !a.defineOf(major) {
				return &broken{pos: e.Position()}
			}

			a.usesDefined(major)
		}

		return e
	}

	if q == nil {
		q = a.declaredLocator(sym, e.Position())
		if q == nil {
			return &broken{pos: e.Position()}
		}

		a.usesLocator(q)
	}

	// An offset locates by its area (9.5.5).
	if q.Type().Kind == OffsetValue {
		p, ok := a.relocate(q, pointerType, a.areaOf(q), q.Position())
		if !ok {
			return &broken{pos: e.Position()}
		}

		q = p
	}

	switch r := e.(type) {
	case *Ref:
		r.Locator = q
	case *Elem:
		r.Locator = q
	}

	return e
}

// declaredLocator is the locator a based variable's declaration names
// (its major structure's, for a member), analyzed once in the declaring
// block; nil, reported, if it has none (LOCNEED, at pos, the reference
// that needs one) or it isn't a pointer.
func (a *analyzer) declaredLocator(sym *Symbol, pos source.Pos) Expr {
	major := sym
	if sym.Member != nil {
		major = sym.Member.Major
	}

	if major.locator != nil {
		if major.locator.Type().Kind == Invalid {
			return nil
		}

		return major.locator
	}

	loc := major.Attributes.Locator
	if loc == nil {
		a.report("LOCNEED", pos, sym.Name)

		return nil
	}

	outer := a.block
	a.block = major.Block
	q := a.expr(loc)
	a.block = outer

	if t := q.Type(); t.Kind != Invalid && !t.IsLocator() {
		a.report("NOTLOCATOR", q.Position(), Expression(q))

		q = &broken{pos: q.Position()}
	}

	major.locator = q

	if q.Type().Kind == Invalid {
		return nil
	}

	return q
}

// usesLocator notes, for each variable a declared locator reads, that the
// block using it reaches that variable's block (upLevel): the locator was
// analyzed in the declaring block, the use may be deeper.
func (a *analyzer) usesLocator(q Expr) {
	switch e := q.(type) {
	case *Ref:
		a.upLevel(e.Sym)

		if e.Locator != nil {
			a.usesLocator(e.Locator)
		}
	case *Elem:
		a.upLevel(e.Sym)

		for _, s := range e.Subscripts {
			a.usesLocator(s)
		}

		if e.Locator != nil {
			a.usesLocator(e.Locator)
		}
	}
}

// locateRef analyzes P->X (9.5.5): P a locator, X then found there.
// P->Q->X is X at the pointer Q found at P: qualifier is the pointer that
// locates e's own pointer reference (nil at the outermost).
func (a *analyzer) locateRef(e *ast.Locate, qualifier Expr) Expr {
	p := a.locate(a.refRaw(e.Pointer), qualifier)

	if t := p.Type(); t.Kind == Invalid {
		return p
	} else if !t.IsLocator() {
		a.report("NOTLOCATOR", p.Position(), Expression(p))

		return &broken{pos: p.Position()}
	}

	if inner, ok := e.Target.(*ast.Locate); ok {
		return a.locateRef(inner, p)
	}

	return a.locate(a.refRaw(e.Target), p)
}

// addrBuiltin types ADDR(x) (19.2): x's address, a POINTER; x a variable,
// element, member, or whole aggregate that starts on a byte.
func (a *analyzer) addrBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	r := a.storageRefOf(c, "ADDRARG", true)
	if r.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if !addressable(r) {
		a.report("ADDRARG", r.Position(), c.name)

		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: FnAddr, Args: []Expr{r}, T: pointerType, Pos: c.pos}
}

// addressable reports whether a reference's storage starts on a byte
// (9.5): not a bit string that is a member of a structure or an element of
// a packed array of them, nor an unconnected array.
func addressable(r Expr) bool {
	sym := nodeOf(r)

	switch {
	case unconnected(r):
		return false
	case sym.Type.Kind == Bit && (sym.Member != nil && sym.Member.Offset%8 != 0 || sym.Array != nil && sym.Array.Bits):
		return false
	}

	return true
}

// nullBuiltin types NULL() (19.2): the null pointer, 0.
func (a *analyzer) nullBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 0, 0) {
		return &broken{pos: c.pos}
	}

	return &Const{T: pointerType, Value: big.NewInt(0), Text: "NULL()", Pos: c.pos, Converted: true}
}

// ALLOCATE and FREE (9.5.3, 9.5.4, 9.6; Phase 126's A.4 and A.6). Of a
// CONTROLLED variable, ALLOCATE pushes a new generation and FREE pops the
// newest; neither takes a pointer. Of a BASED one, ALLOCATE X gets
// storage for a based variable's current extents (a CHARACTER(N) BASED's N
// evaluated now) and stores its address in SET's pointer, or else in the
// pointer variable X's declaration names; FREE X, or FREE P->X, gives the
// storage at X's locator back. The heap is PLIGRTL's PLIG$ALLOCATE
// and PLIG$FREE, over LIBRTL's LIB$GET_VM.

// allocateStmt analyzes ALLOCATE: its target a based variable's name
// (NOTBASED for anything else), its SET a pointer variable, or the
// variable's own, which must then be one (ALLOCSET).
func (a *analyzer) allocateStmt(base StmtBase, s *ast.Allocate) Stmt {
	sym := a.allocTarget(s.Target, "ALLOCATE")
	if sym == nil {
		return nil
	}

	stmt := &Allocate{StmtBase: base, Sym: sym, Size: a.sizeOf(sym)}

	if sym.IsStructure() && hasRefer(sym) {
		stmt.Size, stmt.Refers = referSize(sym), a.referInits(sym)
	}

	// A controlled variable's generation goes on its own stack (9.6); an
	// array's computed bounds are evaluated for it now (10.1.1), the names
	// in them reached from here.
	if sym.Home() == ControlledHome {
		if s.Set != nil {
			a.report("CTLSET", s.Set.Position(), sym.Name)

			return nil
		}

		if arr := sym.Array; arr != nil && arr.Dynamic {
			for k := range arr.Lower {
				a.usesLocator(arr.Lower[k])
				a.usesLocator(arr.Upper[k])
			}
		}

		return stmt
	}

	if s.Set != nil {
		stmt.Set = a.target(s.Set)
		if stmt.Set == nil {
			return nil
		}

		if t := stmt.Set.Type(); !t.IsLocator() {
			a.report("NOTLOCATOR", stmt.Set.Position(), Expression(stmt.Set))

			return nil
		}

		if !a.offsetSetArea(stmt) {
			return nil
		}

		return stmt
	}

	if sym.Attributes.Locator == nil {
		a.report("ALLOCSET", s.Target.Position(), sym.Name)

		return nil
	}

	q := a.declaredLocator(sym, s.Target.Position())
	if q == nil {
		return nil
	}

	switch r := q.(type) {
	case *Ref:
		if a.writable(r.Sym, r) {
			stmt.Set = q
		}
	case *Elem:
		if a.writable(r.Sym, r) {
			stmt.Set = q
		}
	default:
		a.report("ALLOCSET", s.Target.Position(), sym.Name)
	}

	if stmt.Set == nil || !a.offsetSetArea(stmt) {
		return nil
	}

	a.usesLocator(q)

	return stmt
}

// offsetSetArea gives an ALLOCATE whose locator is an OFFSET the area the
// offset is relative to: ALLOCATE gets its storage from the heap, and its
// pointer is converted to the offset as an assignment converts it
// (9.5.1.2). An offset of no area is OFFSETAREA.
func (a *analyzer) offsetSetArea(stmt *Allocate) bool {
	if stmt.Set.Type().Kind != OffsetValue {
		return true
	}

	stmt.SetArea = a.areaOf(stmt.Set)
	if stmt.SetArea == nil {
		a.report("OFFSETAREA", stmt.Set.Position(), Expression(stmt.Set))

		return false
	}

	return true
}

// freeStmt analyzes FREE: its target a based variable, its locator the
// one written or declared.
func (a *analyzer) freeStmt(base StmtBase, s *ast.Free) Stmt {
	target := s.Target
	if l, ok := target.(*ast.Locate); ok {
		target = l.Target
	}

	sym := a.allocTarget(target, "FREE")
	if sym == nil {
		return nil
	}

	if sym.Home() == ControlledHome && target == s.Target {
		return &Free{StmtBase: base, Sym: sym}
	}

	r, ok := a.ref(s.Target).(*Ref)
	if !ok || r.Locator == nil {
		return nil
	}

	return &Free{StmtBase: base, Sym: r.Sym, Locator: r.Locator}
}

// allocTarget is ALLOCATE's or FREE's variable: a based variable's own
// name, scalar, array, or major structure (9.5.3).
func (a *analyzer) allocTarget(e ast.Expr, stmt string) *Symbol {
	name, ok := e.(*ast.Name)
	if !ok {
		a.report("NOTBASED", e.Position(), ast.Expression(e))

		return nil
	}

	sym := a.find(name)

	switch {
	case sym == nil:
		a.report("NOTBASED", name.Pos, name.Name)

		return nil
	case sym.broken:
		return nil
	case sym.Class != Variable || sym.Member != nil && sym.Member.Parent != nil ||
		sym.Home() != BasedHome && sym.Home() != ControlledHome:
		a.report("NOTBASED", name.Pos, name.Name)

		return nil
	}

	return sym
}

// sizeOf is a based variable's size in bytes as ALLOCATE gets it: a
// constant, or a CHARACTER(N)'s N computed now. An array whose bounds are
// computed has none here: its elements' size, its bounds evaluated at the
// ALLOCATE, is the code generator's to work out (0).
func (a *analyzer) sizeOf(sym *Symbol) Expr {
	if sym.Array != nil && sym.Array.Dynamic {
		return &Const{T: Binary(MaxBinary), Value: big.NewInt(0), Pos: sym.Pos, Converted: true}
	}

	if sym.Type.Star && sym.Extent != nil {
		a.usesLocator(sym.Extent)

		return sym.Extent
	}

	return &Const{T: Binary(MaxBinary), Value: big.NewInt(int64(sym.Size())), Pos: sym.Pos, Converted: true}
}

// allocationBuiltin types ALLOCATION(x) (19.2): how many generations of
// x, a CONTROLLED variable's name, exist (NOTCTL for anything else).
func (a *analyzer) allocationBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	name, ok := c.args[0].(*ast.Name)
	if !ok {
		a.report("NOTCTL", c.args[0].Position(), ast.Expression(c.args[0]))

		return &broken{pos: c.pos}
	}

	sym := a.find(name)

	switch {
	case sym == nil:
		a.report("NOTCTL", name.Pos, name.Name)

		return &broken{pos: c.pos}
	case sym.broken:
		return &broken{pos: c.pos}
	case sym.Class != Variable || sym.Member != nil && sym.Member.Parent != nil || sym.Home() != ControlledHome:
		a.report("NOTCTL", name.Pos, name.Name)

		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: FnAllocation, Args: []Expr{&Ref{Sym: sym, Pos: name.Pos}}, T: Binary(MaxBinary), Pos: c.pos}
}

// allocateList analyzes an ALLOCATE statement and IBM's further items (a
// govax extension), each as an ALLOCATE of its own; nil if any is wrong.
func (a *analyzer) allocateList(base StmtBase, s *ast.Allocate) Stmt {
	first, ok := a.allocateStmt(base, s).(*Allocate)

	for _, item := range s.Also {
		more, good := a.allocateStmt(StmtBase{Pos: base.Pos}, item).(*Allocate)
		if !good || !ok {
			ok = false

			continue
		}

		first.Also = append(first.Also, more)
	}

	if !ok {
		return nil
	}

	return first
}

// freeList analyzes a FREE statement and IBM's further items, as
// allocateList does.
func (a *analyzer) freeList(base StmtBase, s *ast.Free) Stmt {
	first, ok := a.freeStmt(base, s).(*Free)

	for _, target := range s.Also {
		more, good := a.freeStmt(StmtBase{Pos: base.Pos}, &ast.Free{Target: target}).(*Free)
		if !good || !ok {
			ok = false

			continue
		}

		first.Also = append(first.Also, more)
	}

	if !ok {
		return nil
	}

	return first
}
