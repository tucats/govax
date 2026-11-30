package prep

import (
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/source"
)

// A preprocessor expression is "any valid PL/I expression" (the 1983
// manual's 20.2.3.1), so the parser's own expression grammar reads it
// (parse.Expression), and this file computes the tree it makes. The
// arithmetic is "only decimal integer arithmetic of precision (10,0)":
// every operand and result is FIXED DECIMAL(10,0), a fraction truncated,
// so 7/2 is 3. The run-time conditions arithmetic could raise are
// messages here, at the operator: FIXEDOVERFLOW, ZERODIVIDE, CONVERSION.

// failed is what evaluating panics with after a message: the statement
// being run stops there (run recovers it), doing nothing more.
type failed struct{}

// fail reports a message at pos and stops the statement.
func (p *preprocessor) fail(ident string, pos source.Pos, args ...any) {
	p.messages.Report(ident, pos.Diag(), args...)

	panic(failed{})
}

// guarded runs a statement's work, stopping it quietly at a message
// (failed): the message has been reported, and nothing else should be.
func guarded(work func()) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(failed); !ok {
				panic(r)
			}
		}
	}()

	work()
}

// expression parses an expression from the start of a statement's tokens
// (which end with its semicolon, or are all there are to the end of the
// text) and returns it and the tokens after it. A mistake has been
// reported by the parser, and stops the statement.
func (p *preprocessor) expression(tokens []lex.Token) (ast.Expr, []lex.Token) {
	terminated := append(append([]lex.Token(nil), tokens...), endToken(tokens))

	e, used, ok := parse.Expression(terminated, p.messages)
	if !ok {
		panic(failed{})
	}

	if used > len(tokens) {
		used = len(tokens)
	}

	return e, tokens[used:]
}

// endToken is an EOF token to end a statement's tokens with, for the
// parser: at the last token's place, so that a message about a statement
// the text ended in the middle of points into it.
func endToken(tokens []lex.Token) lex.Token {
	end := lex.Token{Kind: lex.EOF}
	if n := len(tokens); n > 0 {
		end.Pos = tokens[n-1].Pos
	}

	return end
}

// endOfStatement checks that what is left of a statement's tokens, after
// what it has read, is only its semicolon: all is the statement's tokens.
func (p *preprocessor) endOfStatement(rest, all []lex.Token) {
	switch {
	case len(rest) == 0:
		p.fail("EXPECTED", endToken(all).Pos, "a semicolon", "the end of the program")
	case rest[0].Kind != lex.Semi:
		p.fail("EXPECTED", rest[0].Pos, "an operator or the statement's semicolon", parse.Describe(rest[0]))
	}
}

// eval computes an expression's value.
func (p *preprocessor) eval(e ast.Expr) value {
	switch e := e.(type) {
	case *ast.Number:
		return p.number(e.Token)

	case *ast.String:
		return p.long(charValue(strings.Repeat(e.Token.Value, e.Token.Repeat)), e.Token.Pos)

	case *ast.BitString:
		return p.long(bitValue(strings.Repeat(e.Token.Value, e.Token.Repeat)), e.Token.Pos)

	case *ast.Name:
		return p.name(e)

	case *ast.Apply:
		return p.apply(e)

	case *ast.Prefix:
		return p.prefix(e)

	case *ast.Infix:
		return p.infix(e)

	case *ast.BadExpr:
		// The lexer has reported it.
		panic(failed{})

	case *ast.Qualified:
		p.fail("PREPEXPR", e.Position(), "structure members")

	case *ast.Locate:
		p.fail("PREPEXPR", e.Position(), "pointer qualification")

	case *ast.Star:
		p.fail("PREPEXPR", e.Position(), "* arguments")
	}

	p.fail("PREPEXPR", e.Position(), "such operands")

	return value{}
}

// number is an arithmetic constant's value: its integer part.
func (p *preprocessor) number(t lex.Token) value {
	if t.Kind == lex.BinaryNumber {
		p.fail("NOBINCONST", t.Pos, t.Text)
	}

	n, _ := truncated(strings.TrimSuffix(t.Value, "."))

	f, err := fitFixed(n)
	if err != nil {
		p.fail(err.ident, t.Pos, err.args...)
	}

	return fixedValue(f)
}

// name is a name's value: a preprocessor variable's, a %REPLACE name's
// constant's (PHASE-122's review, question 7), or a procedure's, called
// with no arguments.
func (p *preprocessor) name(e *ast.Name) value {
	if v := p.variable(e.Name); v != nil {
		return v.value
	}

	if r, ok := p.replace[e.Name]; ok {
		c, _ := p.expression(r.tokens)

		return p.eval(c)
	}

	if pr := p.procedures[e.Name]; pr != nil {
		// A procedure named with no list is called with no arguments.
		return p.call(pr, nil, e.Pos)
	}

	if _, ok := builtins[e.Name]; ok {
		p.fail("PREPBARE", e.Pos, e.Name)
	}

	p.undeclared(e.Pos, e.Name)

	return value{}
}

// apply is a reference with arguments: a procedure's or a built-in
// function's.
func (p *preprocessor) apply(e *ast.Apply) value {
	n, ok := e.Fn.(*ast.Name)
	if !ok {
		p.fail("PREPEXPR", e.Fn.Position(), "such references")
	}

	if v := p.variable(n.Name); v != nil {
		p.fail("PREPNOTFUNC", n.Pos, n.Name)
	}

	if pr := p.procedures[n.Name]; pr != nil {
		// A procedure: its arguments computed, then converted to its
		// parameters' types (20.2.3.18); too many are ignored, as from
		// program text.
		args := make([]argument, len(e.Args))
		for i, a := range e.Args {
			args[i] = argument{v: p.eval(a), given: true, at: a.Position()}
		}

		return p.call(pr, args, n.Pos)
	}

	b, ok := builtins[n.Name]
	if !ok {
		p.undeclared(n.Pos, n.Name)
	}

	if b.later != "" {
		p.fail("NOTIMPL", n.Pos, "the preprocessor built-in function "+n.Name+" ("+b.later+")")
	}

	if len(e.Args) < b.min || len(e.Args) > b.max || (n.Name == "TRIM" && len(e.Args) == 2) {
		p.fail("PREPARGS", n.Pos, n.Name, b.takes, len(e.Args))
	}

	args := make([]value, len(e.Args))
	for i, a := range e.Args {
		args[i] = p.eval(a)
	}

	return p.long(b.fn(p, n.Pos, args), n.Pos)
}

// long checks that a string isn't longer than any expression may compute.
func (p *preprocessor) long(v value, pos source.Pos) value {
	if v.kind != Fixed && len(v.s) > longest {
		p.fail("PREPLONG", pos, len(v.s), longest)
	}

	return v
}

// convert converts a value to a type, reporting a failure at pos.
func (p *preprocessor) convert(v value, k valueKind, pos source.Pos) value {
	c, err := convert(v, k)
	if err != nil {
		p.fail(err.ident, pos, err.args...)
	}

	return c
}

// fixed converts a value to FIXED, reporting a failure at pos.
func (p *preprocessor) fixed(v value, pos source.Pos) int64 {
	return p.convert(v, Fixed, pos).n
}

// prefix is a prefix operation: + and - on FIXED, ^ on BIT.
func (p *preprocessor) prefix(e *ast.Prefix) value {
	v := p.eval(e.Operand)

	switch e.Op {
	case lex.Minus:
		return fixedValue(-p.fixed(v, e.Pos))

	case lex.Not:
		b := p.convert(v, Bit, e.Pos)

		return bitValue(strings.Map(func(r rune) rune { return '0' + '1' - r }, b.s))
	}

	return fixedValue(p.fixed(v, e.Pos))
}

// infix is an infix operation, its operands computed left to right.
func (p *preprocessor) infix(e *ast.Infix) value {
	left, right := p.eval(e.Left), p.eval(e.Right)

	switch e.Op {
	case lex.Plus, lex.Minus, lex.Star, lex.Slash, lex.Power:
		return p.arithmetic(e.Op, p.fixed(left, e.OpPos), p.fixed(right, e.OpPos), e.OpPos)

	case lex.Concat:
		if left.kind == Bit && right.kind == Bit {
			return p.long(bitValue(left.s+right.s), e.OpPos)
		}

		return p.long(charValue(toCharacter(left).s+toCharacter(right).s), e.OpPos)

	case lex.And, lex.Or:
		return p.logical(e.Op, p.convert(left, Bit, e.OpPos).s, p.convert(right, Bit, e.OpPos).s)
	}

	return p.compare(e.Op, left, right, e.OpPos)
}

// arithmetic is FIXED DECIMAL(10,0) arithmetic: the result an integer, a
// quotient truncated toward zero.
func (p *preprocessor) arithmetic(op lex.Kind, a, b int64, pos source.Pos) value {
	x, y := big.NewInt(a), big.NewInt(b)
	r := new(big.Int)

	switch op {
	case lex.Plus:
		r.Add(x, y)
	case lex.Minus:
		r.Sub(x, y)
	case lex.Star:
		r.Mul(x, y)
	case lex.Slash:
		if b == 0 {
			p.fail("ZERODIVIDE", pos)
		}

		r.Quo(x, y)
	case lex.Power:
		r = p.power(x, y, pos)
	}

	f, err := fitFixed(r)
	if err != nil {
		p.fail(err.ident, pos, err.args...)
	}

	return fixedValue(f)
}

// power is x ** y in integers: y must not be negative, nor both 0 (PL/I's
// ERROR condition for 0 ** 0). A result that can't fit is cut short, its
// size being enough for FIXEDOVERFLOW.
func (p *preprocessor) power(x, y *big.Int, pos source.Pos) *big.Int {
	if y.Sign() < 0 || (y.Sign() == 0 && x.Sign() == 0) {
		p.fail("PREPPOWER", pos, x.String(), y.String())
	}

	switch {
	case x.CmpAbs(big.NewInt(1)) <= 0 && y.Sign() > 0:
		// 0, 1, or -1 to a positive power: x itself, or 1 for -1 to an
		// even power. (y may be as large as 9999999999.)
		if x.Sign() < 0 && y.Bit(0) == 0 {
			return big.NewInt(1)
		}

		return x

	case y.Cmp(big.NewInt(64)) > 0:
		// |x| >= 2 to a power past 64: far past ten digits.
		return new(big.Int).Lsh(big.NewInt(1), 64)
	}

	return new(big.Int).Exp(x, y, nil)
}

// logical is & or | on bit strings, the shorter padded with zeros on the
// right.
func (p *preprocessor) logical(op lex.Kind, a, b string) value {
	a, b = padTo(a, b, '0')

	out := make([]byte, len(a))
	for i := range out {
		one := a[i] == '1' && b[i] == '1'
		if op == lex.Or {
			one = a[i] == '1' || b[i] == '1'
		}

		out[i] = '0'
		if one {
			out[i] = '1'
		}
	}

	return bitValue(string(out))
}

// padTo pads the shorter of two strings on the right to the longer's
// length.
func padTo(a, b string, pad byte) (string, string) {
	for len(a) < len(b) {
		a += string(pad)
	}

	for len(b) < len(a) {
		b += string(pad)
	}

	return a, b
}

// compare is a comparison, by 12.4's rules: as numbers if either operand
// is FIXED; as bit strings if both are BIT, the shorter padded with
// zeros; otherwise as character strings, the shorter padded with blanks.
// The result is BIT(1).
func (p *preprocessor) compare(op lex.Kind, left, right value, pos source.Pos) value {
	var order int

	switch {
	case left.kind == Fixed || right.kind == Fixed:
		a, b := p.fixed(left, pos), p.fixed(right, pos)
		order = sign(a - b)

	case left.kind == Bit && right.kind == Bit:
		order = strings.Compare(padTo(left.s, right.s, '0'))

	default:
		order = strings.Compare(padTo(toCharacter(left).s, toCharacter(right).s, ' '))
	}

	var result bool

	switch op {
	case lex.Eq:
		result = order == 0
	case lex.Ne:
		result = order != 0
	case lex.Lt, lex.NotGt:
		result = order < 0 || (op == lex.NotGt && order == 0)
	case lex.Gt, lex.NotLt:
		result = order > 0 || (op == lex.NotLt && order == 0)
	case lex.Le:
		result = order <= 0
	case lex.Ge:
		result = order >= 0
	}

	if result {
		return bitValue("1")
	}

	return bitValue("0")
}

// sign is -1, 0, or 1 as n is negative, zero, or positive.
func sign(n int64) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}

	return 0
}
