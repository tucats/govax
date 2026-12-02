package sema

import (
	"github.com/tucats/govax/internal/mthrtl/mthfn"
	"github.com/tucats/govax/internal/vaxfloat"
)

// The mathematical built-in functions (PHASE-123's A.10, the 1983 manual's
// chapter 19): ACOS, ASIN, ATAN, ATAND, ATANH, COS, COSD, COSH, EXP, LOG,
// LOG10, LOG2, SIN, SIND, SINH, SQRT, TAN, TAND, TANH, each "computed in
// floating point". The argument is converted to FLOAT of its own base and
// its converted precision (A.5), and the result is that type (IBM's rule):
//
//	SQRT(X)   X FLOAT BINARY(24)        FLOAT BINARY(24), F_floating
//	SQRT(J)   J FIXED BINARY(31)        FLOAT BINARY(31), D_floating
//	SQRT(D)   D FIXED DECIMAL(7,2)      FLOAT DECIMAL(7), F_floating
//	SQRT(2)   a FIXED DECIMAL(1) constant   FLOAT DECIMAL(1), F_floating
//
// which is floatResult of the argument with itself. ATAN(y,x) and
// ATAND(y,x), the angle of the point (x,y), take the derived FLOAT type of
// both arguments, as + would (floatResult again).
//
// Each is MTHRTL's routine of the result's format, which the IR calls
// (lowerbuiltin.go). A function of constant arguments is folded with the
// routine's own arithmetic (internal/mthrtl/mthfn), so the folded value is
// the routine's to the bit, but only when the routine would return it
// without a condition: SQRT(-1E0), LOG(0E0), an EXP too large for its
// format, or one too small (an underflow) are left to the routine at run
// time, so that a constant argument fails as a variable would (unconfirmed:
// the manual doesn't say whether a compiler reports these).

// mathFunctions are the mathematical built-ins of one argument, by name,
// with the function each computes: the routine family of the same name
// (LOG is MTH$ALOG's, MTH$DLOG's, ...).
var mathFunctions = map[string]struct {
	fn Fn
	f  mthfn.Function
}{
	"ACOS": {FnAcos, mthfn.Acos}, "ASIN": {FnAsin, mthfn.Asin}, "ATAN": {FnAtan, mthfn.Atan},
	"ATAND": {FnAtand, mthfn.AtanD}, "ATANH": {FnAtanh, mthfn.Atanh},
	"COS": {FnCos, mthfn.Cos}, "COSD": {FnCosd, mthfn.CosD}, "COSH": {FnCosh, mthfn.Cosh},
	"EXP": {FnExp, mthfn.Exp}, "LOG": {FnLog, mthfn.Log}, "LOG10": {FnLog10, mthfn.Log10},
	"LOG2": {FnLog2, mthfn.Log2}, "SIN": {FnSin, mthfn.Sin}, "SIND": {FnSind, mthfn.SinD},
	"SINH": {FnSinh, mthfn.Sinh}, "SQRT": {FnSqrt, mthfn.Sqrt}, "TAN": {FnTan, mthfn.Tan},
	"TAND": {FnTand, mthfn.TanD}, "TANH": {FnTanh, mthfn.Tanh},
}

// angleFunctions are the two-argument forms, ATAN(y,x) and ATAND(y,x): MTHRTL's
// ATAN2 and ATAND2 families.
var angleFunctions = map[Fn]mthfn.BinaryFunction{
	FnAtan:  mthfn.Atan2,
	FnAtand: mthfn.Atan2D,
}

// mathBuiltin types a mathematical built-in, fn being which.
func (a *analyzer) mathBuiltin(c *builtinCall, fn Fn) Expr {
	most := 1
	if angleFunctions[fn] != nil {
		most = 2
	}

	if !a.argCount(c, 1, most) {
		return &broken{pos: c.pos}
	}

	// A complex argument (IBM's, a govax extension: complexfns.go).
	first := a.numericArg(c, 0)
	if first.Type().IsComplex() {
		if len(c.args) > 1 {
			a.report("COMPLEXUSE", first.Position(), "as an argument of "+c.name+" with two arguments")

			return &broken{pos: c.pos}
		}

		return a.complexMathBuiltin(c, fn, first)
	}

	args := []Expr{first}
	good := first.Type().Kind != Invalid

	for i := 1; i < len(c.args); i++ {
		args = append(args, a.arithArg(c, i))
		good = good && args[i].Type().Kind != Invalid
	}

	if !good {
		return &broken{pos: c.pos}
	}

	t := floatResult(args[0].Type(), args[len(args)-1].Type(), a.gFloat)

	for i, x := range args {
		args[i] = a.toFloat(x, t)
		if args[i].Type().Kind == Invalid {
			return &broken{pos: c.pos}
		}
	}

	if folded := foldMath(c, fn, args, t); folded != nil {
		return folded
	}

	return &BuiltinCall{Fn: fn, Args: args, T: t, Pos: c.pos}
}

// foldMath is a mathematical built-in of FLOAT type t whose arguments are all
// constants, computed as its routine would compute it; nil when an argument
// isn't a constant or the routine would signal a condition.
func foldMath(c *builtinCall, fn Fn, args []Expr, t Type) Expr {
	values := make([]vaxfloat.Value, len(args))

	for i, x := range args {
		k, ok := x.(*Const)
		if !ok {
			return nil
		}

		v, err := floatOf(k, t.Format)
		if err != nil {
			return nil
		}

		values[i] = v
	}

	var (
		v   vaxfloat.Value
		err error
	)

	if len(values) == 2 {
		v, err = angleFunctions[fn](t.Format, values[0], values[1])
	} else {
		v, err = mathFunctions[fn.String()].f(t.Format, values[0])
	}

	if err != nil {
		return nil
	}

	return &Const{T: t, Float: v, Pos: c.pos}
}
