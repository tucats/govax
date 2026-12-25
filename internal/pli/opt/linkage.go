package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// Linkage: what a procedure's entry and return cost.
//
//	FIB: PROCEDURE(N) RETURNS(FIXED BINARY(31));
//	    DECLARE N FIXED BINARY(31);
//	    IF N < 2 THEN RETURN(N);
//	    RETURN(FIB(N - 1) + FIB(N - 2));
//	END FIB;
//
// As lowered, FIB's entry saves its static link (R1) in the frame, and
// copies its parameter's address from the argument list into the frame,
// to read N as @FIB.N(FP); each RETURN stores the value in a quadword
// slot and loads R0:R1 from it; each call of FIB loads R1 with the static
// link it saved:
//
//	        MOVL    R1,FIB.$LINK(FP)
//	        MOVL    4(AP),FIB.N(FP)
//	        CMPL    @FIB.N(FP),#2
//	        ...
//	        MOVL    @FIB.N(FP),FIB.$$RESULT(FP)
//	        MOVQ    FIB.$$RESULT(FP),R0
//	        RET
//
// None of that is needed here:
//
//   - A parameter's address is in the argument list for as long as the
//     activation lasts (AP doesn't change), so @4(AP) reads N where the
//     caller put it (paramsViaAP). The copy stays where a nested routine
//     reads the parameter through the static link (it can't name AP), or
//     where an ENTRY statement makes another argument list.
//   - FIB reaches nothing through its static link, nor does anything it
//     calls with it, so neither the save nor the load of R1 before the
//     call is needed (needsLink, found for the whole program in the
//     Summary). An ON-unit keeps its link: the condition handler gives it
//     one and its built-ins walk it.
//   - A function whose value is a longword, the store just before a
//     RETURN is the RETURN's value, computed into R0 (returnInR0). The
//     slot's other longword was never written, so the caller, which reads
//     only the first, sees the same value. A function whose value is a
//     bit string of 32 bits or fewer is the same: its RETURN stores the
//     bits in the slot with an INSV, and the caller reads only those
//     bits, so the value they came from goes in R0 as it is.
//
// After them, FIB is
//
//	        CMPL    @4(AP),#2
//	        ...
//	        MOVL    @4(AP),R0
//	        RET

// Linkage is the pass.
func Linkage(r *ir.Routine, s *Storage) {
	paramsViaAP(r, s)
	dropLinks(r, s)
	returnInR0(r, s)
}

// paramsViaAP reads each parameter whose slot only holds a copy of its
// argument's address through the argument list itself.
func paramsViaAP(r *ir.Routine, s *Storage) {
	if len(r.Entries) > 0 || r.OnUnit || r.Begin || len(r.Blocks) == 0 {
		return
	}

	writes := map[*ir.Slot]int{}

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			for _, p := range s.StmtEffects(st).Writes {
				if p.Slot != nil {
					writes[p.Slot]++
				}
			}
		}
	}

	moved := map[*ir.Slot]*ir.Slot{}
	first := r.Blocks[0]

	first.Stmts = slices.DeleteFunc(first.Stmts, func(st ir.Stmt) bool {
		a, ok := st.(*ir.Assign)
		if !ok || !plainSlot(a.To) {
			return false
		}

		arg, ok := a.Value.(*ir.Arg)
		slot := a.To.Slot

		if !ok || !slot.Indirect || slot.Size != 4 || writes[slot] != 1 || slot == r.Link || slot == r.ArgList ||
			s.reachedByNested(slot) || s.sum.taken[slot] || s.sum.given(slot) {
			return false
		}

		moved[slot] = &ir.Slot{Name: slot.Name, Kind: slot.Kind, Size: 4, Sym: slot.Sym, Note: slot.Note, Routine: r, Indirect: true, Arg: arg.N}

		return true
	})

	if len(moved) == 0 {
		return
	}

	rw := &rewriter{inner: true, mem: func(m ir.Mem) ir.Mem {
		if to, ok := moved[m.Slot]; ok {
			m.Slot = to
		}

		return m
	}}

	for _, b := range r.Blocks {
		rw.stmts(b.Stmts)
		rw.term(b.End)
	}

	r.Slots = slices.DeleteFunc(r.Slots, func(slot *ir.Slot) bool { return moved[slot] != nil })

	for _, to := range moved {
		r.Params = append(r.Params, to)
	}

	slices.SortFunc(r.Params, func(a, b *ir.Slot) int { return a.Arg - b.Arg })
}

// dropLinks takes out the static link of each call of a routine that
// doesn't need one, and the routine's own save of its link if nothing
// reads it any more.
func dropLinks(r *ir.Routine, s *Storage) {
	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if c, ok := st.(*ir.Call); ok && c.Via == nil && c.Link != nil {
				if callee := s.sum.byName[c.Routine]; callee != nil && !s.sum.needsLink[callee] {
					c.Link = nil
				}
			}
		}
	}

	if r.Link == nil || s.sum.needsLink[r] || s.reachedByNested(r.Link) || len(r.Blocks) == 0 {
		return
	}

	reads := 0

	count := eachRead(func(_ ir.Value, m *ir.Mem) {
		if m != nil && m.Slot == r.Link {
			reads++
		}
	})

	for _, b := range r.Blocks {
		count.stmts(b.Stmts)
		count.term(b.End)
	}

	if reads > 0 {
		return
	}

	for _, b := range r.Blocks {
		b.Stmts = slices.DeleteFunc(b.Stmts, func(st ir.Stmt) bool {
			a, ok := st.(*ir.Assign)

			return ok && plainSlot(a.To) && a.To.Slot == r.Link
		})
	}
}

// findNeedsLink finds which routines need their static link: an ON-unit,
// and any routine that reads its link other than to pass it to a routine
// that doesn't need it, or whose link a nested routine reads.
func (s *Summary) findNeedsLink(prog *ir.Program) {
	for changed := true; changed; {
		changed = false

		for _, r := range prog.Routines {
			if r.Link == nil || s.needsLink[r] {
				continue
			}

			if r.OnUnit || s.linkRead(r) {
				s.needsLink[r] = true
				changed = true
			}
		}
	}
}

// linkRead reports whether routine r reads its static link other than to
// pass it to a call of a routine that doesn't need one, or a nested
// routine reads it.
func (s *Summary) linkRead(r *ir.Routine) bool {
	for _, reach := range s.reaches {
		if reach[r.Link] {
			return true
		}
	}

	reads := 0

	count := eachRead(func(_ ir.Value, m *ir.Mem) {
		if m != nil && m.Slot == r.Link {
			reads++
		}
	})

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			c, ok := st.(*ir.Call)
			if !ok {
				count.stmt(st)

				continue
			}

			shallow := *c
			shallow.Link = nil
			shallow.Args = slices.Clone(c.Args)
			count.stmt(&shallow)

			if callee := s.byName[c.Routine]; c.Link != nil && (c.Via != nil || callee == nil || s.needsLink[callee]) {
				count.val(ir.CloneValue(c.Link))
			}
		}

		count.term(b.End)
	}

	return reads > 0
}

// returnInR0 makes a RETURN of a function's value, stored just before it,
// a RETURN of that value in R0.
//
// As lowered, a function whose value comes back in R0 and R1 keeps the
// value in a quadword slot of its frame ($RESULT): RETURN(x) stores x
// there, and the return loads R0 and R1 from the slot. For
//
//	IS_ARRAY: PROCEDURE(Q) RETURNS(BIT(1) ALIGNED);
//	    RETURN(Q.ROWS * Q.COLS > 1);
//
// that is three instructions and two memory references that do nothing
// but carry a 0 or a 1 through the frame:
//
//	INSV    IS_ARRAY.$T1(FP),#0,#1,IS_ARRAY.$$RESULT(FP)
//	MOVQ    IS_ARRAY.$$RESULT(FP),R0
//	RET
//
// and it becomes
//
//	MOVL    IS_ARRAY.$T1(FP),R0
//	RET
//
// This is right only because of what the caller reads. A longword
// function's caller reads R0 and never R1; a bit string function's reads
// only the string's bits of R0. Whatever else is in R0 and R1 was never
// defined (the slot's other bytes were never written), so it may as well
// be what the value's computation left there.
//
// The stores it understands are a longword stored at the slot's start,
// and a bit field stored at its first bit; a function whose slot is
// written any other way (a FLOAT value, a structure) is left alone, as is
// one whose slot something else could read: a nested routine, or anything
// through an address.
func returnInR0(r *ir.Routine, s *Storage) {
	var result *ir.Slot

	for _, b := range r.Blocks {
		if ret, ok := b.End.(*ir.Return); ok && ret.Result != nil {
			if !plainSlot(*ret.Result) || (result != nil && result != ret.Result.Slot) {
				return
			}

			result = ret.Result.Slot
		}
	}

	if result == nil || s.reachedByNested(result) || s.Reachable(whole(result)) || s.sum.given(result) {
		return
	}

	// Every store into the slot is one of the two kinds.
	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			for _, p := range s.StmtEffects(st).Writes {
				if p.Kind == InFrame && p.Slot == result && returnedValue(st, result) == nil {
					return
				}
			}
		}
	}

	for _, b := range r.Blocks {
		ret, ok := b.End.(*ir.Return)
		if !ok || ret.Result == nil || len(b.Stmts) == 0 {
			continue
		}

		// Only a store that is the last thing before the RETURN: after an
		// earlier one, something may still read the slot.
		if value := returnedValue(b.Stmts[len(b.Stmts)-1], result); value != nil {
			b.End = &ir.Return{Status: value}
			b.Stmts = b.Stmts[:len(b.Stmts)-1]
		}
	}
}

// returnedValue is the longword a statement stores as a function's value
// in its result slot, nil if the statement isn't such a store: a longword
// stored at the slot's start, or a bit field of a constant size stored at
// its first bit (whose value's low bits are the field).
func returnedValue(st ir.Stmt, result *ir.Slot) ir.Value {
	switch x := st.(type) {
	case *ir.Assign:
		if isLongStore(st, result) {
			return x.Value
		}

	case *ir.Insert:
		at := x.To
		first := at.Bit == nil

		if k, ok := at.Bit.(*ir.Const); ok && k.Value == 0 {
			first = true
		}

		at.Bit = nil

		if size, ok := x.Size.(*ir.Const); ok && first && plainSlot(at) && at.Slot == result && size.Value >= 1 && size.Value <= 32 {
			return x.Value
		}
	}

	return nil
}
