package lex

import (
	"fmt"
	"strings"
)

// Dump is the tokens as text, one to a line, for golden tests and for
// reading: where each starts (line:column), its kind, its text, and what
// it means where that isn't plain from the text, and for a token the
// preprocessor made each step of its origin, innermost first.
//
//	3:5    identifier  do  DO
//	3:8    identifier  I
//	3:10   =
//	3:12   number      1  p=1 q=0
func Dump(tokens []Token) string {
	var out strings.Builder

	for _, t := range tokens {
		var b strings.Builder

		where := "-"
		if t.Pos.Line != nil {
			where = fmt.Sprintf("%d:%d", t.Pos.Line.Number, t.Pos.Column)
		}

		fmt.Fprintf(&b, "%-6s %-12s", where, t.Kind)

		if t.Kind != EOF && t.Text != t.Kind.String() {
			fmt.Fprintf(&b, " %s", t.Text)
		}

		switch t.Kind {
		case Ident:
			if t.Value != t.Text {
				fmt.Fprintf(&b, "  %s", t.Value)
			}
		case Number, BinaryNumber:
			fmt.Fprintf(&b, "  p=%d q=%d", t.Precision, t.Scale)
		case Float:
			fmt.Fprintf(&b, "  p=%d", t.Precision)
		case String:
			fmt.Fprintf(&b, "  %q", t.Value)
		case BitString:
			fmt.Fprintf(&b, "  B%d %s", t.Base, t.Value)
		}

		if t.Replicated {
			fmt.Fprintf(&b, " x%d", t.Repeat)
		}

		for o := t.Origin; o != nil; o = o.Outer {
			fmt.Fprintf(&b, "  (%s %s at %d:%d)", o.Maker, o.Name, o.At.Line.Number, o.At.Column)
		}

		out.WriteString(strings.TrimRight(b.String(), " ") + "\n")
	}

	return out.String()
}
