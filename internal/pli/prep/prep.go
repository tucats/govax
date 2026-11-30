package prep

import (
	"time"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// Output is what the preprocessor hands on.
type Output struct {
	// Tokens are the tokens the parser reads: the program text's, with
	// every % statement taken out and every replacement made, ending with
	// an EOF token at the end of the last file.
	Tokens []lex.Token

	// Lines are every line read, in the order read: an %INCLUDE file's
	// lines after the line its statement ends on. The MACRO file's
	// comments are written from them.
	Lines []*source.Line
}

// Options are what a compilation's preprocessing needs besides its files.
type Options struct {
	// Opener reads %INCLUDE files; with none, a %INCLUDE of a file is
	// fatal.
	Opener source.Opener

	// Compiled is when the compilation happened: what DATE() and TIME()
	// return. Tests fix it.
	Compiled time.Time
}

// Process preprocesses a compilation: the files the PLI command named, the
// first and any joined to it by +, read in turn as one text (doc.go).
// Messages, the source pass's and the lexer's among them, go to messages.
//
// After a fatal message (an %INCLUDE file that can't be read, or nesting
// too deep) reading stops, and the Output holds what was read before it.
func Process(files []*source.File, opts Options, messages *diag.List) *Output {
	p := newPreprocessor(files, opts, messages)

	p.run()

	return &Output{Tokens: p.out, Lines: p.in.lines}
}

// preprocessor is one pass over a compilation.
type preprocessor struct {
	in       *input
	messages *diag.List
	out      []lex.Token
	compiled time.Time

	// replace is each name %REPLACE has replaced so far.
	replace map[string]replacement

	// globals are the variables declared outside procedures, and scope
	// the variables known where the text is being read: globals, until
	// procedures (subtask 6).
	globals, scope *scope

	// unreplaced are the active variables found in program text, each
	// reported NOTIMPL once until replacement (subtask 5) can replace them.
	unreplaced map[string]bool
}

// newPreprocessor makes the preprocessor of a compilation of files.
func newPreprocessor(files []*source.File, opts Options, messages *diag.List) *preprocessor {
	globals := newScope()

	return &preprocessor{
		in:         newInput(files, opts.Opener, messages),
		messages:   messages,
		compiled:   opts.Compiled,
		replace:    map[string]replacement{},
		globals:    globals,
		scope:      globals,
		unreplaced: map[string]bool{},
	}
}

// replacement is what %REPLACE replaces a name by: its constant's tokens,
// and where the statement stands, its %.
type replacement struct {
	tokens []lex.Token
	at     source.Pos
}

// run copies the tokens to the output, obeying % statements and putting
// each replaced name's tokens in its place.
func (p *preprocessor) run() {
	for {
		t := p.in.next()

		switch {
		case t.Kind == lex.EOF:
			p.out = append(p.out, t)

			return

		case t.Kind == lex.Percent:
			p.statement(t)

		case t.Kind == lex.Ident && p.replace[t.Value].tokens != nil:
			p.out = append(p.out, p.replaced(t)...)

		case t.Kind == lex.Ident && p.variable(t.Value) != nil && p.variable(t.Value).active:
			// Replacing a variable by its value is subtask 5's: until
			// then it is reported, once a name, and left as it is.
			if !p.unreplaced[t.Value] {
				p.unreplaced[t.Value] = true
				p.messages.Report("NOTIMPL", t.Pos.Diag(),
					"replacing the preprocessor variable "+t.Value+" in program text")
			}

			p.out = append(p.out, t)

		default:
			p.out = append(p.out, t)
		}
	}
}

// statementKeywords are the words that begin the preprocessor statements of
// the 1983 manual's Table 20-1 (with ACT, DEACT, DCL, and PROC, the short
// forms), each the subtask that obeys it; "" for those obeyed now. THEN
// and ELSE begin no statement, but a % may stand before them in %IF.
var statementKeywords = map[string]string{
	"REPLACE": "", "INCLUDE": "", "DECLARE": "", "DCL": "",
	"ACTIVATE": "5", "ACT": "5", "DEACTIVATE": "5", "DEACT": "5",
	"IF": "4", "THEN": "4", "ELSE": "4", "DO": "4", "END": "4", "GOTO": "4", "GO": "4",
	"PROCEDURE": "6", "PROC": "6", "RETURN": "6",
	"ERROR": "8", "WARN": "8", "INFORM": "8", "FATAL": "8", "DICTIONARY": "8",
	"LIST_ALL": "8", "NOLIST_ALL": "8", "LIST_DICTIONARY": "8", "NOLIST_DICTIONARY": "8",
	"LIST_INCLUDE": "8", "NOLIST_INCLUDE": "8", "LIST_MACHINE": "8", "NOLIST_MACHINE": "8",
	"LIST_SOURCE": "8", "NOLIST_SOURCE": "8", "PAGE": "8", "TITLE": "8", "SBTTL": "8",
}

// statement obeys the % statement whose % is percent. It is classified by
// its shape first (PHASE-122's A.3): a name then = is an assignment, so
// %DO = 1; assigns a variable named DO; a name then : is a label; then by
// its keyword.
func (p *preprocessor) statement(percent lex.Token) {
	keyword := p.in.next()

	if keyword.Kind != lex.Ident {
		// A % with no keyword is left for the parser.
		p.out = append(p.out, percent)
		p.in.unread(keyword)

		return
	}

	after := p.in.next()
	p.in.unread(after)

	switch {
	case after.Kind == lex.Eq:
		p.in.unread(keyword)
		p.assignment()

	case after.Kind == lex.Colon:
		p.messages.Report("NOTIMPL", percent.Pos.Diag(), "a preprocessor statement's label (Phase 122's subtask 4)")
		p.statementRest()

	case keyword.IsAny("REPLACE"):
		p.replaceStatement(percent)

	case keyword.IsAny("INCLUDE"):
		p.includeStatement(percent)

	case keyword.IsAny("DECLARE", "DCL"):
		p.declareStatement()

	default:
		later, known := statementKeywords[keyword.Value]
		if known {
			p.messages.Report("NOTIMPL", percent.Pos.Diag(),
				"the %"+keyword.Value+" statement (Phase 122's subtask "+later+")")
		} else {
			p.messages.Report("PREPSTMT", keyword.Pos.Diag(), keyword.Value)
		}

		p.statementRest()
	}
}

// statementRest reads the rest of a statement, through its semicolon, and
// returns its tokens, the semicolon last; without one, every token to the
// end of the text (and the EOF token is put back).
func (p *preprocessor) statementRest() []lex.Token {
	var tokens []lex.Token

	for {
		t := p.in.next()

		switch t.Kind {
		case lex.EOF:
			p.in.unread(t)

			return tokens

		case lex.Semi:
			return append(tokens, t)
		}

		tokens = append(tokens, t)
	}
}

// replaceStatement reads the %REPLACE statement whose % is percent, its
// keyword already read, and, if it is right, records its name's
// replacement.
func (p *preprocessor) replaceStatement(percent lex.Token) {
	stmt := p.statementRest()

	at := func(k int) lex.Token {
		if k < len(stmt) {
			return stmt[k]
		}

		return lex.Token{Kind: lex.EOF}
	}

	name := at(0)
	j := 2

	var value []lex.Token

	if sign := at(j); sign.Kind == lex.Plus || sign.Kind == lex.Minus {
		value = append(value, sign)
		j++
	}

	constant := at(j)

	switch constant.Kind {
	case lex.Number, lex.Float, lex.String, lex.BitString:
	default:
		constant.Kind = lex.Bad
	}

	value = append(value, constant)

	switch {
	case name.Kind != lex.Ident || !at(1).Is("BY") || constant.Kind == lex.Bad ||
		at(j+1).Kind != lex.Semi || (len(value) == 2 && !arithmetic(constant)):
		p.messages.Report("REPLFORM", percent.Pos.Diag())
	case keywords[name.Value]:
		p.messages.Report("REPLKEYWORD", name.Pos.Diag(), name.Value)
	case p.variable(name.Value) != nil:
		p.messages.Report("PREPREPLACE", name.Pos.Diag(), name.Value)
	default:
		if len(value) == 2 {
			// A signed value is one operand: (-5).
			value = []lex.Token{
				{Kind: lex.LParen, Text: "(", Value: "("},
				value[0], value[1],
				{Kind: lex.RParen, Text: ")", Value: ")"},
			}
		}

		p.replace[name.Value] = replacement{tokens: value, at: percent.Pos}
	}
}

// arithmetic reports whether a constant token is a number, the only kind
// a sign may come before.
func arithmetic(t lex.Token) bool {
	return t.Kind == lex.Number || t.Kind == lex.Float
}

// replaced is the tokens a replaced name's use stands for, each at the
// name's place in the source, with an Origin saying how they were made.
func (p *preprocessor) replaced(use lex.Token) []lex.Token {
	r := p.replace[use.Value]
	origin := &lex.Origin{Maker: lex.Replace, Name: use.Value, At: r.at, Use: use.Pos, Outer: use.Origin}
	out := make([]lex.Token, len(r.tokens))

	for k, t := range r.tokens {
		t.Source, t.Start, t.End, t.Pos, t.Origin = use.Source, use.Start, use.End, use.Pos, origin
		out[k] = t
	}

	return out
}

// keywords are the words %REPLACE may not replace (doc.go): the statement
// words of the 1983 manual's Table 7-2, the attribute words of Table 7-3
// with every spelling the table gives (sema's TestReplaceKeywords holds
// them to sema's table), and the words the statements' options and
// clauses are written with.
var keywords = setOf(
	// Table 7-2's statements.
	"ALLOCATE", "ALLOC", "BEGIN", "CALL", "CLOSE", "DECLARE", "DCL", "DELETE", "DO", "ELSE",
	"END", "ENTRY", "FORMAT", "FREE", "GET", "GO", "GOTO", "IF", "LEAVE", "ON", "OPEN",
	"OTHERWISE", "PROCEDURE", "PROC", "PUT", "READ", "RETURN", "REVERT", "REWRITE", "SELECT",
	"SIGNAL", "STOP", "WHEN", "WRITE",

	// Table 7-3's attributes.
	"ALIGNED", "ANY", "AREA", "AUTOMATIC", "AUTO", "BASED", "BINARY", "BIN", "BIT", "BUILTIN",
	"CHARACTER", "CHAR", "CONTROLLED", "CTL", "DECIMAL", "DEC", "DEFINED", "DEF", "DIRECT",
	"ENVIRONMENT", "ENV", "EXTERNAL", "EXT", "FILE", "FIXED", "FLOAT", "GLOBALDEF",
	"GLOBALREF", "INITIAL", "INIT", "INPUT", "INTERNAL", "INT", "KEYED", "LABEL", "LIKE",
	"OFFSET", "OPTIONS", "OUTPUT", "PICTURE", "PIC", "POINTER", "PTR", "POSITION", "POS",
	"PRINT", "READONLY", "RECORD", "RETURNS", "SEQUENTIAL", "SEQ", "STATIC", "STREAM",
	"UNION", "UPDATE", "VALUE", "VARIABLE", "VARYING", "VAR",

	// The statements' option and clause words.
	"THEN", "TO", "BY", "WHILE", "UNTIL", "REPEAT", "REFER", "LIST", "EDIT", "SKIP", "PAGE",
	"LINE", "COLUMN", "TAB", "STRING", "INTO", "FROM", "KEY", "KEYTO", "KEYFROM", "SET", "IN",
	"TITLE", "LINESIZE", "PAGESIZE", "MAIN", "RECURSIVE",
)

// setOf is a set of words.
func setOf(words ...string) map[string]bool {
	set := make(map[string]bool, len(words))

	for _, w := range words {
		set[w] = true
	}

	return set
}

// Keyword reports whether %REPLACE refuses to replace a word, given in
// capitals (for sema's test).
func Keyword(word string) bool {
	return keywords[word]
}
