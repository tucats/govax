package parse

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
)

// groupKeywords are the statements that open a group ending at an END: a
// statement beginning with one that fails to parse still has its group
// parsed, so that its END isn't taken for an enclosing group's.
var groupKeywords = map[string]bool{"DO": true, "BEGIN": true, "SELECT": true}

// statement parses a statement after its label (base), up to and
// including its semicolon (and for a group or block, its END). A statement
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
// otherwise the first identifier names the statement (Table 7-2).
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
		p.next()

		return &ast.Put{StmtBase: base, Options: p.ioOptions("PUT")}
	case "GET":
		p.next()

		return &ast.Get{StmtBase: base, Options: p.ioOptions("GET")}
	case "OPEN":
		p.next()

		return &ast.Open{StmtBase: base, Options: p.ioOptions("OPEN")}
	case "CLOSE":
		p.next()

		return &ast.Close{StmtBase: base, Options: p.ioOptions("CLOSE")}
	case "READ", "WRITE", "REWRITE", "DELETE":
		p.next()

		return &ast.RecordIO{StmtBase: base, Keyword: t.Value, KeywordPos: t.Pos, Options: p.ioOptions(t.Value)}
	case "RETURN":
		return p.returnStatement(base)
	case "STOP":
		p.next()
		p.expect(lex.Semi, "a semicolon after STOP")

		return &ast.Stop{StmtBase: base}
	case "ELSE":
		p.report("STRAYELSE", t.Pos)
		panic(bailout{})
	case "PROCEDURE", "PROC":
		b := p.procedure(base)
		b.Body, b.End = p.group("PROCEDURE", b.Pos, b.Label)

		return &ast.BlockStmt{StmtBase: base, Block: b}
	case "BEGIN":
		return p.begin(base)
	case "SELECT":
		return p.selectGroup(base)
	case "WHEN", "OTHERWISE", "OTHER":
		p.report("STRAYWHEN", t.Pos, t.Value)
		panic(bailout{})
	case "ENTRY":
		return p.entry(base)
	case "CALL":
		p.next()
		s := &ast.Call{StmtBase: base, Target: p.reference()}
		p.expect(lex.Semi, "a semicolon after the CALL statement's entry")

		return s
	case "GOTO":
		return p.gotoStatement(base)
	case "GO":
		if p.ahead(1).Is("TO") {
			p.next()

			return p.gotoStatement(base)
		}
	case "LEAVE", "ITERATE":
		p.next()

		s := &ast.Leave{StmtBase: base, Iterate: t.Value == "ITERATE"}
		if p.at(lex.Ident) {
			s.Target = p.reference()
		}

		p.expect(lex.Semi, "a semicolon after "+t.Value)

		return s
	case "ALLOCATE", "ALLOC":
		p.next()

		s := &ast.Allocate{StmtBase: base, Target: p.reference()}
		if p.acceptWord("SET") {
			s.Set = p.parenthesized("SET")
		}

		// IBM's list of items, a govax extension.
		for p.accept(lex.Comma) {
			item := &ast.Allocate{Target: p.reference()}
			if p.acceptWord("SET") {
				item.Set = p.parenthesized("SET")
			}

			s.Also = append(s.Also, item)
		}

		p.expect(lex.Semi, "SET, a comma, or a semicolon after the ALLOCATE statement's variable")

		return s
	case "FREE":
		p.next()

		s := &ast.Free{StmtBase: base, Target: p.reference()}

		// IBM's list of items, a govax extension.
		for p.accept(lex.Comma) {
			s.Also = append(s.Also, p.reference())
		}

		p.expect(lex.Semi, "a comma or a semicolon after the FREE statement's variable")

		return s
	case "ON":
		return p.on(base)
	case "REVERT":
		p.next()

		s := &ast.Revert{StmtBase: base, Condition: p.condition()}
		p.expect(lex.Semi, "a semicolon after the REVERT statement's condition")

		return s
	case "SIGNAL":
		p.next()

		s := &ast.Signal{StmtBase: base, Condition: p.condition()}
		p.expect(lex.Semi, "a semicolon after the SIGNAL statement's condition")

		return s
	case "FORMAT":
		p.next()
		p.expect(lex.LParen, "a parenthesized format list after FORMAT")

		s := &ast.Format{StmtBase: base, Items: p.formatList()}
		p.expect(lex.Semi, "a semicolon after the FORMAT statement's list")

		return s
	}

	p.report("UNKNOWNSTMT", t.Pos, t.Value)
	panic(bailout{})
}

// gotoStatement parses the rest of GOTO label-reference; or GO TO ...;
// (14.6), the GOTO or GO being the next token.
func (p *parser) gotoStatement(base ast.StmtBase) *ast.Goto {
	p.next()

	s := &ast.Goto{StmtBase: base, Target: p.reference()}
	p.expect(lex.Semi, "a semicolon after the GOTO statement's label")

	return s
}

// begin parses BEGIN; and the begin block's statements up to its END
// (14.2), returning the block where it stands.
func (p *parser) begin(base ast.StmtBase) *ast.BlockStmt {
	p.next()
	p.expect(lex.Semi, "a semicolon after BEGIN")

	b := &ast.Block{Kind: ast.Begin, Pos: base.Pos, Label: base.Label, LabelPos: base.LabelPos}
	b.Body, b.End = p.group("BEGIN", base.Pos, base.Label)

	return &ast.BlockStmt{StmtBase: base, Block: b}
}

// selectGroup parses a SELECT statement and its group (14.5): SELECT;, then
// WHEN (tests) action clauses, then perhaps OTHERWISE action, then END.
// SELECT (expression);, and OTHER for OTHERWISE, are IBM's, a govax
// extension. A statement in the group that is no WHEN or OTHERWISE
// clause, or a clause out of order, is reported.
func (p *parser) selectGroup(base ast.StmtBase) *ast.Select {
	p.next()

	s := &ast.Select{StmtBase: base}

	if p.at(lex.LParen) {
		s.Subject = p.parenthesized("SELECT")
	}

	p.expect(lex.Semi, "a semicolon after SELECT")

	for {
		if p.at(lex.EOF) {
			p.report("NOEND", base.Pos, "SELECT")

			return s
		}

		clause := p.labels()

		switch {
		case p.atWord("END") && !p.assignmentAhead():
			s.End = p.end(clause)
			p.checkEnd(s.End, "SELECT", base.Label)

			return s

		case (p.atWord("WHEN") || p.atWord("OTHERWISE") || p.atWord("OTHER")) && !p.assignmentAhead():
			if clause.Label != "" {
				p.report("WHENLABEL", clause.LabelPos)
			}

			p.whenClause(s)

		default:
			p.report("SELECTITEM", p.peek().Pos)
			p.statement(clause)
		}
	}
}

// whenClause parses one WHEN or OTHERWISE clause of a SELECT group into s.
func (p *parser) whenClause(s *ast.Select) {
	saved := p.start
	p.start = p.i

	defer func() { p.start = saved }()

	t := p.next()
	w := &ast.When{Pos: t.Pos}

	if s.Otherwise != nil {
		p.report("SELECTORDER", t.Pos, t.Value)
	}

	if t.Value == "WHEN" {
		if p.recovering(func() {
			p.expect(lex.LParen, "a parenthesized list of tests after WHEN")
			w.Tests = p.arguments()
		}) {
			return
		}

		w.Action = p.action("a WHEN clause")

		if s.Otherwise == nil {
			s.Whens = append(s.Whens, w)
		}

		return
	}

	w.Action = p.action("an OTHERWISE clause")

	if s.Otherwise == nil {
		s.Otherwise = w
	}
}

// on parses an ON statement (15.1): ON condition on-unit, the on-unit a
// statement or a begin block. ON's SNAP option and SYSTEM in place of an
// on-unit are another PL/I's: each is reported and passed over.
func (p *parser) on(base ast.StmtBase) *ast.On {
	p.next()

	s := &ast.On{StmtBase: base, Condition: p.condition()}

	if p.atWord("SNAP") {
		p.report("LEFTOUT", p.peek().Pos, "the SNAP option")
		p.next()
	}

	if p.atWord("SYSTEM") && p.ahead(1).Kind == lex.Semi {
		p.report("LEFTOUT", p.peek().Pos, "SYSTEM as an on-unit")
		p.next()
		p.next()

		return s
	}

	s.Unit = p.action("an ON statement")

	return s
}

// condition parses a condition name as ON, REVERT, and SIGNAL take it,
// with its parenthesized file or value: ENDFILE(F), VAXCONDITION(SS$_X).
func (p *parser) condition() *ast.Condition {
	t := p.expect(lex.Ident, "a condition name")
	c := &ast.Condition{Name: t.Value, Pos: t.Pos}

	if p.at(lex.LParen) {
		c.Arg = p.parenthesized(t.Value)
	}

	return c
}

// action parses an IF's THEN or ELSE action, an ON unit, or a SELECT
// group's WHEN or OTHERWISE action (of names it for messages): "any
// unlabeled statement except a DECLARE, FORMAT, PROCEDURE, END, or ENTRY
// statement", or an unlabeled group or begin block (14.4). A label is
// reported and kept; a statement that can't be an action is reported and
// passed over. An ON unit's narrower rule (15.1) is sema's.
func (p *parser) action(of string) ast.Stmt {
	base := p.labels()
	if base.Label != "" {
		p.report("ACTIONLABEL", base.LabelPos, of)
	}

	if t := p.peek(); t.Kind == lex.Ident && !p.assignmentAhead() &&
		t.IsAny("END", "PROCEDURE", "PROC", "DECLARE", "DCL", "FORMAT", "ENTRY") {
		p.report("BADACTION", t.Pos, diag.Article(t.Value), of)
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

	// A compound assignment's operator, written against its = (IBM's).
	if p.compoundAt(0) {
		op := p.next()
		a.Op, a.OpPos = op.Kind, op.Pos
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

	case (p.atWord("LOOP") || p.atWord("FOREVER")) && p.ahead(1).Kind == lex.Semi:
		// IBM's DO LOOP and DO FOREVER, a govax extension: a loop with
		// no test, left only by LEAVE, GOTO, or RETURN.
		p.next()

		s.Kind = ast.DoWhile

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
		case p.atWord("TO") && spec.To == nil && spec.Repeat == nil && spec.Thru == nil:
			p.next()
			spec.To = p.expression()

		case (p.atWord("UPTHRU") || p.atWord("DOWNTHRU")) && spec.To == nil && spec.By == nil &&
			spec.Repeat == nil && spec.Thru == nil:
			// IBM's, a govax extension: the limit tested after each pass.
			spec.Down = p.next().Value == "DOWNTHRU"
			spec.Thru = p.expression()

		case p.atWord("BY") && spec.By == nil && spec.Repeat == nil && spec.Thru == nil:
			p.next()
			spec.ByBeforeTo = spec.To == nil
			spec.By = p.expression()

		case p.atWord("REPEAT") && spec.To == nil && spec.By == nil && spec.Repeat == nil && spec.Thru == nil:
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

// procedure parses a PROCEDURE statement (13.1.2): the label is the
// procedure's name, then the parameters, OPTIONS, RETURNS, and the other
// words. It returns the Block, whose body the caller parses; if the
// statement doesn't parse, the Block has what was read before the error.
func (p *parser) procedure(base ast.StmtBase) *ast.Block {
	b := &ast.Block{Kind: ast.Procedure, Pos: base.Pos, Label: base.Label, LabelPos: base.LabelPos}

	keyword := p.next()
	if b.Label == "" {
		p.report("NOPROCNAME", keyword.Pos)
	}

	saved := p.start
	p.start = p.i - 1

	defer func() { p.start = saved }()

	p.recovering(func() {
		b.Params = p.parameters()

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
				b.Returns = p.returns()
			default:
				b.Others = append(b.Others, p.attribute())
			}
		}
	})

	return b
}

// entry parses an ENTRY statement (13.1.3): label: ENTRY [(parameters)]
// [RETURNS(descriptor)];.
func (p *parser) entry(base ast.StmtBase) *ast.Entry {
	t := p.next()
	s := &ast.Entry{StmtBase: base, KeywordPos: t.Pos}
	s.Params = p.parameters()

	for !p.accept(lex.Semi) {
		if !p.at(lex.Ident) {
			p.fail("RETURNS or a semicolon")
		}

		if p.atWord("RETURNS") {
			s.Returns = p.returns()
		} else {
			s.Others = append(s.Others, p.attribute())
		}
	}

	return s
}

// parameters parses a PROCEDURE's or ENTRY's parenthesized parameter
// names, if there are any: nil without parentheses, empty for ().
func (p *parser) parameters() []*ast.Name {
	if !p.accept(lex.LParen) {
		return nil
	}

	params := []*ast.Name{}

	for !p.accept(lex.RParen) {
		t := p.expect(lex.Ident, "a parameter's name")
		params = append(params, &ast.Name{Pos: t.Pos, Name: t.Value})

		if !p.accept(lex.Comma) {
			p.expect(lex.RParen, "a comma or a closing parenthesis")

			break
		}
	}

	return params
}

// returns parses RETURNS (descriptor) after a PROCEDURE or ENTRY statement's
// parameters, returning the descriptor's attributes (13.1.7).
func (p *parser) returns() []*ast.Attr {
	p.next()
	p.expect(lex.LParen, "a parenthesized list of attributes after RETURNS")

	attrs := p.attributes()
	p.expect(lex.RParen, "a closing parenthesis")

	return attrs
}
