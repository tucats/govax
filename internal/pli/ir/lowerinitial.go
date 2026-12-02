package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// INITIAL (PHASE-121's A.7; sema's initial.go): an AUTOMATIC variable's
// list is assigned at each activation of its block, element by element in
// row-major order (10.1.3), a scalar being one element.
//
// While every count so far is a constant, each item's elements are known
// when compiling: an item of one element is stored at its place, a run of
// several by a loop over them, its value computed once before the loop. An
// item with a factor the program computes makes the element number a
// Control slot from there on: each item is then a loop that stores its
// value while its count lasts and elements remain (an excess is dropped,
// as sema's comment says). An array whose bounds are computed at its
// block's entry takes that path from its first item, its count of
// elements the one its entry found.

// initialList lowers a variable's INITIAL list.
func (l *lowerer) initialList(sym *sema.Symbol) {
	held := len(l.taken)
	defer l.giveBack(held)

	if sym.Array != nil && sym.Array.Dynamic {
		l.dynamicInitial(sym)

		return
	}

	elements := int64(1)
	if sym.Array != nil {
		elements = sym.Array.Count
	}

	var at *Slot // the next element's number, once it isn't known

	next := int64(0) // the next element's number while it is known

	for _, item := range sym.Initial {
		if at == nil && item.Factors == nil {
			l.knownRun(sym, item, next)

			next += item.Count

			continue
		}

		if at == nil {
			at = l.hold(Control, 4, "the next element INITIAL gives a value")
			l.add(&Assign{To: Mem{Slot: at}, Value: &Const{Value: next, W: Long}})
		}

		l.computedRun(sym, item, at, &Const{Value: elements, W: Long}, func(number func() Value) Mem {
			return l.elementAt(sym, 0, number)
		})
	}

	if at != nil {
		l.release(at)
	}
}

// dynamicInitial lowers the INITIAL list of an array whose bounds are
// computed at its block's entry: each item a computed run, while the
// elements its entry counted last.
func (l *lowerer) dynamicInitial(sym *sema.Symbol) {
	at := l.hold(Control, 4, "the next element INITIAL gives a value")
	l.add(&Assign{To: Mem{Slot: at}, Value: &Const{Value: 0, W: Long}})

	base := l.varMem(sym)

	for _, item := range sym.Initial {
		count := &Load{From: l.at(l.starInfo(sym).count), W: Long}
		l.computedRun(sym, item, at, count, func(number func() Value) Mem {
			return l.nthElement(sym, base, number())
		})
	}

	l.release(at)
}

// knownRun stores an item's value in the item.Count elements from the
// element numbered first, all known when compiling.
func (l *lowerer) knownRun(sym *sema.Symbol, item *sema.InitItem, first int64) {
	if item.Value == nil || item.Count == 0 {
		return
	}

	h := l.holdValue(item.Value)

	if item.Count == 1 {
		l.storeHeld(l.elementNumbered(sym, first), sym.Type, h)

		return
	}

	l.eachElement(&Const{Value: item.Count, W: Long}, "each element INITIAL gives "+sema.Expression(item.Value), func(index Value) {
		l.storeHeld(l.elementAt(sym, first, func() Value { return index }), sym.Type, h)
	})
}

// computedRun stores an item's value in as many elements as its count
// says, from the element the at slot numbers, while elements remain (of
// the count elements), counting at on past them (a * item's too). place is
// the element of a number's place.
func (l *lowerer) computedRun(sym *sema.Symbol, item *sema.InitItem, at *Slot, elements Value, place func(number func() Value) Mem) {
	number := func() Value { return &Load{From: Mem{Slot: at}, W: Long} }

	// The count: the constant factors' product times each computed one.
	var count Value
	if item.Count != 1 || item.Factors == nil {
		count = &Const{Value: item.Count, W: Long}
	}

	for _, f := range item.Factors {
		if count == nil {
			count = l.long(f)
		} else {
			count = &Op{Kind: Mul, Left: count, Right: l.long(f)}
		}
	}

	left := l.temporary(Temporary, 4, "how many elements an INITIAL item has still to give")
	remaining := func() Value { return &Load{From: Mem{Slot: left}, W: Long} }

	l.add(&Assign{To: Mem{Slot: left}, Value: count})

	var h held
	if item.Value != nil {
		h = l.holdValue(item.Value)
	}

	note := "each element INITIAL gives *"
	if item.Value != nil {
		note = "each element INITIAL gives " + sema.Expression(item.Value)
	}

	test := l.pending("the count's test for " + note)
	room := l.pending("the elements' test for " + note)
	loop := l.pending(note)
	after := l.pending("after " + note)

	l.place(test)
	l.current.End = &Branch{If: &Cmp{Rel: Gt, Left: remaining(), Right: &Const{Value: 0, W: Long}}, Then: room, Else: after}

	l.place(room)
	l.current.End = &Branch{If: &Cmp{Rel: Lt, Left: number(), Right: elements}, Then: loop, Else: after}

	l.place(loop)

	if item.Value != nil {
		l.storeHeld(place(number), sym.Type, h)
	}

	l.add(&Assign{To: Mem{Slot: at}, Value: &Op{Kind: Add, Left: number(), Right: &Const{Value: 1, W: Long}}})
	l.add(&Assign{To: Mem{Slot: left}, Value: &Op{Kind: Sub, Left: remaining(), Right: &Const{Value: 1, W: Long}}})
	l.jumpTo(test)

	l.place(after)
}

// elementNumbered is the place of a variable's element of a number known
// when compiling, counting from 0 in row-major order: a scalar's place for
// 0, or its first element's moved on by each subscript's share.
func (l *lowerer) elementNumbered(sym *sema.Symbol, number int64) Mem {
	m := l.varMem(sym)

	if sym.Array == nil {
		return m
	}

	arr := sym.Array
	offset := int64(0)

	for i := len(arr.Bounds) - 1; i >= 0; i-- {
		extent := arr.Extent(i)
		offset += number % extent * arr.Strides[i]
		number /= extent
	}

	if arr.Bits {
		return bitAt(m, &Const{Value: offset, W: Long})
	}

	m.Offset += int(offset)

	return m
}

// elementAt is the place of a variable's element numbered first plus a
// number the program computes, counting from 0 in row-major order. In an
// array of one block of storage, first moves the place on and the number
// counts elements from there, as indexed mode takes it; in a member of an
// array of structures, whose elements aren't one after another, the whole
// number is taken apart into its subscripts, the rightmost the number
// modulo its extent, and the index counts bytes. In a packed array of bit
// strings the same sums count bits, and are the place's Bit.
func (l *lowerer) elementAt(sym *sema.Symbol, first int64, index func() Value) Mem {
	m := l.varMem(sym)
	arr := sym.Array
	size := int64(sym.Type.Size())

	// A scalar is its one element, the only one the number can name.
	if size == 0 || arr == nil {
		return m
	}

	if arr.Bits {
		size = int64(sym.Type.Length)
	}

	if contiguous(arr, size) && arr.Bits {
		number := &Op{Kind: Add, Left: index(), Right: &Const{Value: first, W: Long}}

		return bitAt(m, &Op{Kind: Mul, Left: number, Right: &Const{Value: size, W: Long}})
	}

	if contiguous(arr, size) {
		m.Offset += int(first * size)
		m.Index, m.Scale = index(), int(size)

		return m
	}

	number := index
	if first != 0 {
		number = func() Value { return &Op{Kind: Add, Left: index(), Right: &Const{Value: first, W: Long}} }
	}

	// The number's share of each dimension, from the rightmost: its
	// subscript (counted from 0) is the number divided by the extents to
	// its right, modulo its own extent.
	var offset Value

	below := int64(1)

	for i := len(arr.Bounds) - 1; i >= 0; i-- {
		extent := arr.Extent(i)

		sub := number()
		if below != 1 {
			sub = &Op{Kind: Div, Left: sub, Right: &Const{Value: below, W: Long}}
		}

		if i > 0 {
			sub = modulo(sub, extent)
		}

		term := sub
		if stride := arr.Strides[i]; stride != 1 {
			term = &Op{Kind: Mul, Left: sub, Right: &Const{Value: stride, W: Long}}
		}

		if offset == nil {
			offset = term
		} else {
			offset = &Op{Kind: Add, Left: offset, Right: term}
		}

		below *= extent
	}

	if arr.Bits {
		return bitAt(m, offset)
	}

	m.Index, m.Scale = offset, 1

	return m
}

// modulo is v modulo n, for v not negative: v - (v / n) * n.
func modulo(v Value, n int64) Value {
	c := &Const{Value: n, W: Long}

	return &Op{Kind: Sub, Left: v, Right: &Op{Kind: Mul, Left: &Op{Kind: Div, Left: v, Right: c}, Right: c}}
}

// contiguous reports whether an array's elements are one after another in
// row-major order: each stride the next one's times its extent, the last
// the element's size.
func contiguous(arr *sema.Array, size int64) bool {
	stride := size

	for i := len(arr.Bounds) - 1; i >= 0; i-- {
		if arr.Strides[i] != stride {
			return false
		}

		stride *= arr.Extent(i)
	}

	return true
}
