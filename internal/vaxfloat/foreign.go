package vaxfloat

import (
	"errors"
	"fmt"
	"math/big"
)

// The foreign formats (docs/planning/PHASE-114 - FORTRAN CONVERT.md, Decision
// 1): the floating formats of other machines that LIBRTL's CVT$CONVERT_FLOAT
// converts the VAX's to and from, and that FORTRAN's OPEN (CONVERT=) reads and
// writes unformatted files in.
//
//	format     size  layout                                    value
//	IEEE S     4     sign, 8-bit exponent, 23-bit fraction      1.f * 2^(e-127)
//	IEEE T     8     sign, 11-bit exponent, 52-bit fraction     1.f * 2^(e-1023)
//	IEEE X     16    sign, 15-bit exponent, 112-bit fraction    1.f * 2^(e-16383)
//	IBM short  4     sign, 7-bit exponent, 6 hex digits         0.f * 16^(e-64)
//	IBM long   8     sign, 7-bit exponent, 14 hex digits        0.f * 16^(e-64)
//	CRAY       8     sign, 15-bit exponent, 48-bit fraction     0.f * 2^(e-16384)
//
// The IEEE formats have a hidden bit, denormals (exponent 0: 0.f times the
// least normal exponent), a minus zero, infinities (the largest exponent with
// a fraction of 0), and NaNs (the largest exponent with any other fraction).
// IBM's fraction is hexadecimal: a normalized value's first hex digit isn't 0,
// so as few as 21 of short's 24 bits are significant. CRAY's fraction has no
// hidden bit (a normalized value's top fraction bit is set), and only
// exponents from ^X2000 to ^X5FFF are valid. Neither IBM nor CRAY has an
// infinity or NaN.
//
// This package holds a foreign value's bits as the value's bytes in order of
// significance, sign first (big-endian): IBM and CRAY values lie in memory
// that way, while an IEEE value lies in a VAX's (or an Alpha's) memory the
// other way round, so a caller reading little-endian IEEE reverses the bytes
// first. (CVT$CONVERT_FLOAT's CVT$M_BIG_ENDIAN option says which.)

// Foreign is one of the foreign floating formats.
type Foreign int

// The foreign formats.
const (
	IEEES    Foreign = iota // IEEE single: 4 bytes
	IEEET                   // IEEE double: 8 bytes
	IEEEX                   // IEEE quadruple (Alpha's X_floating): 16 bytes
	IBMShort                // IBM System/370 short: 4 bytes
	IBMLong                 // IBM System/370 long: 8 bytes
	Cray                    // CRAY single: 8 bytes
)

// The conditions UnpackForeign reports for a foreign value that isn't a
// number the VAX's formats could hold.
var (
	// ErrNotANumber is an IEEE NaN, or an IBM or CRAY value that isn't
	// normalized or has an exponent out of its range.
	ErrNotANumber = errors.New("not a number")
	// ErrPosInfinity and ErrNegInfinity are an IEEE infinity.
	ErrPosInfinity = errors.New("positive infinity")
	ErrNegInfinity = errors.New("negative infinity")
)

// family is how a foreign format's fields make a value.
type family int

const (
	ieee family = iota
	ibm
	cray
)

// foreignLayout is a foreign format's fields, and the grid of values it
// holds.
type foreignLayout struct {
	name   string
	family family
	size   int // bytes
	ebits  int // exponent bits
	fbits  int // stored fraction bits
	grid   grid
}

// The grids are in one convention for every format: a value is 0.ddd times
// the radix to the power E, its first digit not 0, with digits digits; E's
// range is the format's. For an IEEE format 1.f * 2^e is 0.1f * 2^(e+1), so
// its E is one more than the standard's exponent.
var foreignLayouts = [...]foreignLayout{
	IEEES:    {"IEEE S", ieee, 4, 8, 23, grid{1, 24, -125, 128, true}},
	IEEET:    {"IEEE T", ieee, 8, 11, 52, grid{1, 53, -1021, 1024, true}},
	IEEEX:    {"IEEE X", ieee, 16, 15, 112, grid{1, 113, -16381, 16384, true}},
	IBMShort: {"IBM short", ibm, 4, 7, 24, grid{4, 6, -64, 63, false}},
	IBMLong:  {"IBM long", ibm, 8, 7, 56, grid{4, 14, -64, 63, false}},
	Cray:     {"CRAY", cray, 8, 15, 48, grid{1, 48, 0x2000 - 0x4000, 0x5FFF - 0x4000, false}},
}

func (f Foreign) layout() foreignLayout { return foreignLayouts[f] }

// String returns the format's name.
func (f Foreign) String() string {
	if f < IEEES || f > Cray {
		return fmt.Sprintf("Foreign(%d)", int(f))
	}

	return f.layout().name
}

// Size returns the format's size in bytes.
func (f Foreign) Size() int { return f.layout().size }

// fields splits b, a value of format f in order of significance, into its
// sign, exponent field, and fraction field.
func (f Foreign) fields(b []byte) (negative bool, exp int, frac *big.Int) {
	l := f.layout()
	x := new(big.Int).SetBytes(b[:l.size])
	negative = x.Bit(l.size*8-1) != 0

	frac = new(big.Int).And(x, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(l.fbits)), big.NewInt(1)))
	exp = int(new(big.Int).Rsh(x, uint(l.fbits)).Uint64() & (1<<l.ebits - 1))

	return negative, exp, frac
}

// UnpackForeign returns the value of b, a format f value whose bytes are in
// order of significance (an IEEE value's reversed from how a VAX lays it out).
// A zero of either sign is the zero Value (the VAX has no minus zero). An IEEE
// infinity returns ErrPosInfinity or ErrNegInfinity, and an IEEE NaN, or an
// IBM or CRAY value that isn't normalized or whose exponent is out of its
// range, ErrNotANumber.
func UnpackForeign(f Foreign, b []byte) (Value, error) {
	l := f.layout()
	negative, exp, frac := f.fields(b)

	var (
		sig   *big.Int // the significand as an integer
		scale int      // the value is sig * 2^scale
	)

	switch l.family {
	case ieee:
		bias := 1<<(l.ebits-1) - 1

		switch exp {
		case 1<<l.ebits - 1:
			switch {
			case frac.Sign() != 0:
				return Value{}, ErrNotANumber
			case negative:
				return Value{}, ErrNegInfinity
			}

			return Value{}, ErrPosInfinity
		case 0:
			// A denormal: 0.f times the least normal exponent.
			sig, scale = frac, 1-bias-l.fbits
		default:
			sig = new(big.Int).SetBit(frac, l.fbits, 1)
			scale = exp - bias - l.fbits
		}

	case ibm:
		switch {
		case frac.Sign() == 0 && exp == 0:
			return Value{}, nil
		case frac.Sign() == 0, frac.Bit(l.fbits-1)|frac.Bit(l.fbits-2)|frac.Bit(l.fbits-3)|frac.Bit(l.fbits-4) == 0:
			// A fraction of 0 with an exponent, or a first hex digit of 0.
			return Value{}, ErrNotANumber
		}

		sig, scale = frac, 4*(exp-64)-l.fbits

	case cray:
		switch {
		case frac.Sign() == 0 && exp == 0:
			return Value{}, nil
		case frac.Bit(l.fbits-1) == 0, exp < 0x2000, exp > 0x5FFF:
			return Value{}, ErrNotANumber
		}

		sig, scale = frac, exp-0x4000-l.fbits
	}

	if sig.Sign() == 0 {
		return Value{}, nil
	}

	x := new(big.Float).SetPrec(uint(sig.BitLen())).SetInt(sig)
	x.SetMantExp(x, scale)

	if negative {
		x.Neg(x)
	}

	return Value{x: x}, nil
}

// PackForeign rounds v to format f, in mode, and returns its bytes in order of
// significance. It returns ErrOverflow (and no bytes) for a result too large;
// ForeignLargest and ForeignInfinity are what a caller may store instead. A
// nonzero value too small for even the least denormal returns ErrUnderflow
// with the bytes of zero.
func PackForeign(f Foreign, v Value, mode big.RoundingMode) ([]byte, error) {
	l := f.layout()
	out := make([]byte, l.size)

	r, err := l.grid.round(v, mode)
	if err != nil {
		if errors.Is(err, ErrUnderflow) {
			return out, err
		}

		return nil, err
	}

	if r.IsZero() {
		return out, nil
	}

	e, sig := l.grid.digitsOf(r)

	var exp int

	switch l.family {
	case ieee:
		if e < l.grid.eMin {
			exp = 0 // a denormal: its significand is already in the least exponent's terms
		} else {
			exp = e - l.grid.eMin + 1
			sig.SetBit(sig, l.fbits, 0) // the hidden bit
		}
	case ibm:
		exp = e + 64
	case cray:
		exp = e + 0x4000
	}

	x := new(big.Int).Lsh(big.NewInt(int64(exp)), uint(l.fbits))
	x.Or(x, sig)

	if r.Sign() < 0 {
		x.SetBit(x, l.size*8-1, 1)
	}

	x.FillBytes(out)

	return out, nil
}

// ForeignLargest returns format f's largest value of the sign negative gives,
// in order of significance.
func ForeignLargest(f Foreign, negative bool) []byte {
	l := f.layout()

	maxExp := 1<<l.ebits - 1 // IBM's whole range
	switch l.family {
	case ieee:
		maxExp-- // the largest exponent is the infinities'
	case cray:
		maxExp = 0x5FFF
	}

	x := new(big.Int).Lsh(big.NewInt(int64(maxExp)), uint(l.fbits))
	x.Or(x, new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), uint(l.fbits)), big.NewInt(1)))

	if negative {
		x.SetBit(x, l.size*8-1, 1)
	}

	return x.FillBytes(make([]byte, l.size))
}

// ForeignInfinity returns an IEEE format's infinity of the sign negative
// gives, in order of significance. It panics for IBM and CRAY, which have
// none.
func ForeignInfinity(f Foreign, negative bool) []byte {
	l := f.layout()
	if l.family != ieee {
		panic("vaxfloat: " + l.name + " has no infinity")
	}

	x := new(big.Int).Lsh(big.NewInt(1<<l.ebits-1), uint(l.fbits))
	if negative {
		x.SetBit(x, l.size*8-1, 1)
	}

	return x.FillBytes(make([]byte, l.size))
}

// IsIEEE reports whether f is one of the IEEE formats, whose bytes a VAX lays
// out least significant first.
func (f Foreign) IsIEEE() bool { return f.layout().family == ieee }
