package sema

import (
	"math/big"
)

// The storage built-ins (19.2; Phase 126's A.11). SIZE(x) is x's bytes: a
// whole array's for an element, a VARYING string's with its length word,
// a bit string's rounded up to bytes; a string whose length is known only
// when the program runs has its length then. INT and POSINT read a field
// of a variable's storage (or of an expression's value, held for the
// purpose) as a signed or unsigned integer, FIXED BINARY(31): bits from
// position p (1 the first) for length l (to 32); as pseudovariables they
// store a FIXED BINARY(31) value's low bits there (12.5). A field past the
// storage, or longer than 32 bits, is BUILTINARGS when its position and
// length are constants (and unchecked when they are not).

// sizeBuiltin types SIZE(x): a constant, or computed for a string whose
// length is the program's.
func (a *analyzer) sizeBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	r := a.storageRefOf(c, "ADDRARG", true)
	if r.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	sym := nodeOf(r)

	switch {
	case (sym.Type.Star || sym.Type.MaxStar) && isScalar(r), sizedWhole(r), runTimeAggregate(r):
		// A structure whose size is found when its block starts has it
		// then too (sized.go), and an array whose bounds are known only
		// when the program runs: its count of elements then times an
		// element's size.
		return &BuiltinCall{Fn: FnSize, Args: []Expr{r}, T: Binary(MaxBinary), Pos: c.pos}
	case sym.IsStructure() && hasRefer(sym):
		a.notImpl(c.pos, "SIZE of a structure with REFER")

		return &broken{pos: c.pos}
	}

	n := sym.Size()
	if sym.Member != nil && sym.Member.Parent != nil && sym.Array == nil {
		n = sym.Type.Size()
	}

	return &Const{T: Binary(MaxBinary), Value: big.NewInt(int64(n)), Pos: c.pos, Converted: true}
}

// intBuiltin types INT(x[,p[,l]]) (signed) or POSINT (unsigned).
func (a *analyzer) intBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 1, 3) {
		return &broken{pos: c.pos}
	}

	x := a.aggregate(c.args[0])
	if x.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if isAggregate(x) || x.Type().Kind == Structure {
		if !isVariable(x) || unconnected(x) {
			a.report("BUILTINTYPE", x.Position(), c.name, "a scalar or connected storage", x.Type().String())

			return &broken{pos: c.pos}
		}
	}

	size := storageBitsOf(x)
	args := []Expr{x}

	var p, l Expr = position(1, c), nil

	if len(c.args) > 1 {
		p = a.toBinary(a.integer(a.expr(c.args[1])))
	}

	if len(c.args) > 2 {
		l = a.toBinary(a.integer(a.expr(c.args[2])))
	}

	pk, pConst := intConst(p)

	// With no length, the field runs to the storage's end: its length is
	// size-p+1, computed when the program runs if p is.
	switch {
	case l != nil:
	case pConst:
		l = position(size-pk+1, c)
	default:
		l = &Arith{Op: Sub, Left: position(size+1, c), Right: p, T: Binary(MaxBinary)}
	}

	lk, lConst := intConst(l)

	switch {
	case anyBroken(p, l):
		return &broken{pos: c.pos}
	case pConst && (pk < 1 || pk > size+1), lConst && (lk < 0 || lk > 32), pConst && lConst && pk+lk-1 > size:
		a.report("BUILTINARGS", c.pos, c.name, "a field within its storage, at most 32 bits")

		return &broken{pos: c.pos}
	}

	args = append(args, p, l)

	return &BuiltinCall{Fn: fn, Args: args, T: Binary(MaxBinary), Pos: c.pos}
}

// storageBitsOf is how many bits a value's storage has: a bit string's
// own length, anything else 8 a byte.
func storageBitsOf(x Expr) int64 {
	t := x.Type()
	if t.Kind == Bit {
		return int64(t.Length)
	}

	if sym := nodeOf(x); sym != nil && isAggregate(x) {
		return int64(8 * sym.Size())
	}

	return int64(8 * t.Size())
}

// intTarget checks INT or POSINT as an assignment's target, a
// pseudovariable (12.5): its storage a variable the program may change.
func (a *analyzer) intTarget(target *BuiltinCall) Expr {
	switch r := target.Args[0].(type) {
	case *Ref:
		if a.writable(r.Sym, r) {
			return target
		}
	case *Elem:
		if a.writable(r.Sym, r) {
			return target
		}
	default:
		a.report("NOTVARIABLE", target.Pos, "this", "an expression")
	}

	return nil
}
