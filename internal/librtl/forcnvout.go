package librtl

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
)

// FOR$CNV_OUT_I, _L, _O, and _Z (docs/planning/PHASE-158, S.9, V.33,
// D.17): LIBRTL's entry points kept "for compatibility with previous
// releases" (the VAX-11 2.0 RTL manual, section 3.4.2), from before the
// FORTRAN conversions were OTS$CVT_L_TI, _TL, _TO, and _TZ. Each is
//
//	status = FOR$CNV_OUT_x(value, out-str)
//
// with the longword value by immediate value, not by reference as the
// OTS$ routines take theirs, and the OTS$ routines' defaults: one digit
// at least, a longword, no flags. The text is right-justified in the
// fixed-length out-str, blanks before it; when it doesn't fit, out-str is
// filled with asterisks and OTS$_OUTCONERR returned (not signaled), as on
// VMS 7.1 (LIB158O's F02 and F07).

// forCnvOutI is FOR$CNV_OUT_I: the value as a signed decimal integer.
func forCnvOutI(env *corevms.Environment, argv []uint32) (uint32, error) {
	return storeRightJustified(env, arg(argv, 1), strconv.FormatInt(int64(int32(arg(argv, 0))), 10))
}

// forCnvOutL is FOR$CNV_OUT_L: T or F as the value's low bit is set or
// clear (2 is F, F05), as FORTRAN's LOGICAL is.
func forCnvOutL(env *corevms.Environment, argv []uint32) (uint32, error) {
	letter := "F"
	if arg(argv, 0)&1 != 0 {
		letter = "T"
	}

	return storeRightJustified(env, arg(argv, 1), letter)
}

// forCnvOutO is FOR$CNV_OUT_O: the value as an unsigned octal integer
// (-1 is 37777777777, eleven digits, F07).
func forCnvOutO(env *corevms.Environment, argv []uint32) (uint32, error) {
	return storeRightJustified(env, arg(argv, 1), strconv.FormatUint(uint64(arg(argv, 0)), 8))
}

// forCnvOutZ is FOR$CNV_OUT_Z: the value as an unsigned hexadecimal
// integer, its letters uppercase (-1 is FFFFFFFF, F09).
func forCnvOutZ(env *corevms.Environment, argv []uint32) (uint32, error) {
	return storeRightJustified(env, arg(argv, 1), strings.ToUpper(strconv.FormatUint(uint64(arg(argv, 0)), 16)))
}
