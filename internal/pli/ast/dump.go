package ast

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/source"
)

// Dump is the tree as text, for golden tests and for reading: a statement
// to a line, each with where it starts (line:column) and indented by its
// depth in groups, and every expression fully parenthesized, so the tree's
// grouping is plain:
//
//	1:1    PROCEDURE SQUARES OPTIONS(MAIN)
//	2:5      DECLARE
//	2:13       I FIXED BINARY(31)
//	3:5      DO I = 1 TO 5
//	4:9        PUT SKIP LIST(I, (I * I))
//	5:5      END
//	6:1    END SQUARES
func Dump(f *File) string {
	d := &dumper{}

	for _, s := range f.Outside {
		d.stmt(s, 0)
	}

	for _, b := range f.Procedures {
		d.block(b, 0)
	}

	return d.out.String()
}

// dumper builds a Dump.
type dumper struct {
	out strings.Builder
}

// line writes one line: the position (or - for none), the indentation, and
// the text.
func (d *dumper) line(pos source.Pos, depth int, text string) {
	where := "-"
	if pos.Line != nil {
		where = fmt.Sprintf("%d:%d", pos.Line.Number, pos.Column)
	}

	line := fmt.Sprintf("%-6s %s%s", where, strings.Repeat("  ", depth), text)
	d.out.WriteString(strings.TrimRight(line, " ") + "\n")
}

// block writes a procedure, its statements, and its END.
func (d *dumper) block(b *Block, depth int) {
	var text strings.Builder

	text.WriteString(prefixes(b.Prefixes))
	text.WriteString("PROCEDURE " + b.Label)

	if b.Params != nil {
		names := make([]string, len(b.Params))
		for i, p := range b.Params {
			names[i] = p.Name
		}

		text.WriteString(" (" + strings.Join(names, ", ") + ")")
	}

	if b.Options != nil {
		text.WriteString(" OPTIONS(" + attrs(b.Options) + ")")
	}

	if b.Returns != nil {
		text.WriteString(" RETURNS(" + attrs(b.Returns) + ")")
	}

	if b.Others != nil {
		text.WriteString(" " + attrs(b.Others))
	}

	d.line(b.Pos, depth, text.String())
	d.body(b.Body, b.End, depth)
}

// body writes a group's statements, one level deeper, then its END.
func (d *dumper) body(stmts []Stmt, end *End, depth int) {
	for _, s := range stmts {
		d.stmt(s, depth+1)
	}

	if end == nil {
		d.line(source.Pos{}, depth, "(no END)")

		return
	}

	text := "END"
	if end.Label != "" {
		text = end.Label + ": END"
	}

	if end.Name != "" {
		text += " " + end.Name
	}

	d.line(end.Pos, depth, text)
}

// stmt writes a statement and anything it holds.
func (d *dumper) stmt(s Stmt, depth int) {
	b := s.Base()
	lead := prefixes(b.Prefixes)

	if b.Label != "" {
		lead += b.Label + ": "
	}

	switch s := s.(type) {
	case *Assign:
		targets := make([]string, len(s.Targets))
		for i, t := range s.Targets {
			targets[i] = Expression(t)
		}

		d.line(b.Pos, depth, lead+strings.Join(targets, ", ")+" = "+Expression(s.Value))

	case *Declare:
		d.line(b.Pos, depth, lead+"DECLARE")

		for _, item := range s.Items {
			d.line(item.Pos, depth+1, declItem(item))
		}

	case *If:
		d.line(b.Pos, depth, lead+"IF "+Expression(s.Test)+" THEN")
		d.stmt(s.Then, depth+1)

		if s.Else != nil {
			d.line(source.Pos{}, depth, "ELSE")
			d.stmt(s.Else, depth+1)
		}

	case *Do:
		d.line(b.Pos, depth, lead+doHeader(s))
		d.body(s.Body, s.End, depth)

	case *Put:
		text := "PUT"

		for _, o := range s.Options {
			text += " " + putOption(o)
		}

		d.line(b.Pos, depth, lead+text)

	case *Return:
		text := "RETURN"
		if s.Value != nil {
			text += " " + parenthesized(s.Value)
		}

		d.line(b.Pos, depth, lead+text)

	case *Stop:
		d.line(b.Pos, depth, lead+"STOP")

	case *Null:
		d.line(b.Pos, depth, lead+"(null)")

	case *Pending:
		d.line(b.Pos, depth, lead+"PENDING "+s.Keyword)

		if s.Body != nil || s.End != nil {
			d.groupOf(s.Body, s.End, depth)
		}

	case *Bad:
		d.line(b.Pos, depth, lead+"BAD")

		if s.Body != nil || s.End != nil {
			d.groupOf(s.Body, s.End, depth)
		}
	}
}

// groupOf writes a pending or bad statement's group: its statements, and
// its END if it has one (a WHEN's action has none).
func (d *dumper) groupOf(stmts []Stmt, end *End, depth int) {
	if end == nil {
		for _, s := range stmts {
			d.stmt(s, depth+1)
		}

		return
	}

	d.body(stmts, end, depth)
}

// doHeader is a DO statement's text.
func doHeader(s *Do) string {
	text := "DO"

	switch s.Kind {
	case DoWhile:
		text += whileUntil(s.While, s.Until)

	case DoControlled:
		specs := make([]string, len(s.Specs))

		for i, spec := range s.Specs {
			t := Expression(spec.Start)

			to := ""
			if spec.To != nil {
				to = " TO " + Expression(spec.To)
			}

			by := ""
			if spec.By != nil {
				by = " BY " + Expression(spec.By)
			}

			if spec.ByBeforeTo {
				t += by + to
			} else {
				t += to + by
			}

			if spec.Repeat != nil {
				t += " REPEAT " + Expression(spec.Repeat)
			}

			specs[i] = t + whileUntil(spec.While, spec.Until)
		}

		text += " " + Expression(s.Var) + " = " + strings.Join(specs, ", ")
	}

	return text
}

// whileUntil is the WHILE and UNTIL clauses' text, each with a blank
// before it.
func whileUntil(while, until Expr) string {
	text := ""
	if while != nil {
		text += " WHILE " + parenthesized(while)
	}

	if until != nil {
		text += " UNTIL " + parenthesized(until)
	}

	return text
}

// parenthesized is an expression's text in parentheses, which an
// operation's text already has.
func parenthesized(e Expr) string {
	switch e.(type) {
	case *Infix, *Prefix:
		return Expression(e)
	}

	return "(" + Expression(e) + ")"
}

// putOption is a PUT option's text.
func putOption(o *PutOption) string {
	text := o.Name

	if o.Arg != nil {
		text += parenthesized(o.Arg)
	}

	if o.Items != nil {
		text += "(" + expressions(o.Items) + ")"
	}

	if o.Raw != "" {
		text += " [" + o.Raw + "]"
	}

	return text
}

// declItem is a declaration's text: its level, its name or factored list,
// its bounds, and its attributes.
func declItem(item *DeclItem) string {
	var text string

	if item.Level > 0 {
		text = fmt.Sprintf("%d ", item.Level)
	}

	if item.Name != nil {
		text += item.Name.Name
	} else {
		parts := make([]string, len(item.Factored))
		for i, f := range item.Factored {
			parts[i] = declItem(f)
		}

		text += "(" + strings.Join(parts, ", ") + ")"
	}

	if item.Dims != nil {
		bounds := make([]string, len(item.Dims))

		for i, b := range item.Dims {
			switch {
			case b.Star:
				bounds[i] = "*"
			case b.Lower != nil:
				bounds[i] = Expression(b.Lower) + ":" + Expression(b.Upper)
			default:
				bounds[i] = Expression(b.Upper)
			}
		}

		text += "(" + strings.Join(bounds, ", ") + ")"
	}

	if len(item.Attrs) > 0 {
		text += " " + attrs(item.Attrs)
	}

	return text
}

// attrs is a list of attributes' text, blank separated.
func attrs(list []*Attr) string {
	parts := make([]string, len(list))
	for i, a := range list {
		parts[i] = attr(a)
	}

	return strings.Join(parts, " ")
}

// attr is one attribute's text.
func attr(a *Attr) string {
	text := a.Name

	switch {
	case a.Initial != nil:
		items := make([]string, len(a.Initial))

		for i, item := range a.Initial {
			items[i] = initItem(item)
		}

		text += "(" + strings.Join(items, ", ") + ")"

	case a.Raw != "":
		text += "[" + a.Raw + "]"

	case a.Parens:
		text += "(" + expressions(a.Args) + ")"
	}

	if a.Then != nil {
		text += " " + Expression(a.Then)
	}

	return text
}

// initItem is an INITIAL item's text.
func initItem(item *InitItem) string {
	var b strings.Builder

	if item.Factor != nil {
		b.WriteString("(" + Expression(item.Factor) + ") ")
	}

	switch {
	case item.Star:
		b.WriteString("*")
	case item.Inner != nil:
		b.WriteString(initItem(item.Inner))
	default:
		b.WriteString(Expression(item.Value))
	}

	return b.String()
}

// prefixes is a statement's condition prefixes' text, as (SIZE): .
func prefixes(list []*Name) string {
	if len(list) == 0 {
		return ""
	}

	names := make([]string, len(list))
	for i, n := range list {
		names[i] = n.Name
	}

	return "(" + strings.Join(names, ", ") + "): "
}

// expressions is a list of expressions' text, comma separated.
func expressions(list []Expr) string {
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i] = Expression(e)
	}

	return strings.Join(parts, ", ")
}

// Expression is an expression's text, every operation in parentheses:
// (A + (B * C)).
func Expression(e Expr) string {
	switch e := e.(type) {
	case nil:
		return "?"
	case *Name:
		return e.Name
	case *Number:
		return e.Token.Value
	case *String:
		return e.Token.Text
	case *BitString:
		return e.Token.Text
	case *Prefix:
		return "(" + e.Op.String() + Expression(e.Operand) + ")"
	case *Infix:
		return "(" + Expression(e.Left) + " " + e.Op.String() + " " + Expression(e.Right) + ")"
	case *Apply:
		return Expression(e.Fn) + "(" + expressions(e.Args) + ")"
	case *Qualified:
		return Expression(e.Base) + "." + e.Field
	case *Locate:
		return Expression(e.Pointer) + "->" + Expression(e.Target)
	case *Star:
		return "*"
	case *DataDo:
		return "[" + e.Raw + "]"
	case *BadExpr:
		return "<bad " + e.Token.Text + ">"
	}

	return fmt.Sprintf("<%T>", e)
}
