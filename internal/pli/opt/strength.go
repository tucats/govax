package opt

import (
	"maps"
	"slices"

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
// # Any subscript with a multiplication in it
//
// The same is done for a longword element whose subscript multiplies:
//
//	DO K = 1 TO N;
//	    C(I, J) = C(I, J) + A(I, K) * B(K, J);
//
// B is 40 by 40, so B(K, J)'s element number is K*40 + J, and the loop
// computes it on every trip:
//
//	        MULL3   R9,#40,R1               ; K*40
//	        ADDL2   R7,R1                   ; + J
//	        ...B-164(FP)[R1]...
//
// K steps by 1, and nothing in the loop changes J, so K*40 + J steps by
// 40. A temporary set to K*40 + J before the loop and stepped by 40
// where K is stepped is the subscript, with no multiplication and no
// addition:
//
//	        ...B-164(FP)[R6]...
//	        ADDL2   #40,R6
//
// What is replaced is the largest part of a subscript that is a constant
// times the loop's variable, plus or minus values the loop doesn't
// change (compiler texts call such a value a "linear function of the
// induction variable"), if it has a multiplication in it: without one,
// the temporary would only trade one addition for another and take a
// register to do it.
//
// A subscript's arithmetic may be moved (Decision 6 of
// docs/planning/PHASE-131 - PLI optimizer.md): the temporary's first
// value is computed on the way into the loop, and its last step, like
// the variable's own, makes a value no trip uses.
//
// # When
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

	// The slots the loop stores into: a subscript's other parts must
	// read none of them.
	changed := map[*ir.Slot]bool{}

	for _, b := range l.Blocks {
		for _, st := range b.Stmts {
			for _, p := range s.StmtEffects(st).Writes {
				if p.Kind == InFrame && p.Slot != nil {
					changed[p.Slot] = true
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

		// The subscripts that multiply (the file's comment, "Any
		// subscript with a multiplication in it").
		lin := &linearParts{r: r, s: s, ind: ind, changed: changed, temps: map[string]*ir.Slot{}}
		lin.reduce(l)

		if len(scales) == 0 && len(lin.first) == 0 {
			continue
		}

		first := lin.first
		steps := slices.Clone(lin.steps)

		// (In the scales' order, so that the same program compiles to
		// the same code every time.)
		for _, scale := range slices.Sorted(maps.Keys(scales)) {
			temp := scales[scale]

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

// linearParts finds, in a loop's subscripts, the parts that are a
// constant times the loop's variable plus what the loop doesn't change,
// and replaces each with a temporary stepped with the variable.
type linearParts struct {
	r   *ir.Routine
	s   *Storage
	ind induction

	// changed are the slots the loop stores into.
	changed map[*ir.Slot]bool

	// temps are the temporaries made, by the key of the value each
	// stands for (one value in two subscripts has one temporary). first
	// are the assignments that give them their first values, for the
	// loop's preheader, and steps those that step them.
	temps        map[string]*ir.Slot
	first, steps []ir.Stmt
}

// mostStepped is how many subscripts' parts one loop variable has
// stepped for it: each wants a register for the whole loop.
const mostStepped = 4

// reduce goes through every place of loop l.
func (x *linearParts) reduce(l *Loop) {
	places := &rewriter{inner: true, writes: true}
	places.mem = func(m ir.Mem) ir.Mem {
		if m.Index != nil {
			m.Index = x.replace(m.Index)
		}

		return m
	}

	for _, b := range l.Blocks {
		// (The variable's own step is left as it is.)
		for i, st := range b.Stmts {
			if b != x.ind.block || i != x.ind.at {
				places.stmt(st)
			}
		}

		places.term(b.End)
	}
}

// replace is subscript value v with its largest such parts replaced by
// reads of their temporaries.
func (x *linearParts) replace(v ir.Value) ir.Value {
	if coef, multiplies, ok := x.linear(v); ok && coef != 0 && multiplies {
		key := exprKey(v)

		temp := x.temps[key]
		if temp == nil {
			if key == "" || len(x.temps) >= mostStepped || !fits(coef*x.ind.step) {
				return v
			}

			temp = newTemporary(x.r, "$S", "a subscript's part, stepped with its loop")
			x.temps[key] = temp

			x.first = append(x.first, &ir.Assign{To: ir.Mem{Slot: temp}, Value: ir.CloneValue(v)})
			x.steps = append(x.steps, &ir.Assign{To: ir.Mem{Slot: temp}, Value: &ir.Op{Kind: ir.Add,
				Left: &ir.Load{From: ir.Mem{Slot: temp}, W: ir.Long}, Right: &ir.Const{Value: coef * x.ind.step, W: ir.Long}}})
		}

		return &ir.Load{From: ir.Mem{Slot: temp}, W: ir.Long}
	}

	// Not the whole of it: its operands, then.
	if op, isOp := v.(*ir.Op); isOp {
		op.Left = x.replace(op.Left)

		if op.Right != nil {
			op.Right = x.replace(op.Right)
		}
	}

	return v
}

// linear reports whether value v is coef times the loop's variable, plus
// or minus values the loop doesn't change, and whether it has a
// multiplication in it. coef is 0 for a value the loop doesn't change at
// all.
func (x *linearParts) linear(v ir.Value) (coef int64, multiplies, ok bool) {
	switch v := v.(type) {
	case *ir.Const:
		return 0, false, v.W == ir.Long

	case *ir.Load:
		if v.W != ir.Long || !plainSlot(v.From) {
			return 0, false, false
		}

		slot := v.From.Slot

		if slot == x.ind.slot {
			return 1, false, true
		}

		// A slot of this routine's that nothing in the loop changes:
		// the loop's own statements don't, and nothing else can (no
		// call is made in such a loop, and what an ON-unit or an
		// address could reach is left out).
		p := whole(slot)

		if x.changed[slot] || slot.Routine != x.r || x.s.OnVisible(p) || x.s.Escaping(p) || x.s.reachedByNested(slot) ||
			x.s.sum.given(slot) {
			return 0, false, false
		}

		return 0, false, true

	case *ir.Op:
		a, am, okA := x.linear(v.Left)
		if !okA {
			return 0, false, false
		}

		if v.Kind == ir.Neg {
			return -a, am, true
		}

		b, bm, okB := x.linear(v.Right)
		if !okB {
			return 0, false, false
		}

		switch v.Kind {
		case ir.Add:
			return a + b, am || bm, fits(a + b)
		case ir.Sub:
			return a - b, am || bm, fits(a - b)
		case ir.Mul:
			// By a constant: the other side's multiple, that many
			// times. (A product of two values the loop doesn't change
			// is one more such value.)
			if k, isConst := v.Right.(*ir.Const); isConst && a != 0 {
				return a * k.Value, true, fits(a * k.Value)
			}

			if k, isConst := v.Left.(*ir.Const); isConst && b != 0 {
				return b * k.Value, true, fits(b * k.Value)
			}

			return 0, false, a == 0 && b == 0
		}
	}

	return 0, false, false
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
