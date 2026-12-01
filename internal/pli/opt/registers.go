package opt

import (
	"slices"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Registers: the longwords a routine uses most kept in R6 to R11.
//
// The code generator computes expressions in R0 to R5, which MOVC3, CMPC3,
// and the packed decimal instructions also change; R6 to R11 it never
// uses (Decision 2 of docs/planning/PHASE-131 - PLI optimizer.md). A
// slot given one of them is a register cell (ir.Slot.Register) for the
// routine's whole run: every load and store of the slot is the register,
// and a place reached through it (a pointer kept in a register) is (Rn).
// The routine's entry mask names the register, so a CALLS gives it back
// to the caller, and a call the routine makes gives it back to the
// routine: a value in R6 lives across calls.
//
//	DO I = 1 TO 40;
//	    DO J = 1 TO 40;
//	        DO K = 1 TO 40;
//	            C(I, J) = C(I, J) + A(I, K) * B(K, J);
//
// After the passes before it, the inner loop reads K, J, and the two
// invariants ($H1 = I*40, $H2 = I*40 + J) from the frame on each trip;
// with them in registers, it reads none of them:
//
//	T.$3:   ADDL3   R9,R10,R0
//	        MULL3   R10,#40,R1
//	        ...
//	        AOBLEQ  #40,R10,T.$3
//
// # Which slots
//
// A slot may be a register cell only if everything that reads or changes
// it is the routine's own code, as a longword: a variable or temporary of
// the routine's frame, four bytes, read only by longword loads of the
// whole of it or as the address of a place through it, and written only
// by longword stores of the whole of it. Not one whose address goes
// anywhere (answer 3's escaping storage), one an ON-unit can see, one a
// nested routine reaches through the static link, or the frame's link
// and ON-unit slots, which the condition handler reads from the frame.
//
// One whose address goes only to GOVAX$PLIRTL (a PUT LIST item: its
// descriptor's address) may still be a register cell: its frame slot
// stays as its home, written from the register before each statement that
// calls a PLIG$ routine, and read back after it unless the routine only
// reads (PUT's), so that the RTL sees and changes the home.
//
// Of the slots that may be, the ones used most get the six registers: each
// load or store counts 8 for each loop it is in, so a loop's variables
// come first. A slot used in no loop gets none, since a register in place
// of a frame operand saves a memory reference but no instruction; and one
// whose home must be written and read back around PLIG$ calls gets one
// only if its uses outweigh those copies four to one.

// numCells is how many register cells there are, R6 to R11.
const numCells = 6

// firstCell is the first of them.
const firstCell = 6

// Registers is the pass.
func Registers(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 {
		return
	}

	weights := cellCandidates(r, s)
	if len(weights) == 0 {
		return
	}

	syncs := syncCosts(r, s)

	var chosen []*ir.Slot
	for slot, w := range weights {
		if w >= 8 && 4*syncs[slot] < w {
			chosen = append(chosen, slot)
		}
	}

	sort.Slice(chosen, func(i, j int) bool {
		if weights[chosen[i]] != weights[chosen[j]] {
			return weights[chosen[i]] > weights[chosen[j]]
		}

		return chosen[i].Offset > chosen[j].Offset
	})

	if len(chosen) > numCells {
		chosen = chosen[:numCells]
	}

	for i, home := range chosen {
		cell := &ir.Slot{Name: home.Name, Kind: home.Kind, Size: 4, Sym: home.Sym, Note: home.Note, Routine: r, Register: firstCell + i}
		r.Registers = append(r.Registers, cell)
		moveToCell(r, home, cell)

		if s.sum.rtl[home] {
			syncHome(r, s, home, cell)
		}
	}
}

// cellCandidates are the slots that may be register cells, with their
// weights.
func cellCandidates(r *ir.Routine, s *Storage) map[*ir.Slot]int {
	plainReads, longLoads := map[*ir.Slot]int{}, map[*ir.Slot]int{}
	bad := map[*ir.Slot]bool{}
	weight := map[*ir.Slot]int{}

	g := NewGraph(r)

	for _, b := range r.Blocks {
		w := 1
		if l := g.LoopOf(b); l != nil {
			for range l.Depth {
				w *= 8
			}
		}

		count := eachRead(func(v ir.Value, m *ir.Mem) {
			if m != nil && m.Slot != nil {
				switch {
				case m.Frame != nil:
					bad[m.Slot] = true
				case m.Deferred:
					weight[m.Slot] += w
				case m.Index == nil && m.Bit == nil && m.Offset == 0:
					plainReads[m.Slot]++
					weight[m.Slot] += w
				default:
					bad[m.Slot] = true
				}
			}

			if load, ok := v.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
				longLoads[load.From.Slot]++
			}
		})

		for _, st := range b.Stmts {
			count.stmt(st)
			checkWrites(st, s, bad, weight, w)
		}

		count.term(b.End)
	}

	// A home GOVAX$PLIRTL may touch from inside a branch's condition
	// can't be written and read back around the call (syncHome works on
	// statements): its slot stays in memory.
	for _, b := range r.Blocks {
		for _, c := range s.TermEffects(b.End).Calls {
			for _, slot := range r.Slots {
				if s.sum.rtl[slot] && c.rtl() && s.CallTouches(c, whole(slot)) {
					bad[slot] = true
				}
			}
		}
	}

	candidates := map[*ir.Slot]int{}

	for _, slot := range r.Slots {
		switch {
		case slot.Size != 4 || bad[slot] || plainReads[slot] != longLoads[slot],
			slot.Kind != ir.Variable && slot.Kind != ir.Temporary && slot.Kind != ir.Control,
			slot == r.Link || slot == r.ArgList || slot == r.OnTable,
			s.sum.taken[slot] || s.sum.escaped[slot] || s.reachedByNested(slot):
			continue
		}

		if weight[slot] > 0 {
			candidates[slot] = weight[slot]
		}
	}

	return candidates
}

// checkWrites marks bad each slot a statement writes other than by a
// longword store of the whole of it, and weighs the stores.
func checkWrites(st ir.Stmt, s *Storage, bad map[*ir.Slot]bool, weight map[*ir.Slot]int, w int) {
	ok := map[*ir.Slot]bool{}

	var whole func(ir.Stmt)

	whole = func(st ir.Stmt) {
		switch x := st.(type) {
		case *ir.Assign:
			if plainSlot(x.To) && x.Value.Width() == ir.Long {
				ok[x.To.Slot] = true
			}
		case *ir.Call:
			if x.Result != nil && plainSlot(*x.Result) && !x.Quad {
				ok[x.Result.Slot] = true
			}
		case *ir.PackedToLong:
			if plainSlot(x.To) {
				ok[x.To.Slot] = true
			}
		case *ir.FloatToLong:
			if plainSlot(x.To) {
				ok[x.To.Slot] = true
			}
		case *ir.When:
			for _, y := range x.Then {
				whole(y)
			}

			for _, y := range x.Else {
				whole(y)
			}
		}
	}

	whole(st)

	for _, p := range s.StmtEffects(st).Writes {
		if p.Kind != InFrame || p.Slot == nil {
			continue
		}

		if !ok[p.Slot] || p.Whole || p.Offset != 0 || p.Size != 4 {
			bad[p.Slot] = true
		}

		weight[p.Slot] += w
	}
}

// moveToCell makes every reference to home, but taking its address, one
// to cell.
func moveToCell(r *ir.Routine, home, cell *ir.Slot) {
	rw := &rewriter{inner: true, writes: true, mem: func(m ir.Mem) ir.Mem {
		if m.Slot == home && m.Frame == nil {
			m.Slot = cell
		}

		return m
	}}

	for _, b := range r.Blocks {
		rw.stmts(b.Stmts)
		rw.term(b.End)
	}
}

// syncHome writes a register cell's home from the cell before each
// statement that calls a GOVAX$PLIRTL routine, which may read the home,
// and reads it back after, unless the routine only reads.
func syncHome(r *ir.Routine, s *Storage, home, cell *ir.Slot) {
	store := func() ir.Stmt {
		return &ir.Assign{To: ir.Mem{Slot: home}, Value: &ir.Load{From: ir.Mem{Slot: cell}, W: ir.Long}}
	}

	load := func() ir.Stmt {
		return &ir.Assign{To: ir.Mem{Slot: cell}, Value: &ir.Load{From: ir.Mem{Slot: home}, W: ir.Long}}
	}

	for _, b := range r.Blocks {
		var out []ir.Stmt

		// current is whether the home holds the cell's value already: a
		// run of PLIG$ calls (a PUT's IO_BEGIN, IO_PUT, IO_END) needs one
		// store before the first.
		current := false

		for _, st := range b.Stmts {
			e := s.StmtEffects(st)

			touches, writes := false, false

			for _, c := range e.Calls {
				if c.rtl() && s.CallTouches(c, whole(home)) {
					touches = true
					writes = writes || !onlyReads(c.Name)
				}
			}

			// A statement that stores into the cell itself (a call's
			// result) gives it its newest value; the home's is older.
			storesCell := false

			for _, p := range e.Writes {
				if p.Kind == InFrame && p.Slot == cell {
					writes = false
					storesCell = true
				}
			}

			if touches && !current {
				out = append(out, store())
				current = true
			}

			out = append(out, st)

			switch {
			case writes:
				out = append(out, load())
			case storesCell:
				current = false
			}
		}

		b.Stmts = out
	}
}

// onlyReads reports whether a GOVAX$PLIRTL routine changes nothing its
// arguments address but its own state: the stream output routines.
func onlyReads(name string) bool {
	switch name {
	case "PLIG$IO_BEGIN", "PLIG$IO_PUT", "PLIG$IO_END":
		return true
	}

	return strings.HasPrefix(name, "PLIG$PUT_")
}

// cellsOf are the routine's register cells, for tests.
func cellsOf(r *ir.Routine) []string {
	var names []string
	for _, c := range r.Registers {
		names = append(names, c.Name)
	}

	slices.Sort(names)

	return names
}

// syncCosts weighs, for each slot whose address goes to GOVAX$PLIRTL, the
// statements around which a register cell's home would be written and
// read back, by 8 for each loop each is in.
func syncCosts(r *ir.Routine, s *Storage) map[*ir.Slot]int {
	costs := map[*ir.Slot]int{}
	g := NewGraph(r)

	for _, b := range r.Blocks {
		w := 1
		if l := g.LoopOf(b); l != nil {
			for range l.Depth {
				w *= 8
			}
		}

		for _, st := range b.Stmts {
			for _, c := range s.StmtEffects(st).Calls {
				if !c.rtl() {
					continue
				}

				for _, slot := range r.Slots {
					if s.sum.rtl[slot] && s.CallTouches(c, whole(slot)) {
						costs[slot] += w
					}
				}
			}
		}
	}

	return costs
}
