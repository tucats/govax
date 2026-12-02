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

	if b.Kind == Begin {
		if b.Label != "" {
			text.WriteString(b.Label + ": ")
		}

		d.line(b.Pos, depth, text.String()+"BEGIN")
		d.body(b.Body, b.End, depth)

		return
	}

	text.WriteString("PROCEDURE " + b.Label)

	if b.Params != nil {
		text.WriteString(" (" + names(b.Params) + ")")
	}

	if b.Options != nil {
		text.WriteString(" OPTIONS(" + options(b.Options, ", ") + ")")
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
	lead := ""

	if b.Label != "" {
		lead = b.Label
		if b.LabelSubscript != nil {
			lead += "(" + Expression(b.LabelSubscript) + ")"
		}

		lead += ": "
	}

	switch s := s.(type) {
	case *Assign:
		targets := make([]string, len(s.Targets))
		for i, t := range s.Targets {
			targets[i] = Expression(t)
		}

		op := " = "
		if s.Op != 0 {
			op = " " + s.Op.String() + "= "
		}

		d.line(b.Pos, depth, lead+strings.Join(targets, ", ")+op+Expression(s.Value))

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

	case *BlockStmt:
		d.block(s.Block, depth)

	case *Put:
		d.line(b.Pos, depth, lead+"PUT "+options(s.Options, " "))

	case *Get:
		d.line(b.Pos, depth, lead+"GET "+options(s.Options, " "))

	case *Open:
		d.line(b.Pos, depth, lead+"OPEN "+options(s.Options, " "))

	case *Close:
		d.line(b.Pos, depth, lead+"CLOSE "+options(s.Options, " "))

	case *RecordIO:
		d.line(b.Pos, depth, lead+s.Keyword+" "+options(s.Options, " "))

	case *Select:
		if s.Subject != nil {
			d.line(b.Pos, depth, lead+"SELECT ("+Expression(s.Subject)+")")
		} else {
			d.line(b.Pos, depth, lead+"SELECT")
		}

		for _, w := range s.Whens {
			d.line(w.Pos, depth+1, "WHEN ("+expressions(w.Tests)+")")
			d.stmt(w.Action, depth+2)
		}

		if s.Otherwise != nil {
			d.line(s.Otherwise.Pos, depth+1, "OTHERWISE")
			d.stmt(s.Otherwise.Action, depth+2)
		}

		d.body(nil, s.End, depth)

	case *Entry:
		text := "ENTRY"

		if s.Params != nil {
			text += " (" + names(s.Params) + ")"
		}

		if s.Returns != nil {
			text += " RETURNS(" + attrs(s.Returns) + ")"
		}

		if s.Others != nil {
			text += " " + attrs(s.Others)
		}

		d.line(b.Pos, depth, lead+text)

	case *Call:
		d.line(b.Pos, depth, lead+"CALL "+Expression(s.Target))

	case *Goto:
		d.line(b.Pos, depth, lead+"GOTO "+Expression(s.Target))

	case *Leave:
		text := "LEAVE"
		if s.Iterate {
			text = "ITERATE"
		}

		if s.Target != nil {
			text += " " + Expression(s.Target)
		}

		d.line(b.Pos, depth, lead+text)

	case *Allocate:
		items := make([]string, 0, 1+len(s.Also))

		for _, item := range append([]*Allocate{s}, s.Also...) {
			text := Expression(item.Target)
			if item.Set != nil {
				text += " SET(" + Expression(item.Set) + ")"
			}

			items = append(items, text)
		}

		d.line(b.Pos, depth, lead+"ALLOCATE "+strings.Join(items, ", "))

	case *Free:
		d.line(b.Pos, depth, lead+"FREE "+expressions(append([]Expr{s.Target}, s.Also...)))

	case *On:
		d.line(b.Pos, depth, lead+"ON "+condition(s.Condition))

		if s.Unit != nil {
			d.stmt(s.Unit, depth+1)
		}

	case *Revert:
		d.line(b.Pos, depth, lead+"REVERT "+condition(s.Condition))

	case *Signal:
		d.line(b.Pos, depth, lead+"SIGNAL "+condition(s.Condition))

	case *Format:
		d.line(b.Pos, depth, lead+"FORMAT ("+formatList(s.Items)+")")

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

	case *Bad:
		d.line(b.Pos, depth, lead+"BAD")

		if s.Body != nil || s.End != nil {
			d.groupOf(s.Body, s.End, depth)
		}
	}
}

// groupOf writes a bad statement's group: its statements, and its END if
// it has one.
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
			specs[i] = doSpec(spec)
		}

		text += " " + Expression(s.Var) + " = " + strings.Join(specs, ", ")
	}

	return text
}

// doSpec is a controlled DO's specification's text.
func doSpec(spec *DoSpec) string {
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

	if spec.Thru != nil {
		thru := " UPTHRU "
		if spec.Down {
			thru = " DOWNTHRU "
		}

		t += thru + Expression(spec.Thru)
	}

	return t + whileUntil(spec.While, spec.Until)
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

// options is a list of I/O options' text, joined by sep.
func options(list []*Option, sep string) string {
	parts := make([]string, len(list))
	for i, o := range list {
		parts[i] = option(o)
	}

	return strings.Join(parts, sep)
}

// option is an I/O option's text: FILE(F), LIST(A, B), EDIT(A)(F(5)),
// ENVIRONMENT(APPEND, FILE_SIZE(10)).
func option(o *Option) string {
	text := o.Name

	switch {
	case o.Items != nil:
		text += "(" + expressions(o.Items) + ")"

		if o.Format != nil {
			text += "(" + formatList(o.Format) + ")"
		}

	case o.Options != nil:
		text += "(" + options(o.Options, ", ") + ")"

	case o.Parens:
		text += "(" + expressions(o.Args) + ")"
	}

	return text
}

// formatList is a format list's text.
func formatList(items []*FormatItem) string {
	parts := make([]string, len(items))

	for i, item := range items {
		text := ""
		if item.Factor != nil {
			text = "(" + Expression(item.Factor) + ") "
		}

		switch {
		case item.Group != nil:
			text += "(" + formatList(item.Group) + ")"
		case item.Picture != nil:
			text += item.Name + item.Picture.Token.Text
		default:
			text += item.Name

			if item.Parens {
				text += "(" + expressions(item.Args) + ")"
			}
		}

		parts[i] = text
	}

	return strings.Join(parts, ", ")
}

// condition is a condition name's text, as ENDFILE(F).
func condition(c *Condition) string {
	if c == nil {
		return "?"
	}

	if c.Arg != nil {
		return c.Name + "(" + Expression(c.Arg) + ")"
	}

	return c.Name
}

// names is a list of names, comma separated.
func names(list []*Name) string {
	parts := make([]string, len(list))
	for i, n := range list {
		parts[i] = n.Name
	}

	return strings.Join(parts, ", ")
}

// bounds is an array's bounds' text, in parentheses.
func bounds(dims []*Bound) string {
	parts := make([]string, len(dims))

	for i, b := range dims {
		switch {
		case b.Star:
			parts[i] = "*"
		case b.Lower != nil:
			parts[i] = Expression(b.Lower) + ":" + Expression(b.Upper)
		default:
			parts[i] = Expression(b.Upper)
		}
	}

	return "(" + strings.Join(parts, ", ") + ")"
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
		text += bounds(item.Dims)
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

	case a.Descriptors != nil:
		parts := make([]string, len(a.Descriptors))
		for i, d := range a.Descriptors {
			parts[i] = descriptor(d)
		}

		text += "(" + strings.Join(parts, ", ") + ")"

	case a.Options != nil:
		text += "(" + options(a.Options, ", ") + ")"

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

// descriptor is a parameter or returns descriptor's text.
func descriptor(d *Descriptor) string {
	var parts []string

	if d.Level > 0 {
		parts = append(parts, fmt.Sprint(d.Level))
	}

	if d.Dims != nil {
		parts = append(parts, bounds(d.Dims))
	}

	if len(d.Attrs) > 0 {
		parts = append(parts, attrs(d.Attrs))
	}

	return strings.Join(parts, " ")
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
	case *Omitted:
		return ""
	case *Refer:
		return Expression(e.Value) + " REFER(" + Expression(e.Object) + ")"
	case *DataDo:
		text := "(" + expressions(e.Items) + " DO " + Expression(e.Var) + " = "

		specs := make([]string, len(e.Specs))
		for i, spec := range e.Specs {
			specs[i] = doSpec(spec)
		}

		return text + strings.Join(specs, ", ") + ")"
	case *BadExpr:
		return "<bad " + e.Token.Text + ">"
	}

	return fmt.Sprintf("<%T>", e)
}

// BoundsText is an array's bounds as the dump writes them, in
// parentheses: (10), (0:9, *). Sema's attribute sets print with it.
func BoundsText(dims []*Bound) string { return bounds(dims) }

// OptionsText is a list of options as the dump writes them, comma
// separated: APPEND, FILE_SIZE(10).
func OptionsText(list []*Option) string { return options(list, ", ") }

// InitialText is an INITIAL list's items as the dump writes them, comma
// separated: (3) 0, *, 'A'.
func InitialText(items []*InitItem) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = initItem(item)
	}

	return strings.Join(parts, ", ")
}
