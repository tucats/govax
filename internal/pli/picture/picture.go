// Package picture is PL/I's PICTURE: a picture's rules, what it edits, and
// how a value is extracted from its characters (the 1983 manual's 8.2.4,
// Tables 8-4 and 8-5; docs/planning/PHASE-124 - PLI strings bits and
// pictures.md, A.6). It is a leaf: sema reads a declaration's picture with
// it and folds constants by it, the IR writes its block for GOVAX$PLIRTL,
// and the tests hold the run time to it.
//
// A picture is a string of picture characters, each optionally preceded by
// an iteration factor (n):
//
//	9         a digit, always shown
//	Z         a digit, a leading zero shown as a blank
//	*         as Z, an asterisk for a blank
//	Y         a digit, every zero shown as a blank
//	T I R     a digit with the sign encoded in it (Table 8-5): T either
//	          sign, I only +, R only -
//	V         the assumed decimal point; no character
//	. , / B   inserted characters (B a blank), shown only once a digit to
//	          their left is significant
//	$ + - S   one alone: a dollar sign, a + for a value of 0 or more, a -
//	          for a negative one, or either sign, before or after all the
//	          digits; two or more: a drifting string, the symbol just left
//	          of the first significant digit, the others digit positions
//	CR DB     two characters for a negative value, two blanks otherwise
//
// The value a picture holds is FIXED DECIMAL(p,q): p its digit positions
// (every 9 Z * Y T I R, and all but the first character of a drifting
// string), q those of them right of V.
//
// Editing is the VAX's EDITPC, given a pattern made from the picture
// (Pattern), with two fix-ups EDITPC has no operator for: a Y position's
// 0 made a blank, and a T, I, or R position's digit made Table 8-5's
// letter when the sign asks for it (Roles marks both). GOVAX$PLIRTL runs
// that pattern; Edit here runs the same pattern the same way, so a
// constant folded when compiling and a value edited when the program runs
// are one rule. Extraction reads each digit position's digit (anything
// else counting as 0) and then requires that editing the value back gives
// the same characters, which is VALID's definition too (19.2: "any of the
// character strings that can be created by the picture").
package picture

import (
	"fmt"
	"math/big"
	"strings"
)

// The EDITPC pattern operators the pattern is made of (the VAX
// Architecture's Table 9-2).
const (
	eoEnd       = 0x00
	eoEndFloat  = 0x01
	eoSetSignif = 0x03
	eoStoreSign = 0x04
	eoLoadFill  = 0x40
	eoLoadSign  = 0x41
	eoLoadPlus  = 0x42
	eoLoadMinus = 0x43
	eoInsert    = 0x44
	eoBlankZero = 0x45
	eoMove      = 0x90
	eoFloat     = 0xA0
)

// The roles of an edited character's position (Roles).
const (
	RoleNone  = 0   // not a digit: an insertion, a sign, a symbol
	RoleDigit = '9' // a digit: 9, Z, *, or a drifting string's
	RoleY     = 'Y' // a digit whose zero is a blank
	RoleT     = 'T' // a digit and either sign
	RoleI     = 'I' // a digit and a + sign
	RoleR     = 'R' // a digit and a - sign
)

// MaxLength is the longest picture accepted, in characters it edits to:
// EO$BLANK_ZERO's count is a byte (govax's limit, unconfirmed).
const MaxLength = 255

// MaxPrecision is the most digit positions a picture may have: its value
// is FIXED DECIMAL(p,q), p at most 31.
const MaxPrecision = 31

// Picture is a picture read and checked.
type Picture struct {
	// Text is the picture with its iteration factors expanded, a
	// character per position, V included; CR and DB as written, every
	// other letter in capitals.
	Text string

	// Length is how many characters a value edits to.
	Length int

	// Precision and Scale are p and q, the FIXED DECIMAL(p,q) value it
	// holds.
	Precision, Scale int

	// Signed is set when the picture can show a sign (S + - CR DB T I R):
	// a negative value given one without is the ERROR condition (A.4).
	Signed bool

	// Roles is each edited character's role (RoleNone, RoleDigit, ...).
	Roles []byte

	// Pattern is the EDITPC pattern that edits p digits into Length
	// characters, ending with EO$END.
	Pattern []byte
}

// Error is a picture against one of 8.2.4.4's rules: Ident is the
// message, BADPICTURE or DUPSIGN, and Rule says which rule.
type Error struct {
	Ident string
	Rule  string
}

func (e *Error) Error() string { return e.Ident + ": " + e.Rule }

func bad(format string, args ...any) *Error {
	return &Error{Ident: "BADPICTURE", Rule: fmt.Sprintf(format, args...)}
}

// token is one picture character, or CR or DB.
type token struct {
	c    byte   // the character, in capitals; 'C' for CR, 'D' for DB
	text string // as written: one character, or CR or DB in their case
}

// isDigit reports whether a picture character is a digit position by
// itself (a drifting string's are counted apart).
func isDigit(c byte) bool { return strings.IndexByte("9Z*YTIR", c) >= 0 }

// isInsertion reports whether a picture character is inserted as it is.
func isInsertion(c byte) bool { return strings.IndexByte(".,/B", c) >= 0 }

// isSymbol reports whether a picture character may drift.
func isSymbol(c byte) bool { return strings.IndexByte("$+-S", c) >= 0 }

// tokens reads a picture's characters, expanding iteration factors.
func tokens(s string) ([]token, *Error) {
	var out []token

	for i := 0; i < len(s); i++ {
		count := 1

		if s[i] == '(' {
			j := strings.IndexByte(s[i:], ')')
			if j < 0 {
				return nil, bad("an iteration factor has no closing parenthesis")
			}

			n := 0
			for _, d := range s[i+1 : i+j] {
				if d < '0' || d > '9' {
					return nil, bad("an iteration factor must be a positive integer")
				}

				n = min(10*n+int(d-'0'), 10*MaxLength)
			}

			if n == 0 {
				return nil, bad("an iteration factor must be a positive integer")
			}

			count = n
			i += j + 1

			if i >= len(s) {
				return nil, bad("an iteration factor must be followed by a picture character")
			}
		}

		c := s[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}

		t := token{c: c, text: s[i : i+1]}

		switch {
		case (c == 'C' || c == 'D') && i+1 < len(s):
			second := s[i+1]
			if second >= 'a' && second <= 'z' {
				second -= 'a' - 'A'
			}

			if c == 'C' && second != 'R' || c == 'D' && second != 'B' {
				return nil, bad("%s is no picture character (CR and DB are)", s[i:i+1])
			}

			if count != 1 {
				return nil, bad("%s can't be repeated", strings.ToUpper(s[i:i+2]))
			}

			t.text = s[i : i+2]
			i++
		case isDigit(c), isInsertion(c), isSymbol(c), c == 'V':
			if c != t.text[0] {
				t.text = string(c)
			}
		default:
			return nil, bad("%q is no picture character", s[i:i+1])
		}

		for range count {
			out = append(out, t)
		}
	}

	return out, nil
}

// Parse reads a picture and checks it by 8.2.4.4's rules, returning the
// first rule it breaks.
func Parse(s string) (*Picture, *Error) {
	toks, err := tokens(s)
	if err != nil {
		return nil, err
	}

	if len(toks) == 0 {
		return nil, bad("a picture must have at least one character")
	}

	// The drifting string: a symbol written more than once, from its first
	// to its last, holding only itself, insertion characters, and V.
	counts := map[byte]int{}
	for _, t := range toks {
		if isSymbol(t.c) {
			counts[t.c]++
		}
	}

	drift, first, last := byte(0), -1, -1

	for _, c := range []byte("$+-S") {
		if counts[c] < 2 {
			continue
		}

		if drift != 0 {
			return nil, bad("a picture may have only one drifting string")
		}

		drift = c
	}

	if drift != 0 {
		for i, t := range toks {
			if t.c == drift {
				if first < 0 {
					first = i
				}

				last = i
			}
		}

		for _, t := range toks[first : last+1] {
			if t.c != drift && !isInsertion(t.c) && t.c != 'V' {
				return nil, bad("a drifting string may hold only its own character, insertion characters, and V")
			}
		}
	}

	inDrift := func(i int) bool { return drift != 0 && i >= first && i <= last }

	if err := checkSigns(toks, drift); err != nil {
		return nil, err
	}

	if err := checkOrder(toks, drift, first, last, inDrift); err != nil {
		return nil, err
	}

	p := &Picture{}
	p.build(toks, drift, first, last, inDrift)

	switch {
	case p.Precision == 0:
		return nil, bad("a picture must have at least one digit position")
	case p.Precision > MaxPrecision:
		return nil, bad("a picture may have at most %d digit positions", MaxPrecision)
	case p.Length > MaxLength:
		return nil, bad("a picture may be at most %d characters long", MaxLength)
	}

	return p, nil
}

// checkSigns checks that a picture has at most one sign: one of S, +, and
// - (alone, or as the drifting string), CR, DB, T, I, or R (DUPSIGN), and
// at most one $ alone besides a drifting string.
func checkSigns(toks []token, drift byte) *Error {
	signs := 0
	seen := map[byte]bool{}

	for _, t := range toks {
		switch {
		case t.c == '+' || t.c == '-' || t.c == 'S':
			if !seen[t.c] || t.c != drift {
				signs++
			}

			seen[t.c] = true
		case t.c == 'C' || t.c == 'D' || t.c == 'T' || t.c == 'I' || t.c == 'R':
			signs++
		}
	}

	if signs > 1 {
		return &Error{Ident: "DUPSIGN", Rule: "only one of S, +, -, CR, DB, T, I, and R may be used"}
	}

	if drift != '$' && strings.Count(textOf(toks), "$") > 1 {
		return bad("a picture may have only one $ besides a drifting string")
	}

	return nil
}

// textOf is the tokens' characters.
func textOf(toks []token) string {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.text)
	}

	return b.String()
}

// checkOrder checks where each character may stand.
func checkOrder(toks []token, drift byte, first, last int, inDrift func(int) bool) *Error {
	vAt := -1
	digitsAt := []int{}
	zero := byte(0) // Z or *, whichever the picture uses

	for i, t := range toks {
		switch {
		case t.c == 'V':
			if vAt >= 0 {
				return bad("a picture may have only one V")
			}

			vAt = i
		case isDigit(t.c):
			digitsAt = append(digitsAt, i)
		case t.c == drift && i != first:
			digitsAt = append(digitsAt, i)
		}

		if t.c == 'Z' || t.c == '*' {
			if zero != 0 && zero != t.c {
				return bad("a picture may not have both Z and *")
			}

			zero = t.c
		}
	}

	if drift != 0 {
		for _, d := range digitsAt {
			if d < first {
				return bad("no digit position may be left of a drifting string")
			}
		}

		if vAt > first && vAt < last {
			for _, d := range digitsAt {
				if d > vAt && !inDrift(d) {
					return bad("with V inside a drifting string, every digit right of V must be in it")
				}
			}
		}
	}

	// Z and *: not right of 9, T, I, R, or a drifting string; right of V
	// only if every digit right of V is one.
	for i, t := range toks {
		if t.c != 'Z' && t.c != '*' {
			continue
		}

		for _, u := range toks[:i] {
			if strings.IndexByte("9TIR", u.c) >= 0 {
				return bad("%c may not stand right of %c", t.c, u.c)
			}
		}

		if drift != 0 && i > last {
			return bad("%c may not stand right of a drifting string", t.c)
		}
	}

	if vAt >= 0 {
		zeros := 0
		after := 0

		for _, d := range digitsAt {
			if d > vAt {
				after++

				if toks[d].c == 'Z' || toks[d].c == '*' {
					zeros++
				}
			}
		}

		if zeros > 0 && zeros != after {
			return bad("right of V, Z or * must be every digit position or none")
		}
	}

	// A single $ + - S before or after every digit; CR and DB after.
	for i, t := range toks {
		single := isSymbol(t.c) && t.c != drift
		if !single && t.c != 'C' && t.c != 'D' {
			continue
		}

		before, after := false, false

		for _, d := range digitsAt {
			if d < i {
				before = true
			} else {
				after = true
			}
		}

		switch {
		case (t.c == 'C' || t.c == 'D') && after:
			return bad("%s must be right of every digit position", strings.ToUpper(t.text))
		case single && before && after:
			return bad("%c alone must be before or after every digit position", t.c)
		}
	}

	return nil
}

// build makes a checked picture's text, length, p and q, roles, and
// pattern.
func (p *Picture) build(toks []token, drift byte, first, last int, inDrift func(int) bool) {
	p.Text = textOf(toks)

	pat := &patternWriter{}
	signif := false
	strong := false // a digit position that is never blanked: 9 Y T I R
	vInDrift := false

	for _, t := range toks {
		if t.c == '*' {
			pat.op(eoLoadFill, '*')

			break
		}
	}

	// digitsAfterV counts the digit positions right of V, q.
	vSeen := false

	for i, t := range toks {
		switch {
		case t.c == 'V':
			vSeen = true

			if inDrift(i) {
				pat.op(eoEndFloat)
				vInDrift, signif = true, true
			}

			if p.hasDigitsAfter(toks, i, drift, first) && !signif {
				pat.op(eoSetSignif)
				signif = true
			}
		case inDrift(i) && i == first:
			pat.loadSign(t.c)
			p.Roles = append(p.Roles, RoleNone)
		case inDrift(i) && t.c == drift:
			if vInDrift {
				pat.count(eoMove)
			} else {
				pat.count(eoFloat)
			}

			p.Roles = append(p.Roles, RoleDigit)
			p.count(vSeen)
		case isInsertion(t.c):
			c := t.c
			if c == 'B' {
				c = ' '
			}

			pat.op(eoInsert, c)
			p.Roles = append(p.Roles, RoleNone)
		case isSymbol(t.c):
			pat.loadSign(t.c)
			pat.op(eoStoreSign)
			p.Roles = append(p.Roles, RoleNone)
		case t.c == 'C' || t.c == 'D':
			pat.op(eoLoadSign, ' ')
			pat.op(eoLoadMinus, t.text[0])
			pat.op(eoStoreSign)
			pat.op(eoLoadMinus, t.text[1])
			pat.op(eoStoreSign)
			p.Roles = append(p.Roles, RoleNone, RoleNone)
		default: // a digit position
			if t.c != 'Z' && t.c != '*' {
				strong = true

				if !signif {
					pat.op(eoSetSignif)
					signif = true
				}
			}

			pat.count(eoMove)
			p.count(vSeen)

			role := byte(RoleDigit)
			if strings.IndexByte("YTIR", t.c) >= 0 {
				role = t.c
			}

			p.Roles = append(p.Roles, role)
		}

		// The drifting string ends with its last character (unless V in
		// it ended it already): the symbol placed if no digit was
		// significant.
		if inDrift(i) && i == last && !vInDrift {
			pat.op(eoEndFloat)

			signif = true
		}

		if t.c == '+' || t.c == '-' || t.c == 'S' || t.c == 'C' || t.c == 'D' || t.c == 'T' || t.c == 'I' || t.c == 'R' {
			p.Signed = true
		}
	}

	p.Length = len(p.Roles)

	// With no digit position that is always shown, a value of zero is all
	// blanks (or asterisks), as Z's and a drifting string's rule asks.
	if !strong {
		pat.op(eoBlankZero, byte(min(p.Length, MaxLength)))
	}

	pat.op(eoEnd)
	p.Pattern = pat.bytes
}

// count counts a digit position: in p, and in q if it is right of V.
func (p *Picture) count(afterV bool) {
	p.Precision++

	if afterV {
		p.Scale++
	}
}

// hasDigitsAfter reports whether any digit position is right of token i.
func (p *Picture) hasDigitsAfter(toks []token, i int, drift byte, first int) bool {
	for j := i + 1; j < len(toks); j++ {
		if isDigit(toks[j].c) || toks[j].c == drift && j != first {
			return true
		}
	}

	return false
}

// patternWriter builds an EDITPC pattern, merging runs of EO$MOVE and
// EO$FLOAT (whose counts are a nibble, 1 to 15).
type patternWriter struct {
	bytes []byte
}

func (w *patternWriter) op(code byte, arg ...byte) {
	w.bytes = append(w.bytes, code)
	w.bytes = append(w.bytes, arg...)
}

// count adds one digit to a run of EO$MOVE or EO$FLOAT.
func (w *patternWriter) count(code byte) {
	if n := len(w.bytes); n > 0 && w.bytes[n-1]&0xF0 == code && w.bytes[n-1]&0xF < 15 {
		w.bytes[n-1]++

		return
	}

	w.bytes = append(w.bytes, code|1)
}

// loadSign loads the sign register for a $ + - or S: $ a dollar; + a plus
// for a value of 0 or more, else a blank; - a minus for a negative value,
// else a blank; S either.
func (w *patternWriter) loadSign(c byte) {
	switch c {
	case '$':
		w.op(eoLoadSign, '$')
	case '+':
		w.op(eoLoadSign, ' ')
		w.op(eoLoadPlus, '+')
	case '-':
		w.op(eoLoadSign, ' ')
		w.op(eoLoadMinus, '-')
	default: // S
		w.op(eoLoadSign, '+')
		w.op(eoLoadMinus, '-')
	}
}

// Overpunch is Table 8-5: a T, I, or R position's character for digit d of
// a value of sign neg, and whether the digit is shown as a letter at all.
func Overpunch(role byte, d int, neg bool) (byte, bool) {
	switch {
	case role == RoleT && neg, role == RoleR && neg:
		return "}JKLMNOPQR"[d], true
	case role == RoleT, role == RoleI && !neg:
		return "{ABCDEFGHI"[d], true
	}

	return '0' + byte(d), false
}

// ErrUnsigned is a negative value given a picture that can't show a sign:
// the ERROR condition (A.4).
var ErrUnsigned = fmt.Errorf("a negative value given a picture without a sign")

// ErrOverflow is a value with more integral digits than the picture's
// (FIXEDOVERFLOW).
var ErrOverflow = fmt.Errorf("the value has more digits than the picture")

// Edit is the characters the picture edits v to, v the integer a FIXED
// DECIMAL(p,q) holds (the value times 10^q): EDITPC's run of the pattern,
// then the fix-ups. -0 is 0.
func (p *Picture) Edit(v *big.Int) (string, error) {
	digits := new(big.Int).Abs(v).String()
	if len(digits) > p.Precision {
		return "", ErrOverflow
	}

	neg := v.Sign() < 0
	if neg && !p.Signed {
		return "", ErrUnsigned
	}

	digits = strings.Repeat("0", p.Precision-len(digits)) + digits

	out := editpc(p.Pattern, digits, neg)

	for i, role := range p.Roles {
		switch role {
		case RoleY:
			if out[i] == '0' {
				out[i] = ' '
			}
		case RoleT, RoleI, RoleR:
			if c, ok := Overpunch(role, int(out[i]-'0'), neg); ok {
				out[i] = c
			}
		}
	}

	return string(out), nil
}

// editpc runs an EDITPC pattern over digits (a digit character each) of a
// value of sign neg, as the VAX does (internal/cpu's editpc.go), for the
// operators a picture's pattern uses.
func editpc(pattern []byte, digits string, neg bool) []byte {
	fill, sign := byte(' '), byte(' ')
	if neg {
		sign = '-'
	}

	signif, zero := false, true

	var out []byte

	next := func() byte {
		d := digits[0]
		digits = digits[1:]

		return d
	}

	for i := 0; i < len(pattern); i++ {
		op := pattern[i]
		arg := byte(0)

		if op >= eoLoadFill && op <= eoBlankZero {
			i++
			arg = pattern[i]
		}

		switch {
		case op == eoEnd:
			return out
		case op == eoEndFloat:
			if !signif {
				out = append(out, sign)
				signif = true
			}
		case op == eoSetSignif:
			signif = true
		case op == eoStoreSign:
			out = append(out, sign)
		case op == eoLoadFill:
			fill = arg
		case op == eoLoadSign:
			sign = arg
		case op == eoLoadPlus:
			if !neg {
				sign = arg
			}
		case op == eoLoadMinus:
			if neg {
				sign = arg
			}
		case op == eoInsert:
			if signif {
				out = append(out, arg)
			} else {
				out = append(out, fill)
			}
		case op == eoBlankZero:
			if zero {
				for j := max(len(out)-int(arg), 0); j < len(out); j++ {
					out[j] = fill
				}
			}
		case op&0xF0 == eoMove:
			for range op & 0xF {
				d := next()
				if d != '0' {
					signif, zero = true, false
				}

				if signif {
					out = append(out, d)
				} else {
					out = append(out, fill)
				}
			}
		case op&0xF0 == eoFloat:
			for range op & 0xF {
				d := next()
				if d != '0' {
					if !signif {
						out = append(out, sign)
						signif = true
					}

					zero = false
				}

				if signif {
					out = append(out, d)
				} else {
					out = append(out, fill)
				}
			}
		}
	}

	return out
}

// Extract is the value a picture's characters hold, as the integer a FIXED
// DECIMAL(p,q) holds, and whether the characters are ones the picture can
// make (8.2.4.3; VALID's rule): each digit position's digit is read (Table
// 8-5's letter for T, I, and R; anything else 0), and the value, positive
// or (for a signed picture) negative, must edit back to the same
// characters.
func (p *Picture) Extract(text string) (*big.Int, bool) {
	if len(text) != p.Length {
		return nil, false
	}

	v := new(big.Int)

	for i, role := range p.Roles {
		if role == RoleNone {
			continue
		}

		v.Mul(v, big.NewInt(10))
		v.Add(v, big.NewInt(int64(digitOf(text[i], role))))
	}

	for _, neg := range []bool{false, true} {
		if neg {
			if !p.Signed || v.Sign() == 0 {
				break
			}

			v.Neg(v)
		}

		if edited, err := p.Edit(v); err == nil && edited == text {
			return v, true
		}
	}

	return nil, false
}

// digitOf is the digit a character in a digit position stands for: its own
// digit, Table 8-5's letter's for T, I, and R, and 0 for anything else.
func digitOf(c byte, role byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case role == RoleDigit || role == RoleY:
		return 0
	case c == '{' || c == '}':
		return 0
	case c >= 'A' && c <= 'I':
		return int(c-'A') + 1
	case c >= 'J' && c <= 'R':
		return int(c-'J') + 1
	}

	return 0
}
