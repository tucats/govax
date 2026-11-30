package prep

import (
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/source"
)

// This file is preprocessor procedures (the 1983 manual's 20.2.2,
// 20.2.3.18, and 20.2.3.20; PHASE-122's A.7): their definition, their
// bodies, and running them. A procedure is a function run at compile time:
//
//	%label: PROCEDURE [(parameter, ...)] [STATEMENT] RETURNS(type);
//	   statements, none needing its %
//	[%]END;
//
// Reading a definition stores its body's tokens and runs nothing; a call,
// from a preprocessor expression or from program text (invoke.go), runs
// them with the preprocessor's own machinery, reading from the body
// rather than the files, until a RETURN gives the value. A procedure knows
// only its parameters and its own variables (20.2.3.18, read as written:
// PHASE-122's review, question 4), and calls may nest, recursively, up to
// maxCalls deep.

// The limits on running procedures, govax's (PHASE-122's review, question
// 11), so that a recursion without end is a message rather than a compiler
// that never finishes.
const (
	// maxCalls is how many calls may be in progress at once.
	maxCalls = 200

	// maxSteps is how many statements one compilation's procedures may
	// run.
	maxSteps = 1_000_000
)

// procedure is a preprocessor procedure.
type procedure struct {
	// name is its label, in capitals, and at where the label stands.
	name string
	at   source.Pos

	// params are its parameters' names, each with the type its body
	// declares it, or CHARACTER if the body doesn't (the review's question
	// 9), and where the header names it.
	params []string
	kinds  []valueKind
	places []source.Pos

	// statement is set by the STATEMENT option: a call from program text
	// may give keyword arguments, and ends at a semicolon (invoke.go).
	statement bool

	// returns is RETURNS's type, which the value is converted to.
	returns valueKind

	// body is its statements' tokens, without its END, ending with an EOF
	// token at the END.
	body []lex.Token

	// active and rescan are as a variable's (replace.go): a procedure is
	// active, with RESCAN, once defined (the review's question 5).
	active, rescan bool
}

// end is where the procedure's END stands.
func (pr *procedure) end() source.Pos {
	return pr.body[len(pr.body)-1].Pos
}

// param is the index of a parameter's name, or -1.
func (pr *procedure) param(name string) int {
	for i, n := range pr.params {
		if n == name {
			return i
		}
	}

	return -1
}

// refusedInProcedure are the statements a procedure's body can't hold
// (PHASE-122's A.3), each reported when the procedure is defined and
// passed over when it runs. A nested PROCEDURE is PREPNEST.
var refusedInProcedure = setOf(
	"INCLUDE", "REPLACE", "DICTIONARY", "PAGE", "TITLE", "SBTTL",
	"LIST_ALL", "NOLIST_ALL", "LIST_DICTIONARY", "NOLIST_DICTIONARY",
	"LIST_INCLUDE", "NOLIST_INCLUDE", "LIST_MACHINE", "NOLIST_MACHINE",
	"LIST_SOURCE", "NOLIST_SOURCE",
)

// procedureStatement reads the definition whose label is label (a name
// token, or nil for none) and whose PROCEDURE (or PROC) keyword is proc,
// already read: its header, then its body through its END. Outside a
// procedure it defines the procedure, if the definition is right; inside
// one (a nested definition, reported when the outer one was defined) it
// only passes over it.
func (p *preprocessor) procedureStatement(label *lex.Token, proc lex.Token) {
	header := p.statementRest()
	defining := p.proc == nil

	var pr *procedure

	if defining {
		guarded(func() {
			if label == nil {
				p.fail("PREPPROCNAME", proc.Pos)
			}

			pr = p.procedureHeader(*label, proc, header)
		})
	}

	name, at := "a procedure", proc.Pos
	if label != nil {
		name, at = label.Value, label.Pos
	}

	statements, end, closed := p.procedureBody(name, at, defining)
	if pr == nil || !closed {
		return
	}

	for _, stmt := range statements {
		pr.body = append(pr.body, stmt...)
	}

	pr.body = append(pr.body, lex.Token{Kind: lex.EOF, Pos: end.Pos, Source: end.Source, Start: end.Start, End: end.Start})
	p.parameterTypes(pr, statements)
	p.procedures[pr.name] = pr
}

// procedureHeader reads the rest of a %PROCEDURE statement, after its
// keyword:
//
//	[(parameter, ...)] [STATEMENT] RETURNS(CHARACTER | FIXED | BIT);
//
// STATEMENT and RETURNS may come in either order (govax's). A mistake
// reports and stops the statement, defining nothing.
func (p *preprocessor) procedureHeader(label, proc lex.Token, header []lex.Token) *procedure {
	name := label.Value

	switch {
	case p.procedures[name] != nil:
		p.fail("PREPDUP", label.Pos, name, "procedure", p.procedures[name].at.Line.Number)
	case p.globals.vars[name] != nil:
		p.fail("PREPDUP", label.Pos, name, "variable", p.globals.vars[name].at.Line.Number)
	case p.replace[name].tokens != nil:
		p.fail("PREPREPLACE", label.Pos, name)
	}

	pr := &procedure{name: name, at: label.Pos, active: true, rescan: true}
	d := &declaration{p: p, tokens: header}

	if d.peek().Kind == lex.LParen {
		d.next()

		for {
			t := d.peek()
			if t.Kind != lex.Ident {
				d.expected("a parameter's name")
			}

			d.next()

			if k := pr.param(t.Value); k >= 0 {
				p.fail("PREPDUP", t.Pos, t.Value, "parameter", pr.places[k].Line.Number)
			}

			pr.params = append(pr.params, t.Value)
			pr.kinds = append(pr.kinds, Character)
			pr.places = append(pr.places, t.Pos)

			if d.peek().Kind != lex.Comma {
				break
			}

			d.next()
		}

		if d.peek().Kind != lex.RParen {
			d.expected("a comma or a closing parenthesis")
		}

		d.next()
	}

	returns := false

	for {
		t := d.peek()

		switch {
		case t.Is("STATEMENT") && !pr.statement:
			d.next()

			pr.statement = true

		case t.Is("RETURNS") && !returns:
			d.next()

			pr.returns = d.returnsType(name)
			returns = true

		case t.Kind == lex.Semi && returns:
			return pr

		case t.Kind == lex.Semi:
			p.fail("PREPRETURNS", proc.Pos, name)

		default:
			d.expected("STATEMENT, RETURNS, or the statement's semicolon")
		}
	}
}

// returnsType reads RETURNS's parenthesized type.
func (d *declaration) returnsType(name string) valueKind {
	if d.peek().Kind != lex.LParen {
		d.p.fail("PREPRETURNS", d.peek().Pos, name)
	}

	d.next()

	var kind valueKind

	switch t := d.next(); {
	case t.Is("FIXED"):
		kind = Fixed
	case t.IsAny("CHARACTER", "CHAR"):
		kind = Character
	case t.Is("BIT"):
		kind = Bit
	default:
		d.p.fail("PREPRETURNS", t.Pos, name)
	}

	if d.peek().Kind != lex.RParen {
		d.expected("a closing parenthesis")
	}

	d.next()

	return kind
}

// procedureBody reads a procedure's body, after its header, a statement at
// a time, through the END that matches it (one that ends no DO group or
// procedure inside it). It returns the statements, the END's first token,
// and whether the END was found: a body the text ends in is PREPOPEN. With
// checks set it reports the statements a body can't hold (PREPINPROC,
// PREPNEST). Nothing in the body is obeyed, its %INCLUDEs not read.
func (p *preprocessor) procedureBody(name string, at source.Pos, checks bool) ([][]lex.Token, lex.Token, bool) {
	var statements [][]lex.Token

	// Its lines are marked a procedure's (listing.go).
	in := p.in
	in.defining++

	defer func() { in.defining-- }()

	depth := 0

	for {
		t := p.in.next()
		if t.Kind == lex.EOF {
			p.in.unread(t)
			p.messages.Report("PREPOPEN", at.Diag(), "preprocessor procedure")

			return statements, t, false
		}

		stmt := append([]lex.Token{t}, p.statementRest()...)
		k := statementHead(stmt)

		switch head := wordAt(stmt, k); {
		case head.Is("END"):
			if depth == 0 {
				return statements, stmt[0], true
			}

			depth--

		case head.Is("DO"):
			depth++

		case head.IsAny("PROCEDURE", "PROC"):
			depth++

			if checks {
				inner := "a procedure"
				if k >= 2 && stmt[k-1].Kind == lex.Colon {
					inner = stmt[k-2].Value
				}

				p.messages.Report("PREPNEST", head.Pos.Diag(), inner, name)
			}

		case checks && head.Kind == lex.Ident && refusedInProcedure[head.Value]:
			p.messages.Report("PREPINPROC", head.Pos.Diag(), "%"+head.Value)
		}

		statements = append(statements, stmt)
	}
}

// wordAt is a statement's word at index k: an identifier there that isn't
// an assignment's target, or an EOF token.
func wordAt(stmt []lex.Token, k int) lex.Token {
	if k < len(stmt) && stmt[k].Kind == lex.Ident && (k+1 >= len(stmt) || stmt[k+1].Kind != lex.Eq) {
		return stmt[k]
	}

	return lex.Token{Kind: lex.EOF}
}

// statementHead is the index of the word that says what a statement of a
// procedure's body does: past its %, its labels, an IF's test and THEN,
// and an ELSE, so that IF X THEN DO; is found to open a group.
func statementHead(stmt []lex.Token) int {
	k := 0

	for k < len(stmt) {
		t := stmt[k]
		assigned := k+1 < len(stmt) && stmt[k+1].Kind == lex.Eq

		switch {
		case t.Kind == lex.Percent:
			k++

		case t.Kind == lex.Ident && k+1 < len(stmt) && stmt[k+1].Kind == lex.Colon:
			k += 2

		case t.Is("ELSE") && !assigned:
			k++

		case t.Is("IF") && !assigned:
			j := k + 1
			for j < len(stmt) && !stmt[j].Is("THEN") {
				j++
			}

			if j == len(stmt) {
				return k
			}

			k = j + 1

		default:
			return k
		}
	}

	return k
}

// parameterTypes gives each parameter the type the body's first
// declaration of it gives, so that an argument can be converted to it
// before the body runs. The declarations are read here only for that:
// their mistakes are reported when they run.
func (p *preprocessor) parameterTypes(pr *procedure, statements [][]lex.Token) {
	saved := p.messages
	p.messages = &diag.List{}

	defer func() { p.messages = saved }()

	found := make([]bool, len(pr.params))

	for _, stmt := range statements {
		k := statementHead(stmt)
		if !wordAt(stmt, k).IsAny("DECLARE", "DCL") {
			continue
		}

		guarded(func() {
			d := &declaration{p: p, tokens: stmt[k+1:]}

			for _, n := range d.list() {
				if i := pr.param(n.token.Value); i >= 0 && !found[i] {
					pr.kinds[i], found[i] = n.kind, true
				}
			}
		})
	}
}

// argument is one argument of a call: its value, whether it was given at
// all, and where, for a conversion's message.
type argument struct {
	v     value
	given bool
	at    source.Pos
}

// returned is what a RETURN statement panics with, carrying its value out
// of the statements it stands in to the call (runBody).
type returned struct {
	v  value
	at source.Pos
}

// returnStatement obeys the RETURN statement whose keyword is keyword
// (20.2.3.20): [%]RETURN (expression);. Outside a procedure it is
// PREPRETURN. Its expression isn't guarded: a mistake in it ends the call,
// and the statement that made the call fails too.
func (p *preprocessor) returnStatement(keyword lex.Token) {
	tokens := p.statementRest()

	if p.proc == nil {
		p.messages.Report("PREPRETURN", keyword.Pos.Diag())

		return
	}

	if len(tokens) == 0 || tokens[0].Kind != lex.LParen {
		at := endToken(append([]lex.Token{keyword}, tokens...))
		if len(tokens) > 0 {
			at = tokens[0]
		}

		p.fail("EXPECTED", at.Pos, "a parenthesized value to return", parse.Describe(at))
	}

	e, rest := p.expression(tokens)
	p.endOfStatement(rest, tokens)

	panic(returned{v: p.eval(e), at: e.Position()})
}

// call runs a procedure with its arguments, called at use, and returns its
// value. Each parameter is given its argument converted to the parameter's
// type, or, with none, its type's initial value. A failure (a message
// already given) panics with failed, as a failing expression does.
func (p *preprocessor) call(pr *procedure, args []argument, use source.Pos) value {
	if p.runaway {
		panic(failed{})
	}

	if p.calls >= maxCalls {
		p.messages.Report("PREPDEPTH", use.Diag(), "calling "+pr.name, maxCalls, "calls")
		p.runaway = true

		panic(failed{})
	}

	local := newScope()

	for i, name := range pr.params {
		v := initial(pr.kinds[i])

		if i < len(args) && args[i].given {
			v = p.fitted(p.convert(args[i].v, pr.kinds[i], args[i].at), args[i].at,
				"the argument given "+pr.name+"'s parameter "+name)
		}

		local.vars[name] = &variable{
			name: name, kind: pr.kinds[i], value: v, at: pr.places[i],
			active: true, rescan: true, param: true,
		}
	}

	if p.calls == 0 {
		p.outermost = pr
	}

	in, scope, groups, labels, proc := p.in, p.scope, p.groups, p.labels, p.proc
	p.in, p.scope, p.groups, p.labels, p.proc = tokenInput(pr.body), local, nil, map[string]source.Pos{}, pr
	p.calls++

	defer func() {
		p.in, p.scope, p.groups, p.labels, p.proc = in, scope, groups, labels, proc
		p.calls--

		if p.calls == 0 && !p.exhausted {
			p.runaway = false
		}
	}()

	r, ok := p.runBody()
	if !ok {
		v := initial(pr.returns)
		p.messages.Report("PREPNORETURN", pr.end().Diag(), pr.name, v.String())

		return v
	}

	return p.fitted(p.convert(r.v, pr.returns, r.at), r.at, "the value "+pr.name+" returns")
}

// fitted cuts a value to its type's length, warning that what is cut
// (PREPTRUNC).
func (p *preprocessor) fitted(v value, at source.Pos, what string) value {
	fit, shortened := cut(v)
	if shortened {
		units, length := "characters", charLength
		if v.kind == Bit {
			units, length = "bits", bitLength
		}

		p.messages.Report("PREPTRUNC", at.Diag(), what, length, units)
	}

	return fit
}

// runBody runs the statements of the procedure being called, from its
// body's input, until a RETURN statement (ok) or the body's end. Each
// statement may begin with a % or not.
func (p *preprocessor) runBody() (r returned, ok bool) {
	defer func() {
		if x := recover(); x != nil {
			rv, is := x.(returned)
			if !is {
				panic(x)
			}

			r, ok = rv, true
		}
	}()

	for {
		if p.runaway {
			panic(failed{})
		}

		t := p.in.next()
		if t.Kind == lex.Percent {
			t = p.in.next()
		}

		switch t.Kind {
		case lex.EOF:
			return returned{}, false

		case lex.Semi:
			continue

		case lex.Ident:
			p.steps++
			if p.steps > p.stepLimit {
				p.messages.Report("PREPSTEPS", t.Pos.Diag(), p.stepLimit, p.outermost.name)
				p.runaway, p.exhausted = true, true

				panic(failed{})
			}

			p.obey(t, t, plain)

		default:
			p.messages.Report("EXPECTED", t.Pos.Diag(), "a preprocessor statement", parse.Describe(t))
			p.statementRest()
		}
	}
}

// inProcedure reports whether the preprocessor is running a procedure's
// body, where no statement needs its %.
func (p *preprocessor) inProcedure() bool {
	return p.proc != nil
}
