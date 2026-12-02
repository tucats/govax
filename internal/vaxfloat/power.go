package vaxfloat

import (
	"errors"
	"math/big"
)

// The arithmetic that a FORTRAN compiler folding a constant and the OTS$ routines
// at run time must do alike, so a constant expression has the value the same
// expression would compute. It's here, the one package both use, so that they can't
// come to differ.

// PowerBySquaring returns base ** n, for any kind of number: the product of
// base ** (2 ** i) for each bit i set in |n|, each product computed by mul, and for a
// negative n the product of those squares' reciprocals, each by div. one is the type's
// 1.0, which is also the answer when n is 0.
//
// The order matters. A real or complex mul rounds, so each step's error is in the
// result. The OTS$ manual's tables read as 1.0 over the whole product, but VMS 7.1
// (testdata/mth77) has 2.0 ** (-127) in F_floating, whose product doesn't fit, and this
// order is the one that comes closest to its bits; they aren't always the same, and
// aren't a goal. A base is squared only as often as a bit of n still needs it, so a
// square that overflows is one the result would contain.
//
// An error from mul or div ends the computation.
func PowerBySquaring[T any](base, one T, n int64, mul, div func(a, b T) (T, error)) (T, error) {
	count := n
	if count < 0 {
		count = -count
	}

	result := one

	var err error

	for count > 0 {
		if count&1 != 0 {
			factor := base

			if n < 0 {
				if factor, err = div(one, base); err != nil {
					return result, err
				}
			}

			if result, err = mul(result, factor); err != nil {
				return result, err
			}
		}

		if count >>= 1; count > 0 {
			if base, err = mul(base, base); err != nil {
				return result, err
			}
		}
	}

	return result, nil
}

// ComplexMulSteps returns (a, b) * (c, d) in format f as four multiplications,
// a subtraction, and an addition do it, each rounded to f: (ac - bd, ad + bc),
// with ac, bd, ad, and bc each rounded before they are combined. It is what
// VMS's OTS$MULCG_R3 computes, bit for bit on VMS 7.1 (testdata/pli135's P2),
// and what a compiler's in-line code computes where it has no routine to call
// (FORTRAN's COMPLEX*8 product), so that a constant it folds has the value the
// code would compute. A product too small for f is 0.0, as on a VAX with
// floating underflow faults disabled. Its only error is ErrOverflow.
func ComplexMulSteps(f Format, a, b, c, d Value) (Value, Value, error) {
	step := func(op func(Format, Value, Value) (Value, error), x, y Value) (Value, error) {
		v, err := op(f, x, y)
		if errors.Is(err, ErrUnderflow) {
			return Value{}, nil
		}

		return v, err
	}

	var products [4]Value

	for i, pair := range [4][2]Value{{a, c}, {b, d}, {a, d}, {b, c}} {
		p, err := step(Mul, pair[0], pair[1])
		if err != nil {
			return Value{}, Value{}, err
		}

		products[i] = p
	}

	re, err := step(Sub, products[0], products[1])
	if err != nil {
		return Value{}, Value{}, err
	}

	im, err := step(Add, products[2], products[3])

	return re, im, err
}

// ComplexDivSteps returns (a, b) / (c, d) in format f as the manual's formula
// does it one instruction at a time, each result rounded to f: the denominator
// c*c + d*d, then (a*c + b*d) / it and (b*c - a*d) / it, each product rounded
// before it is added or subtracted. It is what FTNRTL's FTN$DIVCH computes, the
// quotient of two Fortran 90 COMPLEX(16) values, which no OTS$ routine has, so
// that a constant the compiler folds has the value the routine would compute;
// the OTS$ routines' quotients are it scaled (ComplexDivScaled).
// A result too small for f is 0.0. Its errors are ErrOverflow, and
// ErrDivideByZero if the denominator is 0.
func ComplexDivSteps(f Format, a, b, c, d Value) (Value, Value, error) {
	var err error

	step := func(op func(Format, Value, Value) (Value, error), x, y Value) Value {
		if err != nil {
			return Value{}
		}

		v, e := op(f, x, y)
		if errors.Is(e, ErrUnderflow) {
			return Value{}
		}

		err = e

		return v
	}

	denominator := step(Add, step(Mul, c, c), step(Mul, d, d))
	re := step(Add, step(Mul, a, c), step(Mul, b, d))
	im := step(Sub, step(Mul, b, c), step(Mul, a, d))

	if err == nil && denominator.IsZero() {
		return Value{}, Value{}, ErrDivideByZero
	}

	re = step(Div, re, denominator)
	im = step(Div, im, denominator)

	if err != nil {
		return Value{}, Value{}, err
	}

	return re, im, nil
}

// ComplexDivScaled returns (a, b) / (c, d) in format f as VMS's OTS$DIVC,
// OTS$DIVCD_R3, and OTS$DIVCG_R3 compute it: c and d are first divided by
// 2 ** k, the larger one's binary exponent, which is exact, then the quotient is
// worked as ComplexDivSteps does, and its parts divided by 2 ** k. Scaling by a
// power of two changes no rounding, so for most numbers the bits are
// ComplexDivSteps', as OTS$DIVCG_R3's are bit for bit on VMS 7.1 (testdata/pli135's
// P2). What the scaling changes is the range: c*c + d*d can't overflow or
// underflow, so (3.0E-39, 3.0E-39) / (1.5E38, 1.5E38) in F_floating is (0.0, 0.0)
// and (1.5E38, 1.5E38) / (3.0E-39, 3.0E-39) overflows, as on VMS 7.1
// (testdata/mth77), where the unscaled formula would overflow and divide by zero.
// Which power of two VMS takes is unconfirmed; only the range shows it.
//
// A result or a step too small for f is 0.0, whether or not floating underflow
// is enabled, as on VMS 7.1. Its errors are ErrOverflow, and ErrDivideByZero if c
// and d are both 0.
func ComplexDivScaled(f Format, a, b, c, d Value) (Value, Value, error) {
	if c.IsZero() && d.IsZero() {
		return Value{}, Value{}, ErrDivideByZero
	}

	larger := c
	if new(big.Float).Abs(d.Big()).Cmp(new(big.Float).Abs(c.Big())) > 0 {
		larger = d
	}

	k := larger.Big().MantExp(nil)

	// scale is v * 2 ** n, rounded to f; a value too small is 0.0.
	scale := func(v Value, n int) (Value, error) {
		r, err := Round(f, FromBig(new(big.Float).SetMantExp(v.Big(), n)))
		if errors.Is(err, ErrUnderflow) {
			return Value{}, nil
		}

		return r, err
	}

	// Dividing by 2 ** k can't overflow, and c and d are not both 0.
	cs, _ := scale(c, -k)
	ds, _ := scale(d, -k)

	re, im, err := ComplexDivSteps(f, a, b, cs, ds)
	if err != nil {
		return Value{}, Value{}, err
	}

	// The quotient of the scaled divisor is 2 ** k times too large.
	if re, err = scale(re, -k); err != nil {
		return Value{}, Value{}, err
	}

	if im, err = scale(im, -k); err != nil {
		return Value{}, Value{}, err
	}

	return re, im, nil
}
