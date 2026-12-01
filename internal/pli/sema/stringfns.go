package sema

import (
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/strfn"
)

// The string built-in functions (19.2; Phase 124's A.9), typed here:
//
//	COLLATE()            CHARACTER(256), the codes 0 to 255 in order
//	HIGH(l), LOW(l)      CHARACTER(l) of code 255 or code 0
//	COPY(s,c)            s's kind, c·ls long: c copies of s
//	INDEX(s,c)           FIXED BINARY(31): where c first stands in s
//	SEARCH(s,c)          FIXED BINARY(31): s's first character in c
//	VERIFY(s,c)          FIXED BINARY(31): s's first character not in c
//	TRANSLATE(s,c[,d])   s's type: each character of s found in d made c's
//	TRIM(s[,e,f])        CHARACTER VARYING: e's characters off the left, f's
//	                     off the right (blanks for TRIM(s))
//	BOOL(x,y,z)          BIT(max(lx,ly)): z's bit for each pair of x and y
//
// Constant arguments are folded by strfn, the preprocessor's own
// definitions; anything else is a BuiltinCall that the IR lowers (mostly
// to GOVAX$PLIRTL's PLIRTL_STRING routines). A string whose length is
// known only when the program runs (HIGH and LOW of a computed length,
// COPY of a computed count) is made on the stack, and so may be computed
// only in an assignment or a PUT statement for now (needStack). SEARCH,
// VERIFY, TRANSLATE, and TRIM take character strings; a bit string given
// one is its 0s and 1s, as in a comparison with a character string. INDEX
// takes two of either kind, a bit string with a character one made its
// characters.

// charArg analyzes a built-in's argument i, which must be a character
// string: a bit string is made its 0s and 1s.
func (a *analyzer) charArg(c *builtinCall, i int) Expr {
	e := a.stringArg(c, i)

	if t := e.Type(); t.Kind == Bit {
		return bitsToText(e, Type{Kind: Character, Length: t.Length, Varying: t.Varying})
	}

	return e
}

// anyBroken reports whether any of the expressions is broken.
func anyBroken(es ...Expr) bool {
	for _, e := range es {
		if e != nil && e.Type().Kind == Invalid {
			return true
		}
	}

	return false
}

// allConst returns the constants' texts if every expression is one.
func allConst(es ...Expr) ([]string, bool) {
	texts := make([]string, len(es))

	for i, e := range es {
		c, ok := e.(*Const)
		if !ok {
			return nil, false
		}

		texts[i] = c.Text
	}

	return texts, true
}

// position is a constant FIXED BINARY(31) position, a folded INDEX,
// SEARCH, or VERIFY.
func position(n int64, c *builtinCall) *Const {
	return &Const{T: Binary(MaxBinary), Value: big.NewInt(n), Pos: c.pos, Converted: true}
}

// collateBuiltin types COLLATE(), a constant.
func (a *analyzer) collateBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 0, 0) {
		return &broken{pos: c.pos}
	}

	return &Const{T: Char(256), Text: strfn.Collate(), Pos: c.pos}
}

// fillBuiltin types HIGH(l) (fill 255) or LOW(l) (fill 0): a constant for
// a constant l, from 0 to 32767; else made on the stack.
func (a *analyzer) fillBuiltin(c *builtinCall, fn Fn, fill byte) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	n := a.integerArg(c, 0)
	if n.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if k, ok := intConst(n); ok {
		if k < 0 || k > MaxLength {
			a.report("BADLENGTH", n.Position(), "result", c.name, MaxLength)

			return &broken{pos: c.pos}
		}

		return &Const{T: Char(int(k)), Text: strings.Repeat(string([]byte{fill}), int(k)), Pos: c.pos}
	}

	if !a.needStack(n.Position(), c.name+" of a computed length") {
		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{n}, T: VaryingChar(MaxLength), Pos: c.pos}
}

// copyBuiltin types COPY(s, c) (19.2): c ≥ 0 copies of s. A constant c
// gives a result whose longest is known (STRLONG past 32767); a computed
// one is made on the stack. A negative count is no copies (unconfirmed;
// 19.2 requires c ≥ 0).
func (a *analyzer) copyBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	s := a.stringArg(c, 0)
	n := a.integerArg(c, 1)

	if anyBroken(s, n) {
		return &broken{pos: c.pos}
	}

	t := s.Type()
	k, kConst := intConst(n)
	k = max(k, 0)

	if !kConst {
		if !a.needStack(n.Position(), "COPY of a computed count") {
			return &broken{pos: c.pos}
		}

		return &BuiltinCall{Fn: FnCopy, Args: []Expr{s, n}, T: Type{Kind: t.Kind, Length: MaxLength, Varying: true}, Pos: c.pos}
	}

	if !strfn.CopyOK(t.Length, k) {
		a.report("STRLONG", c.pos, int64(t.Length)*k, unit(t), MaxLength)

		return &broken{pos: c.pos}
	}

	if sc, ok := s.(*Const); ok {
		text := strfn.Copy(sc.Text, k)

		return &Const{T: Type{Kind: t.Kind, Length: len(text)}, Text: text, Pos: c.pos}
	}

	return &BuiltinCall{Fn: FnCopy, Args: []Expr{s, n}, T: Type{Kind: t.Kind, Length: t.Length * int(k), Varying: t.Varying}, Pos: c.pos}
}

// indexBuiltin types INDEX(s, c) (19.2): where c first stands in s, 0 if
// nowhere or if either is null.
func (a *analyzer) indexBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	s, x := a.stringArg(c, 0), a.stringArg(c, 1)
	if anyBroken(s, x) {
		return &broken{pos: c.pos}
	}

	if st, xt := s.Type(), x.Type(); st.Kind != xt.Kind {
		if st.Kind == Bit {
			s = bitsToText(s, Type{Kind: Character, Length: st.Length, Varying: st.Varying})
		} else {
			x = bitsToText(x, Type{Kind: Character, Length: xt.Length, Varying: xt.Varying})
		}
	}

	if texts, ok := allConst(s, x); ok {
		return position(strfn.Index(texts[0], texts[1]), c)
	}

	return &BuiltinCall{Fn: FnIndex, Args: []Expr{s, x}, T: Binary(MaxBinary), Pos: c.pos}
}

// scanBuiltin types SEARCH(s, c) or VERIFY(s, c) (19.2): the position of
// s's first character in c, or not in c; 0 if none.
func (a *analyzer) scanBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	s, x := a.charArg(c, 0), a.charArg(c, 1)
	if anyBroken(s, x) {
		return &broken{pos: c.pos}
	}

	if texts, ok := allConst(s, x); ok {
		if fn == FnSearch {
			return position(strfn.Search(texts[0], texts[1]), c)
		}

		return position(strfn.Verify(texts[0], texts[1]), c)
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{s, x}, T: Binary(MaxBinary), Pos: c.pos}
}

// translateBuiltin types TRANSLATE(s, c[, d]) (19.2): s's type, each of its
// characters found in d (COLLATE() if d is omitted, at its leftmost place
// there) made c's character at that place, c padded with blanks.
func (a *analyzer) translateBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 3) {
		return &broken{pos: c.pos}
	}

	args := []Expr{a.charArg(c, 0), a.charArg(c, 1)}
	if len(c.args) == 3 {
		args = append(args, a.charArg(c, 2))
	}

	if anyBroken(args...) {
		return &broken{pos: c.pos}
	}

	t := args[0].Type()

	if texts, ok := allConst(args...); ok {
		d := ""
		if len(texts) == 3 {
			d = texts[2]
		}

		return &Const{T: Char(len(texts[0])), Text: strfn.Translate(texts[0], texts[1], d, len(texts) == 3), Pos: c.pos}
	}

	return &BuiltinCall{Fn: FnTranslate, Args: args, T: Type{Kind: Character, Length: t.Length, Varying: t.Varying}, Pos: c.pos}
}

// trimBuiltin types TRIM(s[, e, f]) (19.2: one argument or three): s with
// the characters of e taken off its left while its first is one of them,
// f's off its right; blanks for TRIM(s). A part of s, VARYING, at most s's
// length.
func (a *analyzer) trimBuiltin(c *builtinCall) Expr {
	if n := len(c.args); n == 2 {
		a.report("BUILTINARGS", c.pos, c.name, "1 or 3 arguments, not 2")

		return &broken{pos: c.pos}
	}

	if !a.argCount(c, 1, 3) {
		return &broken{pos: c.pos}
	}

	args := []Expr{a.charArg(c, 0)}
	if len(c.args) == 3 {
		args = append(args, a.charArg(c, 1), a.charArg(c, 2))
	}

	if anyBroken(args...) {
		return &broken{pos: c.pos}
	}

	if texts, ok := allConst(args...); ok {
		e, f := " ", " "
		if len(texts) == 3 {
			e, f = texts[1], texts[2]
		}

		text := strfn.Trim(texts[0], e, f)

		return &Const{T: Char(len(text)), Text: text, Pos: c.pos}
	}

	return &BuiltinCall{Fn: FnTrim, Args: args, T: VaryingChar(args[0].Type().Length), Pos: c.pos}
}

// boolBuiltin types BOOL(x, y, z) (19.2): BIT(max(lx,ly)), each bit z's for
// the pair of x's and y's bits there, the shorter padded with zeros; each
// argument made a bit string (NOTBIT).
func (a *analyzer) boolBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 3, 3) {
		return &broken{pos: c.pos}
	}

	var args []Expr
	for i := range c.args {
		args = append(args, a.bitOperand(a.expr(c.args[i]), "as BOOL's argument"))
	}

	if anyBroken(args...) {
		return &broken{pos: c.pos}
	}

	xt, yt := args[0].Type(), args[1].Type()
	t := Type{Kind: Bit, Length: max(xt.Length, yt.Length), Varying: xt.Varying || yt.Varying}

	if texts, ok := allConst(args...); ok {
		return &Const{T: Bits(t.Length), Text: strfn.Bool(texts[0], texts[1], texts[2]), Pos: c.pos}
	}

	return &BuiltinCall{Fn: FnBool, Args: args, T: t, Pos: c.pos}
}
