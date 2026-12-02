package parse

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// The priorities of the infix operators, Table 12-2's (the 1983 manual's
// 12.3): 1 binds tightest, 7 loosest. Priority 1 is ** and the prefix
// operators, parsed by unary rather than binary; the rest are left
// associative.
const (
	powerLevel  = 1
	loosest     = 7
	noOperation = 0
)

// infixLevel is an infix operator's priority, or noOperation for a token
// that isn't one. = is a comparison here: an assignment's = is taken
// before its expression is parsed.
func infixLevel(k lex.Kind) int {
	switch k {
	case lex.Star, lex.Slash:
		return 2
	case lex.Plus, lex.Minus:
		return 3
	case lex.Concat:
		return 4
	case lex.Gt, lex.Lt, lex.Eq, lex.NotGt, lex.NotLt, lex.Ne, lex.Ge, lex.Le:
		return 5
	case lex.And:
		return 6
	case lex.Or:
		return 7
	}

	return noOperation
}

// expression parses an expression. It stops at the first token that can't
// continue it: in IF A = B THEN, the THEN, since an identifier can't follow
// an operand.
func (p *parser) expression() ast.Expr {
	return p.binary(loosest)
}

// binary parses operations of priority level and tighter: operands of the
// next tighter level joined by this level's operators, left to right.
func (p *parser) binary(level int) ast.Expr {
	if level == powerLevel {
		return p.unary()
	}

	left := p.binary(level - 1)

	for infixLevel(p.peek().Kind) == level {
		op := p.next()
		right := p.binary(level - 1)
		left = &ast.Infix{Op: op.Kind, OpPos: op.Pos, Left: left, Right: right}
	}

	return left
}

// unary parses priority 1: the prefix operators and **, which group from
// right to left (12.3: "A**B**C ... from right to left"). So -A**2 is
// -(A**2), and A**-B is A**(-B).
func (p *parser) unary() ast.Expr {
	switch p.peek().Kind {
	case lex.Plus, lex.Minus, lex.Not:
		op := p.next()

		return &ast.Prefix{Pos: op.Pos, Op: op.Kind, Operand: p.unary()}
	}

	base := p.primary()

	if p.at(lex.Power) {
		op := p.next()

		return &ast.Infix{Op: op.Kind, OpPos: op.Pos, Left: base, Right: p.unary()}
	}

	return base
}

// primary parses an operand: a reference, a constant, or a parenthesized
// expression.
func (p *parser) primary() ast.Expr {
	t := p.peek()

	switch t.Kind {
	case lex.Ident:
		return p.reference()
	case lex.Number, lex.Float, lex.BinaryNumber, lex.HexNumber:
		return &ast.Number{Token: p.next()}
	case lex.String:
		return &ast.String{Token: p.next()}
	case lex.BitString:
		return &ast.BitString{Token: p.next()}
	case lex.Bad:
		return &ast.BadExpr{Token: p.next()}
	case lex.LParen:
		p.next()
		e := p.expression()
		p.expect(lex.RParen, "an operator or a closing parenthesis")

		if p.file != nil {
			p.file.Parenthesized[e] = true
		}

		return e
	}

	p.fail("an expression")

	return nil
}

// reference parses a name with what may follow it: arguments in
// parentheses, as X(I, J), periods naming structure members, as S.F, and
// pointer qualification, as P->X.
func (p *parser) reference() ast.Expr {
	t := p.expect(lex.Ident, "a name")

	var e ast.Expr = &ast.Name{Pos: t.Pos, Name: t.Value}

	for {
		switch {
		case p.accept(lex.LParen):
			e = &ast.Apply{Fn: e, Args: p.arguments()}

		case p.at(lex.Period):
			p.next()

			f := p.expect(lex.Ident, "a member's name after the period")
			e = &ast.Qualified{Base: e, Field: f.Value, FieldPos: f.Pos}

		case p.at(lex.Arrow):
			p.next()

			return &ast.Locate{Pointer: e, Target: p.reference()}

		default:
			return e
		}
	}
}

// arguments parses arguments after their opening parenthesis, up to and
// including the closing one: expressions, or * alone, separated by commas.
// () is no arguments; an argument with nothing written, before a comma or
// after one, is Omitted (B.2.3), which sema allows only where an
// OPTIONS(VARIABLE) entry is called.
func (p *parser) arguments() []ast.Expr {
	args := []ast.Expr{}

	if p.accept(lex.RParen) {
		return args
	}

	for {
		if p.at(lex.Comma) || p.at(lex.RParen) {
			args = append(args, &ast.Omitted{Pos: p.peek().Pos})
		} else if p.at(lex.Star) && (p.ahead(1).Kind == lex.Comma || p.ahead(1).Kind == lex.RParen) {
			args = append(args, &ast.Star{Pos: p.next().Pos})
		} else {
			args = append(args, p.expression())
		}

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the arguments")

	return args
}
