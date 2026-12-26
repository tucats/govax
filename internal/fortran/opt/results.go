package opt

import "github.com/tucats/govax/internal/fortran/ir"

// Results: a function's value built where it is assigned.
//
//	      TYPE(QUANTITY) Q
//	      Q = SCALAR_QUANTITY(V)
//
// A function whose value is longer than a quadword (a record, a COMPLEX*16)
// can't return it in R0 and R1. Its caller passes a hidden first argument
// instead, the address of a place for the value, and the function stores the
// value there as it computes it. Lowering always passes a temporary of its
// own, and then copies the temporary to the variable:
//
//	      PUSHAB  S.V
//	      PUSHAB  S.$T1               ; the hidden argument: a temporary
//	      CALLS   #2,G^SCALAR_QUANTITY
//	      MOVC3   #96,S.$T1,S.Q       ; 96 bytes read and 96 written
//
// The function doesn't care whose storage the address is. This pass gives it
// the variable's own, and the copy goes:
//
//	      PUSHAB  S.V
//	      PUSHAB  S.Q                 ; the hidden argument: Q itself
//	      CALLS   #2,G^SCALAR_QUANTITY
//
// # Why the temporary was there, and when it isn't needed
//
// The temporary guards against the function seeing the variable while it is
// building the value. In Q = F(Q), F reads its argument and stores its value,
// and if the two were one place, a part stored early would be read back
// changed. The same is true if F reaches Q by any other road: as a variable
// in COMMON or in a module, which F may name itself; through a pointer, if Q
// is a TARGET; by host association, if F is an internal procedure of this
// routine; or, in a RECURSIVE unit, by calling this routine again and naming
// the same static variable.
//
// So the pass changes a call only where the function can't see the place
// (Decision 3 of docs/planning/PHASE-206 - FORTRAN performance.md):
//
//   - the place is a local variable of this routine (static, or in the frame),
//     or what one of its dummy arguments points at, which by the standard's
//     rule no other name reaches while the routine runs (Phase 84's answer 1);
//   - it isn't VOLATILE, isn't a TARGET, isn't reached by an internal
//     procedure, and isn't a RECURSIVE unit's static variable;
//   - no argument of the call is the variable or a part of it, by address or
//     by descriptor;
//   - finding the place's address reads nothing the call could change (the
//     address is now found before the call, where it was found after it), and
//     nothing between the call and the copy touches the place.
//
// # What a program can see
//
// The function stores the value's parts as it goes. If it is unwound out of
// (a handler returns to this routine's caller, say), the variable holds
// whatever the function had stored, where without the pass it would hold its
// old value. And a part of the value the function never sets is the
// variable's old bytes, not the temporary's: both are undefined in FORTRAN.
//
// # Finding the temporary's uses
//
// Lowering uses one temporary for many statements, so the pass must be sure
// the copy is the only reader of the value this call left in it. A temporary
// qualifies if no block ever reads it before a call has built a value in it
// in that same block (resultTemporaries): then nothing reads the value from
// another block, and within the block the pass looks ahead from the copy to
// the temporary's next use, which must build a new value in it.

// Results is the pass.
func Results(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	temps := resultTemporaries(r)
	if len(temps) == 0 {
		return
	}

	s := NewStorage(r)
	expressions := ir.ExpressionBlocks(r)

	for _, b := range r.Blocks {
		// A variable format expression's code runs inside another
		// statement, under FTNRTL: left as it is.
		if expressions[b] {
			continue
		}

		for i := 0; i < len(b.Stmts); i++ {
			call, ok := b.Stmts[i].(*ir.Call)
			if !ok || !call.Hidden || len(call.Args) == 0 {
				continue
			}

			t := call.Args[0].Ref
			if !wholeCell(t) || !temps[t.Cell] {
				continue
			}

			at, dst, size := copyOf(b, i, t.Cell)
			if dst == nil || !s.buildable(call, dst, size, b.Stmts[i+1:at]) {
				continue
			}

			// The function builds its value in the variable, and the copy
			// goes. The storage is looked over again, since the variable's
			// address is now one a call is given.
			call.Args[0].Ref = dst
			b.Stmts = append(b.Stmts[:at], b.Stmts[at+1:]...)
			s = NewStorage(r)
		}
	}
}

// wholeCell reports whether m is the whole of a cell in memory, from its
// first byte: not a part of it, an element, or a place found through an
// address.
func wholeCell(m *ir.Mem) bool {
	return m != nil && m.Cell != nil && m.Cell.Register == 0 && m.Offset == 0 && m.Index == nil && m.Ptr == nil && m.Param == nil
}

// resultTemporaries are the compiler's temporaries that are safe to look at
// one block at a time: no block reads one before a statement of that block
// has given it a value (a function building its value there, or a statement
// storing the whole of it), and no read-only data holds its address. A
// function's value left in such a temporary is read only by the statements
// that follow the call in its block.
func resultTemporaries(r *ir.Routine) map[*ir.Cell]bool {
	temps := map[*ir.Cell]bool{}

	for _, c := range r.Cells {
		if (c.Kind == ir.TextCell || c.Kind == ir.TempCell) && c.Register == 0 && c.Sym == nil {
			temps[c] = true
		}
	}

	// A descriptor in read-only data that points at a temporary lets a
	// routine given the descriptor read it, which no statement shows.
	for _, d := range r.Data {
		if d.Desc != nil && d.Desc.Target != nil && d.Desc.Target.Cell != nil {
			delete(temps, d.Desc.Target.Cell)
		}
	}

	for _, b := range r.Blocks {
		// set are the temporaries a statement of this block has given a
		// value so far.
		set := map[*ir.Cell]bool{}

		// read notes a use of a place: one of a temporary this block hasn't
		// set is a value from another block.
		w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
			if m.Cell != nil && temps[m.Cell] && !set[m.Cell] {
				delete(temps, m.Cell)
			}
		}}

		for _, st := range b.Stmts {
			switch st := st.(type) {
			case *ir.Call:
				if st.Hidden && len(st.Args) > 0 && wholeCell(st.Args[0].Ref) {
					// The other arguments are read before the function
					// stores anything.
					rest := *st
					rest.Args = st.Args[1:]
					w.stmt(&rest)
					set[st.Args[0].Ref.Cell] = true

					continue
				}

			case *ir.Assign:
				if wholeCell(st.Dst) && st.Dst.T.Size() >= st.Dst.Cell.Size {
					w.expr(st.Src)
					set[st.Dst.Cell] = true

					continue
				}

			case *ir.CharMove:
				if n, ok := st.Dst.Len.(*ir.Const); ok && wholeCell(st.Dst.Mem) && int(n.Int()) >= st.Dst.Mem.Cell.Size {
					w.text(st.Src)
					set[st.Dst.Mem.Cell] = true

					continue
				}
			}

			w.stmt(st)
		}

		if b.End != nil {
			w.terminator(b.End)
		}
	}

	return temps
}

// mentions reports whether statement st names the cell c anywhere.
func mentions(st ir.Stmt, c *ir.Cell) bool {
	found := false
	w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
		found = found || m.Cell == c
	}}
	w.stmt(st)

	return found
}

// copyOf finds the statement that copies the value the call at b.Stmts[i]
// built in the temporary temp to where the program wanted it: its position,
// the place copied to, and the value's size in bytes. dst is nil if there
// is none the pass can take out: the value is used some other way, or is
// used again after the copy.
func copyOf(b *ir.Block, i int, temp *ir.Cell) (at int, dst *ir.Mem, size int) {
	for at = i + 1; at < len(b.Stmts); at++ {
		switch st := b.Stmts[at].(type) {
		case *ir.CharMove:
			// A record's copy: both lengths the same constant.
			n, ok := st.Dst.Len.(*ir.Const)
			m, same := st.Src.Len.(*ir.Const)

			if ok && same && n.Int() == m.Int() && wholeCell(st.Src.Mem) && st.Src.Mem.Cell == temp {
				dst, size = st.Dst.Mem, int(n.Int())
			}

		case *ir.Assign:
			// A COMPLEX*16's copy: the temporary loaded whole and stored.
			if l, ok := st.Src.(*ir.Load); ok && wholeCell(l.Mem) && l.Mem.Cell == temp && l.Mem.T == st.Dst.T {
				dst, size = st.Dst, st.Dst.T.Size()
			}
		}

		if dst != nil {
			break
		}

		// Anything else that names the temporary uses the value some other
		// way; and another call between the two could do anything.
		if _, call := b.Stmts[at].(*ir.Call); call || mentions(b.Stmts[at], temp) {
			return 0, nil, 0
		}
	}

	if dst == nil {
		return 0, nil, 0
	}

	// The place copied to can't be the temporary's own or a register's, and
	// its address can't be found through the temporary.
	found := false
	w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
		found = found || m.Cell == temp || (m.Cell != nil && m.Cell.Register != 0 && m == dst)
	}}
	w.use(dst, roleWrite)

	if found {
		return 0, nil, 0
	}

	// After the copy, the temporary's next use in the block must be a
	// function building a new value in it.
	for _, st := range b.Stmts[at+1:] {
		if call, ok := st.(*ir.Call); ok && call.Hidden && len(call.Args) > 0 && wholeCell(call.Args[0].Ref) && call.Args[0].Ref.Cell == temp {
			rest := *call
			rest.Args = call.Args[1:]

			if mentions(&rest, temp) {
				return 0, nil, 0
			}

			break
		}

		if mentions(st, temp) {
			return 0, nil, 0
		}
	}

	if b.End != nil {
		used := false
		w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) { used = used || m.Cell == temp }}
		w.terminator(b.End)

		if used {
			return 0, nil, 0
		}
	}

	return at, dst, size
}

// buildable reports whether the function call may build its value, of size
// bytes, in the place dst itself: whether nothing the function can do reads
// or changes dst except through the address it is given (see the top of the
// file). between are the statements from the call to the copy.
func (s *Storage) buildable(call *ir.Call, dst *ir.Mem, size int, between []ir.Stmt) bool {
	place := s.place(dst, size)
	whole := s.Whole(dst)

	// Whose storage: the routine's own, or a dummy argument's.
	switch whole.Region {
	case LocalRegion:
		// Every activation of a RECURSIVE unit shares its static variables,
		// and the function may call the unit again.
		if s.r.Reentrant {
			return false
		}
	case FrameRegion, DummyRegion:
	default:
		return false
	}

	if s.Volatile(whole) || whole.Targets != nil {
		return false
	}

	// A variable an internal procedure reaches by host association, or one
	// that shares storage with such a variable.
	for _, c := range s.r.Cells {
		if c.Reached && Conflict(s.Whole(&ir.Mem{Cell: c, T: c.T}), whole) {
			return false
		}
	}

	// The call's arguments: none may be the variable or part of it, by
	// address, by a descriptor in read-only data, or by a descriptor built
	// when the program runs, which could hold any address.
	for _, a := range call.Args[1:] {
		if a.Ref == nil {
			continue
		}

		if c := a.Ref.Cell; c != nil && c.Kind != ir.VariableCell && c.Kind != ir.ArrayCell && c.Kind != ir.TempCell && c.Kind != ir.TextCell && c.Kind != ir.ResultCell {
			return false
		}

		if d := a.Ref.Datum; d != nil && d.Desc != nil && d.Desc.Target != nil && Conflict(s.Whole(d.Desc.Target), whole) {
			return false
		}
	}

	rest := *call
	rest.Args = call.Args[1:]

	effects := s.StmtEffects(&rest)
	if overlapsAny(whole, effects.Addressed) {
		return false
	}

	// What finding the address reads: nothing the call may change, and
	// nothing a statement between the call and the copy changes.
	c := collector{s: s}
	c.address(dst)
	inputs := c.e.Reads

	for _, p := range inputs {
		if s.ChangedByCall(p) || p.Region == RegisterRegion {
			return false
		}
	}

	for _, st := range between {
		e := s.StmtEffects(st)
		if e.Call || overlapsAny(place, e.Writes) || overlapsAny(place, e.Reads) {
			return false
		}

		for _, p := range inputs {
			if overlapsAny(p, e.Writes) {
				return false
			}
		}
	}

	return true
}
