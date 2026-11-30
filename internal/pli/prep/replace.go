package prep

import (
	"strings"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// This file is replacement in program text (the 1983 manual's 20.2.3.3 and
// 20.2.3.19; PHASE-122's A.6): a %REPLACE name by its constant, and an
// active preprocessor variable's name by its value, lexed into tokens (an
// active procedure's name by the value it returns is invoke.go's).
//
// A variable activated with RESCAN (the default) has its value scanned
// again, each active name in it replaced in turn, until none is left; one
// activated NORESCAN has its value put in the program as it is. Whether a
// value is rescanned is the replaced name's own: a RESCAN value holding a
// NORESCAN name gets that name's value unscanned. A %REPLACE constant is a
// constant, never rescanned.
//
// Names in preprocessor statements are never replaced: there a variable is
// read as a variable, active or not (eval.go).

// maxDepth is how many replacements deep one name of the program may go,
// govax's limit (PHASE-122's review, question 11): a variable whose value
// holds its own name would otherwise be replaced forever. Past it the
// name's expansion stops where it is, PREPDEPTH.
const maxDepth = 50

// replaceable reports whether a token of program text is replaced: a
// %REPLACE name, or an active preprocessor variable's or procedure's.
func (p *preprocessor) replaceable(t lex.Token) bool {
	if t.Kind != lex.Ident {
		return false
	}

	if p.replace[t.Value].tokens != nil {
		return true
	}

	if v := p.variable(t.Value); v != nil {
		return v.active
	}

	pr := p.procedures[t.Value]

	return pr != nil && pr.active
}

// expand is the tokens a replaceable name of the program text stands for,
// every replacement made; a procedure's arguments are read from the input.
func (p *preprocessor) expand(use lex.Token) []lex.Token {
	e := &expansion{p: p, use: use}

	return e.expand(use, 1, p.in)
}

// expansion is the replacing of one name of the program text: use, the
// name as the programmer wrote it; and whether PREPDEPTH has been reported
// for it.
type expansion struct {
	p        *preprocessor
	use      lex.Token
	reported bool
}

// expand is the tokens name stands for, at depth replacements from the
// programmer's own name; a procedure's arguments are read from src.
func (e *expansion) expand(name lex.Token, depth int, src tokenSource) []lex.Token {
	p := e.p

	if r := p.replace[name.Value]; r.tokens != nil {
		return p.replaced(name)
	}

	v := p.variable(name.Value)
	if v == nil {
		return e.invoke(p.procedures[name.Value], name, depth, src)
	}

	tokens := p.valueTokens(v.value, v.name, v.at, lex.Variable, name)

	if !v.rescan {
		return tokens
	}

	return e.rescan(tokens, depth)
}

// rescan is tokens a RESCAN value became, scanned again: each replaceable
// name in them replaced in turn, a procedure's arguments read from the
// tokens after its name.
func (e *expansion) rescan(tokens []lex.Token, depth int) []lex.Token {
	p := e.p
	src := &sliceSource{tokens: tokens}

	var out []lex.Token

	for {
		t := src.next()

		switch {
		case t.Kind == lex.EOF:
			return out

		case !p.replaceable(t) || e.reported:
			// Once the limit is reached nothing more is replaced: a value
			// such as 'S + S' would otherwise double at every level.
			out = append(out, t)

		case depth >= maxDepth:
			e.reported = true
			p.messages.Report("PREPDEPTH", e.use.Pos.Diag(), "replacing "+e.use.Value, maxDepth, "replacements")

			out = append(out, t)

		default:
			out = append(out, e.expand(t, depth+1, src)...)
		}
	}
}

// replaced is the tokens a %REPLACE name's use stands for, each at the
// name's place in the source, with an Origin saying how they were made.
func (p *preprocessor) replaced(use lex.Token) []lex.Token {
	r := p.replace[use.Value]
	origin := &lex.Origin{Maker: lex.Replace, Name: use.Value, At: r.at, Use: use.Pos, Outer: use.Origin}

	return placed(r.tokens, use, origin)
}

// placed is a copy of tokens, each at a use's place in the source with
// origin, so that a message about any of them quotes the line the
// programmer wrote.
func placed(tokens []lex.Token, use lex.Token, origin *lex.Origin) []lex.Token {
	out := make([]lex.Token, len(tokens))

	for k, t := range tokens {
		t.Source, t.Start, t.End, t.Pos, t.Origin = use.Source, use.Start, use.End, use.Pos, origin
		out[k] = t
	}

	return out
}

// valueTokens is a value, a variable's or a procedure's (name, made by
// maker, which stands at at), as the tokens of program text that take a
// use of its name's place (PHASE-122's A.6): a CHARACTER value's
// characters, a FIXED value's conversion to CHARACTER (blanks, a sign,
// digits), a BIT value a bit-string constant ('0...0101'B, the review's
// question 6). The text is read by the source pass's and the lexer's own
// rules, so a comment in it is a blank; one with an unclosed string or
// comment, a %, or anything else the lexer refuses is PREPVALUE, and stands
// for nothing (the review's question 2).
func (p *preprocessor) valueTokens(v value, name string, at source.Pos, maker lex.Maker, use lex.Token) []lex.Token {
	var text string

	switch v.kind {
	case Character:
		text = v.s
	case Fixed:
		text = toCharacter(v).s
	case Bit:
		text = "'" + v.s + "'B"
	}

	var problems diag.List

	f := &source.File{Spec: "the value of " + name, Lines: strings.Split(text, "\n")}
	tokens := lex.Lex(source.Read(f, &problems), &problems)
	tokens = tokens[:len(tokens)-1] // the EOF

	problem := ""

	if ms := problems.Messages(); len(ms) > 0 {
		problem = valueProblem(ms[0])
	}

	for _, t := range tokens {
		if problem == "" && t.Kind == lex.Percent {
			problem = "a %, which would begin a preprocessor statement (20.2.3.20)"
		}
	}

	if problem != "" {
		p.messages.Report("PREPVALUE", use.Pos.Diag(), name, problem)

		return nil
	}

	origin := &lex.Origin{Maker: maker, Name: name, At: at, Use: use.Pos, Outer: use.Origin}

	return placed(tokens, use, origin)
}

// valueProblem says what is wrong with a value, from the first message
// reading and lexing it gave.
func valueProblem(m diag.Message) string {
	switch m.Ident {
	case "UNCLOSEDSTRING":
		return "an unclosed string"
	case "UNCLOSEDCOMMENT":
		return "an unclosed comment"
	}

	return "text that is no PL/I: " + m.Text
}
