package sema

// Structures whose members' sizes are found when the block starts
// (PHASE-135's A.1.3; the 1983 manual's 10.1.1: "the extents of automatic
// data are evaluated at block entry").
//
//	DECLARE 1 S,
//	          2 COUNT FIXED BINARY(31),
//	          2 X(N) FLOAT,
//	          2 NAME CHARACTER(L),
//	          2 TOTAL FLOAT;
//
// in a procedure whose N and L are parameters has members whose sizes
// nobody knows until the procedure is called: X's and NAME's, and so
// where NAME and TOTAL start, and how big S is. Such a member is "sized":
// a CHARACTER(n) or AREA(n) whose n is an expression, or an array whose
// bounds are. It is laid out with no size at all (sizeNode), so every
// member's Offset is what it would be were the sized members before it
// empty. Each name then records in After the last sized member before it
// (in the order declared, a structure before its members): its place is
// its Offset past the end of After's storage. The block's entry code
// computes each sized member's size in turn and keeps, for each, the
// address just past it, so a member's place is a slot's address plus a
// constant, as a member of a plain structure's is the structure's
// address plus one.
//
// A sized array owns its computed dimensions, as an AUTOMATIC array of
// computed bounds does: it has a class A descriptor, filled in at entry,
// and every name inside it (an array of structures' members) inherits its
// dimensions and has its After.
//
// Left NOTIMPL: an array of such structures (the structure's size would
// be a stride found at entry), a sized member in a union, in an array of
// structures, or inside a sized array, an array of sized strings, a sized
// array of areas, and INITIAL in a sized array.

// sizedString reports whether a structure's member is a string or area
// whose length is found when its block starts: CHARACTER(n) or AREA(n),
// n an expression, or a structure parameter's CHARACTER(*) or AREA(*),
// its argument's. (A REFER'd member's is found at each reference.)
func sizedString(sym *Symbol) bool {
	if sym.Member == nil || sym.Member.Major == sym || sym.IsStructure() || sym.Refer != nil || sym.Attributes == nil {
		return false
	}

	if sym.Member.Major.Parameter {
		return sym.Attributes.StarExtent
	}

	return sym.Type.Star && sym.Attributes.RunTimeExtent
}

// automaticMember reports whether a name is a member of an AUTOMATIC
// structure that isn't a parameter, whose extents may be computed at its
// block's entry.
func automaticMember(sym *Symbol) bool {
	if sym.Member == nil || sym.Member.Major == sym {
		return false
	}

	major := sym.Member.Major

	return !major.Parameter && major.Attributes != nil && major.Attributes.Storage == AutomaticStorage
}

// sizedOwner is the sized array a name is inside of, nil if none.
func sizedOwner(m *Symbol) *Symbol {
	for p := m.Member.Parent; p != nil; p = p.Member.Parent {
		if p.sizedArray {
			return p
		}
	}

	return nil
}

// inUnion reports whether a name is a member of a union, or of a
// structure in one.
func inUnion(m *Symbol) bool {
	for p := m.Member.Parent; p != nil; p = p.Member.Parent {
		if p.Member.Union {
			return true
		}
	}

	return false
}

// sizedLayout finds a laid-out structure's sized members, marks them and
// the structures around them Sized, and gives every name its After. It
// reports whether the structure may be used: false once a form left
// NOTIMPL is reported.
func (a *analyzer) sizedLayout(major *Symbol) bool {
	var last *Symbol

	ok := true

	eachNode(major, func(m *Symbol) {
		if !ok {
			return
		}

		sized := sizedString(m) || m.sizedArray

		if owner := sizedOwner(m); owner != nil {
			// A name inside a sized array is in its first element, which
			// starts where the array does.
			m.Member.After = owner.Member.After

			switch {
			case sized:
				a.notImpl(m.Pos, "a member whose extent isn't a constant inside an array whose bounds aren't constants")

				ok = false
			case m.Attributes.word(fieldInitial) != nil:
				a.notImpl(m.Attributes.word(fieldInitial).Pos, "INITIAL in a member array whose bounds aren't constants")

				ok = false
			}

			return
		}

		m.Member.After = last

		if !sized {
			return
		}

		switch {
		case major.Array != nil:
			a.notImpl(m.Pos, "an array of structures with a member whose extent isn't a constant")
		case inUnion(m):
			a.notImpl(m.Pos, "a member whose extent isn't a constant in a union")
		case !m.sizedArray && m.Array != nil:
			a.notImpl(m.Pos, "an array of strings or areas whose length is computed, in a structure")
		case m.sizedArray && m.Type.Star:
			a.notImpl(m.Pos, "an array of strings whose length is computed, in a structure")
		case m.sizedArray && m.Type.Kind == AreaValue:
			a.notImpl(m.Pos, "an array of areas whose bounds aren't constants")
		case m.sizedArray && m.Attributes.word(fieldInitial) != nil:
			a.notImpl(m.Attributes.word(fieldInitial).Pos, "INITIAL in a member array whose bounds aren't constants")
		case !m.sizedArray && (m.Type.Kind == Bit || m.Type.MaxStar):
			a.notImpl(m.Pos, "a BIT(*) or CHARACTER(*) VARYING member of a structure parameter")
		default:
			for n := m; n != nil; n = n.Member.Parent {
				n.Member.Sized = true
			}

			last = m

			return
		}

		ok = false
	})

	return ok
}

// sizedExpressions analyzes the extent and bound expressions of a
// block's structures' sized members, as extents and dynamicBounds do a
// variable's: each a FIXED BINARY(31) integer, computed by the block's
// entry code.
func (a *analyzer) sizedExpressions(block *Block) {
	for _, sym := range block.Symbols {
		if sym.Member == nil || !sym.Member.Sized || sym.broken {
			continue
		}

		eachNode(sym, func(m *Symbol) {
			switch {
			case sym.Parameter:
				// A parameter's extents and bounds are its argument's.
			case m.sizedArray && m.Array != nil:
				a.computedBounds(m)
			case m.ExtentAST != nil:
				m.Extent = a.toBinary(a.integer(a.expr(m.ExtentAST)))
				if t := m.Extent.Type(); t.Kind != Invalid && !t.IsInteger() {
					a.report("NOTINT", m.Extent.Position(), "this "+t.String()+" value")
				}
			}
		})
	}
}

// IsSized reports whether a structure's member is sized itself: a string,
// area, or array whose size is found when its block starts (not a
// structure around one).
func (s *Symbol) IsSized() bool {
	return s.sizedArray || sizedString(s)
}

// SizedIn are the sized members in a structure name (or the name itself,
// if it is one), in the order declared.
func (s *Symbol) SizedIn() []*Symbol {
	if s.IsSized() {
		return []*Symbol{s}
	}

	var in []*Symbol

	if s.IsStructure() {
		eachNode(s, func(m *Symbol) {
			if m.IsSized() && sizedOwner(m) == nil {
				in = append(in, m)
			}
		})
	}

	return in
}

// sizedWhole reports whether an expression is a whole structure, major
// or minor, whose size is found when its block starts.
func sizedWhole(e Expr) bool {
	r, ok := e.(*Ref)

	return ok && r.Sym.Member != nil && r.Sym.IsStructure() && r.Sym.Member.Sized && !r.Sym.sizedArray
}

// A structure parameter with * extents or bounds in its members takes
// them from its argument (13.1.8: "the extents ... are taken from the
// argument"). How VAX-11 PL/I passes them the manuals don't say, beyond
// the User's Guide's CMPLXDOPE ("the dope vector required for the
// argument is too complicated"); govax's dope vector is its own
// (unconfirmed):
//
//	 0  the structure's address
//	 4  for each sized member, in the order declared:
//	      CHARACTER(*) or AREA(*): its length, a longword
//	      an array with * bounds: each dimension's lower bound, then
//	      its upper bound, longwords
//
// The argument list holds the dope vector's address. The procedure's
// entry code reads it as an AUTOMATIC sized structure's reads its
// expressions, and lays the parameter out over its argument.

// dopeArgument matches an argument to a structure parameter with * extents
// or bounds in its members: a whole structure, not an array or an
// unconnected one, of the parameter's shape, each * member matched by a
// member of its kind of any extent or bounds (TOPOLOGY otherwise), passed
// by a dope vector.
func (a *analyzer) dopeArgument(name string, n int, v Expr, p *Symbol) (*Argument, bool) {
	arg := &Argument{Value: v, Param: p, ByRef: true, Dope: true}

	r, ok := v.(*Ref)
	if !ok || !r.Sym.IsStructure() || r.Sym.Array != nil || !dopeMatch(p, r.Sym) {
		a.report("TOPOLOGY", v.Position(), n, name)

		return arg, false
	}

	return arg, true
}

// dopeMatch reports whether a structure name v has the shape of a
// parameter's name p with * extents or bounds: the same members, at the
// same places, of the same types and bounds, but that a sized member of
// p's takes any of its kind: CHARACTER(*) a fixed CHARACTER string,
// AREA(*) an area, an array with * bounds an array of as many dimensions
// whose elements match.
func dopeMatch(p, v *Symbol) bool {
	if p.IsStructure() != v.IsStructure() || p.Member.Union != v.Member.Union {
		return false
	}

	pb, vb := p.Attributes.Bounds, v.Attributes.Bounds

	switch {
	case p.sizedArray:
		if len(pb) != len(vb) {
			return false
		}
	case boundsText(pb) != boundsText(vb):
		return false
	}

	if p.IsStructure() {
		if len(p.Member.Members) != len(v.Member.Members) {
			return false
		}

		for i, m := range p.Member.Members {
			if !dopeMatch(m, v.Member.Members[i]) {
				return false
			}
		}

		return true
	}

	pt, vt := p.Type, v.Type

	switch {
	case sizedString(p) && pt.Kind == AreaValue:
		return vt.Kind == AreaValue
	case sizedString(p):
		return vt.Kind == Character && (vt.Star || !vt.Varying)
	case p.sizedArray && pt.Star:
		return false
	}

	return typeKey(p.Attributes) == typeKey(v.Attributes)
}

// Counterpart is the name in a structure v at the place a name m has in a
// structure p of v's shape (dopeMatch): the same member indexes down
// from each.
func Counterpart(p, m, v *Symbol) *Symbol {
	if m == p {
		return v
	}

	parent := Counterpart(p, m.Member.Parent, v)

	for i, x := range m.Member.Parent.Member.Members {
		if x == m {
			return parent.Member.Members[i]
		}
	}

	return nil
}

// sizedMatch reports whether two structure names, one or both with sized
// members, can be assigned one to the other (10.2.3's "identical in size
// and structure", the sizes being the program's): the same members, at
// the same places, of the same types and bounds, but that a sized member
// matches a member of its kind of any extent, or an array of as many
// dimensions and the same element type. Lengths and bounds are the
// program's: a string is padded or cut, an array's bounds compared under
// /CHECK=BOUNDS, as an array of computed bounds is (copySized).
func sizedMatch(x, y *Symbol) bool {
	if x.IsStructure() != y.IsStructure() || x.Member.Union != y.Member.Union {
		return false
	}

	xb, yb := x.Attributes.Bounds, y.Attributes.Bounds

	switch {
	case x.sizedArray || y.sizedArray:
		if len(xb) != len(yb) {
			return false
		}
	case boundsText(xb) != boundsText(yb):
		return false
	}

	if x.IsStructure() {
		if len(x.Member.Members) != len(y.Member.Members) {
			return false
		}

		for i, m := range x.Member.Members {
			if !sizedMatch(m, y.Member.Members[i]) {
				return false
			}
		}

		return true
	}

	if sizedString(x) || sizedString(y) {
		return x.Type.Kind == Character && y.Type.Kind == Character && (x.Type.Star || !x.Type.Varying) &&
			(y.Type.Star || !y.Type.Varying)
	}

	return typeKey(x.Attributes) == typeKey(y.Attributes)
}

// sizedArea reports whether a structure name has a sized AREA member.
func sizedArea(sym *Symbol) bool {
	for _, m := range sym.SizedIn() {
		if m.Type.Kind == AreaValue {
			return true
		}
	}

	return false
}
