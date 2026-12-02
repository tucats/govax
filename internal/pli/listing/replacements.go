package listing

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// The preprocessor's replacements in the listing (/SHOW=EXPANSION and
// TRACE; the 1983 manual's Table 3-2's E and T). A token the preprocessor
// made carries its Origin: the %REPLACE, variable, or procedure that made
// it, and the Origin of the name that was replaced, if the preprocessor
// made that too (lex.Origin). The chain runs from the token back to the
// name the programmer wrote, so the listing can show each step:
//
//	    5   2        DO I = 1 TO W;
//	          T  W -> MAX - 1
//	          T  MAX -> 6
//	          E  DO I = 1 TO 6 - 1;
//
// (W a preprocessor variable whose value is 'MAX - 1', MAX a %REPLACE of 6.)
//
// A T line is one replacement, outermost first: the name, and the text it
// was replaced by, a name in that text that was replaced in turn shown by
// its name. The E line is the line's text as the parser reads it, every
// replacement made, its tokens separated by blanks (the source's own
// spacing is gone by then). Their layout is govax's: no figure of them
// survives.

// replacements are the E and T lines of each source line that has a
// replacement on it.
type replacements struct {
	// tokens are each line's tokens, in order, for the lines with a token
	// the preprocessor made.
	tokens map[*source.Line][]lex.Token
}

// newReplacements finds the lines with replacements among the tokens the
// parser reads.
func newReplacements(tokens []lex.Token) replacements {
	r := replacements{tokens: map[*source.Line][]lex.Token{}}
	made := map[*source.Line]bool{}

	for _, t := range tokens {
		if t.Kind == lex.EOF || t.Pos.Line == nil {
			continue
		}

		r.tokens[t.Pos.Line] = append(r.tokens[t.Pos.Line], t)

		if t.Origin != nil {
			made[t.Pos.Line] = true
		}
	}

	for line := range r.tokens {
		if !made[line] {
			delete(r.tokens, line)
		}
	}

	return r
}

// lines are a source line's T lines, if trace, and its E line, if
// expansion, each with prefix before it.
func (r replacements) lines(line *source.Line, trace, expansion bool, prefix func(string) string) []string {
	tokens, ok := r.tokens[line]
	if !ok {
		return nil
	}

	var out []string

	if trace {
		for _, step := range traceSteps(tokens) {
			out = append(out, prefix("T")+step)
		}
	}

	if expansion {
		texts := make([]string, len(tokens))
		for i, t := range tokens {
			texts[i] = t.Text
		}

		out = append(out, prefix("E")+joinTokens(texts))
	}

	return out
}

// traceSteps are the replacements a line's tokens show, each "NAME ->
// text", outermost first and, at each depth, in the order they appear.
func traceSteps(tokens []lex.Token) []string {
	// chain is a token's origins, outermost first.
	chain := func(t lex.Token) []*lex.Origin {
		var c []*lex.Origin
		for o := t.Origin; o != nil; o = o.Outer {
			c = append([]*lex.Origin{o}, c...)
		}

		return c
	}

	// The origins, in the order first met at each depth.
	var byDepth [][]*lex.Origin

	seen := map[*lex.Origin]bool{}

	for _, t := range tokens {
		for depth, o := range chain(t) {
			if seen[o] {
				continue
			}

			seen[o] = true

			for len(byDepth) <= depth {
				byDepth = append(byDepth, nil)
			}

			byDepth[depth] = append(byDepth[depth], o)
		}
	}

	var steps []string

	for depth, origins := range byDepth {
		for _, o := range origins {
			steps = append(steps, fmt.Sprintf("%s -> %s", o.Name, stepText(tokens, o, depth, chain)))
		}
	}

	return steps
}

// stepText is what the replacement o made: the text of the tokens it made
// itself, and for a run of tokens made by replacing a name in its text, that
// name.
func stepText(tokens []lex.Token, o *lex.Origin, depth int, chain func(lex.Token) []*lex.Origin) string {
	var (
		texts []string
		inner *lex.Origin
	)

	for _, t := range tokens {
		c := chain(t)
		if len(c) <= depth || c[depth] != o {
			inner = nil

			continue
		}

		if len(c) == depth+1 {
			texts = append(texts, t.Text)
			inner = nil

			continue
		}

		if c[depth+1] != inner {
			inner = c[depth+1]
			texts = append(texts, inner.Name)
		}
	}

	if len(texts) == 0 {
		return "(nothing)"
	}

	return joinTokens(texts)
}

// joinTokens is tokens' texts separated by blanks, but none before a comma,
// semicolon, or closing parenthesis, none after an opening one or before
// one that follows a name (LIST(I)), and none around a period or ->, as a
// program is usually written.
func joinTokens(texts []string) string {
	var b strings.Builder

	for i, text := range texts {
		if i > 0 {
			prev := texts[i-1]

			switch {
			case text == "," || text == ";" || text == ")" || text == "." || text == "->":
			case prev == "(" || prev == "." || prev == "->":
			case text == "(" && wordy(prev):
			default:
				b.WriteByte(' ')
			}
		}

		b.WriteString(text)
	}

	return b.String()
}

// wordy reports whether a token's text ends in a letter, digit, or one of
// the characters a name holds.
func wordy(text string) bool {
	if text == "" {
		return false
	}

	c := text[len(text)-1]

	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '$'
}
