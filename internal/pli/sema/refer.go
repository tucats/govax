package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
)

// REFER (10.2.2.2; Phase 126's A.9). In a BASED structure, a member's
// extent written `e REFER(I)` is e when the structure is allocated, stored
// then in I, an earlier member, and I's value at every reference after: a
// self-defining structure. govax compiles it for a CHARACTER string or an
// AREA, a scalar member of a major structure that is no array and no
// union; its object a FIXED BINARY scalar member before it. Such a
// member's size is known only when the program runs, so it is laid out
// with none (sizeNode), and every member after it carries it in
// ReferAfter: its place is its constant offset plus the sizes the
// REFER'd members before it have now, read from their objects. A REFER'd
// array is NOTIMPL, as is the structure used whole (assigned, put).

// Refer is a REFER'd member's REFER: its object, the earlier member that
// holds its length, and its element, the expression ALLOCATE stores
// there.
type Refer struct {
	Object  *Symbol
	Element ast.Expr
}

// isRefer reports whether an extent is written with REFER.
func isRefer(e ast.Expr) bool {
	_, ok := e.(*ast.Refer)

	return ok
}

// referLayout checks a BASED structure's REFER'd members and gives each
// member after one its ReferAfter. It reports whether the structure may
// be used.
func (a *analyzer) referLayout(major *Symbol) bool {
	var refers []*Symbol

	ok := true

	eachNode(major, func(m *Symbol) {
		if !ok {
			return
		}

		if len(refers) > 0 {
			m.ReferAfter = append([]*Symbol(nil), refers...)
		}

		if m.Refer == nil {
			return
		}

		switch {
		case major.Array != nil || hasUnion(major):
			a.notImpl(m.Pos, "REFER in an array of structures or a union")

			ok = false

			return
		case m.Array != nil:
			a.notImpl(m.Pos, "a REFER'd array")

			ok = false

			return
		}

		obj := a.referObject(major, m)
		if obj == nil {
			ok = false

			return
		}

		m.Refer.Object = obj
		refers = append(refers, m)
	})

	return ok
}

// referObject is the member REFER names for m: a FIXED BINARY scalar
// member of the same structure declared before m (REFERUSE otherwise).
func (a *analyzer) referObject(major, m *Symbol) *Symbol {
	r := m.Attributes.Extent.(*ast.Refer)

	name, isName := r.Object.(*ast.Name)
	if !isName {
		a.report("REFERUSE", r.Object.Position(), m.QualifiedName())

		return nil
	}

	var found *Symbol

	before := true

	eachNode(major, func(s *Symbol) {
		switch {
		case s == m:
			before = false
		case before && s.Name == name.Name && !s.IsStructure():
			found = s
		}
	})

	if found == nil || found.Array != nil || found.Type.Kind != FixedBinary || found.Refer != nil {
		a.report("REFERUSE", name.Pos, m.QualifiedName())

		return nil
	}

	return found
}

// eachNode calls visit on each name of a structure below the major, in
// the order declared, a structure before its members.
func eachNode(sym *Symbol, visit func(*Symbol)) {
	for _, m := range sym.Member.Members {
		visit(m)

		if m.IsStructure() {
			eachNode(m, visit)
		}
	}
}

// hasUnion reports whether a structure or one in it is a UNION.
func hasUnion(sym *Symbol) bool {
	if !sym.IsStructure() {
		return false
	}

	if sym.Member.Union {
		return true
	}

	for _, m := range sym.Member.Members {
		if hasUnion(m) {
			return true
		}
	}

	return false
}

// referInits are ALLOCATE's REFER elements for a based structure: each
// REFER'd member's element, a FIXED BINARY(31) value computed now.
func (a *analyzer) referInits(major *Symbol) []ReferInit {
	var inits []ReferInit

	eachNode(major, func(m *Symbol) {
		if m.Refer == nil || m.Refer.Object == nil {
			return
		}

		v := a.toBinary(a.integer(a.expr(m.Refer.Element)))
		inits = append(inits, ReferInit{Member: m, Value: v})
	})

	return inits
}

// ReferInit is one REFER'd member's element at ALLOCATE: Value, stored in
// Member's object.
type ReferInit struct {
	Member *Symbol
	Value  Expr
}

// referSize is a REFER structure's size with no REFER'd member counted: its
// constant part.
func referSize(major *Symbol) Expr {
	return &Const{T: Binary(MaxBinary), Value: big.NewInt(int64(major.Size())), Pos: major.Pos, Converted: true}
}
