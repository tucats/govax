package opt

import (
	"slices"
	"strconv"

	"github.com/tucats/govax/internal/pli/ir"
)

// Webs: the separate lives of one slot.
//
// # The idea
//
// Lowering is thrifty with the frame: when a statement is done with a
// temporary, the next statement that needs one of that size takes the
// same slot. So one slot, $T1, may hold a loop's limit here, a MOD's
// remainder there, and a call's result somewhere else. To the frame that
// is one longword; to the optimizer it is three unrelated values that
// happen to share an address, and treating them as one variable throws
// knowledge away:
//
//   - "$T1 is never negative" is true of the remainder and false of the
//     call's result, so nothing can be said of $T1 (ranges.go);
//   - "$T1 is stored once, with 100" is true of the limit only
//     (forward.go's constantSlots);
//   - and a register given to $T1 is tied up through all three lives,
//     and the gaps between them, though each life is a few statements
//     long (the register allocator).
//
// A web is one such life: a set of stores into a slot and reads of it
// such that each read can see only stores of its own set. The name is
// the usual one: the stores and reads are tied together like strands. In
//
//	1   $T1 = N - 1            store A
//	2   IF I > $T1 ...         reads A
//	3   $T1 = MOD(K, 7)        store B
//	4   IF $T1 < 0 THEN
//	5       $T1 = $T1 + 7      reads B; store C
//	6   J = $T1                reads B or C
//
// line 2 can only see store A, so A and that read are one web. Line 6 may
// see B (if the IF didn't run its statement) or C, so B and C are in one
// web, with the reads at lines 4, 5, and 6. Two webs: they can be two
// variables.
//
// # How they are found
//
// First, for every read, which stores can reach it: store S reaches a
// point if some path leads from S to the point with no other store into
// the slot on the way. This is worked out block by block, as forward.go's
// facts are, but joining differently: a store reaches the top of a block
// if it reaches the bottom of any block before it (any, not every: one
// path is enough). The rounds start with nothing reaching anywhere and
// add until nothing more is added. (Compiler texts call the result
// "reaching definitions".)
//
// Then every read ties together all the stores that reach it. Stores
// tied to one another, through any chain of reads, are one web.
//
// Besides the routine's stores there is, for each slot, one that isn't
// written anywhere: whatever the slot held when the routine was entered.
// A read it reaches is of a variable not yet given a value. It counts as
// a store so that such reads fall into a web like any other.
//
// # Ways in that aren't the top
//
// A block that a nested routine's GOTO reaches (Block.Exported), or that
// a LABEL value leads to from outside, is entered by unwinding the stack
// out of some call. The slots hold what they held at that call, which
// this routine's graph has no edge for. So at such a block every store of
// the routine is taken to reach.
//
// # What Split does with them
//
// Split gives each web of a compiler's temporary a slot of its own, so
// that the passes after it see each value by itself. It leaves the
// program's own variables alone: the storage map and the debugger name
// them by their slots. The register allocator finds the webs of every
// candidate itself, variables included, and gives registers to webs.

// site is a place in a routine where a slot is read or stored: a block's
// statement, or its terminator (at == len(block.Stmts)).
type site struct {
	block *ir.Block
	at    int
}

// web is one life of a slot.
type web struct {
	slot *ir.Slot

	// stores are the statements that store into the slot in this life,
	// and reads those that read it, in the layout's order.
	stores, reads []site

	// entry says that a read of this web may see what the slot held when
	// the routine was entered: it may be read before it is stored.
	entry bool
}

// webSet is a routine's webs, for a set of its slots.
type webSet struct {
	webs []*web

	// read and stored are the web each read and each store belongs to,
	// by its place and slot. (A statement may read one web of a slot and
	// store another: I = I + 1.)
	read, stored map[siteSlot]*web
}

type siteSlot struct {
	site
	slot *ir.Slot
}

// join makes one web of all the webs of each slot that pick accepts: the
// slot's stores and reads, whichever of its lives they were in, become one
// life. (What is given up is the reason webs are found at all: the one web
// must have one register, for all of the routine.)
func (ws *webSet) join(pick func(*ir.Slot) bool) {
	first := map[*ir.Slot]*web{}
	into := map[*web]*web{}

	kept := ws.webs[:0]

	for _, w := range ws.webs {
		if !pick(w.slot) {
			kept = append(kept, w)

			continue
		}

		one := first[w.slot]
		if one == nil {
			first[w.slot] = w
			kept = append(kept, w)

			continue
		}

		one.stores = append(one.stores, w.stores...)
		one.reads = append(one.reads, w.reads...)
		one.entry = one.entry || w.entry
		into[w] = one
	}

	ws.webs = kept

	for at, w := range ws.read {
		if one := into[w]; one != nil {
			ws.read[at] = one
		}
	}

	for at, w := range ws.stored {
		if one := into[w]; one != nil {
			ws.stored[at] = one
		}
	}
}

// definesSlot is the slot a statement stores the whole of, nil if it
// stores none so: a longword slot stored as a longword (an assignment, a
// call's value, a conversion to a longword), or a floating slot stored as
// a floating value of its size (definesFloat). Which slots these are
// asked of is the caller's business: the register allocator's candidates
// are slots that are only ever read and stored whole.
func definesSlot(st ir.Stmt) *ir.Slot {
	var to *ir.Mem

	switch x := st.(type) {
	case *ir.Assign:
		if x.Value.Width() == ir.Long {
			to = &x.To
		}
	case *ir.Call:
		// The value from R0, or with Quad from R0 and R1: a longword
		// slot's whole, or a quadword slot's.
		if x.Result != nil && plainSlot(*x.Result) && (x.Result.Slot.Size == 8) == x.Quad {
			to = x.Result
		}
	case *ir.PackedToLong:
		to = &x.To
	case *ir.FloatToLong:
		to = &x.To
	default:
		return definesFloat(st)
	}

	if to == nil || !plainSlot(*to) {
		return nil
	}

	return to.Slot
}

// definesFloat is the slot a statement stores a floating value into, the
// whole of the slot: the result of a floating operation, a move, a
// conversion from a longword, or a routine's value that comes back in R0
// (and R1). nil for any other statement, and for a result of another size
// than its slot (a complex value, half of one).
func definesFloat(st ir.Stmt) *ir.Slot {
	var to ir.Floating

	switch x := st.(type) {
	case *ir.Float:
		to = x.To
	case *ir.FloatMove:
		to = x.To
	case *ir.LongToFloat:
		to = x.To
	case *ir.Power:
		to = x.To
	case *ir.MathCall:
		to = x.To
	default:
		return nil
	}

	if !plainSlot(to.At) || to.Complex || to.Size() != to.At.Slot.Size {
		return nil
	}

	return to.At.Slot
}

// readsOfSlots are the slots among those given that a statement or a
// terminator reads, each once: as a value, or as the address a place is
// reached through.
func readsOfSlots(st ir.Stmt, t ir.Terminator, slots map[*ir.Slot]bool) []*ir.Slot {
	var list []*ir.Slot

	rw := eachRead(func(_ ir.Value, m *ir.Mem) {
		if m != nil && slots[m.Slot] && m.Frame == nil && !slices.Contains(list, m.Slot) {
			list = append(list, m.Slot)
		}
	})

	// A store's own target isn't a read of it.
	rw.stored = func(m ir.Mem) ir.Mem { return m }

	if st != nil {
		rw.stmt(st)
	} else {
		rw.term(t)
	}

	return list
}

// readCounts is how many times a statement or a terminator reads each of
// the slots given: readsOfSlots, with each read counted. An assignment
// that reads J in four subscripts reads it four times, and J in a register
// saves a read from memory at each.
func readCounts(st ir.Stmt, t ir.Terminator, slots map[*ir.Slot]bool) map[*ir.Slot]int {
	counts := map[*ir.Slot]int{}

	rw := eachRead(func(_ ir.Value, m *ir.Mem) {
		if m != nil && slots[m.Slot] && m.Frame == nil {
			counts[m.Slot]++
		}
	})

	// A store's own target isn't a read of it.
	rw.stored = func(m ir.Mem) ir.Mem { return m }

	if st != nil {
		rw.stmt(st)
	} else {
		rw.term(t)
	}

	return counts
}

// touching says which of the slots a statement reads or stores without
// naming them: a call that is given a slot's address reads the slot's
// storage, and may store into it. nil for a set of slots nothing is given
// the addresses of. Such a read comes before the statement's own stores,
// and such a store with them.
type touching func(b *ir.Block, i int) (reads, stores []*ir.Slot)

// findWebs finds the webs of the slots given, which must be slots that
// only the routine's own statements read and store, whole (registers.go's
// cellCandidates), but for what touches says, in a routine with no
// statements inside statements (flatten.go).
func findWebs(r *ir.Routine, g *Graph, slots map[*ir.Slot]bool, touches touching) *webSet {
	// storedAt and readAt are every slot of the set a statement stores
	// and reads, by naming it or by touching it.
	storedAt := func(b *ir.Block, i int) []*ir.Slot {
		var list []*ir.Slot

		if slot := definesSlot(b.Stmts[i]); slot != nil && slots[slot] {
			list = append(list, slot)
		}

		if touches != nil {
			_, stored := touches(b, i)

			for _, slot := range stored {
				if !slices.Contains(list, slot) {
					list = append(list, slot)
				}
			}
		}

		return list
	}

	readAt := func(b *ir.Block, i int) []*ir.Slot {
		if i == len(b.Stmts) {
			return readsOfSlots(nil, b.End, slots)
		}

		list := readsOfSlots(b.Stmts[i], nil, slots)

		if touches != nil {
			read, _ := touches(b, i)

			for _, slot := range read {
				if !slices.Contains(list, slot) {
					list = append(list, slot)
				}
			}
		}

		return list
	}

	// The stores, numbered. Each slot's first number is its value at
	// entry, which no statement stores.
	type store struct {
		slot *ir.Slot
		site site
	}

	var (
		stores []store
		bySlot = map[*ir.Slot][]int{}
		atSite = map[siteSlot]int{}
	)

	// In the frame's order, so that the numbering, and with it the names
	// Split gives, are the same every time a program is compiled; then
	// the parameters' slots in the argument list (ir.Slot.Arg), which are
	// in no frame, and which the register allocator asks about too.
	for _, slot := range slices.Concat(r.Slots, r.Params) {
		if slots[slot] {
			bySlot[slot] = []int{len(stores)}
			stores = append(stores, store{slot: slot})
		}
	}

	for _, b := range r.Blocks {
		for i := range b.Stmts {
			for _, slot := range storedAt(b, i) {
				at := site{b, i}
				atSite[siteSlot{at, slot}] = len(stores)
				bySlot[slot] = append(bySlot[slot], len(stores))
				stores = append(stores, store{slot, at})
			}
		}
	}

	// A set of stores is a bit for each.
	words := (len(stores) + 63) / 64
	set := func() []uint64 { return make([]uint64, words) }
	has := func(s []uint64, n int) bool { return s[n/64]&(1<<(n%64)) != 0 }
	put := func(s []uint64, n int) { s[n/64] |= 1 << (n % 64) }

	// step changes reaching, the stores that reach a statement, to those
	// that reach the one after it: a store into a slot replaces every
	// other store into it.
	step := func(reaching []uint64, b *ir.Block, i int) {
		for _, slot := range storedAt(b, i) {
			for _, n := range bySlot[slot] {
				reaching[n/64] &^= 1 << (n % 64)
			}

			put(reaching, atSite[siteSlot{site{b, i}, slot}])
		}
	}

	// What reaches each block's top and bottom.
	in, out := map[*ir.Block][]uint64{}, map[*ir.Block][]uint64{}

	started := map[*ir.Block]bool{}
	if len(r.Blocks) > 0 {
		started[r.Blocks[0]] = true
	}

	for _, e := range r.Entries {
		started[e.First] = true
	}

	for _, b := range g.Order {
		in[b], out[b] = set(), set()

		switch {
		case started[b]:
			// A call starts here: every slot holds what it held.
			for _, numbers := range bySlot {
				put(in[b], numbers[0])
			}
		case g.IsEntry(b):
			// Reached by an unwind: any store may have been the last.
			for n := range stores {
				put(in[b], n)
			}
		}
	}

	for changed := true; changed; {
		changed = false

		for _, b := range g.Order {
			for _, p := range g.Preds(b) {
				for w, bits := range out[p] {
					in[b][w] |= bits
				}
			}

			reaching := slices.Clone(in[b])
			for i := range b.Stmts {
				step(reaching, b, i)
			}

			if !slices.Equal(reaching, out[b]) {
				out[b] = reaching
				changed = true
			}
		}
	}

	// Each read ties the stores that reach it together. tied[n] leads,
	// perhaps through others, to the store that stands for n's web (a
	// "union-find" forest: lead follows the chain to its end).
	tied := make([]int, len(stores))
	for n := range tied {
		tied[n] = n
	}

	var lead func(int) int

	lead = func(n int) int {
		if tied[n] != n {
			tied[n] = lead(tied[n])
		}

		return tied[n]
	}

	type reading struct {
		at    siteSlot
		store int // one of the stores that reach it
	}

	var readings []reading

	for _, b := range g.Order {
		reaching := slices.Clone(in[b])

		for i := 0; i <= len(b.Stmts); i++ {
			for _, slot := range readAt(b, i) {
				first := -1

				for _, n := range bySlot[slot] {
					if !has(reaching, n) {
						continue
					}

					if first < 0 {
						first = n
					} else {
						tied[lead(n)] = lead(first)
					}
				}

				if first >= 0 {
					readings = append(readings, reading{siteSlot{site{b, i}, slot}, first})
				}
			}

			if i < len(b.Stmts) {
				step(reaching, b, i)
			}
		}
	}

	// The webs, in the order of their first stores.
	ws := &webSet{read: map[siteSlot]*web{}, stored: map[siteSlot]*web{}}
	byLead := map[int]*web{}

	webOf := func(n int) *web {
		w := byLead[lead(n)]
		if w == nil {
			w = &web{slot: stores[n].slot}
			byLead[lead(n)] = w
			ws.webs = append(ws.webs, w)
		}

		return w
	}

	for n, st := range stores {
		w := webOf(n)

		if st.site.block == nil {
			w.entry = true

			continue
		}

		w.stores = append(w.stores, st.site)
		ws.stored[siteSlot{st.site, st.slot}] = w
	}

	for _, rd := range readings {
		w := webOf(rd.store)
		w.reads = append(w.reads, rd.at.site)
		ws.read[rd.at] = w
	}

	return ws
}

// Split is the pass: each web of a compiler's longword temporary gets a
// slot of its own (the file's comment).
func Split(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 || !flat(r) {
		return
	}

	// The temporaries among the slots only the routine's statements
	// touch. One whose address goes to PLIGRTL, or to a procedure it is
	// confined to (confined.go), has readers and writers that aren't
	// statements here.
	slots := map[*ir.Slot]bool{}

	for slot := range cellCandidates(r, s) {
		if (slot.Kind == ir.Temporary || slot.Kind == ir.Control) && !s.sum.given(slot) {
			slots[slot] = true
		}
	}

	if len(slots) == 0 {
		return
	}

	g := NewGraph(r)
	ws := findWebs(r, g, slots, nil)

	// The first web of each slot keeps the slot: the one that may be read
	// before it is stored, if there is one, since that reads the slot's
	// own storage, or else the first in the code. The others get new
	// slots.
	keeps := map[*ir.Slot]*web{}

	for _, w := range ws.webs {
		if w.entry && (len(w.reads) > 0 || len(w.stores) > 0) {
			keeps[w.slot] = w
		}
	}

	moved := map[*web]*ir.Slot{}
	count := map[*ir.Slot]int{}

	for _, w := range ws.webs {
		if len(w.reads) == 0 && len(w.stores) == 0 {
			continue
		}

		if keeps[w.slot] == nil {
			keeps[w.slot] = w
		}

		if keeps[w.slot] == w {
			continue
		}

		count[w.slot]++
		r.FrameSize += 4

		// $T1's second life is $T1$2: a dollar sign can't be in a name
		// lowering gave, after its first character.
		slot := *w.slot
		slot.Name = w.slot.Name + "$" + strconv.Itoa(count[w.slot]+1)
		slot.Offset = -r.FrameSize
		slot.Cell = nil
		moved[w] = &slot
		r.Slots = append(r.Slots, &slot)
	}

	if len(moved) == 0 {
		return
	}

	for _, b := range g.Order {
		for i := 0; i <= len(b.Stmts); i++ {
			at := site{b, i}

			rw := &rewriter{
				mem: func(m ir.Mem) ir.Mem {
					if to := moved[ws.read[siteSlot{at, m.Slot}]]; to != nil && m.Frame == nil {
						m.Slot = to
					}

					return m
				},
				stored: func(m ir.Mem) ir.Mem {
					if to := moved[ws.stored[siteSlot{at, m.Slot}]]; to != nil && plainSlot(m) {
						m.Slot = to
					}

					return m
				},
			}

			if i < len(b.Stmts) {
				rw.stmt(b.Stmts[i])
			} else {
				rw.term(b.End)
			}
		}
	}
}

// flat reports whether no statement of the routine holds statements of
// its own: what flatten.go leaves.
func flat(r *ir.Routine) bool {
	for _, b := range r.Blocks {
		if slices.ContainsFunc(b.Stmts, isWhen) {
			return false
		}

		if branch, ok := b.End.(*ir.Branch); ok && hasBefore(branch.If) {
			return false
		}
	}

	return true
}
