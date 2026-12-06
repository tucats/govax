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

	// Marks are each line's marks for the listing, Marks[i] Lines[i]'s,
	// and Controls the listing control statements obeyed, in order
	// (listing.go).
	Marks    []Mark
	Controls []Control
}

// Options are what a compilation's preprocessing needs besides its files.
type Options struct {
	// Opener reads %INCLUDE files; with none, a %INCLUDE of a file is
	// fatal.
	Opener source.Opener

	// Compiled is when the compilation happened: what DATE() and TIME()
	// return. Tests fix it.
	Compiled time.Time

	// Variant is /VARIANT's value, what VARIANT() returns: "" without
	// the qualifier or without a value (the 1983 manual's 3.2).
	Variant string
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

	return &Output{
		Tokens:   p.out,
		Lines:    p.files.lines,
		Marks:    p.files.marks(p.files.lines),
		Controls: p.controls,
	}
}

// preprocessor is one pass over a compilation.
type preprocessor struct {
	in       *input
	messages *diag.List
	out      []lex.Token
	compiled time.Time
	variant  string

	// files is the compilation's own input, which in is but while a
	// procedure runs: what LINE() asks, and what a fatal message stops.
	files *input

	// users counts the user's own messages by severity, for ERROR(),
	// WARN(), and INFORM(); controls are the listing control statements
	// obeyed (diagnostics.go).
	users    [diag.Fatal + 1]int
	controls []Control

	// replace is each name %REPLACE has replaced so far.
	replace map[string]replacement

	// globals are the variables declared outside procedures, and scope
	// the variables known where the text is being read: globals, or the
	// parameters and variables of the procedure running.
	globals, scope *scope

	// procedures are the preprocessor procedures defined so far, by name
	// (procedure.go). proc is the one running, nil outside one; calls is
	// how many are in progress, the first of them outermost; steps is how
	// many statements procedures have run. runaway is set when a limit is
	// reached, so that every call in progress ends quietly, and exhausted
	// when it was the limit on statements, so that none runs again.
	procedures         map[string]*procedure
	proc, outermost    *procedure
	calls, steps       int
	runaway, exhausted bool

	// stepLimit is maxSteps, but for tests.
	stepLimit int

	// groups are the %DO groups open, the innermost last; labels are the
	// preprocessor labels met so far, each where it was first met
	// (control.go).
	groups []*group
	labels map[string]source.Pos
}

// newPreprocessor makes the preprocessor of a compilation of files.
func newPreprocessor(files []*source.File, opts Options, messages *diag.List) *preprocessor {
	globals := newScope()
	in := newInput(files, opts.Opener, messages)

	return &preprocessor{
		in:         in,
		files:      in,
		messages:   messages,
		compiled:   opts.Compiled,
		variant:    opts.Variant,
		replace:    map[string]replacement{},
		globals:    globals,
		scope:      globals,
		labels:     map[string]source.Pos{},
		procedures: map[string]*procedure{},
		stepLimit:  maxSteps,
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
			p.unclosed()
			p.out = append(p.out, t)

			return

		case t.Kind == lex.Percent:
			p.statement(t)

		case p.replaceable(t):
			p.out = append(p.out, p.expand(t)...)

		default:
			p.out = append(p.out, t)
		}
	}
}

// statement obeys the % statement whose % is percent (control.go's obey):
// %; is the null statement (20.2.3.2), which does nothing.
func (p *preprocessor) statement(percent lex.Token) {
	keyword := p.in.next()

	switch keyword.Kind {
	case lex.Semi:
		return

	case lex.Ident:
		p.obey(percent, keyword, plain)

		return
	}

	// A % before anything else is left for the parser.
	p.out = append(p.out, percent)
	p.in.unread(keyword)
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
	case p.variable(name.Value) != nil || p.procedures[name.Value] != nil:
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

	// IBM's words govax takes (PLI-MANUAL.md's extensions): attributes, a
	// statement, a clause, and DO's words.
	"UNALIGNED", "UNAL", "NONVARYING", "NONVAR", "ITERATE", "OTHER", "UPTHRU", "DOWNTHRU",
	"CONDITION", "COND", "COMPLEX", "CPLX", "REAL",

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
