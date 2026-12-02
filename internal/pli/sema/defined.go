package sema

// Defined variables (9.7; Phase 126's A.7). A DEFINED(base) variable has
// no storage of its own: it is another view of its base's. The base
// reference (and POSITION's expression) is analyzed once, in the declaring
// block, and the IR lowers it at each reference, so DEFINED(A(I)) follows
// I. The two must match: identical types, or both suitable for character
// (or bit) string overlay defining, which POSITION requires (DEFMATCH,
// DEFPOSITION). VAX-11 PL/I took more: the User's Guide's Sample Program
// 18-1 defines a FIXED BINARY(31) on an OFFSET. So a defined variable that
// matches by no rule is accepted when it is no larger than its base (as a
// based reference is, 9.5.7.3), warned of unless both are scalars of four
// bytes or fewer (DEFMATCH). Any defined variable larger than its base
// (from its position on, when that is a constant) is DEFSIZE. The base
// can't be based or defined itself (DEFBASE).

// defineOf analyzes a defined variable's base reference and position the
// first time it is used, and checks the rules above. It reports whether
// the variable may be used.
func (a *analyzer) defineOf(sym *Symbol) bool {
	if sym.definedDone {
		return sym.Defined != nil
	}

	sym.definedDone = true

	outer := a.block
	a.block = sym.Block

	defer func() { a.block = outer }()

	set := sym.Attributes
	base := a.ref(set.DefinedOn)
	bt := base.Type()

	if bt.Kind == Invalid {
		return false
	}

	if b := nodeOf(base); b == nil {
		a.report("DEFBASE", base.Position(), sym.Name)

		return false
	} else if home := b.Home(); home == BasedHome || home == DefinedHome || home == ControlledHome || home == ValueHome {
		a.report("DEFBASE", base.Position(), sym.Name)

		return false
	}

	self := &Ref{Sym: sym, Pos: sym.Pos}
	matched := sameDefined(self, base)
	dynamic := sym.Array != nil && sym.Array.Dynamic

	if dynamic {
		// An array whose bounds are computed matches a base of its
		// elements' type, or of its structure's shape, or of the same kind
		// of string overlay defining.
		b := nodeOf(base)
		matched = bt == sym.Type && bt.Kind != Structure ||
			sym.IsStructure() && b.IsStructure() && shapeKey(sym) == shapeKey(b) ||
			overlayOf(self) != Invalid && overlayOf(self) == overlayOf(base)
	}

	if set.Position != nil {
		if !matched || overlayOf(self) == Invalid {
			a.report("DEFPOSITION", set.Position.Position(), sym.Name)

			return false
		}

		sym.Position = a.toBinary(a.integer(a.expr(set.Position)))
		if k, ok := intConst(sym.Position); ok && k < 1 {
			a.report("DEFPOSITION", set.Position.Position(), sym.Name)

			return false
		}
	}

	if dynamic {
		// Whether it fits in its base is the program's to see to: its
		// bounds aren't known until its block starts (govax's choice,
		// unconfirmed: 9.7 names no check).
		if !matched {
			a.report("DEFMATCH", sym.Pos, sym.Name)
		}

		sym.Defined = base

		return true
	}

	// It must fit in its base, from a constant position on (a byte's, or
	// for a bit overlay a bit's, rounded up).
	start := 0
	if k, ok := intConst(sym.Position); ok && sym.Position != nil {
		start = int(k - 1)
		if overlayOf(self) == Bit {
			start /= 8
		}
	}

	if start+sym.Size() > storageSize(base) {
		a.report("DEFSIZE", sym.Pos, sym.Name, start+sym.Size(), storageSize(base))

		return false
	}

	if !matched && !(isScalar(self) && isScalar(base) && sym.Size() <= 4 && storageSize(base) <= 4) {
		a.report("DEFMATCH", sym.Pos, sym.Name)
	}

	sym.Defined = base

	return true
}

// sameDefined reports whether a defined variable matches its base by
// 9.7's rules: identical types and shapes, or both suitable for the same
// kind of string overlay defining.
func sameDefined(self, base Expr) bool {
	st, bt := self.Type(), base.Type()

	switch {
	case isAggregate(self) || isAggregate(base):
		if st == bt && sameAggregate(self, base) {
			return true
		}
	case st == bt:
		return true
	}

	k := overlayOf(self)

	return k != Invalid && k == overlayOf(base)
}

// overlayOf is the kind of string overlay defining a reference suits
// (9.7): Character if its every scalar is a fixed character string or a
// picture, Bit if every one is an unaligned bit string, and its storage
// connected; Invalid otherwise.
func overlayOf(r Expr) Kind {
	sym := nodeOf(r)
	if sym == nil || unconnected(r) {
		return Invalid
	}

	chars, bits := true, true

	eachBase(sym, func(m *Symbol) {
		switch {
		case m.Type.Kind == Character && !m.Type.Varying, m.Type.Kind == Picture:
			bits = false
		case m.Type.Kind == Bit && (m.Attributes == nil || !m.Attributes.Aligned):
			chars = false
		default:
			chars, bits = false, false
		}
	})

	switch {
	case chars:
		return Character
	case bits:
		return Bit
	}

	return Invalid
}

// storageSize is a reference's storage in bytes: a whole variable's, an
// element's, a member's.
func storageSize(r Expr) int {
	switch e := r.(type) {
	case *Ref:
		return e.Sym.Size()
	case *Elem:
		return e.Sym.Type.Size()
	}

	return r.Type().Size()
}

// isScalar reports whether a reference is to one scalar.
func isScalar(r Expr) bool {
	return !isAggregate(r) && r.Type().Kind != Structure
}

// usesDefined marks, for the block using a defined variable, the
// variables its base reference reads (as usesLocator does a locator's).
func (a *analyzer) usesDefined(sym *Symbol) {
	a.usesLocator(sym.Defined)

	if sym.Position != nil {
		a.usesLocator(sym.Position)
	}
}
