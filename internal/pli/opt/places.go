package opt

import (
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Places: which bytes of storage a Mem can be, and whether two places can
// share any (Decision 4 of docs/planning/PHASE-131 - PLI optimizer.md).
//
// A place in a frame is a slot, the routine's own or an outer block's
// reached through the static link, and a range of its bytes. Two places
// in frames conflict only if they are of one slot and their bytes
// overlap. PL/I's overlays fit this without more: a DEFINED variable and
// a UNION's members are places in their base's slot at their offsets
// (lowering puts them there), so
//
//	DECLARE 1 U UNION, 2 L FIXED BINARY(31), 2 W(2) FIXED BINARY(15);
//
// makes L bytes 0 to 3 of U's slot and W(2) bytes 2 and 3, which overlap.
// An element with an index, or a bit field at a computed bit, may be
// anywhere in its slot: its place is the whole slot.
//
// A STATIC variable's place is likewise its Static and a range of bytes.
// A constant datum's place is never written, so it conflicts with
// nothing.
//
// A place reached through an address (Mem.Deferred: a parameter's
// argument, a based variable's storage through its pointer, a string
// made on the stack) may be anything whose address a program can have:
// an address-taken slot (Storage.taken), STATIC or EXTERNAL data, storage
// ALLOCATE made, another parameter. Types don't separate places, since
// VAX PL/I lets a based variable of any type lie over any storage, and
// programs do this. Two such places through the same slot holding the
// address, at constant offsets whose bytes don't overlap, are apart: P->V
// and P->NEXT are different members of the structure P points to.

// PlaceKind is what kind of storage a place is in.
type PlaceKind int

// The kinds of place.
const (
	InFrame  PlaceKind = iota // a slot of a frame, this routine's or an outer block's
	InStatic                  // a STATIC, EXTERNAL, GLOBALDEF, or GLOBALREF variable
	Constant                  // constant data, never written
	Anywhere                  // through an address: what an address can be
)

// Place is the storage a reference can touch: in Slot or Static, Size
// bytes from Offset, or the whole of it if Whole. Through is the slot
// holding the address of an Anywhere place.
type Place struct {
	Kind    PlaceKind
	Slot    *ir.Slot
	Static  *ir.Static
	Through *ir.Slot
	Offset  int
	Size    int
	Whole   bool
}

// placeOf is the place m names, size bytes from it.
func placeOf(m ir.Mem, size int) Place {
	switch {
	case m.Datum != nil:
		return Place{Kind: Constant}
	case m.Deferred:
		p := Place{Kind: Anywhere, Through: m.Slot, Offset: m.Offset, Size: max(size, 1)}
		p.Whole = m.Index != nil || (m.Bit != nil && !constBit(m.Bit))

		return p
	}

	p := Place{Kind: InFrame, Slot: m.Slot, Offset: m.Offset, Size: max(size, 1)}
	if m.Static != nil {
		p = Place{Kind: InStatic, Static: m.Static, Offset: m.Offset, Size: max(size, 1)}
	}

	switch {
	case m.Index != nil:
		p.Whole = true
	case m.Bit != nil:
		k, ok := m.Bit.(*ir.Const)
		if !ok || k.Value < 0 {
			p.Whole = true

			break
		}

		// A bit field of up to 32 bits from bit k: the bytes it can touch.
		p.Offset += int(k.Value / 8)
		p.Size = max(size, 5)
	}

	return p
}

// constBit reports whether a bit position is a constant.
func constBit(v ir.Value) bool {
	_, ok := v.(*ir.Const)

	return ok
}

// fieldPlace is the place of a bit field at m: the bytes its bits can
// touch, up to 32 bits from its first.
func fieldPlace(m ir.Mem) Place {
	return placeOf(m, 5)
}

// textPlace is the place of a character string.
func textPlace(t ir.Text) Place {
	p := placeOf(t.At, t.Length)
	if t.At.Deferred && t.Len != nil {
		p.Whole = true
	}

	return p
}

// packedPlace is a packed decimal operand's place.
func packedPlace(p ir.Packed) Place {
	return placeOf(p.At, p.Digits/2+1)
}

// floatPlace is a floating operand's place.
func floatPlace(f ir.Floating) Place {
	return placeOf(f.At, floatSize(f.Format))
}

// floatSize is the bytes of a floating format.
func floatSize(f vaxfloat.Format) int {
	switch f {
	case vaxfloat.F:
		return 4
	case vaxfloat.H:
		return 16
	}

	return 8
}

// overlaps reports whether two ranges of bytes of one area share any, a
// Whole place sharing all of them.
func overlaps(a, b Place) bool {
	if a.Whole || b.Whole {
		return true
	}

	return a.Offset < b.Offset+b.Size && b.Offset < a.Offset+a.Size
}

// Conflict reports whether two places can share any storage, given what
// the routine's Storage knows of addresses taken.
func (s *Storage) Conflict(a, b Place) bool {
	if a.Kind == Constant || b.Kind == Constant {
		return false
	}

	if a.Kind == Anywhere && b.Kind == Anywhere {
		if a.Through != nil && a.Through == b.Through && !a.Whole && !b.Whole {
			return overlaps(a, b)
		}

		return true
	}

	if b.Kind == Anywhere {
		a, b = b, a
	}

	if a.Kind == Anywhere {
		return s.Reachable(b)
	}

	if a.Kind != b.Kind {
		return false
	}

	if a.Kind == InStatic {
		return a.Static == b.Static && overlaps(a, b)
	}

	return a.Slot == b.Slot && overlaps(a, b)
}

// Reachable reports whether a place an address can reach: STATIC data,
// or a slot whose address the program takes (answer 3's "escaping"
// storage, along with what is reached through an address, which is
// reachable by its nature).
func (s *Storage) Reachable(p Place) bool {
	switch p.Kind {
	case Anywhere, InStatic:
		return true
	case InFrame:
		return s.sum.taken[p.Slot]
	}

	return false
}
