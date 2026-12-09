package librtl

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Two of LIBRTL's oldest entries, which no manual at hand describes:
// LIB$CVTDF and LIB$GET_OPCODE (docs/planning/PHASE-158, S.8). They sit
// early in the transfer vector, and VMS 7.1's answers to testdata/lib158's
// LIB158X made their argument lists plain (V.23, D.13).

// cvtdfSuccess is what LIB$CVTDF returns when it converts: -1, every bit
// set, which is odd and so a success to a caller that tests the low bit
// (VMS 7.1's X01, X02).
const cvtdfSuccess = 0xFFFFFFFF

// libCvtDF is LIB$CVTDF:
//
//	status = LIB$CVTDF(d-value, f-value)
//
// It converts the D_floating value at d-value to F_floating, rounded as
// the CVTDF instruction rounds (half away from zero), and stores it at
// f-value, both by reference. It returns -1 when it converts. Nothing is
// signaled: a reserved operand returns SS$_ROPRAND, storing nothing, and
// fewer than two arguments return SS$_ACCVIO, as VMS 7.1's did. govax
// also returns SS$_ACCVIO for an argument it can't read or write, and
// SS$_FLTOVF, storing nothing, when D's largest values round past F's
// (both unconfirmed: the probe tried neither).
func libCvtDF(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) < 2 {
		return ssAccVio, nil
	}

	v, err := loadFloat(env, vaxfloat.D, argv[0])

	switch {
	case errors.Is(err, vaxfloat.ErrReserved):
		return ssRoprand, nil
	case err != nil:
		return ssAccVio, nil
	}

	// D_floating's exponent range is F_floating's, so only rounding up
	// the largest values can overflow, and nothing can underflow.
	f, err := vaxfloat.Round(vaxfloat.F, v)
	if err != nil {
		return ssFltOvf, nil
	}

	if storeFloat(env, vaxfloat.F, argv[1], f) != nil {
		return ssAccVio, nil
	}

	return cvtdfSuccess, nil
}

// libGetOpcode is LIB$GET_OPCODE:
//
//	opcode = LIB$GET_OPCODE(address)
//
// It returns the byte at address, given by value: the opcode of the
// instruction there (VMS 7.1's X06 returned MOVL's ^XD0). A further
// argument isn't touched. The routine's purpose was to see past a
// breakpoint the debugger had written over an opcode; govax's debugger
// never writes one into a program's memory (it stops at a breakpoint's
// address without changing the code), so the byte there is always the
// program's own. An address that can't be read is SS$_ACCVIO, signaled
// (unconfirmed).
func libGetOpcode(env *corevms.Environment, argv []uint32) (uint32, error) {
	b, err := env.Memory().LoadByte(env.CPU(), arg(argv, 0))
	if err != nil {
		return memoryFault(env, err)
	}

	return uint32(b), nil
}
