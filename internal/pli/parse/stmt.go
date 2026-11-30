package parse

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
)

// pendingKeywords are the statements of Table 7-2 the compiler recognizes
// and doesn't compile yet, each parsed only as far as its semicolon. Those
// that open groups or hold another statement (BEGIN, SELECT, WHEN,
// OTHERWISE, ON, PROCEDURE) are parsed further, by functions of their own.
var pendingKeywords = map[string]bool{
	"ALLOCATE": true, "CALL": true, "CLOSE": true, "DELETE": true, "ENTRY": true,
	"FORMAT": true, "FREE": true, "GET": true, "GOTO": true, "LEAVE": true,
	"OPEN": true, "READ": true, "REVERT": true, "REWRITE": true, "SIGNAL": true,
	"WRITE": true,
}

// groupKeywords are the statements that open a group ending at an END: a
// statement beginning with one that fails to parse still has its group
// parsed, so that its END isn't taken for an enclosing group's.
var groupKeywords = map[string]bool{"DO": true, "BEGIN": true, "SELECT": true}

// statement parses a statement after its prefixes and label (base), up to
// and including its semicolon (and for a group, its END). A statement
// that doesn't parse is reported and becomes an ast.Bad, the parse going on
// after its semicolon.
func (p *parser) statement(base ast.StmtBase) ast.Stmt {
	keyword := ""
	if p.at(lex.Ident) && !p.assignmentAhead() {
		keyword = p.peek().Value
	}

	saved := p.start
	p.start = p.i

	defer func() { p.start = saved }()

	var stmt ast.Stmt

	if p.recovering(func() { stmt = p.unlabeled(base) }) {
		bad := &ast.Bad{StmtBase: base}
		if groupKeywords[keyword] {
			bad.Body, bad.End = p.group(keyword, base.Pos, base.Label)
		}

		return bad
	}

	return stmt
}

// unlabeled parses a statement by its shape (A.1): a semicolon alone is the
// null statement; a reference followed by = or a comma is an assignment;
// otherwise the first identifier names the statement.
func (p *parser) unlabeled(base ast.StmtBase) ast.Stmt {
	t := p.peek()

	switch {
	case t.Kind == lex.Semi:
		p.next()

		return &ast.Null{StmtBase: base}

	case t.Kind != lex.Ident:
		p.fail("a statement")

	case p.assignmentAhead():
		return p.assignment(base)
	}

	switch t.Value {
	case "DECLARE", "DCL":
		return p.declare(base)
	case "IF":
		return p.ifStatement(base)
	case "DO":
		return p.do(base)
	case "PUT":
		return p.put(base)
	case "RETURN":
		return p.returnStatement(base)
	case "STOP":
		p.next()
		p.expect(lex.Semi, "a semicolon after STOP")

		return &ast.Stop{StmtBase: base}
	case "ELSE":
		p.report("STRAYELSE", t.Pos)
		panic(bailout{})
	case "BEGIN", "SELECT":
		return p.pendingGroup(base)
	case "ON":
		return p.on(base)
	case "WHEN", "OTHERWISE", "OTHER":
		return p.when(base)
	case "GO":
		if p.ahead(1).Is("TO") {
			pending := p.pending(base)
			pending.Keyword = "GOTO"

			return pending
		}
	}

	if pendingKeywords[t.Value] {
		return p.pending(base)
	}

	p.report("UNKNOWNSTMT", t.Pos, t.Value)
	panic(bailout{})
}

// pending parses a statement the compiler doesn't compile yet, as far as
// its semicolon.
func (p *parser) pending(base ast.StmtBase) *ast.Pending {
	t := p.peek()
	p.skipStatement()

	return &ast.Pending{StmtBase: base, Keyword: t.Value, KeywordPos: t.Pos}
}

// pendingGroup parses a BEGIN or SELECT statement and its group: the
// statement as far as its semicolon, then the statements to its END.
func (p *parser) pendingGroup(base ast.StmtBase) *ast.Pending {
	pending := p.pending(base)
	pending.Body, pending.End = p.group(pending.Keyword, base.Pos, base.Label)

	return pending
}

// on parses an ON statement (15.2): ON condition [SNAP] on-unit, the
// on-unit a statement or a begin block, or SYSTEM.
func (p *parser) on(base ast.StmtBase) *ast.Pending {
	t := p.next()
	pending := &ast.Pending{StmtBase: base, Keyword: "ON", KeywordPos: t.Pos}

	for {
		p.expect(lex.Ident, "a condition name")

		if p.accept(lex.LParen) {
			p.rawUntilClose()
		}

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.acceptWord("SNAP")

	if p.atWord("SYSTEM") && p.ahead(1).Kind == lex.Semi {
		p.next()
		p.next()

		return pending
	}

	pending.Body = []ast.Stmt{p.action("ON")}

	return pending
}

// when parses a SELECT group's WHEN (expressions) action or OTHERWISE
// action (14.5).
func (p *parser) when(base ast.StmtBase) *ast.Pending {
	t := p.next()
	pending := &ast.Pending{StmtBase: base, Keyword: t.Value, KeywordPos: t.Pos}

	if t.Value == "OTHER" {
		pending.Keyword = "OTHERWISE"
	}

	if t.Value == "WHEN" {
		p.accept(lex.Ident) // ANY or ALL, in some PL/Is
		p.expect(lex.LParen, "a parenthesized list of expressions after WHEN")
		p.rawUntilClose()
	}

	pending.Body = []ast.Stmt{p.action(pending.Keyword)}

	return pending
}

// action parses an IF's THEN or ELSE action, or an ON unit (of names the
// statement for messages): "any unlabeled statement except a DECLARE,
// FORMAT, PROCEDURE, END, or ENTRY statement", or an unlabeled group
// (14.4). A label is reported and kept; a statement that can't be an action
// is reported and passed over.
func (p *parser) action(of string) ast.Stmt {
	base := p.labels()
	if base.Label != "" {
		p.report("ACTIONLABEL", base.LabelPos, of)
	}

	if t := p.peek(); t.Kind == lex.Ident && !p.assignmentAhead() &&
		t.IsAny("END", "PROCEDURE", "PROC", "DECLARE", "DCL", "FORMAT", "ENTRY") {
		p.report("BADACTION", t.Pos, t.Value, of)
		p.skipStatement()

		return &ast.Bad{StmtBase: base}
	}

	return p.statement(base)
}

// assignment parses target, ... = expression; (12.1).
func (p *parser) assignment(base ast.StmtBase) *ast.Assign {
	a := &ast.Assign{StmtBase: base}

	for {
		a.Targets = append(a.Targets, p.reference())

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.Eq, "= after the assignment's targets")
	a.Value = p.expression()
	p.expect(lex.Semi, "a semicolon after the assignment's expression")

	return a
}

// ifStatement parses IF test THEN action [ELSE action] (14.4). After the
// THEN action, ELSE is the ELSE clause unless an assignment to a variable
// named ELSE starts there (A.1); an ELSE goes with the nearest IF, since
// a THEN action that is itself an IF takes it first.
func (p *parser) ifStatement(base ast.StmtBase) *ast.If {
	p.next()

	s := &ast.If{StmtBase: base}
	s.Test = p.expression()

	if !p.acceptWord("THEN") {
		p.fail("THEN after the IF statement's test")
	}

	s.Then = p.action("an IF statement")

	if p.atWord("ELSE") && !p.assignmentAhead() {
		p.next()
		s.Else = p.action("an ELSE clause")
	}

	return s
}

// do parses a DO statement and its group (14.1): DO;, DO WHILE (test)
// UNTIL (test);, or DO variable = specifications;, then the statements to
// its END. DO WHILE = 1 TO 5; is a controlled DO of a variable named
// WHILE, told apart by the = (A.1).
func (p *parser) do(base ast.StmtBase) *ast.Do {
	p.next()

	s := &ast.Do{StmtBase: base}

	switch {
	case p.at(lex.Semi):
		s.Kind = ast.DoGroup

	case p.controlledAhead():
		s.Kind = ast.DoControlled
		s.Var = p.reference()
		p.next() // =

		for {
			s.Specs = append(s.Specs, p.doSpec())

			if !p.accept(lex.Comma) {
				break
			}
		}

	case p.atWord("WHILE") || p.atWord("UNTIL"):
		s.Kind = ast.DoWhile
		s.While, s.Until = p.whileUntil()

	default:
		p.fail("a semicolon, WHILE, UNTIL, or a control variable after DO")
	}

	p.expect(lex.Semi, "a semicolon at the end of the DO statement")
	s.Body, s.End = p.group("DO", base.Pos, base.Label)

	return s
}

// controlledAhead reports whether a controlled DO's variable and = start
// at the next token.
func (p *parser) controlledAhead() bool {
	n := p.referenceLength(0)

	return n > 0 && p.ahead(n).Kind == lex.Eq
}

// doSpec parses one specification of a controlled DO: start, then TO and
// BY in either order, or REPEAT, then WHILE and UNTIL. A keyword ends the
// expression before it, since an identifier can't follow an operand.
func (p *parser) doSpec() *ast.DoSpec {
	spec := &ast.DoSpec{Pos: p.peek().Pos}
	spec.Start = p.expression()

	for {
		switch {
		case p.atWord("TO") && spec.To == nil && spec.Repeat == nil:
			p.next()
			spec.To = p.expression()

		case p.atWord("BY") && spec.By == nil && spec.Repeat == nil:
			p.next()
			spec.ByBeforeTo = spec.To == nil
			spec.By = p.expression()

		case p.atWord("REPEAT") && spec.To == nil && spec.By == nil && spec.Repeat == nil:
			p.next()
			spec.Repeat = p.expression()

		default:
			spec.While, spec.Until = p.whileUntil()

			return spec
		}
	}
}

// whileUntil parses WHILE (test) and UNTIL (test) clauses, each at most
// once, in either order.
func (p *parser) whileUntil() (while, until ast.Expr) {
	for {
		switch {
		case p.atWord("WHILE") && while == nil:
			p.next()
			while = p.parenthesized("WHILE")
		case p.atWord("UNTIL") && until == nil:
			p.next()
			until = p.parenthesized("UNTIL")
		default:
			return while, until
		}
	}
}

// parenthesized parses ( expression ), after the keyword word.
func (p *parser) parenthesized(word string) ast.Expr {
	p.expect(lex.LParen, "a parenthesized expression after "+word)
	e := p.expression()
	p.expect(lex.RParen, "a closing parenthesis")

	return e
}

// put parses a PUT statement's options, in any order (17.1.2): SKIP[(n)],
// PAGE, LINE(n), FILE(f), STRING(s), OPTIONS(...), and a data list,
// LIST(items), DATA[(items)], or EDIT(items)(format)....
func (p *parser) put(base ast.StmtBase) *ast.Put {
	p.next()

	s := &ast.Put{StmtBase: base}

	for !p.accept(lex.Semi) {
		if !p.at(lex.Ident) {
			p.fail("a PUT option or a semicolon")
		}

		t := p.next()
		o := &ast.PutOption{Name: t.Value, Pos: t.Pos}

		switch t.Value {
		case "SKIP", "LINE":
			if p.at(lex.LParen) {
				o.Arg = p.parenthesized(t.Value)
			}
		case "PAGE":
		case "FILE", "STRING":
			o.Arg = p.parenthesized(t.Value)
		case "LIST", "DATA":
			if t.Value == "LIST" || p.at(lex.LParen) {
				o.Items = p.dataList(t.Value)
			}
		case "EDIT":
			o.Items = p.dataList("EDIT")

			for p.accept(lex.LParen) {
				if o.Raw != "" {
					o.Raw += " "
				}

				o.Raw += "(" + p.rawUntilClose() + ")"
			}
		case "OPTIONS":
			p.expect(lex.LParen, "a parenthesized list after OPTIONS")
			o.Raw = p.rawUntilClose()
		default:
			p.report("EXPECTED", t.Pos, "a PUT option (SKIP, PAGE, LINE, FILE, STRING, LIST, EDIT, DATA, or OPTIONS)", t.Value)
			panic(bailout{})
		}

		s.Options = append(s.Options, o)
	}

	return s
}

// dataList parses a PUT's data list in parentheses: items separated by
// commas, each an expression or a repetitive item, (items DO spec), which
// is kept only as text (Phase 128).
func (p *parser) dataList(of string) []ast.Expr {
	p.expect(lex.LParen, "a parenthesized list after "+of)

	items := []ast.Expr{}

	for {
		if p.at(lex.LParen) && p.repetitiveAhead() {
			t := p.next()
			items = append(items, &ast.DataDo{Pos: t.Pos, Raw: p.rawUntilClose()})
		} else {
			items = append(items, p.expression())
		}

		if !p.accept(lex.Comma) {
			break
		}
	}

	p.expect(lex.RParen, "a comma or a closing parenthesis in the list")

	return items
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

// returnStatement parses RETURN; or RETURN (expression); (13.1.6).
func (p *parser) returnStatement(base ast.StmtBase) *ast.Return {
	p.next()

	s := &ast.Return{StmtBase: base}
	if p.at(lex.LParen) {
		s.Value = p.parenthesized("RETURN")
	}

	p.expect(lex.Semi, "a semicolon after RETURN")

	return s
}

// procedure parses a PROCEDURE statement (13.1.1): the label is the
// procedure's name, then the parameters, OPTIONS, RETURNS, and the other
// options. It returns the Block, whose body the caller parses; if the
// statement doesn't parse, the Block has what was read before the error.
func (p *parser) procedure(base ast.StmtBase) *ast.Block {
	b := &ast.Block{
		Kind: ast.Procedure, Pos: base.Pos,
		Label: base.Label, LabelPos: base.LabelPos, Prefixes: base.Prefixes,
	}

	keyword := p.next()
	if b.Label == "" {
		p.report("NOPROCNAME", keyword.Pos)
	}

	saved := p.start
	p.start = p.i - 1

	defer func() { p.start = saved }()

	p.recovering(func() {
		if p.accept(lex.LParen) {
			b.Params = []*ast.Name{}

			for !p.accept(lex.RParen) {
				t := p.expect(lex.Ident, "a parameter's name")
				b.Params = append(b.Params, &ast.Name{Pos: t.Pos, Name: t.Value})

				if !p.accept(lex.Comma) {
					p.expect(lex.RParen, "a comma or a closing parenthesis")

					break
				}
			}
		}

		for !p.accept(lex.Semi) {
			if !p.at(lex.Ident) {
				p.fail("a PROCEDURE option or a semicolon")
			}

			switch p.peek().Value {
			case "OPTIONS":
				p.next()
				p.expect(lex.LParen, "a parenthesized list after OPTIONS")
				b.Options = p.optionList()
			case "RETURNS":
				p.next()
				p.expect(lex.LParen, "a parenthesized list of attributes after RETURNS")
				b.Returns = p.attributes()
				p.expect(lex.RParen, "a closing parenthesis")
			default:
				b.Others = append(b.Others, p.attribute())
			}
		}
	})

	return b
}

// optionList parses OPTIONS's keywords, after its parenthesis, up to and
// including the closing one: MAIN, and others with parenthesized
// arguments kept as text.
func (p *parser) optionList() []*ast.Attr {
	options := []*ast.Attr{}

	for !p.accept(lex.RParen) {
		t := p.expect(lex.Ident, "an option")
		a := &ast.Attr{Name: t.Value, Pos: t.Pos}

		if p.accept(lex.LParen) {
			a.Parens = true
			a.Raw = p.rawUntilClose()
		}

		options = append(options, a)

		p.accept(lex.Comma)
	}

	return options
}
