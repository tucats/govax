package ir

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/sema"
)

// long is a FIXED BINARY expression as a longword value, the integer that
// holds it at its own type's scale (lowerbinary.go): every operation
// is done in longwords (Part A's A.3.6), so a byte or word variable is
// converted as it is loaded, and an operation's operands are longwords.
// Since every derived precision is at most 31, a result that leaves 32
// bits has more digits than its type allows, and the hardware's overflow
// trap is PL/I's FIXEDOVERFLOW.
func (l *lowerer) long(e sema.Expr) Value {
	switch e := e.(type) {
	case *sema.Const:
		return &Const{Value: constValue(e), W: Long}
	case *sema.Ref, *sema.Elem, *sema.Held, *sema.ArrayReduce, *sema.FuncCall, *sema.Shared, *sema.Part, *sema.Placed:
		if v := symbolic(e); v != nil {
			return narrowed(v, Long)
		}

		return l.valueAt(e, Long)
	case *sema.Convert:
		return l.convertLong(e)
	case *sema.Unary:
		if e.Op != sema.Neg {
			break
		}

		return &Op{Kind: Neg, Left: l.long(e.Operand)}
	case *sema.Arith:
		return l.binaryArith(e)
	case *sema.BuiltinCall:
		return l.binaryBuiltin(e)
	case *sema.StringLength:
		return l.stringLength(e)
	case *sema.Relocate:
		return l.relocate(e)
	case *sema.FileConst:
		return &Addr{Of: Mem{Static: l.statics.fileCell(e.Sym)}}
	case *sema.CondConst:
		return &Addr{Of: Mem{Static: l.statics.conditionCell(e.Sym)}}
	}

	panic(fmt.Sprintf("ir: %T as a binary value", e))
}

// arithOps are sema's arithmetic operations as the IR's.
var arithOps = map[sema.Op]OpKind{sema.Add: Add, sema.Sub: Sub, sema.Mul: Mul, sema.Div: Div}

// valueAt is a FIXED BINARY expression as a value of width w, to be stored
// in a place of that width: a constant made that width (sema has checked
// that it fits), a variable of that width loaded as it is, and anything
// else converted, which traps if the value doesn't fit (A.1.1).
func (l *lowerer) valueAt(e sema.Expr, w Width) Value {
	switch e := e.(type) {
	case *sema.Const:
		return &Const{Value: constValue(e), W: w}
	case *sema.Ref, *sema.Elem, *sema.Held, *sema.ArrayReduce, *sema.FuncCall, *sema.Shared, *sema.Part, *sema.Placed:
		if v := symbolic(e); v != nil {
			return narrowed(v, w)
		}

		load := &Load{From: l.placeOf(e), W: WidthOf(e.Type())}
		if load.W == w {
			return load
		}

		return &Convert{To: w, From: load}
	}

	return narrowed(l.long(e), w)
}

// symbolic is a reference to a VALUE variable as its global symbol's value,
// of the variable's width; nil for any other expression. Such a variable
// has no storage (sema's storage.go).
func symbolic(e sema.Expr) Value {
	r, ok := e.(*sema.Ref)
	if !ok || r.Sym.Home() != sema.ValueHome {
		return nil
	}

	return &Symbolic{Name: r.Sym.Name, W: WidthOf(r.Sym.Type)}
}

// narrowed is a longword value converted to width w, if w is narrower.
func narrowed(v Value, w Width) Value {
	if v.Width() == w {
		return v
	}

	return &Convert{To: w, From: v}
}

// constValue is a FIXED BINARY constant's value, which sema has kept within
// 31 bits.
func constValue(c *sema.Const) int64 {
	if c.Value == nil || !c.Value.IsInt64() {
		panic("ir: a constant out of range")
	}

	return c.Value.Int64()
}

// relations are sema's comparison operations as the IR's relations.
var relations = map[sema.Op]Relation{
	sema.Eq: Eq, sema.Ne: Ne, sema.Lt: Lt, sema.Le: Le, sema.Gt: Gt, sema.Ge: Ge,
}

// cond is a test of a bit string as a condition: a comparison, & and | of
// two BIT(1) values and ^ of one, tested only as far as they must be (12.3),
// or any other bit string, true if any of its bits is 1 (14.4, bitCond). A
// constant test is the caller's (branch); sema leaves none inside another
// operation.
func (l *lowerer) cond(e sema.Expr) Cond {
	// A test's parts are straight-line code (collect), so the array
	// built-ins in it, loops, are computed first (hoistReduces).
	if l.collecting == 0 {
		l.hoistReduces(e)
	}

	switch e := e.(type) {
	case *sema.Compare:
		rel := relations[e.Op]

		if e.Left.Type().IsPair() {
			return l.labelCond(e)
		}

		if e.Left.Type().Kind == sema.FixedDecimal {
			return l.decCond(e)
		}

		if e.Left.Type().IsFloat() {
			return l.floatCond(e)
		}

		if e.Left.Type().Kind == sema.Bit {
			return l.bitCompare(e)
		}

		if e.Left.Type().Kind == sema.Character {
			c := &TextCmp{Rel: rel}
			c.Before = l.collect(func() {
				c.Left, c.Right = l.textOf(e.Left), l.textOf(e.Right)
			})

			return c
		}

		return l.binaryCmp(e)
	case *sema.Logical:
		if e.T != sema.Bits(1) {
			break
		}

		if e.Op == sema.And {
			return &And{Left: l.cond(e.Left), Right: l.cond(e.Right)}
		}

		return &Or{Left: l.cond(e.Left), Right: l.cond(e.Right)}
	case *sema.Unary:
		if e.Op == sema.Not && e.T == sema.Bits(1) {
			return &Not{Of: l.cond(e.Operand)}
		}
	}

	if e.Type().Kind == sema.Bit {
		return l.bitCond(e)
	}

	panic(fmt.Sprintf("ir: %T as a test", e))
}

// branch ends the current block with a test of e: to then if it is true,
// else to otherwise. A constant test is a jump.
func (l *lowerer) branch(e sema.Expr, then, otherwise *Block) {
	if c, ok := e.(*sema.Const); ok {
		to := otherwise
		if c.True() {
			to = then
		}

		l.current.End = &Jump{To: to}

		return
	}

	l.current.End = &Branch{If: l.cond(e), Then: then, Else: otherwise}
}

// branchStacked is branch for a test that makes a string on the stack
// (sema's TestStacked and the like): a branch can't give the room back on
// each of its edges, so the test's value is computed first, as a BIT(1)
// value in a temporary, the room given back, and the branch made on the
// value. A test that makes none is branch's.
func (l *lowerer) branchStacked(e sema.Expr, stacked bool, then, otherwise *Block) {
	if !stacked {
		l.branch(e, then, otherwise)

		return
	}

	var value Value

	l.withStack(func() { value = l.condValue(e) })

	l.current.End = &Branch{If: &Cmp{Rel: Ne, Left: value, Right: &Const{Value: 0, W: Long}}, Then: then, Else: otherwise}
}
