package sema

import (
	"errors"
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Arithmetic constants, and what the compiler computes with them (Phase
// 123's A.3).
//
// A FIXED constant is held as a scaled integer: its Value v means v·10⁻ᵠ
// for FIXED DECIMAL(p,q), v·2⁻ᵠ for FIXED BINARY(p,q), q the type's Scale.
// So 3.25 is FIXED DECIMAL(3,2) with Value 325, as its packed form holds
// it. A FLOAT constant is a vaxfloat.Value. One the program wrote (Exact
// set) is held exactly as its decimal text says, to 1,024 bits, and is
// rounded only when it is used: to the format its context needs, once
// (8.2.3.3: "The target type for the conversion depends on the context"),
// or to its own type's format where it stands alone. So X = 0.1E0, X FLOAT
// BINARY(53), gives X the D_floating value nearest 0.1, not F's widened.
// A folded FLOAT value is already rounded to its type's format, as the CPU
// would have it, and isn't Exact.

// number types an arithmetic constant (8.2.2.1, 8.2.3.1): FIXED DECIMAL of
// its digits, as many after the point as written, or FLOAT DECIMAL of its
// mantissa's digits. 101B is no VAX-11 PL/I constant (8.2.1, Phase 120's
// review).
func (a *analyzer) number(t lex.Token) Expr {
	switch {
	case t.Kind == lex.BinaryNumber:
		a.report("NOBINCONST", t.Pos, t.Text)
	case t.Kind == lex.HexNumber:
		// IBM's 'h...'XN: FIXED BINARY(31), the lexer's value.
		v, _ := new(big.Int).SetString(t.Value, 10)

		return &Const{T: Binary(MaxBinary), Value: v, Pos: t.Pos}
	case t.Kind == lex.Float:
		return a.floatNumber(t)
	case t.Precision > MaxDecimal:
		a.report("CONSTBIG", t.Pos, t.Text, MaxDecimal)
	default:
		digits := strings.Replace(t.Value, ".", "", 1)
		v, _ := new(big.Int).SetString(digits, 10)

		return &Const{T: Fixed(FixedDecimal, t.Precision, t.Scale), Value: v, Pos: t.Pos}
	}

	return &broken{pos: t.Pos}
}

// floatNumber types a floating-point constant: FLOAT DECIMAL(p), p the
// mantissa's digits, at most 34, its exponent one to five digits (8.2.3.1).
func (a *analyzer) floatNumber(t lex.Token) Expr {
	_, exponent, _ := strings.Cut(t.Value, "E")
	exponent = strings.TrimLeft(exponent, "+-")

	switch {
	case t.Precision > MaxFloatDecimal:
		a.report("FLOATDIGITS", t.Pos, t.Text, MaxFloatDecimal)
	case len(exponent) > 5:
		a.report("FLOATEXP", t.Pos, t.Text)
	default:
		v, err := vaxfloat.Parse(t.Value)
		if err != nil {
			a.report("FLOATEXP", t.Pos, t.Text)

			break
		}

		p := min(t.Precision, floatLimit(false, a.gFloat))

		c := &Const{T: Float(FloatDecimal, max(p, 1), a.gFloat), Float: v, Exact: true, Pos: t.Pos}

		// A value no format can hold is reported now, as its own type.
		if _, err := vaxfloat.Round(c.T.Format, v); errors.Is(err, vaxfloat.ErrOverflow) {
			a.report("CONSTOVERFLOW", t.Pos, t.Text, c.T.String())

			break
		}

		return c
	}

	return &broken{pos: t.Pos}
}

// Rat is an arithmetic constant's value, exactly.
func (c *Const) Rat() *big.Rat {
	if c.T.IsFloat() {
		return c.Float.Rat()
	}

	r := new(big.Rat).SetInt(c.Value)

	return r.Mul(r, scaling(c.T, -c.T.Scale))
}

// scaling is base^n, base 2 for a binary type and 10 for a decimal one.
func scaling(t Type, n int) *big.Rat {
	base := big.NewInt(10)
	if t.IsBinary() {
		base = big.NewInt(2)
	}

	p := new(big.Int).Exp(base, big.NewInt(int64(abs(n))), nil)
	if n < 0 {
		return new(big.Rat).SetFrac(big.NewInt(1), p)
	}

	return new(big.Rat).SetInt(p)
}

// abs is |n|.
func abs(n int) int {
	if n < 0 {
		return -n
	}

	return n
}

// scaled is r as a FIXED type t holds it: r·baseᵠ, its excess fractional
// digits truncated toward zero, as every assignment to a FIXED target
// truncates them (A.1.1).
func scaled(r *big.Rat, t Type) *big.Int {
	s := new(big.Rat).Mul(r, scaling(t, t.Scale))

	return new(big.Int).Quo(s.Num(), s.Denom())
}

// fitsFixed reports whether a scaled value v fits FIXED type t: a decimal
// one in its p digits (A.1.1: FIXEDOVERFLOW when "the source value has a
// larger number of integral digits than are specified"), a binary one in
// its storage (A.1.1's other sentence; Phase 120's A.3.4).
func fitsFixed(v *big.Int, t Type) bool {
	if t.Kind == FixedBinary {
		return fitsStorage(v, t)
	}

	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(t.Precision)), nil)

	return new(big.Int).Abs(v).Cmp(limit) < 0
}

// floatOf is an arithmetic constant's value in FLOAT format f: an exact one
// rounded once, a folded FLOAT one as it is if f is its format.
func floatOf(c *Const, f vaxfloat.Format) (vaxfloat.Value, error) {
	if c.T.IsFloat() && !c.Exact && c.T.Format == f {
		return c.Float, nil
	}

	v := c.Float
	if !c.T.IsFloat() {
		v = vaxfloat.FromRat(c.Rat())
	}

	return vaxfloat.Round(f, v)
}

// convertConst is an arithmetic constant converted, now, to arithmetic
// type to, as A.1.1 converts it at run time: to FIXED, its fractional digits
// past the target's truncated, an integral part too big CONSTRANGE; to
// FLOAT, rounded, too big CONSTOVERFLOW, too small zero with
// CONSTUNDERFLOW. ok is false only when it was reported as an error.
func (a *analyzer) convertConst(c *Const, to Type) (*Const, bool) {
	if to.IsFloat() {
		v, err := floatOf(c, to.Format)

		switch {
		case errors.Is(err, vaxfloat.ErrOverflow):
			a.report("CONSTOVERFLOW", c.Pos, c.Literal(), to.String())

			return c, false
		case errors.Is(err, vaxfloat.ErrUnderflow):
			a.report("CONSTUNDERFLOW", c.Pos, c.Literal(), to.String())
		}

		return &Const{T: to, Float: v, Pos: c.Pos, Converted: true}, true
	}

	v := scaled(c.Rat(), to)
	if !fitsFixed(v, to) {
		a.report("CONSTRANGE", c.Pos, c.Literal(), to.String())

		return c, false
	}

	return &Const{T: to, Value: v, Pos: c.Pos, Converted: true}, true
}

// fold computes left op right for two arithmetic constants, as the compiler
// must, in their derived type t: exactly for FIXED, the result truncated to
// t's scale (a division too, as DIVP truncates), too large for t's
// precision CONSTOVERFLOW (FIXEDOVERFLOW at run time); for FLOAT, each
// operand rounded to t's format and the operation done there, rounding
// once, as the CPU does it (PHASE-119's Decision 7).
func (a *analyzer) fold(pos source.Pos, op Op, left, right *Const, t Type) Expr {
	at := left.Pos

	if t.IsFloat() {
		return a.foldFloat(pos, op, left, right, t)
	}

	l, r := left.Rat(), right.Rat()
	v := new(big.Rat)

	switch op {
	case Add:
		v.Add(l, r)
	case Sub:
		v.Sub(l, r)
	case Mul:
		v.Mul(l, r)
	case Div:
		if r.Sign() == 0 {
			a.report("CONSTZERODIV", pos)

			return &broken{pos: at}
		}

		v.Quo(l, r)
	}

	n := scaled(v, t)
	if !fitsFixed(n, t) {
		a.report("CONSTOVERFLOW", pos, literal(new(big.Rat).Set(v), t), t.String())

		return &broken{pos: at}
	}

	return &Const{T: t, Value: n, Pos: at}
}

// foldFloat is fold for a FLOAT result.
func (a *analyzer) foldFloat(pos source.Pos, op Op, left, right *Const, t Type) Expr {
	at := left.Pos
	f := t.Format

	l, err1 := floatOf(left, f)
	r, err2 := floatOf(right, f)

	if err := errors.Join(err1, err2); errors.Is(err, vaxfloat.ErrOverflow) {
		a.report("CONSTOVERFLOW", pos, "an operand", t.String())

		return &broken{pos: at}
	}

	var v vaxfloat.Value

	var err error

	switch op {
	case Add:
		v, err = vaxfloat.Add(f, l, r)
	case Sub:
		v, err = vaxfloat.Sub(f, l, r)
	case Mul:
		v, err = vaxfloat.Mul(f, l, r)
	case Div:
		v, err = vaxfloat.Div(f, l, r)
	}

	switch {
	case errors.Is(err, vaxfloat.ErrDivideByZero):
		a.report("CONSTZERODIV", pos)

		return &broken{pos: at}
	case errors.Is(err, vaxfloat.ErrOverflow):
		a.report("CONSTOVERFLOW", pos, "the result", t.String())

		return &broken{pos: at}
	case errors.Is(err, vaxfloat.ErrUnderflow):
		a.report("CONSTUNDERFLOW", pos, "the result", t.String())
	}

	return &Const{T: t, Float: v, Pos: at}
}

// negate is -c, a constant of any arithmetic type.
func negate(c *Const, pos source.Pos) *Const {
	n := *c
	n.Pos = pos

	if c.T.IsFloat() {
		n.Float = c.Float.Neg()
	} else {
		n.Value = new(big.Int).Neg(c.Value)
	}

	return &n
}

// Literal is an arithmetic constant's value as PL/I would write it, for
// messages and the dump: 3.25, -0.0625, 1.5E+03.
func (c *Const) Literal() string {
	if c.T.IsFloat() {
		return c.Float.Text('E', max(c.T.DecimalPrecision()-1, 0))
	}

	return literal(c.Rat(), c.T)
}

// literal is a FIXED value r as FIXED type t would show it: a decimal one
// with its q fractional digits; a binary one with as many digits as its
// fraction needs (⌈q·log₁₀2⌉ is at most q, and 2⁻ᵠ has exactly q).
func literal(r *big.Rat, t Type) string {
	digits := max(t.Scale, 0)

	return r.FloatString(digits)
}

// True reports whether a bit-string constant is true as a test: whether
// any of its bits is 1 (14.4).
func (c *Const) True() bool {
	return strings.ContainsRune(c.Text, '1')
}
