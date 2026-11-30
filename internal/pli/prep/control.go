package prep

import (
	"strings"

	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/source"
)

// This file is the preprocessor's control statements (the 1983 manual's
// 20.2.3.7, 8, 11, and 12; PHASE-122's A.5): %IF ... %THEN ... %ELSE, the
// %DO group and its %END, %GOTO, preprocessor labels, and the null
// statement %;. None of them loops: %DO has no loop control and %GOTO goes
// only forward, so the preprocessor reads its text once, front to back.
// Text control doesn't reach (an %IF's branch not taken, the text a %GOTO
// jumps over) is passed over: read, so its lines are recorded, but not
// obeyed, its program text not handed on, its %INCLUDEs not read.

// group is an open %DO group, from its %DO to its %END.
type group struct {
	// at is where its %DO stands, for PREPOPEN.
	at source.Pos

	// elses is how many %ELSE clauses to pass over after its %END: one for
	// each %IF whose THEN action, taken, ended with this group (more than
	// one when %IF ... %THEN %IF ... %THEN %DO; nests them).
	elses int
}

// outcome is how a statement left the text: inline, the text going on
// after its semicolon; by opening a %DO group (an %ELSE after its %THEN
// action then waits for the group's %END); or by a %GOTO, after which an
// %ELSE belongs to text control left.
type outcome struct {
	group  *group
	jumped bool
}

// role says whether a statement is an %IF's action, which may not be
// labeled or an %END.
type role int

const (
	plain role = iota
	thenAction
	elseAction
)

// obey obeys the preprocessor statement whose first word is keyword, after
// its % (percent; keyword itself where the % may be left out). It is told
// by its shape first (PHASE-122's A.3): a name then = is an assignment, so
// %DO = 1; assigns a variable named DO; a name then : is a label; then by
// its keyword.
func (p *preprocessor) obey(percent, keyword lex.Token, r role) outcome {
	after := p.peek()

	switch {
	case after.Kind == lex.Eq:
		p.in.unread(keyword)
		p.assignment()

	case after.Kind == lex.Colon:
		if r != plain {
			p.messages.Report("PREPACTION", keyword.Pos.Diag(), "a labeled statement")
			p.statementRest()

			return outcome{}
		}

		p.in.next()
		p.label(keyword)

		return p.afterLabel(keyword)

	case p.inProcedure() && refusedInProcedure[keyword.Value]:
		// Reported when the procedure was defined.
		p.statementRest()

	case keyword.IsAny("PROCEDURE", "PROC"):
		p.procedureStatement(nil, keyword)

	case keyword.Is("RETURN"):
		p.returnStatement(keyword)

	case keyword.Is("IF"):
		return p.ifStatement(keyword)

	case keyword.IsAny("THEN", "ELSE"):
		switch {
		case r != plain:
			p.messages.Report("PREPACTION", keyword.Pos.Diag(), "%"+keyword.Value)
		case keyword.Is("THEN"):
			p.messages.Report("PREPTHEN", keyword.Pos.Diag())
		default:
			p.messages.Report("PREPELSE", keyword.Pos.Diag())
		}

		p.passer("").action()

	case keyword.Is("DO"):
		return p.doStatement(keyword)

	case keyword.Is("END"):
		if r != plain {
			p.messages.Report("PREPACTION", keyword.Pos.Diag(), "%END")
			p.statementRest()

			return outcome{}
		}

		p.endStatement(keyword)

	case keyword.IsAny("GOTO", "GO"):
		return p.gotoStatement(keyword)

	case keyword.Is("REPLACE"):
		p.replaceStatement(percent)

	case keyword.Is("INCLUDE"):
		p.includeStatement(percent)

	case keyword.IsAny("DECLARE", "DCL"):
		p.declareStatement()

	case keyword.IsAny("ACTIVATE", "ACT"):
		p.activateStatement(percent, true)

	case keyword.IsAny("DEACTIVATE", "DEACT"):
		p.activateStatement(percent, false)

	case userStatement(keyword.Value):
		p.userDiagnostic(percent, keyword)

	case keyword.Is("DICTIONARY"):
		p.messages.Report("NOCDD", percent.Pos.Diag())
		p.statementRest()

	case listingControls[keyword.Value]:
		p.listingControl(percent, keyword)

	default:
		p.messages.Report("PREPSTMT", keyword.Pos.Diag(), keyword.Value)
		p.statementRest()
	}

	return outcome{}
}

// peek is the next token, left to be read.
func (p *preprocessor) peek() lex.Token {
	t := p.in.next()
	p.in.unread(t)

	return t
}

// label records a preprocessor label (20.2.3: %label: statement;), so
// that a %GOTO after it naming it can say it is behind.
func (p *preprocessor) label(name lex.Token) {
	if _, ok := p.labels[name.Value]; !ok {
		p.labels[name.Value] = name.Pos
	}
}

// afterLabel obeys the statement after a label and its colon: another
// labeled statement, the null statement, a procedure's definition (whose
// name the label is), or any other.
func (p *preprocessor) afterLabel(label lex.Token) outcome {
	t := p.in.next()

	switch {
	case t.Kind == lex.Semi:
		return outcome{}

	case t.IsAny("PROCEDURE", "PROC") && p.peek().Kind != lex.Eq:
		p.procedureStatement(&label, t)

		return outcome{}

	case t.Kind == lex.Ident:
		return p.obey(t, t, plain)
	}

	p.messages.Report("EXPECTED", t.Pos.Diag(), "a preprocessor statement after the label", parse.Describe(t))
	p.in.unread(t)

	return outcome{}
}

// ifStatement obeys the %IF statement whose keyword is ifToken
// (20.2.3.12):
//
//	%IF test %THEN action [%ELSE action]
//
// The test is converted to a bit string, true if any bit is 1. An action
// is the null statement, one unlabeled preprocessor statement, or a %DO
// group; within the %IF statement its % and THEN's may be left out
// (%THEN DO;), but the %ELSE comes after the THEN action's semicolon,
// among program text, and needs its %. An %ELSE belongs to the nearest
// %IF without one. The branch not taken is passed over. A test that fails
// (its message given) takes neither branch.
func (p *preprocessor) ifStatement(ifToken lex.Token) outcome {
	test, ok := p.readTest(ifToken)
	if !ok {
		return outcome{}
	}

	truth, good := false, false

	guarded(func() {
		e, rest := p.expression(test)
		if len(rest) > 0 {
			p.fail("EXPECTED", rest[0].Pos, "an operator or %THEN", parse.Describe(rest[0]))
		}

		truth = strings.Contains(p.convert(p.eval(e), Bit, e.Position()).s, "1")
		good = true
	})

	switch {
	case !good:
		p.passer("").action()
		p.passElse()

		return outcome{}

	case truth:
		o := p.action(thenAction)

		switch {
		case o.group != nil:
			o.group.elses++
		case !o.jumped:
			p.passElse()
		}

		return o
	}

	p.passer("").action()

	if p.elseFollows() {
		return p.action(elseAction)
	}

	return outcome{}
}

// readTest reads an %IF's test, the tokens up to its THEN (or %THEN),
// which is read too. A test the statement's semicolon or the text's end
// comes before THEN in is EXPECTED, the statement ending there.
func (p *preprocessor) readTest(ifToken lex.Token) ([]lex.Token, bool) {
	var test []lex.Token

	for {
		t := p.in.next()

		switch {
		case t.Is("THEN"):
			return test, true

		case t.Kind == lex.Percent && p.peek().Is("THEN"):
			p.in.next()

			return test, true

		case t.Kind == lex.Semi, t.Kind == lex.EOF:
			if t.Kind == lex.EOF {
				p.in.unread(t)
				t.Pos = endToken(append([]lex.Token{ifToken}, test...)).Pos
			}

			p.messages.Report("EXPECTED", t.Pos.Diag(), "%THEN", parse.Describe(t))

			return nil, false
		}

		test = append(test, t)
	}
}

// action obeys an %IF's action, after its THEN or ELSE: the null statement,
// or a statement, its % optional.
func (p *preprocessor) action(r role) outcome {
	t := p.in.next()
	percent := t

	if t.Kind == lex.Percent {
		t = p.in.next()
	}

	switch t.Kind {
	case lex.Semi:
		return outcome{}

	case lex.Ident:
		return p.obey(percent, t, r)

	case lex.EOF:
		p.in.unread(t)
	}

	p.messages.Report("EXPECTED", t.Pos.Diag(), "an action, a preprocessor statement", parse.Describe(t))

	if t.Kind != lex.EOF {
		p.statementRest()
	}

	return outcome{}
}

// elseFollows reads an %ELSE if one comes next, and reports whether it
// did. In program text an ELSE without its % is the program's; in a
// procedure's body no statement needs its %.
func (p *preprocessor) elseFollows() bool {
	t := p.in.next()

	if p.inProcedure() && t.Is("ELSE") && p.peek().Kind != lex.Eq {
		return true
	}

	if t.Kind == lex.Percent {
		u := p.in.next()
		if u.Is("ELSE") {
			return true
		}

		p.in.unread(u)
	}

	p.in.unread(t)

	return false
}

// passElse passes over an %ELSE and its action if one comes next, and
// reports whether it did: the %ELSE of an %IF whose THEN action was taken.
// Its tokens are read as passed over, so that its line is marked not used
// (listing.go).
func (p *preprocessor) passElse() bool {
	in := p.in
	in.passing++
	found := p.elseFollows()
	in.passing--

	if found {
		p.passer("").action()
	}

	return found
}

// doStatement obeys the %DO statement whose keyword is do (20.2.3.7):
// %DO; opens a group, which %END; closes. A group is one action for %IF,
// and holds program text and preprocessor statements; it doesn't loop, so
// loop control (%DO WHILE, %DO I = ...) is PREPDOLOOP, and the group is
// opened anyway so that its %END finds it.
func (p *preprocessor) doStatement(do lex.Token) outcome {
	rest := p.statementRest()

	switch {
	case len(rest) == 0:
		p.messages.Report("EXPECTED", endToken([]lex.Token{do}).Pos.Diag(), "a semicolon", "the end of the program")

		return outcome{}

	case len(rest) > 1:
		p.messages.Report("PREPDOLOOP", rest[0].Pos.Diag())
	}

	g := &group{at: do.Pos}
	p.groups = append(p.groups, g)

	return outcome{group: g}
}

// endStatement obeys the %END statement whose keyword is end (20.2.3.8),
// closing the innermost open group, and passes over the %ELSE clauses that
// belong to %IFs whose taken THEN action the group was.
func (p *preprocessor) endStatement(end lex.Token) {
	rest := p.statementRest()

	switch {
	case len(rest) == 0:
		p.messages.Report("EXPECTED", endToken([]lex.Token{end}).Pos.Diag(), "a semicolon", "the end of the program")
	case len(rest) > 1:
		p.messages.Report("EXPECTED", rest[0].Pos.Diag(), "a semicolon", parse.Describe(rest[0]))
	}

	n := len(p.groups)
	if n == 0 {
		p.messages.Report("PREPEND", end.Pos.Diag())

		return
	}

	g := p.groups[n-1]
	p.groups = p.groups[:n-1]

	for range g.elses {
		if !p.passElse() {
			break
		}
	}
}

// unclosed reports each group still open at the end of the text.
func (p *preprocessor) unclosed() {
	if p.files.stopped {
		// A fatal message ended the text: what is open there isn't the
		// programmer's mistake.
		p.groups = nil

		return
	}

	for _, g := range p.groups {
		p.messages.Report("PREPOPEN", g.at.Diag(), "%DO group")
	}

	p.groups = nil
}

// gotoStatement obeys the %GOTO statement (%GO TO) whose keyword is
// keyword (20.2.3.11):
//
//	%GOTO label;
//
// "Only forward transfers are allowed": the text after it is passed over,
// nothing in it obeyed, until the label is met labeling a preprocessor
// statement. Groups whose %END the search passes close; a label inside a
// group the search enters, behind the %GOTO, or nowhere after it, is
// PREPGOTO.
func (p *preprocessor) gotoStatement(keyword lex.Token) outcome {
	stmt := p.statementRest()
	words := stmt

	if keyword.Is("GO") {
		if len(words) == 0 || !words[0].Is("TO") {
			p.messages.Report("PREPSTMT", keyword.Pos.Diag(), "GO")

			return outcome{}
		}

		words = words[1:]
	}

	if len(words) != 2 || words[0].Kind != lex.Ident || words[1].Kind != lex.Semi {
		at := endToken(append([]lex.Token{keyword}, stmt...))
		if len(words) > 0 && words[0].Kind != lex.Ident {
			at = words[0]
		} else if len(words) > 1 {
			at = words[1]
		}

		p.messages.Report("EXPECTED", at.Pos.Diag(), "a preprocessor label and a semicolon", parse.Describe(at))

		return outcome{}
	}

	target := words[0]
	_, behind := p.labels[target.Value]
	s := p.passer(target.Value)

	for {
		t := s.next()

		switch t.Kind {
		case lex.EOF:
			p.in.unread(t)

			switch {
			case s.inside:
				// Reported where the label was met.
			case behind:
				p.messages.Report("PREPGOTO", target.Pos.Diag(), target.Value,
					"it comes before the %GOTO, which goes only forward (20.2.3.11)")
			default:
				p.messages.Report("PREPGOTO", target.Pos.Diag(), target.Value,
					"no preprocessor label of that name follows it")
			}

			return outcome{jumped: true}

		case lex.Percent:
			// A statement, after its %.

		default:
			if !p.inProcedure() {
				// Program text.
				continue
			}

			// In a procedure's body every statement starts one, its %
			// optional.
			p.in.unread(t)
		}

		switch s.statement() {
		case reachedLabel:
			p.afterLabel(s.found)

			return outcome{jumped: true}

		case closedGroup:
			if n := len(p.groups); n > 0 {
				p.groups = p.groups[:n-1]
			}
		}
	}
}

// passer passes over text without obeying it, following only the
// preprocessor statements' structure: which %DO groups open and close, an
// %IF's actions and its %ELSE, and labels, one of which a %GOTO may be
// looking for.
type passer struct {
	p *preprocessor

	// target is the label a %GOTO looks for, "" if none.
	target string

	// depth is how many groups the passed-over text has opened and not yet
	// closed.
	depth int

	// inside is set once the target is met inside such a group, and
	// reported.
	inside bool

	// found is the target label, once met.
	found lex.Token
}

// passer makes a passer, looking for the label target if it isn't "".
func (p *preprocessor) passer(target string) *passer {
	return &passer{p: p, target: target}
}

// passed is what passing over one statement found.
type passed int

const (
	otherStatement passed = iota
	closedGroup
	reachedLabel
)

// next and peek read the text, as passed over (listing.go).
func (s *passer) next() lex.Token { return s.passing(s.p.in.next) }
func (s *passer) peek() lex.Token { return s.passing(s.p.peek) }

// passing reads a token as passed over.
func (s *passer) passing(read func() lex.Token) lex.Token {
	in := s.p.in
	in.passing++

	defer func() { in.passing-- }()

	return read()
}

// toSemicolon passes over the rest of a statement, through its semicolon.
func (s *passer) toSemicolon() {
	for {
		t := s.next()

		switch t.Kind {
		case lex.EOF:
			s.p.in.unread(t)

			return

		case lex.Semi:
			return
		}
	}
}

// statement passes over the preprocessor statement after a %: through its
// semicolon, or a whole group if it opens one. It stops after a label the
// passer's target names, outside the groups it has opened.
func (s *passer) statement() passed {
	for {
		t := s.next()

		if t.Kind == lex.Ident && s.peek().Kind == lex.Colon {
			s.next()
			s.p.label(t)

			if t.Value == s.target {
				if s.depth == 0 {
					s.found = t

					return reachedLabel
				}

				if !s.inside {
					s.inside = true
					s.p.messages.Report("PREPGOTO", t.Pos.Diag(), t.Value,
						"it is inside a %DO group the %GOTO isn't in")
				}
			}

			continue
		}

		switch {
		case t.Kind == lex.Semi:
		case t.Kind == lex.Percent && s.p.inProcedure():
			// A statement's optional %.
			continue
		case t.Kind != lex.Ident && s.p.inProcedure():
			s.toSemicolon()
		case t.Kind != lex.Ident:
			s.p.in.unread(t)
		case s.peek().Kind == lex.Eq:
			s.toSemicolon()
		case t.IsAny("PROCEDURE", "PROC"):
			// A definition, passed over whole: labels in its body are its
			// own, and no %GOTO outside reaches them.
			s.toSemicolon()
			s.p.in.passing++
			s.p.procedureBody(t.Value, t.Pos, false)
			s.p.in.passing--
		case t.Is("END"):
			s.toSemicolon()

			return closedGroup
		case t.Is("DO"):
			s.toSemicolon()
			s.group(t)
		case t.Is("IF"):
			s.ifStatement()
		case t.IsAny("THEN", "ELSE"):
			s.action()
		default:
			s.toSemicolon()
		}

		return otherStatement
	}
}

// group passes over a group's text, after its %DO (whose keyword is do),
// through its %END; a group the text ends in is PREPOPEN, as it would be
// were it obeyed.
func (s *passer) group(do lex.Token) {
	s.depth++
	defer func() { s.depth-- }()

	for {
		switch t := s.next(); t.Kind {
		case lex.EOF:
			s.p.in.unread(t)
			s.p.messages.Report("PREPOPEN", do.Pos.Diag(), "%DO group")

			return

		case lex.Percent:
			if s.statement() == closedGroup {
				return
			}

		default:
			// In a procedure's body every statement starts one.
			if s.p.inProcedure() {
				s.p.in.unread(t)

				if s.statement() == closedGroup {
					return
				}
			}
		}
	}
}

// ifStatement passes over an %IF statement, after its IF: its test, its
// THEN action, and an %ELSE and its action after it.
func (s *passer) ifStatement() {
	for {
		t := s.next()

		switch {
		case t.Is("THEN"):
			s.action()

			s.p.in.passing++
			found := s.p.elseFollows()
			s.p.in.passing--

			if found {
				s.action()
			}

			return

		case t.Kind == lex.EOF:
			s.p.in.unread(t)

			return

		case t.Kind == lex.Semi:
			return
		}
	}
}

// action passes over an %IF's action, after its THEN or ELSE: a group
// whole, an %IF with its own %ELSE, or one statement.
func (s *passer) action() {
	t := s.next()
	if t.Kind == lex.Percent {
		t = s.next()
	}

	switch {
	case t.Kind == lex.Semi:
	case t.Kind == lex.EOF:
		s.p.in.unread(t)
	case t.Kind == lex.Ident && s.peek().Kind == lex.Eq:
		s.toSemicolon()
	case t.Is("DO"):
		s.toSemicolon()
		s.group(t)
	case t.Is("IF"):
		s.ifStatement()
	default:
		s.toSemicolon()
	}
}
