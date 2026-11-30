package parse

import (
	"strconv"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// leftOutAttributes are attribute keywords of other PL/Is that VAX-11
// PL/I lacks: a dimension and a precision are written after the name and
// the base or scale (10.1.1, 8.2.5), never with these words. Each is
// reported and dropped.
var leftOutAttributes = map[string]bool{
	"DIMENSION": true, "DIM": true, "PRECISION": true, "PREC": true,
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

	default:
		p.fail("a name to declare")
	}

	// Bounds follow the name or the factored list (11.1: "they must
	// immediately follow the identifier or the parenthetical list").
	if p.accept(lex.LParen) {
		item.Dims = p.bounds()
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
			b.Upper = p.extent()

			if p.accept(lex.Colon) {
				b.Lower, b.Upper = b.Upper, p.extent()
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
	list := []*ast.Attr{}

	for p.at(lex.Ident) {
		if a := p.attribute(); a != nil {
			list = append(list, a)
		}
	}

	switch p.peek().Kind {
	case lex.Comma, lex.Semi, lex.RParen:
	default:
		p.fail("an attribute")
	}

	return list
}

// attribute parses one attribute: its keyword, and what follows it in
// parentheses (INITIAL's items, ENTRY's and RETURNS' descriptors,
// ENVIRONMENT's and OPTIONS' options, or for any other attribute
// expressions, extents perhaps with REFER), or PICTURE's string, or LIKE's
// or DEFINED's reference. DIMENSION and PRECISION, other PL/Is' words, are
// reported and dropped (nil).
func (p *parser) attribute() *ast.Attr {
	t := p.next()
	a := &ast.Attr{Name: t.Value, Pos: t.Pos}

	switch {
	case leftOutAttributes[t.Value]:
		p.report("LEFTOUT", t.Pos, "the "+t.Value+" attribute")

		if p.accept(lex.LParen) {
			p.arguments()
		}

		return nil

	case t.Value == "INITIAL" || t.Value == "INIT":
		p.expect(lex.LParen, "a parenthesized list after "+t.Value)
		a.Parens = true
		a.Initial = p.initialItems()

	case (t.Value == "ENTRY" || t.Value == "RETURNS") && p.at(lex.LParen):
		p.next()
		a.Parens = true
		a.Descriptors = p.descriptors()

	case (t.Value == "ENVIRONMENT" || t.Value == "ENV" || t.Value == "OPTIONS") && p.at(lex.LParen):
		p.next()
		a.Parens = true
		a.Options = p.optionList()

	case (t.Value == "PICTURE" || t.Value == "PIC") && p.at(lex.String):
		a.Then = &ast.String{Token: p.next()}

	case t.Value == "LIKE" && p.at(lex.Ident):
		a.Then = p.reference()

	case (t.Value == "DEFINED" || t.Value == "DEF") && p.at(lex.Ident):
		a.Then = p.reference()

	case p.accept(lex.LParen):
		a.Parens = true
		a.Args = p.extents()
	}

	return a
}

// extents parses an attribute's parenthesized expressions after the
// opening parenthesis, up to and including the closing one, each perhaps
// with REFER: CHARACTER(20 REFER(I)), FIXED BINARY(15,2).
func (p *parser) extents() []ast.Expr {
	args := []ast.Expr{}

	if p.accept(lex.RParen) {
		return args
	}

	for {
		if p.at(lex.Star) && (p.ahead(1).Kind == lex.Comma || p.ahead(1).Kind == lex.RParen) {
			args = append(args, &ast.Star{Pos: p.next().Pos})
		} else {
			args = append(args, p.extent())
		}

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis")

	return args
}

// extent parses an expression that may be followed by REFER (refer-object)
// (10.2.2.2).
func (p *parser) extent() ast.Expr {
	e := p.expression()

	if p.atWord("REFER") && p.ahead(1).Kind == lex.LParen {
		p.next()

		return &ast.Refer{Value: e, Object: p.parenthesized("REFER")}
	}

	return e
}

// descriptors parses an ENTRY attribute's parameter descriptors or a
// RETURNS attribute's returns descriptor after the opening parenthesis, up
// to and including the closing one (13.1.7, 13.1.8.1): each an optional
// level number, optional bounds, and attributes; ENTRY() has none.
func (p *parser) descriptors() []*ast.Descriptor {
	list := []*ast.Descriptor{}

	if p.accept(lex.RParen) {
		return list
	}

	for {
		d := &ast.Descriptor{Pos: p.peek().Pos}

		if p.at(lex.Number) {
			t := p.next()

			level, err := strconv.Atoi(t.Value)
			if err != nil || level < 1 {
				p.report("EXPECTED", t.Pos, "a structure level number", t.Text)
				panic(bailout{})
			}

			d.Level = level
		}

		if p.accept(lex.LParen) {
			d.Dims = p.bounds()
		}

		d.Attrs = p.attributes()
		list = append(list, d)

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the descriptors")

	return list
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
