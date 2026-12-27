package prep

import (
	"github.com/tucats/govax/internal/pli/source"
)

// The listing is the compiler's (internal/pli/listing, with /LIST and /SHOW),
// but only the preprocessor knows what it needs of the source: which
// lines were used, which passed over, which a procedure's, and where the
// listing control statements stand (the 1983 manual's Table 3-2, 20.2.3.15
// to 17, 21, and 22; PHASE-122's A.10). This file keeps that record, and
// Output hands it on beside the lines.

// Mark is what the listing shows beside a line, a set of Table 3-2's
// marks: a line may be both a procedure's and passed over, say. The
// listing chooses which to print.
type Mark uint8

const (
	// CommentOnly is |: a line with nothing on it but a comment.
	CommentOnly Mark = 1 << iota

	// NotUsed is *: text "not used at compile time", every token on the
	// line passed over by %IF or %GOTO, none obeyed or handed on.
	NotUsed

	// InProcedure is P: a line of a preprocessor procedure's definition,
	// its body through its END.
	InProcedure

	// Included is I: a line of an %INCLUDE file or module.
	Included
)

// String is the marks as the listing's letters, in Table 3-2's order, for
// tests: "|", "*P", "I", "".
func (m Mark) String() string {
	var s string

	for _, mark := range []struct {
		bit    Mark
		letter string
	}{{CommentOnly, "|"}, {NotUsed, "*"}, {InProcedure, "P"}, {Included, "I"}} {
		if m&mark.bit != 0 {
			s += mark.letter
		}
	}

	return s
}

// touch is how a line's tokens were read (input.note): used (obeyed or
// handed on), passed over, or read as a procedure's definition.
type touch uint8

const (
	readUsed touch = 1 << iota
	readPassed
	readDefined
)

// Control is a listing control statement obeyed: %LIST_ALL to
// %NOLIST_SOURCE, %PAGE, %TITLE, or %SBTTL. Each takes effect at the line
// after the one it ends on ("starting with the listing line following
// the %LIST statement", 20.2.3.15; "The first source record following the
// record which contains the %PAGE statement", 20.2.3.17). Those in text
// passed over aren't obeyed, so aren't here. %LIST statements don't nest
// (20.2.3.15): each sets its switch, and the listing keeps no stack.
type Control struct {
	// Statement is the statement's keyword: LIST_ALL, NOLIST_INCLUDE,
	// PAGE, TITLE, SBTTL, and so on.
	Statement string

	// Text is %TITLE's or %SBTTL's text, its expression's value as a
	// string, cut to 30 characters (20.2.3.21, 22); "" for the others.
	Text string

	// At is where its % stands, and End the line its semicolon is on.
	At  source.Pos
	End *source.Line
}

// titleLength is how long a %TITLE's or %SBTTL's text may be: "A maximum
// of 30 characters ... are truncated."
const titleLength = 30

// marks are the marks of each of lines, in order.
func (in *input) marks(lines []*source.Line) []Mark {
	marks := make([]Mark, len(lines))
	blank := map[*source.Text]map[*source.Line]bool{}

	for i, line := range lines {
		how := in.touched[line]

		var m Mark

		if how&readPassed != 0 && how&readUsed == 0 {
			m |= NotUsed
		}

		if how&readDefined != 0 {
			m |= InProcedure
		}

		if line.Depth() > 0 {
			m |= Included
		}

		if how == 0 && commentOnly(line, blank) {
			m |= CommentOnly
		}

		marks[i] = m
	}

	return marks
}

// commentOnly reports whether a line with no tokens holds a comment: text
// in the file, but nothing in the Text the lexer read but blanks (each
// comment a blank there). A line inside a string has characters in the
// Text, so isn't one. cache holds each Text's lines with characters.
func commentOnly(line *source.Line, cache map[*source.Text]map[*source.Line]bool) bool {
	text := line.File.Text
	if text == nil || blankLine(line.Text) {
		return false
	}

	filled, ok := cache[text]
	if !ok {
		filled = map[*source.Line]bool{}

		for i, c := range text.Chars {
			if c != ' ' && c != '\t' && c != '\n' && c != '\f' && text.Pos[i].Line != nil {
				filled[text.Pos[i].Line] = true
			}
		}

		cache[text] = filled
	}

	return !filled[line]
}

// blankLine reports whether a line of a file holds only blanks.
func blankLine(s string) bool {
	for _, c := range s {
		if c != ' ' && c != '\t' && c != '\f' {
			return false
		}
	}

	return true
}
