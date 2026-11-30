package parse

import (
	"strconv"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// expressionAttributes are the attributes whose parentheses hold
// expressions: a precision, a length, a dimension, an address. Any other
// attribute's parentheses are kept as text (ENTRY(FIXED, CHAR), say),
// since sema reports such attributes as not implemented yet without
// reading them.
var expressionAttributes = map[string]bool{
	"FIXED": true, "FLOAT": true, "BINARY": true, "BIN": true,
	"DECIMAL": true, "DEC": true, "PRECISION": true, "PREC": true,
	"CHARACTER": true, "CHAR": true, "BIT": true,
	"DIMENSION": true, "DIM": true, "BASED": true, "DEFINED": true, "DEF": true,
	"POSITION": true, "POS": true,
}

// declare parses a DECLARE (or DCL) statement: declarations separated by
// commas (11.1).
func (p *parser) declare(base ast.StmtBase) *ast.Declare {
	p.next()

	s := &ast.Declare{StmtBase: base}

	for {
		s.Items = append(s.Items, p.declItem())

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.Semi, "a comma or a semicolon after the declaration")

	return s
}

// declItem parses one declaration: an optional structure level, then a
// name with optional bounds or a factored list in parentheses (11.1.3),
// then attributes.
func (p *parser) declItem() *ast.DeclItem {
	item := &ast.DeclItem{Pos: p.peek().Pos}

	if p.at(lex.Number) {
		t := p.next()

		level, err := strconv.Atoi(t.Value)
		if err != nil || level < 1 {
			p.report("EXPECTED", t.Pos, "a structure level number", t.Text)
			panic(bailout{})
		}

		item.Level = level
	}

	switch {
	case p.accept(lex.LParen):
		for {
			item.Factored = append(item.Factored, p.declItem())

			if !p.accept(lex.Comma) {
				break
			}
		}

		p.expect(lex.RParen, "a comma or a closing parenthesis in the factored list")

	case p.at(lex.Ident):
		t := p.next()
		item.Name = &ast.Name{Pos: t.Pos, Name: t.Value}

		if p.accept(lex.LParen) {
			item.Dims = p.bounds()
		}

	default:
		p.fail("a name to declare")
	}

	item.Attrs = p.attributes()

	return item
}

// factorAhead reports whether the parenthesis at the next token is an
// INITIAL item's iteration factor: whether what follows its closing
// parenthesis can begin an item.
func (p *parser) factorAhead() bool {
	n := p.matching(0) + 1

	switch p.ahead(n).Kind {
	case lex.Number, lex.Float, lex.String, lex.BitString, lex.Ident, lex.LParen,
		lex.Plus, lex.Minus, lex.Not, lex.Bad:
		return true
	case lex.Star:
		k := p.ahead(n + 1).Kind

		return k == lex.Comma || k == lex.RParen
	}

	return false
}

// bounds parses an array's bounds after its opening parenthesis, up to
// and including the closing one: each [lower:]upper, or *.
func (p *parser) bounds() []*ast.Bound {
	var list []*ast.Bound

	for {
		b := &ast.Bound{}

		if p.at(lex.Star) && (p.ahead(1).Kind == lex.Comma || p.ahead(1).Kind == lex.RParen) {
			p.next()
			b.Star = true
		} else {
			b.Upper = p.expression()

			if p.accept(lex.Colon) {
				b.Lower, b.Upper = b.Upper, p.expression()
			}
		}

		list = append(list, b)

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the bounds")

	return list
}

// attributes parses the attributes after a declaration's name, until
// something that isn't one: a comma, a semicolon, or a closing
// parenthesis.
func (p *parser) attributes() []*ast.Attr {
	var list []*ast.Attr

	for p.at(lex.Ident) {
		list = append(list, p.attribute())
	}

	switch p.peek().Kind {
	case lex.Comma, lex.Semi, lex.RParen:
	default:
		p.fail("an attribute")
	}

	return list
}

// attribute parses one attribute or option: its keyword, and what follows
// it in parentheses (expressions, INITIAL's items, or text kept to show),
// or PICTURE's string, or LIKE's or DEFINED's reference.
func (p *parser) attribute() *ast.Attr {
	t := p.next()
	a := &ast.Attr{Name: t.Value, Pos: t.Pos}

	switch {
	case t.Value == "INITIAL" || t.Value == "INIT":
		p.expect(lex.LParen, "a parenthesized list after "+t.Value)
		a.Parens = true
		a.Initial = p.initialItems()

	case (t.Value == "PICTURE" || t.Value == "PIC") && p.at(lex.String):
		a.Then = &ast.String{Token: p.next()}

	case t.Value == "LIKE" && p.at(lex.Ident):
		a.Then = p.reference()

	case p.at(lex.LParen) && expressionAttributes[t.Value]:
		p.next()
		a.Parens = true
		a.Args = p.arguments()

	case (t.Value == "DEFINED" || t.Value == "DEF") && p.at(lex.Ident):
		a.Then = p.reference()

	case p.accept(lex.LParen):
		a.Parens = true
		a.Raw = p.rawUntilClose()
	}

	return a
}

// initialItems parses INITIAL's items after its opening parenthesis, up to
// and including the closing one (11.1.5).
func (p *parser) initialItems() []*ast.InitItem {
	items := []*ast.InitItem{}

	for {
		items = append(items, p.initialItem())

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the INITIAL list")

	return items
}

// initialItem parses one item of an INITIAL list: *, a value, or either
// after an iteration factor (11.1.5). A parenthesized expression at an
// item's start is a factor if what follows it can begin an item (a
// constant, a name, a parenthesis, a sign, or * alone); otherwise it is
// part of the value. So in INITIAL((3) 0) and INITIAL((2)-1) the (3) and
// (2) are factors, and INITIAL((1+2)) and INITIAL((2+3)*4) are single
// values. The manual gives no rule for the case; this one is govax's
// (unconfirmed).
func (p *parser) initialItem() *ast.InitItem {
	item := &ast.InitItem{Pos: p.peek().Pos}

	if p.at(lex.LParen) && p.factorAhead() {
		{
			p.next()
			item.Factor = p.expression()
			p.expect(lex.RParen, "a closing parenthesis after the iteration factor")
		}
	}

	if p.at(lex.Star) && (p.ahead(1).Kind == lex.Comma || p.ahead(1).Kind == lex.RParen) {
		p.next()
		item.Star = true

		return item
	}

	if item.Factor != nil && p.at(lex.LParen) {
		// A factor before another factored item: (2)(3)0.
		item.Inner = p.initialItem()

		return item
	}

	item.Value = p.expression()

	return item
}
