package opt

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Common values: a value computed in one block and again in another,
// computed once.
//
// # The idea
//
// cse.go finds a value that one block computes twice. A block is a run
// of statements with no branch in it, so cse.go stops at every IF and at
// every loop's edge:
//
//	IF BOARD(ROW + COL) = 0 THEN DO;
//	    BOARD(ROW + COL) = 1;
//	    COUNT(ROW + COL) = COUNT(ROW + COL) + 1;
//	END;
//
// The test is in one block and the DO group in another. ROW + COL is
// computed in the test, and again in the group, where cse.go finds its
// three uses but can't know that the value is already there from the
// test. This pass can: nothing between the test and the group changes
// ROW or COL, whichever way control went.
//
//	$G1 = ROW + COL
//	IF BOARD($G1) = 0 THEN DO;
//	    BOARD($G1) = 1;
//	    COUNT($G1) = COUNT($G1) + 1;
//	END;
//
// # When a value is still there
//
// A value is "available" at a point if, on every path from the
// routine's entry to that point, it was computed, and nothing it reads
// was changed afterwards. Every path: if one way to the point computed
// ROW + COL and another didn't, the value isn't there to be reused.
//
// It is found block by block, as forward.go's facts are. For each block:
//
//   - made: the values it computes and leaves intact at its end;
//   - lost: the values that something in it may change an operand of (a
//     store into a slot the value reads, a call that may touch one, or
//     for a slot an ON-unit can see, anything that can raise a
//     condition: cse.go's rule, changesAny).
//
// What is available at a block's end is what it made, and what was
// available at its top that it didn't lose. What is available at its
// top is what is available at the end of every block that leads to it;
// nothing, at a place the routine is entered (its first block, an ENTRY
// statement's, a label reached by a GOTO from outside). Loops make the
// blocks depend on one another, so the answer is found by rounds: every
// value is supposed available everywhere but at the entries, and each
// round takes away what some block shows isn't, until a round takes
// nothing away. (Compiler texts call this "available expressions".)
//
// # What is done with it
//
// A value some use of which finds it available gets a temporary, $Gn.
// Then every computation of it in the routine is one of two things:
//
//   - the value is available there: the computation becomes a read of
//     the temporary;
//   - it isn't: the value is computed there into the temporary, just
//     before the statement, and the statement reads the temporary.
//
// So wherever the value is available, the temporary holds it: each of
// the computations that made it available stored it there. No
// computation is ever added to a path that didn't have it, and none is
// moved, so a division or an overflow happens exactly where and when it
// did, or (a second one, reused) not at all: two uses of a value that
// can raise a condition raise it once. Decision 6 of
// docs/planning/PHASE-131 - PLI optimizer.md allows that.
//
// The largest values are taken first. ROW * 8 + COL is one value and
// ROW * 8 inside it another; replacing the larger leaves the smaller
// only where the larger is computed, and the pass goes round again for
// what is still repeated.
//
// # What is left alone
//
// A value in the right-hand side of an & or an | of a test, where it
// isn't available: the right side is looked at only if the left side
// didn't settle the test, so "just before the statement" would compute
// it on ways that never did (IF N ^= 0 & 100 / N > 3: cse.go's
// guardedValues). It is computed where it stands, into no temporary.
//
// A variable's own step, I = I + 1, even if I + 1 is computed elsewhere
// too (a subscript A(I + 1), say). Written as I = $G1 the statement
// would no longer look like a step to the passes and the code generator
// that close a loop with AOBLEQ and reduce its subscripts, and a loop is
// where it matters.
//
// A value this pass works on is cse.go's: FIXED BINARY operations on
// constants and loads of the routine's own slots. And one kind more,
// below.
//
// # Storage reached through an address, within one statement
//
//	Y = MAX(X, 0) + X * X;           (X a parameter)
//
// reads the same storage several times. This is storage an address
// reaches: a parameter's argument, a BASED variable, STATIC or EXTERNAL
// data. The rule for such storage (Decision 1 of
// docs/planning/PHASE-205 - PLI performance.md, from the author's
// answer 3 of Phase 131) is that it is never held in a register from
// one statement to the next, nor read once for a loop: something the
// routine doesn't see, an AST routine say, may change it at any time,
// and the program is entitled to find the change the next time it
// looks. The same answer allows one thing: within a single statement,
// the storage may be read once.
//
// So a load through an address is a value here too, and a value that
// reads such storage is lost
//
//   - at every statement boundary (a source line's mark), and at the
//     top of every block: it is never available from one block to the
//     next;
//   - at any call, at anything that can raise a condition (an ON-unit
//     may store anywhere), and at any store that might be into the same
//     storage (Storage.Touches).
//
// What is left is the reads one statement makes of one piece of storage
// in one block, with nothing in between that could change it. cse.go
// and invariant.go know nothing of these values, and must not: one
// works across the statements of a block, the other moves values out of
// loops.
//
// It is done only where the storage is read three times or more.
// Reading it once costs an instruction, the load into the temporary,
// and each read after the first saves one memory reference (the address
// is in a register already: registers.go's "Addresses"). With two reads
// that is an instruction for a reference at best, and measured on PCALC
// it was two instructions for each reference saved. Three reads are
// rare; this is here for the statement that has them.
//
// Whether a temporary is worth having is the register allocator's to
// say (registers.go): one that gets a register costs nothing to read.

// CommonValues is the pass.
func CommonValues(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 || !flat(r) {
		return
	}

	// Each round takes the largest repeated values; the next, what is
	// repeated inside them. Values are a few operations deep.
	for range 6 {
		if !commonAcross(r, s) {
			return
		}
	}
}

// mostValues is how many different values one round follows: enough for
// any routine a person writes, and a bound on the work for one a program
// writes.
const mostValues = 512

// commonAcross does one round, and reports whether it changed anything.
func commonAcross(r *ir.Routine, s *Storage) bool {
	g := NewGraph(r)

	// Every value some statement computes, with where. places are the
	// storage it reads through addresses, if any (the file's comment,
	// "Storage reached through an address").
	type value struct {
		key    string
		size   int
		slots  []*ir.Slot
		places []Place
		blocks map[*ir.Block]bool

		// twice is set if one statement computes the value more than
		// once, and thrice if the statements of one block, between two
		// source line marks, compute it three times or more. (They
		// matter only for a value that reads through an address: cse.go
		// has already dealt with the others inside a block.)
		twice, thrice bool
	}

	found := map[string]*value{}

	// uses are the values a statement (or with i the number of
	// statements, the terminator) computes, in the order first met, each
	// once. sometimes says that the statement computes the value only
	// on some of the ways through it: every place it has in a test is
	// in the right-hand side of an & or an | (cse.go's guardedValues).
	// Such a use may read the value's temporary, if the value is
	// already there; it can't be where the value is computed for the
	// uses after it, and its statement doesn't leave the value
	// available.
	uses := func(b *ir.Block, i int, f func(key string, v ir.Value, sometimes bool)) {
		var (
			st ir.Stmt
			t  ir.Terminator
		)

		if i < len(b.Stmts) {
			st = b.Stmts[i]
		} else {
			t = b.End
		}

		own := stepValue(st)
		guarded := guardedValues(t)

		var (
			keys   []string
			first  = map[string]ir.Value{}
			always = map[string]bool{}
		)

		eachCommonValue(st, t, func(v ir.Value) {
			if v == own {
				return
			}

			key := reachKey(v)

			if first[key] == nil {
				first[key] = v
				keys = append(keys, key)
			}

			if !guarded[v] {
				always[key] = true
			}
		})

		for _, key := range keys {
			f(key, first[key], !always[key])
		}
	}

	for _, b := range g.Order {
		// run counts each value's computations since the last source
		// line mark.
		run := map[string]int{}

		for i := 0; i <= len(b.Stmts); i++ {
			if i < len(b.Stmts) {
				if _, isLine := b.Stmts[i].(*ir.Line); isLine {
					clear(run)
				}
			}

			certain := map[string]bool{}

			uses(b, i, func(key string, v ir.Value, sometimes bool) {
				x := found[key]
				if x == nil {
					x = &value{key: key, size: sizeOf(v), slots: slotsOf(v), places: reachedBy(v), blocks: map[*ir.Block]bool{}}
					found[key] = x
				}

				x.blocks[b] = true
				certain[key] = !sometimes
			})

			// (uses gives each value once for a statement.)
			var (
				st ir.Stmt
				t  ir.Terminator
			)

			if i < len(b.Stmts) {
				st = b.Stmts[i]
			} else {
				t = b.End
			}

			times := map[string]int{}

			eachCommonValue(st, t, func(v ir.Value) {
				key := reachKey(v)
				times[key]++

				x := found[key]
				if x == nil || !certain[key] {
					return
				}

				if times[key] > 1 {
					x.twice = true
				}

				if run[key]++; run[key] >= 3 {
					x.thrice = true
				}
			})
		}
	}

	// Those computed in two blocks or more, and of the values that read
	// through an address, those one statement computes three times: the
	// largest first, and in the keys' order among equals, so that the
	// same program compiles to the same code every time.
	var values []*value

	for _, x := range found {
		reads := len(x.places) > 0

		if !reads && len(x.blocks) >= 2 || reads && x.thrice {
			values = append(values, x)
		}
	}

	if len(values) == 0 {
		return false
	}

	slices.SortFunc(values, func(a, b *value) int {
		if a.size != b.size {
			return b.size - a.size
		}

		return strings.Compare(a.key, b.key)
	})

	if len(values) > mostValues {
		values = values[:mostValues]
	}

	n := len(values)
	number := map[string]int{}
	reading := map[*ir.Slot][]int{}

	// reaching are the values that read storage through an address.
	reaching := newBitset(n)

	for k, x := range values {
		number[x.key] = k

		for _, slot := range x.slots {
			reading[slot] = append(reading[slot], k)
		}

		if len(x.places) > 0 {
			reaching.add(k)
		}
	}

	// The slots in a fixed order (the frame's, then the argument
	// list's).
	var slots []*ir.Slot

	for _, slot := range slices.Concat(r.Slots, r.Params) {
		if len(reading[slot]) > 0 {
			slots = append(slots, slot)
		}
	}

	// lostAt are the values a statement or a terminator loses: those
	// that read a slot it may change.
	lostAt := func(e Effects) bitset {
		lost := newBitset(n)

		if len(e.Writes) == 0 && len(e.Calls) == 0 && !e.Raises {
			return lost
		}

		for _, slot := range slots {
			if changesAny(s, e, []*ir.Slot{slot}) {
				for _, k := range reading[slot] {
					lost.add(k)
				}
			}
		}

		// Storage an address reaches: any call, anything that can
		// raise, any store that may be into it.
		reaching.each(func(k int) {
			if len(e.Calls) > 0 || e.Raises {
				lost.add(k)

				return
			}

			for _, p := range values[k].places {
				if s.Touches(e, p, true) {
					lost.add(k)

					return
				}
			}
		})

		return lost
	}

	loses := map[site]bitset{}

	for _, b := range g.Order {
		for i, st := range b.Stmts {
			loses[site{b, i}] = lostAt(s.StmtEffects(st))

			// A statement ends here, and another begins.
			if _, isLine := st.(*ir.Line); isLine {
				loses[site{b, i}].addAll(reaching)
			}
		}

		loses[site{b, len(b.Stmts)}] = lostAt(s.TermEffects(b.End))
	}

	// through takes avail, the values available at block b's top, to
	// those available at its bottom, calling at (if it isn't nil) for
	// each value a statement computes, with whether it was available
	// there.
	through := func(b *ir.Block, avail bitset, at func(i, k int, was bool)) {
		for i := 0; i <= len(b.Stmts); i++ {
			uses(b, i, func(key string, _ ir.Value, sometimes bool) {
				k, ok := number[key]
				if !ok {
					return
				}

				if at != nil {
					at(i, k, avail.has(k))
				}

				if !sometimes {
					avail.add(k)
				}
			})

			avail.removeAll(loses[site{b, i}])
		}
	}

	// What is available at each block's top: everything, to start with,
	// but at the entries; and of the values that read through an
	// address, nothing at all.
	in := map[*ir.Block]bitset{}

	for _, b := range g.Order {
		in[b] = newBitset(n)

		if !g.IsEntry(b) {
			for k := range n {
				in[b].add(k)
			}
		}

		in[b].removeAll(reaching)
	}

	out := map[*ir.Block]bitset{}

	for changed := true; changed; {
		changed = false

		for _, b := range g.Order {
			if !g.IsEntry(b) {
				for _, p := range g.Preds(b) {
					if o, done := out[p]; done && in[b].keepOnly(o) {
						changed = true
					}
				}
			}

			avail := in[b].clone()
			through(b, avail, nil)

			if old, done := out[b]; !done || !old.same(avail) {
				out[b] = avail
				changed = true
			}
		}
	}

	// The values some computation finds available.
	reused := newBitset(n)

	for _, b := range g.Order {
		through(b, in[b].clone(), func(_, k int, was bool) {
			if was {
				reused.add(k)
			}
		})
	}

	// And a value that reads through an address twice in one statement:
	// the second read finds the first's.
	for k, x := range values {
		if x.twice && len(x.places) > 0 {
			reused.add(k)
		}
	}

	// Of those, the ones not inside another of them: the keys are
	// written with every operation in parentheses, so a value inside
	// another has its key inside the other's.
	var chosen []int

	reused.each(func(k int) {
		inside := false

		reused.each(func(other int) {
			if other != k && len(values[other].key) > len(values[k].key) && strings.Contains(values[other].key, values[k].key) {
				inside = true
			}
		})

		if !inside {
			chosen = append(chosen, k)
		}
	})

	if len(chosen) == 0 {
		return false
	}

	temps := map[int]*ir.Slot{}
	for _, k := range chosen {
		temps[k] = newTemporary(r, "$G", "a value several blocks compute")
	}

	// Each block again: a chosen value that isn't available where a
	// statement computes it is computed into its temporary before the
	// statement, and every computation of it reads the temporary.
	replace := &rewriter{}

	for _, b := range g.Order {
		avail := in[b].clone()

		var list []ir.Stmt

		for i := 0; i <= len(b.Stmts); i++ {
			own := ir.Value(nil)
			if i < len(b.Stmts) {
				own = stepValue(b.Stmts[i])
			}

			// notHere are the chosen values this test computes only
			// some of the time and that aren't available: computed
			// where they stand, as before.
			var notHere map[int]bool

			uses(b, i, func(key string, v ir.Value, sometimes bool) {
				k, ok := number[key]
				if !ok {
					return
				}

				switch {
				case temps[k] == nil || avail.has(k):
				case sometimes:
					if notHere == nil {
						notHere = map[int]bool{}
					}

					notHere[k] = true
				default:
					list = append(list, &ir.Assign{To: ir.Mem{Slot: temps[k]}, Value: ir.CloneValue(v)})
				}

				if !sometimes {
					avail.add(k)
				}
			})

			replace.value = func(v ir.Value) ir.Value {
				if isCommonValue(v) {
					if k, ok := number[reachKey(v)]; ok && temps[k] != nil && !notHere[k] {
						return &ir.Load{From: ir.Mem{Slot: temps[k]}, W: ir.Long}
					}
				}

				return v
			}

			if i < len(b.Stmts) {
				st := b.Stmts[i]

				// (A variable's own step keeps its shape: what is
				// inside the step's value is replaced, not the value.)
				if a, ok := st.(*ir.Assign); ok && own != nil {
					held := *replace
					held.value = func(v ir.Value) ir.Value {
						if v == own {
							return v
						}

						return replace.value(v)
					}

					held.stmt(a)
				} else {
					replace.stmt(st)
				}

				list = append(list, st)
			} else {
				replace.term(b.End)
			}

			avail.removeAll(loses[site{b, i}])
		}

		b.Stmts = list
	}

	return true
}

// reachKey is exprKey for this pass: the same key for a value exprKey
// knows, and a key as well for a load through an address or of STATIC
// data, at a fixed place, and for the values computed from such loads.
// A key with such a load in it has an "@" in it, which no key of
// exprKey's has.
func reachKey(v ir.Value) string {
	if key := exprKey(v); key != "" {
		return key
	}

	switch v := v.(type) {
	case *ir.Load:
		m := v.From
		if m.Index != nil || m.Bit != nil || m.Frame != nil || m.Datum != nil {
			return ""
		}

		switch {
		case m.Deferred && m.Slot != nil:
			// Through the address in a slot: named by the slot, as
			// exprKey names it.
			holder := exprKey(&ir.Load{From: ir.Mem{Slot: m.Slot}, W: ir.Long})
			if holder == "" {
				return ""
			}

			return "@" + holder + "+" + strconv.Itoa(m.Offset) + "." + strconv.Itoa(int(v.W))

		case m.Static != nil && m.Slot == nil:
			return "@S:" + m.Static.Name + "+" + strconv.Itoa(m.Offset) + "." + strconv.Itoa(int(v.W))
		}

	case *ir.Op:
		l, r := reachKey(v.Left), ""
		if v.Right != nil {
			r = reachKey(v.Right)
		}

		if l == "" || (v.Right != nil && r == "") {
			return ""
		}

		return "(" + v.Kind.String() + " " + l + " " + r + ")"

	case *ir.Convert:
		if x := reachKey(v.From); x != "" {
			return "(cvt" + strconv.Itoa(int(v.To)) + " " + x + ")"
		}
	}

	return ""
}

// isCommonValue reports whether a value is one this pass may give a
// temporary: cse.go's computations, the computations on what an address
// reaches, and a longword load of what an address reaches by itself (its
// temporary saves the reads after the first).
func isCommonValue(v ir.Value) bool {
	if v.Width() != ir.Long {
		return false
	}

	switch v.(type) {
	case *ir.Op, *ir.Convert:
		return reachKey(v) != ""
	case *ir.Load:
		return strings.HasPrefix(reachKey(v), "@")
	}

	return false
}

// eachCommonValue calls f on each such value a statement or a terminator
// reads, at every depth.
func eachCommonValue(st ir.Stmt, t ir.Terminator, f func(ir.Value)) {
	rw := &rewriter{value: func(v ir.Value) ir.Value {
		if isCommonValue(v) {
			f(v)
		}

		return v
	}}

	if st != nil {
		rw.stmt(st)
	} else {
		rw.term(t)
	}
}

// reachedBy are the places a value reads through addresses and in STATIC
// data: nil for a value of the routine's own slots only.
func reachedBy(v ir.Value) []Place {
	var places []Place

	(&rewriter{value: func(x ir.Value) ir.Value {
		if load, ok := x.(*ir.Load); ok && strings.HasPrefix(reachKey(load), "@") {
			places = append(places, placeOf(load.From, int(load.W)))
		}

		return x
	}}).val(ir.CloneValue(v))

	return places
}

// stepValue is the value a statement assigns, if the statement is a
// variable's own step: X = X + something, the variable read by the value
// it is given. nil for any other statement.
func stepValue(st ir.Stmt) ir.Value {
	a, ok := st.(*ir.Assign)
	if !ok || !plainSlot(a.To) || !isCommonValue(a.Value) {
		return nil
	}

	if slices.Contains(slotsOf(a.Value), a.To.Slot) {
		return a.Value
	}

	return nil
}
