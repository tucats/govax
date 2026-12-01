package sema

import (
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// expr types an expression (A.3). Something wrong or not implemented is
// reported once and becomes a broken expression, whose Invalid type makes
// everything around it quiet.
func (a *analyzer) expr(e ast.Expr) Expr {
	switch e := e.(type) {
	case *ast.Name:
		return a.scalar(a.name(e))
	case *ast.Number:
		return a.number(e.Token)
	case *ast.String:
		return a.str(e.Token)
	case *ast.BitString:
		a.notImpl(e.Token.Pos, "a bit-string constant")
	case *ast.Prefix:
		return a.prefix(e)
	case *ast.Infix:
		return a.infix(e)
	case *ast.Apply:
		return a.scalar(a.ref(e))
	case *ast.Qualified:
		return a.scalar(a.qualified(e))
	case *ast.Locate:
		a.notImpl(e.Position(), "a pointer-qualified reference (->)")
	case *ast.DataDo:
		a.notImpl(e.Position(), "a repetitive item, (... DO ...)")
	case *ast.Star:
		a.report("STARVALUE", e.Pos)
	case *ast.BadExpr:
		// The lexer reported it.
	}

	return &broken{pos: e.Position()}
}

// name types a reference of one name: a variable, perhaps a whole array or
// structure (which expr then refuses).
func (a *analyzer) name(e *ast.Name) Expr {
	sym := a.lookup(e)

	switch {
	case sym == nil || sym.broken:
		return &broken{pos: e.Pos}
	case sym.Class == Label:
		a.notImpl(e.Pos, "using the label "+e.Name+" as a value")

		return &broken{pos: e.Pos}
	case sym.Class == Builtin && builtins[sym.Name] == builtinSubroutine:
		a.report("BUILTINCALL", e.Pos, e.Name)

		return &broken{pos: e.Pos}
	case sym.Class == Builtin:
		a.notImpl(e.Pos, "the built-in function "+e.Name)

		return &broken{pos: e.Pos}
	case sym.Class != Variable:
		a.notImpl(e.Pos, "using "+sym.describe()+", "+e.Name+", as a value")

		return &broken{pos: e.Pos}
	}

	return &Ref{Sym: sym, Pos: e.Pos}
}

// integer is a value where an integer is needed (a subscript, an
// iteration factor, a DO's start, limit, or step, a count): an integer as
// it is; a constant with a fraction or a FLOAT one converted to FIXED
// BINARY(31) now, its fraction truncated, with NOTINT (the User's Guide's
// message for an implicit conversion to an integer). A scaled FIXED value
// the program computes is NOTIMPL, its conversion Phase 123's subtask 6.
// Anything else is returned as it is, for the caller to refuse.
func (a *analyzer) integer(value Expr) Expr {
	t := value.Type()
	c, isConst := value.(*Const)

	if !t.IsArithmetic() || t.IsInteger() {
		return value
	}

	if !isConst {
		// Converting it when the program runs is Phase 123's subtask 6.
		a.notImpl(value.Position(), "a "+t.String()+" value where an integer is needed")

		return &broken{pos: value.Position()}
	}

	a.report("NOTINT", c.Pos, c.Literal())

	converted, ok := a.convertConst(c, Binary(MaxBinary))
	if !ok {
		return &broken{pos: c.Pos}
	}

	return converted
}

// str types a character-string constant, its replication factor applied.
func (a *analyzer) str(t lex.Token) Expr {
	if len(t.Value)*t.Repeat > MaxLength {
		a.report("STRINGLONG", t.Pos, MaxLength)

		return &broken{pos: t.Pos}
	}

	text := strings.Repeat(t.Value, t.Repeat)

	return &Const{T: Char(len(text)), Text: text, Pos: t.Pos}
}

// prefix types +x, -x, and ^x: + and - on an arithmetic value keep its
// type (Phase 120's A.3.3), ^ takes a BIT(1) one. A constant operand is
// folded.
func (a *analyzer) prefix(e *ast.Prefix) Expr {
	operand := a.expr(e.Operand)
	t := operand.Type()

	switch {
	case t.Kind == Invalid:
		return operand
	case (e.Op == lex.Plus || e.Op == lex.Minus) && t.IsArithmetic():
		if e.Op == lex.Plus {
			return operand
		}

		if c, ok := operand.(*Const); ok {
			return negate(c, e.Pos)
		}

		return &Unary{Op: Neg, Operand: operand, T: t, Pos: e.Pos}
	case e.Op == lex.Not && t.Kind == Bit:
		if c, ok := operand.(*Const); ok {
			return bitConst(c.Value.Sign() == 0, e)
		}

		return &Unary{Op: Not, Operand: operand, T: bit1, Pos: e.Pos}
	}

	a.notImpl(e.Pos, "prefix "+e.Op.String()+" of a "+t.String()+" value")

	return &broken{pos: e.Pos}
}

// infix types an infix operation by its operator's family.
func (a *analyzer) infix(e *ast.Infix) Expr {
	left, right := a.expr(e.Left), a.expr(e.Right)
	lt, rt := left.Type(), right.Type()

	if lt.Kind == Invalid || rt.Kind == Invalid {
		return &broken{pos: e.Position()}
	}

	switch e.Op {
	case lex.Power:
		a.notImpl(e.OpPos, "the ** operator")
	case lex.Concat:
		a.notImpl(e.OpPos, "the || operator")
	case lex.Plus, lex.Minus, lex.Star, lex.Slash:
		return a.arithmetic(e, arithOps[e.Op], left, right)
	case lex.And, lex.Or:
		return a.logical(e, left, right)
	default:
		return a.compare(e, compareOps[e.Op], left, right)
	}

	return &broken{pos: e.Position()}
}

// arithOps and compareOps are the operations of the infix operators.
var (
	arithOps   = map[lex.Kind]Op{lex.Plus: Add, lex.Minus: Sub, lex.Star: Mul, lex.Slash: Div}
	compareOps = map[lex.Kind]Op{
		lex.Eq: Eq, lex.Ne: Ne, lex.Lt: Lt, lex.Le: Le, lex.Gt: Gt, lex.Ge: Ge,
		lex.NotGt: Le, lex.NotLt: Ge,
	}
)

// arithmetic types + - * / on arithmetic operands by the result-type
// table (arith.go). Two constants are folded exactly (consts.go);
// otherwise an unscaled decimal constant meeting a binary operand is made
// binary (toBinary), and every operand of a FLOAT operation is made FLOAT
// (toFloat).
func (a *analyzer) arithmetic(e *ast.Infix, op Op, left, right Expr) Expr {
	lt, rt := left.Type(), right.Type()

	for _, t := range []Type{lt, rt} {
		if !t.IsArithmetic() {
			a.notImpl(e.OpPos, "arithmetic on a "+t.String()+" value")

			return &broken{pos: e.Position()}
		}
	}

	t, problem := arithResult(op, lt, rt, a.gFloat)
	if problem != "" {
		a.report(problem, e.OpPos, op.String())

		return &broken{pos: e.Position()}
	}

	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	if lconst && rconst {
		return a.fold(e.OpPos, op, lc, rc, t)
	}

	if t.IsFloat() {
		left, right = a.toFloat(left, t), a.toFloat(right, t)
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: e.Position()}
		}
	}

	if t.Kind == FixedBinary {
		left, right = a.toBinary(left), a.toBinary(right)
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: e.Position()}
		}
	}

	return &Arith{Op: op, Left: left, Right: right, T: t}
}

// toFloat is an operand of an operation done in FLOAT type t: a constant
// converted to t now, rounded once from its exact value (8.2.3.3: "The
// target type for the conversion depends on the context"); a FLOAT value as
// it is, the IR converting it to t's format if its own is another. A FIXED
// value the program computes would be converted when it runs, which is
// Phase 123's subtask 6: NOTIMPL until then.
func (a *analyzer) toFloat(e Expr, t Type) Expr {
	switch c, ok := e.(*Const); {
	case ok:
		converted, good := a.convertConst(c, t)
		if !good {
			return &broken{pos: c.Pos}
		}

		return converted
	case e.Type().IsFloat():
		return e
	}

	a.notImpl(e.Position(), "converting a "+e.Type().String()+" value to FLOAT")

	return &broken{pos: e.Position()}
}

// toBinary is an unscaled FIXED DECIMAL constant converted to FIXED BINARY,
// as the compiler converts one that meets a binary operand, target, or
// limit (Phase 120's review): its precision 1+⌈3.32·p⌉, at most 31. A
// value beyond a longword is reported. A FIXED DECIMAL value the program
// computes would need converting when it runs (CVTPL), which is Phase
// 123's subtask 6: NOTIMPL until then. Anything else is returned as it is.
func (a *analyzer) toBinary(e Expr) Expr {
	c, ok := e.(*Const)

	if !ok && e.Type().Kind == FixedDecimal {
		a.notImpl(e.Position(), "converting a "+e.Type().String()+" value to FIXED BINARY")

		return &broken{pos: e.Position()}
	}

	if !ok || c.T.Kind != FixedDecimal || c.T.Scale != 0 {
		return e
	}

	t := Binary(BinaryFromDecimal(c.T.Precision))

	if !fitsStorage(c.Value, Binary(MaxBinary)) {
		a.report("CONSTRANGE", c.Pos, c.Value.String(), Binary(MaxBinary).String())

		return &broken{pos: c.Pos}
	}

	return &Const{T: t, Value: c.Value, Pos: c.Pos, Converted: true}
}

// compare types a comparison (12.2.2): arithmetic with arithmetic, in
// their derived type (compareType), or CHARACTER with CHARACTER. Two
// constants are folded: FIXED ones exactly, FLOAT ones in the derived
// format.
func (a *analyzer) compare(e *ast.Infix, op Op, left, right Expr) Expr {
	lt, rt := left.Type(), right.Type()
	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	switch {
	case lt.IsArithmetic() && rt.IsArithmetic():
		t, problem := compareType(lt, rt, a.gFloat)

		switch {
		case problem != "":
			a.report(problem, e.OpPos, op.String())

			return &broken{pos: e.Position()}
		case lconst && rconst && t.IsFloat():
			l, err1 := floatOf(lc, t.Format)
			r, err2 := floatOf(rc, t.Format)

			if err1 != nil || err2 != nil {
				a.report("CONSTOVERFLOW", e.OpPos, "an operand", t.String())

				return &broken{pos: e.Position()}
			}

			return bitConst(holds(op, l.Cmp(r)), e)
		case lconst && rconst:
			return bitConst(holds(op, lc.Rat().Cmp(rc.Rat())), e)
		}

		if t.IsFloat() {
			left, right = a.toFloat(left, t), a.toFloat(right, t)
			if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
				return &broken{pos: e.Position()}
			}
		}

		if t.Kind == FixedBinary {
			left, right = a.toBinary(left), a.toBinary(right)
			if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
				return &broken{pos: e.Position()}
			}
		}

		return &Compare{Op: op, Left: left, Right: right}
	case lt.Kind == Character && rt.Kind == Character:
		if lconst && rconst {
			n := max(len(lc.Text), len(rc.Text))

			return bitConst(holds(op, strings.Compare(padded(lc.Text, n), padded(rc.Text, n))), e)
		}

		return &Compare{Op: op, Left: left, Right: right}
	case lt.Kind == Bit && rt.Kind == Bit:
		a.notImpl(e.OpPos, "comparing BIT values")
	default:
		a.notImpl(e.OpPos, "comparing a "+lt.String()+" value with a "+rt.String()+" one")
	}

	return &broken{pos: e.Position()}
}

// holds reports whether a comparison op is true of operands that compare
// as cmp (-1, 0, or 1).
func holds(op Op, cmp int) bool {
	switch op {
	case Eq:
		return cmp == 0
	case Ne:
		return cmp != 0
	case Lt:
		return cmp < 0
	case Le:
		return cmp <= 0
	case Gt:
		return cmp > 0
	}

	return cmp >= 0 // Ge
}

// logical types & and | on BIT(1) values; two constants are folded.
func (a *analyzer) logical(e *ast.Infix, left, right Expr) Expr {
	op := And
	if e.Op == lex.Or {
		op = Or
	}

	for _, t := range []Type{left.Type(), right.Type()} {
		if t.Kind != Bit {
			a.notImpl(e.OpPos, op.String()+" of a "+t.String()+" value")

			return &broken{pos: e.Position()}
		}
	}

	// A constant operand settles the result or leaves it to the other:
	// '1'B | x is '1'B, '0'B | x is x, and & the other way round. A
	// comparison has no side effects in the subset, so leaving one out
	// changes nothing but the time taken.
	for _, pair := range [][2]Expr{{left, right}, {right, left}} {
		if c, ok := pair[0].(*Const); ok {
			set := c.Value.Sign() != 0
			if set == (op == Or) {
				return bitConst(set, e)
			}

			return pair[1]
		}
	}

	return &Logical{Op: op, Left: left, Right: right}
}

// bitConst is a folded BIT(1) value, '1'B or '0'B, at e's position.
func bitConst(v bool, e ast.Expr) *Const {
	c := &Const{T: bit1, Value: big.NewInt(0), Pos: e.Position()}
	if v {
		c.Value.SetInt64(1)
	}

	return c
}
