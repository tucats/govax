package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// Loop invariants: what every trip of a loop computes the same, computed
// once before it.
//
//	DO I = 1 TO 40;
//	    DO J = 1 TO 40;
//	        DO K = 1 TO 40;
//	            C(I, J) = C(I, J) + A(I, K) * B(K, J);
//
// After common subexpressions (cse.go), the inner loop computes I*40 and
// I*40 + J on each of its 64,000 trips, though neither I nor J changes in
// it. Each goes into a temporary ($Hn) in a block of its own just before
// the loop, the preheader, which runs once each time the loop is entered:
//
//	        MULL3   T.I(FP),#40,T.$H1(FP)
//	        ADDL3   T.$H1(FP),T.J(FP),T.$H2(FP)
//	T.$8:   ...                         ; the loop, reading $H1 and $H2
//
// A computation (cse.go's kind) is invariant in a loop if nothing in the
// loop may change a slot it reads: no store into one, no call that may
// touch one, and for an ON-visible slot nothing that can raise a
// condition. Innermost loops go first, so that what one hoists the loop
// around it can hoist again.
//
// What the preheader computes, it computes before the loop's first trip
// rather than during it. A computation that can raise a condition
// (FIXEDOVERFLOW, ZERODIVIDE) may move only from a block that runs on
// every trip, so it is computed only if the loop's first trip would have
// computed it (Decision 6): the preheader is on the edge into the loop,
// after the test that the loop runs at all (rotate.go). And it may move
// only if nothing in the loop changes what an ON-unit can see, so that an
// ON-unit entered for it sees what it would have (Decision 5).

// LoopInvariants is the pass.
func LoopInvariants(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 {
		return
	}

	for {
		g := NewGraph(r)
		moved := false

		// Innermost first: Loops has outer loops before inner ones.
		for i := len(g.Loops) - 1; i >= 0 && !moved; i-- {
			moved = hoist(r, g, g.Loops[i], s)
		}

		if !moved {
			return
		}
	}
}

// hoist moves loop l's invariant computations into a preheader, reporting
// whether it moved any.
func hoist(r *ir.Routine, g *Graph, l *Loop, s *Storage) bool {
	if g.IsEntry(l.Header) {
		return false
	}

	// What the loop does, all of it.
	var all []Effects

	visible := false

	for _, b := range l.Blocks {
		for _, st := range b.Stmts {
			e := s.StmtEffects(st)
			all = append(all, e)

			for _, p := range e.Writes {
				if s.OnVisible(p) {
					visible = true
				}
			}

			if len(e.Calls) > 0 {
				visible = true
			}
		}

		all = append(all, s.TermEffects(b.End))
	}

	invariant := func(v ir.Value) bool {
		slots := slotsOf(v)

		for _, e := range all {
			if changesAny(s, e, slots) {
				return false
			}
		}

		return true
	}

	// The blocks that run on every trip: those dominating every latch.
	everyTrip := func(b *ir.Block) bool {
		for _, latch := range l.Latches {
			if !g.Dominates(b, latch) {
				return false
			}
		}

		return true
	}

	var (
		hoisted []ir.Stmt
		keys    = map[string]*ir.Slot{}
	)

	for _, b := range l.Blocks {
		// Only the loop's own blocks, not an inner loop's, whose
		// computations that loop has already hoisted to its preheader,
		// which is this loop's.
		if g.LoopOf(b) != l {
			continue
		}

		raising := everyTrip(b) && !visible

		// What the block's test computes only some of the time (the
		// right-hand side of an & or an |: cse.go's guardedValues)
		// isn't computed on every trip, whatever its block is: IF M ^= 0
		// & 100 / M > 3 must not divide before the loop.
		guarded := guardedValues(b.End)

		rw := &rewriter{value: func(v ir.Value) ir.Value {
			if !isComputation(v) || !invariant(v) {
				return v
			}

			if canRaise(v) && (!raising || guarded[v]) {
				return v
			}

			key := exprKey(v)

			temp := keys[key]
			if temp == nil {
				temp = newTemporary(r, "$H", "a loop's invariant")
				keys[key] = temp
				hoisted = append(hoisted, &ir.Assign{To: ir.Mem{Slot: temp}, Value: ir.CloneValue(v)})
			}

			return &ir.Load{From: ir.Mem{Slot: temp}, W: ir.Long}
		}}

		rw.stmts(b.Stmts)
		rw.term(b.End)
	}

	if len(hoisted) == 0 {
		return false
	}

	preheader(r, g, l, hoisted)

	return true
}

// canRaise reports whether computing a value can raise a condition.
func canRaise(v ir.Value) bool {
	w := &walker{s: &Storage{sum: &Summary{byName: map[string]*ir.Routine{}}}, collect: &Effects{}}
	w.value(ir.CloneValue(v))

	return w.collect.Raises
}

// preheader puts the statements given in a new block on every edge into
// loop l from outside it, laid out just before the header.
func preheader(r *ir.Routine, g *Graph, l *Loop, stmts []ir.Stmt) {
	header := l.Header
	pre := &ir.Block{Name: header.Name + "P", Note: "a loop's invariants", Stmts: stmts, End: &ir.Jump{To: header}, Inline: header.Inline}

	for _, p := range g.Preds(header) {
		if l.Contains(p) {
			continue
		}

		switch end := p.End.(type) {
		case *ir.Jump:
			end.To = pre
		case *ir.Branch:
			if end.Then == header {
				end.Then = pre
			}

			if end.Else == header {
				end.Else = pre
			}
		case *ir.Switch:
			for i, t := range end.Targets {
				if t == header {
					end.Targets[i] = pre
				}
			}

			if end.Default == header {
				end.Default = pre
			}
		}
	}

	at := slices.Index(r.Blocks, header)
	r.Blocks = slices.Insert(r.Blocks, at, pre)
}
