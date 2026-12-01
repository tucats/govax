package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// The compiler's longword temporaries, which moveSingleUses and
// deadTemporaries (forward.go's last steps) work on: a slot of the
// routine's own frame, of Temporary or Control kind, four bytes, whose
// every read is a longword load of the whole slot and whose every write a
// longword store of it, and whose address nothing takes. Lowering makes
// such a slot for one statement's value (a dummy argument's value, a
// string's length, a subscript computed once) or for a controlled DO's
// limit and step. Nothing outside the routine's statements can read or
// change one, so where it is live is all a pass needs to know.
//
// Not every slot of those kinds is one. The static link ($LINK), an
// ON-unit's argument list ($ARGLIST), and the ON-unit table are read from
// the frame by nested routines and by GOVAX$PLIRTL's condition handler,
// which walks the frames; and any slot a nested routine reaches through
// the static link is read where this routine's statements don't show it.

// temporaries are a routine's longword temporaries.
func temporaries(r *ir.Routine, s *Storage) map[*ir.Slot]bool {
	reads, loads := map[*ir.Slot]int{}, map[*ir.Slot]int{}
	odd := map[*ir.Slot]bool{}

	count := eachRead(func(v ir.Value, m *ir.Mem) {
		if m != nil && m.Slot != nil {
			reads[m.Slot]++
		}

		if load, ok := v.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
			loads[load.From.Slot]++
		}
	})

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			count.stmt(st)

			for _, p := range s.StmtEffects(st).Writes {
				if p.Kind == InFrame && p.Slot != nil && !isLongStore(st, p.Slot) {
					odd[p.Slot] = true
				}
			}
		}

		count.term(b.End)
	}

	list := map[*ir.Slot]bool{}

	for _, slot := range r.Slots {
		switch {
		case slot == r.Link || slot == r.ArgList || slot == r.OnTable || s.reachedByNested(slot),
			slot.Kind != ir.Temporary && slot.Kind != ir.Control,
			slot.Size != 4 || slot.Indirect || odd[slot] || reads[slot] != loads[slot],
			s.sum.taken[slot] || s.sum.rtl[slot]:
			continue
		}

		list[slot] = true
	}

	return list
}

// isLongStore reports whether a statement is a longword store of the whole
// of slot at the top level (inside a When or a condition's statements, it
// isn't).
func isLongStore(st ir.Stmt, slot *ir.Slot) bool {
	a, ok := st.(*ir.Assign)

	return ok && plainSlot(a.To) && a.To.Slot == slot && a.Value.Width() == ir.Long
}

// stores is the temporary a statement stores, nil if it stores none.
func stores(st ir.Stmt, temps map[*ir.Slot]bool) *ir.Slot {
	if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) && temps[a.To.Slot] {
		return a.To.Slot
	}

	return nil
}

// readsOf counts each temporary's reads in a statement or terminator.
func readsOf(st ir.Stmt, t ir.Terminator, temps map[*ir.Slot]bool) map[*ir.Slot]int {
	n := map[*ir.Slot]int{}

	rw := eachRead(func(_ ir.Value, m *ir.Mem) {
		if m != nil && temps[m.Slot] {
			n[m.Slot]++
		}
	})

	if st != nil {
		rw.stmt(st)
	} else {
		rw.term(t)
	}

	return n
}

// liveOut is, for each block, the temporaries live where it ends: read on
// some path from there before they are stored again.
func liveOut(r *ir.Routine, temps map[*ir.Slot]bool) map[*ir.Block]map[*ir.Slot]bool {
	g := NewGraph(r)
	in := map[*ir.Block]map[*ir.Slot]bool{}
	out := map[*ir.Block]map[*ir.Slot]bool{}

	for changed := true; changed; {
		changed = false

		for i := len(g.Order) - 1; i >= 0; i-- {
			b := g.Order[i]

			live := map[*ir.Slot]bool{}
			for _, succ := range g.Succs(b) {
				for slot := range in[succ] {
					live[slot] = true
				}
			}

			out[b] = live

			now := map[*ir.Slot]bool{}
			for slot := range live {
				now[slot] = true
			}

			for slot := range readsOf(nil, b.End, temps) {
				now[slot] = true
			}

			for j := len(b.Stmts) - 1; j >= 0; j-- {
				if slot := stores(b.Stmts[j], temps); slot != nil {
					delete(now, slot)
				}

				for slot := range readsOf(b.Stmts[j], nil, temps) {
					now[slot] = true
				}
			}

			if len(now) != len(in[b]) {
				in[b] = now
				changed = true
			}
		}
	}

	return out
}

// moveSingleUses gives a temporary's one read its value, and takes out the
// store (forward.go's comment).
func moveSingleUses(r *ir.Routine, s *Storage) {
	temps := temporaries(r, s)
	if len(temps) == 0 {
		return
	}

	out := liveOut(r, temps)

	for _, b := range r.Blocks {
		for i := 0; i < len(b.Stmts); i++ {
			if moveSingleUse(b, i, temps, out[b], s) {
				b.Stmts = slices.Delete(b.Stmts, i, i+1)
				i--
			}
		}
	}
}

// moveSingleUse moves the value of block b's statement i, if it is a store
// into a temporary read once afterward, into that read, reporting whether
// it did.
func moveSingleUse(b *ir.Block, i int, temps map[*ir.Slot]bool, out map[*ir.Slot]bool, s *Storage) bool {
	slot := stores(b.Stmts[i], temps)
	if slot == nil {
		return false
	}

	store := b.Stmts[i].(*ir.Assign)
	if readsRegister(store.Value) {
		// A register's value (R1, the static link, at entry) is good only
		// where it is read: a call between changes it.
		return false
	}

	effects := s.StmtEffects(store)

	// The value's own reads, which nothing between may change.
	changes := func(e Effects) bool {
		for _, p := range effects.Reads {
			if s.Touches(e, p, true) || (e.Raises && s.OnVisible(p)) {
				return true
			}
		}

		return effects.Raises && e.Raises
	}

	for j := i + 1; j <= len(b.Stmts); j++ {
		var (
			st    ir.Stmt
			term  ir.Terminator
			reads map[*ir.Slot]int
		)

		if j < len(b.Stmts) {
			st = b.Stmts[j]
			reads = readsOf(st, nil, temps)
		} else {
			term = b.End
			reads = readsOf(nil, term, temps)
		}

		if reads[slot] == 0 {
			if st == nil || stores(st, temps) == slot || changes(s.StmtEffects(st)) {
				return false
			}

			continue
		}

		if reads[slot] != 1 || liveAfter(b, j, slot, temps, out) {
			return false
		}

		return replaceLoad(st, term, slot, store.Value)
	}

	return false
}

// liveAfter reports whether slot is read after block b's statement j
// (len(b.Stmts) for its terminator) before it is stored again.
func liveAfter(b *ir.Block, j int, slot *ir.Slot, temps map[*ir.Slot]bool, out map[*ir.Slot]bool) bool {
	for k := j + 1; k < len(b.Stmts); k++ {
		if readsOf(b.Stmts[k], nil, temps)[slot] > 0 {
			return true
		}

		if stores(b.Stmts[k], temps) == slot {
			return false
		}
	}

	if j < len(b.Stmts) && readsOf(nil, b.End, temps)[slot] > 0 {
		return true
	}

	return out[slot]
}

// replaceLoad replaces the load of slot in a statement or terminator, at
// its top level, with value, reporting whether it found it there.
func replaceLoad(st ir.Stmt, t ir.Terminator, slot *ir.Slot, value ir.Value) bool {
	found := false

	rw := &rewriter{value: func(v ir.Value) ir.Value {
		if load, ok := v.(*ir.Load); ok && plainSlot(load.From) && load.From.Slot == slot && !found {
			found = true

			return value
		}

		return v
	}}

	if st != nil {
		rw.stmt(st)
	} else {
		rw.term(t)
	}

	return found
}

// deadTemporaries takes out stores into temporaries nothing reads
// afterward, unless computing the value can raise a condition.
func deadTemporaries(r *ir.Routine, s *Storage) {
	temps := temporaries(r, s)
	if len(temps) == 0 {
		return
	}

	out := liveOut(r, temps)

	for _, b := range r.Blocks {
		live := map[*ir.Slot]bool{}
		for slot := range out[b] {
			live[slot] = true
		}

		for slot := range readsOf(nil, b.End, temps) {
			live[slot] = true
		}

		for j := len(b.Stmts) - 1; j >= 0; j-- {
			st := b.Stmts[j]

			if slot := stores(st, temps); slot != nil {
				if !live[slot] && !s.StmtEffects(st).Raises {
					b.Stmts = slices.Delete(b.Stmts, j, j+1)

					continue
				}

				delete(live, slot)
			}

			for slot := range readsOf(st, nil, temps) {
				live[slot] = true
			}
		}
	}
}

// readsRegister reports whether a value reads a register.
func readsRegister(v ir.Value) bool {
	found := false

	(&rewriter{value: func(x ir.Value) ir.Value {
		if _, ok := x.(*ir.Register); ok {
			found = true
		}

		return x
	}}).val(ir.CloneValue(v))

	return found
}
