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
// REFER'd members before it have now, read from their objects. A member
// array may have REFER'd upper bounds too (Phase 133), an array of
// scalars or of structures; the structure used whole (assigned, put) is
// NOTIMPL.

// Refer is a REFER'd member's REFER: its object, the earlier member that
// holds its length, and its element, the expression ALLOCATE stores
// there.
type Refer struct {
	Object  *Symbol
	Element ast.Expr
}

// referFree reports whether a BASED major structure's, or a BASED array's,
// bounds are free of REFER, which only a member's may use: REFERUSE
// otherwise.
func (a *analyzer) referFree(sym *Symbol, set *Attributes) bool {
	for _, b := range set.Bounds {
		for _, e := range []ast.Expr{b.LowerExpr, b.UpperExpr} {
			if r, ok := e.(*ast.Refer); ok {
				a.report("REFERUSE", r.Value.Position(), sym.QualifiedName())

				return false
			}
		}
	}

	return true
}

// referBounds reports whether a BASED structure's member array's bounds
// that aren't constants are each an upper bound with REFER (10.2.2.2's
// "e REFER(object)"), as a REFER'd array must have them: its size is then
// its objects' values at each reference. A lower bound that isn't a
// constant, or an upper bound that is an expression without REFER, is
// NOTIMPL.
func (a *analyzer) referBounds(sym *Symbol, set *Attributes) bool {
	for _, b := range set.Bounds {
		switch {
		case b.LowerExpr != nil:
			a.notImpl(b.LowerExpr.Position(), "a lower bound that isn't a constant in a member of a BASED structure")

			return false
		case b.UpperExpr != nil && !isRefer(b.UpperExpr):
			a.notImpl(b.UpperExpr.Position(), "a bound without REFER that isn't a constant in a member of a BASED structure")

			return false
		}
	}

	return true
}

// isRefer reports whether an extent is written with REFER.
func isRefer(e ast.Expr) bool {
	_, ok := e.(*ast.Refer)

	return ok
}

// referLayout checks a BASED structure's REFER'd members and gives each
// member after one its ReferAfter. It reports whether the structure may
// be used.
//
// A REFER'd array (referArray), a member whose upper bounds are REFER'd,
// takes its elements' count times its element's size: each upper bound
// its object's value. The names inside it are in its elements, so they
// come after only the REFER'd members before the array: their places are
// in its first element, which starts where the array does.
func (a *analyzer) referLayout(major *Symbol) bool {
	var refers []*Symbol

	ok := true

	eachNode(major, func(m *Symbol) {
		if !ok {
			return
		}

		if owner := referOwner(m); owner != nil {
			m.ReferAfter = owner.ReferAfter

			switch {
			case m.Refer != nil:
				a.notImpl(m.Pos, "a REFER'd string in a REFER'd array")

				ok = false
			case m.Attributes.word(fieldInitial) != nil:
				a.notImpl(m.Attributes.word(fieldInitial).Pos, "INITIAL in a REFER'd array")

				ok = false
			}

			return
		}

		if len(refers) > 0 {
			m.ReferAfter = append([]*Symbol(nil), refers...)
		}

		if m.Refer == nil && !m.referArray {
			return
		}

		switch {
		case major.Array != nil || hasUnion(major):
			a.notImpl(m.Pos, "REFER in an array of structures or a union")

			ok = false

			return
		case m.Refer != nil && m.Array != nil:
			a.notImpl(m.Pos, "an array of REFER'd strings")

			ok = false

			return
		case m.referArray:
			if !a.referArrayObjects(major, m) {
				ok = false

				return
			}
		default:
			obj := a.referObject(major, m, m.Attributes.Extent.(*ast.Refer))
			if obj == nil {
				ok = false

				return
			}

			m.Refer.Object = obj
		}

		refers = append(refers, m)
	})

	return ok
}

// referOwner is the REFER'd array a name is inside of, nil if none.
func referOwner(m *Symbol) *Symbol {
	for p := m.Member.Parent; p != nil; p = p.Member.Parent {
		if p.referArray {
			return p
		}
	}

	return nil
}

// referArrayObjects finds a REFER'd array's objects, one for each REFER'd
// upper bound, and gives its Array its bounds: a constant bound a
// constant, a REFER'd one its object (Objects).
func (a *analyzer) referArrayObjects(major, m *Symbol) bool {
	arr := m.Array
	if arr == nil || arr.Owner != m {
		return false
	}

	n := len(arr.Bounds)
	arr.Lower, arr.Upper, arr.Objects = make([]Expr, n), make([]Expr, n), make([]*Symbol, n)

	for k, b := range arr.Bounds {
		arr.Lower[k] = &Const{T: Binary(MaxBinary), Value: big.NewInt(b.Lower), Pos: m.Pos, Converted: true}
		arr.Upper[k] = &Const{T: Binary(MaxBinary), Value: big.NewInt(b.Upper), Pos: m.Pos, Converted: true}

		r, ok := b.UpperExpr.(*ast.Refer)
		if !ok {
			continue
		}

		obj := a.referObject(major, m, r)
		if obj == nil {
			return false
		}

		arr.Objects[k] = obj
	}

	return true
}

// referObject is the member a REFER names for m: a FIXED BINARY scalar
// member of the same structure declared before m (REFERUSE otherwise).
func (a *analyzer) referObject(major, m *Symbol, r *ast.Refer) *Symbol {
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
		if m.referArray && m.Array != nil {
			for k, obj := range m.Array.Objects {
				if obj != nil {
					r := m.Array.Bounds[k].UpperExpr.(*ast.Refer)
					v := a.toBinary(a.integer(a.expr(r.Value)))
					inits = append(inits, ReferInit{Member: m, Value: v, Dim: k})
				}
			}

			return
		}

		if m.Refer == nil || m.Refer.Object == nil {
			return
		}

		v := a.toBinary(a.integer(a.expr(m.Refer.Element)))
		inits = append(inits, ReferInit{Member: m, Value: v})
	})

	return inits
}

// ReferInit is one REFER'd member's element at ALLOCATE: Value, stored in
// Member's object; for a REFER'd array, its upper bound in dimension Dim,
// stored in that dimension's object.
type ReferInit struct {
	Member *Symbol
	Value  Expr
	Dim    int
}

// IsReferArray reports whether a symbol is a BASED structure's member
// array whose upper bounds are REFER'd: its Array's Owner, with Objects.
func (s *Symbol) IsReferArray() bool {
	return s.Array != nil && s.Array.Owner == s && s.Array.Objects != nil
}

// referSize is a REFER structure's size with no REFER'd member counted: its
// constant part.
func referSize(major *Symbol) Expr {
	return &Const{T: Binary(MaxBinary), Value: big.NewInt(int64(major.Size())), Pos: major.Pos, Converted: true}
}

// referWhole reports whether an expression is a whole structure with a
// REFER'd member, or a REFER'd array, inside it: its layout is its
// objects' when the program runs, and it isn't used whole (NOTIMPL). A
// REFER'd array of structures itself is: its elements are alike.
func referWhole(e Expr) bool {
	r, ok := e.(*Ref)
	if !ok || !r.Sym.IsStructure() {
		return false
	}

	found := false

	eachNode(r.Sym, func(m *Symbol) {
		found = found || m.Refer != nil || m.referArray
	})

	return found
}
