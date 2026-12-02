package sema

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/source"
)

// Dump is the analyzed program as text, for golden tests and for reading:
// each procedure's symbols with their types and frame places, then its
// statements a line each, as ast.Dump lays them out. In an expression a
// constant and an operation are followed by their type, so the derived
// types are plain; a variable's type is in the symbol table, and a
// declared name the subset doesn't compile shows its completed attribute
// set in brackets:
//
//	1:1    PROCEDURE SQUARES OPTIONS(MAIN) frame 4
//	2:13     I  FIXED BINARY(31)  at -4
//	3:5      DO I = 1:BIN(5) TO 5:BIN(5)
//	4:9        PUT SKIP(1) LIST(I, (I * I):BIN(31))
//	5:5      END
//	6:1    END SQUARES
func Dump(p *Program) string {
	d := &dumper{}

	if p.File != nil && len(p.File.Symbols) > 0 {
		d.line(source.Pos{}, 0, "FILE BLOCK")

		for _, sym := range p.File.Symbols {
			d.line(sym.Pos, 1, symbol(sym))
		}
	}

	for _, b := range p.Procedures {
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

// block writes a block at a depth: its heading, its symbols, its
// statements, the blocks nested in it, and its END.
func (d *dumper) block(b *Block, depth int) {
	heading := "PROCEDURE " + b.Name
	if b.Kind == BeginBlock {
		heading = strings.TrimSpace("BEGIN " + b.Name)
	}

	if b.OnUnit {
		heading = "ON-UNIT"
	}

	if b.Main {
		heading += " OPTIONS(MAIN)"
	}

	if b.Returns != nil {
		heading += " RETURNS(" + b.Returns.String() + ") " + [...]string{
			ResultInRegisters:         "in R0:R1",
			ResultByReference:         "by reference",
			ResultByVaryingDescriptor: "by class VS descriptor",
			ResultByDynamicDescriptor: "by class D descriptor",
		}[b.ResultBy]
	}

	d.line(b.Pos, depth, fmt.Sprintf("%s frame %d", heading, b.FrameSize))

	for _, sym := range b.Symbols {
		d.line(sym.Pos, depth+1, symbol(sym))
		d.members(sym, depth+2)
	}

	d.body(b.Body, depth+1)

	for _, inner := range b.Blocks {
		d.block(inner, depth+1)
	}

	d.line(b.EndPos, depth, strings.TrimSpace("END "+b.Name))
}

// members writes a structure's members, each at a depth of its own: its
// name, its type (or its completed set), its place from the major
// structure's start in bytes, or bytes and bits as +1.3, and an array's
// bounds, strides, and origin.
func (d *dumper) members(sym *Symbol, depth int) {
	if sym.Member == nil {
		return
	}

	for _, m := range sym.Member.Members {
		d.line(m.Pos, depth, member(m))
		d.members(m, depth+1)
	}
}

// member is a structure member's line.
func member(m *Symbol) string {
	text := fmt.Sprintf("%d %s", m.Member.Level, m.Name)

	switch {
	case m.broken:
		text += "  (broken)"
	case m.Array != nil:
		text += fmt.Sprintf("  %s %s  %s", m.Array, m.Type, layoutText(m.Array))
	default:
		text += "  " + m.Type.String()
	}

	if m.Member.Union {
		text += "  union"
	}

	if !m.broken || m.Member.Bits > 0 {
		text += "  +" + bitPlace(m.Member.Offset)

		// In a structure whose size is found at block entry, the place
		// is past the sized members before it (sized.go).
		if m.Member.After != nil {
			text += " after " + m.Member.After.Name
		}
	}

	if m.Member.Sized {
		// Its size, or a member's in it, is found at block entry.
		text += "  sized"
	}

	if m.Defaulted {
		text += "  defaulted"
	}

	if m.Initial != nil {
		text += "  INITIAL(" + InitialText(m.Initial) + ")"
	}

	if m.broken && m.Attributes != nil {
		text += "  [" + m.Attributes.String() + "]"
	}

	return text
}

// layoutText is an array's strides and origin as the dump writes them;
// an array whose bounds are computed at its block's entry, or a BASED one
// at each reference, says so, and
// gives a member's own dimensions' strides and origin, which are
// constants (0 for each computed dimension).
func layoutText(arr *Array) string {
	text := fmt.Sprintf("%s %s  origin %d", strideWord(arr), joinInts(arr.Strides), arr.Origin)

	when := "computed at entry"

	switch {
	case arr.AtReference:
		when = "computed at each reference"
	case arr.Owner != nil && arr.Owner.Home() == ControlledHome:
		when = "computed at ALLOCATE"
	case arr.Star && arr.Owner != nil:
		// An array of structures with * bounds, or a member of one.
		when = "the argument's"
		if arr.Computed == len(arr.Bounds) {
			return when
		}

		return when + ", then " + text
	}

	switch {
	case arr.Dynamic && arr.Computed == len(arr.Bounds):
		return when
	case arr.Dynamic:
		return when + ", then " + text
	}

	return text
}

// strideWord names an array's strides in the dump: "strides" in bytes,
// "bit strides" for a packed array of bit strings, whose origin counts
// bits too.
func strideWord(arr *Array) string {
	if arr.Bits {
		return "bit strides"
	}

	return "strides"
}

// bitPlace is a place in bits as the dump writes it: whole bytes as a
// number, else bytes and bits, 1.3.
func bitPlace(bits int64) string {
	if bits%8 == 0 {
		return fmt.Sprint(bits / 8)
	}

	return fmt.Sprintf("%d.%d", bits/8, bits%8)
}

// symbol is a symbol's line.
func symbol(sym *Symbol) string {
	var text string

	switch {
	case sym.Class == Label && sym.Subscripts != nil:
		subs := make([]string, len(sym.Subscripts))
		for i, n := range sym.Subscripts {
			subs[i] = fmt.Sprint(n)
		}

		text = sym.Name + "  label array (" + strings.Join(subs, ", ") + ")"
	case sym.Class != Variable:
		text = sym.Name + "  " + strings.TrimPrefix(strings.TrimPrefix(sym.describe(), "an "), "a ")
	case sym.Parameter:
		text = sym.Name + "  parameter"
	case sym.broken:
		text = sym.Name + "  (broken)"
	case sym.Array != nil:
		text = fmt.Sprintf("%s  %s %s  %s  %s",
			sym.Name, sym.Array, sym.Type, layoutText(sym.Array), sym.placeText())
	default:
		text = fmt.Sprintf("%s  %s  %s", sym.Name, sym.Type, sym.placeText())
	}

	for _, mark := range []struct {
		set  bool
		text string
	}{
		{sym.External, "external"}, {sym.Contextual, "contextual"},
		{sym.Implicit, "implicit"}, {sym.Defaulted, "defaulted"},
	} {
		if mark.set {
			text += "  " + mark.text
		}
	}

	if sym.Initial != nil {
		text += "  INITIAL(" + InitialText(sym.Initial) + ")"
	}

	// A declared name the subset doesn't compile shows its completed set
	// (or, if a conflict kept it from completion, the set as written).
	if sym.Attributes != nil && (sym.Class != Variable || sym.Parameter || sym.broken) {
		text += "  [" + sym.Attributes.String() + "]"
	}

	return text
}

// joinInts is numbers separated by commas: 20,2.
func joinInts(n []int64) string {
	parts := make([]string, len(n))
	for i, v := range n {
		parts[i] = fmt.Sprint(v)
	}

	return strings.Join(parts, ",")
}

// body writes statements at a depth.
func (d *dumper) body(stmts []Stmt, depth int) {
	for _, s := range stmts {
		d.stmt(s, depth)
	}
}

// stmt writes a statement and what it holds.
func (d *dumper) stmt(s Stmt, depth int) {
	base := s.Base()

	label := ""
	if base.Label != "" {
		label = base.Label + ": "
	}

	switch s := s.(type) {
	case *ArrayAssign:
		d.line(base.Pos, depth, label+loopText(s.Loop)+Expression(s.Target)+" = "+Expression(s.Value))
	case *Assign:
		names := make([]string, len(s.Targets))
		for i, t := range s.Targets {
			names[i] = Expression(t)
		}

		d.line(base.Pos, depth, label+strings.Join(names, ", ")+" = "+Expression(s.Value))
	case *If:
		d.line(base.Pos, depth, label+"IF "+Expression(s.Test)+" THEN")
		d.stmt(s.Then, depth+1)

		if s.Else != nil {
			d.line(source.Pos{}, depth, "ELSE")
			d.stmt(s.Else, depth+1)
		}
	case *Do:
		d.line(base.Pos, depth, label+doHeader(s))
		d.body(s.Body, depth+1)
		d.line(s.EndPos, depth, "END")
	case *Stream:
		d.line(base.Pos, depth, label+streamText(s))
	case *Open:
		d.line(base.Pos, depth, label+openText(s))
	case *Close:
		d.line(base.Pos, depth, label+"CLOSE FILE("+Expression(s.File)+")"+envText(s.EnvList))
	case *Record:
		d.line(base.Pos, depth, label+recordText(s))
	case *FileBuiltin:
		d.line(base.Pos, depth, label+fileBuiltinText(s))
	case *Return:
		text := "RETURN"
		if s.Value != nil {
			text += "(" + Expression(s.Value) + ")"
		}

		d.line(base.Pos, depth, label+text)
	case *Stop:
		d.line(base.Pos, depth, label+"STOP")
	case *Allocate:
		size := Expression(s.Size)
		if arr := s.Sym.Array; arr != nil && arr.Dynamic {
			size = "its elements' at its bounds now"
		}

		d.line(base.Pos, depth, label+"ALLOCATE "+s.Sym.Name+" SIZE("+size+") SET("+Expression(s.Set)+")")

		for _, more := range s.Also {
			d.stmt(more, depth+1)
		}
	case *Free:
		d.line(base.Pos, depth, label+"FREE "+s.Sym.Name+" AT("+Expression(s.Locator)+")")

		for _, more := range s.Also {
			d.stmt(more, depth+1)
		}
	case *EntryStmt:
		text := "ENTRY " + s.Entry.Name
		if names := paramNames(s.Entry.Params); names != "" {
			text += "(" + names + ")"
		}

		if s.Entry.Returns != nil {
			text += " RETURNS(" + s.Entry.Returns.String() + ")"
		}

		d.line(base.Pos, depth, label+text)
	case *Null:
		d.line(base.Pos, depth, label+"(null)")
	case *Call:
		text := "CALL " + s.Callee.Name()

		if len(s.Args) > 0 {
			text += "(" + argumentsText(s.Args) + ")"
		}

		d.line(base.Pos, depth, label+text)
	case *Begin:
		d.line(base.Pos, depth, label+"BEGIN")
		d.body(s.Block.Body, depth+1)
		d.line(s.Block.EndPos, depth, "END")
	case *On:
		d.line(base.Pos, depth, fmt.Sprintf("%sON %s CELL(%d) BEGIN", label, conditionText(s.Cond), s.Cell))
		d.body(s.Unit.Body, depth+1)
		d.line(s.Unit.EndPos, depth, "END")
	case *Resignal:
		d.line(base.Pos, depth, label+"CALL RESIGNAL")
	case *Revert:
		d.line(base.Pos, depth, label+"REVERT "+conditionText(s.Cond))
	case *Signal:
		d.line(base.Pos, depth, label+"SIGNAL "+conditionText(s.Cond))
	case *Goto:
		text := "GOTO "

		switch {
		case s.Label != "" && s.Block != nil:
			text += s.Label + " OUT OF THE BLOCK"
		case s.Label != "":
			text += s.Label
		case s.Array != nil:
			text += s.Array.Name + "(" + Expression(s.Index) + ")"
			if s.Block != nil {
				text += " OUT OF THE BLOCK"
			}
		default:
			text += Expression(s.Var)
		}

		d.line(base.Pos, depth, label+text)
	case *Select:
		if s.Value != nil {
			d.line(base.Pos, depth, label+"SELECT ("+Expression(s.Value)+")")
		} else {
			d.line(base.Pos, depth, label+"SELECT")
		}

		for _, w := range s.Whens {
			tests := make([]string, len(w.Tests))
			for i, t := range w.Tests {
				tests[i] = Expression(t)
			}

			d.line(source.Pos{}, depth+1, "WHEN ("+strings.Join(tests, ", ")+")")
			d.stmt(w.Action, depth+2)
		}

		if s.HasOtherwise {
			d.line(source.Pos{}, depth+1, "OTHERWISE")
			d.stmt(s.Otherwise, depth+2)
		}

		d.line(s.EndPos, depth, "END")
	case *Leave:
		text := "LEAVE"
		if s.Iterate {
			text = "ITERATE"
		}

		if s.Target.Label != "" {
			text += " " + s.Target.Label
		}

		d.line(base.Pos, depth, label+text)
	}
}

// doHeader is a DO statement's text.
func doHeader(s *Do) string {
	switch s.Kind {
	case DoWhile:
		text := "DO"
		if s.While != nil {
			text += " WHILE (" + Expression(s.While) + ")"
		}

		if s.Until != nil {
			text += " UNTIL (" + Expression(s.Until) + ")"
		}

		return text
	case DoControlled:
		specs := make([]string, len(s.Specs))
		for i, spec := range s.Specs {
			specs[i] = specText(spec)
		}

		return "DO " + Expression(s.Var) + " = " + strings.Join(specs, ", ")
	}

	return "DO"
}

// specText is a DO specification's text.
func specText(s *DoSpec) string {
	text := Expression(s.Start)

	if s.Repeat {
		text += " REPEAT " + Expression(s.Next)
	} else {
		to, by := "", ""

		if s.To != nil {
			to = " TO " + Expression(s.To)
		}

		if s.By != nil {
			by = " BY " + Expression(s.By)
		}

		if s.ByBeforeTo {
			to, by = by, to
		}

		text += to + by

		if s.Test != nil {
			text += " TEST " + Expression(s.Test)
		}

		if s.Thru != nil {
			text += " THRU " + Expression(s.Thru)
		}

		if s.Next != nil {
			text += " NEXT " + Expression(s.Next)
		}
	}

	if s.While != nil {
		text += " WHILE (" + Expression(s.While) + ")"
	}

	if s.Until != nil {
		text += " UNTIL (" + Expression(s.Until) + ")"
	}

	return text
}

// Expression is an expression as text: every operation parenthesized, and
// each constant and operation followed by its type.
func Expression(e Expr) string {
	switch e := e.(type) {
	case *Const:
		switch e.T.Kind {
		case Character, Picture:
			// Characters a terminal can't show (COLLATE's, HIGH's) are
			// written as Go writes them, in a quoted string.
			if strings.IndexFunc(e.Text, func(r rune) bool { return r < ' ' || r > '~' }) >= 0 {
				return fmt.Sprintf("%q", e.Text) + ":" + e.T.Short()
			}

			return "'" + strings.ReplaceAll(e.Text, "'", "''") + "':" + e.T.Short()
		case Bit:
			return "'" + e.Text + "'B"
		}

		return e.Literal() + ":" + e.T.Short()
	case *FileConst:
		return e.Sym.Name
	case *DataDo:
		items := e.Do.Body[0].(*StreamItems).Items
		parts := make([]string, len(items))

		for i, item := range items {
			parts[i] = Expression(item)
		}

		return "(" + strings.Join(parts, ", ") + " " + doHeader(e.Do) + ")"
	case *Ref:
		return locatorText(e.Locator) + e.Sym.QualifiedName()
	case *Elem:
		return locatorText(e.Locator) + e.Sym.QualifiedName() + subscriptsText(e)
	case *Unary:
		return "(" + e.Op.String() + Expression(e.Operand) + "):" + e.T.Short()
	case *Arith:
		return "(" + Expression(e.Left) + " " + e.Op.String() + " " + Expression(e.Right) + "):" + e.T.Short()
	case *Power:
		return "(" + Expression(e.Base) + " ** " + Expression(e.Exponent) + "):" + e.T.Short()
	case *BuiltinCall:
		args := make([]string, len(e.Args))
		for i, x := range e.Args {
			args[i] = Expression(x)
		}

		return e.Fn.String() + "(" + strings.Join(args, ", ") + "):" + e.T.Short()
	case *Held:
		return heldName(e.Part) + ":" + e.T.Short()
	case *CondConst:
		return e.Sym.Name + ":CONDITION"
	case *ArrayReduce:
		return e.Fn + "(" + loopText(e.Loop) + Expression(e.Result) + "):" + e.T.Short()
	case *FuncCall:
		return e.Callee.Name() + "(" + argumentsText(e.Args) + "):" + e.T.Short()
	case *EntryConst:
		return e.Callee.Name() + ":ENTRY"
	case *Relocate:
		name := "OFFSET"
		if e.T.Kind == PointerValue {
			name = "POINTER"
		}

		return name + "(" + Expression(e.Of) + ", " + Expression(e.Area) + ")"
	case *Shared:
		return "once(" + Expression(e.Of) + ")"
	case *Pair:
		return "(" + Expression(e.Re) + ", " + Expression(e.Im) + "):" + e.T.Short()
	case *Part:
		if e.Imag {
			return "IMAG(" + Expression(e.Of) + ")"
		}

		return "REAL(" + Expression(e.Of) + ")"
	case *Placed:
		return "placed:" + e.T.Short()
	case *ComplexOp:
		args := make([]string, len(e.Args))
		for i, x := range e.Args {
			args[i] = Expression(x)
		}

		return complexOpNames[e.Op] + "(" + strings.Join(args, ", ") + "):" + e.T.Short()
	case *Convert:
		return "cvt(" + Expression(e.Operand) + "):" + e.T.Short()
	case *Unspec:
		return "UNSPEC(" + Expression(e.Of) + "):" + e.T.Short()
	case *LabelConst:
		if e.Block != nil {
			return e.Name + ":LABEL OF AN OUTER BLOCK"
		}

		return e.Name + ":LABEL"
	case *LabelElement:
		return e.Array.Name + "(" + Expression(e.Index) + "):LABEL"
	case *StringOf:
		return "STRING(" + Expression(e.Of) + "):" + e.T.Short()
	case *Compare:
		return "(" + Expression(e.Left) + " " + e.Op.String() + " " + Expression(e.Right) + ")"
	case *Logical:
		text := "(" + Expression(e.Left) + " " + e.Op.String() + " " + Expression(e.Right) + ")"
		if e.T != bit1 {
			text += ":" + e.T.Short()
		}

		return text
	case *Concat:
		return "(" + Expression(e.Left) + " || " + Expression(e.Right) + "):" + e.T.Short()
	case *Substr:
		text := "SUBSTR(" + Expression(e.String) + ", " + Expression(e.Start)
		if e.Length != nil {
			text += ", " + Expression(e.Length)
		}

		return text + "):" + e.T.Short()
	case *StringLength:
		return "LENGTH(" + Expression(e.Of) + "):" + e.Type().Short()
	}

	return "?"
}

// argumentsText is a call's arguments as text, each marked with how it
// goes, unless by reference: a dummy, by value, or by descriptor.
func argumentsText(args []*Argument) string {
	texts := make([]string, len(args))

	for i, arg := range args {
		if arg.Omitted {
			texts[i] = "omitted"

			continue
		}

		texts[i] = Expression(arg.Value)

		switch {
		case arg.ByValue:
			texts[i] = "value " + texts[i]
		case arg.ByDesc && arg.ByRef:
			texts[i] = "descriptor " + texts[i]
		case arg.ByDesc:
			texts[i] = "descriptor dummy " + texts[i]
		case !arg.ByRef:
			texts[i] = "dummy " + texts[i]
		}
	}

	return strings.Join(texts, ", ")
}

// paramNames is a list of parameters' names, for a dump.
func paramNames(params []*Symbol) string {
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = p.Name
	}

	return strings.Join(names, ", ")
}

// locatorText is a based reference's locator as text, "P->"; "" for none.
func locatorText(q Expr) string {
	if q == nil {
		return ""
	}

	return Expression(q) + "->"
}

// envText is an ENVIRONMENT list as the dump shows it: each option, its
// number, and its value.
func envText(list []EnvValue) string {
	if len(list) == 0 {
		return ""
	}

	parts := make([]string, len(list))

	for i, v := range list {
		text := v.Name + "#" + strconv.Itoa(v.Code)

		switch {
		case v.Var != nil:
			text += "(" + Expression(v.Var) + ")"
		case v.Value != nil:
			text += "(" + Expression(v.Value) + ")"
		case v.Text != "":
			text += "('" + v.Text + "')"
		default:
			text += "(" + strconv.FormatInt(v.Int, 10) + ")"
		}

		parts[i] = text
	}

	return " ENV(" + strings.Join(parts, ", ") + ")"
}

// conditionText is a condition as the dump shows it: its name, then its
// file or its value in parentheses.
func conditionText(c *Condition) string {
	switch {
	case c.File != nil:
		return c.Name + "(" + c.File.Name + ")"
	case c.FileVar != nil:
		return c.Name + "(" + Expression(c.FileVar) + ")"
	case c.Value != nil:
		return c.Name + "(" + Expression(c.Value) + ")"
	}

	return c.Name
}

// streamText is a GET or PUT statement as the dump writes it.
func streamText(s *Stream) string {
	text := map[bool]string{true: "GET", false: "PUT"}[s.Get]

	if s.File != nil {
		text += " FILE(" + Expression(s.File) + ")"
	}

	if s.String != nil {
		text += " STRING(" + Expression(s.String) + ")"
	}

	if s.Page {
		text += " PAGE"
	}

	if s.Line != nil {
		text += " LINE(" + Expression(s.Line) + ")"
	}

	if s.Skip != nil {
		text += " SKIP(" + Expression(s.Skip) + ")"
	}

	if s.Options != 0 || s.Prompt != nil {
		text += fmt.Sprintf(" OPTIONS(%#x", s.Options)
		if s.Prompt != nil {
			text += ", PROMPT(" + Expression(s.Prompt) + ")"
		}

		text += ")"
	}

	if s.Mode != NoItems {
		items := make([]string, len(s.Items))
		for i, item := range s.Items {
			items[i] = Expression(item)
		}

		text += map[StreamMode]string{ListMode: " LIST(", EditMode: " EDIT(", DataMode: " DATA("}[s.Mode] + strings.Join(items, ", ") + ")"

		if s.Mode == EditMode {
			text += "(" + formatText(s.Format) + ")"
		}

		if s.Mode == DataMode {
			text += " NAMES(" + dataNamesText(s.Names) + ")"
		}
	}

	return text
}

// dataNamesText is a DATA statement's name table as the dump writes it:
// each name, an asterisk for each subscript, IN.PRICE.RETAIL, X(*,*).
func dataNamesText(names []*DataName) string {
	parts := make([]string, len(names))

	for i, n := range names {
		parts[i] = n.Name
		if n.Dims > 0 {
			parts[i] += "(" + strings.TrimSuffix(strings.Repeat("*,", n.Dims), ",") + ")"
		}
	}

	return strings.Join(parts, ", ")
}

// openText is an OPEN statement as the dump writes it.
func openText(s *Open) string {
	text := fmt.Sprintf("OPEN FILE(%s) ATTRIBUTES(%#x)", Expression(s.File), s.Attrs)

	if s.Title != nil {
		text += " TITLE(" + Expression(s.Title) + ")"
	}

	if s.LineSize != nil {
		text += " LINESIZE(" + Expression(s.LineSize) + ")"
	}

	if s.PageSize != nil {
		text += " PAGESIZE(" + Expression(s.PageSize) + ")"
	}

	if s.Env != 0 {
		text += fmt.Sprintf(" ENV(%#x", s.Env)
		if s.DefaultName != nil {
			text += ", " + Expression(s.DefaultName)
		}

		text += ")"
	}

	return text + envText(s.EnvList)
}

// formatText is a format list as the dump writes it.
func formatText(items []*FormatItem) string {
	parts := make([]string, len(items))

	for i, f := range items {
		text := f.Name
		if f.Kind == FormatGroup {
			text = "(" + formatText(f.Group) + ")"
		}

		if f.Kind == FormatP {
			text = "P'" + f.Picture.Picture + "'"
		}

		if len(f.Args) > 0 {
			args := make([]string, len(f.Args))
			for j, a := range f.Args {
				args[j] = Expression(a)
			}

			text += "(" + strings.Join(args, ",") + ")"
		}

		if f.Factor != nil {
			text = "(" + Expression(f.Factor) + ") " + text
		}

		parts[i] = text
	}

	return strings.Join(parts, ", ")
}

// heldName is a Held part's name: a DO's limit, step, or start, SELECT's
// subject, or an array loop's index or accumulator ($i1, $a1, numbered
// within its loop).
func heldName(p HeldPart) string {
	switch {
	case p >= HeldIndex:
		k := int(p-HeldIndex) % arrayParts
		if k < maxIndexes {
			return fmt.Sprintf("$i%d", k+1)
		}

		return fmt.Sprintf("$a%d", k-maxIndexes+1)
	case p >= HeldSubscript:
		return fmt.Sprintf("$sub%d", p-HeldSubscript+1)
	}

	return [...]string{"$limit", "$step", "$start", "$select"}[p]
}

// loopText is an array loop's text: "for n dimension(s) of SYM: ".
func loopText(l *ArrayLoop) string {
	return fmt.Sprintf("for %d dimension(s) of %s: ", len(l.Dims), l.Sym.Name)
}
