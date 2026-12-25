package opt

import "github.com/tucats/govax/internal/pli/ir"

// Words: a FIXED BINARY(15) or (7) variable kept as a longword.
//
// # The idea
//
// The VAX's registers are longwords, 32 bits, and so is PL/I's integer
// arithmetic here: every operand is brought to a longword first. A
// variable declared FIXED BINARY(15) is a word, 16 bits, in the frame, and
// one declared FIXED BINARY(7) a byte, so each use of one converts it:
//
//	DECLARE (I, J) FIXED BINARY(15);
//	J = I - 1;
//
//	CVTWL   I(FP),R0        ; the word made a longword (a reference)
//	DECL    R0
//	CVTLW   R0,J(FP)        ; and the result made a word (a reference)
//
// The rest of the optimizer does little for such a variable. The register
// allocator keeps longwords in registers, and a word isn't one; the range
// analysis, the loop passes, and the common subexpressions all work on
// longwords. Programs use these variables as loop counters and
// subscripts, the very values that most want a register.
//
// This pass makes the variable a longword. Its slot grows to four bytes,
// and the longword always holds the word's value with its sign carried
// into the upper bits ("sign-extended": what CVTWL makes of a word). Then
//
//   - a read needs no conversion: the longword is the value CVTWL would
//     have given;
//   - a store converts as before, so that a value too big for the word
//     still raises FIXEDOVERFLOW, and then widens the word again:
//
//     DECL    R5              ; I is R5, J is R6
//     CVTLW   R5,R0           ; the check: does it fit a word?
//     CVTWL   R0,R6           ; and the word, as a longword again
//
// A store costs an instruction more than it did, a read one fewer, and
// reads are the commoner. What matters more is what follows: the variable
// is now an ordinary longword, which the register allocator holds in a
// register and every other pass understands. Where the range analysis
// can show that a stored value fits the word (a constant, another word,
// MOD(X, 100)), simplify.go takes the two conversions out again.
//
// # Why it is safe
//
// The pass changes a variable only if every use of it in the routine is
// a read or a store of the whole of it, as a word (or a byte), and
// nothing else can reach it: the same test the register allocator makes
// of a longword before keeping it in a register (cellCandidates), which
// refuses a variable
//
//   - whose address is taken (passed by reference, or the target of a
//     pointer), since whoever has the address would read and write two
//     bytes of it;
//   - that a nested procedure or an ON-unit reaches;
//   - that is STATIC, EXTERNAL, BASED, or a parameter, none of which is
//     a slot of this routine's frame;
//   - that PLIGRTL stores into through its address (a READ's INTO
//     variable; not GET LIST's target, which the statement's own code
//     assigns), or a procedure given its address does (confined.go): it
//     would store a word, and
//     leave the upper half stale. One that is only read through its
//     address (a PUT LIST item) is taken: the VAX keeps a number's low
//     bytes first, so the word read at the slot's address is the low
//     half of the longword, which is the word's value.
//
// It also refuses a variable that some path reads before any statement
// has assigned it. Such a read gets whatever the storage held: two bytes
// of it, widened, are always a word's value, but a longword's four bytes
// (or a register's) need not be, and the passes after this one are told
// that the longword always is. The program is wrong either way; it must
// not go wrong in a new way (a FIXEDOVERFLOW from copying the variable
// to another word, say), so the variable stays a word.
//
// The value read is exactly the value the word held, and a store traps
// exactly when it did: the conversion to the word is still there, of the
// same value, and what it leaves in the variable when it traps (the low
// 16 bits, as CVTLW stores them) is widened as any other value is. So a
// program sees no difference, with or without an ON-unit for
// FIXEDOVERFLOW.
//
// # The debugger
//
// The debugger finds a variable by its declared type at its slot's
// address, or in its register: it reads the low word of the longword,
// which is right. A DEPOSIT, though, would change only that low word.
// With /DEBUG, therefore, the program's own variables are left as they
// were declared and only the compiler's temporaries are widened, as webs.go
// leaves a variable whole for the debugger.
//
// # Where it runs
//
// After calls are expanded in line (so that a procedure's word
// parameters, which become variables of the caller, are widened too) and
// before every pass that works on longwords.

// Words makes longwords of the routine's word and byte variables that
// nothing but whole reads and stores touch.
func Words(r *ir.Routine, s *Storage) {
	// (Only what flatten.go leaves: unassigned looks at a block's
	// statements one after another.)
	if !flat(r) {
		return
	}

	narrow := narrowCandidates(r, s)

	for slot := range unassigned(r, narrow) {
		delete(narrow, slot)
	}

	if len(narrow) == 0 {
		return
	}

	// was is the width each variable had. The slots change first, so
	// that what follows sees longwords.
	was := map[*ir.Slot]ir.Width{}

	for _, slot := range r.Slots {
		if !narrow[slot] {
			continue
		}

		was[slot] = ir.Width(slot.Size)

		// A new place in the frame: the old one had room for two bytes.
		// (Where the register allocator takes the variable, no place in
		// the frame is used at all.)
		r.FrameSize += 4
		slot.Offset = -r.FrameSize
		slot.Size = 4
	}

	// Reads. The rewriter goes through each value from the bottom up, so
	// a load is seen before the conversion around it.
	//
	// A load of the variable becomes a load of the longword, converted
	// to the width the load had: a conversion that can't trap, since the
	// longword holds a word's value. Nearly every load sits in a
	// conversion to a longword (the arithmetic's), and that pair of
	// conversions, narrow and widen again, is the longword itself. made
	// are the conversions put in here, the only ones known not to trap.
	made := map[*ir.Convert]bool{}

	rw := &rewriter{
		inner: true,
		value: func(v ir.Value) ir.Value {
			switch v := v.(type) {
			case *ir.Load:
				w, ok := was[v.From.Slot]
				if !ok || !plainSlot(v.From) {
					return v
				}

				v.W = ir.Long
				narrowed := &ir.Convert{To: w, From: v}
				made[narrowed] = true

				return narrowed

			case *ir.Convert:
				inner, ok := v.From.(*ir.Convert)
				if !ok || !made[inner] {
					return v
				}

				// The word's value converted to a longword is the
				// longword; converted to any other width, it is the
				// longword converted to that width (which traps, if it
				// does, as the word's conversion did).
				if v.To == ir.Long {
					return inner.From
				}

				v.From = inner.From
			}

			return v
		},
	}

	// Stores. The value stored was of the variable's width; now it is
	// that value as a longword.
	widen := func(st ir.Stmt) {
		a, ok := st.(*ir.Assign)
		if !ok || !plainSlot(a.To) {
			return
		}

		w, ok := was[a.To.Slot]
		if !ok {
			return
		}

		switch v := a.Value.(type) {
		case *ir.Const:
			// (A constant of a width is in that width's range.)
			a.Value = &ir.Const{Value: v.Value, W: ir.Long}

			return

		case *ir.Convert:
			// Another widened variable of the same width, copied: its
			// longword is already what this one must hold.
			if made[v] && v.To == w {
				a.Value = v.From

				return
			}
		}

		a.Value = &ir.Convert{To: ir.Long, From: a.Value}
	}

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			rw.stmt(st)
		}

		rw.term(b.End)

		eachStmt(b.Stmts, widen)
		eachCondStmt(b.End, widen)
	}
}

// unassigned are the slots among those given that some statement may
// read before any has stored into them.
//
// For each block, which slots have certainly been assigned when control
// reaches its top: those assigned at the bottom of every block that
// leads to it. (Every, not any: one path that skips the assignment is
// enough for the variable to be unassigned.) At a place the routine is
// entered, nothing has been assigned: the top of the procedure, an ENTRY
// statement, and a label reached from outside by an unwind of the stack,
// where what the variables hold is whatever some earlier statement left,
// which this simple analysis doesn't follow.
//
// The usual way to work this out is to start by supposing that
// everything is assigned everywhere except at the entries, and to take
// away, round after round, what some path shows isn't, until a round
// takes nothing away.
func unassigned(r *ir.Routine, slots map[*ir.Slot]bool) map[*ir.Slot]bool {
	found := map[*ir.Slot]bool{}
	if len(slots) == 0 {
		return found
	}

	g := NewGraph(r)

	// stores are the slots each block assigns, anywhere in it.
	stores := map[*ir.Block]map[*ir.Slot]bool{}

	for _, b := range g.Order {
		stores[b] = map[*ir.Slot]bool{}

		for _, st := range b.Stmts {
			if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) && slots[a.To.Slot] {
				stores[b][a.To.Slot] = true
			}
		}
	}

	// in is what is certainly assigned at each block's top.
	in := map[*ir.Block]map[*ir.Slot]bool{}

	for _, b := range g.Order {
		in[b] = map[*ir.Slot]bool{}

		if !g.IsEntry(b) {
			for slot := range slots {
				in[b][slot] = true
			}
		}
	}

	for changed := true; changed; {
		changed = false

		for _, b := range g.Order {
			if g.IsEntry(b) {
				continue
			}

			for _, p := range g.Preds(b) {
				for slot := range in[b] {
					if !in[p][slot] && !stores[p][slot] {
						delete(in[b], slot)

						changed = true
					}
				}
			}
		}
	}

	// Then each block's statements in order: a read of a slot not yet
	// assigned there is what was looked for.
	for _, b := range g.Order {
		assigned := map[*ir.Slot]bool{}
		for slot := range in[b] {
			assigned[slot] = true
		}

		for _, st := range b.Stmts {
			for _, slot := range readsOfSlots(st, nil, slots) {
				if !assigned[slot] {
					found[slot] = true
				}
			}

			if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) && slots[a.To.Slot] {
				assigned[a.To.Slot] = true
			}
		}

		for _, slot := range readsOfSlots(nil, b.End, slots) {
			if !assigned[slot] {
				found[slot] = true
			}
		}
	}

	return found
}

// eachCondStmt calls f on the statements a block's terminator runs before
// its test (a comparison's Before), where flatten.go hasn't run.
func eachCondStmt(t ir.Terminator, f func(ir.Stmt)) {
	branch, ok := t.(*ir.Branch)
	if !ok {
		return
	}

	// eachStmt goes through a When's condition; a When with no
	// statements of its own carries the branch's.
	eachStmt([]ir.Stmt{&ir.When{If: branch.If}}, func(st ir.Stmt) {
		if w, ok := st.(*ir.When); ok && w.If == branch.If {
			return
		}

		f(st)
	})
}

// narrowCandidates are the routine's word and byte slots that may become
// longwords: those every use of which reads or stores the whole slot, in
// its own width, and that nothing outside the routine's statements can
// reach.
func narrowCandidates(r *ir.Routine, s *Storage) map[*ir.Slot]bool {
	isNarrow := func(slot *ir.Slot) bool {
		return slot != nil && (slot.Size == 1 || slot.Size == 2)
	}

	// plainReads counts the places a slot is read whole; wholeLoads,
	// those of them that are loads of the slot's width. The two are equal
	// only if nothing reads the slot any other way (as a string's
	// characters, a bit field, a return's result).
	plainReads, wholeLoads := map[*ir.Slot]int{}, map[*ir.Slot]int{}
	bad := map[*ir.Slot]bool{}
	used := map[*ir.Slot]bool{}

	count := eachRead(func(v ir.Value, m *ir.Mem) {
		if m != nil && isNarrow(m.Slot) {
			used[m.Slot] = true

			if plainSlot(*m) {
				plainReads[m.Slot]++
			} else {
				bad[m.Slot] = true
			}
		}

		if load, ok := v.(*ir.Load); ok && plainSlot(load.From) && isNarrow(load.From.Slot) &&
			int(load.W) == load.From.Slot.Size {
			wholeLoads[load.From.Slot]++
		}
	})

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			count.stmt(st)
			checkNarrowWrites(st, s, bad, used)
		}

		count.term(b.End)
	}

	for slot := range touchedInCondition(r, s) {
		bad[slot] = true
	}

	narrow := map[*ir.Slot]bool{}

	for _, slot := range r.Slots {
		switch {
		case !isNarrow(slot) || !used[slot] || bad[slot] || plainReads[slot] != wholeLoads[slot],
			slot.Kind != ir.Variable && slot.Kind != ir.Temporary && slot.Kind != ir.Control,
			slot.Indirect || slot.Described != nil,
			s.sum.taken[slot] || s.sum.escaped[slot] || s.reachedByNested(slot),
			s.sum.givenWritten(slot),
			s.sum.wholeVariables && slot.Sym != nil:
			continue
		}

		narrow[slot] = true
	}

	return narrow
}

// checkNarrowWrites marks bad each word or byte slot a statement writes
// other than by an assignment of the whole of it, of a value of its
// width. (checkWrites is the same test of longwords.)
func checkNarrowWrites(st ir.Stmt, s *Storage, bad, used map[*ir.Slot]bool) {
	ok := map[*ir.Slot]bool{}

	eachStmt([]ir.Stmt{st}, func(st ir.Stmt) {
		if x, isAssign := st.(*ir.Assign); isAssign && plainSlot(x.To) && int(x.Value.Width()) == x.To.Slot.Size {
			ok[x.To.Slot] = true
		}
	})

	for _, p := range s.StmtEffects(st).Writes {
		if p.Kind != InFrame || p.Slot == nil {
			continue
		}

		used[p.Slot] = true

		if !ok[p.Slot] || p.Whole || p.Offset != 0 || p.Size != p.Slot.Size {
			bad[p.Slot] = true
		}
	}
}
