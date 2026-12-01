package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// Forwarding and dead code: what a store said used in place of reading it
// back, and what that leaves unused taken out.
//
//	N = LENGTH(LINE);
//	DO I = 1 TO N;
//
// is lowered as a store of 64 in N, the limit copied from N into a
// control slot ($E1), and a test of I against $E1 on each trip, with a
// copy of the test on the way in (rotate.go):
//
//	        MOVL    #64,T.N(FP)
//	        MOVL    T.N(FP),T.$E1(FP)
//	        MOVL    #1,T.I(FP)
//	        CMPL    T.I(FP),T.$E1(FP)
//	        BGTR    T.$2
//
// What the first store said is known at the second: $E1 is 64. $E1 is
// given a value nowhere else, so every test reads 64, and the test on the
// way in, 1 <= 64, always holds: its branch is a jump, and the jump to
// the next block nothing. What is left is
//
//	        MOVL    #64,T.N(FP)
//	        MOVL    #1,T.I(FP)
//
// with the loop closed by AOBLEQ #64. The pass's steps:
//
//   - In a block (forwardBlock): after a store of a constant, or a copy of
//     a variable, into a slot, a load of the slot reads the constant or
//     the variable instead, until something may change either: a store
//     that overlaps it, a call that may touch it (effects.go), or for an
//     ON-visible one, anything that can raise a condition, since an
//     ON-unit may change it. A place reached through a pointer copied
//     into a temporary (Q->NEXT is lowered through a copy of Q) is reached
//     through the pointer's own slot.
//   - Across blocks (constantSlots): a slot of this frame given a constant
//     by one store and changed by nothing else is that constant wherever
//     that store dominates.
//   - A branch on a condition of constants is a jump (settle), and the
//     blocks nothing reaches then go (Unreachable).
//   - A temporary given a value and read once, later in the block, takes
//     the value in place of the read, and the store goes (moveSingleUses):
//     SUBL3 #1,T.N(FP),T.$T2(FP) then MOVL T.$T2(FP),T.$T1(FP) is
//     SUBL3 #1,T.N(FP),T.$T1(FP). Nothing the value reads may change in
//     between, and if computing it can raise a condition, nothing in
//     between may raise one, so the conditions a program sees come in the
//     order they did.
//   - A store into a temporary that nothing reads afterward goes
//     (deadTemporaries), unless computing its value can raise a condition.
//
// Only the compiler's temporaries are taken out. A variable's store stays,
// whatever reads it: a nested block, an ON-unit, a GOTO out of a block, or
// the debugger may.

// Forward is the pass.
func Forward(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 {
		return
	}

	for _, b := range r.Blocks {
		forwardBlock(b, s)
	}

	constantSlots(r, s)
	settle(r)
	Unreachable(r)
	moveSingleUses(r, s)
	deadTemporaries(r, s)
}

// Unreachable takes out the blocks no way into the routine reaches.
func Unreachable(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	g := NewGraph(r)
	r.Blocks = slices.DeleteFunc(r.Blocks, func(b *ir.Block) bool { return !g.Reachable(b) })
}

// plainSlot reports whether m is the whole of a slot of this frame at its
// start: no index, bit position, frame, or address.
func plainSlot(m ir.Mem) bool {
	return m.Slot != nil && m.Index == nil && m.Bit == nil && m.Frame == nil && !m.Deferred && m.Offset == 0
}

// fact is what a store said a slot holds: a constant or a copy of another
// slot, of a width.
type fact struct {
	value ir.Value
	width ir.Width
}

// forwardBlock forwards within block b (see the top of the file).
func forwardBlock(b *ir.Block, s *Storage) {
	facts := map[*ir.Slot]fact{}

	rw := &rewriter{
		value: func(v ir.Value) ir.Value {
			load, ok := v.(*ir.Load)
			if !ok || !plainSlot(load.From) {
				return v
			}

			if f, ok := facts[load.From.Slot]; ok && f.width == load.W {
				return ir.CloneValue(f.value)
			}

			return v
		},
		mem: func(m ir.Mem) ir.Mem {
			if !m.Deferred || m.Frame != nil || m.Slot == nil {
				return m
			}

			if f, ok := facts[m.Slot]; ok && f.width == ir.Long {
				if load, ok := f.value.(*ir.Load); ok {
					m.Slot = load.From.Slot
				}
			}

			return m
		},
	}

	for _, st := range b.Stmts {
		rw.stmt(st)
		kill(facts, s, s.StmtEffects(st))

		if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) && a.To.Slot.Routine == s.r {
			switch v := a.Value.(type) {
			case *ir.Const:
				facts[a.To.Slot] = fact{v, a.Value.Width()}
			case *ir.Load:
				if plainSlot(v.From) && v.From.Slot != a.To.Slot && v.From.Slot.Routine == s.r {
					facts[a.To.Slot] = fact{v, v.W}
				}
			}
		}
	}

	rw.term(b.End)
}

// kill forgets the facts a statement's effects may make untrue.
func kill(facts map[*ir.Slot]fact, s *Storage, e Effects) {
	changes := func(slot *ir.Slot) bool {
		p := whole(slot)

		return s.Touches(e, p, true) || (e.Raises && s.OnVisible(p))
	}

	for slot, f := range facts {
		if changes(slot) {
			delete(facts, slot)

			continue
		}

		if load, ok := f.value.(*ir.Load); ok && changes(load.From.Slot) {
			delete(facts, slot)
		}
	}
}

// whole is a slot's whole place.
func whole(s *ir.Slot) Place {
	return placeOf(ir.Mem{Slot: s}, s.Size)
}

// constantDef is a slot's one store of a constant: where it is, and what.
type constantDef struct {
	block *ir.Block
	at    int
	value *ir.Const
	width ir.Width
}

// constantSlots forwards across blocks the constant of each slot of this
// frame given one by a single store and changed by nothing else: what an
// address, a nested routine, or an ON-unit can reach is never one.
func constantSlots(r *ir.Routine, s *Storage) {
	writes := map[*ir.Slot]int{}
	defs := map[*ir.Slot]constantDef{}

	for _, b := range r.Blocks {
		for i, st := range b.Stmts {
			for _, p := range s.StmtEffects(st).Writes {
				if p.Kind == InFrame && p.Slot != nil {
					writes[p.Slot]++
				}
			}

			if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) {
				if k, ok := a.Value.(*ir.Const); ok {
					defs[a.To.Slot] = constantDef{b, i, k, a.Value.Width()}
				}
			}
		}
	}

	known := map[*ir.Slot]constantDef{}

	for slot, d := range defs {
		if writes[slot] != 1 || slot.Routine != r || s.Reachable(whole(slot)) || s.sum.escaped[slot] || s.reachedByNested(slot) {
			continue
		}

		known[slot] = d
	}

	if len(known) == 0 {
		return
	}

	g := NewGraph(r)

	for _, b := range r.Blocks {
		for i, st := range b.Stmts {
			replaceKnown(known, func(d constantDef) bool {
				return (d.block == b && d.at < i) || (d.block != b && g.Dominates(d.block, b))
			}).stmt(st)
		}

		replaceKnown(known, func(d constantDef) bool {
			return d.block == b || g.Dominates(d.block, b)
		}).term(b.End)
	}
}

// replaceKnown is a rewriter that replaces each load of a slot in known
// whose store holds there (holds) by its constant.
func replaceKnown(known map[*ir.Slot]constantDef, holds func(constantDef) bool) *rewriter {
	return &rewriter{value: func(v ir.Value) ir.Value {
		load, ok := v.(*ir.Load)
		if !ok || !plainSlot(load.From) {
			return v
		}

		d, ok := known[load.From.Slot]
		if !ok || d.width != load.W || !holds(d) {
			return v
		}

		return &ir.Const{Value: d.value.Value, W: d.value.W}
	}}
}

// reachedByNested reports whether a nested routine reaches the slot
// through the static link.
func (s *Storage) reachedByNested(slot *ir.Slot) bool {
	for _, reach := range s.sum.reaches {
		if reach[slot] {
			return true
		}
	}

	return false
}

// settle makes a branch on a condition of constants a jump.
func settle(r *ir.Routine) {
	for _, b := range r.Blocks {
		branch, ok := b.End.(*ir.Branch)
		if !ok {
			continue
		}

		if holds, known := constantCond(branch.If); known {
			if holds {
				b.End = &ir.Jump{To: branch.Then}
			} else {
				b.End = &ir.Jump{To: branch.Else}
			}
		}
	}
}

// constantCond is a condition's outcome, if it is one of constants.
func constantCond(c ir.Cond) (holds, known bool) {
	switch c := c.(type) {
	case *ir.Cmp:
		left, okL := c.Left.(*ir.Const)
		right, okR := c.Right.(*ir.Const)

		if !okL || !okR || len(c.Before) > 0 {
			return false, false
		}

		a, b := left.Value, right.Value

		switch c.Rel {
		case ir.Eq:
			return a == b, true
		case ir.Ne:
			return a != b, true
		case ir.Lt:
			return a < b, true
		case ir.Le:
			return a <= b, true
		case ir.Gt:
			return a > b, true
		case ir.Ge:
			return a >= b, true
		}
	case *ir.Not:
		h, k := constantCond(c.Of)

		return !h, k
	case *ir.And:
		l, kl := constantCond(c.Left)
		r, kr := constantCond(c.Right)

		switch {
		case kl && !l, kr && !r && kl:
			return false, true
		case kl && kr:
			return l && r, true
		}
	case *ir.Or:
		l, kl := constantCond(c.Left)
		r, kr := constantCond(c.Right)

		switch {
		case kl && l, kr && r && kl:
			return true, true
		case kl && kr:
			return l || r, true
		}
	}

	return false, false
}
