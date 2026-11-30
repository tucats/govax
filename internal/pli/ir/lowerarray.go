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
		return l.varMem(e.Sym)
	case *sema.Elem:
		return l.elemMem(e)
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
	size := int64(e.Sym.Type.Size())
	m := l.varMem(e.Sym)

	if size == 0 {
		// CHARACTER(0): every element is the array's start.
		return m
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

			term := l.long(sub)
			if lower != 0 {
				term = &Op{Kind: Sub, Left: term, Right: &Const{Value: lower, W: Long}}
			}

			if k := stride / size; k != 1 {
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

	if total := offset + int64(m.Slot.Offset); total < math.MinInt32 || total > math.MaxInt32 {
		offset, index = build(false)
	}

	m.Offset = int(offset)

	if index != nil {
		m.Index, m.Scale = index, int(size)
	}

	return m
}

// eachElement lowers a loop over a whole array's elements, in storage
// order, which is row-major order (10.1.5): body is given each element's
// number from the array's start, as an index. The count is held in a
// Control slot until the loop ends.
func (l *lowerer) eachElement(count int64, note string, body func(index Value)) {
	counter := l.hold(Control, 4, "an element's number, in a whole array")
	at := Mem{Slot: counter}
	number := func() Value { return &Load{From: at, W: Long} }

	l.add(&Assign{To: at, Value: &Const{Value: 0, W: Long}})

	test := l.pending("the test for " + note)
	loop := l.pending(note)
	after := l.pending("after " + note)

	l.place(test)
	l.current.End = &Branch{If: &Cmp{Rel: Lt, Left: number(), Right: &Const{Value: count, W: Long}}, Then: loop, Else: after}

	l.place(loop)
	body(number())
	l.add(&Assign{To: at, Value: &Op{Kind: Add, Left: number(), Right: &Const{Value: 1, W: Long}}})
	l.jumpTo(test)

	l.place(after)
	l.release(counter)
}

// nthElement is a whole array's element at a number from its start.
func (l *lowerer) nthElement(sym *sema.Symbol, index Value) Mem {
	m := l.varMem(sym)

	if size := sym.Type.Size(); size > 0 {
		m.Index, m.Scale = index, size
	}

	return m
}

// held is a value computed once to be stored in several places: a binary
// value (a constant, a variable's load, or a temporary's), or a character
// string's place.
type held struct {
	binary Value
	text   Text
	isText bool
}

// holdValue computes an assignment's scalar value once, for several
// targets or every element of an array (12.1: the value is computed before
// any target is changed). A constant or a scalar variable needs no
// temporary; an element does, since a target may be its array, and so
// does a computed value.
func (l *lowerer) holdValue(e sema.Expr) held {
	if e.Type().Kind == sema.Character {
		t := l.textOf(e)

		if _, ok := e.(*sema.Elem); ok {
			temp := l.temporary(Temporary, t.Length, "a value for a statement")
			to := Text{At: Mem{Slot: temp}, Length: t.Length}
			l.add(&Move{To: to, From: t})
			t = to
		}

		return held{text: t, isText: true}
	}

	switch e := e.(type) {
	case *sema.Const:
		return held{binary: &Const{Value: constValue(e), W: Long}}
	case *sema.Ref:
		return held{binary: &Load{From: l.varMem(e.Sym), W: WidthOf(e.Sym.Type)}}
	}

	temp := l.temporary(Temporary, 4, "a value for a statement")
	l.add(&Assign{To: Mem{Slot: temp}, Value: l.long(e)})

	return held{binary: &Load{From: Mem{Slot: temp}, W: Long}}
}

// storeHeld stores a held value at a place of type t: a string moved,
// padded or cut (12.1); a binary value converted to the place's width.
func (l *lowerer) storeHeld(to Mem, t sema.Type, h held) {
	if h.isText {
		l.add(&Move{To: Text{At: to, Length: t.Length}, From: h.text})

		return
	}

	w := WidthOf(t)

	switch v := h.binary.(type) {
	case *Const:
		l.add(&Assign{To: to, Value: &Const{Value: v.Value, W: w}})
	default:
		l.add(&Assign{To: to, Value: narrowed(v, w)})
	}
}

// copyArray assigns one whole array to another of its type and bounds
// (10.1.4): their storage, byte for byte, as one move.
func (l *lowerer) copyArray(to, from *sema.Symbol) {
	size := to.Size()
	if to == from || size == 0 {
		return
	}

	l.add(&Move{To: Text{At: l.varMem(to), Length: size}, From: Text{At: l.varMem(from), Length: size}})
}

// fillArray gives every element of a whole array a held value (10.1.4).
func (l *lowerer) fillArray(sym *sema.Symbol, h held) {
	l.eachElement(sym.Array.Count, "each element of "+sym.Name, func(index Value) {
		l.storeHeld(l.nthElement(sym, index), sym.Type, h)
	})
}
