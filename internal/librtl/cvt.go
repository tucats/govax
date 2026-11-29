package librtl

import (
	"errors"
	"math/big"
	"math/bits"
	"slices"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vaxfloat"
	"github.com/tucats/govax/internal/vmsdef"
)

// CVT$CONVERT_FLOAT (docs/planning/PHASE-114 - FORTRAN CONVERT.md, subtask 3):
// converts a floating value between the VAX's four formats and six of other
// machines (IEEE S, T, and X; IBM short and long; CRAY). VMS's FORRTL calls it
// for each floating item of a unit opened with CONVERT=, which is how it came
// to govax; any program may call it. The VSI LIB$ manual's CVT$ chapter
// describes it; VMS 7.1's answers to testdata/for114's part C, 1,321 calls,
// are the rules here (the phase doc's A.8), and TestCVTConvertFloatAsVMS holds
// every row to them.
//
// The formats themselves (their fields, and rounding to them in any mode) are
// internal/vaxfloat's; what is the routine's own is here: the type codes, the
// options, byte order, which rounding is the default, and what each failure
// stores and returns.

// The CVT$_ condition values, as VMS 7.1's STARLET.OLB defines them.
var (
	cvtNormal    = vmsdef.LibrarySymbols["CVT$_NORMAL"]
	cvtInvInpTyp = vmsdef.LibrarySymbols["CVT$_INVINPTYP"]
	cvtInvOutTyp = vmsdef.LibrarySymbols["CVT$_INVOUTTYP"]
	cvtInvOpt    = vmsdef.LibrarySymbols["CVT$_INVOPT"]
	cvtInvVal    = vmsdef.LibrarySymbols["CVT$_INVVAL"]
	cvtNegInf    = vmsdef.LibrarySymbols["CVT$_NEGINF"]
	cvtPosInf    = vmsdef.LibrarySymbols["CVT$_POSINF"]
	cvtOverflow  = vmsdef.LibrarySymbols["CVT$_OVERFLOW"]
	cvtUnderflow = vmsdef.LibrarySymbols["CVT$_UNDERFLOW"]
)

// The options' bits ($CVTDEF's CVT$M_ names).
var (
	cvtRoundNearest = vmsdef.Symbols["CVT$M_ROUND_TO_NEAREST"]
	cvtTruncate     = vmsdef.Symbols["CVT$M_TRUNCATE"]
	cvtRoundPos     = vmsdef.Symbols["CVT$M_ROUND_TO_POS"]
	cvtRoundNeg     = vmsdef.Symbols["CVT$M_ROUND_TO_NEG"]
	cvtVAXRounding  = vmsdef.Symbols["CVT$M_VAX_ROUNDING"]
	cvtBigEndian    = vmsdef.Symbols["CVT$M_BIG_ENDIAN"]
	cvtErrUnderflow = vmsdef.Symbols["CVT$M_ERR_UNDERFLOW"]
)

// cvtRoundings are the options' rounding bits and the mode each asks for. At
// most one may be given.
var cvtRoundings = []struct {
	bit  uint32
	mode big.RoundingMode
}{
	{cvtRoundNearest, big.ToNearestEven},
	{cvtTruncate, big.ToZero},
	{cvtRoundPos, big.ToPositiveInf},
	{cvtRoundNeg, big.ToNegativeInf},
	{cvtVAXRounding, big.ToNearestAway},
}

// cvtType is one of CVT$CONVERT_FLOAT's type codes: a VAX format, or a
// foreign one.
type cvtType struct {
	vax     bool
	format  vaxfloat.Format  // when vax
	foreign vaxfloat.Foreign // otherwise
}

// cvtTypes are the type codes, CVT$K_VAX_F (0) to CVT$K_IEEE_X (9). $CVTDEF's
// CVT$K_BIG_ENDIAN_IEEE_S to _X (10 to 12) aren't among them: VMS 7.1's
// routine refuses them as it refuses any other code past 9.
var cvtTypes = []cvtType{
	{vax: true, format: vaxfloat.F},
	{vax: true, format: vaxfloat.D},
	{vax: true, format: vaxfloat.G},
	{vax: true, format: vaxfloat.H},
	{foreign: vaxfloat.IEEES},
	{foreign: vaxfloat.IEEET},
	{foreign: vaxfloat.IBMLong},
	{foreign: vaxfloat.IBMShort},
	{foreign: vaxfloat.Cray},
	{foreign: vaxfloat.IEEEX},
}

func (t cvtType) size() int {
	if t.vax {
		return t.format.Size()
	}

	return t.foreign.Size()
}

// reversed reports whether the type's bytes lie in memory the other way round
// from vaxfloat's order of significance, under the options' byte order. A
// VAX format's bytes are always the VAX's; IBM and CRAY are always big-endian;
// an IEEE value is little-endian unless CVT$M_BIG_ENDIAN is given.
func (t cvtType) reversed(bigEndian bool) bool {
	return !t.vax && t.foreign.IsIEEE() && !bigEndian
}

// invalid is the form the routine stores for an input that isn't a number the
// output can hold (a reserved operand, a NaN, an infinity, an IBM or CRAY
// value that isn't valid), in order of significance for a foreign type: the
// VAX's reserved operand; an IEEE signaling NaN with every other fraction bit
// set; IBM's sign and largest exponent with a fraction of 0; CRAY's exponent
// ^X6000, the first invalid one, with nothing else.
func (t cvtType) invalid() []byte {
	if t.vax {
		return vaxBytes(t.format, vaxfloat.Reserved(t.format))
	}

	b := make([]byte, t.size())

	switch t.foreign {
	case vaxfloat.IEEES:
		copy(b, []byte{0x7F, 0xBF, 0xFF, 0xFF})
	case vaxfloat.IEEET:
		copy(b, []byte{0x7F, 0xF7, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF})
	case vaxfloat.IEEEX:
		copy(b, []byte{0x7F, 0xFF, 0x7F})

		for i := 3; i < len(b); i++ {
			b[i] = 0xFF
		}
	case vaxfloat.IBMShort, vaxfloat.IBMLong:
		b[0] = 0xFF
	case vaxfloat.Cray:
		b[0] = 0x60
	}

	return b
}

// vaxBytes lays out bits, format f's, as the VAX's memory holds them.
func vaxBytes(f vaxfloat.Format, b vaxfloat.Bits) []byte {
	out := make([]byte, f.Size())

	for i := range out {
		if i < 8 {
			out[i] = byte(b.Lo >> (8 * i))
		} else {
			out[i] = byte(b.Hi >> (8 * (i - 8)))
		}
	}

	return out
}

// vaxBits is vaxBytes's inverse.
func vaxBits(in []byte) vaxfloat.Bits {
	var b vaxfloat.Bits

	for i, c := range in {
		if i < 8 {
			b.Lo |= uint64(c) << (8 * i)
		} else {
			b.Hi |= uint64(c) << (8 * (i - 8))
		}
	}

	return b
}

// convertFloat is CVT$CONVERT_FLOAT's work on in, the input's bytes as they
// lie in memory, with the five arguments' values (nargs is how many the call
// passed). It returns the status and the output's bytes as they are to lie in
// memory, or nil when nothing is to be stored (a refused argument).
func convertFloat(in []byte, inType, outType, options uint32, nargs int) (uint32, []byte) {
	// VMS 7.1 checks the argument count first: with no options argument it
	// returns INVOPT and writes nothing. The order of the other checks is
	// unconfirmed (no probe row has two faults).
	if nargs < 5 {
		return cvtInvOpt, nil
	}

	if inType >= uint32(len(cvtTypes)) {
		return cvtInvInpTyp, nil
	}

	if outType >= uint32(len(cvtTypes)) {
		return cvtInvOutTyp, nil
	}

	const known = 0x7F // the rounding bits, BIG_ENDIAN, ERR_UNDERFLOW
	if options&^known != 0 || bits.OnesCount32(options&0x1F) > 1 {
		return cvtInvOpt, nil
	}

	src, dst := cvtTypes[inType], cvtTypes[outType]

	// The same type in and out is a copy, whatever the byte order (VMS's
	// S to S under BIG_ENDIAN leaves the bytes as they were).
	if inType == outType {
		return cvtNormal, slices.Clone(in[:src.size()])
	}

	bigEndian := options&cvtBigEndian != 0

	v, err := src.unpack(in, bigEndian)
	switch {
	case errors.Is(err, vaxfloat.ErrPosInfinity):
		return cvtPosInf, dst.place(dst.invalid(), bigEndian)
	case errors.Is(err, vaxfloat.ErrNegInfinity):
		return cvtNegInf, dst.place(dst.invalid(), bigEndian)
	case err != nil:
		return cvtInvVal, dst.place(dst.invalid(), bigEndian)
	}

	mode := cvtMode(dst, options)

	out, err := dst.pack(v, mode)
	switch {
	case errors.Is(err, vaxfloat.ErrUnderflow):
		status := cvtNormal
		if options&cvtErrUnderflow != 0 {
			status = cvtUnderflow
		}

		return status, make([]byte, dst.size())
	case errors.Is(err, vaxfloat.ErrOverflow):
		return cvtOverflow, dst.place(dst.overflow(v.Sign() < 0, mode), bigEndian)
	}

	return cvtNormal, dst.place(out, bigEndian)
}

// cvtMode is the rounding the options ask for, or by default the output's
// own: half to even for an IEEE, IBM, or CRAY output, half away from zero (the
// VAX's) for a VAX one, as the VSI manual says and VMS 7.1 does. ROUND_TO_NEAREST
// rounds half to even on any output (unconfirmed for a VAX output: no probe row
// has a tie there).
func cvtMode(dst cvtType, options uint32) big.RoundingMode {
	for _, r := range cvtRoundings {
		if options&r.bit != 0 {
			return r.mode
		}
	}

	if dst.vax {
		return big.ToNearestAway
	}

	return big.ToNearestEven
}

// unpack reads in, a value of type t lying in memory.
func (t cvtType) unpack(in []byte, bigEndian bool) (vaxfloat.Value, error) {
	b := slices.Clone(in[:t.size()])

	if t.vax {
		return vaxfloat.Unpack(t.format, vaxBits(b))
	}

	if t.reversed(bigEndian) {
		slices.Reverse(b)
	}

	return vaxfloat.UnpackForeign(t.foreign, b)
}

// pack returns v rounded to type t in mode, in vaxfloat's order for a foreign
// type, or as the VAX lays it out for a VAX type.
func (t cvtType) pack(v vaxfloat.Value, mode big.RoundingMode) ([]byte, error) {
	if t.vax {
		b, err := vaxfloat.PackMode(t.format, v, mode)
		if err != nil {
			return nil, err
		}

		return vaxBytes(t.format, b), nil
	}

	return vaxfloat.PackForeign(t.foreign, v, mode)
}

// place returns out, a value of type t from pack or invalid, as it is to lie
// in memory.
func (t cvtType) place(out []byte, bigEndian bool) []byte {
	if t.reversed(bigEndian) {
		slices.Reverse(out)
	}

	return out
}

// overflow is what the routine stores for a value too large for type t,
// rounded in mode. To a VAX format it is the reserved operand, unless the
// rounding goes toward zero (TRUNCATE, or ROUND_TO_NEG for a positive value),
// when it is the largest value of the sign; to IBM always the largest value
// (IBM has no reserved form). IEEE's and CRAY's can't be reached from a VAX
// value, nor were they asked of VMS: an IEEE format follows the IEEE
// standard's rule (an infinity, or the largest value when rounding toward
// zero), CRAY IBM's (unconfirmed).
func (t cvtType) overflow(negative bool, mode big.RoundingMode) []byte {
	towardZero := mode == big.ToZero ||
		mode == big.ToNegativeInf && !negative ||
		mode == big.ToPositiveInf && negative

	switch {
	case t.vax && towardZero:
		return vaxBytes(t.format, vaxfloat.Largest(t.format, negative))
	case t.vax:
		return t.invalid()
	case t.foreign.IsIEEE() && !towardZero:
		return vaxfloat.ForeignInfinity(t.foreign, negative)
	}

	return vaxfloat.ForeignLargest(t.foreign, negative)
}

// cvtConvertFloat is CVT$CONVERT_FLOAT: converts the floating value at
// input_value, of type input_type, to output_type at output_value (which may
// be input_value), as options says. The types and options are passed by
// value, as VMS's FORRTL passes them. The status is returned.
//
//	CVT$CONVERT_FLOAT input_value ,input_type ,output_value ,output_type ,options
func cvtConvertFloat(env *corevms.Environment, argv []uint32) (uint32, error) {
	mem, c := env.Memory(), env.CPU()
	inType, outType, options := arg(argv, 1), arg(argv, 3), arg(argv, 4)

	// The input is read only if every argument is good, and as many bytes as
	// its type has.
	var in []byte

	if len(argv) >= 5 && inType < uint32(len(cvtTypes)) {
		in = make([]byte, cvtTypes[inType].size())

		for i := range in {
			b, err := mem.LoadByte(c, arg(argv, 0)+uint32(i))
			if err != nil {
				return memoryFault(env, err)
			}

			in[i] = b
		}
	}

	status, out := convertFloat(in, inType, outType, options, len(argv))

	for i, b := range out {
		if err := mem.StoreByte(c, arg(argv, 2)+uint32(i), b); err != nil {
			return memoryFault(env, writing(err))
		}
	}

	return status, nil
}
