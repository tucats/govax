package librtl

import (
	"github.com/tucats/govax/internal/corevms"
)

// The locale routines (docs/planning/PHASE-54, "Locale"): LIB$DIGIT_SEP,
// LIB$RADIX_POINT, LIB$CURRENCY, and LIB$LP_LINES. Each returns what a
// logical name says, for programs (BASIC's, implicitly) that format
// numbers and listings: a system manager defines the name system-wide,
// and a user can override it with a process logical name.

// localeName translates a locale logical name in the process's tables
// (lnm.Database.TranslateLocale).
func localeName(env *corevms.Environment, name string) (string, bool) {
	return env.Logicals.TranslateLocale(name)
}

// localeString is LIB$DIGIT_SEP's, LIB$RADIX_POINT's, and LIB$CURRENCY's
// work:
//
//	LIB$xxx string.wt.dx [,resultant-length.wwu.r]
//
// The logical name's translation, or fallback when it has none, is
// written to string by its class, and resultant-length (if given) gets
// the characters written, the truncated length when it was cut. It
// returns SS$_NORMAL, LIB$_STRTRU, LIB$_INVSTRDES, or LIB$_INSVIRMEM.
func localeString(env *corevms.Environment, argv []uint32, name, fallback string) (uint32, error) {
	text, ok := localeName(env, name)
	if !ok {
		text = fallback
	}

	stored, truncated, err := writeString(env, arg(argv, 0), text)
	if err != nil {
		return stringFailure(env, err)
	}

	if addr := arg(argv, 1); addr != 0 {
		if err := env.Memory().StoreWord(env.CPU(), addr, uint16(stored)); err != nil {
			return memoryFault(env, writing(err))
		}
	}

	if truncated {
		return libStrTru, nil
	}

	return ssNormal, nil
}

// libDigitSep is LIB$DIGIT_SEP (LIB-119): SYS$DIGIT_SEP, or a comma, the
// separator of groups of three digits (3,006,854).
func libDigitSep(env *corevms.Environment, argv []uint32) (uint32, error) {
	return localeString(env, argv, "SYS$DIGIT_SEP", ",")
}

// libRadixPoint is LIB$RADIX_POINT (LIB-312): SYS$RADIX_POINT, or a
// period, the separator of a number's integer and fraction.
func libRadixPoint(env *corevms.Environment, argv []uint32) (uint32, error) {
	return localeString(env, argv, "SYS$RADIX_POINT", ".")
}

// libCurrency is LIB$CURRENCY (LIB-58): SYS$CURRENCY, or a dollar sign.
func libCurrency(env *corevms.Environment, argv []uint32) (uint32, error) {
	return localeString(env, argv, "SYS$CURRENCY", "$")
}

// libLpLines is LIB$LP_LINES (LIB-266), with no arguments: the number of
// lines on a printer page, SYS$LP_LINES's value from 30 to 255, else 66
// (lnm.Database.PrinterLines, which the compilers' listings share).
func libLpLines(env *corevms.Environment, _ []uint32) (uint32, error) {
	return uint32(env.Logicals.PrinterLines()), nil
}
