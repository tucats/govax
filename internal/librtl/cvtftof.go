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

// CVT$FTOF (the VSI LIB$ manual's CVT$ section; docs/planning/PHASE-158,
// V.32, D.16): CVT$CONVERT_FLOAT's newer sibling, which converts a
// floating value between the same formats (and big-endian IEEE ones) and
// returns not a condition value but a mask of what happened:
//
//	mask = CVT$FTOF(input_value, input_type_code, output_value,
//	                output_type_code, options)
//
// The type codes and options are by value. The mask is 0 (CVT$K_NORMAL)
// for a conversion, or the argument errors' bits (INVALID_INPUT_TYPE,
// INVALID_OUTPUT_TYPE, INVALID_OPTION), with nothing written. What a
// conversion did (inexact, overflow, an infinity, ...) is reported in the
// mask only under CVT$M_REPORT_ALL. VMS 7.1's answers to testdata/lib158's
// LIB158O (C01 to C31) are the rules here.

// The mask's bits and the options' ($CVTDEF).
var (
	ftofInvalidInput  = vmsdef.Symbols["CVT$M_INVALID_INPUT_TYPE"]
	ftofInvalidOutput = vmsdef.Symbols["CVT$M_INVALID_OUTPUT_TYPE"]
	ftofInvalidOption = vmsdef.Symbols["CVT$M_INVALID_OPTION"]
	ftofInfinite      = vmsdef.Symbols["CVT$M_RESULT_INFINITE"]
	ftofDenormalized  = vmsdef.Symbols["CVT$M_RESULT_DENORMALIZED"]
	ftofInvalid       = vmsdef.Symbols["CVT$M_RESULT_INVALID"]
	ftofOverflow      = vmsdef.Symbols["CVT$M_RESULT_OVERFLOW"]
	ftofUnderflow     = vmsdef.Symbols["CVT$M_RESULT_UNDERFLOW"]
	ftofInexact       = vmsdef.Symbols["CVT$M_RESULT_INEXACT"]

	ftofRoundZero    = vmsdef.Symbols["CVT$M_ROUND_TO_ZERO"]
	ftofBiased       = vmsdef.Symbols["CVT$M_BIASED_ROUNDING"]
	ftofInvalidZero  = vmsdef.Symbols["CVT$M_FORCE_INVALID_TO_ZERO"]
	ftofDenormZero   = vmsdef.Symbols["CVT$M_FORCE_DENORM_TO_ZERO"]
	ftofInfToMax     = vmsdef.Symbols["CVT$M_FORCE_INF_TO_MAX_FLOAT"]
	ftofForceAll     = vmsdef.Symbols["CVT$M_FORCE_ALL_SPECIAL_VALUES"]
	ftofReportAll    = vmsdef.Symbols["CVT$M_REPORT_ALL"]
	ftofKnownOptions = uint32(0x1F) | ftofInvalidZero | ftofDenormZero | ftofInfToMax | ftofForceAll |
		vmsdef.Symbols["CVT$M_ALLOW_OVRFLW_RANGE_VALUES"] | vmsdef.Symbols["CVT$M_ALLOW_UDRFLW_RANGE_VALUES"] |
		vmsdef.Symbols["CVT$M_ALLOW_UNNORMALIZED_VALUES"] | ftofReportAll
)

// ftofType is one of CVT$FTOF's type codes: CVT$CONVERT_FLOAT's kind of
// type, and whether an IEEE value's bytes are big-endian.
type ftofType struct {
	cvtType
	bigEndian bool
}

// ftofTypes are the type codes, 0 to 12, as $CVTDEF numbers them but for
// the IBM formats: VMS 7.1's routine wrote 4 bytes, IBM short's 1.0, for
// code 6, which $CVTDEF calls CVT$K_IBM_LONG (C26), so govax's takes 6 as
// IBM short and 7 as IBM long (7 unconfirmed).
var ftofTypes = []ftofType{
	{cvtType: cvtType{vax: true, format: vaxfloat.F}},
	{cvtType: cvtType{vax: true, format: vaxfloat.D}},
	{cvtType: cvtType{vax: true, format: vaxfloat.G}},
	{cvtType: cvtType{vax: true, format: vaxfloat.H}},
	{cvtType: cvtType{foreign: vaxfloat.IEEES}},
	{cvtType: cvtType{foreign: vaxfloat.IEEET}},
	{cvtType: cvtType{foreign: vaxfloat.IBMShort}},
	{cvtType: cvtType{foreign: vaxfloat.IBMLong}},
	{cvtType: cvtType{foreign: vaxfloat.Cray}},
	{cvtType: cvtType{foreign: vaxfloat.IEEEX}},
	{cvtType: cvtType{foreign: vaxfloat.IEEES}, bigEndian: true},
	{cvtType: cvtType{foreign: vaxfloat.IEEET}, bigEndian: true},
	{cvtType: cvtType{foreign: vaxfloat.IEEEX}, bigEndian: true},
}

// ieee reports whether t is an IEEE format.
func (t ftofType) ieee() bool { return !t.vax && t.foreign.IsIEEE() }

// ieeeFraction is each IEEE format's fraction bits, below its exponent.
var ieeeFraction = map[vaxfloat.Foreign]uint{vaxfloat.IEEES: 23, vaxfloat.IEEET: 52, vaxfloat.IEEEX: 112}

// denormal reports whether out, an IEEE value of type t in order of
// significance, is a denormal: nonzero with an exponent field of 0.
func (t ftofType) denormal(out []byte) bool {
	x := new(big.Int).SetBytes(out)
	x.SetBit(x, len(out)*8-1, 0) // the sign

	return x.Sign() != 0 && x.BitLen() <= int(ieeeFraction[t.foreign])
}

// invalidValue is what CVT$FTOF stores for an invalid result, in order of
// significance for a foreign type: the VAX's reserved operand (C12), an
// IEEE NaN with every bit but the sign set (^X7FFFFFFF, C20), and 0 for
// IBM and CRAY, as the manual says.
func (t ftofType) invalidValue() []byte {
	switch {
	case t.vax:
		return vaxBytes(t.format, vaxfloat.Reserved(t.format))
	case t.ieee():
		b := make([]byte, t.size())
		for i := range b {
			b[i] = 0xFF
		}

		b[0] = 0x7F

		return b
	}

	return make([]byte, t.size())
}

// largest is type t's largest value of the sign negative gives.
func (t ftofType) largest(negative bool) []byte {
	if t.vax {
		return vaxBytes(t.format, vaxfloat.Largest(t.format, negative))
	}

	return vaxfloat.ForeignLargest(t.foreign, negative)
}

// ftofMode is the rounding the options ask for, or by default the
// output's own: half to even for IEEE, half away from zero (BIASED, the
// VAX's) for the others (C02, C30, and the manual).
func ftofMode(dst ftofType, options uint32) big.RoundingMode {
	for _, r := range []struct {
		bit  uint32
		mode big.RoundingMode
	}{
		{cvtRoundNearest, big.ToNearestEven},
		{ftofRoundZero, big.ToZero},
		{cvtRoundPos, big.ToPositiveInf},
		{cvtRoundNeg, big.ToNegativeInf},
		{ftofBiased, big.ToNearestAway},
	} {
		if options&r.bit != 0 {
			return r.mode
		}
	}

	if dst.ieee() {
		return big.ToNearestEven
	}

	return big.ToNearestAway
}

// ftofArguments checks the type codes and options, returning the
// argument errors' mask: each bad one's bit (whether VMS reports more than
// one at once is unconfirmed). An option is bad if it has a bit $CVTDEF
// doesn't name, or more than one rounding bit (C23, C24).
func ftofArguments(inType, outType, options uint32) uint32 {
	var mask uint32

	if inType >= uint32(len(ftofTypes)) {
		mask |= ftofInvalidInput
	}

	if outType >= uint32(len(ftofTypes)) {
		mask |= ftofInvalidOutput
	}

	if options&^ftofKnownOptions != 0 || bits.OnesCount32(options&0x1F) > 1 {
		mask |= ftofInvalidOption
	}

	return mask
}

// convertFTOF is CVT$FTOF's work on in, the input's bytes as they lie in
// memory. It returns the mask and the output's bytes as they are to lie in
// memory, or nil when nothing is to be stored (an argument error).
func convertFTOF(in []byte, inType, outType, options uint32) (uint32, []byte) {
	if mask := ftofArguments(inType, outType, options); mask != 0 {
		return mask, nil
	}

	if options&ftofForceAll != 0 {
		options |= ftofInvalidZero | ftofDenormZero | ftofInfToMax
	}

	src, dst := ftofTypes[inType], ftofTypes[outType]
	out, mask := ftofResult(src, dst, in, options)

	if options&ftofReportAll == 0 {
		mask = 0
	}

	return mask, dst.place(out, dst.bigEndian)
}

// ftofResult converts in from src to dst, returning the output in order of
// significance (a VAX one as memory holds it) and what happened, as the
// REPORT_ALL bits.
func ftofResult(src, dst ftofType, in []byte, options uint32) ([]byte, uint32) {
	v, err := src.unpack(in, src.bigEndian)

	var infinite, negative bool

	switch {
	case errors.Is(err, vaxfloat.ErrPosInfinity):
		infinite = true
	case errors.Is(err, vaxfloat.ErrNegInfinity):
		infinite, negative = true, true
	case err != nil:
		// A reserved operand, a NaN, or an IBM or CRAY value that isn't
		// valid: invalid, or 0 with FORCE_INVALID_TO_ZERO and nothing
		// reported (C12, C13, C20). IBM and CRAY outputs are 0 anyway.
		if options&ftofInvalidZero != 0 && (dst.vax || dst.ieee()) {
			return make([]byte, dst.size()), 0
		}

		return dst.invalidValue(), ftofInvalid
	}

	if infinite {
		// An infinity to IEEE stays one (or becomes the largest value with
		// FORCE_INF_TO_MAX_FLOAT, which is unconfirmed: inexact); to the
		// other formats it is out of range, the largest value stored
		// (C10, C11).
		switch {
		case dst.ieee() && options&ftofInfToMax != 0:
			return dst.largest(negative), ftofInexact
		case dst.ieee():
			return vaxfloat.ForeignInfinity(dst.foreign, negative), ftofInfinite
		}

		return dst.largest(negative), ftofOverflow | ftofInexact
	}

	mode := ftofMode(dst, options)

	out, err := dst.pack(v, mode)

	switch {
	case errors.Is(err, vaxfloat.ErrUnderflow):
		// Too small for the output, even as an IEEE denormal: 0 (C17).
		return make([]byte, dst.size()), ftofUnderflow | ftofInexact

	case errors.Is(err, vaxfloat.ErrOverflow):
		// Too large: to IEEE an infinity, unless the rounding goes toward
		// zero (IEEE's rule) or FORCE_INF_TO_MAX_FLOAT asks for the largest
		// value (C15, C16); to the others the largest value (C14).
		towardZero := mode == big.ToZero ||
			mode == big.ToNegativeInf && v.Sign() > 0 ||
			mode == big.ToPositiveInf && v.Sign() < 0

		if dst.ieee() && !towardZero && options&ftofInfToMax == 0 {
			return vaxfloat.ForeignInfinity(dst.foreign, v.Sign() < 0), ftofOverflow | ftofInexact | ftofInfinite
		}

		return dst.largest(v.Sign() < 0), ftofOverflow | ftofInexact
	}

	var mask uint32

	if back, err := dst.unpack(dst.place(slices.Clone(out), dst.bigEndian), dst.bigEndian); err != nil || back.Cmp(v) != 0 {
		mask |= ftofInexact
	}

	// An IEEE denormal is stored as one (C18), or as 0 with
	// FORCE_DENORM_TO_ZERO (C19). A denormal that isn't exact has
	// underflowed too, as IEEE counts underflow (unconfirmed).
	if dst.ieee() && dst.denormal(out) {
		if options&ftofDenormZero != 0 {
			return make([]byte, dst.size()), ftofInexact
		}

		mask |= ftofDenormalized
		if mask&ftofInexact != 0 {
			mask |= ftofUnderflow
		}
	}

	return out, mask
}

// cvtFTOF is CVT$FTOF. With four arguments the options are 0 (C30). The
// input is read only when the arguments are good, and as many bytes as
// its type has.
func cvtFTOF(env *corevms.Environment, argv []uint32) (uint32, error) {
	mem, c := env.Memory(), env.CPU()
	inType, outType, options := arg(argv, 1), arg(argv, 3), arg(argv, 4)

	var in []byte

	if ftofArguments(inType, outType, options) == 0 {
		in = make([]byte, ftofTypes[inType].size())

		if err := mem.Load(c, arg(argv, 0), in); err != nil {
			return memoryFault(env, err)
		}
	}

	mask, out := convertFTOF(in, inType, outType, options)

	if err := mem.Store(c, arg(argv, 2), out); err != nil {
		return memoryFault(env, writing(err))
	}

	return mask, nil
}
