package sema

import (
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/pli/strfn"
)

// expr types an expression (A.3). Something wrong or not implemented is
// reported once and becomes a broken expression, whose Invalid type makes
// everything around it quiet.
func (a *analyzer) expr(e ast.Expr) Expr {
	switch e := e.(type) {
	case *ast.Analyzed:
		return e.Value.(Expr)
	case *ast.Name:
		return a.scalar(a.ref(e))
	case *ast.Number:
		if e.Token.Imaginary {
			return a.imaginary(a.number(e.Token))
		}

		return a.number(e.Token)
	case *ast.String:
		return a.str(e.Token)
	case *ast.BitString:
		return a.bitString(e.Token)
	case *ast.Prefix:
		return a.prefix(e)
	case *ast.Infix:
		return a.infix(e)
	case *ast.Apply:
		return a.scalar(a.ref(e))
	case *ast.Qualified:
		return a.scalar(a.ref(e))
	case *ast.Locate:
		return a.scalar(a.locateRef(e, nil))
	case *ast.DataDo:
		a.notImpl(e.Position(), "a repetitive item, (... DO ...)")
	case *ast.Star:
		a.report("STARVALUE", e.Pos)
	case *ast.Omitted:
		a.report("OMITTED", e.Pos)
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
		return a.labelConst(sym, e.Pos, 0, false)
	case sym.Class == Entry:
		return a.entryConst(sym, e)
	case sym.Class == File:
		return &FileConst{Sym: sym, Pos: e.Pos}
	case sym.Class == Builtin && builtins[sym.Name] == builtinSubroutine:
		a.report("BUILTINCALL", e.Pos, e.Name)

		return &broken{pos: e.Pos}
	case sym.Class == Builtin:
		// An arithmetic built-in without its arguments says what it takes.
		if value, ok := a.builtinValue(sym.Name, e.Pos, nil); ok {
			return value
		}

		a.notImpl(e.Pos, "the built-in function "+e.Name)

		return &broken{pos: e.Pos}
	case sym.Class != Variable:
		a.notImpl(e.Pos, "using "+sym.describe()+", "+e.Name+", as a value")

		return &broken{pos: e.Pos}
	}

	return &Ref{Sym: sym, Pos: e.Pos}
}

// integer is a value where an integer is needed (a subscript, an
// iteration factor, a count): an integer as it is; any other arithmetic
// value converted to FIXED BINARY(31), its fraction truncated toward zero,
// with NOTINT (the User's Guide's message for an implicit conversion to an
// integer): a constant now, a value the program computes when it runs.
// Anything else is returned as it is, for the caller to refuse.
func (a *analyzer) integer(value Expr) Expr {
	t := value.Type()
	c, isConst := value.(*Const)

	if t.IsComplex() {
		a.report("COMPLEXUSE", value.Position(), "where an integer is needed")

		return &broken{pos: value.Position()}
	}

	if !t.IsArithmetic() || t.IsInteger() {
		return value
	}

	if !isConst {
		a.report("NOTINT", value.Position(), "this "+t.String()+" value")

		return &Convert{Operand: value, T: Binary(MaxBinary)}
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
		a.report("STRINGLONG", t.Pos, MaxLength, "characters")

		return &broken{pos: t.Pos}
	}

	text := strings.Repeat(t.Value, t.Repeat)

	return &Const{T: Char(len(text)), Text: text, Pos: t.Pos}
}

// prefix types +x, -x, and ^x: + and - on an arithmetic value keep its
// type (Phase 120's A.3.3), ^ complements every bit of a bit string
// (12.2.1), a value that isn't one converted first (NOTBIT). A constant
// operand is folded.
func (a *analyzer) prefix(e *ast.Prefix) Expr {
	operand := a.expr(e.Operand)

	if operand.Type().IsComplex() && (e.Op == lex.Plus || e.Op == lex.Minus) {
		if e.Op == lex.Plus {
			return operand
		}

		return a.complexNeg(operand, e.Pos)
	}

	if e.Op == lex.Plus || e.Op == lex.Minus {
		operand = a.arithOperand(operand, "as prefix "+e.Op.String()+"'s operand")
	}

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
	case e.Op == lex.Not:
		operand = a.bitOperand(operand, "as ^'s operand")
		if operand.Type().Kind == Invalid {
			return operand
		}

		if c, ok := operand.(*Const); ok {
			return &Const{T: c.T, Text: strfn.ComplementBits(c.Text), Pos: e.Pos}
		}

		return &Unary{Op: Not, Operand: operand, T: operand.Type(), Pos: e.Pos}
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
		return a.power(e.OpPos, left, right)
	case lex.Concat:
		return a.concat(e.OpPos, left, right)
	case lex.Plus, lex.Minus, lex.Star, lex.Slash:
		return a.arithmetic(e.OpPos, arithOps[e.Op], left, right)
	case lex.And, lex.Or:
		return a.logical(e, left, right)
	default:
		return a.compare(e.OpPos, compareOps[e.Op], left, right)
	}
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
// (toFloat). opPos is where the operator stands.
func (a *analyzer) arithmetic(opPos source.Pos, op Op, left, right Expr) Expr {
	pos := left.Position()
	what := "as an operand of " + op.String()
	left, right = a.numericOperand(left, what), a.numericOperand(right, what)

	if left.Type().IsComplex() || right.Type().IsComplex() {
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: pos}
		}

		return a.complexArith(opPos, op, left, right)
	}

	lt, rt := left.Type(), right.Type()

	if lt.Kind == Invalid || rt.Kind == Invalid {
		return &broken{pos: pos}
	}

	t, problem := arithResult(op, lt, rt, a.gFloat)
	if problem != "" {
		a.report(problem, opPos, op.String())

		return &broken{pos: pos}
	}

	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	if lconst && rconst {
		return a.fold(opPos, op, lc, rc, t)
	}

	if t.IsFloat() {
		left, right = a.toFloat(left, t), a.toFloat(right, t)
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: pos}
		}
	}

	if t.Kind == FixedBinary {
		left, right = a.toBinary(left), a.toBinary(right)
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: pos}
		}
	}

	return &Arith{Op: op, Left: left, Right: right, T: t}
}

// toFloat is an operand of an operation done in FLOAT type t: a constant
// converted to t now, rounded once from its exact value (8.2.3.3: "The
// target type for the conversion depends on the context"); a FLOAT value as
// it is, the IR converting it to t's format if its own is another; a FIXED
// value the program computes converted to t when it runs (Convert: A.5,
// rounded once to t's format).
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

	return &Convert{Operand: e, T: t}
}

// toBinary is an unscaled FIXED DECIMAL constant converted to FIXED BINARY,
// as the compiler converts one that meets a binary operand, target, or
// limit (Phase 120's review): its precision 1+⌈3.32·p⌉, at most 31. A
// value beyond a longword is reported. A FIXED DECIMAL value the program
// computes is converted when it runs (Convert), to FIXED BINARY(1+⌈3.32·p⌉,
// ⌈3.32·q⌉) (A.5). Anything else is returned as it is.
func (a *analyzer) toBinary(e Expr) Expr {
	c, ok := e.(*Const)

	if t := e.Type(); !ok && t.Kind == FixedDecimal {
		return &Convert{Operand: e, T: Fixed(FixedBinary, BinaryFromDecimal(t.Precision), min(MaxBinary, bitsOfDigits(t.Scale)))}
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
// their derived type (compareType), CHARACTER with CHARACTER, or BIT with
// BIT; CHARACTER with BIT compares characters, the bit string's 0s and 1s
// (IBM's rule, Phase 124's A.4). Two
// constants are folded: FIXED ones exactly, FLOAT ones in the derived
// format. opPos is where the operator stands.
func (a *analyzer) compare(opPos source.Pos, op Op, left, right Expr) Expr {
	lt, rt := left.Type(), right.Type()

	if lt.IsComplex() || rt.IsComplex() {
		left, right = a.numericOperand(left, "in a comparison"), a.numericOperand(right, "in a comparison")
		if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
			return &broken{pos: left.Position()}
		}

		return a.complexCompare(opPos, op, left, right)
	}

	// Two LABEL values are equal if they are the same statement in the same
	// activation (14.6), two ENTRY values if the same entry point with the
	// same link (13.2.1.2); = and ^= are their only comparisons.
	if lt.Noncomputational() || rt.Noncomputational() {
		// NULL() compares with an offset as the null offset.
		if lt.IsLocator() && rt.IsLocator() && lt.Kind != rt.Kind {
			if c, ok := right.(*Const); ok {
				right, rt = &Const{T: lt, Value: c.Value, Text: c.Text, Pos: c.Pos, Converted: true}, lt
			} else if c, ok := left.(*Const); ok {
				left, lt = &Const{T: rt, Value: c.Value, Text: c.Text, Pos: c.Pos, Converted: true}, rt
			}
		}

		if lt.Kind != rt.Kind || op != Eq && op != Ne || lt.Kind == AreaValue {
			a.report(pairUse(lt, rt), opPos)

			return &broken{pos: left.Position()}
		}

		return &Compare{Op: op, Left: left, Right: right}
	}

	// A picture is its characters against a character string, its value
	// against anything else (Phase 124's A.4).
	switch {
	case lt.Kind == Picture && rt.Kind == Character:
		return a.compare(opPos, op, picText(left), right)
	case rt.Kind == Picture && lt.Kind == Character:
		return a.compare(opPos, op, left, picText(right))
	case lt.Kind == Picture:
		return a.compare(opPos, op, a.picValue(left), right)
	case rt.Kind == Picture:
		return a.compare(opPos, op, left, a.picValue(right))
	}

	pos := left.Position()
	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	switch {
	case lt.IsArithmetic() && rt.IsArithmetic():
		t, problem := compareType(lt, rt, a.gFloat)

		switch {
		case problem != "":
			a.report(problem, opPos, op.String())

			return &broken{pos: pos}
		case lconst && rconst && t.IsFloat():
			l, err1 := floatOf(lc, t.Format)
			r, err2 := floatOf(rc, t.Format)

			if err1 != nil || err2 != nil {
				a.report("CONSTOVERFLOW", opPos, "an operand", t.String())

				return &broken{pos: pos}
			}

			return bitConst(holds(op, l.Cmp(r)), pos)
		case lconst && rconst:
			return bitConst(holds(op, lc.Rat().Cmp(rc.Rat())), pos)
		}

		if t.IsFloat() {
			left, right = a.toFloat(left, t), a.toFloat(right, t)
			if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
				return &broken{pos: pos}
			}
		}

		if t.Kind == FixedBinary {
			left, right = a.toBinary(left), a.toBinary(right)
			if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
				return &broken{pos: pos}
			}
		}

		return &Compare{Op: op, Left: left, Right: right}
	case lt.Kind == Character && rt.Kind == Character:
		if lconst && rconst {
			return bitConst(holds(op, strfn.Compare(lc.Text, rc.Text, ' ')), pos)
		}

		return &Compare{Op: op, Left: left, Right: right}
	case lt.Kind == Bit && rt.Kind == Bit:
		// The shorter padded with zeros on the right (IBM's rule, Phase
		// 124's A.4): as characters, '0' before '1'.
		if lconst && rconst {
			return bitConst(holds(op, strfn.Compare(lc.Text, rc.Text, '0')), pos)
		}

		return &Compare{Op: op, Left: left, Right: right}
	case lt.Kind == Character && rt.Kind == Bit:
		return a.compare(opPos, op, left, bitsToText(right, Type{Kind: Character, Length: rt.Length, Varying: rt.Varying}))
	case lt.Kind == Bit && rt.Kind == Character:
		return a.compare(opPos, op, bitsToText(left, Type{Kind: Character, Length: lt.Length, Varying: lt.Varying}), right)
	case lt.IsArithmetic() && rt.IsString() || lt.IsString() && rt.IsArithmetic():
		a.report("BADCOMPARE", opPos, lt.String(), rt.String())
	case lt.Noncomputational() || rt.Noncomputational():
		a.report("NOCOMPARE", opPos, lt.String(), rt.String())
	default:
		a.notImpl(opPos, "comparing a "+lt.String()+" value with a "+rt.String()+" one")
	}

	return &broken{pos: pos}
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

// logical types & and | (12.2.2): bit strings, the shorter padded with
// zeros on the right, BIT(max(l1,l2)) (IBM's rule, Phase 124's A.4); an
// operand that isn't a bit string is converted (NOTBIT). Two constants
// are folded. On two BIT(1) operands the IR tests only as far as it must
// (12.3); a constant BIT(1) operand settles the result or leaves it to the
// other.
func (a *analyzer) logical(e *ast.Infix, left, right Expr) Expr {
	op := And
	if e.Op == lex.Or {
		op = Or
	}

	left = a.bitOperand(left, "as "+op.String()+"'s operand")
	right = a.bitOperand(right, "as "+op.String()+"'s operand")

	lt, rt := left.Type(), right.Type()
	if lt.Kind == Invalid || rt.Kind == Invalid {
		return &broken{pos: e.Position()}
	}

	lc, lconst := left.(*Const)
	rc, rconst := right.(*Const)

	if lconst && rconst {
		return &Const{T: Bits(max(lt.Length, rt.Length)), Text: strfn.CombineBits(lc.Text, rc.Text, op == Or), Pos: lc.Pos}
	}

	t := Bits(max(lt.Length, rt.Length))
	if lt.Varying || rt.Varying {
		t.Varying = true
	}

	// '1'B | x is '1'B, '0'B | x is x, and & the other way round, when both
	// are BIT(1). A comparison has no side effects in the subset, so
	// leaving one out changes nothing but the time taken.
	if t == bit1 {
		for _, pair := range [][2]Expr{{left, right}, {right, left}} {
			if c, ok := pair[0].(*Const); ok {
				set := c.True()
				if set == (op == Or) {
					return bitConst(set, e.Position())
				}

				return pair[1]
			}
		}
	}

	return &Logical{Op: op, Left: left, Right: right, T: t}
}

// bitOperand is a value where a bit string is needed, a test's or an
// operand of ^, &, or |: a bit string as it is; a number or a character
// string converted (A.5: a number its integral part's BitLength bits, a
// string its 0s and 1s), with NOTBIT (Phase 124's A.4). what says where,
// for the message.
func (a *analyzer) bitOperand(e Expr, what string) Expr {
	t := e.Type()

	if t.Kind == Picture {
		a.report("NOTBIT", e.Position(), t.String(), what)

		e = a.picValue(e)
		converted, _ := a.toBits(e, Bits(BitLength(e.Type())))

		return converted
	}

	switch {
	case t.Kind == Invalid, t.Kind == Bit:
		return e
	case t.IsArithmetic(), t.Kind == Character:
		a.report("NOTBIT", e.Position(), t.String(), what)

		to := Type{Kind: Bit, Length: t.Length, Varying: t.Varying}
		if t.IsArithmetic() {
			to = Bits(BitLength(t))
		}

		converted, ok := a.toBits(e, to)
		if !ok {
			return &broken{pos: e.Position()}
		}

		return converted
	}

	if t.Noncomputational() {
		a.report("NOCONVERT", e.Position(), t.String(), "BIT")
	} else {
		a.notImpl(e.Position(), "converting a "+t.String()+" value to BIT")
	}

	return &broken{pos: e.Position()}
}

// bitString types a bit-string constant (8.4.1), its replication factor
// applied: the lexer has made its characters 0s and 1s, whatever its base.
func (a *analyzer) bitString(t lex.Token) Expr {
	if len(t.Value)*t.Repeat > MaxLength {
		a.report("STRINGLONG", t.Pos, MaxLength, "bits")

		return &broken{pos: t.Pos}
	}

	text := strings.Repeat(t.Value, t.Repeat)

	return &Const{T: Bits(len(text)), Text: text, Pos: t.Pos}
}

// bitConst is a folded BIT(1) value, '1'B or '0'B, at pos.
func bitConst(v bool, pos source.Pos) *Const {
	if v {
		return &Const{T: bit1, Text: "1", Pos: pos}
	}

	return &Const{T: bit1, Text: "0", Pos: pos}
}
