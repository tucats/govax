package sema

import "math/big"

// The array built-ins (the 1983 manual's 19.2): DIMENSION (abbreviated
// DIM), HBOUND, and LBOUND, each of an array reference and a dimension, an
// integer constant from 1 to the array's count of dimensions. Each
// returns FIXED BINARY(31): the number of elements in that dimension, its
// upper bound, or its lower bound. An array whose bounds are constants
// gives a constant.

// builtinAliases are the built-ins' abbreviations the 1983 manual gives
// with their descriptions (19.2's format lines): BIN for BINARY, DEC for
// DECIMAL, DIM for DIMENSION. (ALLOCN and PTR, the others, have entries of
// their own.) A call by the abbreviation is the built-in's under its full
// name, which its messages then use.
var builtinAliases = map[string]string{
	"BIN":  "BINARY",
	"DEC":  "DECIMAL",
	"DIM":  "DIMENSION",
	"CPLX": "COMPLEX", // IBM's, a govax extension
}

// boundBuiltins are the array built-ins this file types, by name.
var boundBuiltins map[string]func(*analyzer, *builtinCall) Expr

func init() {
	boundBuiltins = map[string]func(*analyzer, *builtinCall) Expr{
		"DIMENSION": (*analyzer).boundBuiltin,
		"HBOUND":    (*analyzer).boundBuiltin,
		"LBOUND":    (*analyzer).boundBuiltin,
	}
}

// boundBuiltin types DIMENSION(a,d), HBOUND(a,d), or LBOUND(a,d): the
// array a reference to a whole array (BOUNDARRAY if not), d its dimension
// (BOUNDDIM if not an integer constant in range). A parameter with *
// bounds has its argument's, which the program reads from the descriptor
// it was passed, and an array whose bounds are computed at its block's
// entry its own, from the descriptor its block made (a BuiltinCall of
// FnDimension, FnHbound, or FnLbound, Args the array and the dimension).
func (a *analyzer) boundBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	r := a.aggregateStarOK(c.args[0])
	if r.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if !isWhole(r) {
		a.report("BOUNDARRAY", r.Position(), c.name)

		return &broken{pos: c.pos}
	}

	arr := nodeOf(r).Array
	a.boundsReached(nodeOf(r))
	d, ok := intConst(a.integer(a.expr(c.args[1])))

	if !ok || d < 1 || d > int64(len(arr.Bounds)) {
		a.report("BOUNDDIM", c.args[1].Position(), c.name, len(arr.Bounds))

		return &broken{pos: c.pos}
	}

	if !arr.ConstantDim(int(d - 1)) {
		fn := map[string]Fn{"DIMENSION": FnDimension, "HBOUND": FnHbound, "LBOUND": FnLbound}[c.name]
		dim := &Const{T: Binary(MaxBinary), Value: big.NewInt(d), Pos: c.args[1].Position(), Converted: true}

		return &BuiltinCall{Fn: fn, Args: []Expr{r, dim}, T: Binary(MaxBinary), Pos: c.pos}
	}

	b := arr.Bounds[d-1]

	var v int64

	switch c.name {
	case "DIMENSION":
		v = arr.Extent(int(d - 1))
	case "HBOUND":
		v = b.Upper
	default:
		v = b.Lower
	}

	return &Const{T: Binary(MaxBinary), Value: big.NewInt(v), Pos: c.pos, Converted: true}
}
