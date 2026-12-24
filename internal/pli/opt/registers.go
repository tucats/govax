package opt

import (
	"slices"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Registers: values kept in registers instead of the frame.
//
// # What the pass is for
//
// As lowered, every variable and every temporary of a PL/I procedure
// lives in its stack frame, and each use of one is a memory reference.
// The VAX has sixteen registers, and an operand in a register costs no
// memory reference at all. This pass decides which values live in which
// registers (a compiler's register allocation).
//
// The code generator computes expressions in R0 to R5, which the
// character and packed decimal instructions also change. R6 to R11 it
// never touches, and a routine's entry mask can name them, which makes
// CALLS save them and RET restore them: so a value in R6 survives any
// call the routine makes, and the routine's caller gets its own R6 back.
// Those six are what this pass gives out.
//
// # Lives, not variables
//
// Phase 131's allocator gave a register to a variable for the whole
// routine, so six variables used them up. But most values are needed for
// a short stretch of a routine: a loop's counter while the loop runs, a
// subscript for one statement. Two values that are never needed at the
// same time can share a register. So the things that get registers here
// are webs (webs.go): one life of a slot, a set of stores and the reads
// that see them. The variable I, used for one loop and then for another,
// is two webs, and each may get any register, or none.
//
// # When two webs can't share: interference
//
// A web is live at a point of the routine if its value may still be read
// later: some path leads from the point to a read of the web without
// passing a store into it first. A register holds one value, so two webs
// that are both live at some point need two registers: they interfere.
//
// Liveness is worked out block by block, backward (liveness, below): what
// is live at a block's bottom is what is live at the top of any block
// after it; going up through the block, a store ends a web's life (above
// the store the old value is of no interest) and a read begins it. Then
// one more walk up each block draws the interferences: at each store,
// the web stored interferes with every other web live just after it.
// (One exception: after X = Y, X and Y hold the same value, so that
// store alone doesn't make them interfere, and they may well share a
// register, which makes the copy an instruction that does nothing and
// goes.)
//
// # Coloring
//
// What is left is a puzzle with a famous name: give each web one of six
// colors (registers) so that no two webs that interfere have the same
// one. The method is Chaitin's, with Briggs's improvement:
//
//   - A web with fewer than six neighbors can always be colored, whatever
//     its neighbors get: at most five colors are taken. So set it aside
//     and forget its interferences; that may leave others with fewer
//     than six. Repeat.
//   - If every web left has six or more, set aside the one that is
//     cheapest to leave in memory for its number of neighbors (it may
//     still get a color: its neighbors may not use all six).
//   - Then take the webs back in the reverse order, giving each the
//     lowest-numbered register none of its neighbors has. A web for which
//     none is left stays in the frame.
//
// "Cheapest" is by what a register would save: each read or store of the
// web is a memory reference saved, counted eight times for each loop it
// is in, since a loop's body runs many times (weigh).
//
// # A register must earn its save
//
// Naming a register in the entry mask costs two memory references on
// every call of the routine: CALLS pushes it and RET pops it. So after
// coloring, the references each register saves are added up, and a
// register that saves no more than it costs is given back: its webs stay
// in the frame. (A loop's variables always earn it; two uses in a
// procedure's straight-line code don't.)
//
// # Which slots
//
// A slot's webs may have registers only if everything that reads or
// changes the slot is the routine's own code, a longword at a time
// (cellCandidates): a variable or temporary of the routine's frame, four
// bytes, not one whose address goes anywhere (the author's answer 3 of
// docs/planning/PHASE-131 - PLI optimizer.md: storage an AST routine
// could reach is never held in a register), one an ON-unit can see, one
// a nested routine reaches through the static link, or the frame's link
// and ON-unit slots, which the condition handler reads from the frame.
//
// # Slots PLIGRTL is given the address of
//
// One exception is allowed in. A variable a PUT or GET statement names
// has its address passed to PLIGRTL (in a descriptor), for the
// length of that statement's calls. Such a slot keeps its place in the
// frame as its home: before a statement that calls PLIGRTL the
// register's value is stored there, and after one that may store
// through the address (GET), the register is loaded from it. To the
// analysis, such a call is a read of the slot, and for GET a store too
// (touches): so a web's life reaches to the PUT that prints it, and GET
// begins a new one.
//
// # Ways in by an unwind
//
// A block a nested routine's GOTO reaches is entered with R6 to R11 as
// they were at the call the GOTO came out of (the unwinding of the stack
// restores them). Nothing in the graph says which call that was, so a
// web that is live at such a block is taken to be live everywhere, and
// so to interfere with every other web: it has one register throughout,
// as under Phase 131's allocator.
//
// # After the pass
//
// A web with a register is a register cell (ir.Slot.Register): a slot
// that isn't in the frame, which the code generator writes as the
// register (R7), or (R7) for a place reached through an address the
// register holds. The routine's Registers list them, for the entry mask
// and the storage map.

// numCells is how many registers the allocator gives out, R6 to R11.
const numCells = 6

// firstCell is the first of them.
const firstCell = 6

// What things cost and save, in the units weigh adds up: half a memory
// reference, so that an instruction can be counted as half of one. The
// author's order of goals is fewer memory references first, then fewer
// instructions.
const (
	// useSaving is what a read or store of a web saves by being in a
	// register: one memory reference, and no instruction.
	useSaving = 2

	// syncCost is what keeping a web's home up costs at each PLIGRTL
	// call: an instruction that stores the register there, or loads it
	// back, which is one more memory reference and one more instruction.
	syncCost = 3

	// saveCost is what naming a register in the entry mask costs each
	// time the routine is called: a memory reference to save it and one
	// to restore it. A register is kept only if its webs save more than
	// twice that, counting each use once: outside loops a use on one
	// side of an IF may not run at all, so the count flatters.
	saveCost = 2 * (2 * useSaving)
)

// Registers is the pass.
func Registers(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 || !flat(r) {
		return
	}

	a := &allocator{r: r, s: s, g: NewGraph(r)}

	if !a.findCandidates() {
		return
	}

	a.liveness()
	a.interferences()
	a.weigh()
	a.color()
	a.rewrite()
}

// bitset is a set of small numbers (webs, by their numbers), a bit each.
type bitset []uint64

func newBitset(n int) bitset    { return make(bitset, (n+63)/64) }
func (b bitset) has(n int) bool { return b[n/64]&(1<<(n%64)) != 0 }
func (b bitset) add(n int)      { b[n/64] |= 1 << (n % 64) }
func (b bitset) remove(n int)   { b[n/64] &^= 1 << (n % 64) }
func (b bitset) addAll(c bitset) {
	for i, w := range c {
		b[i] |= w
	}
}
func (b bitset) same(c bitset) bool { return slices.Equal(b, c) }

// each calls f on each number in the set, in order.
func (b bitset) each(f func(int)) {
	for i, w := range b {
		for ; w != 0; w &= w - 1 {
			n := 0
			for w&(1<<n) == 0 {
				n++
			}

			f(i*64 + n)
		}
	}
}

// allocator is the pass's state for one routine.
type allocator struct {
	r *ir.Routine
	s *Storage
	g *Graph

	// slots are the candidates; synced those of them whose address
	// PLIGRTL is given, which keep a home in the frame.
	slots, synced map[*ir.Slot]bool

	// ws are the candidates' webs; webs those of them that the routine
	// reads or stores, numbered from 0 (number).
	ws     *webSet
	webs   []*web
	number map[*web]int

	// readsAt and storesAt are the webs each statement or terminator
	// reads and stores, by their numbers. A web read through the slot's
	// address (PLIGRTL's read of a home) is in readsAt too.
	readsAt, storesAt map[site][]int

	// liveOut are the webs live at each block's bottom; everywhere those
	// taken to be live at every point (the file's comment, "Ways in by
	// an unwind").
	liveOut    map[*ir.Block]bitset
	everywhere bitset

	// neighbors are each web's interferences; copies the webs each is
	// copied to or from by a plain assignment, which would do well to
	// share its register.
	neighbors []bitset
	copies    [][]int

	// saving is what each web's being in a register saves, in memory
	// references weighted by loops, less what keeping its home costs.
	saving []int

	// register is each web's register, 0 for none.
	register []int
}

// touches is findWebs's touching for the synced slots: a statement that
// calls a PLIGRTL routine reads every slot whose address PLIGRTL may
// hold, and stores into it unless the routine only reads (onlyReads).
func (a *allocator) touches(b *ir.Block, i int) (reads, stores []*ir.Slot) {
	if len(a.synced) == 0 {
		return nil, nil
	}

	touched, written := false, false

	for _, c := range a.s.StmtEffects(b.Stmts[i]).Calls {
		if c.rtl() {
			touched = true
			written = written || !onlyReads(c.Name)
		}
	}

	if !touched {
		return nil, nil
	}

	// In the frame's order, so that the webs come out the same each time.
	for _, slot := range a.r.Slots {
		if a.synced[slot] {
			reads = append(reads, slot)

			if written {
				stores = append(stores, slot)
			}
		}
	}

	return reads, stores
}

// findCandidates finds the candidate slots and their webs, and reports
// whether there are any.
func (a *allocator) findCandidates() bool {
	a.slots, a.synced = map[*ir.Slot]bool{}, map[*ir.Slot]bool{}

	for slot := range cellCandidates(a.r, a.s) {
		a.slots[slot] = true

		if a.s.sum.rtl[slot] {
			a.synced[slot] = true
		}
	}

	if len(a.slots) == 0 {
		return false
	}

	a.ws = findWebs(a.r, a.g, a.slots, a.touches)

	// With /DEBUG's symbols, a variable the program declares is one web,
	// so that it has one register, and (liveness) for the whole routine:
	// the debugger's table says one place for a variable, and the
	// debugger may ask for it at any statement, also one after the
	// program's last use of the value, when its register would otherwise
	// hold something else. The compiler's own temporaries, which the
	// debugger doesn't show, keep their webs.
	if a.s.sum.wholeVariables {
		a.ws.join(func(slot *ir.Slot) bool { return slot.Sym != nil })
	}

	a.number = map[*web]int{}

	for _, w := range a.ws.webs {
		if len(w.reads) > 0 || len(w.stores) > 0 {
			a.number[w] = len(a.webs)
			a.webs = append(a.webs, w)
		}
	}

	a.readsAt, a.storesAt = map[site][]int{}, map[site][]int{}

	for n, w := range a.webs {
		for _, at := range w.reads {
			a.readsAt[at] = append(a.readsAt[at], n)
		}

		for _, at := range w.stores {
			a.storesAt[at] = append(a.storesAt[at], n)
		}
	}

	return len(a.webs) > 0
}

// liveness finds the webs live at each block's bottom.
//
// Going up through a block from the webs live at its bottom: a statement's
// stores take webs out (above the store, the value about to be replaced
// isn't wanted), then its reads put webs in. What that leaves at the
// block's top is live at the bottom of every block that leads to it. As
// with forward.go's facts, a loop makes this circular, so it starts with
// nothing live anywhere and adds, round after round, until nothing is
// added.
func (a *allocator) liveness() {
	n := len(a.webs)
	a.liveOut = map[*ir.Block]bitset{}
	liveIn := map[*ir.Block]bitset{}

	for _, b := range a.g.Order {
		a.liveOut[b], liveIn[b] = newBitset(n), newBitset(n)
	}

	for changed := true; changed; {
		changed = false

		// Bottom up: a block after the blocks it leads to, loops aside,
		// so that most of the work is done in one round.
		for k := len(a.g.Order) - 1; k >= 0; k-- {
			b := a.g.Order[k]
			live := newBitset(n)

			for _, succ := range a.g.Succs(b) {
				live.addAll(liveIn[succ])
			}

			a.liveOut[b] = slices.Clone(live)
			a.up(b, live, nil)

			if !live.same(liveIn[b]) {
				liveIn[b] = live
				changed = true
			}
		}
	}

	// A web live where an unwind comes in is live everywhere.
	a.everywhere = newBitset(n)

	for _, b := range a.g.Order {
		started := b == a.r.Blocks[0] || slices.ContainsFunc(a.r.Entries, func(e *ir.Entry) bool { return e.First == b })

		if a.g.IsEntry(b) && !started {
			a.everywhere.addAll(liveIn[b])
		}
	}

	// And so is a variable's one web under /DEBUG (findCandidates).
	if a.s.sum.wholeVariables {
		for w, x := range a.webs {
			if x.slot.Sym != nil {
				a.everywhere.add(w)
			}
		}
	}
}

// up goes up through block b from live, the webs live at its bottom,
// leaving in live those live at its top. Before each statement's stores
// are taken out, at calls at(i, stored, live): the statement's place, the
// webs it stores, and the webs live just after it.
func (a *allocator) up(b *ir.Block, live bitset, at func(i int, stored []int, live bitset)) {
	for i := len(b.Stmts); i >= 0; i-- {
		here := site{b, i}
		stored := a.storesAt[here]

		if at != nil {
			at(i, stored, live)
		}

		for _, w := range stored {
			live.remove(w)
		}

		for _, w := range a.readsAt[here] {
			live.add(w)
		}
	}
}

// interferences finds which webs can't share a register.
func (a *allocator) interferences() {
	n := len(a.webs)
	a.neighbors = make([]bitset, n)
	a.copies = make([][]int, n)

	for w := range a.neighbors {
		a.neighbors[w] = newBitset(n)
	}

	join := func(x, y int) {
		if x != y {
			a.neighbors[x].add(y)
			a.neighbors[y].add(x)
		}
	}

	for _, b := range a.g.Order {
		a.up(b, slices.Clone(a.liveOut[b]), func(i int, stored []int, live bitset) {
			// X = Y: the web copied from, which the store doesn't make
			// interfere with the web copied to.
			from := -1

			if i < len(b.Stmts) {
				if c, ok := b.Stmts[i].(*ir.Assign); ok && plainSlot(c.To) {
					if load, ok := c.Value.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
						if w := a.ws.read[siteSlot{site{b, i}, load.From.Slot}]; w != nil {
							from = a.number[w]
						}
					}
				}
			}

			for _, x := range stored {
				live.each(func(y int) {
					if y != from {
						join(x, y)
					}
				})

				if from >= 0 && from != x {
					a.copies[x] = append(a.copies[x], from)
					a.copies[from] = append(a.copies[from], x)
				}
			}
		})
	}

	a.everywhere.each(func(x int) {
		for y := range n {
			join(x, y)
		}
	})
}

// weigh finds what each web's register would save.
//
// A read or a store of the web in a block is one memory reference saved
// (useSaving), counted 8 times for each loop the block is in: a guess,
// the usual one, at how often the block runs. Where PLIGRTL reads the
// web's home the register must first be stored there, and where it may
// have stored into the home the register is loaded back: each an
// instruction the frame slot wouldn't need (syncCost).
//
// The costs matter most for a loop's variable that a call in the loop is
// given the address of. In a register it would be stored to its home and
// loaded back on every trip, two instructions to save the two references
// of stepping it in memory: no gain, and the webs come out with nothing
// saved, so it stays in the frame, where one ACBL steps and tests it.
func (a *allocator) weigh() {
	a.saving = make([]int, len(a.webs))

	for _, b := range a.g.Order {
		weight := 1

		if l := a.g.LoopOf(b); l != nil {
			for range min(l.Depth, 8) {
				weight *= 8
			}
		}

		for i := 0; i <= len(b.Stmts); i++ {
			here := site{b, i}

			var (
				named []*ir.Slot
				times map[*ir.Slot]int
			)

			if i < len(b.Stmts) {
				named = readsOfSlots(b.Stmts[i], nil, a.slots)
				times = readCounts(b.Stmts[i], nil, a.slots)

				// A store into a register saves a write to memory, but
				// for a slot the debugger reads from the frame, which is
				// written all the same (rewrite).
				if slot := definesSlot(b.Stmts[i]); slot != nil && a.slots[slot] && !a.s.sum.debugged[slot] {
					if w := a.ws.stored[siteSlot{here, slot}]; w != nil {
						a.saving[a.number[w]] += useSaving * weight
					}
				}
			} else {
				named = readsOfSlots(nil, b.End, a.slots)
				times = readCounts(nil, b.End, a.slots)
			}

			// Each read the statement makes of the slot is a read from
			// memory saved: four subscripts of J are four.
			for _, slot := range named {
				if w := a.ws.read[siteSlot{here, slot}]; w != nil {
					a.saving[a.number[w]] += useSaving * weight * times[slot]
				}
			}

			if i == len(b.Stmts) {
				continue
			}

			// The home kept up: stored before the call, loaded after.
			read, stored := a.touches(b, i)

			for _, slot := range read {
				if w := a.ws.read[siteSlot{here, slot}]; w != nil && !slices.Contains(named, slot) {
					a.saving[a.number[w]] -= syncCost * weight
				}
			}

			for _, slot := range stored {
				if w := a.ws.stored[siteSlot{here, slot}]; w != nil {
					a.saving[a.number[w]] -= syncCost * weight
				}
			}
		}
	}
}

// color gives the webs their registers (the file's comment, "Coloring"
// and "A register must earn its save").
func (a *allocator) color() {
	n := len(a.webs)
	a.register = make([]int, n)

	// Only a web a register would save something for is in the puzzle.
	in := newBitset(n)
	degree := make([]int, n)

	for w := range n {
		if a.saving[w] > 0 {
			in.add(w)
		}
	}

	in.each(func(w int) {
		a.neighbors[w].each(func(x int) {
			if in.has(x) {
				degree[w]++
			}
		})
	})

	// Set the webs aside, one at a time.
	var aside []int

	left := slices.Clone(in)

	for {
		next, easy := -1, false

		left.each(func(w int) {
			switch {
			case easy:
			case degree[w] < numCells:
				// Sure of a color: the first such, in the webs' order.
				next, easy = w, true
			case next < 0 || a.saving[w]*(degree[next]+1) < a.saving[next]*(degree[w]+1):
				// Else the least saving for each neighbor it would free
				// (compared by cross-multiplying, to stay in integers).
				next = w
			}
		})

		if next < 0 {
			break
		}

		left.remove(next)
		aside = append(aside, next)

		a.neighbors[next].each(func(x int) {
			if left.has(x) {
				degree[x]--
			}
		})
	}

	// Take them back, last first, each getting a register no neighbor
	// has: the one a web it is a copy of has, if that is free (the copy
	// then costs nothing), else the lowest, so that the routine uses as
	// few registers as it can.
	for k := len(aside) - 1; k >= 0; k-- {
		w := aside[k]

		var taken [firstCell + numCells]bool

		a.neighbors[w].each(func(x int) { taken[a.register[x]] = true })

		for _, x := range a.copies[w] {
			if reg := a.register[x]; reg != 0 && !taken[reg] {
				a.register[w] = reg

				break
			}
		}

		for reg := firstCell; reg < firstCell+numCells && a.register[w] == 0; reg++ {
			if !taken[reg] {
				a.register[w] = reg
			}
		}
	}

	// A register that doesn't save more than its save and restore cost
	// is given back.
	var saved [firstCell + numCells]int

	for w, reg := range a.register {
		saved[reg] += a.saving[w]
	}

	for w, reg := range a.register {
		if reg != 0 && saved[reg] <= saveCost {
			a.register[w] = 0
		}
	}
}

// rewrite makes each web that has a register a register cell: its reads
// and stores name the cell, and where PLIGRTL is given its slot's
// address, the frame slot, its home, is stored before the call and loaded
// after it.
func (a *allocator) rewrite() {
	// One cell for a slot and a register, however many webs of the slot
	// have that register.
	type key struct {
		slot *ir.Slot
		reg  int
	}

	cells := map[key]*ir.Slot{}
	cellOf := make([]*ir.Slot, len(a.webs))

	for w, reg := range a.register {
		if reg == 0 {
			continue
		}

		home := a.webs[w].slot
		k := key{home, reg}

		if cells[k] == nil {
			cells[k] = &ir.Slot{Name: home.Name, Kind: home.Kind, Size: 4, Sym: home.Sym, Note: home.Note,
				Routine: a.r, Indirect: home.Indirect, Register: reg}
			a.r.Registers = append(a.r.Registers, cells[k])
		}

		cellOf[w] = cells[k]
	}

	if len(a.r.Registers) == 0 {
		return
	}

	// The storage map lists the cells by register, then by name.
	slices.SortStableFunc(a.r.Registers, func(x, y *ir.Slot) int {
		if x.Register != y.Register {
			return x.Register - y.Register
		}

		return strings.Compare(x.Name, y.Name)
	})

	// A slot all of whose webs are in one register is in that register
	// wherever it is used: what /DEBUG's table can say of it
	// (ir.Slot.Cell). Any other cell holds its slot only in places.
	whole := map[*ir.Slot]*ir.Slot{}
	mixed := map[*ir.Slot]bool{}

	for w := range a.webs {
		home, cell := a.webs[w].slot, cellOf[w]

		switch first, seen := whole[home]; {
		case !seen:
			whole[home] = cell
		case first != cell:
			mixed[home] = true
		}
	}

	for k, cell := range cells {
		switch {
		case mixed[k.slot] || whole[k.slot] != cell:
			cell.Partial = true
		case a.s.sum.debugged[k.slot]:
			// The debugger finds this one in the frame, which is kept
			// up (below): a register holds a value only while the
			// routine still has a use for it, and the debugger may ask
			// at any time.
		default:
			k.slot.Cell = cell
		}
	}

	for _, b := range a.g.Order {
		var out []ir.Stmt

		// current are the synced webs whose home holds the register's
		// value already: a run of PLIGRTL calls (a PUT's IO_BEGIN,
		// IO_PUT, IO_END) needs one store before the first.
		current := map[int]bool{}

		for i := 0; i <= len(b.Stmts); i++ {
			here := site{b, i}

			rw := &rewriter{
				mem: func(m ir.Mem) ir.Mem {
					if w := a.ws.read[siteSlot{here, m.Slot}]; w != nil && m.Frame == nil {
						if cell := cellOf[a.number[w]]; cell != nil {
							m.Slot = cell
						}
					}

					return m
				},
				stored: func(m ir.Mem) ir.Mem {
					if w := a.ws.stored[siteSlot{here, m.Slot}]; w != nil && plainSlot(m) {
						if cell := cellOf[a.number[w]]; cell != nil {
							m.Slot = cell
						}
					}

					return m
				},
			}

			if i == len(b.Stmts) {
				rw.term(b.End)

				break
			}

			st := b.Stmts[i]
			read, stored := a.touches(b, i)

			// Before the call, each home PLIGRTL may read is made
			// current. (Taking a slot's address is no read of it, so
			// the statement itself, rewritten after, still names the
			// home where it passes the address.)
			for _, slot := range read {
				w := a.ws.read[siteSlot{here, slot}]
				if w == nil || cellOf[a.number[w]] == nil || current[a.number[w]] {
					continue
				}

				out = append(out, &ir.Assign{To: ir.Mem{Slot: slot}, Value: &ir.Load{From: ir.Mem{Slot: cellOf[a.number[w]]}, W: ir.Long}})
				current[a.number[w]] = true
			}

			// (What the statement itself stores, a call's result, is
			// asked before its slots are renamed.)
			named := definesSlot(st)

			rw.stmt(st)
			out = append(out, st)

			// A store into a cell leaves its home behind.
			for _, w := range a.storesAt[here] {
				delete(current, w)
			}

			// But a slot the debugger reads from the frame
			// (Summary.debugged) has its home written with every store
			// the statement names.
			if named != nil && a.s.sum.debugged[named] {
				if w := a.ws.stored[siteSlot{here, named}]; w != nil && cellOf[a.number[w]] != nil {
					out = append(out, &ir.Assign{To: ir.Mem{Slot: named}, Value: &ir.Load{From: ir.Mem{Slot: cellOf[a.number[w]]}, W: ir.Long}})
					current[a.number[w]] = true
				}
			}

			// After a call that may have stored into a home, the cell is
			// loaded from it, unless the statement's own store (a call's
			// result) came last.
			for _, slot := range stored {
				w := a.ws.stored[siteSlot{here, slot}]
				if w == nil || cellOf[a.number[w]] == nil || slot == named {
					continue
				}

				out = append(out, &ir.Assign{To: ir.Mem{Slot: cellOf[a.number[w]]}, Value: &ir.Load{From: ir.Mem{Slot: slot}, W: ir.Long}})
				current[a.number[w]] = true
			}
		}

		b.Stmts = out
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

	// A home PLIGRTL may touch from inside a branch's condition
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

// onlyReads reports whether a PLIGRTL routine changes nothing its
// arguments address but its own state: the stream output routines.
func onlyReads(name string) bool {
	switch name {
	case "PLIG$IO_BEGIN", "PLIG$IO_PUT", "PLIG$IO_END":
		return true
	}

	return strings.HasPrefix(name, "PLIG$PUT_")
}

// cellsOf are the names of the routine's register cells, each once, for
// tests.
func cellsOf(r *ir.Routine) []string {
	var names []string

	for _, c := range r.Registers {
		if !slices.Contains(names, c.Name) {
			names = append(names, c.Name)
		}
	}

	slices.Sort(names)

	return names
}
