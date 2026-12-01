package ir

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/sema"
)

// Scaled FIXED BINARY (docs/planning/PHASE-123 - PLI arithmetic.md, A.4
// and A.8).
//
// A FIXED BINARY(p,q) value is a two's complement integer a meaning a·2⁻ᵠ
// (8.2.6). The IR computes with the integers alone: every binary value
// tree is a longword holding a, and its scale q is known only here, from
// sema's types. So a value moves from one scale to another by a shift,
// which lowering writes wherever the scales differ:
//
//   - to a larger scale, a shift left (Ash, ASHL), which traps when a
//     significant bit is shifted out: FIXEDOVERFLOW, as A.7 has it for a
//     value too large for its derived precision;
//   - to a smaller scale, the bits shifted out are truncated toward zero
//     (A.1.1: "the excess fractional digits ... are truncated"), which a
//     shift right can't do for a negative value (ASHL rounds toward minus
//     infinity), so it is a division by 2^k (DIVL).
//
// The operators line their operands up first, by A.4's result types:
//
//	X + Y, X - Y   both operands shifted to the result's scale max(q1,q2)
//	X * Y          MULL at scale q1+q2, which the result has unless the
//	               31-digit cap made its scale smaller; then the product
//	               is made in a quadword and divided back (Wide, WideMul)
//	X / Y          an integer DIVL when both are unscaled (RULES(ANS));
//	               else the dividend shifted s = q-(q1-q2) bits left in a
//	               quadword, so the quotient has the result's scale q, and
//	               EDIV (Wide, WideDiv); s is 31-p1 for every result A.4's
//	               table doesn't clamp, A.8's "M-p1"
//	X compared     both at max(q1,q2), the derived type's scale
//
// Worked through, with A FIXED BINARY(15,4) and B FIXED BINARY(15,2): A+B
// is BIN(1+max(11,13)+4, 4) = BIN(18,4), B shifted 2 bits left, ASHL
// #2,B,R0 then ADDL2 A,R0 (A converted to a longword first, CVTWL). A*B is
// BIN(31,6), MULL3 at scale 6. A/B is BIN(31, 31-15+4-2) = BIN(31,18):
// the dividend at scale 4 shifted 16 bits (= 31-15), so the quotient's
// scale is 4+16-2 = 18.

// binaryAt is a FIXED BINARY expression's value as a longword at scale q.
func (l *lowerer) binaryAt(e sema.Expr, q int) Value {
	return align(l.long(e), e.Type().Scale, q)
}

// align is v, a longword holding a value of scale from, as the integer of
// scale to: shifted left (ASHL) or truncated right (DIVL by a power of
// two). A constant is shifted now if the result fits a longword.
func align(v Value, from, to int) Value {
	k := to - from

	if c, ok := v.(*Const); ok && k != 0 {
		n := shifted(big.NewInt(c.Value), k)
		if n.IsInt64() && fitsLong(n.Int64()) {
			return &Const{Value: n.Int64(), W: Long}
		}
	}

	switch {
	case k == 0:
		return v
	case k > 0:
		return &Op{Kind: Ash, Left: v, Right: &Const{Value: int64(k), W: Long}}
	}

	return truncated(v, -k)
}

// truncated is v divided by 2^k, truncated toward zero: DIVL by the power
// of two, for k up to 30. 2^31 is no longword, but -2^31 is, and
// trunc(v/2^31) is -trunc(v/-2^31) (only -2^31 itself gives anything but
// 0). A longword shifted 32 bits or more is 0.
func truncated(v Value, k int) Value {
	switch {
	case k >= 32:
		return &Const{Value: 0, W: Long}
	case k == 31:
		return &Op{Kind: Neg, Left: &Op{Kind: Div, Left: v, Right: &Const{Value: -1 << 31, W: Long}}}
	}

	return &Op{Kind: Div, Left: v, Right: &Const{Value: 1 << k, W: Long}}
}

// shifted is n·2^k, truncated toward zero for a negative k.
func shifted(n *big.Int, k int) *big.Int {
	if k >= 0 {
		return new(big.Int).Lsh(n, uint(k))
	}

	return new(big.Int).Quo(n, new(big.Int).Lsh(big.NewInt(1), uint(-k)))
}

// fitsLong reports whether n fits a longword.
func fitsLong(n int64) bool {
	return n >= -1<<31 && n < 1<<31
}

// binaryArith is a FIXED BINARY operation's value at its result's scale
// (the rules at the top of this file).
func (l *lowerer) binaryArith(e *sema.Arith) Value {
	q := e.T.Scale
	q1, q2 := e.Left.Type().Scale, e.Right.Type().Scale

	switch e.Op {
	case sema.Add, sema.Sub:
		return &Op{Kind: arithOps[e.Op], Left: l.binaryAt(e.Left, q), Right: l.binaryAt(e.Right, q)}
	case sema.Mul:
		left, right := l.long(e.Left), l.long(e.Right)

		switch k := q1 + q2 - q; {
		case k > 0 && k <= 31:
			return &Wide{Kind: WideMul, Left: left, Right: right, Shift: k}
		case k > 31:
			// Only a product of values below 2^-31 each: 0, or nearly.
			return align(&Wide{Kind: WideMul, Left: left, Right: right, Shift: 31}, q1+q2-31, q)
		}

		return align(&Op{Kind: Mul, Left: left, Right: right}, q1+q2, q)
	}

	left, right := l.long(e.Left), l.long(e.Right)

	switch s := q - (q1 - q2); {
	case s > 0:
		return &Wide{Kind: WideDiv, Left: left, Right: right, Shift: s}
	case s < 0:
		// trunc(trunc(a/b)/2^k) is trunc(a/(b·2^k)) for a positive 2^k.
		return truncated(&Op{Kind: Div, Left: left, Right: right}, -s)
	}

	return &Op{Kind: Div, Left: left, Right: right}
}

// binaryCmp compares two FIXED BINARY values at their derived scale,
// max(q1,q2) (A.4: comparisons convert both operands to the derived type
// of +, whose scale the cap never changes).
func (l *lowerer) binaryCmp(e *sema.Compare) Cond {
	q := max(e.Left.Type().Scale, e.Right.Type().Scale)

	c := &Cmp{Rel: relations[e.Op]}
	c.Before = l.collect(func() {
		c.Left = l.binaryAt(e.Left, q)
		c.Right = l.binaryAt(e.Right, q)
	})

	return c
}

// binaryValue is an arithmetic constant as the integer a FIXED BINARY of
// scale q holds: its exact value times 2^q, truncated toward zero.
func binaryValue(c *sema.Const, q int) int64 {
	r := c.Rat()
	if q >= 0 {
		r.Mul(r, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(q))))
	} else {
		r.Quo(r, new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(-q))))
	}

	return new(big.Int).Quo(r.Num(), r.Denom()).Int64()
}

// widened is a binary value as a longword: a byte or word converted.
func widened(v Value) Value {
	if v.Width() == Long {
		return v
	}

	return &Convert{To: Long, From: v}
}
