package ir

import (
	"math"

	"github.com/tucats/govax/internal/pli/sema"
)

// Arrays (PHASE-121's A.6): an element's place, and whole arrays assigned
// and written an element at a time.

// placeOf is the place a variable reference names: a scalar's slot, or an
// element's place in its array's.
func (l *lowerer) placeOf(e sema.Expr) Mem {
	switch e := e.(type) {
	case *sema.Ref:
		return l.symMem(e.Sym, e.Locator)
	case *sema.Elem:
		return l.elemMem(e)
	case *sema.Held:
		return l.helds[e.Part]
	case *sema.ArrayReduce:
		if at, ok := l.reduced[e]; ok {
			return at
		}

		if l.collecting > 0 {
			panic("ir: an array built-in computed in straight-line code")
		}

		return l.reduce(e)
	case *sema.Unspec:
		return l.placeOf(e.Of)
	case *sema.StringOf:
		return l.placeOf(e.Of)
	case *sema.FuncCall:
		return l.funcCall(e)
	case *sema.Shared:
		return l.sharedPlace(e)
	case *sema.Part:
		return l.partPlace(e)
	case *sema.Placed:
		return l.placed[e]
	case *sema.Pair, *sema.ComplexOp:
		return l.complexPlace(e)
	}

	panic("ir: a place of a " + sema.Expression(e))
}

// elemMem is an element's place. Its offset from the array's start is the
// virtual origin plus each subscript times its dimension's stride (sema's
// Array): a constant subscript's share is added to the offset now, and the
// others' are summed into the index, counted in elements, so that the code
// generator can use indexed mode. A(I, 3) of A(2:4, 0:9) FIXED BINARY(15)
// is A's slot - 40 + 6, indexed by I*10 (the first stride, 20 bytes, in
// elements of 2).
//
// When the origin is far from the array (bounds near 2³¹), the offset
// might not fit an instruction's displacement: then each subscript's
// lower bound is taken from it first, so the offset is within the array.
func (l *lowerer) elemMem(e *sema.Elem) Mem {
	arr := e.Sym.Array

	// A member of an array of structures with * bounds: its owner's
	// descriptor, its offset in the structure, and its own dimensions
	// (dynamicElem's way, the owner's strides counting structures).
	if arr.Star && arr.Owner != nil && arr.Owner != e.Sym {
		return l.dynamicElem(e)
	}

	if arr.Star {
		return l.starElem(e)
	}

	if arr.Dynamic && arr.AtReference {
		return l.basedElem(e)
	}

	if arr.Dynamic {
		return l.dynamicElem(e)
	}

	size := int64(e.Sym.Type.Size())
	m := l.symMem(e.Sym, e.Locator)

	if arr.Bits {
		return l.bitElem(e, m)
	}

	if size == 0 {
		// CHARACTER(0): every element is the array's start.
		return m
	}

	// The index counts elements when every stride is a whole number of
	// them; a member of an array of structures has its structure's stride,
	// which needn't be, and then the index counts bytes.
	unit := size

	for _, stride := range arr.Strides {
		if stride%size != 0 {
			unit = 1
		}
	}

	// Each computed subscript is lowered once, and checked under /CHECK,
	// before build lays out the place (which it may do twice).
	subs := make([]Value, len(e.Subscripts))

	for i, sub := range e.Subscripts {
		if _, ok := sub.(*sema.Const); !ok {
			subs[i] = l.checkedSubscript(l.long(sub), i, arr.Bounds[i].Lower, arr.Bounds[i].Upper)
		}
	}

	build := func(fromOrigin bool) (int64, Value) {
		var offset int64

		var index Value

		if fromOrigin {
			offset = arr.Origin
		}

		for i, sub := range e.Subscripts {
			stride := arr.Strides[i]
			lower := int64(0)

			if !fromOrigin {
				lower = arr.Bounds[i].Lower
			}

			if c, ok := sub.(*sema.Const); ok {
				offset += (constValue(c) - lower) * stride

				continue
			}

			term := subs[i]
			if lower != 0 {
				term = &Op{Kind: Sub, Left: term, Right: &Const{Value: lower, W: Long}}
			}

			if k := stride / unit; k != 1 {
				term = &Op{Kind: Mul, Left: term, Right: &Const{Value: k, W: Long}}
			}

			if index == nil {
				index = term
			} else {
				index = &Op{Kind: Add, Left: index, Right: term}
			}
		}

		return offset, index
	}

	offset, index := build(true)

	// A STATIC variable's displacement is its symbol's plus the offset,
	// which the linker's relocation adds; a frame slot's is a number.
	base := int64(m.Offset)
	if m.Slot != nil {
		base += int64(m.Slot.Offset)
	}

	if total := offset + base; total < math.MinInt32 || total > math.MaxInt32 {
		offset, index = build(false)
	}

	m.Offset += int(offset)

	if index != nil {
		m.Index, m.Scale = index, int(unit)
	}

	return m
}

// bitElem is an element's place in a packed array of bit strings (sema's
// Array.Bits): the array's place m, its Bit moved on by the virtual origin
// plus each subscript times its stride, all in bits. EXTZV and INSV take a
// bit position anywhere in a longword's range, so no index is needed.
func (l *lowerer) bitElem(e *sema.Elem, m Mem) Mem {
	arr := e.Sym.Array
	offset := arr.Origin

	var index Value

	for i, sub := range e.Subscripts {
		stride := arr.Strides[i]

		if c, ok := sub.(*sema.Const); ok {
			offset += constValue(c) * stride

			continue
		}

		var term Value = l.checkedSubscript(l.long(sub), i, arr.Bounds[i].Lower, arr.Bounds[i].Upper)
		if stride != 1 {
			term = &Op{Kind: Mul, Left: term, Right: &Const{Value: stride, W: Long}}
		}

		if index == nil {
			index = term
		} else {
			index = &Op{Kind: Add, Left: index, Right: term}
		}
	}

	m = bitAt(m, &Const{Value: offset, W: Long})
	if index != nil {
		m = bitAt(m, index)
	}

	return m
}

// eachElement lowers a loop over a whole array's elements, in storage
// order, which is row-major order (10.1.5): body is given each element's
// number from the array's start, as an index. The count is held in a
// Control slot until the loop ends.
func (l *lowerer) eachElement(count Value, note string, body func(index Value)) {
	counter := l.hold(Control, 4, "an element's number, in a whole array")
	at := Mem{Slot: counter}
	number := func() Value { return &Load{From: at, W: Long} }

	l.add(&Assign{To: at, Value: &Const{Value: 0, W: Long}})

	test := l.pending("the test for " + note)
	loop := l.pending(note)
	after := l.pending("after " + note)

	l.place(test)
	l.current.End = &Branch{If: &Cmp{Rel: Lt, Left: number(), Right: count}, Then: loop, Else: after}

	l.place(loop)
	body(number())
	l.add(&Assign{To: at, Value: &Op{Kind: Add, Left: number(), Right: &Const{Value: 1, W: Long}}})
	l.jumpTo(test)

	l.place(after)
	l.release(counter)
}

// nthElement is a whole array's element at a number from its start, m
// the array's place.
func (l *lowerer) nthElement(sym *sema.Symbol, m Mem, index Value) Mem {
	if m.Index != nil && !sym.Array.Bits {
		// An array whose place is indexed already (a DEFINED one on an
		// element, B(I)): its first element's address, held, indexed.
		held := l.temporary(Temporary, 4, "the first element's address of "+sym.Name)
		l.add(&Assign{To: Mem{Slot: held}, Value: &Addr{Of: m}})
		m = Mem{Slot: held, Deferred: true}
	}

	if sym.Array.Bits {
		return bitAt(m, &Op{Kind: Mul, Left: index, Right: &Const{Value: int64(sym.Type.Length), W: Long}})
	}

	if starString(sym) {
		return l.stringElement(sym, m, index)
	}

	if size := sym.Type.Size(); size > 0 {
		m.Index, m.Scale = index, size
	}

	return m
}

// held is a value computed once to be stored in several places: an
// arithmetic constant, converted to each place's type as it is stored; a
// binary value (a variable's load, or a temporary's); a packed decimal
// value of a scale (a variable's place, or a temporary's); a FLOAT value
// (likewise); or a character string's place.
type held struct {
	constant *sema.Const
	binary   Value
	text     Text
	isText   bool
	bits     bitStr
	isBits   bool
	dec      Packed
	decScale int
	isDec    bool

	// binScale is a binary value's scale.
	binScale int

	// flt is a FLOAT value, if isFloat.
	flt     Floating
	isFloat bool

	// typ is the value's type.
	typ sema.Type

	// cplx is a complex value's place, if isComplex (lowercomplex.go).
	cplx      Mem
	isComplex bool
}

// holdValue computes an assignment's scalar value once, for several
// targets or every element of an array (12.1: the value is computed before
// any target is changed). A constant or a scalar variable needs no
// temporary; an element does, since a target may be its array, and so
// does a computed value.
func (l *lowerer) holdValue(e sema.Expr) held {
	h := l.holdOf(e)
	h.typ = e.Type()

	return h
}

// holdOf is holdValue's work, the value's type not yet set.
func (l *lowerer) holdOf(e sema.Expr) held {
	if e.Type().IsComplex() {
		return l.holdComplex(e)
	}

	if e.Type().IsPair() {
		at := Mem{Slot: l.temporary(Temporary, 8, pairNote(e.Type())+" for a statement")}
		l.storeLabel(at, e)

		return held{text: Text{At: at, Length: 8}, isText: true}
	}

	if e.Type().Kind == sema.Bit {
		return held{bits: l.holdBits(e), isBits: true}
	}

	if k := e.Type().Kind; k == sema.Character || k == sema.Picture {
		t := l.textOf(e)

		// An element, or a SUBSTR of a variable, is copied, since a
		// target may be its variable; a || is a temporary already.
		switch e.(type) {
		case *sema.Elem, *sema.Substr:
			temp := l.temporary(Temporary, max(t.Length, 1), "a value for a statement")
			to := Text{At: Mem{Slot: temp}, Length: t.Length, Len: t.Len}
			l.add(&Move{To: to, From: t})
			t = to
		}

		return held{text: t, isText: true}
	}

	if c, ok := e.(*sema.Const); ok {
		return held{constant: c}
	}

	if t := e.Type(); t.Kind == sema.FixedDecimal {
		h := held{decScale: t.Scale, isDec: true}

		switch e.(type) {
		case *sema.Ref:
			h.dec = l.dec(e)
		case *sema.Elem:
			h.dec = l.packedTemp(t.Precision)
			l.add(&Shift{To: h.dec, From: l.dec(e)})
		default:
			temp := l.packedTemp(t.Precision)
			h.dec = l.decInto(e, &temp)
		}

		return h
	}

	if t := e.Type(); t.IsFloat() {
		h := held{isFloat: true}

		switch e.(type) {
		case *sema.Ref:
			h.flt = l.flt(e)
		case *sema.Elem:
			h.flt = l.floatTemp(t.Format)
			l.add(&FloatMove{To: h.flt, From: l.flt(e)})
		default:
			temp := l.floatTemp(t.Format)
			h.flt = l.fltInto(e, &temp)
		}

		return h
	}

	q := e.Type().Scale

	switch e := e.(type) {
	case *sema.Ref:
		if v := symbolic(e); v != nil {
			return held{binary: v, binScale: q}
		}

		return held{binary: &Load{From: l.placeOf(e), W: WidthOf(e.Sym.Type)}, binScale: q}
	}

	temp := l.temporary(Temporary, 4, "a value for a statement")
	l.add(&Assign{To: Mem{Slot: temp}, Value: l.long(e)})

	return held{binary: &Load{From: Mem{Slot: temp}, W: Long}, binScale: q}
}

// storeHeld stores a held value at a place of type t: a string moved,
// padded or cut (12.1); a binary value converted to the place's width.
func (l *lowerer) storeHeld(to Mem, t sema.Type, h held) {
	if h.isComplex || t.IsComplex() {
		l.storeHeldComplex(to, t, h)

		return
	}

	if t.IsPair() {
		l.add(&Move{To: Text{At: to, Length: 8}, From: h.text})

		return
	}

	if l.storeCrossing(to, t, h) {
		return
	}

	if h.constant == nil && !h.isText && !h.isBits && l.storeConverted(to, t, h) {
		return
	}

	switch {
	case h.isBits:
		l.moveBits(bitStr{At: to, Length: t.Length}, h.bits)
	case h.isText:
		l.storeText(to, t, h.text)
	case h.constant != nil && t.IsFloat():
		l.add(&FloatMove{To: Floating{At: to, Format: t.Format}, From: Floating{At: Mem{Datum: l.floatDatum(h.constant, t.Format)}, Format: t.Format}})
	case h.isFloat:
		l.add(&FloatMove{To: Floating{At: to, Format: t.Format}, From: h.flt})
	case h.constant != nil && t.Kind == sema.FixedDecimal:
		l.add(&Shift{To: Packed{At: to, Digits: t.Precision}, From: l.constAt(h.constant, t)})
	case h.constant != nil:
		l.add(&Assign{To: to, Value: &Const{Value: binaryValue(h.constant, t.Scale), W: WidthOf(t)}})
	case h.isDec:
		l.add(&Shift{To: Packed{At: to, Digits: t.Precision}, From: h.dec, Count: t.Scale - h.decScale})
	case h.binScale != t.Scale:
		l.add(&Assign{To: to, Value: narrowed(align(widened(h.binary), h.binScale, t.Scale), WidthOf(t))})
	default:
		l.add(&Assign{To: to, Value: narrowed(h.binary, WidthOf(t))})
	}
}

// fillArray gives every element of a whole array a held value (10.1.4).
func (l *lowerer) fillArray(r *sema.Ref, h held) {
	sym := r.Sym
	base := l.placeOf(r)

	if l.fillBits(sym, base, h) {
		return
	}

	l.eachArrayElement([]*sema.Ref{r}, []Mem{base}, "each element of "+sym.QualifiedName(), func(at []Mem, _ Value, _ []Value) {
		l.storeHeld(at[0], sym.Type, h)
	})
}

// fillBits, under /OPTIMIZE, gives a whole packed array of bit strings
// one value whose every bit is the same, '1'B or '0'B to a BIT(1) array
// say, a byte at a time: its bits lie one after another from the array's
// first, so all but the last few are whole bytes, filled with ^XFF or 0
// (Fill, MOVC5), and the rest are one INSV. A loop over 8,191 elements of
// BIT(1), an INSV each, is then two instructions. It reports false, and
// lowers nothing, for any other array or value.
func (l *lowerer) fillBits(sym *sema.Symbol, base Mem, h held) bool {
	if !l.ctx.opts.Optimize || !sym.Array.Bits || !h.isBits || h.bits.Len != nil || h.bits.At.Datum == nil ||
		h.bits.At.Datum.Kind != BitsDatum || base.Bit != nil || base.Index != nil || base.Frame != nil || base.Deferred {
		return false
	}

	// The element's value: the constant's bits, padded with zeros or cut
	// to the element's length (8.4.2), every one of them the same.
	n := sym.Type.Length
	bits := h.bits.At.Datum.Text
	value := byte('0')

	for i := range n {
		b := byte('0')
		if i < len(bits) && i < h.bits.Length {
			b = bits[i]
		}

		if i == 0 {
			value = b
		} else if b != value {
			return false
		}
	}

	total := sym.Array.Count * int64(n)
	if n == 0 || total > 8*65535 {
		return false
	}

	fill, ones := byte(0), int64(0)
	if value == '1' {
		fill, ones = 0xFF, 1
	}

	if whole := int(total / 8); whole > 0 {
		l.add(&Fill{To: base, Length: whole, Byte: fill})
	}

	if rest := total % 8; rest > 0 {
		at := base
		at.Offset += int(total / 8)
		l.add(&Insert{To: at, Size: &Const{Value: rest, W: Long}, Value: &Const{Value: ones * (1<<rest - 1), W: Long}})
	}

	return true
}
