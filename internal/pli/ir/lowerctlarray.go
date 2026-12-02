package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// CONTROLLED arrays whose bounds are computed (PHASE-135's subtask 5,
// A.1.5).
//
// DECLARE A(N) FLOAT CONTROLLED has its bounds evaluated at each ALLOCATE
// (10.1.1), and each generation keeps its own: two generations made with
// different N are two arrays of different sizes, and the newest is the
// one A names. So a generation of such an array carries the class A
// descriptor an AUTOMATIC one keeps in its frame (lowerdynamic.go), right
// after the generation's header, and its elements after that:
//
//	+0	the generation's header (lower.go's genPrevious and the rest)
//	+16	the class A descriptor: its bounds, extents, size, pointer, A0
//	+16+d	the elements, in row-major order
//
// where d is the descriptor's size, 20 bytes and 12 a dimension. A
// reference to the array, an element or the whole, loads the newest
// generation's descriptor's address into a temporary and works from it
// as a parameter with * bounds works from its argument's (lowerstar.go):
// A0, and each dimension's stride in elements, by rows, found from the
// extents then and there. The temporaries are this routine's, so any
// block that can name the array can reach it, nested or not.

// descBytes is the size of the class A descriptor of an array of n
// dimensions: the fixed fields, a multiplier, and two bounds each.
func descBytes(n int) int {
	return dscM1 + 12*n
}

// arrayInfo is the slots an array whose bounds are known only when the
// program runs is reached through: for a CONTROLLED one, its newest
// generation's, loaded now (controlledInfo); for any other, its own
// (starInfo).
func (l *lowerer) arrayInfo(sym *sema.Symbol) *starSlots {
	if sym.Home() == sema.ControlledHome {
		return l.controlledInfo(sym)
	}

	return l.starInfo(sym)
}

// controlledArray reports whether a symbol is a CONTROLLED array whose
// bounds are computed, or a member of one.
func controlledArray(sym *sema.Symbol) bool {
	major := sym
	if sym.Member != nil {
		major = sym.Member.Major
	}

	return major.Home() == sema.ControlledHome && major.Array != nil && major.Array.Dynamic
}

// controlledInfo loads a CONTROLLED array's newest generation's
// descriptor into temporaries: its address (desc), A0, the strides in
// elements by rows (the last 1, each to its left the one to its right
// times that dimension's extent), and the count of elements. With no
// generation it is the ERROR condition, as any reference to the array is.
func (l *lowerer) controlledInfo(sym *sema.Symbol) *starSlots {
	n := len(sym.Array.Bounds)
	t := l.checkedNewest(sym)

	info := &starSlots{
		desc:  l.temporary(Temporary, 4, "the descriptor's address of "+sym.Name),
		a0:    l.temporary(Temporary, 4, "the address of element (0, ...) of "+sym.Name),
		count: l.temporary(Temporary, 4, "the count of "+sym.Name+"'s elements"),
	}

	l.add(&Assign{To: Mem{Slot: info.desc}, Value: &Op{Kind: Add, Left: &Load{From: t, W: Long}, Right: &Const{Value: genHeader, W: Long}}})
	l.add(&Assign{To: Mem{Slot: info.a0}, Value: &Load{From: l.descField(info, dscA0), W: Long}})

	extent := func(k int) Value { return &Load{From: l.descField(info, dscM1+4*k), W: Long} }

	for range n {
		info.strides = append(info.strides, l.temporary(Temporary, 4, "a stride of "+sym.Name+", in elements"))
	}

	stride := func(k int) Value { return &Load{From: Mem{Slot: info.strides[k]}, W: Long} }

	l.add(&Assign{To: Mem{Slot: info.strides[n-1]}, Value: &Const{Value: 1, W: Long}})

	for k := n - 2; k >= 0; k-- {
		l.add(&Assign{To: Mem{Slot: info.strides[k]}, Value: &Op{Kind: Mul, Left: stride(k + 1), Right: extent(k + 1)}})
	}

	l.add(&Assign{To: Mem{Slot: info.count}, Value: &Op{Kind: Mul, Left: stride(0), Right: extent(0)}})

	return info
}

// allocateArrayGeneration lowers ALLOCATE of a CONTROLLED array whose
// bounds are computed: its descriptor filled in from the bounds evaluated
// now, in a temporary; a generation of the header, the descriptor, and
// DSC$L_ARSIZE bytes of elements pushed; the descriptor copied into it,
// its pointer and A0 the elements'.
func (l *lowerer) allocateArrayGeneration(sym *sema.Symbol) {
	n := len(sym.Array.Bounds)
	d := descBytes(n)

	info := &starSlots{
		own:   l.temporary(DescriptorSlot, d, "the class A descriptor of "+sym.Name),
		count: l.temporary(Temporary, 4, "the count of "+sym.Name+"'s elements"),
	}

	for range n {
		info.strides = append(info.strides, l.temporary(Temporary, 4, "a stride of "+sym.Name+", in elements"))
	}

	origin := l.fillDescriptor(sym, info)
	own := func(offset int) Mem { return Mem{Slot: info.own, Offset: offset} }

	size := Mem{Slot: l.temporary(Temporary, 4, "the generation's length")}
	l.add(&Assign{To: size, Value: &Op{Kind: Add, Left: &Load{From: own(dscArsize), W: Long}, Right: &Const{Value: int64(d), W: Long}}})

	block := l.pushGeneration(sym, size)
	in := func(offset int) Mem { return Mem{Slot: block.Slot, Deferred: true, Offset: genHeader + offset} }

	l.add(&Assign{To: own(dscPointer), Value: &Addr{Of: in(d)}})
	l.add(&Assign{To: own(dscA0), Value: &Op{Kind: Sub, Left: &Load{From: own(dscPointer), W: Long}, Right: origin}})
	l.add(&Move{To: Text{At: in(0), Length: d}, From: Text{At: own(0), Length: d}})
}
