package ir

import (
	"fmt"
	"math/big"

	"github.com/tucats/govax/internal/pli/sema"
)

// FIXED DECIMAL at run time (PHASE-123's A.8).
//
// A FIXED DECIMAL(p,q) value is VAX packed decimal of p digits, the decimal
// point q digits from the right; the VAX's packed instructions see only the
// digits, an integer. So lowering does what the scale asks before each
// instruction: it lines the operands up, making each an integer of the
// result's scale, and the instruction then adds, subtracts, or compares
// integers. A FIXED DECIMAL expression becomes a run of three-address
// statements, Decimal and Shift, each result in a packed temporary ($Pn)
// of its derived precision, or in the assignment's target itself when the
// target has the result's scale.
//
// Worked through, with A FIXED DECIMAL(5,2) and B FIXED DECIMAL(3,1): A+B
// is DEC(6,2) (sema's arith.go). A is already of scale 2; B is shifted one
// digit left into a temporary of 4 digits (ASHP #1), so 12.3 becomes the
// integer 1230, which is 12.30; then ADDP6 adds the two integers into a
// 6-digit result, the sum's hundredths.
//
// The rules, an operation at a time (the result DEC(p,q)):
//
//	+ -  each operand shifted to scale q, into min(31, its p plus the
//	     shift) digits; then ADDP6 or SUBP6 into p digits.
//	*    MULP of the operands as they are: the product's scale is q1+q2,
//	     which is q unless the 31-digit cap made q smaller, when the
//	     product goes into 31 digits and is shifted right to q.
//	/    the dividend shifted left so that the quotient has scale q: by
//	     q-q1+q2 digits, which is 31-p1 (A.4's scale is built for it), so
//	     the dividend is exactly 31 digits, DIVP's limit; DIVP truncates.
//	-x   SUBP6 of x from a packed zero.
//
// A constant is a datum, made already shifted where an operand needs it.
// Every shift left that loses a digit, and every result too large for its
// digits, is a decimal overflow trap: FIXEDOVERFLOW (A.7). A shift right
// truncates (ASHP's round operand 0), as every conversion to a FIXED
// target does (A.1.1).

// packedTemp is a packed temporary of digits digits for the statement.
func (l *lowerer) packedTemp(digits int) Packed {
	slot := l.temporary(PackedTemporary, digits/2+1, "a FIXED DECIMAL value")

	return Packed{At: Mem{Slot: slot}, Digits: digits}
}

// dec is a FIXED DECIMAL expression's value as a packed operand of its own
// precision and scale: a constant's datum, a variable's place, or a
// temporary the statements computing it fill.
func (l *lowerer) dec(e sema.Expr) Packed {
	return l.decInto(e, nil)
}

// decInto is dec, but an operation's result goes into *into if it isn't
// nil: a place of e's scale (an assignment's target), of whatever digits it
// has. A result too large for them traps, as storing it there would.
func (l *lowerer) decInto(e sema.Expr, into *Packed) Packed {
	t := e.Type()

	switch e := e.(type) {
	case *sema.Const:
		return Packed{At: Mem{Datum: l.packed(e.Value, t.Precision)}, Digits: t.Precision}
	case *sema.Ref, *sema.Elem, *sema.Held, *sema.ArrayReduce, *sema.FuncCall, *sema.Shared, *sema.Part, *sema.Placed:
		return Packed{At: l.placeOf(e), Digits: t.Precision}
	case *sema.Convert:
		return l.convertPacked(e, into)
	case *sema.Unary:
		if e.Op != sema.Neg {
			break
		}

		x := l.dec(e.Operand)
		to := l.result(into, t)
		l.add(&Decimal{Kind: Sub, To: to, Left: l.zero(), Right: x})

		return to
	case *sema.Arith:
		return l.decArith(e, into)
	case *sema.BuiltinCall:
		return l.decBuiltin(e, into)
	}

	panic(fmt.Sprintf("ir: %T as a decimal value", e))
}

// result is where an operation of type t puts its value: into, or a new
// temporary of t's precision.
func (l *lowerer) result(into *Packed, t sema.Type) Packed {
	if into != nil {
		return *into
	}

	return l.packedTemp(t.Precision)
}

// zero is the packed constant 0, one digit: what a negation subtracts from.
func (l *lowerer) zero() Packed {
	return Packed{At: Mem{Datum: l.packed(new(big.Int), 1)}, Digits: 1}
}

// decArith lowers + - * / on FIXED DECIMAL operands by the rules above.
func (l *lowerer) decArith(e *sema.Arith, into *Packed) Packed {
	t := e.T
	lt, rt := e.Left.Type(), e.Right.Type()

	switch e.Op {
	case sema.Add, sema.Sub:
		left, right := l.decAt(e.Left, t.Scale), l.decAt(e.Right, t.Scale)
		to := l.result(into, t)
		l.add(&Decimal{Kind: arithOps[e.Op], To: to, Left: left, Right: right})

		return to
	case sema.Mul:
		left, right := l.dec(e.Left), l.dec(e.Right)

		natural := lt.Scale + rt.Scale
		if natural == t.Scale {
			to := l.result(into, t)
			l.add(&Decimal{Kind: Mul, To: to, Left: left, Right: right})

			return to
		}

		product := l.packedTemp(sema.MaxDecimal)
		l.add(&Decimal{Kind: Mul, To: product, Left: left, Right: right})

		to := l.result(into, t)
		l.add(&Shift{To: to, From: product, Count: t.Scale - natural})

		return to
	}

	// Division: the quotient's scale is the dividend's less the divisor's.
	shift := t.Scale - lt.Scale + rt.Scale
	left := l.decAt(e.Left, lt.Scale+shift)
	right := l.dec(e.Right)
	to := l.result(into, t)
	l.add(&Decimal{Kind: Div, To: to, Left: left, Right: right})

	return to
}

// decAt is a FIXED DECIMAL expression's value at a scale at least its own:
// shifted left into a temporary of min(31, p plus the shift) digits, or a
// constant's datum made shifted.
func (l *lowerer) decAt(e sema.Expr, scale int) Packed {
	t := e.Type()
	k := scale - t.Scale

	if k == 0 {
		return l.dec(e)
	}

	digits := min(sema.MaxDecimal, t.Precision+k)

	if c, ok := e.(*sema.Const); ok {
		v := new(big.Int).Mul(c.Value, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil))
		if n := digitCount(v); n <= sema.MaxDecimal {
			digits = max(digits, n)

			return Packed{At: Mem{Datum: l.packed(v, digits)}, Digits: digits}
		}
	}

	x := l.dec(e)
	to := l.packedTemp(digits)
	l.add(&Shift{To: to, From: x, Count: k})

	return to
}

// digitCount is how many decimal digits |v| has, at least 1.
func digitCount(v *big.Int) int {
	return len(new(big.Int).Abs(v).String())
}

// decCond is a comparison of FIXED DECIMAL values (12.2.2): both lined up to
// the larger scale, then CMPP. The statements that line them up are the
// condition's own (DecimalCmp.Before), run only when the test is reached,
// so that & and | still test only as far as they must.
func (l *lowerer) decCond(e *sema.Compare) Cond {
	scale := max(e.Left.Type().Scale, e.Right.Type().Scale)

	c := &DecimalCmp{Rel: relations[e.Op]}
	c.Before = l.collect(func() {
		c.Left = l.decAt(e.Left, scale)
		c.Right = l.decAt(e.Right, scale)
	})

	return c
}

// collect lowers what f adds into a list of statements of its own, not
// the current block.
func (l *lowerer) collect(f func()) []Stmt {
	saved := l.current
	scratch := &Block{}
	l.current = scratch
	l.collecting++

	f()

	l.collecting--
	l.current = saved

	return scratch.Stmts
}

// storeDecimal stores a FIXED DECIMAL value at a target of type t: computed
// straight into it when its scale is the target's and the target isn't one
// of the last operation's operands (whose instruction would then write
// where it reads), or is the left operand of + or -, X = X + Y, which
// ADDP4 and SUBP4 do in place; otherwise computed, then shifted to the
// target's scale, its excess fractional digits truncated (A.1.1).
func (l *lowerer) storeDecimal(target sema.Expr, to Mem, t sema.Type, e sema.Expr) {
	dst := Packed{At: to, Digits: t.Precision}
	from := e.Type()

	switch c := e.(type) {
	case *sema.Arith, *sema.Unary, *sema.Convert:
		if from.Scale == t.Scale && (!overlaps(target, e) || inPlace(target, e)) {
			l.decInto(e, &dst)

			return
		}
	case *sema.Const:
		// sema converted it to the target's type.
		if from == t {
			l.add(&Shift{To: dst, From: l.dec(e)})

			return
		}

		l.add(&Shift{To: dst, From: l.constAt(c, t)})

		return
	}

	l.add(&Shift{To: dst, From: l.dec(e), Count: t.Scale - from.Scale})
}

// constAt is an arithmetic constant as a packed datum of FIXED DECIMAL type
// t: its value at t's scale, the excess fraction truncated (A.1.1). sema
// has checked that it fits.
func (l *lowerer) constAt(c *sema.Const, t sema.Type) Packed {
	return Packed{At: Mem{Datum: l.packed(fixedValue(c, t.Scale), t.Precision)}, Digits: t.Precision}
}

// fixedValue is an arithmetic constant's value as the integer a FIXED
// DECIMAL of scale q holds (a FIXED BINARY of scale 0 when q is 0): its
// exact value times 10^q, truncated toward zero.
func fixedValue(c *sema.Const, q int) *big.Int {
	r := c.Rat()
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(q)), nil)))

	return new(big.Int).Quo(r.Num(), r.Denom())
}

// inPlace reports whether e is X + Y or X - Y with X the scalar variable
// target, of the target's type, and Y not in its storage: a sum or
// difference ADDP4 or SUBP4 leaves in X.
func inPlace(target, e sema.Expr) bool {
	a, ok := e.(*sema.Arith)
	if !ok || a.Op != sema.Add && a.Op != sema.Sub {
		return false
	}

	t, isRef := target.(*sema.Ref)
	x, leftRef := a.Left.(*sema.Ref)

	return isRef && leftRef && t.Sym == x.Sym && x.Sym.Type.Scale == a.T.Scale &&
		storageOf(a.Right) != storageOf(target)
}

// overlaps reports whether an assignment's target may be in the storage of
// one of the last operation's operands: a reference to the same variable,
// or to any part of the same major structure.
func overlaps(target, e sema.Expr) bool {
	var operands []sema.Expr

	switch e := e.(type) {
	case *sema.Arith:
		operands = []sema.Expr{e.Left, e.Right}
	case *sema.Unary:
		operands = []sema.Expr{e.Operand}
	}

	home := storageOf(target)

	for _, x := range operands {
		if s := storageOf(x); s != nil && s == home {
			return true
		}
	}

	return false
}

// storageOf is the variable whose storage a reference is in: its major
// structure's for a member; nil for anything but a reference.
func storageOf(e sema.Expr) *sema.Symbol {
	var sym *sema.Symbol

	switch e := e.(type) {
	case *sema.Part:
		return storageOf(e.Of)
	case *sema.Placed:
		return storageOf(e.Of)
	case *sema.Ref:
		sym = e.Sym
	case *sema.Elem:
		sym = e.Sym
	default:
		return nil
	}

	if sym.Member != nil {
		return sym.Member.Major
	}

	return sym
}
