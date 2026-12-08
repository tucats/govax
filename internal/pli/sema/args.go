package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// Arguments and parameters (13.1.8; Phase 125's A.7).
//
// A written argument that is a variable of exactly its parameter's type is
// passed by reference: the parameter is that variable. Anything else, a
// constant, an expression, or a variable of another type, is converted to
// a dummy argument, a temporary of the parameter's type made for the call,
// so the procedure's changes to it don't reach the caller; a variable so
// converted is warned of (DUMMYARG), unless it is written in parentheses
// of its own, which says the dummy is meant. An array or a structure must
// have its parameter's shape (TOPOLOGY) and is always passed by reference.
// A CHARACTER(*) parameter takes any fixed character string by reference,
// with its length; any other character value as a dummy. A CHARACTER(*)
// VARYING parameter takes any VARYING string variable by reference (by a
// class VS descriptor), any other character value as a VARYING dummy.

// arguments matches a call's written arguments to an internal procedure's
// parameters, one for one (EMPTYARG, ARGCOUNT).
func (a *analyzer) arguments(name string, pos source.Pos, proc *Signature, args []ast.Expr) ([]*Argument, bool) {
	switch {
	case len(args) == len(proc.Params):
	case proc.Variable && len(proc.Params) > 0:
		// OPTIONS(VARIABLE): any count, the last descriptor serving for
		// each argument past the others.
	case len(proc.Params) == 0:
		a.report("EMPTYARG", pos, name)

		return nil, false
	default:
		a.report("ARGCOUNT", pos, name, len(proc.Params), len(args))

		return nil, false
	}

	var out []*Argument

	ok := true

	for i, x := range args {
		p := proc.Params[min(i, len(proc.Params)-1)]

		if o, omitted := x.(*ast.Omitted); omitted {
			// B.2.3: an argument may be left out only where the entry is
			// declared OPTIONS(VARIABLE), as every system service is.
			if !proc.Variable {
				a.report("OMITTEDARG", o.Pos, i+1, name)

				ok = false
			}

			out = append(out, &Argument{Param: p, Omitted: true})

			continue
		}

		arg, good := a.argument(name, i+1, x, p)
		ok = ok && good
		out = append(out, arg)
	}

	return out, ok
}

// argument matches one written argument, the nth, to its parameter.
func (a *analyzer) argument(name string, n int, x ast.Expr, p *Symbol) (*Argument, bool) {
	switch p.Pass {
	case PassValue, PassAnyValue:
		return a.valueArgument(x, p)
	case PassAny:
		return a.anyArgument(x, p)
	}

	v := a.aggregateStarOK(x)
	vt, pt := v.Type(), p.Type
	arg := &Argument{Value: v, Param: p}

	if vt.Kind == Invalid || pt.Kind == Invalid {
		return arg, false
	}

	if p.Array != nil && p.Array.Star {
		return a.starArgument(name, n, v, p)
	}

	if p.IsStructure() && p.Member.Sized {
		return a.dopeArgument(name, n, v, p)
	}

	if isStarWhole(v) || isDynamicWhole(v) {
		// Its bounds aren't known until the program runs, so a parameter
		// of constant bounds can't be checked against them.
		a.report("TOPOLOGY", v.Position(), n, name)

		return arg, false
	}

	switch {
	case pt.Star && pt.Kind == AreaValue && vt.Kind != AreaValue:
		a.report("AREAASSIGN", v.Position(), vt.String(), pt.String())

		return arg, false
	case pt.Star && pt.Kind == AreaValue && !vt.Star && vt.Length > MaxAreaDesc:
		a.report("AREADESC", v.Position(), Expression(v), vt.Length)

		return arg, false
	}

	valueAgg := isAggregate(v) || vt.Kind == Structure
	paramAgg := p.Array != nil || p.IsStructure()

	switch {
	case valueAgg || paramAgg:
		if !valueAgg || !paramAgg || !sameAggregate(v, &Ref{Sym: p, Pos: p.Pos}) {
			a.report("TOPOLOGY", v.Position(), n, name)

			return arg, false
		}

		arg.ByRef = true

		return arg, true
	case a.parens[x]:
	case byReference(v, pt):
		arg.ByRef = true

		return arg, true
	case isVariable(v):
		a.report("DUMMYARG", v.Position(), n, name, vt.String(), pt.String())
	}

	// A dummy: the value must convert to the parameter's type. A
	// CHARACTER(*) parameter's dummy is a character value's copy, its own
	// length; a CHARACTER(*) VARYING one's a VARYING copy, its maximum the
	// value's length.
	if pt.Star || pt.MaxStar {
		if vt.Kind != pt.Kind || pt.Kind == AreaValue {
			a.notImpl(v.Position(), "a "+vt.String()+" argument of a "+pt.String()+" parameter")

			return arg, false
		}

		return arg, true
	}

	_, good := a.convertTo(v, pt, v.Position(), "")

	return arg, good
}

// isVariable reports whether an expression is a variable reference, a Ref
// or an Elem.
func isVariable(e Expr) bool {
	switch e.(type) {
	case *Ref, *Elem:
		return true
	}

	return false
}

// byReference reports whether a variable argument may be passed by
// reference to a parameter of type pt: its type exactly pt's (a fixed
// character string, or another CHARACTER(*), for a CHARACTER(*)), and its
// storage starting on a byte. An unaligned bit string that is a
// structure's member, or a packed array's element, may start inside a
// byte, so it is passed as a dummy; an ALIGNED member starts on a byte
// (8.4.3), as any variable not a bit string does, and is passed by
// reference.
func byReference(v Expr, pt Type) bool {
	if !isVariable(v) {
		return false
	}

	vt := v.Type()
	sym := nodeOf(v)

	switch {
	case pt.Star && pt.Kind == Bit:
		// BIT(*): any bit-string variable, wherever in a byte it starts,
		// by a class UBS descriptor.
		return vt.Kind == Bit && (!vt.Varying || vt.Star)
	case pt.Star && pt.Kind == AreaValue:
		// AREA(*): any area variable, by a descriptor of its extent.
		return vt.Kind == AreaValue
	case pt.Star:
		return vt.Kind == Character && (!vt.Varying || vt.Star)
	case pt.MaxStar:
		// CHARACTER(*) VARYING: any VARYING string variable, of any
		// maximum, by a class VS descriptor.
		return vt.Kind == Character && vt.Varying && !vt.Star
	case vt != pt:
		return false
	case vt.Kind == Bit:
		return (sym.Member == nil || !sym.Member.Unaligned) && (sym.Array == nil || !sym.Array.Bits)
	}

	return true
}

// extents analyzes the expressions of a block's AUTOMATIC CHARACTER(n)
// variables whose n is one, which its entry code computes (Phase 125's
// A.7): FIXED BINARY(31) integers.
func (a *analyzer) extents(block *Block) {
	a.dynamicBounds(block)
	a.sizedExpressions(block)

	for _, sym := range block.Symbols {
		if sym.ExtentAST != nil {
			sym.Extent = a.toBinary(a.integer(a.expr(sym.ExtentAST)))
			if t := sym.Extent.Type(); t.Kind != Invalid && !t.IsInteger() {
				a.report("NOTINT", sym.Extent.Position(), "this "+t.String()+" value")
			}
		}
	}
}

// starElementOK reports whether an array's elements of type t can be a
// parameter's with * bounds whose elements are of type p: the same type,
// or, for a CHARACTER(*) parameter's, any CHARACTER string without a
// length word, whose length the descriptor's DSC$W_LENGTH gives.
func starElementOK(t, p Type) bool {
	if p.Star && p.Kind == Character {
		return t.Kind == Character && (t.Star || !t.Varying)
	}

	return t == p
}

// starArgument matches an argument to a parameter with * bounds: a whole
// connected array of as many dimensions, its elements of the parameter's
// type (TOPOLOGY otherwise), passed by a class A descriptor. An array of
// unaligned bit strings is packed, which a class A descriptor can't
// describe: it is given an aligned copy, a dummy argument.
func (a *analyzer) starArgument(name string, n int, v Expr, p *Symbol) (*Argument, bool) {
	arg := &Argument{Value: v, Param: p, ByRef: true, ArrayDesc: true}

	sym := nodeOf(v)

	switch {
	case !isWhole(v) || unconnected(v) || len(sym.Array.Bounds) != len(p.Array.Bounds) || !starElementOK(sym.Type, p.Type) ||
		sym.IsStructure() != p.IsStructure() || sym.IsStructure() && shapeKey(sym) != shapeKey(p):
		a.report("TOPOLOGY", v.Position(), n, name)

		return arg, false
	}

	return arg, true
}
