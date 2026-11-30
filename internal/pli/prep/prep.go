package prep

import (
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
)

// Process obeys the % statements among a compilation's tokens (doc.go) and
// returns the tokens the parser reads, still ending with the EOF token.
// Messages go to messages.
func Process(tokens []lex.Token, messages *diag.List) []lex.Token {
	p := &preprocessor{tokens: tokens, messages: messages, replace: map[string][]lex.Token{}}

	return p.run()
}

// preprocessor is one pass over a compilation's tokens.
type preprocessor struct {
	tokens   []lex.Token
	messages *diag.List
	out      []lex.Token

	// replace is each name %REPLACE has replaced so far: the tokens it
	// stands for, each carrying its %REPLACE's position in From.
	replace map[string][]lex.Token
}

// run copies the tokens to the output, obeying % statements and putting
// each replaced name's tokens in its place.
func (p *preprocessor) run() []lex.Token {
	for i := 0; i < len(p.tokens); {
		t := p.tokens[i]

		switch {
		case t.Kind == lex.Percent && p.at(i+1).Is("REPLACE"):
			i = p.replaceStatement(i)
		case t.Kind == lex.Percent && p.at(i+1).Kind == lex.Ident:
			// Phase 122's statement, which the source pass reported.
			i = p.statementEnd(i)
		case t.Kind == lex.Ident && p.replace[t.Value] != nil:
			p.out = append(p.out, p.replaced(t)...)
			i++
		default:
			p.out = append(p.out, t)
			i++
		}
	}

	return p.out
}

// at is the token at index i, or the EOF token past the end.
func (p *preprocessor) at(i int) lex.Token {
	if i < len(p.tokens) {
		return p.tokens[i]
	}

	return p.tokens[len(p.tokens)-1]
}

// statementEnd is the index after the semicolon that ends the statement
// starting at i, or of the EOF token if none does.
func (p *preprocessor) statementEnd(i int) int {
	for ; i < len(p.tokens)-1; i++ {
		if p.tokens[i].Kind == lex.Semi {
			return i + 1
		}
	}

	return len(p.tokens) - 1
}

// replaceStatement reads the %REPLACE statement whose % is at index i and,
// if it is right, records its name's replacement. It returns the index
// after the statement.
func (p *preprocessor) replaceStatement(i int) int {
	percent := p.tokens[i]
	end := p.statementEnd(i)

	name := p.at(i + 2)

	j := i + 4

	var value []lex.Token

	if sign := p.at(j); sign.Kind == lex.Plus || sign.Kind == lex.Minus {
		value = append(value, sign)
		j++
	}

	constant := p.at(j)

	switch constant.Kind {
	case lex.Number, lex.Float, lex.String, lex.BitString:
	default:
		constant.Kind = lex.Bad
	}

	value = append(value, constant)

	switch {
	case name.Kind != lex.Ident || !p.at(i+3).Is("BY") || constant.Kind == lex.Bad ||
		p.at(j+1).Kind != lex.Semi || (len(value) == 2 && !arithmetic(constant)):
		p.messages.Report("REPLFORM", percent.Pos.Diag())
	case keywords[name.Value]:
		p.messages.Report("REPLKEYWORD", name.Pos.Diag(), name.Value)
	default:
		if len(value) == 2 {
			// A signed value is one operand: (-5).
			value = []lex.Token{
				{Kind: lex.LParen, Text: "(", Value: "("},
				value[0], value[1],
				{Kind: lex.RParen, Text: ")", Value: ")"},
			}
		}

		for k := range value {
			value[k].From = percent.Pos
		}

		p.replace[name.Value] = value
	}

	return end
}

// arithmetic reports whether a constant token is a number, the only kind
// a sign may come before.
func arithmetic(t lex.Token) bool {
	return t.Kind == lex.Number || t.Kind == lex.Float
}

// replaced is the tokens a replaced name's use stands for, each at the
// name's place in the source.
func (p *preprocessor) replaced(use lex.Token) []lex.Token {
	value := p.replace[use.Value]
	out := make([]lex.Token, len(value))

	for k, t := range value {
		t.Pos, t.Start, t.End = use.Pos, use.Start, use.End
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
