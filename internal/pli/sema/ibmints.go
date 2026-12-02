package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// This file is IBM's integer and bit built-ins and the arithmetic ones
// VAX-11 PL/I's ADD, MULTIPLY, and DIVIDE lack, a govax extension
// (docs/planning/PHASE-135 - Errata.md, subtask 11; Part A's B5):
//
//	REM(x, y)		x's remainder after division by y, x's sign:
//				x - y * TRUNC(x / y) (MOD's has y's)
//	IAND(x, y, ...)		the bits of FIXED BINARY(31) values and'ed,
//	IOR, IEOR		or'd, or exclusive-or'd
//	INOT(x)			x's bits complemented
//	ISLL(x, n), ISRL(x, n)	x's 32 bits shifted left or right n places,
//				zeros shifted in
//	RAISE2(x, n)		x * 2**n: an integer, made FIXED BINARY,
//				shifted, any other value multiplied
//	PRECISION(x, p[, q])	x converted to precision p (and scale q, a
//				FIXED value's, 0 by default), its base kept
//	SUBTRACT(x, y, p[, q])	ADD(x, -y, p, q)
//
// The integer ones take FIXED BINARY(31) values, converting others as
// VAX-11 PL/I converts to an integer, and give FIXED BINARY(31): VAX-11
// PL/I has no UNSIGNED attribute, nor IBM's FIXED BINARY(63).

var ibmIntegerBuiltins map[string]func(*analyzer, *builtinCall) Expr

func init() {
	ibmIntegerBuiltins = map[string]func(*analyzer, *builtinCall) Expr{
		"REM":       (*analyzer).remBuiltin,
		"IAND":      func(a *analyzer, c *builtinCall) Expr { return a.bitwiseBuiltin(c, FnIand) },
		"IOR":       func(a *analyzer, c *builtinCall) Expr { return a.bitwiseBuiltin(c, FnIor) },
		"IEOR":      func(a *analyzer, c *builtinCall) Expr { return a.bitwiseBuiltin(c, FnIeor) },
		"INOT":      (*analyzer).inotBuiltin,
		"ISLL":      func(a *analyzer, c *builtinCall) Expr { return a.shiftBuiltin(c, FnIsll) },
		"ISRL":      func(a *analyzer, c *builtinCall) Expr { return a.shiftBuiltin(c, FnIsrl) },
		"RAISE2":    (*analyzer).raise2Builtin,
		"PRECISION": (*analyzer).precisionBuiltin,
		"PREC":      (*analyzer).precisionBuiltin,
		"SUBTRACT":  (*analyzer).subtractBuiltin,
	}
}

// longArg is a built-in's argument i as a FIXED BINARY(31) integer.
func (a *analyzer) longArg(c *builtinCall, i int) Expr {
	return a.integerArg(c, i)
}

// remBuiltin types REM(x, y): x - y * TRUNC(x / y), x and y computed once.
func (a *analyzer) remBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	x, y := a.arithArg(c, 0), a.arithArg(c, 1)
	if anyBroken(x, y) {
		return &broken{pos: c.pos}
	}

	x, y = once(x), once(y)

	q := a.with(func(a *analyzer, b *builtinCall) Expr { return a.wholeBuiltin(b, FnTrunc) }, "TRUNC", c.pos,
		a.arithmetic(c.pos, Div, x, y))

	return a.arithmetic(c.pos, Sub, x, a.arithmetic(c.pos, Mul, y, q))
}

// bitwiseBuiltin types IAND, IOR, or IEOR of two or more values, each
// pair in turn.
func (a *analyzer) bitwiseBuiltin(c *builtinCall, fn Fn) Expr {
	if len(c.args) < 2 {
		a.argCount(c, 2, 2)

		return &broken{pos: c.pos}
	}

	result := a.longArg(c, 0)

	for i := 1; i < len(c.args); i++ {
		y := a.longArg(c, i)
		if anyBroken(result, y) {
			return &broken{pos: c.pos}
		}

		if kx, ok := intConst(result); ok {
			if ky, ok := intConst(y); ok {
				result = integerConst(int64(bitwise(fn, int32(kx), int32(ky))), c.pos)

				continue
			}
		}

		result = &BuiltinCall{Fn: fn, Args: []Expr{result, y}, T: Binary(MaxBinary), Pos: c.pos}
	}

	return result
}

// bitwise is IAND's, IOR's, or IEOR's value for two constants.
func bitwise(fn Fn, x, y int32) int32 {
	switch fn {
	case FnIand:
		return x & y
	case FnIor:
		return x | y
	}

	return x ^ y
}

// inotBuiltin types INOT(x): x's bits complemented.
func (a *analyzer) inotBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.longArg(c, 0)
	if anyBroken(x) {
		return &broken{pos: c.pos}
	}

	if k, ok := intConst(x); ok {
		return integerConst(int64(^int32(k)), c.pos)
	}

	return &BuiltinCall{Fn: FnIeor, Args: []Expr{x, integerConst(-1, c.pos)}, T: Binary(MaxBinary), Pos: c.pos}
}

// shiftBuiltin types ISLL(x, n) or ISRL(x, n): x's 32 bits shifted n
// places, zeros in; 0 for n of 32 or more (IBM's), and a negative n taken
// as 0 (govax's choice).
func (a *analyzer) shiftBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	x, n := a.longArg(c, 0), a.longArg(c, 1)
	if anyBroken(x, n) {
		return &broken{pos: c.pos}
	}

	if kx, ok := intConst(x); ok {
		if kn, ok := intConst(n); ok {
			v := uint32(int32(kx))

			switch {
			case kn <= 0:
			case kn >= 32:
				v = 0
			case fn == FnIsll:
				v <<= uint(kn)
			default:
				v >>= uint(kn)
			}

			return integerConst(int64(int32(v)), c.pos)
		}
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{x, n}, T: Binary(MaxBinary), Pos: c.pos}
}

// raise2Builtin types RAISE2(x, n): x * 2**n, a FIXED BINARY integer's an
// arithmetic shift (FnRaise2), any other value multiplied by 2E0**n.
func (a *analyzer) raise2Builtin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	x, n := a.arithArg(c, 0), a.longArg(c, 1)
	if anyBroken(x, n) {
		return &broken{pos: c.pos}
	}

	if t := x.Type(); t.IsFixed() && t.Scale == 0 {
		return &BuiltinCall{Fn: FnRaise2, Args: []Expr{a.toBinary(x), n}, T: Binary(MaxBinary), Pos: c.pos}
	}

	two := a.expr(&ast.Number{Token: lex.Token{Kind: lex.Float, Value: "2E0", Text: "2E0", Precision: 1, Pos: c.pos}})
	power := a.expr(&ast.Infix{Op: lex.Power, OpPos: c.pos, Left: done(two), Right: done(n)})

	return a.arithmetic(c.pos, Mul, x, power)
}

// precisionBuiltin types PRECISION(x, p[, q]): x converted to precision p,
// a FIXED value's scale q (0 if not given), its base and scale kept: the
// conversion built-in of x's kind, DECIMAL(x, p, q), BINARY(x, p, q), or
// FLOAT(x, p), whose conversion stands even where another follows it.
func (a *analyzer) precisionBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 3) {
		return &broken{pos: c.pos}
	}

	x := a.arithArg(c, 0)
	if anyBroken(x) {
		return &broken{pos: c.pos}
	}

	t := x.Type()
	args := append([]ast.Expr{done(x)}, c.args[1:]...)

	name := "DECIMAL"

	switch {
	case t.IsFloat():
		name, args = "FLOAT", args[:2]
	case t.Kind == FixedBinary:
		name = "BINARY"
	}

	return a.convertBuiltin(&builtinCall{name: name, pos: c.pos, args: args})
}

// subtractBuiltin types SUBTRACT(x, y, p[, q]): ADD(x, -y, p, q).
func (a *analyzer) subtractBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 3, 4) {
		return &broken{pos: c.pos}
	}

	minus := a.expr(&ast.Prefix{Op: lex.Minus, Pos: c.pos, Operand: c.args[1]})
	if anyBroken(minus) {
		return &broken{pos: c.pos}
	}

	args := append([]ast.Expr{c.args[0], done(minus)}, c.args[2:]...)

	return a.operationBuiltin(&builtinCall{name: c.name, pos: c.pos, args: args}, Add)
}
