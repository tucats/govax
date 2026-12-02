package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// Arrays with * bounds (docs/planning/PHASE-130 - PLI and VMS.md, A.11).
//
// A parameter declared X(*), X(*,*), ... takes its argument's bounds,
// which the argument brings in a class A descriptor (the VAX calling
// standard's array descriptor), whoever made it: a PL/I caller, FORTRAN's
// %DESCR, or MACRO by hand. Its fields, by offset:
//
//	 0  DSC$W_LENGTH   an element's bytes
//	 2  DSC$B_DTYPE    the elements' type
//	 3  DSC$B_CLASS    4, DSC$K_CLASS_A
//	 4  DSC$A_POINTER  the first element's address
//	 8  DSC$B_SCALE, DSC$B_DIGITS
//	10  DSC$B_AFLAGS   bit 5 FL_COLUMN (column-major, FORTRAN's order),
//	                   bit 6 FL_COEFF, bit 7 FL_BOUNDS
//	11  DSC$B_DIMCT    the dimensions, n
//	12  DSC$L_ARSIZE   the array's bytes
//	16  DSC$A_A0       the address of element (0, ..., 0), wherever that is
//	20  DSC$L_M1 ...   each dimension's extent (the multipliers)
//	20+4n              the bounds: L1, U1, L2, U2, ...
//
// The parameter's slot holds the first element's address, as any
// parameter's holds its argument's, so the whole array by reference (to
// an ANY parameter, FORTRAN's SUM in the User's Guide's 14.3.3) is that
// address. At entry the procedure keeps the descriptor's address, A0, and
// each dimension's stride, counted in elements: the last dimension's 1
// and each one to its left the stride to its right times that dimension's
// extent, or, when FL_COLUMN is set, the first dimension's 1 and each to
// its right the one before times its extent. Element (i1, ..., in) is
// then A0 plus i1·s1 + ... + in·sn elements, @A0(FP)[index]. DIMENSION is
// a dimension's multiplier, LBOUND and HBOUND its bounds, read from the
// descriptor where they are used.
//
// So the descriptor must have its coefficients and bounds (FL_COEFF and
// FL_BOUNDS, as PL/I's and FORTRAN's do).

// Class A descriptor offsets and flags.
const (
	dscPointer    = 4
	dscAflags     = 10
	dscArsize     = 12
	dscA0         = 16
	dscM1         = 20
	flagColumn    = 0x20
	flagCoeff     = 0x40
	flagBounds    = 0x80
	ClassA  Class = 4 // an array: DSC$K_CLASS_A
)

// starSlots are a parameter with * bounds' slots besides its own (which
// holds the first element's address): its descriptor's address, A0, and
// each dimension's stride in elements. An array whose bounds are computed
// at its block's entry (lowerdynamic.go) has its descriptor itself, own,
// in place of desc, and its count of elements.
type starSlots struct {
	desc, a0   *Slot
	own, count *Slot
	strides    []*Slot
}

// starInfo is a parameter with * bounds' slots, or an array's whose bounds
// are computed, made the first time (a parameter of several entry points
// has one set).
func (l *lowerer) starInfo(sym *sema.Symbol) *starSlots {
	if info := l.ctx.stars[sym]; info != nil {
		return info
	}

	info := &starSlots{}

	if sym.Array.Dynamic {
		size := dscM1 + 12*len(sym.Array.Bounds)
		info.own = l.hold(Control, size, "the class A descriptor of "+sym.Name)
		info.count = l.hold(Control, 4, "the count of "+sym.Name+"'s elements")

		if slot := l.vars[sym]; slot != nil {
			slot.Described = info.own
		} else {
			// A DEFINED array's or a sized member's: the name has no
			// slot of its own to mark.
			l.debugSlots(sym).Descriptor = info.own
		}
	} else {
		info.desc = l.hold(Control, 4, "the descriptor's address of "+sym.Name)
	}

	info.a0 = l.hold(Control, 4, "the address of element (0, ...) of "+sym.Name)

	for range sym.Array.Bounds {
		info.strides = append(info.strides, l.hold(Control, 4, "a stride of "+sym.Name+", in elements"))
	}

	if l.ctx.stars == nil {
		l.ctx.stars = map[*sema.Symbol]*starSlots{}
	}

	l.ctx.stars[sym] = info

	return info
}

// debugSlots is the symbol's entry in the program's Debug map, made the
// first time.
func (l *lowerer) debugSlots(sym *sema.Symbol) *DebugSlots {
	prog := l.ctx.prog
	if prog.Debug == nil {
		prog.Debug = map[*sema.Symbol]*DebugSlots{}
	}

	d := prog.Debug[sym]
	if d == nil {
		d = &DebugSlots{}
		prog.Debug[sym] = d
	}

	return d
}

// descField is a field of an array's class A descriptor, offset bytes
// in: its argument's, through the address its slot holds, for a parameter
// with * bounds; its own, in its block's frame, for an array whose bounds
// are computed.
func (l *lowerer) descField(info *starSlots, offset int) Mem {
	if info.own != nil {
		m := l.at(info.own)
		m.Offset += offset

		return m
	}

	m := l.at(info.desc)
	m.Deferred, m.Offset = true, offset

	return m
}

// at is a slot's place from this routine: its own, or an outer block's
// through the static link.
func (l *lowerer) at(slot *Slot) Mem {
	m := Mem{Slot: slot}
	if slot.Routine != l.r {
		m.Frame = l.frameOf(slot.Routine)
	}

	return m
}

// starEntry is a parameter with * bounds' entry code: arg its argument,
// the descriptor's address, slot its own slot.
func (l *lowerer) starEntry(sym *sema.Symbol, slot *Slot, arg Value) {
	info := l.starInfo(sym)
	l.add(&Assign{To: Mem{Slot: info.desc}, Value: arg})

	desc := func(offset int) Mem {
		return Mem{Slot: info.desc, Deferred: true, Offset: offset}
	}

	l.add(&Assign{To: Mem{Slot: slot}, Value: &Load{From: desc(dscPointer), W: Long}})
	l.add(&Assign{To: Mem{Slot: info.a0}, Value: &Load{From: desc(dscA0), W: Long}})

	n := len(info.strides)
	one := &Const{Value: 1, W: Long}
	extent := func(k int) Value { return &Load{From: desc(dscM1 + 4*k), W: Long} }
	stride := func(k int) Value { return &Load{From: Mem{Slot: info.strides[k]}, W: Long} }

	if n == 1 {
		l.add(&Assign{To: Mem{Slot: info.strides[0]}, Value: one})

		return
	}

	var row, column []Stmt

	row = append(row, &Assign{To: Mem{Slot: info.strides[n-1]}, Value: one})
	for k := n - 2; k >= 0; k-- {
		row = append(row, &Assign{To: Mem{Slot: info.strides[k]}, Value: &Op{Kind: Mul, Left: stride(k + 1), Right: extent(k + 1)}})
	}

	column = append(column, &Assign{To: Mem{Slot: info.strides[0]}, Value: one})
	for k := 1; k < n; k++ {
		column = append(column, &Assign{To: Mem{Slot: info.strides[k]}, Value: &Op{Kind: Mul, Left: stride(k - 1), Right: extent(k - 1)}})
	}

	flags := &Convert{To: Long, From: &Load{From: desc(dscAflags), W: Byte}}
	l.add(&When{
		If:   &Cmp{Rel: Ne, Left: &Op{Kind: BitAnd, Left: flags, Right: &Const{Value: flagColumn, W: Long}}, Right: &Const{Value: 0, W: Long}},
		Then: column,
		Else: row,
	})
}

// starElem is an element's place in an array with * bounds: A0 indexed by
// the subscripts times the strides, in elements.
func (l *lowerer) starElem(e *sema.Elem) Mem {
	info := l.arrayInfo(e.Sym)

	var index Value

	for k, sub := range e.Subscripts {
		v := l.long(sub)

		if l.checking() {
			// The bounds are the argument's, in its descriptor after the
			// multipliers (starBound).
			n := len(e.Sym.Array.Bounds)
			lower, upper := l.descField(info, dscM1+4*n+8*k), l.descField(info, dscM1+4*n+8*k+4)

			v = l.checkedLong(v, "a subscript")
			l.checkRange(v, &Load{From: lower, W: Long}, &Load{From: upper, W: Long}, subrangeCode(k))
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

	if starString(e.Sym) {
		return l.stringElement(e.Sym, m, index)
	}

	m.Index, m.Scale = index, e.Sym.Type.Size()

	return m
}

// starBound is DIMENSION, HBOUND, or LBOUND of an array with * bounds, or
// of one whose bounds are computed: the dimension's multiplier, or a bound
// from the descriptor's bounds after the multipliers. A member of an array
// of structures whose bounds are computed has its owner's descriptor: its
// major structure's, or a sized member array's (lowersized.go).
func (l *lowerer) starBound(e *sema.BuiltinCall) Value {
	sym := e.Args[0].(*sema.Ref).Sym
	if sym.Array.AtReference {
		return l.basedBound(e)
	}

	if sym.Array.Owner != nil {
		sym = sym.Array.Owner
	}

	info := l.arrayInfo(sym)
	n := len(sym.Array.Bounds)
	k := int(constValue(e.Args[1].(*sema.Const))) - 1

	offset := dscM1 + 4*k

	switch e.Fn {
	case sema.FnLbound:
		offset = dscM1 + 4*n + 8*k
	case sema.FnHbound:
		offset = dscM1 + 4*n + 8*k + 4
	}

	return &Load{From: l.descField(info, offset), W: Long}
}

// arrayDescArg is an array's argument to a parameter with * bounds: the
// address of a class A descriptor of it, made from a prototype with its
// element's size and type and its bounds (sema allows only constant ones
// here), its pointer and A0 set now; or a parameter with * bounds' own
// descriptor, passed on.
func (l *lowerer) arrayDescArg(v sema.Expr) Value {
	sym := v.(*sema.Ref).Sym
	if sym.Array.Star {
		return &Load{From: l.at(l.starInfo(sym).desc), W: Long}
	}

	if sym.Array.Dynamic && sym.Array.AtReference {
		return l.basedDescArg(v.(*sema.Ref))
	}

	if sym.Array.Dynamic && sym.Home() == sema.DefinedHome {
		// Its base's address now, in the descriptor its block made.
		info := l.starInfo(sym)
		pointer := l.descField(info, dscPointer)
		l.add(&Assign{To: pointer, Value: &Addr{Of: l.definedMem(sym)}})
		l.add(&Assign{To: l.descField(info, dscA0), Value: &Op{Kind: Add, Left: &Load{From: pointer, W: Long},
			Right: &Load{From: l.at(info.a0), W: Long}}})

		return &Addr{Of: l.at(info.own)}
	}

	if sym.Array.Dynamic && sym.Home() == sema.ControlledHome {
		// The newest generation's own descriptor.
		return &Load{From: l.at(l.controlledInfo(sym).desc), W: Long}
	}

	if sym.Array.Dynamic {
		return &Addr{Of: l.at(l.starInfo(sym).own)}
	}

	t := sym.Type
	d := l.elementDescriptor(t)
	d.Class, d.Bounds = ClassA, sym.Array.Bounds
	d.ArraySize = int(sym.Array.Count) * t.Size()

	proto := l.descriptor(d)
	slot := l.temporary(DescriptorSlot, d.Size(), "a class A descriptor")

	var place Mem
	if sym.Array.Bits {
		place = l.alignedCopy(v.(*sema.Ref))
	} else {
		place = l.placeOf(v)
	}

	// A0 is the address element (0, ...) would have, which may be outside
	// the array: its first element's plus the virtual origin.
	pointer := Mem{Slot: slot, Offset: dscPointer}

	l.add(&Move{To: Text{At: Mem{Slot: slot}, Length: d.Size()}, From: Text{At: Mem{Datum: proto}, Length: d.Size()}})
	l.add(&Assign{To: pointer, Value: &Addr{Of: place}})
	l.add(&Assign{To: Mem{Slot: slot, Offset: dscA0}, Value: &Op{Kind: Add, Left: &Load{From: pointer, W: Long}, Right: &Const{Value: sym.Array.Origin, W: Long}}})

	return &Addr{Of: Mem{Slot: slot}}
}

// basedDescArg is a class A descriptor of a BASED array whose bounds are
// computed, made now: its bounds evaluated through the reference's
// locator (basedShapeOf), its extents, size, first element's address, and
// A0, in row-major order.
func (l *lowerer) basedDescArg(r *sema.Ref) Value {
	sym := r.Sym
	n := len(sym.Array.Bounds)
	size := int64(sym.Type.Size())
	shape := l.basedShapeOf(sym.Array.Owner, r.Locator)

	d := l.elementDescriptor(sym.Type)
	d.Class, d.Bounds = ClassA, make([]sema.Bound, n)
	slot := l.temporary(DescriptorSlot, d.Size(), "a based array's class A descriptor")
	field := func(offset int) Mem { return Mem{Slot: slot, Offset: offset} }

	l.add(&Move{To: Text{At: field(0), Length: d.Size()}, From: Text{At: Mem{Datum: l.descriptor(d)}, Length: d.Size()}})

	count := shape.extent[0]
	origin := Value(&Op{Kind: Mul, Left: shape.lower[0], Right: shape.stride[0]})

	for k := range n {
		l.add(&Assign{To: field(dscM1 + 4*k), Value: shape.extent[k]})
		l.add(&Assign{To: field(dscM1 + 4*n + 8*k), Value: shape.lower[k]})
		l.add(&Assign{To: field(dscM1 + 4*n + 8*k + 4), Value: shape.upper[k]})

		if k > 0 {
			count = &Op{Kind: Mul, Left: count, Right: shape.extent[k]}
			origin = &Op{Kind: Add, Left: origin, Right: &Op{Kind: Mul, Left: shape.lower[k], Right: shape.stride[k]}}
		}
	}

	pointer := field(dscPointer)
	l.add(&Assign{To: field(dscArsize), Value: &Op{Kind: Mul, Left: count, Right: &Const{Value: size, W: Long}}})
	l.add(&Assign{To: pointer, Value: &Addr{Of: l.placeOf(r)}})
	l.add(&Assign{To: field(dscA0), Value: &Op{Kind: Sub, Left: &Load{From: pointer, W: Long},
		Right: &Op{Kind: Mul, Left: origin, Right: &Const{Value: size, W: Long}}}})

	return &Addr{Of: field(0)}
}

// alignedCopy is a packed array of bit strings copied to a temporary of
// aligned ones, each element in bytes of its own, for a class A
// descriptor: a dummy argument, whose changes the caller never sees
// (13.1.8.2).
func (l *lowerer) alignedCopy(r *sema.Ref) Mem {
	sym := r.Sym
	size := sym.Type.Size()
	copied := Mem{Slot: l.temporary(Temporary, max(int(sym.Array.Count)*size, 1), "an aligned copy of "+sym.Name)}
	base := l.placeOf(r)

	l.eachElement(&Const{Value: sym.Array.Count, W: Long}, "each element of "+sym.QualifiedName(), func(index Value) {
		to := copied
		to.Index, to.Scale = index, size
		l.moveBits(bitStr{At: to, Length: sym.Type.Length}, bitStr{At: l.nthElement(sym, base, index), Length: sym.Type.Length})
	})

	return copied
}

// elementDescriptor is the descriptor of one element of type t: its
// length in bytes (a packed decimal's in digits, the standard's rule for
// DTYPE_P) and its type.
func (l *lowerer) elementDescriptor(t sema.Type) Descriptor {
	switch t.Kind {
	case sema.FixedDecimal:
		return decimalItem(t)
	case sema.FloatBinary, sema.FloatDecimal:
		return floatItem(t)
	case sema.FixedBinary:
		return binaryItem(t, WidthOf(t))
	case sema.Character:
		if t.Varying {
			return Descriptor{Dtype: DtypeVT, Length: t.Size()}
		}

		return Descriptor{Dtype: DtypeT, Length: t.Length}
	case sema.Bit:
		return Descriptor{Dtype: DtypeVU, Length: t.Size()}
	case sema.Picture:
		return Descriptor{Dtype: DtypeNU, Length: t.Length}
	}

	return Descriptor{Dtype: DtypeZ, Length: t.Size()}
}
