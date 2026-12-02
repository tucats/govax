package lex

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// MaxName is the longest an identifier may be: "An identifier can have
// from 1 to 31 characters" (7.2.3.1).
const MaxName = 31

// MaxBitText is the most characters a bit-string constant may have between
// its apostrophes (8.4.1: "a maximum of 1000 characters").
const MaxBitText = 1000

// MaxRepeat is the largest replication factor the lexer accepts: the
// longest a string may be (32767, 8.3 and 8.4), since a larger factor
// could make only a string too long. The manual sets no limit of its own;
// this one is govax's (unconfirmed).
const MaxRepeat = 32767

// Lex splits one file's text into tokens, reporting what isn't a token to
// messages. The list always ends with an EOF token, at the text's end.
func Lex(text *source.Text, messages *diag.List) []Token {
	l := &lexer{text: text, messages: messages}

	for {
		l.skipBlanks()

		if l.i >= len(text.Chars) {
			break
		}

		l.token()
	}

	end := len(text.Chars)
	eof := Token{Kind: EOF, Source: text, Start: end, End: end}

	if end > 0 {
		eof.Pos = text.Pos[end-1]
	}

	return append(l.tokens, eof)
}

// lexer is one lexing of a text.
type lexer struct {
	text     *source.Text
	messages *diag.List
	tokens   []Token
	i        int // the next character
}

// at is the character at index i, or 0 past the end, so the scanner can
// look ahead without checking the length.
func (l *lexer) at(i int) byte {
	if i < len(l.text.Chars) {
		return l.text.Chars[i]
	}

	return 0
}

// report reports the message ident about the character at index i.
func (l *lexer) report(ident string, i int, args ...any) {
	l.messages.Report(ident, l.text.Position(i), args...)
}

// add appends a token of the characters from start to the current index.
func (l *lexer) add(kind Kind, start int) *Token {
	text := string(l.text.Chars[start:l.i])
	l.tokens = append(l.tokens, Token{
		Kind:   kind,
		Text:   text,
		Value:  text,
		Repeat: 1,
		Source: l.text,
		Start:  start,
		End:    l.i,
		Pos:    l.text.Pos[start],
	})

	return &l.tokens[len(l.tokens)-1]
}

// isBlank reports whether c separates tokens as a blank does: a blank, a
// tab, a line end, or a form feed (7.2.2: "spaces, tabs, and line-end
// characters").
func isBlank(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\f', '\v', '\r':
		return true
	}

	return false
}

// isLetter, isDigit, and isNameChar are the characters of identifiers
// (7.2.3.1): a name starts with a letter, a dollar sign, or an underscore,
// and goes on with those and digits.
func isLetter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '$' || c == '_'
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isNameChar(c byte) bool {
	return isLetter(c) || isDigit(c)
}

// skipBlanks moves past blanks.
func (l *lexer) skipBlanks() {
	for l.i < len(l.text.Chars) && isBlank(l.text.Chars[l.i]) {
		l.i++
	}
}

// token reads the token at the current index, which isn't a blank.
func (l *lexer) token() {
	c := l.at(l.i)

	switch {
	case isLetter(c):
		l.name()
	case isDigit(c), c == '.' && isDigit(l.at(l.i+1)):
		l.number()
	case c == '\'':
		l.str(l.i, 1, false)
	case c == '(' && l.replication():
		// replication read the factor and the string after it.
	default:
		l.operator()
	}
}

// name reads an identifier.
func (l *lexer) name() {
	start := l.i
	for isNameChar(l.at(l.i)) {
		l.i++
	}

	tok := l.add(Ident, start)
	tok.Value = strings.ToUpper(tok.Text)

	if len(tok.Text) > MaxName {
		l.report("NAMELONG", start, tok.Text, MaxName)
	}
}

// digits moves past a run of decimal digits and returns how many there
// were.
func (l *lexer) digits() int {
	n := 0
	for isDigit(l.at(l.i)) {
		l.i++
		n++
	}

	return n
}

// number reads a numeric constant: digits with an optional decimal point,
// then perhaps an exponent (a Float) or a B (a BinaryNumber). A sign is
// never part of the constant: -5 is the prefix operator - applied to 5,
// as in every PL/I expression (12.2.1).
func (l *lexer) number() {
	start := l.i
	whole := l.digits()
	fraction := 0

	if l.at(l.i) == '.' {
		l.i++
		fraction = l.digits()
	}

	kind := Number

	switch c := l.at(l.i); {
	case c == 'E' || c == 'e':
		// An exponent: E, a sign perhaps, and at least one digit. Anything
		// else after the E (1ELSE) is a number run into a name, below.
		j := l.i + 1
		if l.at(j) == '+' || l.at(j) == '-' {
			j++
		}

		if isDigit(l.at(j)) {
			l.i = j
			l.digits()

			kind = Float
		}

	case (c == 'B' || c == 'b') && (!isNameChar(l.at(l.i+1)) || imaginaryAt(l, l.i+1)):
		l.i++
		kind = BinaryNumber
	}

	// IBM's imaginary constant (a govax extension, PHASE-136's A.3): the
	// letter I right after a number, 27I, 3.968E10I.
	imaginary := imaginaryAt(l, l.i)
	if imaginary {
		l.i++
	}

	// A number can't run into a name: there is no telling where 1TO or
	// 1ELSE would end. The whole run is one Bad token, reported once.
	if isNameChar(l.at(l.i)) {
		for isNameChar(l.at(l.i)) || l.at(l.i) == '.' {
			l.i++
		}

		tok := l.add(Bad, start)
		l.report("BADNUMBER", start, tok.Text)

		return
	}

	tok := l.add(kind, start)
	tok.Value = strings.ToUpper(tok.Text)
	tok.Precision = whole + fraction
	tok.Imaginary = imaginary

	if imaginary {
		tok.Value = tok.Value[:len(tok.Value)-1]
	}

	if kind != Float {
		tok.Scale = fraction
	}
}

// imaginaryAt reports whether the text at i is an imaginary constant's I:
// the letter, either case, with no name character after it.
func imaginaryAt(l *lexer, i int) bool {
	c := l.at(i)

	return (c == 'I' || c == 'i') && !isNameChar(l.at(i+1))
}

// replication reads a replication factor and the string it applies to,
// (r)'string' (8.4.5), when the parenthesis at the current index begins
// one, and reports whether it did. Blanks may stand inside the parentheses
// and before the string. Anything else beginning with a parenthesis is
// left to operator.
func (l *lexer) replication() bool {
	start := l.i
	j := l.i + 1

	for isBlank(l.at(j)) {
		j++
	}

	digits := j
	for isDigit(l.at(j)) {
		j++
	}

	factor := string(l.text.Chars[digits:j])

	for isBlank(l.at(j)) {
		j++
	}

	if factor == "" || l.at(j) != ')' {
		return false
	}

	j++
	for isBlank(l.at(j)) {
		j++
	}

	if l.at(j) != '\'' {
		return false
	}

	repeat, err := strconv.Atoi(factor)
	if err != nil || repeat > MaxRepeat {
		l.report("REPEATBIG", digits, factor, MaxRepeat)

		repeat = 1
	}

	l.str(j, repeat, true)

	tok := &l.tokens[len(l.tokens)-1]
	tok.Start = start
	tok.Pos = l.text.Pos[start]
	tok.Text = string(l.text.Chars[start:tok.End])

	return true
}

// str reads the string constant whose opening apostrophe is at index
// start, a character string or, with a B suffix, a bit string. The source
// pass has made sure it has a closing apostrophe and taken the line ends
// out of it.
func (l *lexer) str(start, repeat int, replicated bool) {
	var value strings.Builder

	l.i = start + 1

	for l.i < len(l.text.Chars) {
		c := l.text.Chars[l.i]
		l.i++

		if c != '\'' {
			value.WriteByte(c)

			continue
		}

		if l.at(l.i) != '\'' {
			break
		}

		value.WriteByte('\'')
		l.i++
	}

	textEnd := l.i - 1 // the closing apostrophe
	kind, base := String, 0

	// IBM's X (characters, two hex digits each) and XN (a FIXED BINARY
	// value) suffixes, a govax extension, as B's are read; but only after
	// a string of hex digits, so that a string followed by the name X,
	// as a preprocessor's value may make, is read as it always was.
	if _, hex := hexDigits(value.String()); !hex {
		// Not a hexadecimal constant.
	} else if c := l.at(l.i); c == 'X' || c == 'x' {
		switch n := l.at(l.i + 1); {
		case !isNameChar(n):
			l.i++
			l.hexString(start, value.String(), repeat, replicated)

			return
		case (n == 'N' || n == 'n') && !isNameChar(l.at(l.i+2)):
			l.i += 2
			l.hexNumber(start, value.String())

			return
		}
	}

	// A B straight after the closing apostrophe, alone or with a digit 1
	// to 4, makes a bit string; a longer name ('A'BY) is a name of its own.
	if c := l.at(l.i); c == 'B' || c == 'b' {
		switch n := l.at(l.i + 1); {
		case !isNameChar(n):
			kind, base = BitString, 1
			l.i++
		case n >= '1' && n <= '4' && !isNameChar(l.at(l.i+2)):
			kind, base = BitString, int(n-'0')
			l.i += 2
		}
	}

	tok := l.add(kind, start)
	tok.Value = value.String()
	tok.Repeat, tok.Replicated = repeat, replicated

	if kind == BitString {
		tok.Base = base
		tok.Value = l.bits(tok.Value, base, start+1, textEnd)
	}
}

// hexString is IBM's 'hh...'X: a character string, each pair of hex
// digits one character (an underscore is skipped; str has checked that
// the rest are hex digits). An odd count is reported.
func (l *lexer) hexString(start int, chars string, repeat int, replicated bool) {
	digits, _ := hexDigits(chars)

	if len(digits)%2 != 0 {
		l.report("HEXODD", start, chars)
	}

	var value strings.Builder

	for k := 0; k+1 < len(digits); k += 2 {
		value.WriteByte(byte(digits[k]<<4 | digits[k+1]))
	}

	tok := l.add(String, start)
	tok.Value = value.String()
	tok.Repeat, tok.Replicated = repeat, replicated
}

// hexNumber is IBM's 'h...'XN: a FIXED BINARY(31) constant, its digits
// (at most 8, an underscore skipped; str has checked them) a longword's
// bits, so 'FFFFFFFF'XN is -1. IBM's 9 to 16 digits, FIXED BINARY(63),
// VAX-11 PL/I has no type for.
func (l *lexer) hexNumber(start int, chars string) {
	digits, _ := hexDigits(chars)

	var v uint32

	if len(digits) == 0 || len(digits) > 8 {
		l.report("HEXLONG", start, chars)
	} else {
		for _, d := range digits {
			v = v<<4 | uint32(d)
		}
	}

	tok := l.add(HexNumber, start)
	tok.Value = strconv.FormatInt(int64(int32(v)), 10)
	tok.Precision = 31
}

// hexDigits is a hex constant's digits' values, underscores left out; ok
// is false if a character is neither.
func hexDigits(chars string) ([]int, bool) {
	var digits []int

	for k := 0; k < len(chars); k++ {
		if chars[k] == '_' {
			continue
		}

		d, ok := hexDigit(chars[k])
		if !ok {
			return digits, false
		}

		digits = append(digits, d)
	}

	return digits, true
}

// bits is a bit-string constant's characters, between its apostrophes at
// first and end, as bits: each character base bits, most significant
// first (8.4.1). A character that isn't a digit of the base stands for
// zeros; the first such is reported, and no more of the same constant.
func (l *lexer) bits(chars string, base, first, end int) string {
	if end-first > MaxBitText {
		l.report("BITLONG", first-1, MaxBitText)
	}

	var b strings.Builder

	reported := false

	for k := 0; k < len(chars); k++ {
		digit, ok := hexDigit(chars[k])
		if !ok || digit >= 1<<base {
			if !reported {
				l.report("BITDIGIT", l.digitIndex(first, end, k), string(chars[k]), base)
			}

			digit, reported = 0, true
		}

		for bit := base - 1; bit >= 0; bit-- {
			b.WriteByte('0' + byte(digit>>bit&1))
		}
	}

	return b.String()
}

// digitIndex is the index in the text of a bit string's k'th character,
// counting a doubled apostrophe as one.
func (l *lexer) digitIndex(first, end, k int) int {
	i := first
	for ; k > 0 && i < end; k-- {
		if l.at(i) == '\'' {
			i++
		}

		i++
	}

	return i
}

// hexDigit is the value of a digit of base 16 or less, in either case.
func hexDigit(c byte) (int, bool) {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	}

	return 0, false
}

// operators are the operators and punctuation, longest first so that **
// is found before *, and ^= before ^. Two-character operators must be
// written without blanks between their characters (7.2.2).
var operators = []struct {
	text string
	kind Kind
}{
	{"**", Power}, {"^>", NotGt}, {"^<", NotLt}, {"^=", Ne}, {">=", Ge}, {"<=", Le},
	{"||", Concat}, {"!!", Concat}, {"->", Arrow},
	{"+", Plus}, {"-", Minus}, {"*", Star}, {"/", Slash},
	{">", Gt}, {"<", Lt}, {"=", Eq}, {"^", Not}, {"&", And}, {"|", Or}, {"!", Or},
	{"(", LParen}, {")", RParen}, {",", Comma}, {";", Semi}, {".", Period}, {":", Colon},
	{"%", Percent},
}

// operator reads an operator or punctuation mark, or reports a character
// that begins no token and moves past it.
func (l *lexer) operator() {
	start := l.i

	for _, op := range operators {
		if l.match(op.text) {
			l.i += len(op.text)
			l.add(op.kind, start)

			return
		}
	}

	l.report("BADCHAR", start, shown(l.at(start)))
	l.i++
}

// match reports whether the text at the current index begins with s.
func (l *lexer) match(s string) bool {
	for k := 0; k < len(s); k++ {
		if l.at(l.i+k) != s[k] {
			return false
		}
	}

	return true
}

// shown is a character as a message names it: itself in apostrophes if it
// prints, else its code in hexadecimal.
func shown(c byte) string {
	if c >= ' ' && c < 0x7F {
		return "'" + string(c) + "'"
	}

	return "%X" + strings.ToUpper(strconv.FormatInt(int64(c), 16))
}
