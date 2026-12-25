package ir

import (
	"fmt"
	"github.com/tucats/govax/internal/pli/strfn"

	"github.com/tucats/govax/internal/pli/sema"
)

// The string built-ins a program computes (sema's stringfns.go; PHASE-124's
// A.9), each PLIGRTL's PLIRTL_STRING routine given its strings'
// descriptors (class S, or UBS for bits):
//
//	INDEX(s,c)          PLIG$INDEX(s, c), the position in R0
//	SEARCH, VERIFY      PLIG$SEARCH(s, c), PLIG$VERIFY(s, c): a table of
//	                    c's characters, then SCANC or SPANC
//	COPY(s,n)           PLIG$COPY(s, n, result)
//	HIGH(l), LOW(l)     COPY of one character, code 255 or 0, l times
//	TRANSLATE(s,c[,d])  PLIG$TRANSLATE(s, c, d or 0, result): a table, MOVTC
//	TRIM(s[,e,f])       PLIG$TRIM(s, e or 0, f or 0, length): how many
//	                    characters are taken from the left in R0, what is
//	                    left's length stored; the result is that part of s
//	BOOL(x,y,z)         PLIG$BIT_OP(z's 4 bits, x, y, result), z's bits
//	                    being the truth table in BIT_OP's own form
//	DATE(), TIME()      PLIG$DATE(string), PLIG$TIME(string): yymmdd or
//	                    hhmmssxx written to a 6- or 8-byte temporary
//
// A result whose longest is known when compiling is a frame temporary; one
// whose length is known only when the program runs (COPY of a computed
// count, HIGH and LOW and CHARACTER and BIT of a computed length) is made
// on the stack (stackSpace), given back at the statement's end.
const (
	StringIndex     = "PLIG$INDEX"
	StringSearch    = "PLIG$SEARCH"
	StringVerify    = "PLIG$VERIFY"
	StringCopy      = "PLIG$COPY"
	StringTranslate = "PLIG$TRANSLATE"
	StringTrim      = "PLIG$TRIM"

	// PLIG$TRANSLATE_T(s, table, result), PLIG$SEARCH_T(s, table), and
	// PLIG$VERIFY_T(s, table): TRANSLATE, SEARCH, and VERIFY given the
	// table of 256 bytes that the plain routines make of their other
	// arguments at every call, where those are constants and /OPTIMIZE
	// has made the table when compiling (tableCall).
	StringTranslateTable = "PLIG$TRANSLATE_T"
	StringSearchTable    = "PLIG$SEARCH_T"
	StringVerifyTable    = "PLIG$VERIFY_T"
	DateRtn              = "PLIG$DATE"
	TimeRtn              = "PLIG$TIME"

	// IBM's, govax extensions (sema's ibmstrings.go):
	// PLIG$REVERSE(s, result), PLIG$INDEXR(s, c, n), PLIG$SEARCHR(s, c,
	// n), PLIG$VERIFYR(s, c, n), PLIG$TALLY(s, c), and
	// PLIG$DATETIME(string), 17 bytes.
	StringReverse = "PLIG$REVERSE"
	StringIndexr  = "PLIG$INDEXR"
	StringSearchr = "PLIG$SEARCHR"
	StringVerifyr = "PLIG$VERIFYR"
	StringTally   = "PLIG$TALLY"
	DatetimeRtn   = "PLIG$DATETIME"
)

// frameLimit is the longest string the frame is given a temporary for when
// a statement may make it on the stack instead (govax's choice).
const frameLimit = 4096

// stringPosition is INDEX's, SEARCH's, or VERIFY's value, a longword, or
// IBM's INDEXR's, SEARCHR's, VERIFYR's (with their starting position), or
// TALLY's count.
func (l *lowerer) stringPosition(e *sema.BuiltinCall) Value {
	routine := map[sema.Fn]string{
		sema.FnIndex: StringIndex, sema.FnSearch: StringSearch, sema.FnVerify: StringVerify,
		sema.FnIndexr: StringIndexr, sema.FnSearchr: StringSearchr, sema.FnVerifyr: StringVerifyr,
		sema.FnTally: StringTally,
	}[e.Fn]

	if table, ok := l.memberTable(e); ok {
		byTable := StringSearchTable
		if e.Fn == sema.FnVerify {
			byTable = StringVerifyTable
		}

		return l.callValue(byTable, l.stringDesc(e.Args[0]), table)
	}

	args := []Value{l.stringDesc(e.Args[0]), l.stringDesc(e.Args[1])}
	if len(e.Args) == 3 {
		args = append(args, l.long(e.Args[2]))
	}

	return l.callValue(routine, args...)
}

// The tables of TRANSLATE, SEARCH, and VERIFY, made when compiling.
//
// PLIGRTL does these three with the VAX's table instructions: MOVTC
// replaces each character of a string by the byte a table of 256 has at
// its code, and SCANC and SPANC find the first character whose table byte
// has, or lacks, a bit. The instructions are fast; making the table is
// not. For
//
//	UPPER = TRANSLATE(NAME, 'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz');
//	IF VERIFY(TEXT, '0123456789') = 0 THEN ...
//
// PLIG$TRANSLATE and PLIG$VERIFY fill 256 bytes on the stack and then go
// through the constants a character at a time, at every call, to produce
// the same table every time. Under /OPTIMIZE, when the arguments that
// decide the table are character constants, the compiler makes the table
// itself (by the functions' one definition, internal/pli/strfn), puts it
// in the routine's constant data, and calls the routine's _T entry, which
// is the table instruction and little else.

// constText is a character constant's characters.
func constText(e sema.Expr) (string, bool) {
	c, ok := e.(*sema.Const)
	if !ok || c.T.Kind != sema.Character {
		return "", false
	}

	return c.Text, true
}

// tableAddr is the address of a table of 256 bytes among the routine's
// constants.
func (l *lowerer) tableAddr(table []byte) Value {
	return &Addr{Of: Mem{Datum: l.text(string(table))}}
}

// memberTable is the address of SEARCH's or VERIFY's table, 1 at each
// character code that is in the second argument, if /OPTIMIZE is on and
// the call is one of those two, of character strings, with a constant for
// that argument; false otherwise.
func (l *lowerer) memberTable(e *sema.BuiltinCall) (Value, bool) {
	if !l.ctx.opts.Optimize || (e.Fn != sema.FnSearch && e.Fn != sema.FnVerify) || e.Args[0].Type().Kind != sema.Character {
		return nil, false
	}

	c, ok := constText(e.Args[1])
	if !ok {
		return nil, false
	}

	table := make([]byte, 256)
	for i := 0; i < len(c); i++ {
		table[c[i]] = 1
	}

	return l.tableAddr(table), true
}

// translateTable is the address of TRANSLATE's table, each character
// code's replacement, if /OPTIMIZE is on and the second argument, and the
// third if there is one, are character constants; false otherwise. The
// table is what TRANSLATE makes of the 256 characters in order.
func (l *lowerer) translateTable(e *sema.BuiltinCall) (Value, bool) {
	if !l.ctx.opts.Optimize || e.Args[0].Type().Kind != sema.Character {
		return nil, false
	}

	c, ok := constText(e.Args[1])
	if !ok {
		return nil, false
	}

	d, hasD := "", len(e.Args) == 3
	if hasD {
		if d, ok = constText(e.Args[2]); !ok {
			return nil, false
		}
	}

	return l.tableAddr([]byte(strfn.Translate(strfn.Collate(), c, d, hasD))), true
}

// stringDesc is a character or bit string's descriptor's address.
func (l *lowerer) stringDesc(e sema.Expr) Value {
	if e.Type().Kind == sema.Bit {
		return l.bitDesc(l.bitsOf(e))
	}

	return &Addr{Of: l.textItem(l.textOf(e))}
}

// room is a place for a string result of at most most bytes and, when it is
// known only when the program runs, size bytes: a frame temporary, or room
// on the stack when the longest is too long for the frame.
func (l *lowerer) room(most int, size Value, note string) Mem {
	if most > frameLimit && l.stack != nil {
		return l.stackSpace(size, note)
	}

	return Mem{Slot: l.temporary(Temporary, max(most, 1), note)}
}

// stringCall is a character-valued string built-in's string.
func (l *lowerer) stringCall(e *sema.BuiltinCall) Text {
	switch e.Fn {
	case sema.FnHigh, sema.FnLow:
		fill := "\xff"
		if e.Fn == sema.FnLow {
			fill = "\x00"
		}

		n := l.heldLength(l.count(e.Args[0]))
		one := Text{At: Mem{Datum: l.text(fill)}, Length: 1}
		at := l.stackSpace(n, "a "+e.Fn.String()+" value")
		dst := Text{At: at, Length: sema.MaxLength, Len: n}
		l.add(&Call{Routine: StringCopy, Args: []Value{&Addr{Of: l.textItem(one)}, n, &Addr{Of: l.textItem(dst)}}})

		return dst
	case sema.FnCopy:
		s := l.textOf(e.Args[0])
		n := l.heldLength(l.count(e.Args[1]))
		size := l.heldLength(&Op{Kind: Mul, Left: lengthValue(s), Right: n})

		dst := Text{At: l.room(e.T.Length, size, "a COPY value"), Length: e.T.Length}
		if e.T.Varying {
			dst.Len = size
		}

		l.add(&Call{Routine: StringCopy, Args: []Value{&Addr{Of: l.textItem(s)}, n, &Addr{Of: l.textItem(dst)}}})

		return dst
	case sema.FnTranslate:
		s := l.textOf(e.Args[0])
		dst := Text{At: l.room(s.Length, lengthValue(s), "a TRANSLATE value"), Length: s.Length, Len: s.Len}

		if table, ok := l.translateTable(e); ok {
			l.add(&Call{Routine: StringTranslateTable, Args: []Value{&Addr{Of: l.textItem(s)}, table, &Addr{Of: l.textItem(dst)}}})

			return dst
		}

		var d Value = &Const{Value: 0, W: Long}
		if len(e.Args) == 3 {
			d = l.stringDesc(e.Args[2])
		}

		l.add(&Call{Routine: StringTranslate, Args: []Value{&Addr{Of: l.textItem(s)}, l.stringDesc(e.Args[1]), d, &Addr{Of: l.textItem(dst)}}})

		return dst
	case sema.FnTrim:
		s := l.textOf(e.Args[0])
		length := Mem{Slot: l.temporary(Temporary, 4, "a TRIM value's length")}
		args := []Value{&Addr{Of: l.textItem(s)}, &Const{Value: 0, W: Long}, &Const{Value: 0, W: Long}, &Addr{Of: length}}

		if len(e.Args) == 3 {
			args[1], args[2] = l.stringDesc(e.Args[1]), l.stringDesc(e.Args[2])
		}

		skip := l.callValue(StringTrim, args...)

		return Text{At: after(s.At, skip), Length: s.Length, Len: &Load{From: length, W: Long}}
	case sema.FnOnfile, sema.FnOnkey, sema.FnDatafield, sema.FnOnsource, sema.FnOnchar:
		routine := map[sema.Fn]string{
			sema.FnOnfile: OnfileRtn, sema.FnOnkey: OnkeyRtn, sema.FnDatafield: DatafieldRtn,
			sema.FnOnsource: OnsourceRtn, sema.FnOnchar: OncharRtn,
		}[e.Fn]
		dst := Mem{Slot: l.temporary(Temporary, e.T.Length, "an "+e.Fn.String()+" value")}
		length := Mem{Slot: l.temporary(Temporary, 4, "an "+e.Fn.String()+" value's length")}
		l.add(&Call{Routine: routine, Args: []Value{l.onArgs(), &Addr{Of: dst}, &Addr{Of: length}}})

		return Text{At: dst, Length: e.T.Length, Len: &Load{From: length, W: Long}}
	case sema.FnReverse:
		s := l.textOf(e.Args[0])
		dst := Text{At: l.room(s.Length, lengthValue(s), "a REVERSE value"), Length: s.Length, Len: s.Len}
		l.add(&Call{Routine: StringReverse, Args: []Value{&Addr{Of: l.textItem(s)}, &Addr{Of: l.textItem(dst)}}})

		return dst
	case sema.FnDate, sema.FnTime, sema.FnDatetime:
		// DATE(), TIME(), and DATETIME(): the run-time library writes the
		// 6, 8, or 17 characters into a temporary.
		routine := map[sema.Fn]string{sema.FnDate: DateRtn, sema.FnTime: TimeRtn, sema.FnDatetime: DatetimeRtn}[e.Fn]
		dst := Mem{Slot: l.temporary(Temporary, e.T.Length, "a "+e.Fn.String()+" value")}
		l.add(&Call{Routine: routine, Args: []Value{&Addr{Of: dst}}})

		return Text{At: dst, Length: e.T.Length}
	case sema.FnByte:
		// BYTE(x): the character of code x mod 128 (19.2).
		at := Mem{Slot: l.temporary(Temporary, 1, "a BYTE value")}
		l.add(&Assign{To: at, Value: narrowed(&Op{Kind: BitAnd, Left: l.long(e.Args[0]), Right: &Const{Value: 127, W: Long}}, Byte)})

		return Text{At: at, Length: 1}
	case sema.FnCharacter:
		x := l.textOf(e.Args[0])
		n := l.heldLength(l.count(e.Args[1]))
		dst := Text{At: l.stackSpace(n, "a CHARACTER value"), Length: sema.MaxLength, Len: n}
		l.add(&Move{To: dst, From: x})

		return dst
	}

	panic(fmt.Sprintf("ir: %s as a character value", e.Fn))
}

// count is a built-in's count or length argument as a longword from 0 to
// 32767: a negative one is 0 (19.2 requires 0 or more; unconfirmed), a
// larger one 32767, so that a string made of it fits PL/I's longest.
func (l *lowerer) count(e sema.Expr) Value {
	if c, ok := e.(*sema.Const); ok {
		return &Const{Value: min(max(constValue(c), 0), sema.MaxLength), W: Long}
	}

	n := l.heldLength(l.long(e))
	at := n.(*Load).From
	l.add(&When{
		If:   &Cmp{Rel: Lt, Left: n, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Assign{To: at, Value: &Const{Value: 0, W: Long}}},
	})
	l.add(&When{
		If:   &Cmp{Rel: Gt, Left: n, Right: &Const{Value: sema.MaxLength, W: Long}},
		Then: []Stmt{&Assign{To: at, Value: &Const{Value: sema.MaxLength, W: Long}}},
	})

	return n
}

// bitCall is a bit-valued string built-in's bit string, in a temporary.
func (l *lowerer) bitCall(e *sema.BuiltinCall) bitStr {
	switch e.Fn {
	case sema.FnBool:
		x, y := l.bitsOf(e.Args[0]), l.bitsOf(e.Args[1])

		var table Value
		if z, ok := e.Args[2].(*sema.Const); ok {
			table = &Const{Value: bitsValue(padBits(z.Text, 4)), W: Long}
		} else {
			// z's first four bits, padded with zeros, are the table: a
			// BIT(4) in a longword has its first bit lowest, as BIT_OP's
			// table has the result for (0,0) there.
			z := bitStr{At: l.bitTemp(4, "BOOL's table"), Length: 4}
			l.moveBits(z, l.bitsOf(e.Args[2]))
			table = l.heldLength(&Field{At: z.At, Size: &Const{Value: 4, W: Long}})
		}

		result := bitStr{At: l.bitTemp(e.T.Length, "a BOOL value"), Length: e.T.Length}
		if e.T.Varying {
			result.Len = l.longer(sema.Bits(x.Length), x.Len, sema.Bits(y.Length), y.Len)
		}

		l.add(&Call{Routine: BitOp, Args: []Value{table, l.bitDesc(x), l.bitDesc(y), l.bitDesc(result)}})

		return result
	case sema.FnCopy:
		s := l.bitsOf(e.Args[0])
		n := l.heldLength(l.count(e.Args[1]))
		bits := l.heldLength(&Op{Kind: Mul, Left: s.size(), Right: n})
		bytes := &Op{Kind: Div, Left: &Op{Kind: Add, Left: bits, Right: &Const{Value: 7, W: Long}}, Right: &Const{Value: 8, W: Long}}
		dst := bitStr{At: l.room((e.T.Length+7)/8, bytes, "a COPY value"), Length: e.T.Length}

		if e.T.Varying {
			dst.Len = bits
		}

		l.add(&Call{Routine: StringCopy, Args: []Value{l.bitDesc(s), n, l.bitDesc(dst)}})

		return dst
	case sema.FnBit:
		x := l.bitsOf(e.Args[0])
		n := l.heldLength(l.count(e.Args[1]))
		bytes := &Op{Kind: Div, Left: &Op{Kind: Add, Left: n, Right: &Const{Value: 7, W: Long}}, Right: &Const{Value: 8, W: Long}}
		dst := bitStr{At: l.stackSpace(bytes, "a BIT value"), Length: sema.MaxLength, Len: n}
		l.moveBits(dst, x)

		return dst
	}

	panic(fmt.Sprintf("ir: %s as a bit value", e.Fn))
}

// padBits is a bit-string constant's text padded with zeros or cut to n.
func padBits(s string, n int) string {
	for len(s) < n {
		s += "0"
	}

	return s[:n]
}
