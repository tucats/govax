package sema

import (
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Exponentiation, x ** y (PHASE-123's A.6).
//
// 12.4.1 says only that "exponential operations are performed in a data
// type that is based on the derived type of the operands", so the rules are
// IBM's special cases (its Table 30), which the review accepted:
//
//	x ** y                                         result                computed
//	A: FIXED DEC(p1,q1) ** n, p = (p1+1)·n−1 ≤ 31   FIXED DEC(p, q1·n)    multiplications
//	B: FIXED BIN(p1,q1) ** n, p ≤ 31                FIXED BIN(p, q1·n)    multiplications
//	C: FLOAT(p1) ** FIXED(p2,0)                     FLOAT(p1)             OTS$POWxJ
//	any other                                       FLOAT, Table 25       OTS$POWxx, or POWxJ
//
// where n is an unsigned integer constant of at least 1. "Any other" is
// done in the FLOAT type both operands would derive for +, the larger
// precision in the derived base (floatResult); there an integer exponent
// is still passed as an integer, so I**J, both FIXED BINARY(31), is FLOAT
// BINARY(31), D, by OTS$POWDJ (case C once I is converted), and only a
// FLOAT or scaled exponent takes OTS$POWDD.
//
// Cases A and B are written as the products themselves, by squaring, in
// vaxfloat.PowerBySquaring's order: X**3 is X * (X*X), X**4 (X*X) * (X*X).
// The multiplication rule (arith.go, 1+p1+p2 digits, q1+q2 of them
// fractional) gives each product of X**i and X**j exactly (p1+1)·(i+j)−1
// digits, so the last one has case A's or B's type, and none on the way
// passes 31: the result is exact, and only a binary variable holding more
// than its precision (allowed: its storage judges it) can overflow. Each
// factor is X's expression again, computed again, unless it has a function
// reference in it: then it is Shared, computed once and read by each
// factor, so that F(X)**3 calls F once. X**0, and an exponent
// past 31 digits' room, are no case A or B: they are FLOAT (unconfirmed).
//
// Two constants are folded when the exponent is an integer, as the
// OTS$POWxJ routines would compute them (PowerBySquaring, each product
// rounded to the format), but only if nothing on the way overflows,
// underflows, or divides by zero, and the base isn't 0 to a power of 0 or
// less: those are left to the routine at run time, so that a constant
// expression fails as the same expression of variables would. A FLOAT
// exponent's power, exp(y·ln x), isn't folded.

// power types left ** right. opPos is where the operator stands.
func (a *analyzer) power(opPos source.Pos, left, right Expr) Expr {
	pos := left.Position()
	left, right = a.numericOperand(left, "as an operand of **"), a.numericOperand(right, "as an operand of **")
	lt, rt := left.Type(), right.Type()

	if lt.Kind == Invalid || rt.Kind == Invalid {
		return &broken{pos: pos}
	}

	if lt.IsComplex() || rt.IsComplex() {
		return a.complexPower(opPos, left, right)
	}

	if n, ok := powerCount(right); ok && lt.IsFixed() && (lt.Precision+1)*n-1 <= MaxDecimal {
		return a.products(opPos, left, n)
	}

	t := lt
	if !lt.IsFloat() || !rt.IsInteger() {
		t = floatResult(lt, rt, a.gFloat)
	}

	base := a.toFloat(left, t)

	exponent := right
	if rt.IsInteger() {
		if rt.Kind == FixedDecimal {
			exponent = a.toBinary(right)
		}
	} else {
		exponent = a.toFloat(right, t)
	}

	if base.Type().Kind == Invalid || exponent.Type().Kind == Invalid {
		return &broken{pos: pos}
	}

	if folded := foldPower(base, exponent, t); folded != nil {
		return folded
	}

	return &Power{Base: base, Exponent: exponent, T: t}
}

// powerCount is an exponent's n for cases A and B: an integer constant of
// at least 1 written without a sign (a negated one is negative), small
// enough that a one-digit base's power has at most 31 digits.
func powerCount(e Expr) (int, bool) {
	c, ok := e.(*Const)
	if !ok || c.T.Kind != FixedDecimal || c.T.Scale != 0 || !c.Value.IsInt64() {
		return 0, false
	}

	n := c.Value.Int64()
	if n < 1 || n > (MaxDecimal+1)/2 {
		return 0, false
	}

	return int(n), true
}

// products is x ** n as its products, by squaring (cases A and B).
func (a *analyzer) products(opPos source.Pos, x Expr, n int) Expr {
	var result Expr

	// F(X)**3 calls F once: its value is held, and each factor reads it.
	if n > 1 && hasCall(x) {
		x = &Shared{Of: x}
	}

	square := x

	for count := n; count > 0; {
		if count&1 != 0 {
			if result == nil {
				result = square
			} else {
				result = a.arithmetic(opPos, Mul, result, square)
			}
		}

		if count >>= 1; count > 0 {
			square = a.arithmetic(opPos, Mul, square, square)
		}
	}

	return result
}

// foldPower is base ** exponent of FLOAT type t, both constants and the
// exponent an integer, as OTS$POWxJ computes it; nil when it isn't to be
// folded.
func foldPower(base, exponent Expr, t Type) Expr {
	b, ok1 := base.(*Const)
	e, ok2 := exponent.(*Const)

	if !ok1 || !ok2 || !e.T.IsInteger() {
		return nil
	}

	n := e.Rat().Num()
	if !n.IsInt64() {
		return nil
	}

	f := t.Format

	x, err := floatOf(b, f)
	if err != nil || x.IsZero() && n.Sign() <= 0 {
		return nil
	}

	mul := func(l, r vaxfloat.Value) (vaxfloat.Value, error) { return vaxfloat.Mul(f, l, r) }
	div := func(l, r vaxfloat.Value) (vaxfloat.Value, error) { return vaxfloat.Div(f, l, r) }

	v, err := vaxfloat.PowerBySquaring(x, vaxfloat.FromInt(1), n.Int64(), mul, div)
	if err != nil {
		return nil
	}

	return &Const{T: t, Float: v, Pos: b.Pos}
}
