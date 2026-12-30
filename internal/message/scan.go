package message

import (
	"strings"
)

// A token is one word of a statement.
type token struct {
	kind tokenKind

	// text is the token as the source has it. upper is the same in upper
	// case, which is how names and keywords are compared: the language
	// does not distinguish case outside a message's text.
	text, upper string

	// value is a number token's value.
	value int32

	// line is the index of the token's source line, and offset the byte
	// in that line where it starts.
	line, offset int
}

type tokenKind int

const (
	// tokenEnd is the end of the statement: the end of its last line, or
	// the comment that ends it.
	tokenEnd tokenKind = iota

	// tokenSymbol is a run of letters, digits, dollar signs, and
	// underscores that is not a number: a name or a keyword.
	tokenSymbol

	// tokenNumber is a decimal number, or a number after a radix operator
	// (^X, ^O, ^D).
	tokenNumber

	// tokenPunct is any other single character.
	tokenPunct
)

// is reports whether the token is the punctuation character c.
func (t token) is(c byte) bool {
	return t.kind == tokenPunct && t.text[0] == c
}

// scanner reads the tokens of one statement at a time from the lines of a
// compilation. A statement is one line, or several when each but the last
// ends with a hyphen.
type scanner struct {
	lines []Line

	// line and offset are the place of the next character to read.
	line, offset int

	// last is the index of the last line that the current statement has
	// reached, which grows as hyphens continue it.
	last int

	// peeked holds a token that was looked at and not yet taken.
	peeked    token
	hasPeeked bool
}

// begin starts a statement at the given line.
func (s *scanner) begin(line int) {
	s.line, s.offset, s.last = line, 0, line
	s.hasPeeked = false
}

// peek returns the next token without taking it.
func (s *scanner) peek() token {
	if !s.hasPeeked {
		s.peeked = s.scan()
		s.hasPeeked = true
	}

	return s.peeked
}

// next takes the next token.
func (s *scanner) next() token {
	t := s.peek()
	s.hasPeeked = false

	return t
}

// symbolChar reports whether c may be part of a symbol: a letter, a digit, a
// dollar sign, or an underscore.
func symbolChar(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '$' || c == '_'
}

// scan reads one token at the scanner's place.
func (s *scanner) scan() token {
	for {
		text := s.lines[s.line].Text

		// Spaces and tabs separate tokens and mean nothing more.
		for s.offset < len(text) && (text[s.offset] == ' ' || text[s.offset] == '\t') {
			s.offset++
		}

		// The end of the line, or a comment, ends the statement.
		if s.offset >= len(text) || text[s.offset] == '!' {
			return token{kind: tokenEnd, line: s.line, offset: s.offset}
		}

		// A hyphen with nothing after it but a comment continues the
		// statement on the next line. The hyphen itself is not a token.
		if text[s.offset] == '-' && blankOrComment(text[s.offset+1:]) && s.line+1 < len(s.lines) {
			s.line++
			s.offset = 0
			s.last = s.line

			continue
		}

		break
	}

	text := s.lines[s.line].Text
	start := s.offset
	c := text[start]

	t := token{line: s.line, offset: start}

	switch {
	case symbolChar(c):
		for s.offset < len(text) && symbolChar(text[s.offset]) {
			s.offset++
		}

		t.text = text[start:s.offset]

		if v, ok := parseNumber(t.text, 10); ok {
			t.kind, t.value = tokenNumber, v
		} else {
			t.kind = tokenSymbol
		}

	case c == '^' && start+1 < len(text) && radixOf(text[start+1]) != 0:
		// A radix operator and the digits after it are one number.
		radix := radixOf(text[start+1])
		s.offset = start + 2

		for s.offset < len(text) && symbolChar(text[s.offset]) {
			s.offset++
		}

		t.text = text[start:s.offset]

		if v, ok := parseNumber(text[start+2:s.offset], radix); ok {
			t.kind, t.value = tokenNumber, v
		} else {
			// Digits that the radix does not have: the token is
			// left as punctuation, which no statement accepts.
			t.kind = tokenPunct
		}

	default:
		s.offset++
		t.kind, t.text = tokenPunct, text[start:s.offset]
	}

	t.upper = strings.ToUpper(t.text)

	return t
}

// blankOrComment reports whether the rest of a line holds nothing that
// belongs to a statement.
func blankOrComment(rest string) bool {
	rest = strings.TrimLeft(rest, " \t")

	return rest == "" || rest[0] == '!'
}

// radixOf is the radix that a letter after a circumflex selects: X for
// hexadecimal, O for octal, D for decimal. It is 0 for any other letter.
func radixOf(c byte) int {
	switch c {
	case 'X', 'x':
		return 16
	case 'O', 'o':
		return 8
	case 'D', 'd':
		return 10
	}

	return 0
}

// parseNumber reads digits in a radix. It refuses an empty string, a
// character that is not a digit of the radix, and a value that does not fit
// in 32 bits. A value above the greatest positive longword wraps to a
// negative one, as a VAX longword does.
func parseNumber(digits string, radix int) (int32, bool) {
	if digits == "" {
		return 0, false
	}

	var v uint64

	for i := 0; i < len(digits); i++ {
		d := digitValue(digits[i])
		if d < 0 || d >= radix {
			return 0, false
		}

		v = v*uint64(radix) + uint64(d)
		if v > 0xFFFFFFFF {
			return 0, false
		}
	}

	return int32(uint32(v)), true
}

// digitValue is the value of a digit character, or -1.
func digitValue(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	}

	return -1
}

// delimited reads a text up to its closing delimiter, starting at the
// scanner's place, which is just after the opening one. The text stays on
// its line: there is no continuation inside it, and an exclamation point in
// it is not a comment. It returns false if the line ends first.
func (s *scanner) delimited(closing byte) (string, bool) {
	text := s.lines[s.line].Text

	end := strings.IndexByte(text[s.offset:], closing)
	if end < 0 {
		s.offset = len(text)

		return "", false
	}

	body := text[s.offset : s.offset+end]
	s.offset += end + 1

	return body, true
}

// rest takes what is left of the current line, without its leading and
// trailing blanks. The .TITLE directive reads its title this way: a title
// may hold an exclamation point or end with a hyphen.
func (s *scanner) rest() string {
	text := s.lines[s.line].Text
	body := strings.Trim(text[s.offset:], " \t")
	s.offset = len(text)

	return body
}

// column is the position on a listing of the byte at offset in a line: the
// number of columns before it once each tab has moved to the next multiple
// of 8.
func column(text string, offset int) int {
	col := 0

	for i := 0; i < offset && i < len(text); i++ {
		if text[i] == '\t' {
			col = (col/8 + 1) * 8
		} else {
			col++
		}
	}

	return col
}
