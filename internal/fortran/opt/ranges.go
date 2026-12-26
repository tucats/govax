package opt

import (
	"math"
	"math/bits"
	"slices"

	"github.com/tucats/govax/internal/fortran/ir"
)

// Ranges: what the compiler can do once it knows between which numbers an
// integer lies (docs/planning/PHASE-206 - FORTRAN performance.md, subtask 6).
//
//	      DO 70 I = 1, 20000
//	         T = MOD(I, 64)
//	         IF (MOD(N, 2) .EQ. 0) ...
//
// MOD has no instruction of its own on a VAX. Lowering writes it as its
// definition, I - (I/64)*64, three instructions with a division among them:
//
//	      DIVL3   #64,R6,R0
//	      MULL2   #64,R0
//	      SUBL3   R0,R6,R7
//
// For a number that isn't negative, the remainder after dividing by a power
// of two is just its low bits, which one instruction masks out:
//
//	      BICL3   #-64,R6,R7          ; clear all but the low six bits
//
// That is only right if I can't be negative: MOD(-3, 64) is -3, and the low
// six bits of -3 are 61. Here I is a DO variable that starts at 1 and goes
// up, so it can't be, but the compiler has to work that out, for I and for
// every other value a statement like this uses. That is what this file is:
// an analysis that finds, for each integer variable at each statement, the
// lowest and the highest value it can have there (its "range", or
// "interval"), and a handful of rewrites that are right only in some ranges.
//
// # The rewrites
//
//   - MOD(X, M), M a constant, where X is surely between -M and M: X itself.
//   - MOD(X, M), M a power of two, where X is surely not negative: X's low
//     bits (X .AND. M-1).
//   - MOD(X, M) compared with 0, M a power of two: whether X's low bits are
//     0, whatever X's sign (a number is divisible by 8 exactly when its low
//     three bits are 0, negative or not). For M = 2 that is one bit, which
//     BLBC and BLBS test and branch on at once.
//   - A test whose answer the ranges settle (IF (I .GT. 0) in a loop from 1,
//     or an arithmetic IF of a number that is surely positive) becomes a
//     jump, and what it guarded goes or stays for good. ABS, MIN, and MAX
//     are tests in the IR, so ABS of a number that isn't negative costs
//     nothing.
//   - A subscript check (/CHECK=BOUNDS, ir.InRange) of a subscript that is
//     surely within its bounds is taken away.
//   - Constants multiplied in turn are multiplied once: 2*T*4 is T*8.
//
// # The analysis
//
// An interval is a pair of numbers, lo and hi: the value is somewhere from
// lo to hi. "Nothing is known" is the whole range of a longword.
//
// The analysis follows the routine's code forward from its entry, keeping an
// interval for each variable it tracks:
//
//   - an assignment gives its variable the interval of the value assigned,
//     worked out from its operands' intervals: [1,10] + [2,3] is [3,13];
//   - a test narrows what it tested on each way out: after IF (K .GT. 100)
//     K is [101, hi] where the test was true and [lo, 100] where it wasn't;
//   - where two ways meet, a variable has the smallest interval that holds
//     both of its intervals (the "join").
//
// A loop is a way that comes back to where it started, so the intervals at
// its top depend on those at its bottom, and the analysis goes round until
// nothing changes. For I = I + 1 that could take two thousand million
// rounds, so after a few rounds at one block a bound that is still moving
// is thrown all the way out, to the largest or smallest longword
// ("widening"). The loop's own test usually brings it back: K .LE. 100 on
// the way round makes the top of the loop [1, 101] again, which a last pass
// with no widening finds ("narrowing").
//
// # Overflow
//
// VAX FORTRAN doesn't trap integer overflow unless /CHECK=OVERFLOW asks: a
// sum past the largest longword wraps round to a negative number, and
// programs use that (a random number generator's SEED*1103515245 + 12345).
// So an interval that could pass either end of a longword is "nothing is
// known", not a large number: after such a sum the value may be anything.
//
// There is one exception, and without it a DO loop to a limit N that isn't a
// constant would teach nothing, since I + 1 can wrap if N is the largest
// longword. The language says a DO variable isn't to overflow, and the
// optimizer already takes a program at its word on that (do limits: such a
// loop never ends under /OPTIMIZE). So the statement that steps a DO
// variable (ir.Assign's Steps) is taken not to wrap.
//
// # Which variables
//
// A variable is tracked if every statement that changes it is plain to see
// here: a longword of the routine's own, each use of it the whole of it as
// a value, its address never given away (a call, an I/O statement, or an
// internal procedure could then change it), not in COMMON, not VOLATILE, not
// sharing storage, and not a RECURSIVE routine's static variable. At the
// routine's entry nothing is known of any of them: a static variable has
// whatever the last call left.

// interval is a range of a Long's values: from lo to hi, both included.
type interval struct {
	lo, hi int64
}

// anything is the interval of a Long nothing is known of.
var anything = interval{math.MinInt32, math.MaxInt32}

// exactly is the interval of one value.
func exactly(n int64) interval {
	return interval{n, n}
}

// within is lo to hi if both are a Long's values, and anything if not: a
// result that could pass either end of a longword has wrapped.
func within(lo, hi int64) interval {
	if lo < anything.lo || hi > anything.hi {
		return anything
	}

	return interval{lo, hi}
}

// join is the smallest interval that holds both.
func (a interval) join(b interval) interval {
	return interval{min(a.lo, b.lo), max(a.hi, b.hi)}
}

// meet is what both hold, and whether that is anything at all.
func (a interval) meet(b interval) (interval, bool) {
	c := interval{max(a.lo, b.lo), min(a.hi, b.hi)}

	return c, c.lo <= c.hi
}

// widenAfter is how many times the intervals at a loop's top may grow before
// a bound still moving is thrown out to the end of the longword's range.
const widenAfter = 6

// rangeFinder is the analysis of one routine.
type rangeFinder struct {
	r *ir.Routine
	g *Graph

	// index numbers the tracked cells.
	index map[*ir.Cell]int

	// in is each block's intervals where it starts, one for each tracked
	// cell; nil for a block not reached yet. grown counts how often each
	// block's have grown.
	in    map[*ir.Block][]interval
	grown map[*ir.Block]int

	// heads are the blocks a way comes back to: the tops of loops, where
	// widening is done (findHeads).
	heads map[*ir.Block]bool
}

// rangeRounds is how many times Ranges looks at a routine at most.
const rangeRounds = 4

// Ranges is the pass.
//
// It comes after forward and dead code, which give it constants to work
// with, and what it does gives them work in turn: a test it settles leaves
// blocks nothing reaches and stores nothing reads, and with those gone a
// constant may reach further, and a range be narrower. So after a round
// that changed something it runs those passes again, and then itself, until
// a round changes nothing. (The passes are held to finding nothing on a
// second run of the whole list, TestPassesOnCorpus; this is what makes that
// so here.)
func Ranges(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	for range rangeRounds {
		f := &rangeFinder{r: r, g: NewGraph(r), index: map[*ir.Cell]int{}, in: map[*ir.Block][]interval{}, grown: map[*ir.Block]int{}}
		f.track()
		f.solve()

		if !f.rewrite() {
			return
		}

		Forward(r)
		Unreachable(r)
		Temporaries(r)
		DeadCode(r)
	}
}

// track chooses the cells to follow (see "Which variables" above).
func (f *rangeFinder) track() {
	s := NewStorage(f.r)

	// Every use of a cell must be of the whole of it, as a Long: a store to
	// two of its bytes would change its value with no assignment to show
	// for it. (Lowering writes no such store to an integer variable today;
	// the test makes one.) That also says the cell is a longword, of any
	// kind, the compiler's own among them: what an entry point stores
	// before the first block (a dummy's address, which entry point it was)
	// is covered by knowing nothing at an entry, and a cell FTNRTL fills in
	// has its address out.
	wholly, partly := map[*ir.Cell]bool{}, map[*ir.Cell]bool{}

	w := memWalker{visit: func(m *ir.Mem, role memRole, _ bool) {
		switch {
		case m.Cell == nil:
		case !exact(m, ir.Long) || role == roleAddress || role == roleText:
			partly[m.Cell] = true
		default:
			wholly[m.Cell] = true
		}
	}}

	for _, b := range f.r.Blocks {
		for _, st := range b.Stmts {
			w.stmt(st)
		}

		w.terminator(b.End)
	}

	for _, c := range f.r.Cells {
		if !wholly[c] || partly[c] {
			continue
		}

		// ChangedByCall is so for a cell in COMMON, one whose address is
		// out, a VOLATILE one, and a RECURSIVE routine's static one.
		if s.ChangedByCall(s.Whole(&ir.Mem{Cell: c, T: c.T})) || s.overlapsAnother(c) {
			continue
		}

		f.index[c] = len(f.index)
	}
}

// tracked is the number of the cell m is the whole of, if it is tracked.
func (f *rangeFinder) tracked(m *ir.Mem) (int, bool) {
	if m == nil || m.Cell == nil || !exact(m, ir.Long) {
		return 0, false
	}

	i, ok := f.index[m.Cell]

	return i, ok
}

// solve finds the intervals at the start of every block.
func (f *rangeFinder) solve() {
	if len(f.index) == 0 {
		return
	}

	unknown := make([]interval, len(f.index))
	for i := range unknown {
		unknown[i] = anything
	}

	f.findHeads()

	// Every way into the routine starts knowing nothing.
	var work []*ir.Block

	for _, b := range f.g.Entries {
		f.in[b] = slices.Clone(unknown)
		work = append(work, b)
	}

	for len(work) > 0 {
		b := work[0]
		work = work[1:]

		f.leave(b, f.in[b], func(to *ir.Block, env []interval) {
			if f.arrive(to, env) && !slices.Contains(work, to) {
				work = append(work, to)
			}
		})
	}

	// Narrowing: each block's intervals worked out afresh from the blocks
	// before it, twice over. What the rounds above found is safe, and so is
	// anything worked out from it; this only takes back what widening threw
	// out further than the loop's own tests allow.
	for range 2 {
		for _, b := range f.g.Order {
			if f.g.IsEntry(b) || f.in[b] == nil {
				continue
			}

			var fresh []interval

			for _, from := range f.g.Preds(b) {
				if f.in[from] == nil {
					continue
				}

				f.leave(from, f.in[from], func(to *ir.Block, env []interval) {
					if to != b {
						return
					}

					if fresh == nil {
						fresh = slices.Clone(env)

						return
					}

					for i := range fresh {
						fresh[i] = fresh[i].join(env[i])
					}
				})
			}

			if fresh != nil {
				f.in[b] = fresh
			}
		}
	}
}

// findHeads finds where to widen: the blocks some way comes back to. The
// graph's Order has each block before those it goes on to, loops aside, so
// a way to a block that isn't later in the order is a way back, and every
// loop has one. Only there: a block inside the loop has what the loop's own
// test left of the widened interval, [1, 100] of K after IF (K .GT. 100) GO
// TO 20, and widening that too would throw the test's work away.
func (f *rangeFinder) findHeads() {
	place := map[*ir.Block]int{}
	for i, b := range f.g.Order {
		place[b] = i
	}

	f.heads = map[*ir.Block]bool{}

	for _, b := range f.g.Order {
		for _, to := range f.g.Succs(b) {
			if place[to] <= place[b] {
				f.heads[to] = true
			}
		}
	}
}

// arrive joins env into the intervals block b starts with, and reports
// whether they grew.
func (f *rangeFinder) arrive(b *ir.Block, env []interval) bool {
	was := f.in[b]
	if was == nil {
		f.in[b] = slices.Clone(env)

		return true
	}

	grew := false
	widen := f.heads[b] && f.grown[b] >= widenAfter

	for i := range was {
		j := was[i].join(env[i])
		if j == was[i] {
			continue
		}

		if widen {
			if j.lo < was[i].lo {
				j.lo = anything.lo
			}

			if j.hi > was[i].hi {
				j.hi = anything.hi
			}
		}

		was[i], grew = j, true
	}

	if grew {
		f.grown[b]++
	}

	return grew
}

// leave follows block b from the intervals env at its start to each block
// it can go to, telling arrive of the intervals on that way: env after b's
// statements, narrowed by what b's test says of the way taken. A way the
// test rules out isn't told.
func (f *rangeFinder) leave(b *ir.Block, start []interval, arrive func(to *ir.Block, env []interval)) {
	env := slices.Clone(start)

	for _, st := range b.Stmts {
		f.step(st, env)
	}

	switch t := b.End.(type) {
	case *ir.Branch:
		for _, way := range []struct {
			to    *ir.Block
			sense bool
		}{{t.True, true}, {t.False, false}} {
			narrowed := slices.Clone(env)
			if f.narrow(t.Cond, way.sense, narrowed) {
				arrive(way.to, narrowed)
			}
		}

	case *ir.Sign:
		// The arithmetic IF: negative, zero, or positive.
		for _, way := range []struct {
			to *ir.Block
			in interval
		}{{t.Neg, interval{anything.lo, -1}}, {t.Zero, exactly(0)}, {t.Pos, interval{1, anything.hi}}} {
			narrowed := slices.Clone(env)
			if f.constrain(t.Value, way.in, narrowed) {
				arrive(way.to, narrowed)
			}
		}

	default:
		for _, to := range f.g.Succs(b) {
			arrive(to, env)
		}
	}
}

// step changes env from the intervals before statement st to those after.
func (f *rangeFinder) step(st ir.Stmt, env []interval) {
	switch st := st.(type) {
	case *ir.Assign:
		if i, ok := f.tracked(st.Dst); ok {
			env[i] = f.assigned(st, env)
		}

	case *ir.Call:
		// A function's value: anything. (A call changes no tracked cell
		// otherwise: none has its address out.)
		if i, ok := f.tracked(st.Result); ok {
			env[i] = anything
		}

	case *ir.StackAllocate:
		if i, ok := f.tracked(st.Dst); ok {
			env[i] = anything
		}

	case *ir.StackMark:
		if i, ok := f.tracked(st.Dst); ok {
			env[i] = anything
		}
	}
}

// assigned is the interval of the value st assigns.
func (f *rangeFinder) assigned(st *ir.Assign, env []interval) interval {
	// A DO variable's step doesn't overflow (see "Overflow" above): the sum
	// stops at the end of the range, where any other would be anything. (A
	// step down is written as a subtraction.)
	if op, ok := st.Src.(*ir.Op); ok && st.Steps && op.T == ir.Long && op.Y != nil {
		x, y := f.eval(op.X, env), f.eval(op.Y, env)

		switch op.Op {
		case ir.Add:
			return interval{max(x.lo+y.lo, anything.lo), min(x.hi+y.hi, anything.hi)}
		case ir.Sub:
			return interval{max(x.lo-y.hi, anything.lo), min(x.hi-y.lo, anything.hi)}
		}
	}

	return f.eval(st.Src, env)
}

// eval is the interval of the Long expression e's value, given env.
func (f *rangeFinder) eval(e ir.Expr, env []interval) interval {
	if e == nil || e.Type() != ir.Long {
		return anything
	}

	switch e := e.(type) {
	case *ir.Const:
		return exactly(int64(e.Int()))

	case *ir.Load:
		if i, ok := f.tracked(e.Mem); ok {
			return env[i]
		}

	case *ir.Cmp, *ir.CharCmp:
		// A comparison's value is -1 or 0.
		return interval{-1, 0}

	case *ir.InRange:
		// The value if it is within the bounds; a trap otherwise.
		x := f.eval(e.X, env)
		if in, ok := x.meet(interval{f.eval(e.Low, env).lo, f.eval(e.High, env).hi}); ok {
			return in
		}

	case *ir.Guard:
		return f.eval(e.X, env)

	case *ir.Field:
		// Size bits taken out of a longword, the rest 0.
		if n, ok := e.Size.(*ir.Const); ok && n.Int() >= 0 && n.Int() < 31 {
			return interval{0, int64(1)<<uint(n.Int()) - 1}
		}

	case *ir.CharIndex:
		// A position in a string, or 0.
		return interval{0, anything.hi}

	case *ir.Op:
		return f.operation(e, env)
	}

	return anything
}

// operation is eval for an Op.
func (f *rangeFinder) operation(e *ir.Op, env []interval) interval {
	// MOD is written out as X - (X/M)*M, whose parts taken one by one say
	// far less than the whole does.
	if x, m, ok := modulus(e); ok {
		in := f.eval(x, env)

		switch {
		case in.lo >= 0:
			return interval{0, min(in.hi, m-1)}
		case in.hi <= 0:
			return interval{max(in.lo, 1-m), 0}
		}

		return interval{1 - m, m - 1}
	}

	switch e.Op {
	case ir.Zext:
		// An unsigned byte or word made a longword.
		if n := e.X.Type().Size(); n < 4 {
			return interval{0, int64(1)<<uint(8*n) - 1}
		}

		return anything

	case ir.Cvt:
		// A shorter integer keeps its value; a floating one may be anything.
		if t := e.X.Type(); t.Integer() && t.Size() < 4 {
			half := int64(1) << uint(8*t.Size()-1)

			return interval{-half, half - 1}
		}

		return anything
	}

	x := f.eval(e.X, env)

	switch e.Op {
	case ir.Neg:
		if x.lo == anything.lo {
			return anything
		}

		return interval{-x.hi, -x.lo}

	case ir.Not:
		// Every bit turned over: -X - 1.
		return interval{-x.hi - 1, -x.lo - 1}
	}

	if e.Y == nil {
		return anything
	}

	y := f.eval(e.Y, env)

	switch e.Op {
	case ir.Add:
		return within(x.lo+y.lo, x.hi+y.hi)

	case ir.Sub:
		return within(x.lo-y.hi, x.hi-y.lo)

	case ir.Mul:
		return within(extremes(x.lo*y.lo, x.lo*y.hi, x.hi*y.lo, x.hi*y.hi))

	case ir.Div:
		// Dividing by what may be 0 says nothing; and the smallest longword
		// divided by -1 overflows.
		if y.lo <= 0 && y.hi >= 0 || (x.lo == anything.lo && y.lo <= -1 && y.hi >= -1) {
			return anything
		}

		// Go's division cuts toward zero, as DIVL's does.
		return within(extremes(x.lo/y.lo, x.lo/y.hi, x.hi/y.lo, x.hi/y.hi))

	case ir.And:
		// A number that isn't negative has no bit above its top one, and
		// .AND. sets none.
		switch {
		case x.lo >= 0 && y.lo >= 0:
			return interval{0, min(x.hi, y.hi)}
		case x.lo >= 0:
			return interval{0, x.hi}
		case y.lo >= 0:
			return interval{0, y.hi}
		}

	case ir.Or, ir.Xor:
		// Of two numbers that aren't negative: no bit above the higher
		// one's top bit.
		if x.lo >= 0 && y.lo >= 0 {
			return interval{0, int64(1)<<uint(bits.Len64(uint64(max(x.hi, y.hi)))) - 1}
		}

	case ir.Ash:
		// A shift by a constant: left is a multiplication, right a division
		// that rounds down.
		if y.lo != y.hi {
			return anything
		}

		switch n := y.lo; {
		case n >= 0 && n < 31:
			return within(x.lo<<uint(n), x.hi<<uint(n))
		case n < 0 && n > -32:
			return interval{x.lo >> uint(-n), x.hi >> uint(-n)}
		}
	}

	return anything
}

// extremes are the least and the greatest of four numbers.
func extremes(a, b, c, d int64) (lo, hi int64) {
	return min(a, b, c, d), max(a, b, c, d)
}

// modulus reports whether e is MOD(x, m) as lowering writes it, x -
// (x/m)*m, with m a constant other than 0, and gives x and m's size.
// MOD(x, -8) is MOD(x, 8): the remainder has x's sign.
func modulus(e ir.Expr) (x ir.Expr, m int64, ok bool) {
	sub, is := e.(*ir.Op)
	if !is || sub.Op != ir.Sub || sub.T != ir.Long {
		return nil, 0, false
	}

	mul, is := sub.Y.(*ir.Op)
	if !is || mul.Op != ir.Mul || mul.T != ir.Long {
		return nil, 0, false
	}

	div, is := mul.X.(*ir.Op)
	if !is || div.Op != ir.Div || div.T != ir.Long {
		return nil, 0, false
	}

	by, is := mul.Y.(*ir.Const)
	again, same := div.Y.(*ir.Const)

	if !is || !same || by.Int() != again.Int() || by.Int() == 0 || by.Int() == math.MinInt32 {
		return nil, 0, false
	}

	if ir.ExprText(sub.X) != ir.ExprText(div.X) {
		return nil, 0, false
	}

	m = int64(by.Int())
	if m < 0 {
		m = -m
	}

	return sub.X, m, true
}

// narrow changes env to what is known where the condition cond came out as
// sense says, and reports whether it can come out so at all.
func (f *rangeFinder) narrow(cond ir.Expr, sense bool, env []interval) bool {
	switch e := cond.(type) {
	case *ir.Op:
		switch {
		case e.Op == ir.Not:
			return f.narrow(e.X, !sense, env)

		// Both true where .AND. is; both false where .OR. isn't. The other
		// way round says nothing of either alone.
		case (e.Op == ir.And && sense) || (e.Op == ir.Or && !sense):
			return f.narrow(e.X, sense, env) && f.narrow(e.Y, sense, env)
		}

	case *ir.Cmp:
		if e.X.Type() != ir.Long || e.Y.Type() != ir.Long {
			return true
		}

		op := e.Op
		if !sense {
			op = contrary(op)
		}

		x, y := f.eval(e.X, env), f.eval(e.Y, env)

		// What each side must be for the comparison to hold.
		var wantX, wantY interval

		switch op {
		case ir.Eq:
			wantX, wantY = y, x
		case ir.Lt:
			wantX, wantY = interval{anything.lo, y.hi - 1}, interval{x.lo + 1, anything.hi}
		case ir.Le:
			wantX, wantY = interval{anything.lo, y.hi}, interval{x.lo, anything.hi}
		case ir.Gt:
			wantX, wantY = interval{y.lo + 1, anything.hi}, interval{anything.lo, x.hi - 1}
		case ir.Ge:
			wantX, wantY = interval{y.lo, anything.hi}, interval{anything.lo, x.hi}
		case ir.Ne:
			// Only a single value can be ruled out, and only at an end.
			wantX, wantY = without(x, y), without(y, x)
		default:
			return true
		}

		return f.constrain(e.X, wantX, env) && f.constrain(e.Y, wantY, env)
	}

	return true
}

// without is a with b's value taken off its end, if b is one value there.
func without(a, b interval) interval {
	if b.lo != b.hi {
		return a
	}

	switch b.lo {
	case a.lo:
		a.lo++
	case a.hi:
		a.hi--
	}

	return a
}

// contrary is the comparison that holds exactly when op doesn't.
func contrary(op ir.Operator) ir.Operator {
	switch op {
	case ir.Eq:
		return ir.Ne
	case ir.Ne:
		return ir.Eq
	case ir.Lt:
		return ir.Ge
	case ir.Ge:
		return ir.Lt
	case ir.Gt:
		return ir.Le
	case ir.Le:
		return ir.Gt
	}

	// An unsigned comparison: nothing is made of it.
	return ir.Add
}

// constrain notes that e's value is in want: it reports whether that can
// be, and if e is a tracked cell's value, narrows the cell's interval.
func (f *rangeFinder) constrain(e ir.Expr, want interval, env []interval) bool {
	in, ok := f.eval(e, env).meet(want)
	if !ok {
		return false
	}

	if load, is := e.(*ir.Load); is {
		if i, tracked := f.tracked(load.Mem); tracked {
			env[i] = in
		}
	}

	return true
}

// settled reports whether the condition cond is known to come out one way,
// and which.
func (f *rangeFinder) settled(cond ir.Expr, env []interval) (value, known bool) {
	switch e := cond.(type) {
	case *ir.Op:
		switch e.Op {
		case ir.Not:
			value, known = f.settled(e.X, env)

			return !value, known

		case ir.And, ir.Or:
			x, xKnown := f.settled(e.X, env)
			y, yKnown := f.settled(e.Y, env)

			// One operand decides it if it is what the operator stops at:
			// a false for .AND., a true for .OR.
			stops := e.Op == ir.Or

			switch {
			case xKnown && x == stops, yKnown && y == stops:
				// The second operand's deciding it is only so if the
				// first can be skipped: it has no call (lowering took
				// those out), so it can.
				return stops, true
			case xKnown && yKnown:
				return !stops, true
			}
		}

	case *ir.Cmp:
		if e.X.Type() != ir.Long || e.Y.Type() != ir.Long {
			return false, false
		}

		x, y := f.eval(e.X, env), f.eval(e.Y, env)

		switch e.Op {
		case ir.Eq:
			return x.lo == x.hi && x == y, (x.lo == x.hi && x == y) || apart(x, y)
		case ir.Ne:
			return apart(x, y), (x.lo == x.hi && x == y) || apart(x, y)
		case ir.Lt:
			return x.hi < y.lo, x.hi < y.lo || x.lo >= y.hi
		case ir.Le:
			return x.hi <= y.lo, x.hi <= y.lo || x.lo > y.hi
		case ir.Gt:
			return x.lo > y.hi, x.lo > y.hi || x.hi <= y.lo
		case ir.Ge:
			return x.lo >= y.hi, x.lo >= y.hi || x.hi < y.lo
		}
	}

	return false, false
}

// apart reports whether two intervals share no value.
func apart(a, b interval) bool {
	return a.hi < b.lo || b.hi < a.lo
}

// rewrite makes the changes the intervals allow, and reports whether it
// made any.
func (f *rangeFinder) rewrite() bool {
	changed := false

	for _, b := range f.r.Blocks {
		// A block nothing reaches has no intervals: left for Unreachable.
		start := f.in[b]
		if start == nil && len(f.index) > 0 {
			continue
		}

		env := slices.Clone(start)
		c := &rangeChanger{f: f, env: env, changed: &changed}

		for _, st := range b.Stmts {
			c.stmt(st)
			f.step(st, env)
		}

		switch t := b.End.(type) {
		case *ir.Branch:
			t.Cond = c.condition(t.Cond)

			if value, known := f.settled(t.Cond, env); known {
				to := t.False
				if value {
					to = t.True
				}

				b.End = ir.NewJump(t.Source(), to)
				changed = true
			}

		case *ir.Switch:
			t.Index = c.expr(t.Index)

		case *ir.Sign:
			t.Value = c.expr(t.Value)

			// An arithmetic IF whose value is surely negative, zero, or
			// positive goes one way.
			var to *ir.Block

			switch in := f.eval(t.Value, env); {
			case in.lo > 0:
				to = t.Pos
			case in.hi < 0:
				to = t.Neg
			case in == exactly(0):
				to = t.Zero
			}

			if to != nil {
				b.End = ir.NewJump(t.Source(), to)
				changed = true
			}

		case *ir.Return:
			if t.Value != nil {
				t.Value = c.expr(t.Value)
			}

		case *ir.IndirectJump:
			t.Through = c.mem(t.Through)
		}
	}

	return changed
}

// rangeChanger rewrites the expressions of one block's statements by the
// intervals env, which rewrite keeps to the statement at hand. An
// expression that changes is built again, never changed where it is:
// lowering may use one tree in several statements.
type rangeChanger struct {
	f   *rangeFinder
	env []interval

	// changed is set when one of the rewrites is made.
	changed *bool
}

// stmt rewrites what st computes.
func (c *rangeChanger) stmt(st ir.Stmt) {
	switch st := st.(type) {
	case *ir.Assign:
		st.Dst = c.mem(st.Dst)
		st.Src = c.expr(st.Src)

	case *ir.CharMove:
		st.Dst, st.Src = c.text(st.Dst), c.text(st.Src)

	case *ir.Call:
		for i, a := range st.Args {
			st.Args[i].Ref = c.mem(a.Ref)

			if a.Value != nil {
				st.Args[i].Value = c.expr(a.Value)
			}
		}

		st.Through, st.Result = c.mem(st.Through), c.mem(st.Result)

	case *ir.StackAllocate:
		st.Size = c.expr(st.Size)

	case *ir.StackRelease:
		st.To = c.expr(st.To)
	}
}

// text rewrites a CHARACTER value's place and length.
func (c *rangeChanger) text(t ir.Text) ir.Text {
	return ir.Text{Mem: c.mem(t.Mem), Len: c.expr(t.Len)}
}

// mem rewrites what finding the place m computes: its subscript and its
// address. A place that doesn't change is returned as it is.
func (c *rangeChanger) mem(m *ir.Mem) *ir.Mem {
	if m == nil || (m.Index == nil && m.Ptr == nil) {
		return m
	}

	index, ptr := m.Index, m.Ptr

	if index != nil {
		index = c.expr(index)
	}

	if ptr != nil {
		ptr = c.expr(ptr)
	}

	if index == m.Index && ptr == m.Ptr {
		return m
	}

	n := *m
	n.Index, n.Ptr = index, ptr

	return &n
}

// condition rewrites a branch's condition: its tests of MOD by a power of
// two against 0 and of one bit, and the rest as any expression.
func (c *rangeChanger) condition(e ir.Expr) ir.Expr {
	switch e := e.(type) {
	case *ir.Op:
		switch e.Op {
		case ir.Not:
			if x := c.condition(e.X); x != e.X {
				return &ir.Op{Op: ir.Not, T: e.T, X: x}
			}

			return e

		case ir.And, ir.Or:
			x, y := c.condition(e.X), c.condition(e.Y)
			if x != e.X || y != e.Y {
				return &ir.Op{Op: e.Op, T: e.T, X: x, Y: y}
			}

			return e
		}

	case *ir.Cmp:
		if test := c.bits(e); test != nil {
			return test
		}
	}

	return c.expr(e)
}

// bits is the comparison e as a test of bits, if it is MOD by a power of two
// compared with 0, or one bit compared with 0 or 1; nil otherwise.
//
// A branch on a value that isn't a comparison goes by the value's low bit
// (BLBS, BLBC: codegen's branchTo), so "X is odd" is X itself as a
// condition, and "X is even" is .NOT. X.
func (c *rangeChanger) bits(e *ir.Cmp) ir.Expr {
	if (e.Op != ir.Eq && e.Op != ir.Ne) || e.X.Type() != ir.Long {
		return nil
	}

	with, ok := e.Y.(*ir.Const)
	if !ok || with.T != ir.Long {
		return nil
	}

	x := c.expr(e.X)

	// MOD(X, M) = 0 with M a power of two, for X of either sign: X's low
	// bits are 0.
	if of, m, is := modulus(x); is && m&(m-1) == 0 && with.Int() == 0 {
		if m == 1 {
			// MOD(X, 1) is 0.
			return nil
		}

		x = &ir.Op{Op: ir.And, T: ir.Long, X: of, Y: ir.LongConst(int32(m - 1))}
		*c.changed = true
	}

	// One bit, X .AND. 1, is 0 or 1: equal to 1, or not equal to 0, is the
	// bit itself.
	and, ok := x.(*ir.Op)
	if !ok || and.Op != ir.And || (with.Int() != 0 && with.Int() != 1) {
		if x != e.X {
			return &ir.Cmp{Op: e.Op, X: x, Y: e.Y}
		}

		return nil
	}

	var bit ir.Expr

	switch one, isOne := and.Y.(*ir.Const); {
	case isOne && one.Int() == 1:
		bit = and.X
	default:
		if one, isOne = and.X.(*ir.Const); isOne && one.Int() == 1 {
			bit = and.Y
		}
	}

	if bit == nil {
		if x != e.X {
			return &ir.Cmp{Op: e.Op, X: x, Y: e.Y}
		}

		return nil
	}

	*c.changed = true

	if (e.Op == ir.Eq) == (with.Int() == 1) {
		return bit
	}

	return &ir.Op{Op: ir.Not, T: ir.Long, X: bit}
}

// expr rewrites the expression e, its operands first.
func (c *rangeChanger) expr(e ir.Expr) ir.Expr {
	switch e := e.(type) {
	case *ir.Load:
		if m := c.mem(e.Mem); m != e.Mem {
			return &ir.Load{Mem: m}
		}

	case *ir.Addr:
		if m := c.mem(e.Mem); m != e.Mem {
			return &ir.Addr{Mem: m}
		}

	case *ir.Cmp:
		if x, y := c.expr(e.X), c.expr(e.Y); x != e.X || y != e.Y {
			return &ir.Cmp{Op: e.Op, X: x, Y: y}
		}

	case *ir.CharCmp:
		if x, y := c.text(e.X), c.text(e.Y); x.Mem != e.X.Mem || x.Len != e.X.Len || y.Mem != e.Y.Mem || y.Len != e.Y.Len {
			return &ir.CharCmp{Op: e.Op, X: x, Y: y}
		}

	case *ir.CharIndex:
		x, y, base := c.text(e.X), c.text(e.Y), e.Base
		if base != nil {
			base = c.expr(base)
		}

		if x.Mem != e.X.Mem || x.Len != e.X.Len || y.Mem != e.Y.Mem || y.Len != e.Y.Len || base != e.Base {
			n := *e
			n.X, n.Y, n.Base = x, y, base

			return &n
		}

	case *ir.Field:
		if x, pos, size := c.expr(e.X), c.expr(e.Pos), c.expr(e.Size); x != e.X || pos != e.Pos || size != e.Size {
			return &ir.Field{X: x, Pos: pos, Size: size}
		}

	case *ir.Guard:
		x, test := c.expr(e.X), e.Test
		if test != nil {
			test = c.expr(test)
		}

		if x != e.X || test != e.Test {
			return e.With(x, test)
		}

	case *ir.InRange:
		x, low, high := c.expr(e.X), c.expr(e.Low), c.expr(e.High)

		// A subscript that is surely within its bounds needs no check.
		if in := c.f.eval(x, c.env); in.lo >= c.f.eval(low, c.env).hi && in.hi <= c.f.eval(high, c.env).lo {
			*c.changed = true

			return x
		}

		if x != e.X || low != e.Low || high != e.High {
			return &ir.InRange{X: x, Low: low, High: high}
		}

	case *ir.Op:
		return c.operation(e)
	}

	return e
}

// operation rewrites an Op: its operands, then the Op itself if it is one
// of the forms above.
func (c *rangeChanger) operation(e *ir.Op) ir.Expr {
	x := c.expr(e.X)

	var y ir.Expr

	if e.Y != nil {
		y = c.expr(e.Y)
	}

	if x != e.X || y != e.Y {
		e = &ir.Op{Op: e.Op, T: e.T, X: x, Y: y}
	}

	if e.T != ir.Long {
		return e
	}

	if of, m, ok := modulus(e); ok {
		in := c.f.eval(of, c.env)

		switch {
		// Smaller than the modulus either way: its own remainder.
		case in.lo > -m && in.hi < m:
			*c.changed = true

			return of

		// Not negative, and the modulus a power of two: the low bits.
		case in.lo >= 0 && m&(m-1) == 0:
			*c.changed = true

			return &ir.Op{Op: ir.And, T: ir.Long, X: of, Y: ir.LongConst(int32(m - 1))}
		}

		return e
	}

	// (X * 2) * 4 is X * 8: the same value whatever X, even where a
	// product wraps, since a longword's arithmetic is arithmetic modulo
	// 2**32. Not under /CHECK=OVERFLOW, where which product overflows is
	// part of what the program does.
	if e.Op == ir.Mul && !c.f.r.Checks.Overflow {
		if inner, k, ok := timesConstant(e); ok {
			if rest, j, again := timesConstant(inner); again {
				*c.changed = true

				return ir.Fold(ir.Mul, ir.Long, rest, ir.LongConst(int32(uint32(k)*uint32(j))))
			}
		}
	}

	return e
}

// timesConstant reports whether e is a Long multiplied by a constant, and
// gives the two.
func timesConstant(e ir.Expr) (x ir.Expr, k int32, ok bool) {
	mul, is := e.(*ir.Op)
	if !is || mul.Op != ir.Mul || mul.T != ir.Long || mul.Y == nil {
		return nil, 0, false
	}

	if c, isConst := mul.Y.(*ir.Const); isConst {
		return mul.X, c.Int(), true
	}

	if c, isConst := mul.X.(*ir.Const); isConst {
		return mul.Y, c.Int(), true
	}

	return nil, 0, false
}
