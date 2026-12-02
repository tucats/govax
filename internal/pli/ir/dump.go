package ir

import (
	"fmt"
	"strings"
)

// Dump is the program as text, for golden tests and for reading: each
// routine's slots and data, then its blocks with their statements and
// terminators:
//
//	routine SQUARES main frame 12
//	  slot  I    -4   4  FIXED BINARY(31)
//	  slot  $D1  -16  12 a LIST item's descriptor
//	  datum $K1  control SKIP(1)
//	B1:
//	  ; line 1
//	  ; line 3
//	  assign I = 1.L
//	  jump B2
//
// A packed decimal operand is its place, .P, and its digits: $P1.P6.
// A value's width follows it as .B, .W, or .L; an operation's is always
// .L. A place is a slot's or datum's name, with +n for an offset.
func Dump(p *Program) string {
	var b strings.Builder

	for _, v := range p.Values {
		fmt.Fprintf(&b, "value  %s == %d\n", v.Name, v.Value)
	}

	for _, s := range p.Statics {
		fmt.Fprintf(&b, "static %s  %s  %d bytes  %s\n", s.Label(), strings.TrimSpace(s.Home.String()+" "+s.Psect), s.Size, s.Note)

		for _, piece := range s.Pieces {
			fmt.Fprintf(&b, "  +%d  %s\n", piece.Offset, piece)
		}
	}

	for _, r := range p.Routines {
		dumpRoutine(&b, r)
	}

	return b.String()
}

// dumpRoutine writes one routine.
func dumpRoutine(b *strings.Builder, r *Routine) {
	heading := "routine " + r.Name
	if r.Main {
		heading += " main"
	}

	if r.Underflow {
		heading += " underflow"
	}

	fmt.Fprintf(b, "%s frame %d\n", heading, r.FrameSize)

	for _, e := range r.Entries {
		fmt.Fprintf(b, "  entry %s at %s\n", e.Name, e.First.Name)
	}

	for _, s := range r.Slots {
		fmt.Fprintf(b, "  slot  %-6s %-5d %-3d %s\n", s.Name, s.Offset, s.Size, s.Note)
	}

	for _, d := range r.Data {
		fmt.Fprintf(b, "  datum %-6s %s\n", d.Name, datum(d))
	}

	for _, block := range r.Blocks {
		label := block.Name + ":"
		if block.Note != "" {
			label += "  ; " + block.Note
		}

		b.WriteString(label + "\n")

		for _, s := range block.Stmts {
			b.WriteString("  " + Statement(s) + "\n")
		}

		if block.End != nil {
			b.WriteString("  " + terminator(block.End) + "\n")
		}
	}
}

// datum is a datum's contents as the dump shows them.
func datum(d *Datum) string {
	switch d.Kind {
	case TextDatum:
		return fmt.Sprintf("text %q", d.Text)
	case BitsDatum:
		return fmt.Sprintf("bits '%s'B", d.Text)
	case PictureDatum:
		return fmt.Sprintf("picture '%s'", d.Text)
	case FormatDatum:
		parts := make([]string, len(d.Entries))
		for i, e := range d.Entries {
			parts[i] = formatEntryText(e)
		}

		return "format " + strings.Join(parts, " ")
	case PackedDatum:
		return fmt.Sprintf("packed %s digits %d", d.Value, d.Digits)
	case LongDatum:
		return fmt.Sprintf("long %s", d.Value)
	case DescriptorDatum:
		return descriptor(d.Descriptor)
	case FloatDatum:
		return fmt.Sprintf("float %s %s", d.Format, d.Spelling)
	}

	return "?"
}

// descriptor is a descriptor as the dump shows it: its class, type,
// length, a class SD one's digits and scale ("binary" for a power of
// two), and what it points at.
func descriptor(d *Descriptor) string {
	class := map[Class]string{ClassS: "S", ClassSD: "SD", ClassUBS: "UBS", ClassVS: "VS"}[d.Class]

	text := fmt.Sprintf("descriptor %s %s length %d", class, d.Dtype, d.Length)
	if d.Class == ClassSD {
		text += fmt.Sprintf(" digits %d scale %d", d.Digits, d.Scale)
		if d.BinaryScale {
			text += " binary"
		}
	}

	if d.Class == ClassUBS && d.Pos != 0 {
		text += fmt.Sprintf(" pos %d", d.Pos)
	}

	if d.Points != nil {
		return text + " -> " + d.Points.Name
	}

	return text + " (prototype)"
}

// Statement is a statement as the dump writes it.
func Statement(s Stmt) string {
	switch s := s.(type) {
	case *Line:
		if s.Pos.Line == nil {
			return "; line ?"
		}

		if depth := s.Pos.Line.Depth(); depth > 0 {
			return fmt.Sprintf("; line %d.%d", depth, s.Pos.Line.Number)
		}

		return fmt.Sprintf("; line %d", s.Pos.Line.Number)
	case *Assign:
		return fmt.Sprintf("assign %s = %s", mem(s.To), value(s.Value))
	case *Move:
		return fmt.Sprintf("move %s = %s", text(s.To), text(s.From))
	case *Fill:
		return fmt.Sprintf("fill %s %d bytes = %d", mem(s.To), s.Length, s.Byte)
	case *SaveSP:
		return fmt.Sprintf("savesp %s", mem(s.To))
	case *SetHandler:
		return "sethandler " + s.Routine
	case *SetLabel:
		if s.Routine != nil {
			return fmt.Sprintf("setlabel %s = %s.%s in %s", mem(s.To), s.Routine.Name, s.Block.Name, value(s.Frame))
		}

		return fmt.Sprintf("setlabel %s = %s", mem(s.To), s.Block.Name)
	case *SetEntry:
		link := "0"
		if s.Link != nil {
			link = value(s.Link)
		}

		return fmt.Sprintf("setentry %s = %s, link %s", mem(s.To), s.Routine, link)
	case *RestoreSP:
		return fmt.Sprintf("restoresp %s", mem(s.From))
	case *StackAlloc:
		return fmt.Sprintf("stackalloc %s = %s bytes", mem(s.To), value(s.Size))
	case *Call:
		args := make([]string, len(s.Args))
		for i, a := range s.Args {
			args[i] = value(a)
		}

		if s.Link != nil {
			args = append(args, "link "+value(s.Link))
		}

		routine := s.Routine
		if s.Via != nil {
			routine = "@" + mem(*s.Via)
		}

		if s.Result != nil {
			what := ""
			if s.Quad {
				what = "quad "
			}

			return fmt.Sprintf("call %s%s = %s(%s)", what, mem(*s.Result), routine, strings.Join(args, ", "))
		}

		return fmt.Sprintf("call %s(%s)", routine, strings.Join(args, ", "))
	case *Insert:
		return fmt.Sprintf("insert %s:%s = %s", mem(s.To), value(s.Size), value(s.Value))
	case *Decimal:
		return fmt.Sprintf("packed %s = %s(%s, %s)", packed(s.To), s.Kind, packed(s.Left), packed(s.Right))
	case *Shift:
		rounded := ""
		if s.Round {
			rounded = " rounded"
		}

		switch {
		case s.Count > 0:
			return fmt.Sprintf("shift %s = %s << %d%s", packed(s.To), packed(s.From), s.Count, rounded)
		case s.Count < 0:
			return fmt.Sprintf("shift %s = %s >> %d%s", packed(s.To), packed(s.From), -s.Count, rounded)
		}

		return fmt.Sprintf("shift %s = %s", packed(s.To), packed(s.From))
	case *MathCall:
		args := make([]string, len(s.Args))
		for i, a := range s.Args {
			args[i] = floating(a)
		}

		if s.Long != nil {
			args = append(args, mem(*s.Long)+".L")
		}

		return fmt.Sprintf("float %s = %s(%s)", floating(s.To), s.Routine, strings.Join(args, ", "))
	case *When:
		text := fmt.Sprintf("when %s {%s}", condition(s.If), statementList(s.Then))
		if len(s.Else) > 0 {
			text += fmt.Sprintf(" else {%s}", statementList(s.Else))
		}

		return text
	case *Float:
		if s.Kind == Neg {
			return fmt.Sprintf("float %s = neg(%s)", floating(s.To), floating(s.Left))
		}

		return fmt.Sprintf("float %s = %s(%s, %s)", floating(s.To), s.Kind, floating(s.Left), floating(s.Right))
	case *FloatMove:
		return fmt.Sprintf("float %s = %s", floating(s.To), floating(s.From))
	case *Power:
		exponent := floating(s.Real)
		if s.Integer != nil {
			exponent = value(s.Integer)
		}

		return fmt.Sprintf("float %s = %s(%s, %s)", floating(s.To), s.Routine, floating(s.Base), exponent)
	case *LongToPacked:
		return fmt.Sprintf("packed %s = cvt(%s)", packed(s.To), value(s.From))
	case *PackedToLong:
		return fmt.Sprintf("assign %s = cvt(%s)", mem(s.To), packed(s.From))
	case *LongToFloat:
		return fmt.Sprintf("float %s = cvt(%s)", floating(s.To), value(s.From))
	case *FloatToLong:
		return fmt.Sprintf("assign %s = cvt(%s)", mem(s.To), floating(s.From))
	}

	return "?"
}

// packed is a packed decimal operand: its place, then .P and its digits.
func packed(p Packed) string {
	return fmt.Sprintf("%s.P%d", mem(p.At), p.Digits)
}

// floating is a floating operand: its place, then its format's letter.
func floating(f Floating) string {
	if f.Complex {
		return fmt.Sprintf("%s.C%s", mem(f.At), f.Format)
	}

	return fmt.Sprintf("%s.%s", mem(f.At), f.Format)
}

// terminator is a terminator as the dump writes it.
func terminator(t Terminator) string {
	switch t := t.(type) {
	case *Jump:
		return "jump " + t.To.Name
	case *Branch:
		return fmt.Sprintf("branch %s %s %s", condition(t.If), t.Then.Name, t.Else.Name)
	case *Return:
		if t.Result != nil {
			return "return quad " + mem(*t.Result)
		}

		return "return " + value(t.Status)
	case *NoReturn:
		return "noreturn"
	case *Switch:
		names := make([]string, len(t.Targets))
		for i, b := range t.Targets {
			names[i] = b.Name
		}

		return fmt.Sprintf("switch %s from %d [%s] else %s", value(t.Index), t.Low, strings.Join(names, " "), t.Default.Name)
	case *JumpVia:
		return "jumpvia " + mem(t.At)
	}

	return "?"
}

// mem is a place: its slot's or datum's name, and its offset; @ before a
// slot that holds the place's address.
func mem(m Mem) string {
	name := "?"

	switch {
	case m.Slot != nil && m.Frame != nil:
		name = m.Slot.Routine.Name + "." + m.Slot.Name + "(" + value(m.Frame) + ")"
		if m.Deferred {
			name = "@" + name
		}
	case m.Slot != nil && m.Deferred:
		name = "@" + m.Slot.Name
	case m.Slot != nil:
		name = m.Slot.Name
	case m.Datum != nil:
		name = m.Datum.Name
	case m.Static != nil:
		name = m.Static.Label()
	}

	if m.Offset != 0 {
		name += fmt.Sprintf("%+d", m.Offset)
	}

	if m.Index != nil {
		name += fmt.Sprintf("[%s*%d]", value(m.Index), m.Scale)
	}

	if m.Bit != nil {
		name += fmt.Sprintf("{bit %s}", value(m.Bit))
	}

	return name
}

// text is a character string: its place and length.
func text(t Text) string {
	if t.Len != nil {
		return fmt.Sprintf("%s(%s<=%d)", mem(t.At), value(t.Len), t.Length)
	}

	return fmt.Sprintf("%s(%d)", mem(t.At), t.Length)
}

// widthNames are the widths' suffixes.
var widthNames = map[Width]string{Byte: "B", Word: "W", Long: "L"}

// value is a value tree.
func value(v Value) string {
	switch v := v.(type) {
	case *Const:
		return fmt.Sprintf("%d.%s", v.Value, widthNames[v.W])
	case *Load:
		return fmt.Sprintf("%s.%s", mem(v.From), widthNames[v.W])
	case *Symbolic:
		return fmt.Sprintf("#%s.%s", v.Name, widthNames[v.W])
	case *Arg:
		return fmt.Sprintf("arg%d", v.N)
	case *Register:
		switch v.N {
		case FP:
			return "FP"
		case AP:
			return "AP"
		}

		return fmt.Sprintf("R%d", v.N)
	case *Addr:
		return "addr(" + mem(v.Of) + ")"
	case *GlobalAddr:
		return "addr(" + v.Name + ")"
	case *CodeAddr:
		return "addr(" + v.Routine.Name + "." + v.Block.Name + ")"
	case *Op:
		if v.Right == nil {
			return fmt.Sprintf("%s(%s)", v.Kind, value(v.Left))
		}

		return fmt.Sprintf("%s(%s, %s)", v.Kind, value(v.Left), value(v.Right))
	case *Wide:
		return fmt.Sprintf("%s(%s, %s, %d)", v.Kind, value(v.Left), value(v.Right), v.Shift)
	case *Convert:
		return fmt.Sprintf("cvt.%s(%s)", widthNames[v.To], value(v.From))
	case *Field:
		if v.Signed {
			return fmt.Sprintf("sfield(%s:%s)", mem(v.At), value(v.Size))
		}

		return fmt.Sprintf("field(%s:%s)", mem(v.At), value(v.Size))
	case *BitOrder:
		return fmt.Sprintf("order(%s, %s)", value(v.Left), value(v.Right))
	}

	return "?"
}

// statementList is statements as the dump writes them, one after another.
func statementList(stmts []Stmt) string {
	parts := make([]string, len(stmts))
	for i, s := range stmts {
		parts[i] = Statement(s)
	}

	return strings.Join(parts, "; ")
}

// statements are a condition's own statements, in braces before it; "" if
// it has none.
func statements(stmts []Stmt) string {
	if len(stmts) == 0 {
		return ""
	}

	parts := make([]string, len(stmts))
	for i, s := range stmts {
		parts[i] = Statement(s)
	}

	return "{" + strings.Join(parts, "; ") + "} "
}

// condition is a condition tree.
func condition(c Cond) string {
	switch c := c.(type) {
	case *Cmp:
		return fmt.Sprintf("%s%s(%s, %s)", statements(c.Before), c.Rel, value(c.Left), value(c.Right))
	case *TextCmp:
		return fmt.Sprintf("%s%s.text(%s, %s)", statements(c.Before), c.Rel, text(c.Left), text(c.Right))
	case *DecimalCmp:
		before := ""

		if len(c.Before) > 0 {
			parts := make([]string, len(c.Before))
			for i, s := range c.Before {
				parts[i] = Statement(s)
			}

			before = "{" + strings.Join(parts, "; ") + "} "
		}

		return fmt.Sprintf("%s%s.dec(%s, %s)", before, c.Rel, packed(c.Left), packed(c.Right))
	case *FloatCmp:
		return fmt.Sprintf("%s%s.float(%s, %s)", statements(c.Before), c.Rel, floating(c.Left), floating(c.Right))
	case *And:
		return fmt.Sprintf("and(%s, %s)", condition(c.Left), condition(c.Right))
	case *Or:
		return fmt.Sprintf("or(%s, %s)", condition(c.Left), condition(c.Right))
	case *Not:
		return fmt.Sprintf("not(%s)", condition(c.Of))
	}

	return "?"
}

// formatEntryNames are the format entries' kinds as the dump writes them.
var formatEntryNames = []string{"end", "A", "B", "COLUMN", "E", "F", "LINE", "P", "PAGE", "SKIP", "TAB", "X", "(", ")"}

// formatEntryText is a format entry as the dump writes it: its kind, then
// each argument, a constant or $n for the argument vector's n-th value.
func formatEntryText(e FormatEntry) string {
	text := formatEntryNames[e.Kind]
	if e.Kind == 2 && e.Base > 1 {
		text += fmt.Sprint(e.Base)
	}

	var args []string

	for i, f := range []struct{ given, vector int }{{FormatArg1, FormatArg1Vector}, {FormatArg2, FormatArg2Vector}} {
		switch {
		case e.Flags&f.vector != 0:
			args = append(args, fmt.Sprintf("$%d", e.Args[i]))
		case e.Flags&f.given != 0:
			args = append(args, fmt.Sprint(e.Args[i]))
		}
	}

	if e.Picture != nil {
		args = append(args, e.Picture.Name)
	}

	if len(args) > 0 {
		text += "<" + strings.Join(args, ",") + ">"
	}

	return text
}
