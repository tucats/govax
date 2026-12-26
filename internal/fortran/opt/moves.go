package opt

import (
	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/sema"
)

// Moves: a block of bytes moved a quadword at a time.
//
//	      TYPE(VALUE) A, B
//	      A = B
//
// A record is assigned by moving its bytes, and the instruction for moving
// bytes is MOVC3:
//
//	      MOVC3   #32,S.B,S.A
//
// MOVC3 is a general instruction. It moves any number of bytes, it gives the
// right answer when the two places overlap (it works out which end to start
// from), and it leaves its working values in R0 to R5. For 32 bytes in two
// separate variables all of that is waste: by the count this phase goes by,
// each byte moved is a read and a write, 64 memory references, and a routine
// with one MOVC3 in it must save R2 to R5 in its entry mask on every call,
// eight references more. Four moves of a quadword do the same work in eight
// references and change no register:
//
//	      MOVQ    S.B,S.A
//	      MOVQ    S.B+8,S.A+8
//	      MOVQ    S.B+16,S.A+16
//	      MOVQ    S.B+24,S.A+24
//
// # When pieces are right
//
// Pieces move the lowest bytes first. That gives what MOVC3 gives in two
// cases only: the two places share no byte, or they are the very same place
// (each piece then stores what it read). If the places overlap in part,
// A(2:5) = A(1:4), an early piece changes what a later one reads, and only
// MOVC3 will do.
//
// So the pass (Decision 4 of docs/planning/PHASE-206 - FORTRAN
// performance.md) asks where the two places are (places.go):
//
//   - If no store to one can change the other (Conflict), they share
//     nothing: two different variables, a variable and a constant, a
//     variable and what a dummy argument points at.
//   - Otherwise the move must be one lowering marked as a whole record
//     assigned to another (CharMove.Whole). FORTRAN then says the two are the
//     same record or separate ones, with two exceptions the pass leaves to
//     MOVC3. One is variables laid over each other by EQUIVALENCE: the two
//     places are in different variables, yet may conflict. The other is a
//     union, whose maps lay fields over one another: two places in one
//     variable are taken for the same or separate records only if the
//     variable's type has no union anywhere in it, or the two are plainly
//     the same bytes (the same offset, and no subscript).
//
// Nothing VOLATILE is touched, and only a length known when compiling, from
// 2 bytes (a single character is onechar.go's) to ir.MaxPieces.

// Moves is the pass.
func Moves(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	s := NewStorage(r)

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if m, ok := st.(*ir.CharMove); ok && !m.Pieces && s.inPieces(m) {
				m.Pieces = true
			}
		}
	}
}

// inPieces reports whether the move m gives the same result made in pieces,
// lowest address first, as made by MOVC3.
func (s *Storage) inPieces(m *ir.CharMove) bool {
	n, ok := m.Dst.Len.(*ir.Const)
	k, same := m.Src.Len.(*ir.Const)

	if !ok || !same || n.Int() != k.Int() || n.Int() < 2 || n.Int() > ir.MaxPieces {
		return false
	}

	dst, src := s.TextPlace(m.Dst), s.TextPlace(m.Src)
	if dst.Region == RegisterRegion || src.Region == RegisterRegion || s.Volatile(dst) || s.Volatile(src) {
		return false
	}

	if !Conflict(dst, src) {
		return true
	}

	// The two may share bytes. Only a whole record's assignment says more.
	if !m.Whole {
		return false
	}

	d, f := m.Dst.Mem, m.Src.Mem

	switch {
	case dst.Region == PointerRegion && src.Region == PointerRegion:
		// Two pointers' targets: whole objects of the type, the same one
		// or two.
		return true

	case d.Ptr == nil && f.Ptr == nil && d.Cell != nil && d.Cell == f.Cell:
		return sameOrSeparate(d, f, d.Cell.Sym)

	case d.Ptr == nil && f.Ptr == nil && d.Param != nil && d.Param == f.Param:
		return sameOrSeparate(d, f, d.Param.Sym)
	}

	// Two variables that share storage, or places the analysis can't
	// follow.
	return false
}

// sameOrSeparate reports whether two records of one type at the places d
// and f, both in the variable v (nil for a cell of the compiler's own), are
// surely the same record or two that share no byte. Without a subscript the
// places' offsets say: the same offset is the same record. With one, the
// records are elements, or fields of elements, and they can share bytes in
// part only if the variable's type lays fields over one another, in a
// union.
func sameOrSeparate(d, f *ir.Mem, v *sema.Symbol) bool {
	if d.Index == nil && f.Index == nil {
		return d.Offset == f.Offset
	}

	return v != nil && !hasUnion(v.Type.Struct, map[*sema.Structure]bool{})
}

// hasUnion reports whether the structure st, or a structure of one of its
// fields at any depth, has a union. seen are the structures looked at so
// far: a derived type may have a pointer to its own type.
func hasUnion(st *sema.Structure, seen map[*sema.Structure]bool) bool {
	if st == nil || seen[st] {
		return false
	}

	seen[st] = true

	for _, field := range st.Fields {
		if field.Union != nil || hasUnion(field.Struct, seen) || hasUnion(field.Type.Struct, seen) {
			return true
		}
	}

	return false
}
