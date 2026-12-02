package sema

// builtinKind is whether a built-in is a function or a subroutine.
type builtinKind int

// The kinds of built-in; notBuiltin is the zero value, a name that is
// neither.
const (
	notBuiltin builtinKind = iota
	builtinFunction
	builtinSubroutine
)

// builtins are VAX-11 PL/I's built-in functions (the 1983 manual's Table
// 19-1 and its 19.2 descriptions) and built-in subroutines (Table 16-5's
// file subroutines, and RESIGNAL, 15.1.6). A name here, used undeclared
// before an argument list, is the built-in (13.1.5); declared BUILTIN, it
// is the built-in with or without one. What each computes is a later
// phase's.
var builtins = map[string]builtinKind{}

func init() {
	for _, name := range []string{
		// Arithmetic.
		"ABS", "ADD", "CEIL", "DIVIDE", "FLOOR", "MAX", "MIN", "MOD", "MULTIPLY",
		"ROUND", "SIGN", "TRUNC",
		// Mathematical.
		"ACOS", "ASIN", "ATAN", "ATAND", "ATANH", "COS", "COSD", "COSH", "EXP",
		"LOG", "LOG10", "LOG2", "SIN", "SIND", "SINH", "SQRT", "TAN", "TAND", "TANH",
		// String handling.
		"BOOL", "COLLATE", "COPY", "HIGH", "INDEX", "LENGTH", "LOW", "SEARCH",
		"STRING", "SUBSTR", "TRANSLATE", "TRIM", "VERIFY",
		// Conversion.
		"BINARY", "BIN", "BIT", "BYTE", "CHARACTER", "DECIMAL", "DEC", "FIXED", "FLOAT", "RANK",
		"UNSPEC",
		// Condition handling, and DATAFIELD, govax's extension for GET
		// DATA (PHASE-134).
		"ONARGSLIST", "ONCODE", "ONFILE", "ONKEY", "DATAFIELD", "ONSOURCE", "ONCHAR",
		// Array handling, and IBM's array built-ins, a govax extension.
		"DIMENSION", "DIM", "HBOUND", "LBOUND", "SUM", "PROD", "ANY", "ALL", "POLY",
		// Storage.
		"ADDR", "ALLOCATION", "ALLOCN", "INT", "NULL", "OFFSET", "POINTER", "PTR", "POSINT", "SIZE",
		// Timekeeping, file control, and the rest.
		"DATE", "TIME", "LINENO", "PAGENO", "DESCRIPTOR", "VALID",
		// IBM's string and date built-ins, a govax extension
		// (ibmstrings.go).
		"UPPERCASE", "LOWERCASE", "REPEAT", "LEFT", "RIGHT", "CENTER", "CENTRE",
		"REVERSE", "INDEXR", "SEARCHR", "VERIFYR", "TALLY", "MAXLENGTH", "DATETIME",
		// IBM's integer and arithmetic built-ins (ibmints.go).
		"REM", "IAND", "IOR", "IEOR", "INOT", "ISLL", "ISRL", "RAISE2", "PRECISION", "PREC", "SUBTRACT",
		// IBM's complex built-ins (complexfns.go).
		"COMPLEX", "CPLX", "REAL", "IMAG", "CONJG",
	} {
		builtins[name] = builtinFunction
	}

	for _, name := range []string{
		"DISPLAY", "EXTEND", "FLUSH", "NEXT_VOLUME", "NXTVOL", "REWIND", "SPACEBLOCK", "RESIGNAL",
	} {
		builtins[name] = builtinSubroutine
	}
}

// clockBuiltin types DATE() or TIME() (19.2): no arguments, the date as
// CHARACTER(6) yymmdd and the time of day as CHARACTER(8) hhmmssxx, read
// when the program runs (the run-time library asks $NUMTIM). The
// preprocessor's %DATE and %TIME, the compilation's, are prep's.
func (a *analyzer) clockBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 0, 0) {
		return &broken{pos: c.pos}
	}

	n := 6
	if fn == FnTime {
		n = 8
	}

	return &BuiltinCall{Fn: fn, T: Char(n), Pos: c.pos}
}
