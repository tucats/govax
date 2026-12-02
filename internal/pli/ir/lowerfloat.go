package ir

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// FLOAT at run time (PHASE-123's A.8).
//
// A FLOAT BINARY(p) or FLOAT DECIMAL(p) value is one of the VAX's floating
// formats, F, D, G, or H, which sema chose by the precision (Table 8-3);
// the base says only how the precision is counted. The VAX computes in
// every format with instructions that take their operands from memory and
// leave the result in memory, ADDF3 A,B,C, so a FLOAT expression becomes
// three-address statements, as packed decimal does (lowerdecimal.go): a
// Float statement per operation, each result in a floating temporary ($Fn)
// of its format, or in the assignment's target itself. Lowering keeps no
// floating value in registers: an H value would take four of the six, and
// the instructions are as fast from memory.
//
// An operation is done in its derived type's format (sema's arith.go,
// Table 25: the larger precision wins), so an operand of a shorter format
// is converted first, by a FloatMove (CVTFD, CVTFG, CVTFH, CVTDH, CVTGH)
// into a temporary. Sema has made every constant operand a constant of the
// operation's type, rounded once from its exact value (8.2.3.3), so a
// constant is a datum of that format already.
//
// Worked through, with X FLOAT BINARY(24) (F) and Y FLOAT DECIMAL(15) (D):
// X*Y+1 is FLOAT BINARY(50), D. X is converted to D (CVTFD X,$F1), MULD3
// multiplies it by Y into $F2, and ADDD3 adds the D constant 1 into the
// target, if the target is D; into $F3 otherwise, which a CVTDF then
// rounds into an F target.
//
// The hardware raises the conditions (A.7): a result too large is a
// floating overflow fault (OVERFLOW), a division by zero a fault
// (ZERODIVIDE); a result too small is zero, unless the procedure has
// OPTIONS(UNDERFLOW), whose entry code sets the PSW's FU bit, making it a
// floating underflow fault (UNDERFLOW).

// floatTemp is a floating temporary of format f for the statement.
func (l *lowerer) floatTemp(f vaxfloat.Format) Floating {
	slot := l.temporary(FloatTemporary, f.Size(), "a FLOAT value")

	return Floating{At: Mem{Slot: slot}, Format: f}
}

// floatDatum is a FLOAT constant's datum: its value rounded to format f,
// spelled as PL/I would write it.
func (l *lowerer) floatDatum(c *sema.Const, f vaxfloat.Format) *Datum {
	v := floatValue(c, f)
	spelling := v.Text('E', floatDigits(f))

	return l.datum(fmt.Sprintf("float %s %s", f, spelling), func() *Datum {
		return &Datum{Kind: FloatDatum, Float: v, Format: f, Spelling: spelling}
	})
}

// floatValue is an arithmetic constant's value in format f: a FLOAT one
// already of that format as it is, any other rounded once from its exact
// value. Sema has checked that it is in the format's range; one too small
// is zero.
func floatValue(c *sema.Const, f vaxfloat.Format) vaxfloat.Value {
	if c.T.IsFloat() && !c.Exact && c.T.Format == f {
		return c.Float
	}

	v := c.Float
	if !c.T.IsFloat() {
		v = vaxfloat.FromRat(c.Rat())
	}

	r, err := vaxfloat.Round(f, v)
	if err != nil {
		return vaxfloat.FromInt(0)
	}

	return r
}

// floatDigits is how many digits after the point a value of format f is
// written with in dumps and comments: enough to tell any two apart, one
// fewer than ⌈bits/3.32⌉.
func floatDigits(f vaxfloat.Format) int {
	return (100*int(f.Precision())+331)/332 - 1
}

// flt is a FLOAT expression's value as a floating operand of its own
// type's format.
func (l *lowerer) flt(e sema.Expr) Floating {
	return l.fltInto(e, nil)
}

// fltInto is flt, but an operation's result goes into *into if it isn't
// nil: a place of e's format, an assignment's target. Only the last
// instruction writes it, after reading its operands, so the target may be
// one of them (X = X*Y + X is MULF3 X,Y,$F1 then ADDF3 $F1,X,X).
func (l *lowerer) fltInto(e sema.Expr, into *Floating) Floating {
	t := e.Type()

	switch e := e.(type) {
	case *sema.Const:
		return Floating{At: Mem{Datum: l.floatDatum(e, t.Format)}, Format: t.Format}
	case *sema.Ref, *sema.Elem, *sema.Held, *sema.ArrayReduce, *sema.FuncCall, *sema.Shared, *sema.Part, *sema.Placed:
		return Floating{At: l.placeOf(e), Format: t.Format}
	case *sema.Convert:
		return l.convertFloat(e, into)
	case *sema.Unary:
		if e.Op != sema.Neg {
			break
		}

		x := l.fltAs(e.Operand, t.Format)
		to := l.floatResult(into, t.Format)
		l.add(&Float{Kind: Neg, To: to, Left: x})

		return to
	case *sema.Power:
		return l.power(e, into)
	case *sema.BuiltinCall:
		return l.floatBuiltin(e, into)
	case *sema.Arith:
		left, right := l.fltAs(e.Left, t.Format), l.fltAs(e.Right, t.Format)
		to := l.floatResult(into, t.Format)
		l.add(&Float{Kind: arithOps[e.Op], To: to, Left: left, Right: right})

		return to
	}

	panic(fmt.Sprintf("ir: %T as a floating value", e))
}

// floatResult is where an operation of format f puts its value: into, or a
// new temporary.
func (l *lowerer) floatResult(into *Floating, f vaxfloat.Format) Floating {
	if into != nil {
		return *into
	}

	return l.floatTemp(f)
}

// fltAs is a FLOAT expression's value in format f: a constant's datum made
// in it, a value of that format as it is, any other converted into a
// temporary (FloatMove: CVTxy).
func (l *lowerer) fltAs(e sema.Expr, f vaxfloat.Format) Floating {
	if c, ok := e.(*sema.Const); ok {
		return Floating{At: Mem{Datum: l.floatDatum(c, f)}, Format: f}
	}

	x := l.flt(e)
	if x.Format == f {
		return x
	}

	to := l.floatTemp(f)
	l.add(&FloatMove{To: to, From: x})

	return to
}

// storeFloat stores a FLOAT value at a target of type t: computed straight
// into it when it is an operation of the target's format, else computed and
// moved there, converted if the formats differ (rounded: A.1.1). Sema made
// a constant one of the target's type.
func (l *lowerer) storeFloat(to Mem, t sema.Type, e sema.Expr) {
	dst := Floating{At: to, Format: t.Format}

	switch e.(type) {
	case *sema.Arith, *sema.Unary, *sema.Convert, *sema.Power, *sema.BuiltinCall:
		if e.Type().Format == t.Format {
			l.fltInto(e, &dst)

			return
		}
	}

	l.add(&FloatMove{To: dst, From: l.fltAs(e, e.Type().Format)})
}

// floatCond is a comparison of FLOAT values (12.2.2), in their derived
// type's format, the wider of theirs (sema made a constant one of that
// type): CMPx. As decCond, the conversions are the condition's own.
func (l *lowerer) floatCond(e *sema.Compare) Cond {
	f := wider(e.Left.Type().Format, e.Right.Type().Format)

	c := &FloatCmp{Rel: relations[e.Op]}
	c.Before = l.collect(func() {
		c.Left = l.fltAs(e.Left, f)
		c.Right = l.fltAs(e.Right, f)
	})

	return c
}

// wider is the format of the two with the larger precision: F is the
// narrowest, H the widest, and D and G, never in one compilation together,
// between.
func wider(a, b vaxfloat.Format) vaxfloat.Format {
	if a.Precision() >= b.Precision() {
		return a
	}

	return b
}

// floatItem is the class SD descriptor of a FLOAT value of type t (its
// pointer not yet given): its format's data type, DSC$W_LENGTH its bytes,
// and DSC$B_DIGITS its decimal precision, which sets the item's layout in
// PUT LIST (A.3.1.2: a FLOAT BINARY(p) value is written as FLOAT
// DECIMAL(⌈p/3.32⌉)).
func floatItem(t sema.Type) Descriptor {
	return Descriptor{Class: ClassSD, Dtype: FloatDtype(t.Format), Length: t.Size(), Digits: t.DecimalPrecision()}
}
