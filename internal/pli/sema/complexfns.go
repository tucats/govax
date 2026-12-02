package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/source"
)

// The built-ins of complex values (IBM's, a govax extension:
// docs/planning/PHASE-136 - PLI COMPLEX.md, A.5):
//
//	COMPLEX(x,y), CPLX   x + y·i, x and y real, their common base and scale;
//	                     FIXED (min(31,max(p1-q1,p2-q2)+max(q1,q2)),max(q1,q2)),
//	                     FLOAT the longer precision
//	REAL(x), IMAG(x)     x's part, real, of x's base, scale, and precision; a
//	                     real x's real part is x and its imaginary part 0.
//	                     Both are pseudovariables of a complex reference too.
//	CONJG(x)             x with its imaginary part's sign reversed, complex
//	ABS(x)               the modulus, real: MTH$CABS and its kind (PLIGRTL's
//	                     PLIG$CHABS for H); a complex FIXED x's in FLOAT,
//	                     truncated to FIXED(min(31,p+1),q)
//	SQRT, EXP, LOG, SIN, COS of a complex x
//	                     MTHRTL's MTH$CSQRT and its kind (PLIG$CHSQRT ... for H)
//	TAN, SINH, COSH, TANH, ATAN, ATANH of a complex x
//	                     written from real functions and complex operations
//	                     (A.11's decision 4), the same for every format
//
// A complex FIXED argument of a mathematical built-in is made FLOAT of its
// own base and converted precision first, as a real FIXED one is
// (builtinmath.go). The complex functions of constants aren't folded.

// complexBuiltins are the built-ins only complex data has, by name.
var complexBuiltins map[string]func(*analyzer, *builtinCall) Expr

func init() {
	complexBuiltins = map[string]func(*analyzer, *builtinCall) Expr{
		"COMPLEX": (*analyzer).complexBuiltin,
		"REAL":    func(a *analyzer, c *builtinCall) Expr { return a.partBuiltin(c, false) },
		"IMAG":    func(a *analyzer, c *builtinCall) Expr { return a.partBuiltin(c, true) },
		"CONJG":   (*analyzer).conjgBuiltin,
	}
}

// complexMath are the mathematical built-ins that take a complex argument.
var complexMath = map[Fn]bool{
	FnSqrt: true, FnExp: true, FnLog: true, FnSin: true, FnCos: true,
	FnTan: true, FnSinh: true, FnCosh: true, FnTanh: true, FnAtan: true, FnAtanh: true,
}

// complexCalls are those MTHRTL computes, a ComplexOp's ComplexFn.
var complexCalls = map[Fn]bool{FnSqrt: true, FnExp: true, FnLog: true, FnSin: true, FnCos: true}

// numericArg analyzes a built-in's argument i, arithmetic or complex (a
// character string is converted as arithArg converts it).
func (a *analyzer) numericArg(c *builtinCall, i int) Expr {
	return a.numericOperand(a.expr(c.args[i]), "as "+c.name+"'s argument")
}

// complexBuiltin types COMPLEX(x,y).
func (a *analyzer) complexBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	args, good := a.arithArgs(c, 2)
	if !good {
		return &broken{pos: c.pos}
	}

	t, problem := arithResult(Add, args[0].Type(), args[1].Type(), a.gFloat)
	if problem != "" {
		a.report(problem, c.pos, c.name)

		return &broken{pos: c.pos}
	}

	if t.IsFixed() {
		// the sum's precision without its carry digit
		t = Fixed(t.Kind, min(MaxDecimal, t.Precision-1), t.Scale)
	}

	return a.pair(a.convertPart(args[0], t), a.convertPart(args[1], t), ComplexOf(t))
}

// partBuiltin types REAL(x), or with imag IMAG(x).
func (a *analyzer) partBuiltin(c *builtinCall, imag bool) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.numericArg(c, 0)
	if x.Type().Kind == Invalid {
		return x
	}

	re, im := a.parts(x)
	if imag {
		return im
	}

	return re
}

// conjgBuiltin types CONJG(x).
func (a *analyzer) conjgBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.numericArg(c, 0)
	if x.Type().Kind == Invalid {
		return x
	}

	re, im := a.parts(x)

	return a.pair(re, a.negate(im, c.pos), ComplexOf(x.Type().Real()))
}

// complexAbs is ABS(x) of a complex x: a BuiltinCall of FnAbs whose
// argument is complex FLOAT and whose type is its part type, which the IR
// computes by MTH$CABS's kind; a complex FIXED x's modulus is computed so
// in FLOAT of its base and precision, then truncated to FIXED(min(31,p+1),q).
func (a *analyzer) complexAbs(c *builtinCall, x Expr) Expr {
	part := x.Type().Real()
	t := floatResult(part, part, a.gFloat)
	z := a.asComplex(a.floatParts(x, t), ComplexOf(t))

	if z.Type().Kind == Invalid {
		return z
	}

	abs := &BuiltinCall{Fn: FnAbs, Args: []Expr{z}, T: t, Pos: c.pos}
	if part.IsFloat() {
		return abs
	}

	return &Convert{Operand: abs, T: Fixed(part.Kind, min(MaxDecimal, part.Precision+1), part.Scale)}
}

// complexMathBuiltin is the mathematical built-in fn of a complex x.
func (a *analyzer) complexMathBuiltin(c *builtinCall, fn Fn, x Expr) Expr {
	if !complexMath[fn] {
		a.report("COMPLEXUSE", x.Position(), "as an argument of "+c.name)

		return &broken{pos: c.pos}
	}

	part := x.Type().Real()
	t := floatResult(part, part, a.gFloat)
	z := a.asComplex(a.floatParts(x, t), ComplexOf(t))

	if z.Type().Kind == Invalid {
		return z
	}

	return a.complexFunction(c.pos, fn, z)
}

// complexFunction is the mathematical built-in fn of z, a complex FLOAT
// value (A.11's decision 4):
//
//	SINH(a,b) = (SINH a·COS b, COSH a·SIN b)
//	COSH(a,b) = (COSH a·COS b, SINH a·SIN b)
//	TAN(a,b)  = (SIN 2a, SINH 2b) / (COS 2a + COSH 2b)
//	TANH(a,b) = (SINH 2a, SIN 2b) / (COSH 2a + COS 2b)
//	ATANH(z)  = LOG((1+z)/(1-z))/2
//	ATAN(z)   = -i·ATANH(i·z)
//
// and MTHRTL's routine for the rest.
func (a *analyzer) complexFunction(pos source.Pos, fn Fn, z Expr) Expr {
	t := z.Type()
	part := t.Real()

	if complexCalls[fn] {
		return &ComplexOp{Op: ComplexFn, Fn: fn, Args: []Expr{z}, T: t, Pos: pos}
	}

	arith := func(op Op, l, r Expr) Expr { return a.arithmetic(pos, op, l, r) }
	math := func(fn Fn, x Expr) Expr { return a.realMath(pos, fn, x, part) }
	re, im := a.parts(z)
	re, im = reusable(re), reusable(im)

	switch fn {
	case FnSinh:
		return a.pair(arith(Mul, math(FnSinh, re), math(FnCos, im)), arith(Mul, math(FnCosh, re), math(FnSin, im)), t)
	case FnCosh:
		return a.pair(arith(Mul, math(FnCosh, re), math(FnCos, im)), arith(Mul, math(FnSinh, re), math(FnSin, im)), t)
	case FnTan, FnTanh:
		two, _ := a.convertConst(&Const{T: Decimal(1), Value: big.NewInt(2), Pos: pos}, part)
		a2 := reusable(arith(Mul, two, re))
		b2 := reusable(arith(Mul, two, im))

		if fn == FnTan {
			den := reusable(arith(Add, math(FnCos, a2), math(FnCosh, b2)))

			return a.pair(arith(Div, math(FnSin, a2), den), arith(Div, math(FnSinh, b2), den), t)
		}

		den := reusable(arith(Add, math(FnCosh, a2), math(FnCos, b2)))

		return a.pair(arith(Div, math(FnSinh, a2), den), arith(Div, math(FnSin, b2), den), t)
	case FnAtanh:
		return a.complexAtanh(pos, a.pair(re, im, t))
	}

	// ATAN: -i·ATANH(i·z), i·(a,b) being (-b,a) and -i·(p,q) (q,-p).
	w := a.complexAtanh(pos, a.pair(a.negate(im, pos), re, t))
	p, q := a.parts(w)

	return a.pair(q, a.negate(p, pos), t)
}

// complexAtanh is ATANH(z) of a complex FLOAT z: LOG((1+z)/(1-z))/2.
func (a *analyzer) complexAtanh(pos source.Pos, z Expr) Expr {
	t := z.Type()
	one, _ := a.convertConst(&Const{T: Decimal(1), Value: big.NewInt(1), Pos: pos}, t.Real())
	two, _ := a.convertConst(&Const{T: Decimal(1), Value: big.NewInt(2), Pos: pos}, t.Real())

	quotient := a.arithmetic(pos, Div, a.arithmetic(pos, Add, one, z), a.arithmetic(pos, Sub, one, z))
	if quotient.Type().Kind == Invalid {
		return quotient
	}

	log := &ComplexOp{Op: ComplexFn, Fn: FnLog, Args: []Expr{a.asComplex(quotient, t)}, T: t, Pos: pos}

	return a.arithmetic(pos, Div, log, two)
}

// realMath is the mathematical built-in fn of x, a real FLOAT value of type
// t: folded when x is a constant and the routine would give a value,
// else a BuiltinCall.
func (a *analyzer) realMath(pos source.Pos, fn Fn, x Expr, t Type) Expr {
	args := []Expr{x}

	if folded := foldMath(&builtinCall{pos: pos}, fn, args, t); folded != nil {
		return folded
	}

	return &BuiltinCall{Fn: fn, Args: args, T: t, Pos: pos}
}

// varTarget is a reference a pseudovariable assigns through, and its
// variable.
type varTarget struct {
	sym  *Symbol
	expr Expr
}

// partTarget is the complex variable or element REAL(x) = or IMAG(x) =
// assigns a part of (x perhaps Shared, its subscripts calling a function),
// nil for anything else.
func partTarget(of Expr) *varTarget {
	if s, ok := of.(*Shared); ok {
		of = s.Of
	}

	switch r := of.(type) {
	case *Ref:
		return &varTarget{r.Sym, r}
	case *Elem:
		return &varTarget{r.Sym, r}
	}

	return nil
}
