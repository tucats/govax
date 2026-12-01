// Package mthtest is what the tests of mthfn and of MTHRTL (internal/mthrtl)
// share: the reference functions, computed by other means than the engine's
// and at far more bits than any format needs, random arguments of each
// format, and the checks of a result against a reference.
package mthtest

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/vaxfloat"
)

// The references' precisions.
const (
	// TrigReferenceBits is the trigonometric references' precision.
	TrigReferenceBits = 1024

	// PiReferenceBits is enough for H_floating's largest angles and all the
	// reference's bits left over.
	PiReferenceBits = 18000

	// ReferenceTinyExponent is the exponent below which a hyperbolic
	// reference is the first terms of its power series: a difference of
	// exponentials cancels about as many bits as x is below 1.
	ReferenceTinyExponent = -64
)

// The floating formats, for tests that run in all of them.
var AllFormats = []vaxfloat.Format{vaxfloat.F, vaxfloat.D, vaxfloat.G, vaxfloat.H}

// Decimal is a long decimal number, as a big.Float.
func Decimal(t *testing.T, s string) *big.Float {
	t.Helper()

	x, _, err := big.ParseFloat(s, 10, 1024, big.ToNearestEven)
	if err != nil {
		t.Fatal(err)
	}

	return x
}

// CloseTo reports whether x and y differ by less than 2^-bits, relative to y.
func CloseTo(x, y *big.Float, bits int) bool {
	difference := newFloat(2048).Sub(x, y)

	return difference.Sign() == 0 || difference.MantExp(nil) < y.MantExp(nil)-bits
}

// Value is a decimal number rounded to f.
func Value(t *testing.T, f vaxfloat.Format, s string) vaxfloat.Value {
	t.Helper()

	x, err := vaxfloat.Parse(s)
	if err != nil {
		t.Fatal(err)
	}

	v, err := vaxfloat.Round(f, x)
	if err != nil {
		t.Fatalf("%s in %v: %v", s, f, err)
	}

	return v
}

// ReferenceBits is the exponential and logarithm references' precision.
const ReferenceBits = 512

// ReferenceExp is e to the x by its Taylor series, at ReferenceBits.
func ReferenceExp(x *big.Float) *big.Float {
	const halvings = 24

	z := newFloat(ReferenceBits).Set(x)
	z.SetMantExp(z, -halvings)

	sum := newFloat(ReferenceBits).SetInt64(1)
	term := newFloat(ReferenceBits).SetInt64(1)

	for j := int64(1); j < 200; j++ {
		term.Mul(term, z)
		term.Quo(term, newFloat(ReferenceBits).SetInt64(j))
		sum.Add(sum, term)
	}

	for range halvings {
		sum.Mul(sum, sum)
	}

	return sum
}

// ReferenceLog is the natural logarithm of x, at ReferenceBits.
func ReferenceLog(x *big.Float) *big.Float {
	// The start is x's exponent times ln 2, with a float64 for the fraction.
	m := new(big.Float)
	n := x.MantExp(m)
	fraction, _ := m.Float64()
	y := newFloat(ReferenceBits).SetFloat64(float64(n)*0.693147180559945 + 1.4*(fraction-0.75))

	// y += 2 * (x - e^y) / (x + e^y): the error cubes each time.
	for range 8 {
		e := ReferenceExp(y)
		difference := newFloat(ReferenceBits).Sub(x, e)
		sum := newFloat(ReferenceBits).Add(x, e)
		step := newFloat(ReferenceBits).Quo(difference, sum)
		y.Add(y, step.Mul(step, big.NewFloat(2)))
	}

	return y
}

// RandomValue returns a value of format f with random fraction bits, in
// [2^(exponent-1), 2^exponent), of either sign if signed.
func RandomValue(rng *rand.Rand, f vaxfloat.Format, exponent int, signed bool) vaxfloat.Value {
	mantissa := new(big.Int).SetBit(new(big.Int), int(f.Precision())-1, 1)

	for i := 0; i < int(f.Precision())-1; i++ {
		mantissa.SetBit(mantissa, i, rng.UintN(2))
	}

	x := new(big.Float).SetInt(mantissa)
	x.SetMantExp(x, exponent-int(f.Precision()))

	if signed && rng.UintN(2) == 0 {
		x.Neg(x)
	}

	return vaxfloat.FromBig(x)
}

// FormatExponents are the range of a format's exponents, as a value's
// MantExp reports them: the values run from 2^(low-1) to just under 2^high.
func FormatExponents(f vaxfloat.Format) (low, high int) {
	switch f {
	case vaxfloat.G:
		return -1023, 1023
	case vaxfloat.H:
		return -16383, 16383
	default:
		return -127, 127
	}
}

// ExpectRounded compares a function's result with the reference's, rounded
// to f once. They must be the same value: the engine's result differs only
// where the true value lies within 2^-40 of an ulp of a rounding boundary,
// which these seeded runs don't reach.
func ExpectRounded(t *testing.T, name string, f vaxfloat.Format, x, got vaxfloat.Value, err error, reference *big.Float) {
	t.Helper()

	want, werr := vaxfloat.Round(f, vaxfloat.FromBig(reference))

	if !errors.Is(err, werr) {
		t.Errorf("%s %v(%s): error %v, want %v", name, f, x, err, werr)
	} else if got.Cmp(want) != 0 {
		t.Errorf("%s %v(%s) = %s, want %s", name, f, x, got, want)
	}
}

// ReferenceSinCos reduces x by 2*pi at pi's whole length and sums what's left.
func ReferenceSinCos(x *big.Float) (sine, cosine *big.Float) {
	if new(big.Float).Abs(x).Cmp(big.NewFloat(6)) < 0 {
		return ReferenceTaylor(x)
	}

	w := uint(PiReferenceBits)
	twoPi := newFloat(w).Set(ReferencePi())
	twoPi.SetMantExp(twoPi, 1)

	q := newFloat(w).Quo(x, twoPi)
	n, _ := q.Int(nil)

	r := newFloat(w).Mul(newFloat(w).SetInt(n), twoPi)
	r.Sub(x, r)

	return ReferenceTaylor(r)
}

// ReferenceAtan solves tan y = x: y gains the angle whose tangent is
// (x - tan y) / (1 + x tan y), which is the error, to within its cube.
func ReferenceAtan(x *big.Float) *big.Float {
	w := uint(TrigReferenceBits)
	f, _ := x.Float64()

	y := newFloat(w).SetFloat64(math.Atan(f))

	for range 5 {
		s, c := ReferenceTaylor(y)
		number := newFloat(w).Sub(newFloat(w).Mul(x, c), s)
		denominator := newFloat(w).Add(c, newFloat(w).Mul(x, s))
		y.Add(y, number.Quo(number, denominator))
	}

	return y
}

// HalfReferencePi is pi/2 at the reference's length.
func HalfReferencePi() *big.Float {
	half := newFloat(PiReferenceBits).Set(ReferencePi())

	return half.SetMantExp(half, -1)
}

// Smallest is format f's smallest value: 2^-128, 2^-1024, or 2^-16384.
func Smallest(f vaxfloat.Format) vaxfloat.Value {
	low, _ := FormatExponents(f)

	return vaxfloat.FromBig(new(big.Float).SetMantExp(big.NewFloat(1), low-1))
}

// ReferenceRounded is a reference value x rounded to format f, which must
// be in f's range.
func ReferenceRounded(t *testing.T, f vaxfloat.Format, x *big.Float) vaxfloat.Value {
	t.Helper()

	v, err := vaxfloat.Round(f, vaxfloat.FromBig(x))
	if err != nil {
		t.Fatal(err)
	}

	return v
}

// ReferenceSinh is the hyperbolic sine of x by its definition.
func ReferenceSinh(x *big.Float) *big.Float {
	if x.Sign() != 0 && x.MantExp(nil) < ReferenceTinyExponent {
		return ReferencePolynomial(x, big.NewRat(1, 6), big.NewRat(1, 120))
	}

	e := ReferenceExp(x)
	difference := newFloat(ReferenceBits).Sub(e, newFloat(ReferenceBits).Quo(big.NewFloat(1), e))

	return difference.SetMantExp(difference, -1)
}

// ReferenceCosh is the hyperbolic cosine of x by its definition.
func ReferenceCosh(x *big.Float) *big.Float {
	e := ReferenceExp(x)
	sum := newFloat(ReferenceBits).Add(e, newFloat(ReferenceBits).Quo(big.NewFloat(1), e))

	return sum.SetMantExp(sum, -1)
}

// ReferenceAtan2 adds pi to the arc tangent of the quotient, at the reference's
// length, and gives the cases the code doesn't divide for their answers. The
// test's known values check the rule itself.
func ReferenceAtan2(y, x *big.Float) *big.Float {
	w := uint(TrigReferenceBits)
	half := newFloat(w).Set(ReferencePi())
	half.SetMantExp(half, -1)

	if x.Sign() == 0 {
		if y.Signbit() {
			half.Neg(half)
		}

		return half
	}

	angle := ReferenceAtan(newFloat(w).Quo(y, x))

	if x.Signbit() {
		whole := half.SetMantExp(half, 1)
		if y.Signbit() {
			whole.Neg(whole)
		}

		angle.Add(angle, whole)
	}

	return angle
}

// ReferencePi is pi by the Gauss-Legendre iteration, each step doubling its
// correct digits, made once since it's long.
var ReferencePi = sync.OnceValue(func() *big.Float {
	w := uint(PiReferenceBits + 64)
	a := newFloat(w).SetInt64(1)
	b := newFloat(w).Quo(a, newFloat(w).Sqrt(newFloat(w).SetInt64(2)))
	t := newFloat(w).Quo(a, newFloat(w).SetInt64(4))
	p := newFloat(w).SetInt64(1)

	for range 16 {
		next := newFloat(w).Add(a, b)
		next.SetMantExp(next, -1)

		difference := newFloat(w).Sub(a, next)
		difference.Mul(difference, difference)
		t.Sub(t, difference.Mul(difference, p))

		b.Sqrt(newFloat(w).Mul(a, b))
		a = next
		p.SetMantExp(p, 1)
	}

	sum := newFloat(w).Add(a, b)
	sum.Mul(sum, sum)
	t.SetMantExp(t, 2)

	return sum.Quo(sum, t)
})

// ReferenceTaylor sums sin and cos of r directly, for any r of moderate size.
// A tiny r's sine is good relative to r: the sum starts from r itself, and
// stops relative to it too.
func ReferenceTaylor(r *big.Float) (sine, cosine *big.Float) {
	w := uint(TrigReferenceBits)
	sine = newFloat(w).Set(r)
	cosine = newFloat(w).SetInt64(1)

	if r.Sign() == 0 {
		return sine, cosine
	}

	Smallest := min(r.MantExp(nil), 0) - int(w) - 8
	term := newFloat(w).Set(r)

	for k := int64(2); ; k++ {
		term.Mul(term, r)
		term.Quo(term, newFloat(w).SetInt64(k))

		// Past k = r the terms only fall.
		if k > 16 && (term.Sign() == 0 || term.MantExp(nil) < Smallest) {
			return sine, cosine
		}

		switch k % 4 {
		case 0:
			cosine.Add(cosine, term)
		case 1:
			sine.Add(sine, term)
		case 2:
			cosine.Sub(cosine, term)
		case 3:
			sine.Sub(sine, term)
		}
	}
}

// ReferencePolynomial is x + a * x^3 + b * x^5.
func ReferencePolynomial(x *big.Float, a, b *big.Rat) *big.Float {
	cube := newFloat(ReferenceBits).Mul(x, newFloat(ReferenceBits).Mul(x, x))
	fifth := newFloat(ReferenceBits).Mul(cube, newFloat(ReferenceBits).Mul(x, x))

	sum := newFloat(ReferenceBits).Set(x)
	sum.Add(sum, newFloat(ReferenceBits).Mul(cube, newFloat(ReferenceBits).SetRat(a)))

	return sum.Add(sum, newFloat(ReferenceBits).Mul(fifth, newFloat(ReferenceBits).SetRat(b)))
}

// newFloat returns a new big.Float of precision prec, holding zero.
func newFloat(prec uint) *big.Float { return new(big.Float).SetPrec(prec) }
