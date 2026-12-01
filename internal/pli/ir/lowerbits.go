package ir

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/sema"
)

// Bit strings (docs/planning/PHASE-124 - PLI strings bits and pictures.md,
// A.2, A.4, A.7). A bit string's first bit is the lowest bit of its lowest
// byte, the VAX's own order for a bit field, so
//
//   - a bit string's place is a Mem whose Bit says how far into the byte
//     it starts: a member of a structure at its bit, an element of a packed
//     array of unaligned bit strings its array's start with the element's
//     bit offset (subscripts times strides in bits) in Bit;
//   - a string of 32 bits or fewer is a longword value, its first bit the
//     lowest and zeros past its length: EXTZV reads one from any bit
//     (Field), INSV stores one (Insert), which pads with zeros or cuts on
//     the right for nothing. ^ is XORL3 with the length's mask, & MCOML and
//     BICL3, | BISL3, || an INSV of the right operand at the left's length,
//     = and ^= CMPL, and the order BitOrder; a test is TSTL;
//   - a longer string goes to GOVAX$PLIRTL's routines by class UBS
//     descriptors (a move, the logical operations, a comparison, a test
//     for any 1), its temporaries bytes in the frame.
//
// A comparison, and & and | of two BIT(1) values and ^ of one, are
// conditions the IR branches on, as Phase 120's were; such a value stored or
// used as an operand of a longer operation is made 1 or 0 by a test.

// GOVAX$PLIRTL's bit-string routines, for strings past 32 bits.
const (
	BitMove = "PLIG$BIT_MOVE"
	BitOp   = "PLIG$BIT_OP"
	BitCmp  = "PLIG$BIT_CMP"
	BitAny  = "PLIG$BIT_ANY"
)

// The truth tables PLIG$BIT_OP takes, as BOOL's third argument says one
// (19.2): bit k is the result for the pair of bits (x, y) with k = 2x+y.
// ^ passes its operand as both x and y.
const (
	tableAnd = 0b1000
	tableOr  = 0b1110
	tableNot = 0b0011
)

// maxField is the longest bit string held in a longword: EXTZV's and INSV's
// largest field.
const maxField = 32

// bitStr is a bit string in memory: Length bits from At (At's Bit its first
// bit), or Len bits when Len isn't nil (a length found when the program
// runs: a longword or word loaded from a place without an index), Length
// then the most it can be.
type bitStr struct {
	At     Mem
	Length int
	Len    Value
}

// size is the string's length as a longword value: a constant, or Len.
func (b bitStr) size() Value {
	if b.Len == nil {
		return &Const{Value: int64(b.Length), W: Long}
	}

	return narrowed(b.Len, Long)
}

// short reports whether a bit string of type t, at most t.Length bits, is
// held in a longword.
func short(t sema.Type) bool { return t.Length <= maxField }

// bitAt is a place moved n bits on, n a constant or a longword: added to its
// Bit.
func bitAt(m Mem, n Value) Mem {
	c, isConst := n.(*Const)
	if isConst && c.Value == 0 {
		return m
	}

	switch b := m.Bit.(type) {
	case nil:
		m.Bit = n
	case *Const:
		if isConst {
			m.Bit = &Const{Value: b.Value + c.Value, W: Long}
		} else {
			m.Bit = &Op{Kind: Add, Left: n, Right: b}
		}
	default:
		m.Bit = &Op{Kind: Add, Left: b, Right: n}
	}

	return m
}

// byteOf is the byte a place's bits are counted from: the place without its
// Bit.
func byteOf(m Mem) Mem {
	m.Bit = nil

	return m
}

// bitsValue is a bit-string constant's bits, at most 32, as a longword: its
// first bit the lowest.
func bitsValue(text string) int64 {
	var v uint32

	for i := len(text) - 1; i >= 0; i-- {
		v <<= 1
		if text[i] == '1' {
			v |= 1
		}
	}

	return int64(int32(v))
}

// mask is the longword whose low n bits are 1, n from 0 to 32.
func mask(n int) int64 {
	return int64(int32(uint32(uint64(1)<<n - 1)))
}

// bitsDatum is a bit-string constant's datum.
func (l *lowerer) bitsDatum(text string) *Datum {
	return l.datum("bits "+text, func() *Datum { return &Datum{Kind: BitsDatum, Text: text} })
}

// isCond reports whether a BIT(1) expression is a condition the IR branches
// on: a comparison, or & and | of two BIT(1) values, or ^ of one of these.
func isCond(e sema.Expr) bool {
	switch e := e.(type) {
	case *sema.Compare:
		return true
	case *sema.Logical:
		return e.T == sema.Bits(1)
	case *sema.Unary:
		return e.Op == sema.Not && isCond(e.Operand)
	}

	return false
}

// bitValue is a bit string of 32 bits or fewer as a longword value, its
// first bit the lowest and zeros past its length, and its length when that
// is known only when the program runs (nil otherwise).
func (l *lowerer) bitValue(e sema.Expr) (Value, Value) {
	if isCond(e) {
		return l.condValue(e), nil
	}

	switch e := e.(type) {
	case *sema.Const:
		return &Const{Value: bitsValue(e.Text), W: Long}, nil
	case *sema.Ref, *sema.Elem, *sema.Substr, *sema.Convert, *sema.Unspec, *sema.StringOf, *sema.FuncCall, *sema.Shared:
		b := l.bitsOf(e)

		return &Field{At: b.At, Size: b.size()}, b.Len
	case *sema.Concat:
		return l.shortConcat(e)
	case *sema.BuiltinCall:
		if e.Fn == sema.FnValid {
			return l.validPicture(e.Args[0]), nil
		}

		b := l.bitCall(e)

		return &Field{At: b.At, Size: b.size()}, b.Len
	case *sema.Unary:
		v, n := l.bitValue(e.Operand)

		// ^ complements the bits within the length, and no others.
		var ones Value = &Const{Value: mask(e.T.Length), W: Long}
		if n != nil {
			ones = &Field{At: Mem{Datum: l.longDatum(-1)}, Size: n}
		}

		return &Op{Kind: BitXor, Left: v, Right: ones}, n
	case *sema.Logical:
		lv, ln := l.bitValue(e.Left)
		rv, rn := l.bitValue(e.Right)

		kind := BitAnd
		if e.Op == sema.Or {
			kind = BitOr
		}

		return &Op{Kind: kind, Left: lv, Right: rv}, l.longer(e.Left.Type(), ln, e.Right.Type(), rn)
	}

	panic(fmt.Sprintf("ir: %T as a bit value", e))
}

// condValue is a condition's value as a BIT(1) value: 1 if it holds, else 0,
// in a temporary longword.
func (l *lowerer) condValue(e sema.Expr) Value {
	slot := l.temporary(Temporary, 4, "a test's value")
	at := Mem{Slot: slot}

	l.add(&When{
		If:   l.cond(e),
		Then: []Stmt{&Assign{To: at, Value: &Const{Value: 1, W: Long}}},
		Else: []Stmt{&Assign{To: at, Value: &Const{Value: 0, W: Long}}},
	})

	return &Load{From: at, W: Long}
}

// longer is the length of the result of & or |, max(l1,l2), when either is
// known only when the program runs (nil otherwise): types a and b with
// run-time lengths an and bn, or nil.
func (l *lowerer) longer(a sema.Type, an Value, b sema.Type, bn Value) Value {
	if an == nil && bn == nil {
		return nil
	}

	if an == nil {
		an = &Const{Value: int64(a.Length), W: Long}
	}

	if bn == nil {
		bn = &Const{Value: int64(b.Length), W: Long}
	}

	n := l.heldLength(narrowed(an, Long))
	l.add(&When{
		If:   &Cmp{Rel: Lt, Left: n, Right: narrowed(bn, Long)},
		Then: []Stmt{&Assign{To: n.(*Load).From, Value: narrowed(bn, Long)}},
	})

	return n
}

// shortConcat is x || y of 32 bits or fewer: x in a temporary longword,
// then y inserted at x's length.
func (l *lowerer) shortConcat(e *sema.Concat) (Value, Value) {
	lv, ln := l.bitValue(e.Left)
	rv, rn := l.bitValue(e.Right)

	slot := l.temporary(Temporary, 4, "a || value")
	at := Mem{Slot: slot}
	left := bitStr{Length: e.Left.Type().Length, Len: ln}
	right := bitStr{Length: e.Right.Type().Length, Len: rn}

	l.add(&Assign{To: at, Value: lv})
	l.add(&Insert{To: bitAt(at, left.size()), Size: right.size(), Value: rv})

	if ln == nil && rn == nil {
		return &Load{From: at, W: Long}, nil
	}

	return &Load{From: at, W: Long}, l.heldLength(&Op{Kind: Add, Left: left.size(), Right: right.size()})
}

// bitsOf is a bit-string expression's place, computed first if it must be:
// a constant's datum, a variable's or element's place, a SUBSTR's part of
// its string, a long || or logical operation's result in a temporary, and
// any value of 32 bits or fewer in a temporary longword.
func (l *lowerer) bitsOf(e sema.Expr) bitStr {
	t := e.Type()

	switch e := e.(type) {
	case *sema.Const:
		return bitStr{At: Mem{Datum: l.bitsDatum(e.Text)}, Length: len(e.Text)}
	case *sema.Ref, *sema.Elem, *sema.FuncCall, *sema.Shared:
		return l.bitVariable(e)
	case *sema.Substr:
		return l.bitSubstr(e)
	case *sema.Concat:
		if !short(t) {
			return l.longConcat(e)
		}
	case *sema.Unary, *sema.Logical:
		if !short(t) {
			return l.longOp(e)
		}
	case *sema.Convert:
		return l.convertBits(e)
	case *sema.BuiltinCall:
		if e.Fn != sema.FnValid {
			return l.bitCall(e)
		}
	case *sema.Unspec:
		// UNSPEC(r): r's storage's bits, from its first (19.2).
		return bitStr{At: l.placeOf(e.Of), Length: t.Length}
	case *sema.StringOf:
		return bitStr{At: l.placeOf(e.Of), Length: t.Length}
	}

	v, n := l.bitValue(e)
	slot := l.temporary(Temporary, 4, "a bit string's value")
	l.add(&Assign{To: Mem{Slot: slot}, Value: v})

	return bitStr{At: Mem{Slot: slot}, Length: t.Length, Len: n}
}

// bitTemp is a temporary of room for n bits, at least a byte.
func (l *lowerer) bitTemp(n int, note string) Mem {
	return Mem{Slot: l.temporary(Temporary, max((n+7)/8, 1), note)}
}

// longConcat computes x || y of more than 32 bits into a temporary: x's
// bits, then y's after them.
func (l *lowerer) longConcat(e *sema.Concat) bitStr {
	left, right := l.bitsOf(e.Left), l.bitsOf(e.Right)
	room := left.Length + right.Length
	at := l.bitTemp(room, "a || value")

	l.moveBits(bitStr{At: at, Length: left.Length, Len: left.Len}, left)
	l.moveBits(bitStr{At: bitAt(at, left.size()), Length: right.Length, Len: right.Len}, right)

	result := bitStr{At: at, Length: room}
	if e.T.Varying {
		result.Length = e.T.Length
		result.Len = l.heldLength(&Op{Kind: Add, Left: left.size(), Right: right.size()})

		if room > sema.MaxLength {
			limit := &Const{Value: sema.MaxLength, W: Long}
			l.add(&When{
				If:   &Cmp{Rel: Gt, Left: result.Len, Right: limit},
				Then: []Stmt{&Assign{To: result.Len.(*Load).From, Value: limit}},
			})
		}
	}

	return result
}

// longOp computes ^x, x & y, or x | y of more than 32 bits into a temporary,
// by PLIG$BIT_OP with the operation's truth table.
func (l *lowerer) longOp(e sema.Expr) bitStr {
	var (
		table int64
		x, y  bitStr
	)

	switch e := e.(type) {
	case *sema.Unary:
		table = tableNot
		x = l.bitsOf(e.Operand)
		y = x
	case *sema.Logical:
		table = tableAnd
		if e.Op == sema.Or {
			table = tableOr
		}

		x, y = l.bitsOf(e.Left), l.bitsOf(e.Right)
	}

	t := e.Type()
	result := bitStr{At: l.bitTemp(t.Length, "a bit string's value"), Length: t.Length}

	if t.Varying {
		result.Len = l.longer(sema.Bits(x.Length), x.Len, sema.Bits(y.Length), y.Len)
	}

	l.add(&Call{Routine: BitOp, Args: []Value{&Const{Value: table, W: Long}, l.bitDesc(x), l.bitDesc(y), l.bitDesc(result)}})

	return result
}

// bitSubstr is SUBSTR(s, i[, j]) of a bit string: s's bits from i, j of
// them, or the rest of s; no move (as a character string's, lowerstring.go).
func (l *lowerer) bitSubstr(e *sema.Substr) bitStr {
	s := l.bitsOf(e.String)

	var skip Value

	if c, ok := e.Start.(*sema.Const); ok {
		skip = &Const{Value: constValue(c) - 1, W: Long}
	} else {
		skip = l.heldLength(&Op{Kind: Sub, Left: l.long(e.Start), Right: &Const{Value: 1, W: Long}})
	}

	at := bitAt(s.At, skip)

	room := s.Length
	if c, ok := skip.(*Const); ok {
		room -= int(c.Value)
	}

	switch {
	case !e.T.Varying:
		return bitStr{At: at, Length: e.T.Length}
	case e.Length != nil:
		return bitStr{At: at, Length: room, Len: l.heldLength(l.long(e.Length))}
	}

	return bitStr{At: at, Length: room, Len: l.heldLength(&Op{Kind: Sub, Left: s.size(), Right: skip})}
}

// fieldOf is the value of a bit string's first bits, cut to a place of n
// (at most 32 bits): INSV of n's length cuts a value of 32 bits or fewer
// itself, so only a longer string is read as a field of n's length, or of
// its own when that, found when the program runs, is less.
func (l *lowerer) fieldOf(b bitStr, n bitStr) Value {
	if b.Length <= maxField {
		return &Field{At: b.At, Size: b.size()}
	}

	if b.Len == nil {
		return &Field{At: b.At, Size: n.size()}
	}

	size := l.heldLength(b.size())
	l.add(&When{
		If:   &Cmp{Rel: Gt, Left: size, Right: n.size()},
		Then: []Stmt{&Assign{To: size.(*Load).From, Value: n.size()}},
	})

	return &Field{At: b.At, Size: size}
}

// moveBits stores a bit string in another's place (8.4.2): padded with
// zeros or cut on the right. A place of 32 bits or fewer is given the
// source's value by INSV; a longer one by PLIG$BIT_MOVE.
func (l *lowerer) moveBits(to, from bitStr) {
	if to.Length > maxField {
		l.add(&Call{Routine: BitMove, Args: []Value{l.bitDesc(from), l.bitDesc(to)}})

		return
	}

	l.add(&Insert{To: to.At, Size: to.size(), Value: l.fieldOf(from, to)})
}

// storeBits assigns e to a BIT target: a variable, an element, or SUBSTR as
// a pseudovariable (12.5), its bits stored in place. A value of 32 bits or
// fewer given a place of 32 bits or fewer is computed and inserted; any
// other is moved.
func (l *lowerer) storeBits(target, e sema.Expr) {
	var to bitStr

	switch t := target.(type) {
	case *sema.Substr:
		to = l.bitSubstr(t)
	case *sema.Unspec, *sema.StringOf:
		// UNSPEC or STRING as a pseudovariable (12.5).
		to = l.bitsOf(t)
	default:
		to = l.bitVariable(target)
	}

	if to.Length <= maxField && short(e.Type()) {
		v, _ := l.bitValue(e)
		l.add(&Insert{To: to.At, Size: to.size(), Value: v})

		return
	}

	l.moveBits(to, l.bitsOf(e))
}

// bitDesc is a bit string's class UBS descriptor's address, for
// GOVAX$PLIRTL: a constant's in $PDATA; any other's in the frame, from a
// prototype, given its address, and its bit position and length when the
// program computes them.
func (l *lowerer) bitDesc(b bitStr) Value {
	d := Descriptor{Class: ClassUBS, Dtype: DtypeVU, Length: b.Length}

	if b.At.Datum != nil && b.At.Bit == nil && b.Len == nil && b.At.Offset == 0 {
		d.Points = b.At.Datum

		return &Addr{Of: Mem{Datum: l.descriptor(d)}}
	}

	pos, constPos := b.At.Bit.(*Const)
	if constPos {
		d.Pos = int(pos.Value)
	}

	desc := l.described(d, byteOf(b.At), "a bit string's descriptor")

	if b.At.Bit != nil && !constPos {
		l.add(&Assign{To: Mem{Slot: desc.Slot, Offset: 8}, Value: narrowed(b.At.Bit, Long)})
	}

	if b.Len != nil {
		l.add(&Assign{To: desc, Value: narrowed(b.Len, Word)})
	}

	return &Addr{Of: desc}
}

// bitCond is a test of a bit string that isn't a condition: true if any bit
// is 1 (14.4). A string of 32 bits or fewer is compared with 0; a longer
// one is PLIG$BIT_ANY's.
func (l *lowerer) bitCond(e sema.Expr) Cond {
	c := &Cmp{Rel: Ne, Right: &Const{Value: 0, W: Long}}
	c.Before = l.collect(func() {
		if short(e.Type()) {
			c.Left, _ = l.bitValue(e)

			return
		}

		c.Left = l.callValue(BitAny, l.bitDesc(l.bitsOf(e)))
	})

	return c
}

// bitCompare is a comparison of two bit strings, the shorter padded with
// zeros (Phase 124's A.4): of values of 32 bits or fewer, CMPL for = and
// ^=, BitOrder for the others; of longer ones, PLIG$BIT_CMP's -1, 0, or 1
// against 0.
func (l *lowerer) bitCompare(e *sema.Compare) Cond {
	rel := relations[e.Op]
	c := &Cmp{Rel: rel, Right: &Const{Value: 0, W: Long}}

	c.Before = l.collect(func() {
		if short(e.Left.Type()) && short(e.Right.Type()) {
			left, _ := l.bitValue(e.Left)
			right, _ := l.bitValue(e.Right)

			if rel == Eq || rel == Ne {
				c.Left, c.Right = left, right

				return
			}

			c.Left = &BitOrder{Left: left, Right: right}

			return
		}

		c.Left = l.callValue(BitCmp, l.bitDesc(l.bitsOf(e.Left)), l.bitDesc(l.bitsOf(e.Right)))
	})

	return c
}

// callValue calls a GOVAX$PLIRTL function and returns its value, held in a
// temporary longword.
func (l *lowerer) callValue(routine string, args ...Value) Value {
	slot := l.temporary(Temporary, 4, "a function's value")
	at := Mem{Slot: slot}
	l.add(&Call{Routine: routine, Args: args, Result: &at})

	return &Load{From: at, W: Long}
}

// bitItem is a bit string's descriptor for PUT LIST (17.1.2.4: written in
// apostrophes, then B).
func (l *lowerer) bitItem(e sema.Expr) Mem {
	return l.bitDesc(l.bitsOf(e)).(*Addr).Of
}

// bitValueOrPlace is a bit string's run-time length as a longword (a
// constant when known), computing the string as it must be: LENGTH's
// argument.
func (l *lowerer) bitValueOrPlace(e sema.Expr) (bitStr, Value) {
	b := l.bitsOf(e)

	return b, b.size()
}

// holdBits computes an assignment's bit-string value once, for several
// targets or every element of an array (12.1): a constant's datum or a
// scalar variable's place as they are; an element's or a SUBSTR's bits
// copied to a temporary, since a target may be its variable; any other
// value is in a temporary already.
func (l *lowerer) holdBits(e sema.Expr) bitStr {
	b := l.bitsOf(e)

	switch e.(type) {
	case *sema.Elem, *sema.Substr:
		temp := bitStr{At: l.bitTemp(b.Length, "a value for a statement"), Length: b.Length, Len: b.Len}
		l.moveBits(temp, b)

		return temp
	}

	return b
}

// bitVariable is a bit-string variable's place and length: a BIT(*)
// parameter's length is its argument's, which its slot holds after the
// address.
func (l *lowerer) bitVariable(e sema.Expr) bitStr {
	t := e.Type()
	at := l.placeOf(e)

	if !t.Star {
		return bitStr{At: at, Length: t.Length}
	}

	return bitStr{At: at, Length: t.Length, Len: &Load{From: Mem{Slot: at.Slot, Offset: 4, Frame: at.Frame}, W: Long}}
}

// bitDummy is a dummy argument for a BIT(*) parameter: a copy of a bit
// string's value in the frame, and the address of a class UBS descriptor
// of it.
func (l *lowerer) bitDummy(e sema.Expr) Value {
	from := l.bitsOf(e)
	to := bitStr{At: l.bitTemp(from.Length, "a BIT dummy argument"), Length: from.Length, Len: from.Len}
	l.moveBits(to, from)

	return l.bitDesc(to)
}
