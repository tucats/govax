package opt

import (
	"math"

	"github.com/tucats/govax/internal/pli/ir"
)

// Simplification: arithmetic done when compiling, and constants gathered.
//
//	Y = 1 + X + 2;
//	K = MOD(I, 8);
//	T = A(I + 1) + A(I - 1);
//
// PL/I evaluates 1 + X + 2 as (1 + X) + 2: two additions. Arithmetic says
// it is X + 3: one. MOD(I, 8) is lowered as a division, a multiplication,
// a subtraction, and a test for a negative result; for a divisor that is a
// power of two it is the low bits of I, one instruction (lowering writes
// that form itself, under /OPTIMIZE). And the +1 and -1 of the subscripts
// needn't be computed at all: an element's address is its array's address
// plus a constant plus the subscript times the element's size, and the
// constant can take the 1 in.
//
// # The rules, and the one thing they must not change
//
// PL/I's FIXED BINARY arithmetic is done in longwords, and the VAX traps
// when a longword operation's result doesn't fit (the routine's entry mask
// turns integer overflow traps on): that is PL/I's FIXEDOVERFLOW
// condition, which a program may have an ON-unit for. A program compiled
// with /OPTIMIZE must raise the conditions it raises without (Decision 3
// of docs/planning/PHASE-205 - PLI performance.md). So a rewrite is done
// only if the new form overflows for exactly the values the old form
// overflows for. Which rewrites are safe is not obvious:
//
//   - (X + 1) + 2 to X + 3 is safe. Both constants push the same way, so
//     if X + 3 fits, so did X + 1 on the way there.
//   - (X + 5) - 3 to X + 2 is not, in general. For X within 5 of the
//     largest longword, X + 5 overflows though X + 2 fits. It is safe if
//     X is known to be small enough that X + 5 always fits (ranges.go
//     finds what is known of X).
//   - (X * 2) * 4 to X * 8 is safe: X * 2 is no larger than X * 8.
//   - X * 0 to 0 is safe only if computing X can't itself trap.
//   - (1 + X) to (X + 1), and X - 5 to X + (-5), change nothing.
//
// Each rule below says which kind it is. "Exact" means safe for every
// value; "by range" means the rule first proves, from the operands'
// ranges, that the operations it removes or adds can't overflow.
//
// # Subscripts are freer
//
// The arithmetic that finds an element's place (a Mem's Index) may be
// rearranged without those proofs: a subscript is within its array's
// bounds, which sema has checked or /CHECK tests, so no step of finding
// the element overflows (Decision 6 of docs/planning/PHASE-131 - PLI
// optimizer.md). There, constants are moved out of the index into the
// place's offset, where they cost nothing:
//
//	A(I + 1)       index I + 1 from A's origin     ADDL3 #1,I,R0; ...A-4(FP)[R0]
//	               index I from A's origin + 4     ...A(FP)[I]
//
// and a multiplication of the whole index is moved into the scale the
// index is multiplied by anyway.
//
// # Tests
//
// A comparison whose operands' ranges settle it (MOD's "is the remainder
// negative?" when the dividend can't be) is replaced by one of two
// constants, which forward.go then takes for a jump; and a test made of
// several with & and |, some of them settled, loses those parts.
//
// Floating and decimal arithmetic isn't touched: rounding and truncation
// make the grouping of its operations part of the answer.

// Simplify is the pass.
func Simplify(r *ir.Routine, s *Storage) {
	sp := &simplifier{rg: newRanges(r, s)}

	// writes: every place is looked at, a store's target too, since its
	// index is arithmetic like any other.
	rw := &rewriter{inner: true, writes: true, value: sp.value, mem: sp.mem}

	for _, b := range r.Blocks {
		// The ranges are told where each value is read (ranges.at): one
		// slot may hold unrelated values in different places.
		for i, st := range b.Stmts {
			sp.rg.moveTo(b, i)
			rw.stmt(st)

			if w, ok := st.(*ir.When); ok {
				w.If = sp.cond(w.If)
			}
		}

		sp.rg.moveTo(b, len(b.Stmts))
		rw.term(b.End)

		if branch, ok := b.End.(*ir.Branch); ok && !stepAndTest(b) {
			branch.If = sp.cond(branch.If)
		}
	}
}

// stepAndTest reports whether block b ends with a BY loop's step and
// test, as lowering writes them:
//
//	I = I + STEP;
//	IF (STEP >= 0 & I <= LIMIT) | (STEP < 0 & I >= LIMIT) THEN GOTO BODY;
//
// The VAX does all of that in one instruction, ACBL, and the code
// generator writes one when it sees exactly this shape (codegen's
// addCompareBranch). So the test is left whole even where the step's
// range settles half of it: "I <= LIMIT" alone would be an addition, a
// comparison, and a branch on every trip in place of the one ACBL. (The
// copy of the test on the way into the loop has no step before it, and
// is simplified like any other.)
func stepAndTest(b *ir.Block) bool {
	if len(b.Stmts) == 0 {
		return false
	}

	step, ok := b.Stmts[len(b.Stmts)-1].(*ir.Assign)
	if !ok || !plainSlot(step.To) {
		return false
	}

	if _, adds := stepOfAny(step); !adds {
		return false
	}

	or, ok := b.End.(*ir.Branch).If.(*ir.Or)
	if !ok {
		return false
	}

	up, okUp := or.Left.(*ir.And)
	down, okDown := or.Right.(*ir.And)

	if !okUp || !okDown {
		return false
	}

	sign := func(c ir.Cond, rel ir.Relation) bool {
		cmp, ok := c.(*ir.Cmp)
		if !ok || cmp.Rel != rel {
			return false
		}

		zero, isConst := constOf(cmp.Right)

		return isConst && zero == 0
	}

	return sign(up.Left, ir.Ge) && sign(down.Left, ir.Lt)
}

// stepOfAny reports whether a store adds something to its own slot: I =
// I + x, for any x, and gives x.
func stepOfAny(a *ir.Assign) (ir.Value, bool) {
	op, ok := isOp(a.Value, ir.Add)
	if !ok {
		return nil, false
	}

	if load, ok := op.Left.(*ir.Load); ok && load.From == a.To && load.W == ir.Long {
		return op.Right, true
	}

	if load, ok := op.Right.(*ir.Load); ok && load.From == a.To && load.W == ir.Long {
		return op.Left, true
	}

	return nil, false
}

// simplifier is the pass's state: the routine's ranges.
type simplifier struct {
	rg *ranges
}

// long makes a longword constant.
func long(v int64) *ir.Const { return &ir.Const{Value: v, W: ir.Long} }

// fits reports whether a number is a longword's.
func fits(v int64) bool { return v >= math.MinInt32 && v <= math.MaxInt32 }

// constOf is a value's constant, if it is a longword constant.
func constOf(v ir.Value) (int64, bool) {
	k, ok := v.(*ir.Const)
	if !ok || k.W != ir.Long {
		return 0, false
	}

	return k.Value, true
}

// isOp reports whether a value is the operation given, and returns it.
func isOp(v ir.Value, kind ir.OpKind) (*ir.Op, bool) {
	op, ok := v.(*ir.Op)

	return op, ok && op.Kind == kind
}

// plusConstant takes a value apart as x + c, if it is an addition of a
// constant (which value leaves on the right).
func plusConstant(v ir.Value) (ir.Value, int64, bool) {
	if op, ok := isOp(v, ir.Add); ok {
		if c, ok := constOf(op.Right); ok {
			return op.Left, c, true
		}
	}

	return v, 0, false
}

// add is x + c, or x alone for a c of 0.
func add(x ir.Value, c int64) ir.Value {
	if c == 0 {
		return x
	}

	return &ir.Op{Kind: ir.Add, Left: x, Right: long(c)}
}

// value simplifies one value, whose operands have been simplified already
// (the rewriter goes through a tree from the bottom up).
func (sp *simplifier) value(v ir.Value) ir.Value {
	switch v := v.(type) {
	case *ir.Addr:
		// The rewriter shows a place to mem only where it is read or
		// written, and an address taken is neither.
		if !v.Of.Deferred {
			v.Of = sp.mem(v.Of)
		}

	case *ir.Convert:
		return sp.convert(v)

	case *ir.Op:
		return sp.op(v)
	}

	return v
}

// convert simplifies a conversion between widths.
func (sp *simplifier) convert(v *ir.Convert) ir.Value {
	// A constant converted, if it fits (if it doesn't, the conversion
	// traps when it runs, and is left to).
	if k, ok := v.From.(*ir.Const); ok {
		bits := uint(8 * v.To)
		if limit := int64(1) << (bits - 1); k.Value >= -limit && k.Value < limit {
			return &ir.Const{Value: k.Value, W: v.To}
		}
	}

	// A value widened and then narrowed back to the width it had is
	// itself: the narrowing can't fail. Exact.
	if inner, ok := v.From.(*ir.Convert); ok && inner.From.Width() == v.To && inner.To > v.To {
		return inner.From
	}

	// A longword narrowed and then widened back is itself if it fits the
	// narrower width (the narrowing is there to trap when it doesn't):
	// what words.go leaves at each store into a word it made a longword,
	// taken out where the value's range shows it can't trap.
	if inner, ok := v.From.(*ir.Convert); ok && v.To == ir.Long && inner.From.Width() == ir.Long {
		if known := sp.rg.of(inner.From); !known.empty() && known.within(widthRange(inner.To)) {
			return inner.From
		}
	}

	return v
}

// op simplifies an operation on longwords.
func (sp *simplifier) op(v *ir.Op) ir.Value {
	if v.Kind == ir.Neg {
		// -c, but for the one constant whose negation overflows.
		if c, ok := constOf(v.Left); ok && c != math.MinInt32 {
			return long(-c)
		}

		return v
	}

	a, aConst := constOf(v.Left)
	b, bConst := constOf(v.Right)

	// Two constants: the operation done now, unless it would trap, in
	// which case it is left to trap when the program runs.
	if aConst && bConst {
		if folded, ok := fold(v.Kind, a, b); ok {
			return long(folded)
		}

		return v
	}

	switch v.Kind {
	case ir.Add:
		// A constant goes on the right: c + x is x + c. Exact.
		if aConst {
			v.Left, v.Right = v.Right, v.Left
			a, aConst, b, bConst = b, bConst, a, aConst
		}

		return sp.sum(v, b, bConst)

	case ir.Sub:
		// x - c is x + (-c). Exact, but for the constant with no
		// negative.
		if bConst && b != math.MinInt32 {
			return sp.value(&ir.Op{Kind: ir.Add, Left: v.Left, Right: long(-b)})
		}

		// 0 - x is -x: both overflow only for the most negative x.
		if aConst && a == 0 {
			return &ir.Op{Kind: ir.Neg, Left: v.Right}
		}

		return sp.difference(v)

	case ir.Mul:
		if aConst {
			v.Left, v.Right = v.Right, v.Left
			b, bConst = a, aConst
		}

		return sp.product(v, b, bConst)

	case ir.Div:
		// x / 1 is x. Exact.
		if bConst && b == 1 {
			return v.Left
		}

	case ir.BitAnd:
		// The logical operations never trap, so only the value matters.
		switch {
		case aConst:
			v.Left, v.Right = v.Right, v.Left

			return sp.op(v)
		case bConst && b == -1:
			return v.Left
		case bConst && b == 0 && !canRaise(v.Left):
			return long(0)
		}

	case ir.BitOr, ir.BitXor:
		switch {
		case aConst:
			v.Left, v.Right = v.Right, v.Left

			return sp.op(v)
		case bConst && b == 0:
			return v.Left
		}
	}

	return v
}

// fold is a kind of operation done on two constants, if it wouldn't trap:
// the result must fit a longword, and a division's divisor isn't zero.
func fold(kind ir.OpKind, a, b int64) (int64, bool) {
	var r int64

	switch kind {
	case ir.Add:
		r = a + b
	case ir.Sub:
		r = a - b
	case ir.Mul:
		r = a * b
	case ir.Div:
		if b == 0 {
			return 0, false
		}

		r = a / b // Go's division truncates toward zero, as DIVL does
	case ir.BitAnd:
		r = int64(int32(a) & int32(b))
	case ir.BitOr:
		r = int64(int32(a) | int32(b))
	case ir.BitXor:
		r = int64(int32(a) ^ int32(b))
	default:
		return 0, false
	}

	return r, fits(r)
}

// cannotOverflow reports whether an operation on values of the ranges a
// and b, whose exact result's range is given, is known not to trap.
func cannotOverflow(exact interval) bool {
	return !exact.empty() && exact.isLong()
}

// sum simplifies v, an addition whose right operand is the constant c if
// isConst.
func (sp *simplifier) sum(v *ir.Op, c int64, isConst bool) ir.Value {
	if isConst {
		// x + 0 is x. Exact.
		if c == 0 {
			return v.Left
		}

		// (x + c1) + c2 is x + (c1 + c2):
		//   - exact when c1 and c2 have the same sign: x + c1 lies
		//     between x and the final sum, so it fits if the sum does;
		//   - by range otherwise: if x + c1 can't overflow, the old form
		//     overflowed exactly when the final sum does.
		if x, c1, ok := plusConstant(v.Left); ok && fits(c1+c) {
			same := (c1 >= 0) == (c >= 0)

			if same || cannotOverflow(sp.rg.of(x).add(interval{c1, c1})) {
				return add(x, c1+c)
			}
		}

		// (c1 - y) + c2 is (c1 + c2) - y, on the same two grounds: c1 - y
		// lies between -y and the final difference when the constants
		// have one sign, and otherwise must be unable to overflow.
		if inner, ok := isOp(v.Left, ir.Sub); ok {
			if c1, ok := constOf(inner.Left); ok && fits(c1+c) {
				same := (c1 >= 0) == (c >= 0)

				if same || cannotOverflow(interval{c1, c1}.sub(sp.rg.of(inner.Right))) {
					return &ir.Op{Kind: ir.Sub, Left: long(c1 + c), Right: inner.Right}
				}
			}
		}

		return v
	}

	// (x + c1) + y is (x + y) + c1, and x + (y + c1) is (x + y) + c1,
	// which bring the constant outward to meet others. By range: the sum
	// taken out (x + c1) and the sum put in (x + y) must both be unable
	// to overflow; then either form overflows exactly when x + y + c1
	// does.
	left, right := sp.rg.of(v.Left), sp.rg.of(v.Right)

	if x, c1, ok := plusConstant(v.Left); ok {
		if cannotOverflow(sp.rg.of(x).add(right)) {
			// (x + c1 was found unable to overflow by the caller's range
			// of v.Left only if x's range says so: asked again here.)
			if cannotOverflow(sp.rg.of(x).add(interval{c1, c1})) {
				return add(&ir.Op{Kind: ir.Add, Left: x, Right: v.Right}, c1)
			}
		}
	}

	if y, c1, ok := plusConstant(v.Right); ok {
		if cannotOverflow(left.add(sp.rg.of(y))) && cannotOverflow(sp.rg.of(y).add(interval{c1, c1})) {
			return add(&ir.Op{Kind: ir.Add, Left: v.Left, Right: y}, c1)
		}
	}

	return v
}

// difference simplifies v, a subtraction of two values that aren't both
// constants and whose right operand isn't one: the constant parts of its
// operands brought outward, by range, as sum does.
func (sp *simplifier) difference(v *ir.Op) ir.Value {
	left, right := sp.rg.of(v.Left), sp.rg.of(v.Right)

	// (x + c1) - y is (x - y) + c1.
	if x, c1, ok := plusConstant(v.Left); ok {
		if cannotOverflow(sp.rg.of(x).sub(right)) && cannotOverflow(sp.rg.of(x).add(interval{c1, c1})) {
			return add(&ir.Op{Kind: ir.Sub, Left: x, Right: v.Right}, c1)
		}
	}

	// x - (y + c1) is (x - y) - c1.
	if y, c1, ok := plusConstant(v.Right); ok && c1 != math.MinInt32 {
		if cannotOverflow(left.sub(sp.rg.of(y))) && cannotOverflow(sp.rg.of(y).add(interval{c1, c1})) {
			return add(&ir.Op{Kind: ir.Sub, Left: v.Left, Right: y}, -c1)
		}
	}

	return v
}

// product simplifies v, a multiplication whose right operand is the
// constant c if isConst.
func (sp *simplifier) product(v *ir.Op, c int64, isConst bool) ir.Value {
	if !isConst {
		return v
	}

	switch {
	case c == 1:
		// x * 1 is x. Exact.
		return v.Left
	case c == 0 && !canRaise(v.Left):
		// x * 0 is 0, if computing x can't trap.
		return long(0)
	case c == -1:
		// x * -1 is -x: both overflow only for the most negative x.
		return &ir.Op{Kind: ir.Neg, Left: v.Left}
	}

	// (x * c1) * c2 is x * (c1 * c2). Exact when c2 is 1 or more, or -2
	// or less: the final product is then at least as large in size as
	// x * c1, so x * c1 fits if it does. (For a c2 of -1 there is one
	// value, x * c1 = 2^31, which overflows though its negative fits.)
	if inner, ok := isOp(v.Left, ir.Mul); ok && c != 0 && c != -1 {
		if c1, ok := constOf(inner.Right); ok && c1 != 0 && fits(c1*c) {
			return sp.product(&ir.Op{Kind: ir.Mul, Left: inner.Left, Right: long(c1 * c)}, c1*c, true)
		}
	}

	// (x + c1) * c2 is x * c2 + c1 * c2, which lets the constant join
	// others outside. By range: x + c1 and x * c2 must both be unable to
	// overflow.
	if x, c1, ok := plusConstant(v.Left); ok && fits(c1*c) {
		rx := sp.rg.of(x)

		if cannotOverflow(rx.add(interval{c1, c1})) && cannotOverflow(rx.mul(interval{c, c})) {
			return add(&ir.Op{Kind: ir.Mul, Left: x, Right: long(c)}, c1*c)
		}
	}

	return v
}

// mem simplifies a place's index: its constant part moved into the
// place's offset (the file's comment, "Subscripts are freer").
func (sp *simplifier) mem(m ir.Mem) ir.Mem {
	if m.Index == nil || m.Scale <= 0 {
		return m
	}

	rest, c, ok := sp.split(m.Index)
	if !ok || !fits(c*int64(m.Scale)) || !fits(int64(m.Offset)+c*int64(m.Scale)) {
		return m
	}

	offset := m.Offset + int(c)*m.Scale

	// The whole index a constant: no index at all, if the place it names
	// is inside its variable. (A constant subscript outside its array is
	// a mistake in the program, which /CHECK reports; the place is left
	// as the program wrote it, since a place without an index is held to
	// be within its storage, by ir.Check.)
	if rest == nil {
		if inStorage(m, offset) {
			m.Offset, m.Index = offset, nil
		}

		return m
	}

	m.Index, m.Offset = rest, offset

	return m
}

// split takes an index apart as rest + c, c being all of its constant
// terms: (I + 1) * 40 + J - 3 is I * 40 + J and 37. rest is nil if the
// index is only a constant. ok is false if a number met on the way
// doesn't fit a longword, and the index is then left as it is.
//
// Only an index is split this way, without the proofs sum and product
// need: see the file's comment.
func (sp *simplifier) split(v ir.Value) (rest ir.Value, c int64, ok bool) {
	if k, isConst := constOf(v); isConst {
		return nil, k, true
	}

	op, isOp := v.(*ir.Op)
	if !isOp {
		return v, 0, true
	}

	switch op.Kind {
	case ir.Add, ir.Sub:
		l, cl, okL := sp.split(op.Left)
		r, cr, okR := sp.split(op.Right)

		if !okL || !okR {
			return v, 0, false
		}

		if op.Kind == ir.Sub {
			cr = -cr
		}

		if !fits(cl + cr) {
			return v, 0, false
		}

		switch {
		case l == nil && r == nil:
			return nil, cl + cr, true
		case r == nil:
			return l, cl + cr, true
		case l == nil && op.Kind == ir.Add:
			return r, cl + cr, true
		case l == nil:
			// c - r: the constant comes out, and -r stays.
			return &ir.Op{Kind: ir.Neg, Left: r}, cl + cr, true
		}

		return &ir.Op{Kind: op.Kind, Left: l, Right: r}, cl + cr, true

	case ir.Mul:
		// (x + c) * k is x * k and c * k.
		k, isConst := constOf(op.Right)
		if !isConst {
			return v, 0, true
		}

		x, cx, okX := sp.split(op.Left)
		if !okX || !fits(cx*k) {
			return v, 0, false
		}

		if x == nil {
			return nil, cx * k, true
		}

		return sp.product(&ir.Op{Kind: ir.Mul, Left: x, Right: long(k)}, k, true), cx * k, true
	}

	return v, 0, true
}

// inStorage reports whether the byte at offset of a place's slot, datum,
// or static is one of its bytes; a place reached through an address or in
// another frame has no storage to be outside of here.
func inStorage(m ir.Mem, offset int) bool {
	switch {
	case m.Deferred || m.Frame != nil:
		return true
	case m.Slot != nil:
		return offset >= 0 && offset < m.Slot.Size
	case m.Static != nil:
		return offset >= 0 && offset < m.Static.Size
	case m.Datum != nil:
		return offset >= 0 && offset < m.Datum.Size()
	}

	return false
}

// The two conditions that stand for "always" and "never": comparisons of
// constants, which forward.go's settle turns into jumps.
func always() ir.Cond { return &ir.Cmp{Rel: ir.Eq, Left: long(0), Right: long(0)} }
func never() ir.Cond  { return &ir.Cmp{Rel: ir.Ne, Left: long(0), Right: long(0)} }

// cond simplifies a condition: a comparison its operands' ranges settle
// becomes always or never, and a test joined by & or | loses the parts
// that are settled.
func (sp *simplifier) cond(c ir.Cond) ir.Cond {
	switch c := c.(type) {
	case *ir.Cmp:
		return sp.compare(c)

	case *ir.Not:
		c.Of = sp.cond(c.Of)

		if holds, known := constantCond(c.Of); known {
			if holds {
				return never()
			}

			return always()
		}

	case *ir.And:
		c.Left, c.Right = sp.cond(c.Left), sp.cond(c.Right)
		left, leftKnown := constantCond(c.Left)
		right, rightKnown := constantCond(c.Right)

		switch {
		case leftKnown && !left:
			// Never, and the right side isn't looked at (12.3).
			return never()
		case leftKnown && left:
			return c.Right
		case rightKnown && right:
			return c.Left
		case rightKnown && !right && quiet(c.Left):
			// The left side would be tested for nothing: dropped, if
			// testing it can't raise a condition.
			return never()
		}

	case *ir.Or:
		c.Left, c.Right = sp.cond(c.Left), sp.cond(c.Right)
		left, leftKnown := constantCond(c.Left)
		right, rightKnown := constantCond(c.Right)

		switch {
		case leftKnown && left:
			return always()
		case leftKnown && !left:
			return c.Right
		case rightKnown && !right:
			return c.Left
		case rightKnown && right && quiet(c.Left):
			return always()
		}
	}

	return c
}

// quiet reports whether testing a condition does nothing but test: it
// runs no statements and computes nothing that can raise a condition.
func quiet(c ir.Cond) bool {
	switch c := c.(type) {
	case *ir.Cmp:
		return len(c.Before) == 0 && !canRaise(c.Left) && !canRaise(c.Right)
	case *ir.And:
		return quiet(c.Left) && quiet(c.Right)
	case *ir.Or:
		return quiet(c.Left) && quiet(c.Right)
	case *ir.Not:
		return quiet(c.Of)
	}

	return false
}

// compare simplifies a comparison of longwords.
func (sp *simplifier) compare(c *ir.Cmp) ir.Cond {
	if len(c.Before) > 0 {
		return c
	}

	// (x + c1) compared with c2 is x compared with c2 - c1, by range:
	// x + c1 must be unable to overflow.
	if x, c1, ok := plusConstant(c.Left); ok {
		if c2, ok := constOf(c.Right); ok && fits(c2-c1) && cannotOverflow(sp.rg.of(x).add(interval{c1, c1})) {
			c.Left, c.Right = x, long(c2-c1)
		}
	}

	// Settled by the ranges: every value of the left is on one side of
	// every value of the right. The operands must be quiet, since a
	// settled test's operands are no longer computed.
	if canRaise(c.Left) || canRaise(c.Right) {
		return c
	}

	l, r := sp.rg.of(c.Left), sp.rg.of(c.Right)
	if l.empty() || r.empty() {
		return c
	}

	var holds, known bool

	switch c.Rel {
	case ir.Lt:
		holds, known = l.hi < r.lo, l.hi < r.lo || l.lo >= r.hi
	case ir.Le:
		holds, known = l.hi <= r.lo, l.hi <= r.lo || l.lo > r.hi
	case ir.Gt:
		holds, known = l.lo > r.hi, l.lo > r.hi || l.hi <= r.lo
	case ir.Ge:
		holds, known = l.lo >= r.hi, l.lo >= r.hi || l.hi < r.lo
	case ir.Eq:
		holds, known = l.lo == l.hi && r.lo == r.hi && l.lo == r.lo, (l.lo == l.hi && r.lo == r.hi && l.lo == r.lo) || l.hi < r.lo || l.lo > r.hi
	case ir.Ne:
		holds, known = l.hi < r.lo || l.lo > r.hi, l.hi < r.lo || l.lo > r.hi || (l.lo == l.hi && r.lo == r.hi && l.lo == r.lo)
	}

	switch {
	case !known:
		return c
	case holds:
		return always()
	}

	return never()
}
