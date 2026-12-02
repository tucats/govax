package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// Structures whose members' sizes are found when the block starts
// (PHASE-135's A.1.3; sema's sized.go has the rules).
//
//	DECLARE 1 S,
//	          2 COUNT FIXED BINARY(31),
//	          2 X(N) FLOAT,
//	          2 NAME CHARACTER(L),
//	          2 TOTAL FLOAT;
//
// Sema lays S out as if X and NAME took no room: COUNT at 0, X at 4, NAME
// at 4, TOTAL at 4, and S's constant part 8 bytes. Each name knows the
// last sized member before it (After): X none, NAME X, TOTAL NAME. The
// block's entry code then does three things.
//
//  1. It finds each sized member's size, in the order declared: X's by
//     filling in its class A descriptor from its bounds (fillDescriptor,
//     as an AUTOMATIC array of computed bounds does), NAME's by computing
//     L. It keeps a running sum of them, X's size, then X's plus NAME's,
//     each in the member's "past" slot.
//  2. It makes S's storage on the stack, the constant part plus the sum,
//     and keeps its address in S's own slot, as an array of computed
//     bounds keeps its storage's. Each past slot then has S's address
//     added: X's past slot holds the address of S plus X's size, which is
//     where everything after X would be were X's size 0. That is the
//     point: NAME's place is 4 bytes past the address in X's past slot,
//     TOTAL's 4 bytes past NAME's, COUNT's 0 bytes past S's own slot's.
//  3. It finishes each sized member: X's descriptor gets the address of
//     X's first element and A0, and NAME's place slot NAME's address,
//     with its length after it, the form a CHARACTER(*) string's place
//     has, so every reader and writer of such strings works unchanged.
//
// A member's place is then a slot's address and a constant, @past(FP) +
// offset, as a member of a plain structure in the frame is @slot(FP) +
// offset when the structure's storage is elsewhere; an element of a
// constant-bounds member array after a sized one is that place indexed.
// X's elements go through its descriptor, as any array's of computed
// bounds do (dynamicElem).

// sizedSlots are a sized member's slots: past, the address just past its
// storage (once the entry code has run), and, for a string or area,
// place, its address and its length.
type sizedSlots struct {
	past, place *Slot
}

// sizedInfo is a sized member's slots, made the first time: by its
// block's entry code, which comes before any reference.
func (l *lowerer) sizedInfo(sym *sema.Symbol) *sizedSlots {
	if s := l.ctx.sized[sym]; s != nil {
		return s
	}

	s := &sizedSlots{past: l.hold(Control, 4, "the address past "+sym.QualifiedName())}
	if sym.Array == nil {
		s.place = l.hold(Control, 8, "the address and length of "+sym.QualifiedName())
	}

	if l.ctx.sized == nil {
		l.ctx.sized = map[*sema.Symbol]*sizedSlots{}
	}

	d := l.debugSlots(sym)
	d.Past, d.Place = s.past, s.place

	l.ctx.sized[sym] = s

	return s
}

// inSized reports whether a name is a member of a structure whose size is
// found when its block starts, so that its place is found from its After.
func inSized(sym *sema.Symbol) bool {
	return sym.Member != nil && sym.Member.Major != sym && sym.Member.Major.Member.Sized
}

// sizedStructures is a block's entry code for its AUTOMATIC structures
// whose sizes are found now: each sized member's length or bounds its
// expressions', computed now.
func (l *lowerer) sizedStructures(b *sema.Block) {
	for _, sym := range b.Symbols {
		if sym.Member == nil || !sym.Member.Sized || sym.Home() != sema.FrameHome || sym.Parameter {
			continue
		}

		l.sizedEntry(sym, true, func(v *sema.Symbol) (Value, []Value, []Value) {
			if v.Array == nil {
				return l.long(v.Extent), nil, nil
			}

			lowers, uppers := make([]Value, len(v.Array.Bounds)), make([]Value, len(v.Array.Bounds))
			for k := range lowers {
				lowers[k], uppers[k] = l.long(v.Array.Lower[k]), l.long(v.Array.Upper[k])
			}

			return nil, lowers, uppers
		})
	}
}

// sizedEntry lays out one structure: its sized members' sizes, from the
// lengths or bounds extents gives for each; its storage, made on the stack
// when alloc is set (else its slot holds its argument's address already);
// the addresses past each sized member; and each member's descriptor or
// place.
func (l *lowerer) sizedEntry(major *sema.Symbol, alloc bool, extents func(*sema.Symbol) (Value, []Value, []Value)) {
	members := major.SizedIn()
	long := func(m Mem) Value { return &Load{From: m, W: Long} }
	zero := &Const{Value: 0, W: Long}
	origins := map[*sema.Symbol]Value{}

	var sum Value = zero

	for _, v := range members {
		s := l.sizedInfo(v)
		length, lowers, uppers := extents(v)

		var size Value

		if v.Array != nil {
			info := l.starInfo(v)
			origins[v] = l.fillDescriptorFrom(v, info, lowers, uppers)
			size = long(l.descField(info, dscArsize))
		} else {
			// A string's or area's length, a negative one made 0.
			at := Mem{Slot: s.place, Offset: 4}
			l.add(&Assign{To: at, Value: length})
			l.add(&When{
				If:   &Cmp{Rel: Lt, Left: long(at), Right: zero},
				Then: []Stmt{&Assign{To: at, Value: zero}},
			})
			size = long(at)
		}

		l.add(&Assign{To: Mem{Slot: s.past}, Value: &Op{Kind: Add, Left: sum, Right: size}})
		sum = long(Mem{Slot: s.past})
	}

	base := Mem{Slot: l.vars[major]}

	if alloc {
		total := &Op{Kind: Add, Left: &Const{Value: int64(major.Type.Length), W: Long}, Right: sum}
		l.add(&StackAlloc{Size: total, To: base})
	}

	for _, v := range members {
		past := Mem{Slot: l.sizedInfo(v).past}
		l.add(&Assign{To: past, Value: &Op{Kind: Add, Left: long(past), Right: long(base)}})
	}

	for _, v := range members {
		at := &Addr{Of: l.sizedMem(v)}

		if v.Array != nil {
			info := l.starInfo(v)
			field := func(offset int) Mem { return l.descField(info, offset) }

			l.add(&Assign{To: field(dscPointer), Value: at})
			l.add(&Assign{To: field(dscA0), Value: &Op{Kind: Sub, Left: long(field(dscPointer)), Right: origins[v]}})
			l.add(&Assign{To: Mem{Slot: info.a0}, Value: long(field(dscA0))})

			continue
		}

		place := Mem{Slot: l.sizedInfo(v).place}
		l.add(&Assign{To: place, Value: at})

		if alloc && v.Type.Kind == sema.AreaValue {
			// An area made now has its first longword zero (9.5.1.2),
			// when it has one.
			l.add(&When{
				If:   &Cmp{Rel: Ge, Left: long(Mem{Slot: place.Slot, Offset: 4}), Right: &Const{Value: 4, W: Long}},
				Then: []Stmt{&Assign{To: Mem{Slot: place.Slot, Deferred: true}, Value: zero}},
			})
		}
	}
}

// sizedParameter is the entry code of a structure parameter with * extents
// or bounds in its members (sema's sized.go): arg is the address of its
// argument's dope vector, which holds the structure's address and then
// each sized member's length, or its bounds, in order.
func (l *lowerer) sizedParameter(major *sema.Symbol, slot *Slot, arg Value) {
	dope := l.hold(Control, 4, "the dope vector's address of "+major.Name)
	l.add(&Assign{To: Mem{Slot: dope}, Value: arg})

	field := func(offset int) Value {
		return &Load{From: Mem{Slot: dope, Deferred: true, Offset: offset}, W: Long}
	}

	l.add(&Assign{To: Mem{Slot: slot}, Value: field(0)})

	offset := 4

	l.sizedEntry(major, false, func(v *sema.Symbol) (Value, []Value, []Value) {
		if v.Array == nil {
			offset += 4

			return field(offset - 4), nil, nil
		}

		n := len(v.Array.Bounds)
		lowers, uppers := make([]Value, n), make([]Value, n)

		for k := range n {
			lowers[k], uppers[k] = field(offset+8*k), field(offset+8*k+4)
		}

		offset += 8 * n

		return nil, lowers, uppers
	})
}

// dopeArg is a structure's argument to a structure parameter with *
// extents or bounds in its members: the address of a dope vector made now,
// the structure's address, then, for each of the parameter's sized
// members, its counterpart's length or bounds in the argument.
func (l *lowerer) dopeArg(v sema.Expr, p *sema.Symbol) Value {
	vsym := v.(*sema.Ref).Sym
	members := p.SizedIn()

	size := 4
	for _, m := range members {
		if m.Array != nil {
			size += 8 * len(m.Array.Bounds)
		} else {
			size += 4
		}
	}

	slot := l.temporary(DescriptorSlot, size, "a structure's dope vector")
	l.add(&Assign{To: Mem{Slot: slot}, Value: &Addr{Of: l.placeOf(v)}})

	offset := 4

	for _, m := range members {
		c := sema.Counterpart(p, m, vsym)
		r := &sema.Ref{Sym: c, Locator: v.(*sema.Ref).Locator}

		if m.Array == nil {
			l.add(&Assign{To: Mem{Slot: slot, Offset: offset}, Value: l.extentOf(r)})
			offset += 4

			continue
		}

		lower, upper, _ := l.arrayShape(r)
		for k := range lower {
			l.add(&Assign{To: Mem{Slot: slot, Offset: offset}, Value: lower[k]})
			l.add(&Assign{To: Mem{Slot: slot, Offset: offset + 4}, Value: upper[k]})
			offset += 8
		}
	}

	return &Addr{Of: Mem{Slot: slot}}
}

// extentOf is a string's length or an area's extent: its type's, or one
// known only when the program runs, held after its address in its place.
func (l *lowerer) extentOf(r *sema.Ref) Value {
	t := r.Sym.Type
	if !t.Star {
		return &Const{Value: int64(t.Length), W: Long}
	}

	at := l.placeOf(r)

	return &Load{From: Mem{Slot: at.Slot, Offset: at.Offset + 4, Frame: at.Frame}, W: Long}
}

// sizedMem is a name's storage in a structure whose size is found when its
// block starts: its Offset past the address in its After's past slot, or
// in its major structure's own slot. (A sized string's place is its place
// slot, sizedPlace.)
func (l *lowerer) sizedMem(sym *sema.Symbol) Mem {
	offset, bit := memberPlace(sym)

	from, ok := l.ctx.vars[sym.Member.Major]
	if !ok {
		panic("ir: no slot for " + sym.Member.Major.Name)
	}

	if after := sym.Member.After; after != nil {
		from = l.sizedInfo(after).past
	}

	m := l.at(from)
	m.Deferred, m.Offset, m.Bit = true, offset, bit

	return m
}

// sizedPlace is a member's place in a structure whose size is found when
// its block starts: a sized string's or area's, its place slot, holding
// its address and length; any other name's, its storage (sizedMem).
func (l *lowerer) sizedPlace(sym *sema.Symbol) Mem {
	if sym.IsSized() && sym.Array == nil {
		m := l.at(l.sizedInfo(sym).place)
		m.Deferred = true

		return m
	}

	return l.sizedMem(sym)
}

// sizedWhole reports whether an expression is a whole structure whose
// size is found when its block starts, its major structure or a minor
// one around a sized member.
func sizedWhole(e sema.Expr) bool {
	r, ok := e.(*sema.Ref)

	return ok && r.Sym.Member != nil && r.Sym.Member.Sized && r.Sym.IsStructure() && r.Sym.Array == nil
}

// sizedSize is SIZE of a structure whose size is found when its block
// starts: the address past its last sized member plus the constant bytes
// after it, less the structure's own address.
func (l *lowerer) sizedSize(sym *sema.Symbol) Value {
	members := sym.SizedIn()
	last := members[len(members)-1]

	end := l.at(l.sizedInfo(last).past)
	end.Deferred = true
	end.Offset = int((sym.Member.Offset + sym.Member.Bits + 7) / 8)

	start := l.varMem(sym)

	return &Op{Kind: Sub, Left: &Addr{Of: end}, Right: &Addr{Of: start}}
}

// copySized assigns one structure to another of its shape when either's
// size is found when its block starts (10.2.3): member by member, since
// the sizes may differ, a sized array as copyArray copies any array of
// computed bounds, a sized string padded or cut to the target's length,
// anything else moved whole.
func (l *lowerer) copySized(to, from *sema.Symbol) {
	if to == from {
		return
	}

	for i, t := range to.Member.Members {
		f := from.Member.Members[i]
		tr, fr := &sema.Ref{Sym: t}, &sema.Ref{Sym: f}

		switch {
		case sizedWhole(tr) || sizedWhole(fr):
			l.copySized(t, f)
		case t.Array != nil && (t.Array.Dynamic || f.Array.Dynamic):
			l.copyArray(tr, fr)
		case t.Type.Star || f.Type.Star:
			l.storeText(l.placeOf(tr), t.Type, l.textAt(l.placeOf(fr), f.Type))
		default:
			l.copyAggregate(tr, fr)
		}
	}
}
