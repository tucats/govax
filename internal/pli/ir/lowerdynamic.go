package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// AUTOMATIC arrays whose bounds are computed (the 1983 manual's 10.1.1:
// "the extents of automatic data are evaluated at block entry"; sema's
// Array.Dynamic).
//
// DECLARE M(N, 2:N+1) FLOAT BINARY(53) in a procedure whose N is a
// parameter has bounds nobody knows until the procedure is called, so its
// storage can't be part of the frame, whose size is fixed when the program
// is compiled. Its block's entry code does what a caller does for a
// parameter with * bounds, for the block's own array: it computes the
// bounds, fills in a class A descriptor (lowerstar.go has its layout) in
// the frame with them, the multipliers, and the array's size, makes that
// many bytes on the stack, as an AUTOMATIC CHARACTER(N) string's are, and
// sets the descriptor's DSC$A_POINTER and A0. The block's RET gives the
// stack back. From then on the array is used as a parameter with * bounds
// is: an element is @A0(FP)[index], with a stride per dimension counted in
// elements; DIMENSION, LBOUND, HBOUND, and /CHECK read the descriptor; and
// passed to a parameter with * bounds, the descriptor goes as it is. The
// variable's own slot holds the first element's address, so the whole
// array, its elements one after another, is reached as a parameter's.
//
// An array of structures is the same, its element a structure: a member's
// element, T(I).X, is A0 plus I's stride (in structures) times the
// structure's size, plus X's offset in the structure, and the member's own
// constant dimensions after that.
//
// An upper bound below its lower bound makes the dimension's extent 0, and
// so the array empty (govax's reading: the manual doesn't say).

// dynamicArrays is a block's entry code for its arrays whose bounds are
// computed (Array.Dynamic), each major array of scalars or of structures
// in the order declared: bounds, descriptor, storage.
func (l *lowerer) dynamicArrays(b *sema.Block) {
	for _, sym := range b.Symbols {
		arr := sym.Array
		if arr == nil || !arr.Dynamic || sym.Member != nil && sym.Member.Parent != nil || sym.Home() != sema.FrameHome {
			continue
		}

		l.dynamicEntry(sym)
	}
}

// dynamicEntry makes one array's descriptor and storage.
func (l *lowerer) dynamicEntry(sym *sema.Symbol) {
	info := l.starInfo(sym)
	arr := sym.Array
	n := len(arr.Bounds)
	size := int64(sym.Type.Size())

	// The descriptor starts as a prototype of the element's type, its
	// bounds and sizes 0, filled in below.
	d := l.elementDescriptor(sym.Type)
	d.Class, d.Bounds = ClassA, make([]sema.Bound, n)
	l.add(&Move{To: Text{At: l.at(info.own), Length: d.Size()}, From: Text{At: Mem{Datum: l.descriptor(d)}, Length: d.Size()}})

	field := func(offset int) Mem { return l.descField(info, offset) }
	long := func(m Mem) Value { return &Load{From: m, W: Long} }
	lower := func(k int) Mem { return field(dscM1 + 4*n + 8*k) }
	upper := func(k int) Mem { return field(dscM1 + 4*n + 8*k + 4) }
	extent := func(k int) Mem { return field(dscM1 + 4*k) }

	// Each dimension's bounds, then its extent, the multiplier: upper -
	// lower + 1, but not below 0.
	for k := range n {
		l.add(&Assign{To: lower(k), Value: l.long(arr.Lower[k])})
		l.add(&Assign{To: upper(k), Value: l.long(arr.Upper[k])})
		l.add(&Assign{To: extent(k), Value: &Op{Kind: Add, Left: &Op{Kind: Sub, Left: long(upper(k)), Right: long(lower(k))},
			Right: &Const{Value: 1, W: Long}}})
		l.add(&When{
			If:   &Cmp{Rel: Lt, Left: long(extent(k)), Right: &Const{Value: 0, W: Long}},
			Then: []Stmt{&Assign{To: extent(k), Value: &Const{Value: 0, W: Long}}},
		})
	}

	// The strides, in elements, by rows (10.1.5): the last dimension's 1,
	// each one to its left the stride to its right times that dimension's
	// extent; and the count, the first stride times the first extent.
	stride := func(k int) Value { return long(Mem{Slot: info.strides[k]}) }

	l.add(&Assign{To: Mem{Slot: info.strides[n-1]}, Value: &Const{Value: 1, W: Long}})

	for k := n - 2; k >= 0; k-- {
		l.add(&Assign{To: Mem{Slot: info.strides[k]}, Value: &Op{Kind: Mul, Left: stride(k + 1), Right: long(extent(k + 1))}})
	}

	l.add(&Assign{To: Mem{Slot: info.count}, Value: &Op{Kind: Mul, Left: stride(0), Right: long(extent(0))}})

	// DSC$L_ARSIZE, that many bytes made on the stack for the block's
	// life, and the first element's address, in the variable's slot and
	// in DSC$A_POINTER.
	l.add(&Assign{To: field(dscArsize), Value: &Op{Kind: Mul, Left: long(Mem{Slot: info.count}), Right: &Const{Value: size, W: Long}}})

	slot := l.vars[sym]
	l.add(&StackAlloc{Size: long(field(dscArsize)), To: Mem{Slot: slot}})
	l.add(&Assign{To: field(dscPointer), Value: long(Mem{Slot: slot})})

	// A0, where element (0, ..., 0) would be: the first element's address
	// less each lower bound times its stride, in bytes.
	var origin Value

	for k := range n {
		term := &Op{Kind: Mul, Left: long(lower(k)), Right: stride(k)}
		if origin == nil {
			origin = term
		} else {
			origin = &Op{Kind: Add, Left: origin, Right: term}
		}
	}

	a0 := &Op{Kind: Sub, Left: long(Mem{Slot: slot}), Right: &Op{Kind: Mul, Left: origin, Right: &Const{Value: size, W: Long}}}
	l.add(&Assign{To: field(dscA0), Value: a0})
	l.add(&Assign{To: Mem{Slot: info.a0}, Value: long(field(dscA0))})
}

// dynamicElem is an element's place in an array whose bounds are computed,
// or in a member of an array of structures whose are: A0 indexed by the
// computed dimensions' subscripts times their strides (in the major's
// elements), then, for a member, its offset in the structure and its own
// dimensions' share, which are constants.
func (l *lowerer) dynamicElem(e *sema.Elem) Mem {
	sym, arr := e.Sym, e.Sym.Array
	major := sym

	if sym.Member != nil {
		major = sym.Member.Major
	}

	info := l.starInfo(major)
	n := len(major.Array.Bounds)
	unit := int64(major.Type.Size())

	var index Value

	for k := range arr.Computed {
		v := l.long(e.Subscripts[k])

		if l.checking() {
			v = l.checkedLong(v, "a subscript")
			l.checkRange(v, &Load{From: l.descField(info, dscM1+4*n+8*k), W: Long},
				&Load{From: l.descField(info, dscM1+4*n+8*k+4), W: Long}, subrangeCode(k))
		}

		term := Value(&Op{Kind: Mul, Left: v, Right: &Load{From: l.at(info.strides[k]), W: Long}})
		if index == nil {
			index = term
		} else {
			index = &Op{Kind: Add, Left: index, Right: term}
		}
	}

	m := l.at(info.a0)
	m.Deferred = true

	offset, _ := memberPlace(sym)
	if sym == major {
		m.Index, m.Scale = index, int(unit)

		return m
	}

	// A member: its offset, and its own dimensions' constant strides (in
	// bytes) and origin; the index counts bytes.
	offset += int(arr.Origin)
	index = &Op{Kind: Mul, Left: index, Right: &Const{Value: unit, W: Long}}

	for k := arr.Computed; k < len(arr.Bounds); k++ {
		sub := e.Subscripts[k]
		stride := arr.Strides[k]

		if c, ok := sub.(*sema.Const); ok {
			offset += int(constValue(c) * stride)

			continue
		}

		v := l.checkedSubscript(l.long(sub), k, arr.Bounds[k].Lower, arr.Bounds[k].Upper)
		index = &Op{Kind: Add, Left: index, Right: &Op{Kind: Mul, Left: v, Right: &Const{Value: stride, W: Long}}}
	}

	m.Offset += offset
	m.Index, m.Scale = index, 1

	return m
}

// elementCount is how many elements a whole array has: a constant, or an
// array whose bounds are computed, the count its block's entry found.
func (l *lowerer) elementCount(sym *sema.Symbol) Value {
	if sym.Array.Dynamic {
		return &Load{From: l.at(l.starInfo(sym).count), W: Long}
	}

	return &Const{Value: sym.Array.Count, W: Long}
}
