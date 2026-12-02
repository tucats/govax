package sema

import (
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// This file is IBM's string built-ins and DATETIME, a govax extension
// (docs/planning/PHASE-135 - Errata.md, subtask 10; Part A's B3 and B4).
//
// Those IBM's PL/I defines in terms of others are built here of VAX-11
// PL/I's own, by calling their analyzers with arguments already analyzed
// (ast.Analyzed), so a program's own declaration of a name like MAX can't
// change what they mean:
//
//	UPPERCASE(x)	TRANSLATE(x, 'AB...Z', 'ab...z')
//	LOWERCASE(x)	TRANSLATE(x, 'ab...z', 'AB...Z')
//	REPEAT(x, y)	COPY(x, MAX(y, 0) + 1): x and y more copies of it
//	LEFT(x, n, z)	SUBSTR(x || COPY(z, n), 1, n)
//	RIGHT(x, n, z)	SUBSTR(COPY(z, n) || x, LENGTH(x) + 1, n)
//	CENTER(x, n, z)	SUBSTR(COPY(z, k) || x || COPY(z, n), m + 1, n), k
//			MAX(0, (n - LENGTH(x)) / 2) and m MAX(0, (LENGTH(x) - n) / 2)
//
// z is a blank when not given. CENTER (CENTRE) is IBM's CENTERLEFT: an odd
// pad character goes on the right; a string longer than n loses its ends
// equally (govax's choice: IBM's manual doesn't say). x and n, read twice,
// are computed once (Shared) when they call a function.
//
// The others are the run-time library's: REVERSE, INDEXR, SEARCHR,
// VERIFYR, TALLY (each place c starts in s, overlapping ones too: govax's
// choice), DATETIME; MAXLENGTH is a constant but for a CHARACTER(*)
// VARYING parameter, whose maximum its descriptor holds. Each is folded
// when its arguments are constants.

// ibmStringBuiltins are this file's built-ins, by name.
var ibmStringBuiltins map[string]func(*analyzer, *builtinCall) Expr

func init() {
	ibmStringBuiltins = map[string]func(*analyzer, *builtinCall) Expr{
		"UPPERCASE": func(a *analyzer, c *builtinCall) Expr { return a.caseBuiltin(c, true) },
		"LOWERCASE": func(a *analyzer, c *builtinCall) Expr { return a.caseBuiltin(c, false) },
		"REPEAT":    (*analyzer).repeatBuiltin,
		"LEFT":      func(a *analyzer, c *builtinCall) Expr { return a.justifyBuiltin(c, 'L') },
		"RIGHT":     func(a *analyzer, c *builtinCall) Expr { return a.justifyBuiltin(c, 'R') },
		"CENTER":    func(a *analyzer, c *builtinCall) Expr { return a.justifyBuiltin(c, 'C') },
		"CENTRE":    func(a *analyzer, c *builtinCall) Expr { return a.justifyBuiltin(c, 'C') },
		"REVERSE":   (*analyzer).reverseBuiltin,
		"INDEXR":    func(a *analyzer, c *builtinCall) Expr { return a.fromRightBuiltin(c, FnIndexr) },
		"SEARCHR":   func(a *analyzer, c *builtinCall) Expr { return a.fromRightBuiltin(c, FnSearchr) },
		"VERIFYR":   func(a *analyzer, c *builtinCall) Expr { return a.fromRightBuiltin(c, FnVerifyr) },
		"TALLY":     (*analyzer).tallyBuiltin,
		"MAXLENGTH": (*analyzer).maxlengthBuiltin,
		"DATETIME":  (*analyzer).datetimeBuiltin,
	}
}

const (
	upperLetters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	lowerLetters = "abcdefghijklmnopqrstuvwxyz"
)

// done is an analyzed expression as an argument for another analyzer.
func done(e Expr) ast.Expr {
	return &ast.Analyzed{Value: e, Pos: e.Position()}
}

// textConst is a CHARACTER constant.
func textConst(s string, pos source.Pos) Expr {
	return &Const{T: Char(len(s)), Text: s, Pos: pos}
}

// integerConst is a FIXED BINARY(31) constant.
func integerConst(n int64, pos source.Pos) Expr {
	return &Const{T: Binary(MaxBinary), Value: big.NewInt(n), Pos: pos, Converted: true}
}

// once is e, computed once wherever the tree repeats it when it calls a
// function (Shared).
func once(e Expr) Expr {
	if hasCall(e) {
		return &Shared{Of: e}
	}

	return e
}

// with calls a built-in's analyzer on arguments already analyzed.
func (a *analyzer) with(f func(*analyzer, *builtinCall) Expr, name string, pos source.Pos, args ...Expr) Expr {
	c := &builtinCall{name: name, pos: pos}
	for _, e := range args {
		c.args = append(c.args, done(e))
	}

	return f(a, c)
}

// caseBuiltin types UPPERCASE(x) or LOWERCASE(x): TRANSLATE of its letters.
func (a *analyzer) caseBuiltin(c *builtinCall, upper bool) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	to, from := upperLetters, lowerLetters
	if !upper {
		to, from = from, to
	}

	x := a.charArg(c, 0)
	if anyBroken(x) {
		return &broken{pos: c.pos}
	}

	return a.with((*analyzer).translateBuiltin, c.name, c.pos, x, textConst(to, c.pos), textConst(from, c.pos))
}

// repeatBuiltin types REPEAT(x, y): COPY(x, MAX(y, 0) + 1).
func (a *analyzer) repeatBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	y := a.integerArg(c, 1)
	if anyBroken(y) {
		return &broken{pos: c.pos}
	}

	most := a.with(func(a *analyzer, b *builtinCall) Expr { return a.extremeBuiltin(b, FnMax) }, "MAX", c.pos,
		y, integerConst(0, c.pos))
	count := a.toBinary(a.arithmetic(c.pos, Add, most, integerConst(1, c.pos)))

	return a.copyBuiltin(&builtinCall{name: c.name, pos: c.pos, args: []ast.Expr{c.args[0], done(count)}})
}

// justifyBuiltin types LEFT, RIGHT, or CENTER (how 'L', 'R', 'C') of x in
// n characters, padded with z or blanks.
func (a *analyzer) justifyBuiltin(c *builtinCall, how byte) Expr {
	if !a.argCount(c, 2, 3) {
		return &broken{pos: c.pos}
	}

	x, n := a.charArg(c, 0), a.integerArg(c, 1)

	z := textConst(" ", c.pos)
	if len(c.args) == 3 {
		z = a.charArg(c, 2)
		if t := z.Type(); t.Kind == Character && (t.Length != 1 || t.Varying) {
			a.report("BUILTINTYPE", z.Position(), c.name, "a CHARACTER(1) pad character", t.String())

			return &broken{pos: c.pos}
		}
	}

	if anyBroken(x, n, z) {
		return &broken{pos: c.pos}
	}

	x, n = once(x), once(n)
	pos := c.pos

	copyOf := func(count Expr) Expr { return a.with((*analyzer).copyBuiltin, "COPY", pos, z, count) }
	length := func() Expr { return a.with((*analyzer).lengthBuiltin, "LENGTH", pos, x) }
	substr := func(s, start Expr) Expr { return a.with((*analyzer).substrBuiltin, "SUBSTR", pos, s, start, n) }
	most := func(e Expr) Expr {
		return a.with(func(a *analyzer, b *builtinCall) Expr { return a.extremeBuiltin(b, FnMax) }, "MAX", pos,
			integerConst(0, pos), e)
	}
	// DIVIDE(e, 2, 31): its precision must be written as a constant.
	half := func(e Expr) Expr {
		precision := &ast.Number{Token: lex.Token{Kind: lex.Number, Value: "31", Text: "31", Precision: 2, Pos: pos}}

		return a.operationBuiltin(&builtinCall{name: "DIVIDE", pos: pos, args: []ast.Expr{
			done(e), done(integerConst(2, pos)), precision,
		}}, Div)
	}

	switch how {
	case 'L':
		return substr(a.concat(pos, x, copyOf(n)), integerConst(1, pos))
	case 'R':
		start := a.toBinary(a.arithmetic(pos, Add, length(), integerConst(1, pos)))

		return substr(a.concat(pos, copyOf(n), x), start)
	}

	left := most(half(a.arithmetic(pos, Sub, n, length())))
	cut := a.toBinary(a.arithmetic(pos, Add, most(half(a.arithmetic(pos, Sub, length(), n))), integerConst(1, pos)))

	return substr(a.concat(pos, a.concat(pos, copyOf(a.toBinary(left)), x), copyOf(n)), cut)
}

// reverseBuiltin types REVERSE(x): x's characters in reverse order, of x's
// type.
func (a *analyzer) reverseBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.charArg(c, 0)
	if anyBroken(x) {
		return &broken{pos: c.pos}
	}

	if texts, ok := allConst(x); ok {
		b := []byte(texts[0])
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}

		return textConst(string(b), c.pos)
	}

	t := x.Type()

	return &BuiltinCall{Fn: FnReverse, Args: []Expr{x}, T: Type{Kind: Character, Length: t.Length, Varying: t.Varying}, Pos: c.pos}
}

// fromRightBuiltin types INDEXR, SEARCHR, or VERIFYR(s, c[, n]): INDEX's,
// SEARCH's, or VERIFY's position, the search from position n (by default
// s's length) toward the start; 0 if none, or if n is outside 0 to s's
// length (IBM's STRINGRANGE, not raised). Character strings only.
func (a *analyzer) fromRightBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 2, 3) {
		return &broken{pos: c.pos}
	}

	s, x := once(a.charArg(c, 0)), a.charArg(c, 1)

	var n Expr
	if len(c.args) == 3 {
		n = a.integerArg(c, 2)
	}

	if anyBroken(s, x) || n != nil && anyBroken(n) {
		return &broken{pos: c.pos}
	}

	if n == nil {
		n = a.toBinary(a.with((*analyzer).lengthBuiltin, "LENGTH", c.pos, s))
	}

	if texts, ok := allConst(s, x); ok {
		if k, isConst := intConst(n); isConst {
			return integerConst(int64(fromRight(fn, texts[0], texts[1], k)), c.pos)
		}
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{s, x, n}, T: Binary(MaxBinary), Pos: c.pos}
}

// fromRight is INDEXR, SEARCHR, or VERIFYR of constants, as the run-time
// library computes them.
func fromRight(fn Fn, s, c string, n int64) int {
	if n < 0 || n > int64(len(s)) {
		return 0
	}

	if fn == FnIndexr {
		if c == "" {
			return 0
		}

		for p := int(n) - len(c); p >= 0; p-- {
			if s[p:p+len(c)] == c {
				return p + 1
			}
		}

		return 0
	}

	for p := int(n) - 1; p >= 0; p-- {
		if in := strings.IndexByte(c, s[p]) >= 0; in == (fn == FnSearchr) {
			return p + 1
		}
	}

	return 0
}

// tallyBuiltin types TALLY(s, c): how many places in s c starts at.
func (a *analyzer) tallyBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	s, x := a.charArg(c, 0), a.charArg(c, 1)
	if anyBroken(s, x) {
		return &broken{pos: c.pos}
	}

	if texts, ok := allConst(s, x); ok {
		n := 0

		for p := 0; texts[1] != "" && p+len(texts[1]) <= len(texts[0]); p++ {
			if texts[0][p:p+len(texts[1])] == texts[1] {
				n++
			}
		}

		return integerConst(int64(n), c.pos)
	}

	return &BuiltinCall{Fn: FnTally, Args: []Expr{s, x}, T: Binary(MaxBinary), Pos: c.pos}
}

// maxlengthBuiltin types MAXLENGTH(x): a string's most characters, its
// declared length, a constant; a CHARACTER(*) parameter's its length now,
// a CHARACTER(*) VARYING one's its descriptor's maximum.
func (a *analyzer) maxlengthBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.charArg(c, 0)
	if anyBroken(x) {
		return &broken{pos: c.pos}
	}

	switch t := x.Type(); {
	case t.MaxStar:
		return &BuiltinCall{Fn: FnMaxlength, Args: []Expr{x}, T: Binary(MaxBinary), Pos: c.pos}
	case t.Star:
		return a.with((*analyzer).lengthBuiltin, "LENGTH", c.pos, x)
	default:
		return integerConst(int64(t.Length), c.pos)
	}
}

// datetimeBuiltin types DATETIME(): the date and time when the program
// runs, CHARACTER(17), yyyymmddhhmmssttt, ttt milliseconds.
func (a *analyzer) datetimeBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 0, 0) {
		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: FnDatetime, T: Char(17), Pos: c.pos}
}
