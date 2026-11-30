package prep

import (
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/source"
)

// variable is a preprocessor variable: its type and value, where its
// %DECLARE named it, and whether it is active, and rescanned, for
// replacement in program text (20.2.3.3; a declaration activates it with
// RESCAN).
type variable struct {
	name   string
	kind   valueKind
	value  value
	at     source.Pos
	active bool
	rescan bool

	// param is set on a procedure's parameter, and declared once the
	// body's own DECLARE of it has run: the parameter's type is that
	// declaration's from the call's start (procedure.go's parameterTypes),
	// and its DECLARE is no second declaration.
	param, declared bool
}

// scope is where preprocessor variables are known. Outside procedures it
// is the compilation's: a variable is known in all the text after its
// declaration (20.2.3.5). A procedure's scope (procedure.go) is
// its own, holding its parameters and locals and nothing else (PHASE-122's
// review, question 4).
type scope struct {
	vars map[string]*variable
}

// newScope is an empty scope.
func newScope() *scope {
	return &scope{vars: map[string]*variable{}}
}

// variable is the variable a name, in capitals, is in the current scope,
// or nil.
func (p *preprocessor) variable(name string) *variable {
	return p.scope.vars[name]
}

// undeclared reports a name that is no variable in scope, PREPUNDECL,
// saying why if it is a variable outside the procedure running, which a
// procedure can't use (20.2.3.18), and stops the statement.
func (p *preprocessor) undeclared(pos source.Pos, name string) {
	why := ""
	if p.proc != nil && p.globals.vars[name] != nil {
		why = " here: a preprocessor procedure knows only its parameters and its own variables (20.2.3.18)"
	}

	p.fail("PREPUNDECL", pos, name, why)
}

// declareStatement obeys the %DECLARE statement (%DCL) whose % is percent,
// its keyword already read (20.2.3.5):
//
//	%DECLARE element [FIXED | CHARACTER | BIT], ...;
//
// where an element is a name or a parenthesized list of elements, so that
// declarations factor as the program's do: %DECLARE (A, B) CHARACTER, C
// BIT;. A name given no type is FIXED. A statement with a mistake declares
// nothing.
func (p *preprocessor) declareStatement() {
	tokens := p.statementRest()

	guarded(func() {
		d := &declaration{p: p, tokens: tokens}
		names := d.list()
		d.end()

		// Check every name before declaring any.
		seen := map[string]bool{}

		for _, n := range names {
			name := n.token.Value

			v := p.variable(name)
			undeclaredParam := v != nil && v.param && !v.declared

			switch {
			case seen[name] || (v != nil && !undeclaredParam):
				at, what := n.token.Pos, "variable"
				if v != nil {
					at = v.at
				}

				if v != nil && v.param {
					what = "parameter"
				}

				p.fail("PREPDUP", n.token.Pos, name, what, at.Line.Number)

			case v == nil && p.procedures[name] != nil:
				p.fail("PREPDUP", n.token.Pos, name, "procedure", p.procedures[name].at.Line.Number)

			case p.replace[name].tokens != nil:
				p.fail("PREPREPLACE", n.token.Pos, name)
			}

			seen[name] = true
		}

		for _, n := range names {
			if v := p.variable(n.token.Value); v != nil {
				// A parameter, given its type when the call began.
				v.declared = true

				continue
			}

			p.scope.vars[n.token.Value] = &variable{
				name: n.token.Value, kind: n.kind, value: initial(n.kind),
				at: n.token.Pos, active: true, rescan: true,
			}
		}
	})
}

// declared is one name a %DECLARE statement declares, and its type: given
// says whether an attribute gave it, or FIXED is its default.
type declared struct {
	token lex.Token
	kind  valueKind
	given bool
}

// declaration reads a %DECLARE statement's tokens.
type declaration struct {
	p      *preprocessor
	tokens []lex.Token
	i      int
}

// peek is the next token, or an EOF at the statement's end.
func (d *declaration) peek() lex.Token {
	if d.i < len(d.tokens) {
		return d.tokens[d.i]
	}

	return endToken(d.tokens)
}

// next takes the next token.
func (d *declaration) next() lex.Token {
	t := d.peek()
	if d.i < len(d.tokens) {
		d.i++
	}

	return t
}

// expected reports what was expected at the next token.
func (d *declaration) expected(what string) {
	t := d.peek()
	d.p.fail("EXPECTED", t.Pos, what, parse.Describe(t))
}

// list reads elements separated by commas, up to what isn't a comma.
func (d *declaration) list() []declared {
	var names []declared

	for {
		names = append(names, d.element()...)

		if d.peek().Kind != lex.Comma {
			return names
		}

		d.next()
	}
}

// element reads a name or a parenthesized list, and the attribute after
// it, which goes to each name not given one inside the parentheses.
func (d *declaration) element() []declared {
	var names []declared

	switch t := d.peek(); t.Kind {
	case lex.Ident:
		names = []declared{{token: d.next(), kind: Fixed}}

	case lex.LParen:
		d.next()
		names = d.list()

		if d.peek().Kind != lex.RParen {
			d.expected("a comma or a closing parenthesis")
		}

		d.next()

	default:
		d.expected("a preprocessor variable's name")
	}

	kind, ok := d.attribute()
	if !ok {
		return names
	}

	for i := range names {
		if names[i].given && names[i].kind != kind {
			d.p.fail("PREPATTR", names[i].token.Pos, names[i].token.Value+" "+names[i].kind.String()+" "+kind.String())
		}

		names[i].kind, names[i].given = kind, true
	}

	return names
}

// attribute reads an attribute after an element, if one is there: FIXED,
// CHARACTER (or CHAR, as the program's declarations spell it,
// unconfirmed), or BIT, with no precision or length. Anything else in an
// attribute's place is PREPATTR.
func (d *declaration) attribute() (valueKind, bool) {
	t := d.peek()
	if t.Kind != lex.Ident {
		return Fixed, false
	}

	d.next()

	var kind valueKind

	switch t.Value {
	case "FIXED":
		kind = Fixed
	case "CHARACTER", "CHAR":
		kind = Character
	case "BIT":
		kind = Bit
	default:
		d.p.fail("PREPATTR", t.Pos, t.Value)
	}

	switch after := d.peek(); after.Kind {
	case lex.LParen:
		d.p.fail("PREPATTR", after.Pos, t.Value+"(...)")
	case lex.Ident:
		d.p.fail("PREPATTR", after.Pos, after.Value)
	}

	return kind, true
}

// end checks that the statement ends after its last element.
func (d *declaration) end() {
	d.p.endOfStatement(d.tokens[d.i:], d.tokens)
}

// assignment obeys the %assignment statement whose % is percent, its
// target the next token (20.2.3.1):
//
//	%target = expression;
//
// The target must be a preprocessor variable in scope; the value is
// converted to its type and cut to fit (PREPTRUNC).
func (p *preprocessor) assignment() {
	tokens := p.statementRest()

	guarded(func() {
		target := tokens[0]

		v := p.variable(target.Value)
		if v == nil {
			p.undeclared(target.Pos, target.Value)
		}

		e, rest := p.expression(tokens[2:])
		p.endOfStatement(rest, tokens)

		v.value = p.fitted(p.convert(p.eval(e), v.kind, e.Position()), e.Position(), "the value assigned to "+v.name)
	})
}
