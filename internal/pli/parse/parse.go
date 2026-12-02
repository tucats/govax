package parse

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// Parse turns the program's tokens, ending with the lexer's EOF, into a
// syntax tree, reporting what doesn't parse to messages. It always returns
// a tree, of whatever it could read.
func Parse(tokens []lex.Token, messages *diag.List) *ast.File {
	file := &ast.File{Parenthesized: map[ast.Expr]bool{}}
	p := &parser{tokens: tokens, messages: messages, file: file}

	for !p.at(lex.EOF) {
		stmt, end := p.item()

		if end != nil {
			p.report("STRAYEND", end.Pos)

			continue
		}

		if b, ok := stmt.(*ast.BlockStmt); ok && b.Block.Kind == ast.Procedure {
			file.Procedures = append(file.Procedures, b.Block)

			continue
		}

		file.Outside = append(file.Outside, stmt)
	}

	return file
}

// parser is one parse of a token list.
type parser struct {
	tokens   []lex.Token
	messages *diag.List
	file     *ast.File
	i        int // the next token

	// start is where the statement being parsed starts, so that fail can
	// tell whether it holds a Bad token (fail says nothing more about such
	// a statement: the lexer has reported it).
	start int
}

// bailout is what an error panics with, after reporting itself, so that
// a statement's parse can stop wherever it is: statement recovers it and
// skips to the statement's semicolon (A.6).
type bailout struct{}

// peek is the next token; the list ends with EOF, so there always is one.
func (p *parser) peek() lex.Token {
	return p.tokens[p.i]
}

// ahead is the token n past the next one, or the EOF at the end.
func (p *parser) ahead(n int) lex.Token {
	if p.i+n < len(p.tokens) {
		return p.tokens[p.i+n]
	}

	return p.tokens[len(p.tokens)-1]
}

// at reports whether the next token is of kind k.
func (p *parser) at(k lex.Kind) bool {
	return p.peek().Kind == k
}

// atWord reports whether the next token is the identifier word.
func (p *parser) atWord(word string) bool {
	return p.peek().Is(word)
}

// next takes the next token, never moving past the EOF.
func (p *parser) next() lex.Token {
	t := p.tokens[p.i]
	if t.Kind != lex.EOF {
		p.i++
	}

	return t
}

// accept takes the next token if it is of kind k.
func (p *parser) accept(k lex.Kind) bool {
	if p.at(k) {
		p.next()

		return true
	}

	return false
}

// acceptWord takes the next token if it is the identifier word.
func (p *parser) acceptWord(word string) bool {
	if p.atWord(word) {
		p.next()

		return true
	}

	return false
}

// expect takes the next token, which must be of kind k: what names it for
// the message if it isn't.
func (p *parser) expect(k lex.Kind, what string) lex.Token {
	if !p.at(k) {
		p.fail(what)
	}

	return p.next()
}

// fail reports that what was expected at the next token, and bails out.
func (p *parser) fail(what string) {
	if !p.badInStatement() {
		p.report("EXPECTED", p.peek().Pos, what, describe(p.peek()))
	}

	panic(bailout{})
}

// badInStatement reports whether the statement being parsed has a Bad
// token, from its start to its semicolon.
func (p *parser) badInStatement() bool {
	for n := p.start; n < len(p.tokens); n++ {
		switch p.tokens[n].Kind {
		case lex.Bad:
			return true
		case lex.Semi, lex.EOF:
			if n >= p.i {
				return false
			}
		}
	}

	return false
}

// report reports the message ident at pos.
func (p *parser) report(ident string, pos source.Pos, args ...any) {
	p.messages.Report(ident, pos.Diag(), args...)
}

// describe is a token as a message names it: the end of the program, a
// keyword or name in capitals, or the text as written.
func describe(t lex.Token) string {
	switch t.Kind {
	case lex.EOF:
		return "the end of the program"
	case lex.Ident:
		return t.Value
	}

	return t.Text
}

// group parses statements up to the END that ends the group or block a
// statement opened (what, as DO or PROCEDURE, at pos, with the label
// label), and returns them and the END: nil if the program ended first,
// which is reported at the group's start. An END naming something other
// than the group's label is reported, since VAX-11 PL/I has no multiple
// closure (14.3).
func (p *parser) group(what string, pos source.Pos, label string) ([]ast.Stmt, *ast.End) {
	var body []ast.Stmt

	for {
		if p.at(lex.EOF) {
			p.report("NOEND", pos, what)

			return body, nil
		}

		stmt, end := p.item()

		if end != nil {
			p.checkEnd(end, what, label)

			return body, end
		}

		body = append(body, stmt)
	}
}

// checkEnd reports an END whose name isn't the label of the group it ends.
func (p *parser) checkEnd(end *ast.End, what, label string) {
	switch {
	case end.Name == "" || end.Name == label:
	case label == "":
		p.report("ENDNOLABEL", end.NamePos, end.Name, what)
	default:
		p.report("ENDNAME", end.NamePos, end.Name, what, label)
	}
}

// item parses one statement with its label. It returns the statement, or
// for an END the END. A PROCEDURE or BEGIN statement comes back as a
// BlockStmt holding its whole block.
func (p *parser) item() (ast.Stmt, *ast.End) {
	base := p.labels()

	if p.atWord("END") && !p.assignmentAhead() {
		return nil, p.end(base)
	}

	return p.statement(base), nil
}

// labels parses what may come before a statement's keyword: a label, as
// LOOP:, or a label array element, as PART(2): (14.6.1). A second label is
// reported (7.2.1: "No statement can have more than one label") and
// dropped. A condition prefix, as (SIZE):, is full PL/I's, not VAX-11
// PL/I's: it is reported and passed over.
func (p *parser) labels() ast.StmtBase {
	base := ast.StmtBase{Pos: p.peek().Pos}

	if p.at(lex.LParen) && p.prefixAhead() {
		p.report("LEFTOUT", p.peek().Pos, "a condition prefix")

		for !p.accept(lex.Colon) {
			p.next()
		}

		base.Pos = p.peek().Pos
	}

	for p.at(lex.Ident) {
		subscript := p.ahead(1).Kind == lex.LParen && p.ahead(3).Kind == lex.RParen &&
			p.ahead(4).Kind == lex.Colon
		if p.ahead(1).Kind != lex.Colon && !subscript {
			break
		}

		t := p.next()

		var sub ast.Expr

		if subscript {
			p.next()
			sub = p.primary()
			p.next() // )
		}

		p.next() // :

		if base.Label != "" {
			p.report("MULTILABEL", t.Pos, t.Value)

			continue
		}

		base.Label, base.LabelPos, base.LabelSubscript = t.Value, t.Pos, sub
	}

	return base
}

// prefixAhead reports whether the tokens from the next one are a condition
// prefix list: ( identifiers separated by commas ) followed by a colon.
func (p *parser) prefixAhead() bool {
	n := 1

	for {
		if p.ahead(n).Kind != lex.Ident {
			return false
		}

		switch p.ahead(n + 1).Kind {
		case lex.Comma:
			n += 2
		case lex.RParen:
			return p.ahead(n+2).Kind == lex.Colon
		default:
			return false
		}
	}
}

// assignmentAhead reports whether the statement starting at the next
// token is an assignment: a reference followed, at parenthesis level 0, by
// = or a comma (PHASE-119's Decision 6, A.1), unless it is IF (A) = B
// THEN, an IF statement. A reference here is an
// identifier, perhaps with parenthesized arguments, qualified by periods
// and pointers: A, A(I), S.F(2), P->X.
func (p *parser) assignmentAhead() bool {
	n := p.referenceLength(0)
	if n == 0 {
		return false
	}

	if p.compoundAt(n) {
		return true
	}

	switch p.ahead(n).Kind {
	case lex.Comma:
		return true
	case lex.Eq:
		// IF (A) = B THEN ...: an IF statement whose test starts with a
		// parenthesized operand looks like an assignment to an array named
		// IF until its THEN, which no assignment's expression can hold
		// after an operand (an identifier never follows one). IF(1) = 2;
		// stays an assignment, as does IF(1) = THEN;.
		return p.peek().Value != "IF" || !p.thenAfterOperand(n+1)
	default:
		return false
	}
}

// compoundOps are the operators of IBM's compound assignments, a govax
// extension: += -= *= /= **= ||= &= |=.
var compoundOps = map[lex.Kind]bool{
	lex.Plus: true, lex.Minus: true, lex.Star: true, lex.Slash: true, lex.Power: true,
	lex.Concat: true, lex.And: true, lex.Or: true,
}

// compoundAt reports whether the token n past the next is a compound
// assignment's operator: one of compoundOps with = right after it, no
// space between.
func (p *parser) compoundAt(n int) bool {
	op, eq := p.ahead(n), p.ahead(n+1)

	return compoundOps[op.Kind] && eq.Kind == lex.Eq && op.End == eq.Start
}

// thenAfterOperand reports whether, from the token n past the next to the
// statement's semicolon, the identifier THEN follows the end of an operand
// (a name, a constant, or a closing parenthesis) at parenthesis level 0.
func (p *parser) thenAfterOperand(n int) bool {
	depth := 0

	for ; ; n++ {
		switch t := p.ahead(n); t.Kind {
		case lex.Semi, lex.EOF:
			return false
		case lex.LParen:
			depth++
		case lex.RParen:
			depth--
		case lex.Ident:
			if depth == 0 && t.Value == "THEN" && operandEnd(p.ahead(n-1).Kind) {
				return true
			}
		}
	}
}

// operandEnd reports whether a token of kind k can end an operand.
func operandEnd(k lex.Kind) bool {
	switch k {
	case lex.Ident, lex.Number, lex.Float, lex.BinaryNumber, lex.HexNumber, lex.String, lex.BitString, lex.Bad, lex.RParen:
		return true
	default:
		return false
	}
}

// referenceLength is how many tokens, from the one n past the next, have a
// reference's shape; 0 if they don't start with an identifier.
func (p *parser) referenceLength(n int) int {
	start := n

	for {
		if p.ahead(n).Kind != lex.Ident {
			if n == start {
				return 0
			}

			return n - start - 1 // the period or arrow wasn't followed by a name
		}

		n++

		for p.ahead(n).Kind == lex.LParen {
			n = p.matching(n) + 1
		}

		if k := p.ahead(n).Kind; k != lex.Period && k != lex.Arrow {
			return n - start
		}

		n++
	}
}

// matching is the offset of the ) matching the ( n past the next token, or
// of the EOF or semicolon that comes first.
func (p *parser) matching(n int) int {
	depth := 0

	for ; ; n++ {
		switch p.ahead(n).Kind {
		case lex.LParen:
			depth++
		case lex.RParen:
			depth--
			if depth == 0 {
				return n
			}
		case lex.Semi, lex.EOF:
			return n
		}
	}
}

// end parses an END statement: END [name];.
func (p *parser) end(base ast.StmtBase) *ast.End {
	end := &ast.End{Pos: base.Pos, Label: base.Label}

	saved := p.start
	p.start = p.i

	defer func() { p.start = saved }()

	p.next()

	p.recovering(func() {
		if p.at(lex.Ident) {
			t := p.next()
			end.Name, end.NamePos = t.Value, t.Pos
		}

		p.expect(lex.Semi, "a semicolon after END")
	})

	return end
}

// recovering runs parse, and if it bails out skips to the end of the
// statement it was in (past the next semicolon at parenthesis level 0, or
// to the EOF), reporting whether it bailed out.
func (p *parser) recovering(parse func()) (failed bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(bailout); !ok {
				panic(r)
			}

			p.skipStatement()

			failed = true
		}
	}()

	parse()

	return false
}

// skipStatement skips past the next semicolon at parenthesis level 0, or
// to the EOF.
func (p *parser) skipStatement() {
	depth := 0

	for !p.at(lex.EOF) {
		t := p.next()

		switch t.Kind {
		case lex.LParen:
			depth++
		case lex.RParen:
			if depth > 0 {
				depth--
			}
		case lex.Semi:
			if depth == 0 {
				return
			}
		}
	}
}

// Expression parses one expression from the start of tokens, which must end
// with an EOF token, for the preprocessor (internal/pli/prep), whose
// expressions are "any valid PL/I expression" (the 1983 manual's 20.2.3.1)
// and so the parser's own. It returns the expression and how many tokens it
// took; on a mistake, reported to messages, nil and false.
func Expression(tokens []lex.Token, messages *diag.List) (e ast.Expr, used int, ok bool) {
	p := &parser{tokens: tokens, messages: messages}

	defer func() {
		if r := recover(); r != nil {
			if _, isBailout := r.(bailout); !isBailout {
				panic(r)
			}

			e, used, ok = nil, p.i, false
		}
	}()

	e = p.expression()

	return e, p.i, true
}

// Describe is a token as the parser's messages name it: the end of the
// program, a keyword or name in capitals, or the text as written.
func Describe(t lex.Token) string {
	return describe(t)
}
