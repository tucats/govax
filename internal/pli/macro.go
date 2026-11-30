package pli

import (
	"fmt"
	"strings"
)

// This file is the little MACRO-32 layout the compiler's skeleton needs:
// comments, directives, and the source as comment lines. Phase 120's
// subtask 2 moves FORTRAN's MACRO writer to internal/macgen, to be shared
// by both compilers (Decision 4), and this file gives way to it.

// maxLine is the longest source line MACRO-32 accepts: "a source line can
// be up to 132 characters long" (the VAX MACRO and Instruction Set
// Reference Manual). A tab counts as one character.
const maxLine = 132

// macroWriter builds a MACRO-32 source file a line at a time. It never
// writes a line MACRO can't read: long lines are continued, and control
// characters are made visible.
type macroWriter struct {
	lines []string
}

// blank writes an empty line.
func (w *macroWriter) blank() {
	w.lines = append(w.lines, "")
}

// directive writes a directive (or any statement) at the first tab stop:
// "\t.END".
func (w *macroWriter) directive(text string) {
	w.lines = append(w.lines, "\t"+text)
}

// comment writes a line that is only a comment: "; text", or ";" alone for
// empty text, continued on further comment lines if it is too long.
func (w *macroWriter) comment(text string) {
	text = strings.TrimRight(printable(text), " \t")
	if text == "" {
		w.lines = append(w.lines, ";")

		return
	}

	for len(text) > maxLine-2 {
		w.lines = append(w.lines, "; "+text[:maxLine-2])
		text = text[maxLine-2:]
	}

	w.lines = append(w.lines, "; "+text)
}

// sourceLine writes one line of the PL/I source as a comment, with its
// line number, and for a line of a %INCLUDE file the depth it is included
// at (1 to 4) before the number, as FORTRAN's MACRO files mark included
// lines:
//
//	;   12  DECLARE COUNT FIXED BINARY(31);
//	;1   3  DECLARE LIMIT FIXED BINARY(31) STATIC INITIAL(100);
//
// The prefix (";", the number in five columns, two blanks) is 8
// characters, one tab stop, so a source line written with tabs keeps its
// layout. A line too long for MACRO is continued on further comment lines
// whose prefix shows a "-" where the number was. (PL/I reads every column
// of a line, so its lines can be longer than FORTRAN's.)
func (w *macroWriter) sourceLine(depth, number int, text string) {
	text = strings.TrimRight(printable(text), " \t")

	prefix := fmt.Sprintf(";%5d  ", number)
	if depth > 0 {
		prefix = fmt.Sprintf(";%d%4d  ", depth, number)
	}

	if len(prefix) != 8 {
		// A line number too long for its columns: the prefix is longer,
		// and the line's tabs no longer line up, but it is all there.
		prefix = fmt.Sprintf(";%d ", number)
		if depth > 0 {
			prefix = fmt.Sprintf(";%d:%d ", depth, number)
		}
	}

	room := maxLine - len(prefix)

	for len(text) > room {
		w.lines = append(w.lines, prefix+text[:room])
		text = text[room:]
		prefix = ";    -  "
		room = maxLine - len(prefix)
	}

	w.lines = append(w.lines, strings.TrimRight(prefix+text, " "))
}

// printable replaces the characters a MACRO source line shouldn't hold
// (control characters other than tab, and DEL) with "?", so a stray form
// feed or escape in a PL/I source can't upset MACRO or a terminal showing
// the .MAR file.
func printable(text string) string {
	b := []byte(text)

	for i, c := range b {
		if (c < ' ' && c != '\t') || c == 0x7F {
			b[i] = '?'
		}
	}

	return string(b)
}
