package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// Arrays of strings whose length is computed (PHASE-135's subtask 5,
// A.1.2).
//
// DECLARE A(N) CHARACTER(L), L an expression, has elements nobody knows
// the size of until its block starts, so even with constant bounds it is
// laid out as an array whose bounds are computed (lowerdynamic.go): at
// entry, L is computed (a negative one made 0) into the class A
// descriptor's DSC$W_LENGTH, and the array's size, its A0, and an
// element's place are counted in bytes from that length. A parameter
// declared A(*) CHARACTER(*) takes its elements' length from its
// argument's descriptor's DSC$W_LENGTH the same way, whatever array of
// CHARACTER strings made it.
//
// An element of such an array is a CHARACTER string of a run-time length,
// as a CHARACTER(*) parameter is (sema's Star type), so its place is a
// temporary holding its address and its length, which everything that
// reads or writes a CHARACTER(*) string's characters already understands.

// starString reports whether an array's elements are CHARACTER strings
// whose length is known only when the program runs.
func starString(sym *sema.Symbol) bool {
	return sym.Type.Star && sym.Type.Kind == sema.Character && sym.Array != nil && sym.Array.Described()
}

// elementLength is the length of an element of an array whose elements
// are strings of a computed length: its descriptor's DSC$W_LENGTH, as a
// longword.
func (l *lowerer) elementLength(sym *sema.Symbol) Value {
	field := l.descField(l.starInfo(sym), 0)

	return &Convert{To: Long, From: &Load{From: field, W: Word}}
}

// stringElement is the place of the element of an array of computed
// length strings whose index, in elements, from base (A0 or the first
// element, deferred through a slot) is index: a temporary holding the
// element's address, base indexed by index times the length in bytes,
// and that length.
func (l *lowerer) stringElement(sym *sema.Symbol, base Mem, index Value) Mem {
	length := l.heldLength(l.elementLength(sym))

	at := base
	if index != nil {
		at.Index, at.Scale = &Op{Kind: Mul, Left: index, Right: length}, 1
	}

	place := l.temporary(Temporary, 8, "an element's address and length")
	l.add(&Assign{To: Mem{Slot: place}, Value: &Addr{Of: at}})
	l.add(&Assign{To: Mem{Slot: place, Offset: 4}, Value: length})

	return Mem{Slot: place, Deferred: true}
}
