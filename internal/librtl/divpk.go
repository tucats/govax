package librtl

import (
	"math/big"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/vmsdef"
)

// OTS$DIV_PK_LONG and OTS$DIV_PK_SHORT (the 5.0 OTS$ manual, OTS-42 to
// 49; docs/planning/PHASE-158, V.19, V.30, V.31, V.39, V.40, D.12): packed
// decimal division whose quotient may need more digits than the DIVP
// instruction's 31. Packed decimal is the VAX's decimal string type: two
// digits to a byte, the last nibble the sign (^XC plus, ^XD minus), a
// string of n digits taking n/2+1 bytes.
//
//	OTS$DIV_PK_LONG(dividend, divisor, divisor-precision, quotient,
//	                quotient-precision, precision-data, scale-data)
//	OTS$DIV_PK_SHORT(dividend, divisor, divisor-precision, quotient,
//	                 quotient-precision, precision-data)
//
// The dividend is 31 digits; the divisor and quotient have the precisions
// given, by value. The quotient is the dividend times 10**precision-data
// over the divisor, truncated toward zero; a negative zero is stored as
// a plain one (P09). scale-data, by the manual a scale factor, changes
// nothing (P01, P08). Both routines leave R0 0, as the decimal
// instructions they are built from do.
//
// A zero divisor signals SS$_FLTDIV, as DIVP traps, storing nothing
// (P07, P15). A quotient too long for its precision signals SS$_DECOVF;
// what is stored then is the rule VMS 7.1's answers gave (V.39):
//
//   - The quotient without precision-data is stored first: its low
//     digits, with SS$_DECOVF, if it is too long (P06, P22).
//   - A positive precision-data scales it at most 30 digits at a time,
//     each step's quotient computed from the dividend and stored if it
//     fits; at the first that doesn't, SS$_DECOVF is signaled and the
//     last stored quotient left (K03 to K16: 10**30/7 for every data
//     past 31).
//   - A negative precision-data shifts the quotient by its low byte, a
//     signed count, as ASHP takes one (K17 to K25): -1 divides it by 10,
//     -32768 (low byte 0) leaves it, and -65535 (low byte 1) multiplies
//     it by 10, signaling SS$_DECOVF and leaving it unshifted when that
//     doesn't fit (K24).
//
// That a scaling step of fewer than 30 digits that doesn't fit leaves the
// quotient before it, not its low digits, is unconfirmed (K03's step of 2
// is the only one VMS showed, and it left the quotient before).
//
// OTS$DIV_PK_SHORT, for a divisor of few digits, gives the same quotient
// for precision-data 0 and the same zero-divisor error (P24, P15). For
// any other precision-data VMS 7.1's never returns (V.40); govax's gives
// the quotient the manual defines by OTS$DIV_PK_LONG's rule, since a call
// that never ends is no behavior a program can use (a deliberate
// difference from VMS).

var (
	ssDecOvf = vmsdef.Symbols["SS$_DECOVF"]
	ssFltDiv = vmsdef.Symbols["SS$_FLTDIV"]
)

// divPKStep is the most digits OTS$DIV_PK_LONG scales its quotient by at
// a time.
const divPKStep = 30

// otsDivPKLong is OTS$DIV_PK_LONG.
func otsDivPKLong(env *corevms.Environment, argv []uint32) (uint32, error) {
	return divPK(env, argv)
}

// otsDivPKShort is OTS$DIV_PK_SHORT, whose argument list is
// OTS$DIV_PK_LONG's without scale-data.
func otsDivPKShort(env *corevms.Environment, argv []uint32) (uint32, error) {
	return divPK(env, argv)
}

// divPK is both routines' work.
func divPK(env *corevms.Environment, argv []uint32) (uint32, error) {
	divisorDigits, quotientDigits := int(arg(argv, 2)&0xFFFF), int(arg(argv, 4)&0xFFFF)
	quotient, data := arg(argv, 3), int32(arg(argv, 5))

	// A precision past 31 is a reserved operand to the decimal
	// instructions (unconfirmed for these routines).
	if divisorDigits > maxPackedDigits || quotientDigits > maxPackedDigits {
		return env.SignalFailure([]uint32{ssRoprand}, ssRoprand)
	}

	// The strings are read as the instructions read them, an ill-formed
	// one's nibbles taken as they are.
	dividend, _, err := cpu.ReadPacked(env.CPU(), env.Memory(), arg(argv, 0), maxPackedDigits)
	if err != nil {
		return memoryFault(env, err)
	}

	divisor, _, err := cpu.ReadPacked(env.CPU(), env.Memory(), arg(argv, 1), divisorDigits)
	if err != nil {
		return memoryFault(env, err)
	}

	if divisor.Sign() == 0 {
		return env.SignalFailure([]uint32{ssFltDiv}, 0)
	}

	// store writes q as the quotient, reporting false (and signaling
	// SS$_DECOVF, its low digits stored) when it doesn't fit.
	store := func(q *big.Int) (bool, uint32, error) {
		overflow, err := cpu.WritePacked(env.CPU(), env.Memory(), quotient, quotientDigits, q)
		if err != nil {
			r0, err := memoryFault(env, writing(err))

			return false, r0, err
		}

		if overflow {
			r0, err := env.SignalFailure([]uint32{ssDecOvf}, 0)

			return false, r0, err
		}

		return true, 0, nil
	}

	// fits reports whether q has at most the quotient's digits.
	fits := func(q *big.Int) bool {
		return len(new(big.Int).Abs(q).String()) <= quotientDigits || q.Sign() == 0
	}

	q := new(big.Int).Quo(dividend, divisor)
	if ok, r0, err := store(q); !ok {
		return r0, err
	}

	switch {
	case data > 0:
		// A zero dividend's quotient is 0 at every step.
		if dividend.Sign() == 0 {
			return 0, nil
		}

		for scaled := int64(0); scaled < int64(data); {
			scaled = min(scaled+divPKStep, int64(data))

			step := new(big.Int).Mul(dividend, new(big.Int).Exp(big.NewInt(10), big.NewInt(scaled), nil))
			step.Quo(step, divisor)

			if !fits(step) {
				return env.SignalFailure([]uint32{ssDecOvf}, 0)
			}

			if ok, r0, err := store(step); !ok {
				return r0, err
			}
		}

	case data < 0:
		shift := int64(int8(data)) // the low byte, signed
		ten := new(big.Int).Exp(big.NewInt(10), big.NewInt(max(shift, -shift)), nil)

		if shift < 0 {
			q.Quo(q, ten)
		} else {
			q.Mul(q, ten)

			if !fits(q) {
				return env.SignalFailure([]uint32{ssDecOvf}, 0)
			}
		}

		if ok, r0, err := store(q); !ok {
			return r0, err
		}
	}

	return 0, nil
}
