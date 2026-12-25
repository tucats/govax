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
//   - What a store said (forwardFacts): after a store of a constant, or a
//     copy of a variable, into a slot, a load of the slot reads the
//     constant or the variable instead, until something may change
//     either: a store that overlaps it, a call that may touch it
//     (effects.go), or for an ON-visible one, anything that can raise a
//     condition, since an ON-unit may change it. A place reached through
//     a pointer copied into a temporary (Q->NEXT is lowered through a copy
//     of Q) is reached through the pointer's own slot. What is known at
//     the end of a block is known at the start of the next, if every way
//     into that block agrees (see forwardFacts).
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
//   - A conversion from packed decimal or floating point into a temporary
//     that is only copied to a variable stores into the variable
//     (storeDirect, direct.go).
//
// Only the compiler's temporaries are taken out. A variable's store stays,
// whatever reads it: a nested block, an ON-unit, a GOTO out of a block, or
// the debugger may.

// Forward is the pass.
func Forward(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 {
		return
	}

	forwardFacts(r, s)

	constantSlots(r, s)
	settle(r)
	Unreachable(r)
	moveSingleUses(r, s)
	deadTemporaries(r, s)
	storeDirect(r, s)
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

// forwardFacts carries what stores said to the loads after them, through
// the whole routine.
//
// # How it works, for a reader new to this
//
// A fact is "slot T holds the constant 5" or "slot T holds a copy of slot
// Q". A store makes one; anything that may change T (or Q) unmakes it
// (kill). Inside one block that is all there is to it: walk the
// statements in order, keeping the facts that hold.
//
// Between blocks, a fact holds at the top of a block only if it holds at
// the bottom of every block that can come before it. If one path stored
// 5 in T and another stored 6, or nothing, T isn't known. So for each
// block the pass needs the facts at its bottom, which depend on the facts
// at its top, which depend on the blocks before it. Where the routine has
// a loop, that is circular: a loop's first block comes after the loop's
// last.
//
// The standard way round the circle is to guess and correct. Each block's
// facts at its bottom start as "not worked out yet", which stands for
// every possible fact. Blocks are visited in an order that takes a block
// after the blocks leading to it (loops aside), and each visit works a
// block's bottom facts out from what is known of the blocks before it,
// leaving out the ones not worked out yet. The visits are repeated until
// a whole round changes nothing. A fact can only be lost from one round
// to the next, never gained, so the rounds end, and what is left is true
// on every path: a fact that some path round a loop unmakes is gone by
// the time the rounds settle. (This is a forward dataflow analysis, and
// the facts are "available": compiler texts call it constant and copy
// propagation.)
//
// A fact crosses from one block to the next only for a slot no address
// reaches (Storage.Reachable). The author's rule for storage an AST
// routine could change (answer 3 of docs/planning/PHASE-131 - PLI
// optimizer.md) is that its value is never carried round a loop, and a
// block boundary may be a loop's.
//
// The routine's ways in (its first block, an ENTRY's, a block a nested
// routine's GOTO reaches) start with no facts: nothing is known of what
// ran before them.
func forwardFacts(r *ir.Routine, s *Storage) {
	g := NewGraph(r)

	// A statement's effects are asked for on every round; they don't
	// change while the facts are being worked out, since nothing is
	// rewritten until the end.
	effects := map[ir.Stmt]Effects{}
	effectsOf := func(st ir.Stmt) Effects {
		e, ok := effects[st]
		if !ok {
			e = s.StmtEffects(st)
			effects[st] = e
		}

		return e
	}

	// out are the facts at each block's bottom; a block not in it hasn't
	// been worked out yet.
	out := map[*ir.Block]map[*ir.Slot]fact{}

	top := func(b *ir.Block) map[*ir.Slot]fact {
		facts := map[*ir.Slot]fact{}

		if g.IsEntry(b) {
			return facts
		}

		first := true

		for _, p := range g.Preds(b) {
			before, done := out[p]
			if !done {
				continue
			}

			if first {
				for slot, f := range before {
					if crosses(s, slot, f) {
						facts[slot] = f
					}
				}

				first = false

				continue
			}

			for slot, f := range facts {
				if other, ok := before[slot]; !ok || !sameFact(f, other) {
					delete(facts, slot)
				}
			}
		}

		return facts
	}

	for changed := true; changed; {
		changed = false

		for _, b := range g.Order {
			facts := top(b)

			for _, st := range b.Stmts {
				step(facts, s, st, effectsOf(st))
			}

			// A terminator stores nothing itself, but a test may still
			// carry statements where flatten.go hasn't run.
			kill(facts, s, s.TermEffects(b.End))

			if before, done := out[b]; !done || !sameFacts(before, facts) {
				out[b] = facts
				changed = true
			}
		}
	}

	// The facts are settled: now each block's loads are rewritten, from
	// the facts at its top.
	for _, b := range r.Blocks {
		facts := map[*ir.Slot]fact{}
		if g.Reachable(b) {
			facts = top(b)
		}

		forwardBlock(b, s, facts)
	}
}

// crosses reports whether a fact may be carried from one block to the
// next.
//
// Its slot must not be storage an address reaches (forwardFacts says
// why). A fact that the slot is a copy of another slot is carried only if
// that other slot is one the register allocator can keep in a register:
// no address reaches it, and no nested routine, ON-unit, or PLIGRTL
// call reads it from the frame. Otherwise carrying the fact would undo
// what the copy was made for:
//
//	DO I = 1 TO LIMIT;
//
// copies LIMIT into a temporary before the loop, which a register then
// holds for the loop's test. If LIMIT itself must stay in the frame
// (a nested procedure reads it), reading "the copy of LIMIT" as LIMIT
// would put a memory reference back into every trip.
func crosses(s *Storage, slot *ir.Slot, f fact) bool {
	if s.Reachable(whole(slot)) {
		return false
	}

	if load, ok := f.value.(*ir.Load); ok {
		from := load.From.Slot

		if s.Reachable(whole(from)) || s.sum.escaped[from] || s.sum.given(from) || s.reachedByNested(from) {
			return false
		}
	}

	return true
}

// sameFact reports whether two facts say the same.
func sameFact(a, b fact) bool {
	if a.width != b.width {
		return false
	}

	switch x := a.value.(type) {
	case *ir.Const:
		y, ok := b.value.(*ir.Const)

		return ok && x.Value == y.Value && x.W == y.W
	case *ir.Load:
		y, ok := b.value.(*ir.Load)

		return ok && x.From.Slot == y.From.Slot && x.W == y.W
	}

	return false
}

// sameFacts reports whether two sets of facts are the same.
func sameFacts(a, b map[*ir.Slot]fact) bool {
	if len(a) != len(b) {
		return false
	}

	for slot, f := range a {
		if other, ok := b[slot]; !ok || !sameFact(f, other) {
			return false
		}
	}

	return true
}

// step changes facts to what holds after statement st, whose effects are
// e: the facts it may make untrue go, and if it is a store of a constant
// or a copy into a slot of this routine's, that is a new fact. A store of
// a slot whose own value is known stores that value: after T = 5, U = T
// says U is 5.
func step(facts map[*ir.Slot]fact, s *Storage, st ir.Stmt, e Effects) {
	// What the statement stores is looked at with the facts before it.
	var (
		slot *ir.Slot
		made fact
	)

	if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) && a.To.Slot.Routine == s.r {
		switch v := a.Value.(type) {
		case *ir.Const:
			slot, made = a.To.Slot, fact{v, a.Value.Width()}
		case *ir.Load:
			if plainSlot(v.From) && v.From.Slot != a.To.Slot && v.From.Slot.Routine == s.r {
				slot, made = a.To.Slot, fact{v, v.W}

				if known, ok := facts[v.From.Slot]; ok && known.width == v.W {
					made = known
				}
			}
		}
	}

	kill(facts, s, e)

	if slot != nil {
		facts[slot] = made
	}
}

// forwardBlock rewrites block b's loads from the facts that hold at its
// top, and those its own statements make as it goes (forwardFacts).
func forwardBlock(b *ir.Block, s *Storage, facts map[*ir.Slot]fact) {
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
		step(facts, s, st, s.StmtEffects(st))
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
		// (givenWritten: a call may store through the slot's address,
		// which no statement here shows as a store.)
		if writes[slot] != 1 || slot.Routine != r || s.Reachable(whole(slot)) || s.sum.escaped[slot] || s.reachedByNested(slot) ||
			s.sum.givenWritten(slot) {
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
