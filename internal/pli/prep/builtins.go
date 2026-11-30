package prep

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/source"
)

// The preprocessor's built-in functions, the 1983 manual's Table 20-2,
// each computed by Chapter 19's rules at the preprocessor's types (20.2.4:
// "they have the same effect as run-time PL/I built-in functions with the
// same name"). They are known only in preprocessor statements: DATE() in
// program text is the program's own DATE. A preprocessor variable of a
// built-in's name hides it (PHASE-122's A.9, unconfirmed).

// builtin is one built-in function: how many arguments it takes (and in
// words, for PREPARGS), and what it computes from their values, which pos
// is where it is named, for its messages. A function a later subtask
// computes names that subtask in later.
type builtin struct {
	min, max int
	takes    string
	fn       func(p *preprocessor, pos source.Pos, args []value) value
	later    string
}

// builtins is Table 20-2, by name.
var builtins = map[string]builtin{
	// Arithmetic: on FIXED values.
	"ABS":  {1, 1, "one argument", builtinABS, ""},
	"MAX":  {2, 2, "two arguments", builtinMAX, ""},
	"MIN":  {2, 2, "two arguments", builtinMIN, ""},
	"MOD":  {2, 2, "two arguments", builtinMOD, ""},
	"SIGN": {1, 1, "one argument", builtinSIGN, ""},

	// String: on CHARACTER or BIT strings.
	"COPY":      {2, 2, "two arguments", builtinCOPY, ""},
	"INDEX":     {2, 2, "two arguments", builtinINDEX, ""},
	"LENGTH":    {1, 1, "one argument", builtinLENGTH, ""},
	"SEARCH":    {2, 2, "two arguments", builtinSEARCH, ""},
	"SUBSTR":    {2, 3, "two or three arguments", builtinSUBSTR, ""},
	"TRANSLATE": {2, 3, "two or three arguments", builtinTRANSLATE, ""},
	"TRIM":      {1, 3, "one or three arguments", builtinTRIM, ""},
	"VERIFY":    {2, 2, "two arguments", builtinVERIFY, ""},

	// Conversion: ASCII codes.
	"BYTE": {1, 1, "one argument", builtinBYTE, ""},
	"RANK": {1, 1, "one argument", builtinRANK, ""},

	// Time: of the compilation.
	"DATE": {0, 0, "no arguments", builtinDATE, ""},
	"TIME": {0, 0, "no arguments", builtinTIME, ""},

	// Miscellaneous: the counts of the user's diagnostics, the line, and
	// /VARIANT's value are subtask 8's.
	"ERROR":   {0, 0, "no arguments", nil, "Phase 122's subtask 8"},
	"WARN":    {0, 0, "no arguments", nil, "Phase 122's subtask 8"},
	"INFORM":  {0, 0, "no arguments", nil, "Phase 122's subtask 8"},
	"LINE":    {0, 0, "no arguments", nil, "Phase 122's subtask 8"},
	"VARIANT": {0, 0, "no arguments", nil, "Phase 122's subtask 8"},
}

func builtinABS(p *preprocessor, pos source.Pos, args []value) value {
	n := p.fixed(args[0], pos)
	if n < 0 {
		n = -n
	}

	return fixedValue(n)
}

func builtinMAX(p *preprocessor, pos source.Pos, args []value) value {
	return fixedValue(max(p.fixed(args[0], pos), p.fixed(args[1], pos)))
}

func builtinMIN(p *preprocessor, pos source.Pos, args []value) value {
	return fixedValue(min(p.fixed(args[0], pos), p.fixed(args[1], pos)))
}

// builtinMOD is u - w*floor(u/w), and u itself when w is 0 (Chapter 19):
// so the result has w's sign, MOD(-1, 3) being 2.
func builtinMOD(p *preprocessor, pos source.Pos, args []value) value {
	u, w := p.fixed(args[0], pos), p.fixed(args[1], pos)
	if w == 0 {
		return fixedValue(u)
	}

	r := u % w
	if r != 0 && (r < 0) != (w < 0) {
		r += w
	}

	return fixedValue(r)
}

func builtinSIGN(p *preprocessor, pos source.Pos, args []value) value {
	return fixedValue(int64(sign(p.fixed(args[0], pos))))
}

// stringArgs converts a string function's arguments to one string type: all
// BIT if every one is BIT, otherwise all CHARACTER (a FIXED argument
// converted as any FIXED value is). It returns the type and the strings.
func stringArgs(args ...value) (valueKind, []string) {
	kind := Bit

	for _, a := range args {
		if a.kind != Bit {
			kind = Character
		}
	}

	out := make([]string, len(args))
	for i, a := range args {
		out[i] = toCharacter(a).s
	}

	return kind, out
}

// ofKind makes a string value of a type.
func ofKind(kind valueKind, s string) value {
	if kind == Bit {
		return bitValue(s)
	}

	return charValue(s)
}

// characters is each argument as CHARACTER, for the functions that take
// only character strings.
func characters(args []value) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = toCharacter(a).s
	}

	return out
}

// builtinCOPY is count copies of the string; a bit string's copies are a
// bit string.
func builtinCOPY(p *preprocessor, pos source.Pos, args []value) value {
	kind, s := stringArgs(args[0])

	count := p.fixed(args[1], pos)
	if count < 0 {
		p.fail("PREPARGVALUE", pos, "COPY", "a count of copies, not negative")
	}

	if len(s[0]) > 0 && count > int64(longest/len(s[0])) {
		p.fail("PREPLONG", pos, fmt.Sprint(count*int64(len(s[0]))), longest)
	}

	return ofKind(kind, strings.Repeat(s[0], int(count)))
}

// builtinINDEX is where the substring first stands in the string, 1 for
// its first character, or 0 if nowhere or if either is empty.
func builtinINDEX(_ *preprocessor, _ source.Pos, args []value) value {
	_, s := stringArgs(args...)
	if s[0] == "" || s[1] == "" {
		return fixedValue(0)
	}

	return fixedValue(int64(strings.Index(s[0], s[1]) + 1))
}

func builtinLENGTH(_ *preprocessor, _ source.Pos, args []value) value {
	_, s := stringArgs(args[0])

	return fixedValue(int64(len(s[0])))
}

// builtinSEARCH is the position in the first string of its first character
// that is anywhere in the second, or 0.
func builtinSEARCH(_ *preprocessor, _ source.Pos, args []value) value {
	s := characters(args)

	return fixedValue(int64(strings.IndexAny(s[0], s[1]) + 1))
}

// builtinVERIFY is the position in the string of its first character that
// is nowhere in the test string, or 0.
func builtinVERIFY(_ *preprocessor, _ source.Pos, args []value) value {
	s := characters(args)

	for i := 0; i < len(s[0]); i++ {
		if !strings.ContainsRune(s[1], rune(s[0][i])) {
			return fixedValue(int64(i + 1))
		}
	}

	return fixedValue(0)
}

// builtinSUBSTR is the substring at a position, of a length or to the
// string's end; it must lie within the string (STRINGRANGE, PREPSUBSTR).
func builtinSUBSTR(p *preprocessor, pos source.Pos, args []value) value {
	kind, s := stringArgs(args[0])
	n := int64(len(s[0]))
	at := p.fixed(args[1], pos)

	length := n - at + 1
	if len(args) == 3 {
		length = p.fixed(args[2], pos)
	}

	if at < 1 || at > n+1 || length < 0 || length > n-at+1 {
		p.fail("PREPSUBSTR", pos, at, length, n)
	}

	return ofKind(kind, s[0][at-1:at-1+length])
}

// builtinTRANSLATE replaces each character of the original found in
// oldchars (COLLATE() if not given) by the translation's character at the
// same place, the translation padded with blanks.
func builtinTRANSLATE(_ *preprocessor, _ source.Pos, args []value) value {
	s := characters(args)
	original, translation := s[0], s[1]

	var old string
	if len(s) == 3 {
		old = s[2]
	} else {
		b := make([]byte, 256)
		for i := range b {
			b[i] = byte(i)
		}

		old = string(b)
	}

	out := []byte(original)

	for i := range out {
		if j := strings.IndexByte(old, out[i]); j >= 0 {
			out[i] = ' '
			if j < len(translation) {
				out[i] = translation[j]
			}
		}
	}

	return charValue(string(out))
}

// builtinTRIM removes the characters of beginning-chars from the string's
// left and of end-chars from its right; with one argument, blanks from
// both.
func builtinTRIM(_ *preprocessor, _ source.Pos, args []value) value {
	s := characters(args)
	if len(s) == 1 {
		s = append(s, " ", " ")
	}

	text := strings.TrimLeft(s[0], s[1])

	return charValue(strings.TrimRight(text, s[2]))
}

// builtinBYTE is the character whose ASCII code is x modulo 128; x must not
// be negative.
func builtinBYTE(p *preprocessor, pos source.Pos, args []value) value {
	x := p.fixed(args[0], pos)
	if x < 0 {
		p.fail("PREPARGVALUE", pos, "BYTE", "an ASCII code, not negative")
	}

	return charValue(string([]byte{byte(x % 128)}))
}

// builtinRANK is a one-character string's ASCII code.
func builtinRANK(p *preprocessor, pos source.Pos, args []value) value {
	s := characters(args)
	if len(s[0]) != 1 {
		p.fail("PREPARGVALUE", pos, "RANK", "one character")
	}

	return fixedValue(int64(s[0][0]))
}

// builtinDATE is the compilation's date, YYMMDD.
func builtinDATE(p *preprocessor, _ source.Pos, _ []value) value {
	return charValue(p.compiled.Format("060102"))
}

// builtinTIME is the compilation's time of day, HHMMSSXX, XX hundredths of
// a second.
func builtinTIME(p *preprocessor, _ source.Pos, _ []value) value {
	t := p.compiled

	return charValue(t.Format("150405") + fmt.Sprintf("%02d", t.Nanosecond()/10_000_000))
}
