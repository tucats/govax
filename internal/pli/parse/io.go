package parse

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// ioOptions parses an I/O statement's options after its keyword (of), up
// to and including the semicolon: GET's and PUT's (17.1.1, 17.1.2), OPEN's
// and CLOSE's (16.1.2, 16.1.3), and the record statements' (18.1). Every
// statement's options have one shape, a keyword with what follows it, so
// one function reads them all; which options a statement takes is sema's
// to judge (A.2).
func (p *parser) ioOptions(of string) []*ast.Option {
	options := []*ast.Option{}

	for !p.accept(lex.Semi) {
		if !p.at(lex.Ident) {
			p.fail("a " + of + " option or a semicolon")
		}

		options = append(options, p.ioOption())
	}

	return options
}

// ioOption parses one option: LIST(items), EDIT(items)(format), an
// ENVIRONMENT or OPTIONS list, or a keyword with parenthesized expressions
// or none (FILE(F), SKIP, KEY(K)). DATA, with a data list or without one,
// is data-directed transmission, govax's one extension from IBM's PL/I
// (PHASE-134): its Items are nil when it has no list.
func (p *parser) ioOption() *ast.Option {
	t := p.next()
	o := &ast.Option{Name: t.Value, Pos: t.Pos}

	switch t.Value {
	case "LIST":
		o.Items = p.dataList("LIST")

	case "EDIT":
		o.Items = p.dataList("EDIT")
		p.expect(lex.LParen, "EDIT's parenthesized format list")
		o.Format = p.formatList()

	case "DATA":
		if p.at(lex.LParen) {
			o.Items = p.dataList("DATA")
		}

	case "ENVIRONMENT", "ENV", "OPTIONS":
		p.expect(lex.LParen, "a parenthesized list after "+t.Value)
		o.Parens = true
		o.Options = p.optionList()

	default:
		if p.accept(lex.LParen) {
			o.Parens = true
			o.Args = p.arguments()
		}
	}

	return o
}

// optionList parses the options in an ENVIRONMENT or OPTIONS list after
// its opening parenthesis, up to and including the closing one: keywords
// separated by commas, each perhaps with parenthesized expressions, as
// OPTIONS(MAIN), ENVIRONMENT(APPEND, FILE_SIZE(100)), OPTIONS(IDENT('V1')).
func (p *parser) optionList() []*ast.Option {
	options := []*ast.Option{}

	if p.accept(lex.RParen) {
		return options
	}

	for {
		t := p.expect(lex.Ident, "an option")
		o := &ast.Option{Name: t.Value, Pos: t.Pos}

		if p.accept(lex.LParen) {
			o.Parens = true
			o.Args = p.arguments()
		}

		options = append(options, o)

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the list of options")

	return options
}

// dataList parses a GET's or PUT's data list in parentheses (of names its
// option): items separated by commas, each an expression or a repetitive
// item, (items DO specification) (17.1.1.1).
func (p *parser) dataList(of string) []ast.Expr {
	p.expect(lex.LParen, "a parenthesized list after "+of)

	items := []ast.Expr{}

	for {
		items = append(items, p.dataItem())

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the list")

	return items
}

// dataItem parses one item of a data list: a repetitive item if a
// parenthesis holds DO at its own level, otherwise an expression.
func (p *parser) dataItem() ast.Expr {
	if p.at(lex.LParen) && p.repetitiveAhead() {
		return p.dataDo()
	}

	return p.expression()
}

// dataDo parses a repetitive item, (A(I), B(I) DO I = 1 TO N): its items,
// each perhaps repetitive itself, then DO, the control variable, and its
// specifications, as a controlled DO's.
func (p *parser) dataDo() *ast.DataDo {
	t := p.next()
	d := &ast.DataDo{Pos: t.Pos}

	for {
		d.Items = append(d.Items, p.dataItem())

		if !p.accept(lex.Comma) {
			break
		}
	}

	if !p.acceptWord("DO") {
		p.fail("a comma or DO in the repetitive item")
	}

	d.Var = p.reference()
	p.expect(lex.Eq, "= after the repetitive item's control variable")

	for {
		d.Specs = append(d.Specs, p.doSpec())

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a closing parenthesis after the repetitive item")

	return d
}

// repetitiveAhead reports whether the parenthesis at the next token holds
// a repetitive data list item: the identifier DO at its own level.
func (p *parser) repetitiveAhead() bool {
	depth := 0

	for n := 0; ; n++ {
		t := p.ahead(n)

		switch t.Kind {
		case lex.LParen:
			depth++
		case lex.RParen:
			depth--
			if depth == 0 {
				return false
			}
		case lex.Semi, lex.EOF:
			return false
		case lex.Ident:
			if depth == 1 && t.Is("DO") {
				return true
			}
		}
	}
}

// formatItems are the format items of Table 17-1 (17.3.1), by keyword.
var formatItems = map[string]bool{
	"A": true, "B": true, "B1": true, "B2": true, "B3": true, "B4": true,
	"COLUMN": true, "E": true, "F": true, "LINE": true, "P": true, "PAGE": true,
	"R": true, "SKIP": true, "TAB": true, "X": true,
	"C": true, // IBM's complex item, a govax extension: C(item[,item])
}

// formatList parses a format list after its opening parenthesis, up to and
// including the closing one: format items separated by commas.
func (p *parser) formatList() []*ast.FormatItem {
	var items []*ast.FormatItem

	for {
		items = append(items, p.formatItem())

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the format list")

	return items
}

// formatItem parses one format item, perhaps after an iteration factor:
// A(5), (3) F(8,2), 3 F(8,2), P'999', (2)(A, X(1)), 2(A, X(1)). A parenthesis at an item's start
// is a factor if a format item or another parenthesis follows its closing
// parenthesis, and otherwise a group of items: (A, X(1)).
func (p *parser) formatItem() *ast.FormatItem {
	item := &ast.FormatItem{Pos: p.peek().Pos}

	// A factor written as an integer, before a format item ("separated by a
	// space": 2 F(5,2)) or a parenthesized list, 2(F(7,2),E(8)) (17.3.2).
	if t := p.peek(); t.Kind == lex.Number {
		if k := p.ahead(1).Kind; k == lex.Ident || k == lex.LParen {
			item.Factor = &ast.Number{Token: p.next()}
		}
	}

	if item.Factor == nil && p.at(lex.LParen) {
		if k := p.ahead(p.matching(0) + 1).Kind; k == lex.Ident || k == lex.LParen {
			p.next()
			item.Factor = p.expression()
			p.expect(lex.RParen, "a closing parenthesis after the iteration factor")
		}
	}

	if p.accept(lex.LParen) {
		item.Group = p.formatList()

		return item
	}

	t := p.peek()
	if t.Kind != lex.Ident || !formatItems[t.Value] {
		p.fail("a format item")
	}

	p.next()
	item.Name = t.Value

	switch {
	case t.Value == "C":
		// IBM's C(real-item[, real-item]): its items, a list of them.
		p.expect(lex.LParen, "C's format items in parentheses")
		item.Parens = true
		item.Group = p.formatList()
	case t.Value == "P":
		s := p.expect(lex.String, "P's picture in apostrophes")
		item.Picture = &ast.String{Token: s}
	case p.accept(lex.LParen):
		item.Parens = true
		item.Args = p.arguments()
	}

	return item
}
