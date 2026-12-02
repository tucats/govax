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
		if arr == nil || !arr.Dynamic || sym.Member != nil && sym.Member.Parent != nil ||
			sym.Home() != sema.FrameHome && sym.Home() != sema.DefinedHome {
			continue
		}

		l.dynamicEntry(sym)
	}
}

// dynamicEntry makes one array's descriptor and storage.
func (l *lowerer) dynamicEntry(sym *sema.Symbol) {
	info := l.starInfo(sym)
	origin := l.fillDescriptor(sym, info)
	field := func(offset int) Mem { return l.descField(info, offset) }
	long := func(m Mem) Value { return &Load{From: m, W: Long} }

	if sym.Home() == sema.DefinedHome {
		// A DEFINED array's storage is its base's, found at each
		// reference (9.7): the A0 slot keeps A0's distance from the
		// first element, and the descriptor's pointer and A0 are set
		// when it is passed (definedA0).
		l.add(&Assign{To: Mem{Slot: info.a0}, Value: &Op{Kind: Sub, Left: &Const{Value: 0, W: Long}, Right: origin}})

		return
	}

	// That many bytes made on the stack for the block's life, and the
	// first element's address, in the variable's slot and in
	// DSC$A_POINTER; A0.
	slot := l.vars[sym]
	l.add(&StackAlloc{Size: long(field(dscArsize)), To: Mem{Slot: slot}})
	l.add(&Assign{To: field(dscPointer), Value: long(Mem{Slot: slot})})
	l.add(&Assign{To: field(dscA0), Value: &Op{Kind: Sub, Left: long(Mem{Slot: slot}), Right: origin}})
	l.add(&Assign{To: Mem{Slot: info.a0}, Value: long(field(dscA0))})
}

// fillDescriptor fills in the class A descriptor info.own of an array
// whose bounds are computed, from its bound expressions evaluated now:
// its element's type and size, each dimension's bounds and extent, the
// strides in elements (info.strides), the count (info.count), and
// DSC$L_ARSIZE. Its pointer and A0 are its storage's, the caller's to
// set: it returns the origin, how many bytes A0 is short of the first
// element.
func (l *lowerer) fillDescriptor(sym *sema.Symbol, info *starSlots) Value {
	arr := sym.Array
	lowers, uppers := make([]Value, len(arr.Bounds)), make([]Value, len(arr.Bounds))

	for k := range arr.Bounds {
		lowers[k], uppers[k] = l.long(arr.Lower[k]), l.long(arr.Upper[k])
	}

	return l.fillDescriptorFrom(sym, info, lowers, uppers)
}

// fillDescriptorFrom is fillDescriptor with the bounds given, each a
// longword value: its bound expressions', or, for a structure parameter's
// member with * bounds, its argument's (lowersized.go).
func (l *lowerer) fillDescriptorFrom(sym *sema.Symbol, info *starSlots, lowers, uppers []Value) Value {
	arr := sym.Array
	n := len(arr.Bounds)

	// The descriptor starts as a prototype of the element's type, its
	// bounds and sizes 0, filled in below.
	d := l.elementDescriptor(sym.Type)
	d.Class, d.Bounds = ClassA, make([]sema.Bound, n)
	l.add(&Move{To: Text{At: l.at(info.own), Length: d.Size()}, From: Text{At: Mem{Datum: l.descriptor(d)}, Length: d.Size()}})

	field := func(offset int) Mem { return l.descField(info, offset) }
	long := func(m Mem) Value { return &Load{From: m, W: Long} }

	// An element's size: its type's, or, for strings of a computed length,
	// that length, computed now (a negative one made 0) into DSC$W_LENGTH.
	var size Value = &Const{Value: int64(sym.Type.Size()), W: Long}

	if starString(sym) {
		length := Mem{Slot: l.temporary(Temporary, 4, "the elements' length")}
		l.add(&Assign{To: length, Value: l.long(sym.Extent)})
		l.add(&When{
			If:   &Cmp{Rel: Lt, Left: long(length), Right: &Const{Value: 0, W: Long}},
			Then: []Stmt{&Assign{To: length, Value: &Const{Value: 0, W: Long}}},
		})
		l.add(&Assign{To: field(0), Value: &Convert{To: Word, From: long(length)}})

		size = l.elementLength(sym)
	}
	lower := func(k int) Mem { return field(dscM1 + 4*n + 8*k) }
	upper := func(k int) Mem { return field(dscM1 + 4*n + 8*k + 4) }
	extent := func(k int) Mem { return field(dscM1 + 4*k) }

	// Each dimension's bounds, then its extent, the multiplier: upper -
	// lower + 1, but not below 0.
	for k := range n {
		l.add(&Assign{To: lower(k), Value: lowers[k]})
		l.add(&Assign{To: upper(k), Value: uppers[k]})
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

	// DSC$L_ARSIZE.
	l.add(&Assign{To: field(dscArsize), Value: &Op{Kind: Mul, Left: long(Mem{Slot: info.count}), Right: size}})

	// The origin: each lower bound times its stride, in bytes, which A0,
	// where element (0, ..., 0) would be, is short of the first element.
	var origin Value

	for k := range n {
		term := &Op{Kind: Mul, Left: long(lower(k)), Right: stride(k)}
		if origin == nil {
			origin = term
		} else {
			origin = &Op{Kind: Add, Left: origin, Right: term}
		}
	}

	return &Op{Kind: Mul, Left: origin, Right: size}
}

// definedA0 is a DEFINED array's A0 now: its base's address, as the
// reference finds it, plus A0's distance from the first element, which
// its block's entry kept; held in a temporary, whose place, deferred, is
// element (0, ..., 0)'s.
func (l *lowerer) definedA0(major *sema.Symbol) Mem {
	info := l.starInfo(major)
	held := l.temporary(Temporary, 4, "the address of element (0, ...) of "+major.Name)
	l.add(&Assign{To: Mem{Slot: held}, Value: &Op{Kind: Add, Left: &Addr{Of: l.definedMem(major)},
		Right: &Load{From: l.at(info.a0), W: Long}}})

	return Mem{Slot: held, Deferred: true}
}

// dynamicElem is an element's place in an array whose bounds are computed,
// or in a member of an array of structures whose are, or whose are a
// parameter's * bounds (its descriptor the argument's): A0 indexed by the
// computed dimensions' subscripts times their strides (in the major's
// elements), then, for a member, its offset in the structure and its own
// dimensions' share, which are constants.
func (l *lowerer) dynamicElem(e *sema.Elem) Mem {
	sym, arr := e.Sym, e.Sym.Array

	// The owner of the computed dimensions: the array, or the array of
	// structures (a major structure, or a sized member, lowersized.go)
	// the name is in.
	major := arr.Owner

	info := l.arrayInfo(major)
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

	if major.Home() == sema.DefinedHome {
		m = l.definedA0(major)
	}

	if starString(sym) {
		return l.stringElement(sym, m, index)
	}

	offset, _ := memberPlace(sym)
	if base, _ := memberPlace(major); major != sym {
		// A0 is the owner's: the name's place in its element.
		offset -= base
	}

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

// elementCount is how many elements a whole array has: a constant; for an
// array whose bounds are computed at its block's entry, the count that
// entry found; for a BASED one, its bounds' count now, through the
// reference's locator; for a parameter with * bounds, its descriptor's
// extents multiplied.
func (l *lowerer) elementCount(r *sema.Ref) Value {
	switch arr := r.Sym.Array; {
	case arr.Dynamic && arr.AtReference:
		return l.basedShapeOf(arr.Owner, r.Locator).count()
	case arr.Dynamic:
		return &Load{From: l.at(l.arrayInfo(r.Sym).count), W: Long}
	case arr.Star:
		_, _, extent := l.arrayShape(r)
		count := extent[0]

		for _, e := range extent[1:] {
			count = &Op{Kind: Mul, Left: count, Right: e}
		}

		return count
	}

	return &Const{Value: r.Sym.Array.Count, W: Long}
}

// BASED arrays whose bounds are computed (sema's Array.AtReference): a
// based variable has no storage of its own, so nothing keeps its bounds.
// They are evaluated at ALLOCATE, to size the storage, and again at every
// reference, to find an element (9.5.3; a BASED CHARACTER(N)'s N is
// treated the same way): DECLARE X(N) FLOAT BASED(P) is N elements at
// whatever P points to, for the N of the moment. In a self-defining
// structure (10.2.2.2), a member array's REFER'd upper bound is its
// object's value, read through the same locator, so the structure says
// itself how many elements it has:
//
//	DECLARE 1 BLOCK BASED(P),
//	          2 COUNT FIXED BINARY(31),
//	          2 CELL(N REFER(COUNT)),
//	            3 RE FLOAT BINARY(53),
//	            3 IM FLOAT BINARY(53);
//
// ALLOCATE BLOCK takes 4 bytes plus N times 16, and stores N in COUNT;
// P->CELL(I).IM is then the I'th element's IM, 4 + (I - 1) * 16 + 8 bytes
// on from P. The array's owner (Array.Owner: the array, the major
// structure of an array of structures, or the REFER'd member) has the
// computed dimensions; its elements are in row-major order, one after
// another from the first.

// basedShape is a BASED array's computed dimensions at one reference:
// each one's lower bound, upper bound, and extent (not below 0), and its
// stride counted in the owner's elements, each a value held in a
// temporary.
type basedShape struct {
	lower, upper, extent, stride []Value
}

// basedShapeOf evaluates an owner's computed bounds now: its bound
// expressions, or its REFER'd objects through the locator.
func (l *lowerer) basedShapeOf(owner *sema.Symbol, locator sema.Expr) basedShape {
	arr := owner.Array
	n := len(arr.Lower)
	shape := basedShape{
		lower: make([]Value, n), upper: make([]Value, n),
		extent: make([]Value, n), stride: make([]Value, n),
	}

	hold := func(v Value, note string) Value {
		slot := l.temporary(Temporary, 4, note)
		l.add(&Assign{To: Mem{Slot: slot}, Value: v})

		return &Load{From: Mem{Slot: slot}, W: Long}
	}

	for k := range n {
		shape.lower[k] = hold(l.long(arr.Lower[k]), "a based array's lower bound")

		if arr.Objects != nil && arr.Objects[k] != nil {
			obj := arr.Objects[k]
			v := Value(&Load{From: l.symMem(obj, locator), W: WidthOf(obj.Type)})
			if WidthOf(obj.Type) != Long {
				v = &Convert{To: Long, From: v}
			}

			shape.upper[k] = hold(v, "a based array's REFER'd upper bound")
		} else {
			shape.upper[k] = hold(l.long(arr.Upper[k]), "a based array's upper bound")
		}

		slot := l.temporary(Temporary, 4, "a based array's extent")
		at := Mem{Slot: slot}
		l.add(&Assign{To: at, Value: &Op{Kind: Add, Left: &Op{Kind: Sub, Left: shape.upper[k], Right: shape.lower[k]},
			Right: &Const{Value: 1, W: Long}}})
		l.add(&When{
			If:   &Cmp{Rel: Lt, Left: &Load{From: at, W: Long}, Right: &Const{Value: 0, W: Long}},
			Then: []Stmt{&Assign{To: at, Value: &Const{Value: 0, W: Long}}},
		})
		shape.extent[k] = &Load{From: at, W: Long}
	}

	shape.stride[n-1] = &Const{Value: 1, W: Long}

	for k := n - 2; k >= 0; k-- {
		shape.stride[k] = hold(&Op{Kind: Mul, Left: shape.stride[k+1], Right: shape.extent[k+1]}, "a based array's stride")
	}

	return shape
}

// count is how many of the owner's elements the shape has.
func (s basedShape) count() Value {
	return &Op{Kind: Mul, Left: s.stride[0], Right: s.extent[0]}
}

// basedElem is an element's place in a BASED array whose bounds are
// computed, or in a name inside one: the name's place in the first
// element, through the locator, then each computed subscript less its
// lower bound times its stride, times the owner's element's size, and
// the name's own constant dimensions' share.
func (l *lowerer) basedElem(e *sema.Elem) Mem {
	sym, arr := e.Sym, e.Sym.Array
	owner := arr.Owner
	shape := l.basedShapeOf(owner, e.Locator)
	unit := int64(owner.Type.Size())

	var index Value

	add := func(term Value) {
		if index == nil {
			index = term
		} else {
			index = &Op{Kind: Add, Left: index, Right: term}
		}
	}

	for k := range arr.Computed {
		v := l.long(e.Subscripts[k])

		if l.checking() {
			v = l.checkedLong(v, "a subscript")
			l.checkRange(v, shape.lower[k], shape.upper[k], subrangeCode(k))
		}

		term := Value(&Op{Kind: Sub, Left: v, Right: shape.lower[k]})
		add(&Op{Kind: Mul, Left: &Op{Kind: Mul, Left: term, Right: shape.stride[k]}, Right: &Const{Value: unit, W: Long}})
	}

	for k := arr.Computed; k < len(arr.Bounds); k++ {
		v := l.checkedSubscript(l.long(e.Subscripts[k]), k, arr.Bounds[k].Lower, arr.Bounds[k].Upper)
		term := Value(&Op{Kind: Sub, Left: v, Right: &Const{Value: arr.Bounds[k].Lower, W: Long}})
		add(&Op{Kind: Mul, Left: term, Right: &Const{Value: arr.Strides[k], W: Long}})
	}

	return after(l.symMem(sym, e.Locator), index)
}

// basedBound is DIMENSION, HBOUND, or LBOUND of a BASED array whose
// bounds are computed, in one of its owner's computed dimensions: that
// dimension's extent or bound now.
func (l *lowerer) basedBound(e *sema.BuiltinCall) Value {
	r := e.Args[0].(*sema.Ref)
	shape := l.basedShapeOf(r.Sym.Array.Owner, r.Locator)
	k := int(constValue(e.Args[1].(*sema.Const))) - 1

	switch e.Fn {
	case sema.FnLbound:
		return shape.lower[k]
	case sema.FnHbound:
		return shape.upper[k]
	}

	return shape.extent[k]
}

// basedSize is how many bytes a BASED owner's elements take now: its
// count times its element's size.
func (l *lowerer) basedSize(owner *sema.Symbol, locator sema.Expr) Value {
	return &Op{Kind: Mul, Left: l.basedShapeOf(owner, locator).count(), Right: &Const{Value: int64(owner.Type.Size()), W: Long}}
}
