package sema

import (
	"math/big"
)

// The conversion built-ins BYTE and RANK, and UNSPEC and STRING, which see a
// variable's storage as a string, as functions and as pseudovariables (19.2,
// 12.5; Phase 124's A.9 and A.10):
//
//	BYTE(x)     CHARACTER(1): the character of code x mod 128 (19.2, A.14)
//	RANK(c)     FIXED BINARY(15): c's code, 0 to 255; c one character
//	UNSPEC(r)   BIT(n): r's storage, n its bits, the first the lowest (8.4)
//	STRING(r)   CHARACTER(n) or BIT(n): r's storage, its elements or members
//	            in order, when they are suited to overlay defining
//
// FIXED BINARY(15) 2 is UNSPEC '0100000000000000'B (19.2), its low bit
// first; UNSPEC(X) = '110'B makes it 3 (12.5). STRING(NAME) =
// 'FRANKLIN D. ROOSEVELT' fills a structure of CHARACTER(10), (3), and (10)
// members (12.5).

// byteBuiltin types BYTE(x): a constant now, else computed.
func (a *analyzer) byteBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.integerArg(c, 0)
	if x.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if k, ok := intConst(x); ok {
		return &Const{T: Char(1), Text: string([]byte{byte((k%128 + 128) % 128)}), Pos: c.pos}
	}

	return &BuiltinCall{Fn: FnByte, Args: []Expr{x}, T: Char(1), Pos: c.pos}
}

// rankBuiltin types RANK(c): c a character string of one character.
func (a *analyzer) rankBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.charArg(c, 0)
	t := x.Type()

	switch {
	case t.Kind == Invalid:
		return &broken{pos: c.pos}
	case !t.Varying && t.Length != 1:
		a.report("BUILTINTYPE", x.Position(), c.name, "a string of one character", t.String())

		return &broken{pos: c.pos}
	}

	if k, ok := x.(*Const); ok {
		return &Const{T: Binary(15), Value: big.NewInt(int64(k.Text[0])), Pos: c.pos, Converted: true}
	}

	return &BuiltinCall{Fn: FnRank, Args: []Expr{x}, T: Binary(15), Pos: c.pos}
}

// storageRef analyzes a built-in's argument that must be a variable's or
// element's storage: a reference, not a constant or an expression, nor a
// VALUE variable, which has none. what names the message.
func (a *analyzer) storageRef(c *builtinCall, ident string) Expr {
	return a.storageRefOf(c, ident, false)
}

// storageRefOf is storageRef, allowing when sized is (ADDR's and SIZE's
// argument) a structure whose size is found when its block starts and a
// connected whole array whose bounds are known only when the program
// runs.
func (a *analyzer) storageRefOf(c *builtinCall, ident string, sized bool) Expr {
	e := a.aggregateStarOK(c.args[0]) // a whole array or structure too
	if !sized || !sizedWhole(e) && !(runTimeAggregate(e) && !unconnected(e)) {
		e = a.aggregateChecked(e)
	}

	switch r := e.(type) {
	case *Ref:
		if r.Sym.Home() != ValueHome {
			return e
		}
	case *Elem:
		return e
	case *broken:
		return e
	}

	a.report(ident, e.Position(), c.name)

	return &broken{pos: e.Position()}
}

// unspecBuiltin types UNSPEC(r): r a scalar variable or element
// (BADUNSPREF), BIT(n) of its storage's bits: a bit string's own length,
// anything else 8 bits a byte, a VARYING string's length word included
// (unconfirmed).
func (a *analyzer) unspecBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	r := a.storageRef(c, "BADUNSPREF")
	t := r.Type()

	switch {
	case t.Kind == Invalid:
		return &broken{pos: c.pos}
	case t.Kind == Structure || isAggregate(r):
		a.report("BADUNSPREF", r.Position(), c.name)

		return &broken{pos: c.pos}
	}

	n := 8 * t.Size()
	if t.Kind == Bit {
		n = t.Length
	}

	return &Unspec{Of: r, T: Bits(n), Pos: c.pos}
}

// stringBuiltin types STRING(r): r a variable or element whose every
// scalar is a fixed character string or a picture, or every one an
// unaligned bit string, and which is connected (STRINGBIF otherwise, the
// User's Guide's rule for overlay defining). Its length is the storage's:
// characters, the bytes of packed members; bits, the members' lengths
// summed (a structure of bit strings with arrays in it is NOTIMPL).
func (a *analyzer) stringBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	r := a.storageRef(c, "STRINGBIF")
	if r.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if unconnected(r) {
		a.report("STRINGBIF", r.Position(), c.name)

		return &broken{pos: c.pos}
	}

	sym := nodeOf(r)
	count := int64(1)

	if ref, ok := r.(*Ref); ok {
		count = elementsOf(ref.Sym)
	}

	chars, bits, ok := true, true, true

	eachBase(sym, func(m *Symbol) {
		switch {
		case m.Type.Kind == Character && !m.Type.Varying, m.Type.Kind == Picture:
			bits = false
		case m.Type.Kind == Bit && (m.Attributes == nil || !m.Attributes.Aligned):
			chars = false
		default:
			ok = false
		}
	})

	if !ok || !chars && !bits {
		a.report("STRINGBIF", r.Position(), c.name)

		return &broken{pos: c.pos}
	}

	if chars {
		n := count * int64(sym.Type.Size())
		if sym.IsStructure() {
			n = count * int64(sym.Type.Length)
		}

		if n > MaxLength {
			a.report("STRLONG", c.pos, n, "characters", MaxLength)

			return &broken{pos: c.pos}
		}

		return &StringOf{Of: r, T: Char(int(n)), Pos: c.pos}
	}

	// Unaligned bit strings are packed, so the structure's bits are one
	// run, read from its start: each member's length times its elements
	// within the structure (its array's, but for those of the structure's
	// own dimensions, which count gives).
	n := int64(0)
	own := elementsOf(sym)

	eachBase(sym, func(m *Symbol) {
		n += int64(m.Type.Length) * (elementsOf(m) / own)
	})

	n *= count

	if n > MaxLength {
		a.report("STRLONG", c.pos, n, "bits", MaxLength)

		return &broken{pos: c.pos}
	}

	return &StringOf{Of: r, T: Bits(int(n)), Pos: c.pos}
}

// overlayTarget checks UNSPEC or STRING as an assignment's target, the
// pseudovariable (12.5): its reference must be a variable the program may
// change.
func (a *analyzer) overlayTarget(target, of Expr) Expr {
	switch r := of.(type) {
	case *Ref:
		if a.writable(r.Sym, r) {
			return target
		}
	case *Elem:
		if a.writable(r.Sym, r) {
			return target
		}
	}

	return nil
}
