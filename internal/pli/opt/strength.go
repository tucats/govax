package opt

import (
	"github.com/tucats/govax/internal/pli/ir"
)

// Strength reduction: an element's byte offset stepped with its loop.
//
//	DO I = 1 TO 200;
//	    INTEREST = BAL(I) * RATE;
//	    BAL(I) = BAL(I) + DEP(I) + INTEREST;
//
// BAL's elements are FIXED DECIMAL(11,2), six bytes, and a packed
// instruction's operand is reached by bytes, so the VAX's indexed mode
// can't scale I for it: the code generator multiplies, for each of the
// three references, on each trip:
//
//	        MOVL    R6,R0
//	        MULL2   #6,R0
//	        MULP    #11,T.BAL-6(FP)[R0],...
//
// I steps by 1 each trip, so I*6 steps by 6: a temporary holding it, set
// once before the loop and stepped where I is, is the index instead, and
// needs no multiplication (the registers pass keeps it in a register):
//
//	        MULP    #11,T.BAL-6(FP)[R7],...
//	        ...
//	        ADDL2   #6,R7
//	        AOBLEQ  #200,R6,...
//
// It applies to a loop's induction variable, a slot the loop changes only
// by adding a constant to it once, and to the places a packed decimal
// operand or a character string has with that variable as their index,
// scaled by more than 1: those the code generator scales by multiplying.
// A longword element's index the indexed mode scales itself, so it is left
// as it is. What the temporary is set to before the loop is computed on
// the way into it, as an invariant is (invariant.go), so the same rules
// keep a multiplication that can overflow from moving.

// StrengthReduction is the pass.
func StrengthReduction(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 {
		return
	}

	for {
		g := NewGraph(r)
		done := false

		for i := len(g.Loops) - 1; i >= 0 && !done; i-- {
			done = reduce(r, g, g.Loops[i], s)
		}

		if !done {
			return
		}
	}
}

// induction is a loop's induction variable: its slot, the statement that
// steps it, and by how much.
type induction struct {
	slot  *ir.Slot
	block *ir.Block
	at    int
	step  int64
}

// inductions are loop l's induction variables.
func inductions(l *Loop, s *Storage) []induction {
	var found []induction

	writes := map[*ir.Slot]int{}

	for _, b := range l.Blocks {
		for i, st := range b.Stmts {
			e := s.StmtEffects(st)

			for _, p := range e.Writes {
				if p.Kind == InFrame && p.Slot != nil {
					writes[p.Slot]++
				}
			}

			if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) {
				if k, ok := stepOf(a); ok {
					found = append(found, induction{a.To.Slot, b, i, k})
				}
			}
		}
	}

	var list []induction

	for _, ind := range found {
		if writes[ind.slot] == 1 && !s.Reachable(whole(ind.slot)) && !s.sum.escaped[ind.slot] && !s.reachedByNested(ind.slot) &&
			!s.sum.givenWritten(ind.slot) {
			list = append(list, ind)
		}
	}

	return list
}

// stepOf is what a store adds to its slot, if it is I = I + k or k + I.
func stepOf(a *ir.Assign) (int64, bool) {
	op, ok := a.Value.(*ir.Op)
	if !ok || op.Kind != ir.Add || a.Value.Width() != ir.Long {
		return 0, false
	}

	isSelf := func(v ir.Value) bool {
		load, ok := v.(*ir.Load)

		return ok && load.From == a.To && load.W == ir.Long
	}

	if k, ok := op.Right.(*ir.Const); ok && isSelf(op.Left) {
		return k.Value, true
	}

	if k, ok := op.Left.(*ir.Const); ok && isSelf(op.Right) {
		return k.Value, true
	}

	return 0, false
}

// reduce reduces loop l's scaled byte-context indexes of its induction
// variables, reporting whether it did any.
func reduce(r *ir.Routine, g *Graph, l *Loop, s *Storage) bool {
	if g.IsEntry(l.Header) {
		return false
	}

	// As invariant.go: no call and no ON-visible store in the loop, so
	// computing the first value before it is safe.
	for _, b := range l.Blocks {
		for _, st := range b.Stmts {
			e := s.StmtEffects(st)
			if len(e.Calls) > 0 {
				return false
			}

			for _, p := range e.Writes {
				if s.OnVisible(p) {
					return false
				}
			}
		}
	}

	for _, ind := range inductions(l, s) {
		scales := map[int]*ir.Slot{}

		for _, b := range l.Blocks {
			for _, st := range b.Stmts {
				byteMems(st, nil, func(m *ir.Mem) { reduceMem(r, m, ind, scales) })
			}

			byteMems(nil, b.End, func(m *ir.Mem) { reduceMem(r, m, ind, scales) })
		}

		if len(scales) == 0 {
			continue
		}

		var first []ir.Stmt

		steps := make([]ir.Stmt, 0, len(scales))

		for scale, temp := range scales {
			first = append(first, &ir.Assign{To: ir.Mem{Slot: temp}, Value: &ir.Op{Kind: ir.Mul,
				Left: &ir.Load{From: ir.Mem{Slot: ind.slot}, W: ir.Long}, Right: &ir.Const{Value: int64(scale), W: ir.Long}}})
			steps = append(steps, &ir.Assign{To: ir.Mem{Slot: temp}, Value: &ir.Op{Kind: ir.Add,
				Left: &ir.Load{From: ir.Mem{Slot: temp}, W: ir.Long}, Right: &ir.Const{Value: ind.step * int64(scale), W: ir.Long}}})
		}

		// The steps go just before the variable's own, so that a test
		// joined after it (rotate.go's joinTest) still ends the block.
		b := ind.block
		b.Stmts = append(b.Stmts[:ind.at], append(steps, b.Stmts[ind.at:]...)...)

		preheader(r, g, l, first)

		return true
	}

	return false
}

// reduceMem makes a place indexed by the induction variable times a scale
// more than 1 indexed by bytes, by the temporary that holds that product.
func reduceMem(r *ir.Routine, m *ir.Mem, ind induction, scales map[int]*ir.Slot) {
	load, ok := m.Index.(*ir.Load)
	if !ok || m.Scale <= 1 || load.W != ir.Long || !plainSlot(load.From) || load.From.Slot != ind.slot || m.Deferred || m.Frame != nil {
		return
	}

	temp := scales[m.Scale]
	if temp == nil {
		temp = newTemporary(r, "$S", "an element's offset, stepped with its loop")
		scales[m.Scale] = temp
	}

	m.Index = &ir.Load{From: ir.Mem{Slot: temp}, W: ir.Long}
	m.Scale = 1
}

// byteMems calls f on each place a statement or terminator reaches by
// bytes: a packed decimal operand's, a character string's.
func byteMems(st ir.Stmt, t ir.Terminator, f func(*ir.Mem)) {
	packed := func(p *ir.Packed) { f(&p.At) }
	text := func(x *ir.Text) { f(&x.At) }

	var cond func(ir.Cond)

	cond = func(c ir.Cond) {
		switch c := c.(type) {
		case *ir.DecimalCmp:
			if len(c.Before) == 0 {
				packed(&c.Left)
				packed(&c.Right)
			}
		case *ir.TextCmp:
			if len(c.Before) == 0 {
				text(&c.Left)
				text(&c.Right)
			}
		case *ir.And:
			cond(c.Left)
			cond(c.Right)
		case *ir.Or:
			cond(c.Left)
			cond(c.Right)
		case *ir.Not:
			cond(c.Of)
		}
	}

	switch s := st.(type) {
	case *ir.Decimal:
		packed(&s.To)
		packed(&s.Left)
		packed(&s.Right)
	case *ir.Shift:
		packed(&s.To)
		packed(&s.From)
	case *ir.LongToPacked:
		packed(&s.To)
	case *ir.PackedToLong:
		packed(&s.From)
	case *ir.Move:
		text(&s.To)
		text(&s.From)
	}

	if b, ok := t.(*ir.Branch); ok {
		cond(b.If)
	}
}
