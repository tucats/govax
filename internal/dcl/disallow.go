package dcl

import (
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// A DISALLOW expression (the CDU manual, 1.4.4.2) is entities joined by
// operators, by precedence: ANY2(...), NEG, and NOT first, then AND, then
// OR, equal ones from the left, parentheses first of all:
//
//	or     := and { OR and }
//	and    := unary { AND unary }
//	unary  := NOT unary | NEG entity | ANY2 ( or { , or } ) | ( or ) | entity
//
// An entity is a name or label, a keyword path ("Q.K"), and either one
// may follow a definition path ("<VERB>Q"). The grammar's own two forms,
// "Q1 AND Q2" and "ANY2(Q1,Q2,...)", are expressions of this kind; its
// "NOQ" is NEG Q (Disallow.noPrefix).

// parseDisallow reads a DISALLOW expression. noPrefix is set for the
// grammar's own dialect (Disallow.noPrefix).
func parseDisallow(text string, noPrefix bool) (*Disallow, error) {
	toks, err := disallowTokens(text)
	if err != nil {
		return nil, err
	}

	p := &disallowParser{toks: toks, text: text}

	expr, err := p.or()
	if err != nil {
		return nil, err
	}

	if p.pos < len(p.toks) {
		return nil, p.bad()
	}

	return &Disallow{Text: strings.TrimSpace(text), Expr: expr, noPrefix: noPrefix}, nil
}

// disallowTokens splits a DISALLOW expression into "(", ")", ",", and
// words (operators and entity references, upcased).
func disallowTokens(text string) ([]string, error) {
	var toks []string

	s := upcase(text)
	for i := 0; i < len(s); {
		switch c := s[i]; {
		case c == ' ' || c == '\t':
			i++
		case c == '(' || c == ')' || c == ',':
			toks = append(toks, string(c))
			i++
		default:
			j := i

			// A definition path's brackets are part of the word.
			if c == '<' {
				end := strings.IndexByte(s[i:], '>')
				if end < 0 {
					return nil, vmserrors.New(vmserrors.CLI_BADDISALLOW, text)
				}

				j += end + 1
			}

			for j < len(s) && strings.IndexByte(" \t(),<>", s[j]) < 0 {
				j++
			}

			if j == i {
				return nil, vmserrors.New(vmserrors.CLI_BADDISALLOW, text)
			}

			toks = append(toks, s[i:j])
			i = j
		}
	}

	return toks, nil
}

type disallowParser struct {
	toks []string
	pos  int
	text string
}

func (p *disallowParser) bad() error { return vmserrors.New(vmserrors.CLI_BADDISALLOW, p.text) }

func (p *disallowParser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}

	return ""
}

func (p *disallowParser) next() string {
	t := p.peek()
	p.pos++

	return t
}

func (p *disallowParser) expect(tok string) error {
	if p.next() != tok {
		return p.bad()
	}

	return nil
}

// binary reads operands joined by op, each read by operand, as one
// left-to-right node (a single operand alone).
func (p *disallowParser) binary(op string, kind DisallowOp, operand func() (*DisallowExpr, error)) (*DisallowExpr, error) {
	left, err := operand()
	if err != nil {
		return nil, err
	}

	for p.peek() == op {
		p.pos++

		right, err := operand()
		if err != nil {
			return nil, err
		}

		left = &DisallowExpr{Op: kind, Args: []*DisallowExpr{left, right}}
	}

	return left, nil
}

func (p *disallowParser) or() (*DisallowExpr, error) {
	return p.binary("OR", DisOr, p.and)
}

func (p *disallowParser) and() (*DisallowExpr, error) {
	return p.binary("AND", DisAnd, p.unary)
}

func (p *disallowParser) unary() (*DisallowExpr, error) {
	switch tok := p.next(); tok {
	case "NOT":
		arg, err := p.unary()
		if err != nil {
			return nil, err
		}

		return &DisallowExpr{Op: DisNot, Args: []*DisallowExpr{arg}}, nil

	case "NEG":
		ref := p.next()
		if !isEntityToken(ref) {
			return nil, p.bad()
		}

		return &DisallowExpr{Op: DisNeg, Ref: ref}, nil

	case "ANY2":
		if err := p.expect("("); err != nil {
			return nil, err
		}

		node := &DisallowExpr{Op: DisAny2}

		for {
			arg, err := p.or()
			if err != nil {
				return nil, err
			}

			node.Args = append(node.Args, arg)

			if p.peek() != "," {
				break
			}

			p.pos++
		}

		if err := p.expect(")"); err != nil || len(node.Args) < 2 {
			return nil, p.bad()
		}

		return node, nil

	case "(":
		inner, err := p.or()
		if err != nil {
			return nil, err
		}

		if err := p.expect(")"); err != nil {
			return nil, err
		}

		return inner, nil

	default:
		if !isEntityToken(tok) {
			return nil, p.bad()
		}

		return &DisallowExpr{Op: DisEntity, Ref: tok}, nil
	}
}

// isEntityToken reports whether tok can name an entity: not punctuation,
// an operator, or the end of the expression.
func isEntityToken(tok string) bool {
	switch tok {
	case "", "(", ")", ",", "AND", "OR", "NOT", "NEG", "ANY2":
		return false
	}

	return true
}

// resolveDisallow finds the entity each of d's references names, among
// e's (or a definition path's entry's), as the grammar is validated: a
// reference that names none is CLI_DISALLOWNOTFOUND, and one that names
// more than one CLI_DISALLOWAMBIGUOUS. In the grammar's own dialect, a
// "NOX" naming nothing is NEG X.
func (g *Grammar) resolveDisallow(e *Entry, d *Disallow) error {
	var walk func(x *DisallowExpr) error

	walk = func(x *DisallowExpr) error {
		for _, a := range x.Args {
			if err := walk(a); err != nil {
				return err
			}
		}

		if x.Op != DisEntity && x.Op != DisNeg {
			return nil
		}

		found, err := g.findDisallowEntity(e, x.Ref)
		if len(found) == 0 && d.noPrefix && x.Op == DisEntity {
			if rest, ok := strings.CutPrefix(x.Ref, "NO"); ok && rest != "" {
				if alt, altErr := g.findDisallowEntity(e, rest); len(alt) > 0 || altErr != nil {
					found, err = alt, altErr
					x.Op, x.Ref = DisNeg, rest
				}
			}
		}

		switch {
		case err != nil:
			return err
		case len(found) == 0:
			return vmserrors.New(vmserrors.CLI_DISALLOWNOTFOUND, e.Name, x.Ref)
		case len(found) > 1:
			return vmserrors.New(vmserrors.CLI_DISALLOWAMBIGUOUS, e.Name, x.Ref)
		}

		x.entity = found[0]

		return nil
	}

	return walk(d.Expr)
}

// findDisallowEntity is the entities ref names, in e or in the entry its
// definition path names.
func (g *Grammar) findDisallowEntity(e *Entry, ref string) ([]*entityRef, error) {
	name, rest, ok := splitDefinitionPath(ref)
	if !ok {
		return nil, vmserrors.New(vmserrors.CLI_DISALLOWNOTFOUND, e.Name, ref)
	}

	if name != "" {
		target, exists := g.entries[name]
		if !exists {
			return nil, vmserrors.New(vmserrors.CLI_DISALLOWNOTFOUND, e.Name, ref)
		}

		e = target
	}

	return e.findEntities(rest), nil
}

// trueEntity is an entity a DISALLOW found given: its name, and its text
// as the line gave it.
type trueEntity struct {
	name, typed string
}

// eval is x's value for the command r holds; named collects, in the
// expression's order, the entities that were true.
func (x *DisallowExpr) eval(r *Result, named *[]trueEntity) bool {
	switch x.Op {
	case DisEntity, DisNeg:
		if x.entity == nil {
			return false
		}

		typed, ok := r.given(x.entity, x.Op == DisNeg)
		if ok {
			*named = append(*named, trueEntity{name: x.entity.text(), typed: typed})
		}

		return ok

	case DisNot:
		var ignored []trueEntity

		return !x.Args[0].eval(r, &ignored)

	case DisAnd:
		a := x.Args[0].eval(r, named)
		b := x.Args[1].eval(r, named)

		return a && b

	case DisOr:
		a := x.Args[0].eval(r, named)
		b := x.Args[1].eval(r, named)

		return a || b

	case DisAny2:
		n := 0

		for _, a := range x.Args {
			if a.eval(r, named) {
				n++
			}
		}

		return n >= 2
	}

	return false
}

// check returns the command's refusal when d's expression is true for r,
// else nil. It is CLI$_CONFLICT, its segment the first entity in the
// expression's order that is true, as typed (VMS 7.1: \C\ for C AND (A
// OR B) given /C/B, \NOA\ for NEG A, Part B's B.5; \SYSTEM\ for MOUNT's
// /GROUP/SYSTEM and \NEXT\ for STOP/QUEUE's /NEXT/RESET, testdata/
// dcl211's C02 and C17). A grammar of govax's own answers as a CLD does.
func (d *Disallow) check(r *Result) error {
	var named []trueEntity

	if !d.Expr.eval(r, &named) {
		return nil
	}

	if len(named) == 0 {
		return vmserrors.New(vmserrors.CLI_CONFLICT)
	}

	return vmserrors.NewSegment(vmserrors.CLI_CONFLICT, named[0].typed)
}
