package sema

import (
	"fmt"
	"math/big"

	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/pli/strfn"
)

// Character and bit strings (docs/planning/PHASE-124 - PLI strings bits
// and pictures.md, A.2, A.4, A.8, A.9): CHARACTER(n), CHARACTER(n)
// VARYING, and BIT(n); || (Concat), SUBSTR as a function and a
// pseudovariable (Substr), and LENGTH (StringLength). Their types, the same
// for both kinds of string, a bit string's length counted in bits:
//
//	x || y               CHARACTER(lx+ly) or BIT(lx+ly), VARYING if either is
//	SUBSTR(s,i,j)        CHARACTER(j) or BIT(j) for a constant j; else
//	                     VARYING of s's maximum, its length found when the
//	                     program runs
//	SUBSTR(s,i)          CHARACTER(n-i+1) or BIT(n-i+1) of a fixed s of
//	                     length n and a constant i; else as above
//	LENGTH(s)            FIXED BINARY(31), a constant unless s is VARYING
//
// A VARYING type in an expression says only that its length is known when
// the program runs, at most Length: a VARYING variable's is its length
// word, an expression's the IR's to compute (PL/I has no BIT VARYING
// variables). Constant operands are folded by strfn's rules, the
// preprocessor's too.

// stringBuiltins are the string built-ins this file types, by name.
var stringBuiltins map[string]func(*analyzer, *builtinCall) Expr

func init() {
	stringBuiltins = map[string]func(*analyzer, *builtinCall) Expr{
		"SUBSTR":     (*analyzer).substrBuiltin,
		"SIZE":       (*analyzer).sizeBuiltin,
		"INT":        func(a *analyzer, c *builtinCall) Expr { return a.intBuiltin(c, FnInt) },
		"POSINT":     func(a *analyzer, c *builtinCall) Expr { return a.intBuiltin(c, FnPosint) },
		"ADDR":       (*analyzer).addrBuiltin,
		"ALLOCATION": (*analyzer).allocationBuiltin,
		"ALLOCN":     (*analyzer).allocationBuiltin,
		"NULL":       (*analyzer).nullBuiltin,
		"OFFSET":     (*analyzer).offsetBuiltin,
		"POINTER":    (*analyzer).pointerBuiltin,
		"PTR":        (*analyzer).pointerBuiltin,
		"LENGTH":     (*analyzer).lengthBuiltin,

		"ONCODE":     func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnOncode) },
		"ONARGSLIST": func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnOnargslist) },
		"ONFILE":     func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnOnfile) },
		"ONKEY":      func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnOnkey) },
		"DATAFIELD":  func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnDatafield) },
		"ONSOURCE":   func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnOnsource) },
		"ONCHAR":     func(a *analyzer, c *builtinCall) Expr { return a.onBuiltin(c, FnOnchar) },
		"LINENO":     func(a *analyzer, c *builtinCall) Expr { return a.printBuiltin(c, FnLineno) },
		"PAGENO":     func(a *analyzer, c *builtinCall) Expr { return a.printBuiltin(c, FnPageno) },
		"DATE":       func(a *analyzer, c *builtinCall) Expr { return a.clockBuiltin(c, FnDate) },
		"TIME":       func(a *analyzer, c *builtinCall) Expr { return a.clockBuiltin(c, FnTime) },

		"CHARACTER": (*analyzer).charBuiltin,
		"BIT":       (*analyzer).bitBuiltin,
		"VALID":     (*analyzer).validBuiltin,
		"COLLATE":   (*analyzer).collateBuiltin,
		"HIGH":      func(a *analyzer, c *builtinCall) Expr { return a.fillBuiltin(c, FnHigh, 0xFF) },
		"LOW":       func(a *analyzer, c *builtinCall) Expr { return a.fillBuiltin(c, FnLow, 0) },
		"COPY":      (*analyzer).copyBuiltin,
		"INDEX":     (*analyzer).indexBuiltin,
		"SEARCH":    func(a *analyzer, c *builtinCall) Expr { return a.scanBuiltin(c, FnSearch) },
		"VERIFY":    func(a *analyzer, c *builtinCall) Expr { return a.scanBuiltin(c, FnVerify) },
		"TRANSLATE": (*analyzer).translateBuiltin,
		"TRIM":      (*analyzer).trimBuiltin,
		"BOOL":      (*analyzer).boolBuiltin,
		"BYTE":      (*analyzer).byteBuiltin,
		"RANK":      (*analyzer).rankBuiltin,
		"UNSPEC":    (*analyzer).unspecBuiltin,
		"STRING":    (*analyzer).stringBuiltin,
	}
}

// concat types Left || Right (12.2.2): two CHARACTER operands or two BIT
// ones; anything else is BADCONCAT. Two constants are folded. opPos is
// where the operator stands.
func (a *analyzer) concat(opPos source.Pos, left, right Expr) Expr {
	// A picture's operand is its characters (Phase 124's A.4).
	if left.Type().Kind == Picture {
		left = picText(left)
	}

	if right.Type().Kind == Picture {
		right = picText(right)
	}

	lt, rt := left.Type(), right.Type()
	pos := left.Position()

	if !lt.IsString() || lt.Kind != rt.Kind {
		a.report("BADCONCAT", opPos, lt.String(), rt.String())

		return &broken{pos: pos}
	}

	n := lt.Length + rt.Length
	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)
	t := Type{Kind: lt.Kind, Length: n}

	switch {
	case lconst && rconst:
		if n > MaxLength {
			a.report("STRLONG", opPos, n, unit(lt), MaxLength)

			return &broken{pos: pos}
		}

		return &Const{T: t, Text: lc.Text + rc.Text, Pos: lc.Pos}
	case lt.Varying || rt.Varying:
		// A result past 32767 is cut there (A.8, unconfirmed).
		t.Length, t.Varying = min(n, MaxLength), true

		return &Concat{Left: left, Right: right, T: t}
	case n > MaxLength:
		a.report("STRLONG", opPos, n, unit(lt), MaxLength)

		return &broken{pos: pos}
	}

	return &Concat{Left: left, Right: right, T: t}
}

// unit is what a string's length counts, for messages: "characters" or
// "bits".
func unit(t Type) string {
	if t.Kind == Bit {
		return "bits"
	}

	return "characters"
}

// stringArg analyzes a string built-in's argument i, which must be a
// CHARACTER or BIT value; any other is BUILTINTYPE (19.2 names a string;
// CHARACTER() converts a number to one).
func (a *analyzer) stringArg(c *builtinCall, i int) Expr {
	e := a.expr(c.args[i])
	if e.Type().Kind == Picture {
		e = picText(e)
	}

	switch t := e.Type(); t.Kind {
	case Invalid, Character, Bit:
	default:
		a.report("BUILTINTYPE", e.Position(), c.name, "a character or bit string", t.String())

		return &broken{pos: e.Position()}
	}

	return e
}

// integerArg analyzes a built-in's argument i where an integer is needed:
// made FIXED BINARY, a noninteger converted with NOTINT. Anything that
// isn't arithmetic is reported (a string's conversion is subtask 4's).
func (a *analyzer) integerArg(c *builtinCall, i int) Expr {
	e := a.toBinary(a.integer(a.arithArg(c, i)))

	switch t := e.Type(); {
	case t.Kind == Invalid:
	case !t.IsInteger():
		a.notImpl(e.Position(), "a "+t.String()+" argument of "+c.name)

		return &broken{pos: e.Position()}
	}

	return e
}

// substrBuiltin types SUBSTR(s, i[, j]) (19.2), folding a constant s with
// constant arguments; constant arguments outside a string whose length is
// known when compiling are SUBSTRRANGE (19.2's conditions on them). Outside
// a VARYING string's current length the result is undefined, as the manual
// says, unless /CHECK (Phase 132) checks it.
func (a *analyzer) substrBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 3) {
		return &broken{pos: c.pos}
	}

	s := a.stringArg(c, 0)
	start := a.integerArg(c, 1)

	var length Expr
	if len(c.args) == 3 {
		length = a.integerArg(c, 2)
	}

	for _, e := range []Expr{s, start, length} {
		if e != nil && e.Type().Kind == Invalid {
			return &broken{pos: c.pos}
		}
	}

	t := s.Type()
	n := int64(t.Length)
	i, iConst := intConst(start)
	j, jConst := intConst(length)

	if length == nil {
		j, jConst = n-i+1, iConst && !t.Varying
	}

	// What is known when compiling is checked now: the position against
	// the string's length (its maximum, for VARYING), and the length
	// against what is left after it.
	from := ""
	room := n
	if iConst {
		from, room = fmt.Sprintf(" from position %d", i), n-i+1
	}

	switch {
	case iConst && (i < 1 || i > n+1):
		a.report("SUBSTRRANGE", start.Position(), n, unit(t), i)

		return &broken{pos: c.pos}
	case length != nil && jConst && (j < 0 || j > room):
		a.report("SUBSTRLENGTH", length.Position(), j, unit(t), n, from)

		return &broken{pos: c.pos}
	}

	if sc, ok := s.(*Const); ok && iConst && jConst {
		return &Const{T: Type{Kind: t.Kind, Length: int(j)}, Text: strfn.Substr(sc.Text, i, j), Pos: c.pos}
	}

	result := Type{Kind: t.Kind, Length: t.Length, Varying: true}
	if jConst {
		result = Type{Kind: t.Kind, Length: int(j)}
	}

	return &Substr{String: s, Start: start, Length: length, T: result, Pos: c.pos}
}

// lengthBuiltin types LENGTH(s) (19.2): a fixed string's length is a
// constant; a VARYING one's is its current length, found when the program
// runs.
func (a *analyzer) lengthBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	s := a.stringArg(c, 0)

	switch t := s.Type(); {
	case t.Kind == Invalid:
		return &broken{pos: c.pos}
	case !t.Varying:
		return &Const{T: Binary(MaxBinary), Value: big.NewInt(int64(t.Length)), Pos: c.pos, Converted: true}
	}

	return &StringLength{Of: s, Pos: c.pos}
}

// intConst is an integer constant's value, and whether e is one: nil isn't.
func intConst(e Expr) (int64, bool) {
	c, ok := e.(*Const)
	if !ok || c.Value == nil || !c.Value.IsInt64() {
		return 0, false
	}

	return c.Value.Int64(), true
}

// convertString converts a CHARACTER value to a CHARACTER target, or a BIT
// value to a BIT target (12.1, A.2, A.3): a constant padded with blanks or
// zeros, or cut, to a fixed target's length, or cut to a VARYING one's
// maximum; a value the program computes is moved, padded or cut, when the
// program runs.
func convertString(value Expr, to Type) Expr {
	c, ok := value.(*Const)
	if !ok {
		return value
	}

	pad := byte(' ')
	if to.Kind == Bit {
		pad = '0'
	}

	text := c.Text
	if !to.Varying {
		text = strfn.Pad(text, to.Length, pad)
	} else if len(text) > to.Length {
		text = text[:to.Length]
	}

	return &Const{T: to, Text: text, Pos: c.Pos}
}

// substrTarget checks SUBSTR as an assignment's target, the pseudovariable
// (12.5): its string must be a CHARACTER or BIT variable or element the
// program may change, not a constant or an expression.
func (a *analyzer) substrTarget(s *Substr) Expr {
	switch r := s.String.(type) {
	case *Ref:
		if a.writable(r.Sym, r) {
			return s
		}

		return nil
	case *Elem:
		if a.writable(r.Sym, r) {
			return s
		}

		return nil
	}

	a.report("NOTVARIABLE", s.Pos, "SUBSTR's first argument", "an expression")

	return nil
}
