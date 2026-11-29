package vaxfloat

import "math/big"

// A grid is the set of values a floating format holds, for rounding to it in
// any of math/big's rounding modes (Round rounds only as the VAX does, half
// away from zero; CVT$CONVERT_FLOAT can be asked for the others). Every
// format, the VAX's and the foreign ones, is described the same way: a
// value is 0.ddd...d times radix^E, with digits digits in the radix and the
// first of them not 0, and E from eMin to eMax. A format with denormals also
// holds values below radix^(eMin-1), as multiples of the least normal
// value's last place.
type grid struct {
	log2Radix int // 1 for a binary format, 4 for IBM's hexadecimal
	digits    int
	eMin      int
	eMax      int
	denormal  bool
}

// vaxGrid is format f's grid.
func vaxGrid(f Format) grid { return grid{1, int(f.Precision()), f.minExp(), f.maxExp(), false} }

// exponent returns E for x, which isn't zero: radix^(E-1) <= |x| < radix^E.
func (g grid) exponent(x *big.Float) int {
	e2 := x.MantExp(nil) // 2^(e2-1) <= |x| < 2^e2

	if g.log2Radix == 1 {
		return e2
	}

	// The least E with log2Radix*E >= e2.
	return floorDiv(e2+g.log2Radix-1, g.log2Radix)
}

// floorDiv is a/b rounded toward minus infinity, for b > 0.
func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}

	return q
}

// quantum returns the power of 2 of the last place of a value whose E is e.
func (g grid) quantum(e int) int {
	if g.denormal && e < g.eMin {
		e = g.eMin
	}

	return g.log2Radix * (e - g.digits)
}

// round rounds v to the grid in mode, once. It returns ErrOverflow and zero
// for a result past the largest value, and ErrUnderflow and zero for a nonzero
// v that rounds to zero or (in a format without denormals) to a value below
// the least.
func (g grid) round(v Value, mode big.RoundingMode) (Value, error) {
	if v.x == nil {
		return v, nil
	}

	q := g.quantum(g.exponent(v.x))

	n := roundInteger(v.x, -q, mode)
	if n.Sign() == 0 {
		return Value{}, ErrUnderflow
	}

	y := new(big.Float).SetPrec(uint(max(n.BitLen(), 1))).SetInt(n)
	y.SetMantExp(y, q)

	switch e := g.exponent(y); {
	case e > g.eMax:
		return Value{}, ErrOverflow
	case e < g.eMin && !g.denormal:
		return Value{}, ErrUnderflow
	}

	return Value{x: y}, nil
}

// digitsOf returns r's E and its digits as an unsigned integer: |r| divided
// by its last place (for a denormal, the least normal value's).
func (g grid) digitsOf(r Value) (int, *big.Int) {
	e := g.exponent(r.x)

	m := new(big.Float).SetMantExp(r.x, -g.quantum(e))
	m.Abs(m)

	sig, _ := m.Int(nil)

	return e, sig
}

// roundInteger returns x times 2^shift rounded to an integer in mode.
func roundInteger(x *big.Float, shift int, mode big.RoundingMode) *big.Int {
	k := new(big.Float).SetMantExp(x, shift) // exact: only the exponent changes

	r, _ := k.Rat(nil)
	num, den := r.Num(), r.Denom()

	n, rem := new(big.Int).QuoRem(num, den, new(big.Int)) // toward zero; rem has x's sign
	if rem.Sign() == 0 {
		return n
	}

	sign := int64(x.Sign())
	twice := new(big.Int).Abs(rem)
	twice.Lsh(twice, 1)
	half := twice.Cmp(den) // <0 below a half, 0 a tie, >0 above

	up := false // away from zero

	switch mode {
	case big.ToNearestEven:
		up = half > 0 || half == 0 && n.Bit(0) != 0
	case big.ToNearestAway:
		up = half >= 0
	case big.ToZero:
	case big.AwayFromZero:
		up = true
	case big.ToPositiveInf:
		up = sign > 0
	case big.ToNegativeInf:
		up = sign < 0
	}

	if up {
		n.Add(n, big.NewInt(sign))
	}

	return n
}

// RoundMode rounds v to format f in mode, where Round always rounds as the VAX
// does (big.ToNearestAway). Its errors are Round's.
func RoundMode(f Format, v Value, mode big.RoundingMode) (Value, error) {
	return vaxGrid(f).round(v, mode)
}

// PackMode is Pack, rounding in mode.
func PackMode(f Format, v Value, mode big.RoundingMode) (Bits, error) {
	r, err := RoundMode(f, v, mode)
	if err != nil {
		return Bits{}, err
	}

	return pack(f, r), nil
}

// Largest returns the bits of format f's largest value of the sign negative
// gives: every exponent and fraction bit set.
func Largest(f Format, negative bool) Bits {
	n := f.bits()
	if !negative {
		n--
	}

	hi, lo := mask128(n)

	return f.memory(hi, lo)
}
