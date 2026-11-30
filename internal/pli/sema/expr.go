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
		return a.name(e)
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
		if !a.constant {
			return a.apply(e)
		}

		a.notImpl(e.Position(), "an INITIAL value that isn't a constant")
	case *ast.Qualified:
		a.notImpl(e.Position(), "a structure member reference")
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

// name types a reference to a variable.
func (a *analyzer) name(e *ast.Name) Expr {
	if a.constant {
		a.notImpl(e.Pos, "an INITIAL value that isn't a constant")

		return &broken{pos: e.Pos}
	}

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
	case sym.Array != nil:
		// A whole array stands only where aggregate reads it: arithmetic
		// "cannot have arrays as operands" (10.1.4).
		a.report("ARRAYSCALAR", e.Pos, e.Name)

		return &broken{pos: e.Pos}
	}

	return &Ref{Sym: sym, Pos: e.Pos}
}

// number types an arithmetic constant. An integer is FIXED DECIMAL of its
// digits' count (8.2.2.1); a fraction and a floating constant are later
// phases'; 101B is no VAX-11 PL/I constant at all (8.2.1, "The review").
func (a *analyzer) number(t lex.Token) Expr {
	switch {
	case t.Kind == lex.BinaryNumber:
		a.report("NOBINCONST", t.Pos, t.Text)
	case t.Kind == lex.Float:
		a.notImpl(t.Pos, "a floating-point constant")
	case t.Scale > 0:
		a.notImpl(t.Pos, "a fixed-point constant with a fraction, as "+t.Text)
	case t.Precision > MaxDecimal:
		a.report("CONSTBIG", t.Pos, t.Text, MaxDecimal)
	default:
		v, _ := new(big.Int).SetString(strings.TrimSuffix(t.Value, "."), 10)

		return &Const{T: Decimal(t.Precision), Value: v, Pos: t.Pos}
	}

	return &broken{pos: t.Pos}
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

// prefix types +x, -x, and ^x: + and - on a FIXED value keep its type, ^
// takes a BIT(1) one. A constant operand is folded.
func (a *analyzer) prefix(e *ast.Prefix) Expr {
	operand := a.expr(e.Operand)
	t := operand.Type()

	switch {
	case t.Kind == Invalid:
		return operand
	case (e.Op == lex.Plus || e.Op == lex.Minus) && t.IsFixed():
		if e.Op == lex.Plus {
			return operand
		}

		if c, ok := operand.(*Const); ok {
			return &Const{T: c.T, Value: new(big.Int).Neg(c.Value), Pos: e.Pos, Converted: c.Converted}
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

// arithmetic types + - * / on FIXED operands (A.3.3). Two constants are
// folded exactly; otherwise the result is FIXED BINARY, a decimal constant
// operand made binary.
func (a *analyzer) arithmetic(e *ast.Infix, op Op, left, right Expr) Expr {
	lt, rt := left.Type(), right.Type()

	for _, t := range []Type{lt, rt} {
		if !t.IsFixed() {
			a.notImpl(e.OpPos, "arithmetic on a "+t.String()+" value")

			return &broken{pos: e.Position()}
		}
	}

	t, ok := arithmeticType(op, lt, rt)
	if !ok {
		a.notImpl(e.OpPos, "dividing one decimal constant by another (a scaled result)")

		return &broken{pos: e.Position()}
	}

	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	if lconst && rconst && t.Kind == FixedDecimal {
		return a.fold(e, op, lc, rc, t)
	}

	left, right = a.toBinary(left), a.toBinary(right)
	if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
		return &broken{pos: e.Position()}
	}

	return &Arith{Op: op, Left: left, Right: right, T: t}
}

// fold computes an operation on two decimal constants, as the compiler
// must: PL/I gives the result a precision (A.3.3), and a value too large
// for it is FIXEDOVERFLOW, reported now.
func (a *analyzer) fold(e *ast.Infix, op Op, left, right *Const, t Type) Expr {
	v := new(big.Int)

	switch op {
	case Add:
		v.Add(left.Value, right.Value)
	case Sub:
		v.Sub(left.Value, right.Value)
	case Mul:
		v.Mul(left.Value, right.Value)
	}

	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(t.Precision)), nil)
	if new(big.Int).Abs(v).Cmp(limit) >= 0 {
		a.report("CONSTOVERFLOW", e.OpPos, v.String(), t.String())

		return &broken{pos: e.Position()}
	}

	return &Const{T: t, Value: v, Pos: left.Pos}
}

// toBinary is a FIXED DECIMAL constant converted to FIXED BINARY, as the
// compiler converts one that meets a binary operand, target, or limit
// ("The review"): its precision 1+⌈3.32·p⌉, at most 31. A value beyond a
// longword is reported. Anything else is returned as it is.
func (a *analyzer) toBinary(e Expr) Expr {
	c, ok := e.(*Const)
	if !ok || c.T.Kind != FixedDecimal {
		return e
	}

	t := Binary(BinaryFromDecimal(c.T.Precision))

	if !fitsStorage(c.Value, Binary(MaxBinary)) {
		a.report("CONSTRANGE", c.Pos, c.Value.String(), Binary(MaxBinary).String())

		return &broken{pos: c.Pos}
	}

	return &Const{T: t, Value: c.Value, Pos: c.Pos, Converted: true}
}

// compare types a comparison (12.2.2): FIXED with FIXED, compared as
// binary, or CHARACTER with CHARACTER. Two constants are folded.
func (a *analyzer) compare(e *ast.Infix, op Op, left, right Expr) Expr {
	lt, rt := left.Type(), right.Type()
	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	switch {
	case lt.IsFixed() && rt.IsFixed():
		if lconst && rconst {
			return bitConst(holds(op, lc.Value.Cmp(rc.Value)), e)
		}

		left, right = a.toBinary(left), a.toBinary(right)
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: e.Position()}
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
