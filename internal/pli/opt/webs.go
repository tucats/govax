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

// definesSlot is the slot a statement stores the whole of, a longword,
// directly: nil if it stores none that way. These are the stores
// registers.go's cellCandidates allows a candidate.
func definesSlot(st ir.Stmt) *ir.Slot {
	var to *ir.Mem

	switch x := st.(type) {
	case *ir.Assign:
		if x.Value.Width() == ir.Long {
			to = &x.To
		}
	case *ir.Call:
		if !x.Quad {
			to = x.Result
		}
	case *ir.PackedToLong:
		to = &x.To
	case *ir.FloatToLong:
		to = &x.To
	}

	if to == nil || !plainSlot(*to) {
		return nil
	}

	return to.Slot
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

// findWebs finds the webs of the slots given, which must be slots that
// only the routine's own statements read and store, whole (registers.go's
// cellCandidates), in a routine with no statements inside statements
// (flatten.go).
func findWebs(r *ir.Routine, g *Graph, slots map[*ir.Slot]bool) *webSet {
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
	// Split gives, are the same every time a program is compiled.
	for _, slot := range r.Slots {
		if slots[slot] {
			bySlot[slot] = []int{len(stores)}
			stores = append(stores, store{slot: slot})
		}
	}

	for _, b := range r.Blocks {
		for i, st := range b.Stmts {
			if slot := definesSlot(st); slot != nil && slots[slot] {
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
		slot := definesSlot(b.Stmts[i])
		if slot == nil || !slots[slot] {
			return
		}

		for _, n := range bySlot[slot] {
			reaching[n/64] &^= 1 << (n % 64)
		}

		put(reaching, atSite[siteSlot{site{b, i}, slot}])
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
			var read []*ir.Slot

			if i < len(b.Stmts) {
				read = readsOfSlots(b.Stmts[i], nil, slots)
			} else {
				read = readsOfSlots(nil, b.End, slots)
			}

			for _, slot := range read {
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
	// touch. One whose address goes to PLIGRTL has readers and writers
	// that aren't statements here.
	slots := map[*ir.Slot]bool{}

	for slot := range cellCandidates(r, s) {
		if (slot.Kind == ir.Temporary || slot.Kind == ir.Control) && !s.sum.rtl[slot] {
			slots[slot] = true
		}
	}

	if len(slots) == 0 {
		return
	}

	g := NewGraph(r)
	ws := findWebs(r, g, slots)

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
