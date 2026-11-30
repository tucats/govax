package prep

import (
	"github.com/tucats/govax/internal/pli/lex"
)

// This file is %ACTIVATE and %DEACTIVATE (the 1983 manual's 20.2.3.3 and
// 20.2.3.4; PHASE-122's A.6), which say whether a preprocessor variable's
// name met in program text is replaced by its value, and whether that
// value is scanned again for names to replace.

// activated is one name an %ACTIVATE or %DEACTIVATE statement names, and
// for %ACTIVATE whether it is rescanned: given says whether RESCAN or
// NORESCAN was written for it, or RESCAN is its default.
type activated struct {
	token  lex.Token
	rescan bool
	given  bool
}

// activateStatement obeys the %ACTIVATE statement (%ACT; on true) or the
// %DEACTIVATE statement (%DEACT) whose % is percent, its keyword already
// read:
//
//	%ACTIVATE element [RESCAN | NORESCAN], ...;
//	%DEACTIVATE element, ...;
//
// where an element is a name or a parenthesized list of elements, as
// %DECLARE's are. %ACTIVATE of a name that is no preprocessor variable
// declares it, FIXED, with PREPIMPLICIT (20.2.3.3); %DEACTIVATE of one is
// PREPUNDECL ("the name of a previously declared preprocessor
// identifier"). A statement with any other mistake changes nothing.
//
// Procedures may be activated and deactivated too (20.2.3.18), though not
// declared; a variable in scope hides a procedure of its name.
func (p *preprocessor) activateStatement(percent lex.Token, on bool) {
	tokens := p.statementRest()

	guarded(func() {
		a := &activation{declaration: declaration{p: p, tokens: tokens}, on: on}
		names := a.list()
		a.end()

		// Check every name before changing any.
		var implicit []activated

		rescan := map[string]bool{}

		for _, n := range names {
			name := n.token.Value

			if r, seen := rescan[name]; seen && r != n.rescan {
				p.fail("PREPRESCAN", n.token.Pos, name)
			}

			rescan[name] = n.rescan

			switch {
			case p.replace[name].tokens != nil:
				p.fail("PREPREPLACE", n.token.Pos, name)

			case p.variable(name) != nil, p.procedures[name] != nil:

			case !on:
				p.undeclared(n.token.Pos, name)

			default:
				if !inList(implicit, name) {
					implicit = append(implicit, n)
				}
			}
		}

		for _, n := range implicit {
			p.messages.Report("PREPIMPLICIT", n.token.Pos.Diag(), n.token.Value)
			p.scope.vars[n.token.Value] = &variable{
				name: n.token.Value, kind: Fixed, value: initial(Fixed), at: n.token.Pos,
			}
		}

		for _, n := range names {
			if v := p.variable(n.token.Value); v != nil {
				v.active, v.rescan = on, on && n.rescan
			} else {
				pr := p.procedures[n.token.Value]
				pr.active, pr.rescan = on, on && n.rescan
			}
		}
	})
}

// inList reports whether a name is among the names.
func inList(names []activated, name string) bool {
	for _, n := range names {
		if n.token.Value == name {
			return true
		}
	}

	return false
}

// activation reads an %ACTIVATE or %DEACTIVATE statement's tokens, as a
// declaration reads %DECLARE's.
type activation struct {
	declaration

	on bool
}

// list reads elements separated by commas, up to what isn't a comma.
func (a *activation) list() []activated {
	var names []activated

	for {
		names = append(names, a.element()...)

		if a.peek().Kind != lex.Comma {
			return names
		}

		a.next()
	}
}

// element reads a name or a parenthesized list, and, in %ACTIVATE, the
// RESCAN or NORESCAN after it, which goes to each name not given one
// inside the parentheses. One given both is PREPRESCAN.
func (a *activation) element() []activated {
	var names []activated

	switch t := a.peek(); t.Kind {
	case lex.Ident:
		names = []activated{{token: a.next(), rescan: true}}

	case lex.LParen:
		a.next()
		names = a.list()

		if a.peek().Kind != lex.RParen {
			a.expected("a comma or a closing parenthesis")
		}

		a.next()

	default:
		a.expected("a preprocessor variable's name")
	}

	t := a.peek()
	if !a.on || !t.IsAny("RESCAN", "NORESCAN") {
		return names
	}

	a.next()

	rescan := t.Is("RESCAN")

	for i := range names {
		if names[i].given && names[i].rescan != rescan {
			a.p.fail("PREPRESCAN", names[i].token.Pos, names[i].token.Value)
		}

		names[i].rescan, names[i].given = rescan, true
	}

	return names
}
