// Package dbgtable holds what govax's compilers write into a MACRO file for
// the tools that read it afterwards (govax's MACRO, the traceback, the
// debugger), in the forms both compilers can share (docs/planning/PHASE-132 -
// PLI compiler usability.md, Decision 7).
//
// The compilers write MACRO-32 source, and MACRO's records know nothing of the
// language a program was written in. So a compiler says what it knows in
// comments, which real MACRO ignores and govax's tools recognize: a marker at
// the top of the file, each source line as a comment before the code it
// starts, and (FORTRAN's, in internal/fortran/dbgtable for now) a table of
// the program's variables.
//
// This package has the PL/I compiler's forms. A source line's comment is the
// form FORTRAN's compiler writes too (macgen.Writer.SourceLineAt): a
// semicolon, the line's number in five columns (an included line's depth
// first), two blanks, and the text.
//
//	;   12      I = I + 1;
//	;1  13      DECLARE X FIXED;
//
// A PL/I program's code isn't all in source order: a begin block's or an
// internal procedure's code is its own routine, and a loop's test may follow
// its body. So the compiler also writes a repeat mark, the number and an
// equals sign, where code of a line already shown starts again:
//
//	;   12=
//
// The marker, PLIMarker, has govax's MACRO number the traceback records'
// lines by these comments and name the routines as VAX-11 PL/I does
// (PLIRoutine).
//
// A leaf package: the compiler writes these forms and the tools read them,
// and neither should need the other.
package dbgtable

import (
	"strconv"
	"strings"
)

// PLIMarker is a comment line the PL/I compiler writes at the top of a MACRO
// file unless /DEBUG=NOTRACEBACK. govax's MACRO, seeing it among the
// program's own lines, gives the object's traceback records a line-number
// table of the PL/I lines the comments below it give (PLILine), and names the
// routines in them as PLIRoutine does, so that a traceback shows the PL/I
// line and the procedure's own name. Real MACRO reads it as the comment it
// is.
const PLIMarker = "; TBT$ PLI: a traceback's lines and routines are the PL/I program's below"

// SourceLinePrefix is how long the part before a source line's text is in a
// MACRO file.
const SourceLinePrefix = 8

// SourceLine reports whether a line of a MACRO file is a line of the source,
// as the code generators write them (macgen.Writer.SourceLineAt): a
// semicolon, an include depth if any, and a number, then two blanks. It says
// which number.
func SourceLine(record string) (number int, ok bool) {
	if !strings.HasPrefix(record, ";") || len(record) < SourceLinePrefix {
		return 0, false
	}

	field := strings.TrimSpace(record[1:6])
	if record[6] != ' ' || record[7] != ' ' {
		return 0, false
	}

	// An included line's depth comes first, with blanks between.
	if i := strings.LastIndexByte(field, ' '); i >= 0 {
		field = field[i+1:]
	}

	n, err := strconv.Atoi(field)

	return n, err == nil && n > 0
}

// RepeatLine is the repeat mark for line number: the code after it is that
// line's, whose text was shown before.
func RepeatLine(number int) string {
	s := strconv.Itoa(number)
	if len(s) < 5 {
		s = strings.Repeat(" ", 5-len(s)) + s
	}

	return ";" + s + "="
}

// repeatedLine reports whether a line of a MACRO file is a repeat mark, and
// for which line.
func repeatedLine(record string) (number int, ok bool) {
	record = strings.TrimRight(record, " \t\r")

	body, found := strings.CutSuffix(record, "=")
	if !found || !strings.HasPrefix(body, ";") {
		return 0, false
	}

	n, err := strconv.Atoi(strings.TrimSpace(body[1:]))

	return n, err == nil && n > 0
}

// PLILine reports whether a line of a PL/I program's MACRO file says which
// PL/I line the code after it is: a source line's comment, or a repeat mark.
func PLILine(record string) (number int, ok bool) {
	if n, ok := SourceLine(record); ok {
		return n, true
	}

	return repeatedLine(record)
}

// PLIRoutine is the name a traceback gives a PL/I routine whose MACRO name is
// name. The compiler names a nested routine for its parents
// (OUTER.INNER.BEGIN$21), since two blocks may have internal procedures of
// one name; VAX-11 PL/I's traceback shows the routine's own name, and
// BEGIN%n for an unlabeled begin block, n its line (the 1983 manual's 5.1.2).
// An ON-unit is a block too, ON$n in MACRO, and shows as one, BEGIN%n at the
// ON statement's line (ours, unconfirmed: the manual names only blocks and
// GET and PUT statements).
func PLIRoutine(name string) string {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}

	for _, prefix := range []string{"BEGIN$", "ON$"} {
		if digits, ok := strings.CutPrefix(name, prefix); ok && allDigits(digits) {
			return "BEGIN%" + digits
		}
	}

	return name
}

// allDigits reports whether s is one or more decimal digits.
func allDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}

	return true
}
