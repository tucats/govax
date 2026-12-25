package opt

import "github.com/tucats/govax/internal/pli/ir"

// Confined slots: a variable passed by reference that still gets a
// register.
//
// # The idea
//
// PL/I passes arguments by reference: the call is given each argument's
// address.
//
//	DO I = 1 TO N;
//	    TOTAL = TOTAL + I;
//	    IF TOTAL > LIMIT THEN CALL TRIM(TOTAL);
//	END;
//
// Once TOTAL's address has been given away, the optimizer must ask who
// has it. Whoever does can read or change TOTAL at any time, so TOTAL
// has to be in memory whenever that might happen; the cautious answer,
// "anyone, always", keeps it in the frame for the whole routine, at a
// memory reference for every use. That is the answer for an address
// given to a routine the compiler can't see (an external procedure, a
// system service), and it is the rule for storage an AST routine might
// reach (Decision 1 of docs/planning/PHASE-205 - PLI performance.md).
//
// But TRIM is a procedure of this compilation, and the compiler can read
// it:
//
//	TRIM: PROCEDURE(X);
//	    DECLARE X FIXED BINARY(31);
//	    X = X / 2;
//	END TRIM;
//
// TRIM loads and stores through its parameter and does nothing else with
// it. It doesn't save the address anywhere, so when TRIM returns, nobody
// has TOTAL's address any more. The address was confined to the call.
// (Decision 2.) Then TOTAL can live in a register, as long as
//
//   - its value is put in its frame slot before each call of TRIM, where
//     TRIM will look for it;
//   - and it is read back from the frame slot after the call, since TRIM
//     may have changed it (not needed after a procedure that only reads
//     through its parameter).
//
// The register allocator already does exactly this for a variable given
// to PLIGRTL, the PL/I run-time library, in a PUT or GET statement (the
// "home" of registers.go). This file finds the variables and the calls;
// the allocator treats them the same way.
//
// # When a procedure confines its argument
//
// Argument n of procedure Q is confined if Q's code uses the address it
// is given only in these ways:
//
//   - to load or store what it points to (X = X / 2);
//   - as an argument, itself, of a call of another procedure of the
//     compilation that confines that argument, or of a PLIGRTL routine
//     (which keeps an address only while a statement's own calls go on);
//   - in a descriptor that goes only to PLIGRTL (PUT LIST(X)).
//
// Anything else, and the address may have gone somewhere: assigned to a
// POINTER, compared, added to, returned, handed to an external routine,
// read by a nested procedure through the static link. The test is made
// on Q's code as the passes have left it, so it is asked again before
// each pass, with the rest of the Summary.
//
// Where the address is in Q: lowering copies each argument's address
// from the argument list into a slot of Q's frame at entry (X = arg1),
// and reaches the argument through that slot; the linkage pass later
// takes the copy away and reads the argument list itself (a slot with
// ir.Slot.Arg set). Either slot is the address's holder here. The test
// insists that the holder is never changed and never read except to
// reach the argument or pass it on.
//
// Procedures may pass arguments on to one another, and to themselves, so
// the answers depend on each other. They are found by starting from
// what each procedure's own code shows and making each answer as bad as
// the worst of the procedures its argument is passed on to, until
// nothing changes.
//
// # What the rest of the optimizer is told
//
// A confined slot is not "taken" (Summary.taken): nothing reaches it
// through a pointer, and no call touches it but a call of a procedure it
// is given to (Storage.CallTouches). That is true of every statement of
// the routine, including its own stores through its parameters: a
// parameter's address was made before this activation's frame existed,
// so it can't be the address of one of this activation's slots.
//
// A procedure with ENTRY statements has more than one argument list
// layout, and confines nothing.

// confinement is what a procedure of the compilation may do through an
// address it is given.
type confinement uint8

const (
	// unconfined: the address may go anywhere. (The zero value, so that
	// a slot or a procedure with no entry in a map is unconfined.)
	unconfined confinement = iota

	// confinedRead: the procedure only reads through the address, while
	// it runs.
	confinedRead

	// confinedWrite: it may also store through it, while it runs.
	confinedWrite
)

// worst is the worse of two answers: unconfined if either is, else
// confinedWrite if either is.
func (c confinement) worst(d confinement) confinement {
	if c == unconfined || d == unconfined {
		return unconfined
	}

	return max(c, d)
}

// givenArg is a slot's address given to a procedure of the compilation
// as its nth argument, n from 1.
type givenArg struct {
	slot   *ir.Slot
	callee *ir.Routine
	n      int
}

// passedOn is an argument a procedure passes on, unchanged or as the
// address of a part of it, as argument n of callee.
type passedOn struct {
	callee *ir.Routine
	n      int
}

// argumentUse is what one procedure's own code does with one of its
// arguments' addresses: the worst of its own uses, and the arguments of
// other procedures it passes the address on as.
type argumentUse struct {
	own    confinement
	passed []passedOn
}

// settleGiven decides, for every address of a slot given to a procedure
// of the compilation, whether the slot is confined or taken, and sets
// Summary.confined and Summary.taken. The descriptor sets are
// Summarize's: the descriptor slots that go to PLIGRTL, those that go
// anywhere else, and those PLIGRTL may store through.
func (s *Summary) settleGiven(prog *ir.Program, given []givenArg, descToRTL, descOut, descToWriter map[*ir.Slot]bool) {
	if len(given) == 0 {
		return
	}

	// A holder (the file's comment) must be a slot nothing else can
	// reach: not named by another routine through the static link, and
	// its own address not given to anything.
	shared := map[*ir.Slot]bool{}

	for _, reached := range s.reaches {
		for slot := range reached {
			shared[slot] = true
		}
	}

	for _, g := range given {
		shared[g.slot] = true
	}

	for slot := range s.taken {
		shared[slot] = true
	}

	for slot := range s.rtl {
		shared[slot] = true
	}

	// Each procedure's own uses of its arguments. A procedure not here
	// confines nothing.
	uses := map[*ir.Routine]map[int]*argumentUse{}

	for _, q := range prog.Routines {
		if len(q.Entries) == 0 && len(q.Blocks) > 0 {
			uses[q] = s.argumentUses(q, shared, descToRTL, descOut, descToWriter)
		}
	}

	// answer is the present answer for argument n of q. An argument the
	// procedure's code never mentions is one it can do nothing with.
	answer := func(q *ir.Routine, n int) confinement {
		of, ok := uses[q]
		if !ok {
			return unconfined
		}

		if use := of[n]; use != nil {
			return use.own
		}

		return confinedRead
	}

	// To their end: an argument passed on is no better than where it
	// goes. Answers only get worse, and there are three, so this ends.
	for changed := true; changed; {
		changed = false

		for _, q := range prog.Routines {
			for _, use := range uses[q] {
				for _, p := range use.passed {
					if to := use.own.worst(answer(p.callee, p.n)); to != use.own {
						use.own = to
						changed = true
					}
				}
			}
		}
	}

	// A slot is confined only if every procedure it is given to confines
	// it, and nothing else took its address.
	for _, g := range given {
		if answer(g.callee, g.n) == unconfined {
			s.taken[g.slot] = true
		}
	}

	for _, g := range given {
		if s.taken[g.slot] {
			continue
		}

		if s.confined[g.slot] == nil {
			s.confined[g.slot] = map[*ir.Routine]confinement{}
		}

		was, seen := s.confined[g.slot][g.callee]
		now := answer(g.callee, g.n)

		if seen {
			now = now.worst(was)
		}

		s.confined[g.slot][g.callee] = now
	}
}

// argumentUses are what routine q's own code does with each of its
// arguments' addresses, by the argument's number. An argument with no
// entry isn't mentioned by the code at all.
func (s *Summary) argumentUses(q *ir.Routine, shared, descToRTL, descOut, descToWriter map[*ir.Slot]bool) map[int]*argumentUse {
	uses := map[int]*argumentUse{}

	use := func(n int) *argumentUse {
		if uses[n] == nil {
			uses[n] = &argumentUse{own: confinedRead}
		}

		return uses[n]
	}

	// The holders: a slot of the argument list (the linkage pass's), or
	// a frame slot given the argument's address at entry.
	holder := map[*ir.Slot]int{}
	copies := map[*ir.Slot]int{}

	for _, slot := range q.Params {
		if slot.Arg != 0 {
			holder[slot] = slot.Arg
		}
	}

	for _, b := range q.Blocks {
		for _, st := range b.Stmts {
			a, ok := st.(*ir.Assign)
			if !ok || !plainSlot(a.To) {
				continue
			}

			if arg, ok := a.Value.(*ir.Arg); ok && a.To.Slot.Size == 4 && a.To.Slot.Arg == 0 {
				holder[a.To.Slot] = arg.N
				copies[a.To.Slot]++
			}
		}
	}

	// How the code mentions each holder and each argument: counted
	// first, judged after.
	var (
		args    = map[int]int{}      // ir.Arg values, by argument
		plain   = map[*ir.Slot]int{} // reads of the holder itself, the address as a value
		address = map[*ir.Slot]int{} // addresses of what the holder points to, or of a part of it
		allowed = map[*ir.Slot]int{} // those of them that go where an address may
		writes  = map[*ir.Slot]int{} // stores into the holder
		bad     = map[*ir.Slot]bool{}
	)

	count := &rewriter{
		inner: true,
		value: func(v ir.Value) ir.Value {
			switch v := v.(type) {
			case *ir.Arg:
				args[v.N]++
			case *ir.Addr:
				if _, ok := holder[v.Of.Slot]; ok {
					if v.Of.Deferred && v.Of.Frame == nil {
						address[v.Of.Slot]++
					} else {
						bad[v.Of.Slot] = true
					}
				}
			}

			return v
		},
		mem: func(m ir.Mem) ir.Mem {
			if _, ok := holder[m.Slot]; ok {
				switch {
				case m.Frame != nil:
					bad[m.Slot] = true
				case !m.Deferred:
					plain[m.Slot]++
				}
			}

			return m
		},
	}

	st := &Storage{r: q, sum: s}

	// level is what a callee named so does with an address, and the
	// procedure it is if the compilation has it.
	passTo := func(slot *ir.Slot, name string, n int) {
		switch callee := s.byName[name]; {
		case callee != nil:
			u := use(holder[slot])
			u.passed = append(u.passed, passedOn{callee, n})
		case (Callee{Name: name}).rtl():
			if !onlyReads(name) {
				u := use(holder[slot])
				u.own = u.own.worst(confinedWrite)
			}
		default:
			// A routine the compilation doesn't have.
			bad[slot] = true
		}

		allowed[slot]++
	}

	for _, b := range q.Blocks {
		for _, stmt := range b.Stmts {
			count.stmt(stmt)

			effects := st.StmtEffects(stmt)

			for _, p := range effects.Writes {
				switch {
				case p.Kind == InFrame && p.Slot != nil:
					if _, ok := holder[p.Slot]; ok {
						writes[p.Slot]++
					}
				case p.Kind == Anywhere && p.Through != nil:
					if n, ok := holder[p.Through]; ok {
						u := use(n)
						u.own = u.own.worst(confinedWrite)
					}
				}
			}

			eachStmt([]ir.Stmt{stmt}, func(stmt ir.Stmt) {
				switch x := stmt.(type) {
				case *ir.Call:
					if x.Via != nil {
						return
					}

					for i, a := range x.Args {
						if addr, ok := a.(*ir.Addr); ok && addr.Of.Deferred && addr.Of.Frame == nil {
							if _, ok := holder[addr.Of.Slot]; ok {
								passTo(addr.Of.Slot, x.Routine, i+1)
							}
						}
					}

				case *ir.Assign:
					// Into a descriptor that only PLIGRTL is given.
					addr, ok := x.Value.(*ir.Addr)
					d := x.To.Slot

					if !ok || !addr.Of.Deferred || addr.Of.Frame != nil || d == nil || d.Kind != ir.DescriptorSlot || x.To.Deferred {
						return
					}

					slot := addr.Of.Slot
					if _, ok := holder[slot]; !ok || !descToRTL[d] || descOut[d] || s.taken[d] {
						return
					}

					allowed[slot]++

					if descToWriter[d] {
						u := use(holder[slot])
						u.own = u.own.worst(confinedWrite)
					}
				}
			})
		}

		count.term(b.End)

		for _, p := range st.TermEffects(b.End).Writes {
			if p.Kind == Anywhere && p.Through != nil {
				if n, ok := holder[p.Through]; ok {
					u := use(n)
					u.own = u.own.worst(confinedWrite)
				}
			}
		}
	}

	// The judgment. An argument is confined only if it has one holder,
	// the holder is nothing but a holder, and every mention of the
	// argument was one of the allowed kinds.
	holders := map[int]int{}
	for _, n := range holder {
		holders[n]++
	}

	for slot, n := range holder {
		wantWrites, wantArgs := copies[slot], copies[slot]

		switch {
		case holders[n] != 1 || copies[slot] > 1,
			bad[slot] || shared[slot] || slot.Kind == ir.DescriptorSlot,
			writes[slot] != wantWrites || args[n] != wantArgs,
			plain[slot] != 0 || address[slot] != allowed[slot]:
			use(n).own = unconfined
		default:
			// (An argument nothing was found to do with is read at
			// worst.)
			use(n)
		}
	}

	// An argument's address read with no holder at all.
	for n, mentions := range args {
		if mentions > 0 && holders[n] == 0 {
			use(n).own = unconfined
		}
	}

	return uses
}

// given reports whether a slot's address goes to calls that touch the
// slot only while they run: PLIGRTL's, or those of procedures the slot
// is confined to. Such a slot may be a register cell with its frame slot
// kept as its home (registers.go), but other code reads and writes it
// through its address, so it isn't only what the routine's statements
// say it is.
func (s *Summary) given(slot *ir.Slot) bool {
	return s.rtl[slot] || len(s.confined[slot]) > 0
}

// givenWritten reports whether some call a slot's address goes to may
// store through it.
func (s *Summary) givenWritten(slot *ir.Slot) bool {
	if s.rtlWritten[slot] {
		return true
	}

	for _, level := range s.confined[slot] {
		if level == confinedWrite {
			return true
		}
	}

	return false
}
