package codegen

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/picture"
	"github.com/tucats/govax/internal/pli/source"
)

// The program sections the code goes in. $CODE is the instructions,
// shareable and not writable; $PDATA the constant data beside them, read
// only as well. A PL/I program's AUTOMATIC variables are in each block's
// stack frame; its STATIC ones are in the sections statics.go writes.
const (
	codePsect  = "$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG"
	pdataPsect = "$PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG"
)

// Generate writes the program's MACRO-32 into w, after the header the
// driver wrote: $DSCDEF if a routine has descriptors, the STATIC variables'
// sections (statics.go), then each routine's storage map, constant data,
// and code, with the source's lines as
// comments before the code they start, and .END naming the main procedure.
// source is every line the preprocessor read, in the order read, which it
// writes; joined says the compilation is of several files joined by +.
//
// A routine's code is a macgen.Code list, which /OPTIMIZE hands to the
// instruction passes (opts.Improve); Generate checks the list (a label
// defined twice, a branch to none) and panics on a fault, which the driver
// reports as COMPILERBUG.
func Generate(w *macgen.Writer, prog *ir.Program, source []*source.Line, joined bool, opts Options) {
	var names macgen.Names

	lines := newSourceLines(source, joined, prog)
	gens := make([]*routineGen, len(prog.Routines))

	for i, r := range prog.Routines {
		g := newRoutineGen(r, &names, lines)
		g.opts = opts
		g.generate()

		// A routine longer than a branch reaches has its long jumps made
		// JMPs, before the instruction passes choose short branches from
		// what they find in reach (macgen.Far).
		macgen.Far(&g.code)

		if opts.Improve != nil {
			opts.Improve(&g.code)
		}

		if err := g.code.Check(); err != nil {
			panic(fmt.Sprintf("codegen: %s: %v", r.Name, err))
		}

		gens[i] = g
	}

	if hasDescriptors(prog) {
		w.Statement("", "$DSCDEF", "", "descriptor codes, DSC$K_")
	}

	// The STATIC variables' sections come first; $PDATA's size so far
	// keeps each routine's data after them aligned.
	writeOutsideMap(w, prog, &names)
	pdata := writeStatics(w, prog, &names)
	main := ""

	if opts.Debug {
		for _, g := range gens {
			if fileBlock(g.r) != nil {
				w.Blank()
				g.writeFileTable(w, prog)

				break
			}
		}
	}

	for _, g := range gens {
		w.Blank()
		g.writeMap(w)

		if opts.Debug {
			g.writeTable(w, prog)
		}
		pdata = g.writeData(w, pdata)

		w.Blank()
		w.Statement("", ".PSECT", codePsect, "")
		w.AddLines(g.head...)
		w.Statement("", ".ENTRY", g.r.Name+","+g.mask(), "")

		if g.r.Underflow {
			// OPTIONS(UNDERFLOW): the PSW's FU, which CALLS cleared, so
			// that a floating underflow traps (15.1.4).
			w.Statement("", "BISPSW", "#^X40", "FU: floating underflow traps")
		}

		g.code.Write(w)

		if g.r.Main && main == "" {
			main = g.r.Name
		}
	}

	w.AddLines(lines.rest()...)
	w.Blank()
	w.Statement("", ".END", main, "")
}

// Options are the code generator's choices.
type Options struct {
	// Improve, when it isn't nil, is run on each routine's instructions
	// before they are written: /OPTIMIZE's instruction passes (package
	// opt's Improve). It is a function value because opt imports codegen's
	// neighbours, and the driver, not codegen, knows whether to optimize.
	Improve func(*macgen.Code)

	// Optimize is /OPTIMIZE: the code generator may choose the shorter
	// forms that only /OPTIMIZE uses, so that /NOOPTIMIZE's output stays as
	// it was (Decision 7 of docs/planning/PHASE-131 - PLI optimizer.md).
	Optimize bool

	// Debug is /DEBUG with SYMBOLS: each routine's storage map is followed
	// by its part of the debugger's table (debugtable.go).
	Debug bool
}

// hasDescriptors reports whether any routine has a descriptor among its
// data, whose codes $DSCDEF defines.
func hasDescriptors(prog *ir.Program) bool {
	for _, r := range prog.Routines {
		for _, d := range r.Data {
			if d.Kind == ir.DescriptorDatum {
				return true
			}
		}
	}

	return false
}

// writeMap writes the routine's storage map, a comment table of its
// frame's slots and its STATIC variables (a structure's members under it,
// with their places), then each slot's symbol defined as its displacement
// from FP (SQUARES.I = -4), which the code names it by: MOVL
// #1,SQUARES.I(FP).
func (g *routineGen) writeMap(w *macgen.Writer) {
	what := "an external procedure"

	switch {
	case g.r.Main:
		what = "the main procedure"
	case g.r.OnUnit:
		what = "an ON-unit"
	case g.r.Begin:
		what = "a begin block"
	case g.r.Parent != nil:
		what = "an internal procedure"
	}

	slots := g.slots()

	frame := "no frame"
	if len(slots) > 0 {
		frame = fmt.Sprintf("a frame of %d bytes below FP", g.frame)
	}

	w.Comment(fmt.Sprintf("Storage map for %s, %s: %s", g.r.Name, what, frame))

	// A row per slot, then per STATIC variable the block declares, each
	// structure's members under it.
	var rows [][]string

	for _, s := range slots {
		rows = append(rows, []string{s.Name, s.Note, strconv.Itoa(s.Offset) + "(FP)", g.slotSymbol(s)})
		rows = append(rows, memberRows(s.Sym)...)
	}

	// The register cells /OPTIMIZE keeps values in (Decision 9 of
	// docs/planning/PHASE-131 - PLI optimizer.md): where to look for them
	// in a debugger.
	for _, s := range g.r.Registers {
		where := register(s.Register)
		if s.Size == 8 {
			where += ":" + register(s.Register+1)
		}

		rows = append(rows, []string{s.Name, s.Note + ", kept in a register", where, ""})
	}

	for _, s := range g.r.Statics {
		rows = append(rows, []string{s.Name, s.Note, homeText(s), staticSymbol(g.module, s)})
		rows = append(rows, memberRows(s.Sym)...)
	}

	if len(rows) == 0 {
		return
	}

	mapRows(w, rows)

	if len(slots) == 0 {
		return
	}

	w.Comment("")

	for _, s := range slots {
		w.Assignment(g.slotSymbol(s), strconv.Itoa(s.Offset), s.Name+", "+s.Note)
	}
}

// writeData writes the routine's constant data in $PDATA, the longword
// items first (descriptors, PUT control blocks, binary and floating
// constants) and the
// byte strings after them, so the longwords are aligned. size is the
// section's size before the routine's data, and the size after is
// returned: a routine's data starts on a longword, by .ALIGN if the one
// before left the section short of one.
func (g *routineGen) writeData(w *macgen.Writer, size int) int {
	if len(g.r.Data) == 0 {
		return size
	}

	w.Blank()
	w.Statement("", ".PSECT", pdataPsect, "")

	if size%4 != 0 {
		w.Statement("", ".ALIGN", "LONG", "")
		size += 4 - size%4
	}

	longword := func(d *ir.Datum) bool {
		switch d.Kind {
		case ir.DescriptorDatum, ir.LongDatum, ir.FloatDatum, ir.FormatDatum:
			return true
		}

		return false
	}

	for _, first := range []bool{true, false} {
		for _, d := range g.r.Data {
			if longword(d) == first {
				g.writeDatum(w, d)
				size += d.Size()
			}
		}
	}

	return size
}

// writeDatum writes one datum, its label on a line of its own.
func (g *routineGen) writeDatum(w *macgen.Writer, d *ir.Datum) {
	label := g.names.Symbol(d.Name)

	switch d.Kind {
	case ir.TextDatum:
		pieces := macgen.ASCII(d.Text)
		shown := d.Text
		if len(shown) > 40 {
			shown = shown[:37] + "..."
		}

		w.LabelComment(label, "'"+strings.ReplaceAll(shown, "'", "''")+"'")

		for _, p := range pieces {
			w.Statement("", ".ASCII", p, "")
		}

	case ir.BitsDatum:
		writeBits(w, label, d.Text)

	case ir.PictureDatum:
		writePicture(w, label, d.Text)

	case ir.FormatDatum:
		g.writeFormat(w, label, d)

	case ir.PackedDatum:
		w.Label(label)
		w.Statement("", ".PACKED", packed(d.Value, d.Digits), fmt.Sprintf("FIXED DECIMAL(%d)", d.Digits))

	case ir.LongDatum:
		w.Label(label)
		w.Statement("", ".LONG", d.Value.String(), "")

	case ir.FloatDatum:
		w.Label(label)
		writeFloat(w, d.Format, d.Float)

	case ir.DescriptorDatum:
		g.writeDescriptor(w, label, d.Descriptor)
	}
}

// writeBits writes a bit-string constant as bytes, 16 to a .BYTE, its first
// bit the first byte's lowest (Phase 124's A.2), with the constant as PL/I
// writes it in the comment (cut if long).
func writeBits(w *macgen.Writer, label, bits string) {
	shown := bits
	if len(shown) > 40 {
		shown = shown[:37] + "..."
	}

	w.LabelComment(label, "'"+shown+"'B")

	var bytes []string

	for i := 0; i < len(bits); i += 8 {
		v := 0

		for k := i; k < min(i+8, len(bits)); k++ {
			if bits[k] == '1' {
				v |= 1 << (k - i)
			}
		}

		bytes = append(bytes, fmt.Sprintf("^X%02X", v))
	}

	for i := 0; i < len(bytes); i += 16 {
		w.Statement("", ".BYTE", strings.Join(bytes[i:min(i+16, len(bytes))], ","), "")
	}
}

// writePicture writes a picture's block for PLIGRTL's PLIG$PIC_
// routines (PLIRTL_PICTURE.MAR has the layout): its length, p, q, and
// flags, a role byte per character, and its EDITPC pattern, the picture in
// the comment.
func writePicture(w *macgen.Writer, label, text string) {
	p, err := picture.Parse(text)
	if err != nil {
		panic("codegen: a bad picture reached the code generator: " + err.Error())
	}

	signed := 0
	if p.Signed {
		signed = 1
	}

	w.LabelComment(label, "PICTURE '"+text+"'")
	w.Statement("", ".WORD", strconv.Itoa(p.Length), "its characters")
	w.Statement("", ".BYTE", fmt.Sprintf("%d,%d,%d,0,0,0", p.Precision, p.Scale, signed), "p, q, signed")

	hexBytes := func(b []byte, note string) {
		for i := 0; i < len(b); i += 16 {
			var items []string
			for _, c := range b[i:min(i+16, len(b))] {
				items = append(items, fmt.Sprintf("^X%02X", c))
			}

			w.Statement("", ".BYTE", strings.Join(items, ","), note)
			note = ""
		}
	}

	hexBytes(p.Roles, "each character's role")
	hexBytes(p.Pattern, "the EDITPC pattern")
}

// packed is a FIXED DECIMAL constant as .PACKED's operand: its digits,
// with leading zeros so there are as many as its precision, since .PACKED
// counts the digits written, and a sign if it is negative.
func packed(value *big.Int, n int) string {
	digits := new(strings.Builder)

	v := value.String()
	if strings.HasPrefix(v, "-") {
		digits.WriteByte('-')
		v = v[1:]
	}

	if n := n - len(v); n > 0 {
		digits.WriteString(strings.Repeat("0", n))
	}

	digits.WriteString(v)

	return digits.String()
}

// dtypeNames and classNames are the descriptor codes' names, as $DSCDEF
// defines them.
var (
	dtypeNames = map[ir.Dtype]string{
		ir.DtypeB: "DSC$K_DTYPE_B", ir.DtypeW: "DSC$K_DTYPE_W", ir.DtypeL: "DSC$K_DTYPE_L",
		ir.DtypeT: "DSC$K_DTYPE_T", ir.DtypeNU: "DSC$K_DTYPE_NU", ir.DtypeP: "DSC$K_DTYPE_P",
		ir.DtypeF: "DSC$K_DTYPE_F", ir.DtypeD: "DSC$K_DTYPE_D", ir.DtypeG: "DSC$K_DTYPE_G", ir.DtypeH: "DSC$K_DTYPE_H",
		ir.DtypeVU: "DSC$K_DTYPE_VU", ir.DtypeVT: "DSC$K_DTYPE_VT", ir.DtypeZ: "DSC$K_DTYPE_Z",
	}
	classNames = map[ir.Class]string{
		ir.ClassS: "DSC$K_CLASS_S", ir.ClassD: "DSC$K_CLASS_D", ir.ClassSD: "DSC$K_CLASS_SD",
		ir.ClassVS: "DSC$K_CLASS_VS", ir.ClassUBS: "DSC$K_CLASS_UBS", ir.ClassA: "DSC$K_CLASS_A",
	}
)

// writeDescriptor writes a descriptor: DSC$W_LENGTH, DSC$B_DTYPE,
// DSC$B_CLASS, DSC$A_POINTER, and for class SD DSC$B_SCALE, DSC$B_DIGITS,
// DSC$B_AFLAGS, and a reserved byte; for class UBS DSC$L_POS; for class A
// (an array, ir's lowerstar.go) the scale and digits, the flags
// FL_COEFF and FL_BOUNDS, the dimensions, the array's size, A0, the
// multipliers, and the bounds. A prototype's address is 0, filled in at
// each use from a copy in the frame, and so is a class A prototype's A0.
func (g *routineGen) writeDescriptor(w *macgen.Writer, label string, d *ir.Descriptor) {
	what := "a descriptor"
	if d.Points == nil {
		what = "a descriptor's prototype"
	}

	w.LabelComment(label, what)
	w.Statement("", ".WORD", strconv.Itoa(d.Length), "length")
	w.Statement("", ".BYTE", dtypeNames[d.Dtype]+","+classNames[d.Class], "")

	if d.Points != nil {
		w.Statement("", ".ADDRESS", g.names.Symbol(d.Points.Name), "")
	} else {
		w.Statement("", ".LONG", "0", "address: set at each use")
	}

	switch {
	case d.Class == ir.ClassSD && d.BinaryScale:
		// DSC$V_FL_BINSCALE, bit 3 of DSC$B_AFLAGS: a power of two.
		w.Statement("", ".BYTE", fmt.Sprintf("%d,%d,8,0", d.Scale, d.Digits), "scale, digits, binary scale")
	case d.Class == ir.ClassSD:
		w.Statement("", ".BYTE", fmt.Sprintf("%d,%d,0,0", d.Scale, d.Digits), "scale, digits")
	case d.Class == ir.ClassUBS:
		w.Statement("", ".LONG", strconv.Itoa(d.Pos), "the first bit's position")
	case d.Class == ir.ClassA:
		flags := 0xC0 // DSC$M_FL_COEFF and DSC$M_FL_BOUNDS
		if d.BinaryScale {
			flags |= 8
		}

		w.Statement("", ".BYTE", fmt.Sprintf("%d,%d,^X%X,%d", d.Scale, d.Digits, flags, len(d.Bounds)), "scale, digits, coefficients and bounds, dimensions")
		w.Statement("", ".LONG", strconv.Itoa(d.ArraySize), "the array's bytes")
		w.Statement("", ".LONG", "0", "A0, element (0, ...)'s address: set at each use")

		for _, b := range d.Bounds {
			w.Statement("", ".LONG", strconv.FormatInt(b.Upper-b.Lower+1, 10), "a multiplier: the dimension's extent")
		}

		for _, b := range d.Bounds {
			w.Statement("", ".LONG", fmt.Sprintf("%d,%d", b.Lower, b.Upper), "the dimension's bounds")
		}
	}
}

// formatKindNames are a compiled format list's entries' kinds, as the
// comment on each entry names them (sema's FormatKind).
var formatKindNames = []string{"the end", "A", "B", "COLUMN", "E", "F", "LINE", "P", "PAGE", "SKIP", "TAB", "X", "a group", "the group's end"}

// writeFormat writes a GET EDIT's or PUT EDIT's compiled format list
// (ir.FormatDatum): each entry its kind and flags, a B item's bits per
// digit, two arguments, and a P item's picture block's address or a
// group's distance to its end.
func (g *routineGen) writeFormat(w *macgen.Writer, label string, d *ir.Datum) {
	w.LabelComment(label, "a format list")

	for _, e := range d.Entries {
		w.Statement("", ".BYTE", fmt.Sprintf("%d,%d", e.Kind, e.Flags), formatKindNames[e.Kind])
		w.Statement("", ".WORD", strconv.Itoa(e.Base), "")
		w.Statement("", ".LONG", fmt.Sprintf("%d,%d", e.Args[0], e.Args[1]), "")

		if e.Picture != nil {
			w.Statement("", ".ADDRESS", g.names.Symbol(e.Picture.Name), "")
		} else {
			w.Statement("", ".LONG", strconv.Itoa(e.ToEnd), "")
		}
	}
}
