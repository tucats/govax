package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/vaxfloat"
)

// FLOAT (PHASE-123's A.8): each of lowering's Float and FloatMove
// statements is one of the VAX's floating instructions, its operands in
// memory, the letter after the operation its format's (F, D, G, H):
//
//	Float Add   ADDx3 add1,add2,sum, or ADDx2 add,sum when the sum is an operand
//	Float Sub   SUBx3 sub,min,dif (dif = min - sub), or SUBx2 sub,dif
//	Float Mul   MULx3 mulr,muld,prod, or MULx2 mulr,prod
//	Float Div   DIVx3 divr,divd,quo (quo = divd / divr), or DIVx2 divr,quo
//	Float Neg   MNEGx src,dst
//	FloatMove   MOVx src,dst, or CVTxy src,dst between formats
//	FloatCmp    CMPx src1,src2, then a signed branch
//
// None of them changes a general register, so an element's index is in a
// register only while its instruction's operands are read.

// floatOps are the Float operations' names, before the format's letter.
var floatOps = map[ir.OpKind]string{ir.Add: "ADD", ir.Sub: "SUB", ir.Mul: "MUL", ir.Div: "DIV"}

// float writes a Float statement.
func (g *routineGen) float(s *ir.Float) {
	letter := s.To.Format.String()

	if s.Kind == ir.Neg {
		ops := g.floatOperands(1, s.Left, s.To)
		g.free(ops...)
		g.emit("MNEG"+letter, "", ops[0].text, ops[1].text)

		return
	}

	name := floatOps[s.Kind] + letter

	// The two-operand form when the result is the left operand, or, for
	// the operations that commute, the right one.
	other := ir.Floating{}

	switch {
	case sameFloat(s.To, s.Left):
		other = s.Right
	case (s.Kind == ir.Add || s.Kind == ir.Mul) && sameFloat(s.To, s.Right):
		other = s.Left
	}

	if other != (ir.Floating{}) {
		ops := g.floatOperands(1, other, s.To)
		g.free(ops...)
		g.emit(name+"2", "", ops[0].text, ops[1].text)

		return
	}

	// The VAX takes the subtrahend and the divisor first.
	first, second := s.Left, s.Right
	if s.Kind == ir.Sub || s.Kind == ir.Div {
		first, second = s.Right, s.Left
	}

	ops := g.floatOperands(1, first, second, s.To)
	g.free(ops...)
	g.emit(name+"3", "", ops[0].text, ops[1].text, ops[2].text)
}

// floatMove writes a FloatMove: MOVx, or CVTxy between formats. Under
// /OPTIMIZE a zero moved is a clear of the target's bytes, which reads
// no constant from memory.
func (g *routineGen) floatMove(s *ir.FloatMove) {
	if s.From.Format == s.To.Format && g.floatZero(s.From) {
		to := g.place(g.fitMem(s.To.At, numRegisters), s.To.Size())
		g.free(to)
		g.emit(clears[s.To.Size()], "a floating zero", to.text)

		return
	}

	ops := g.floatOperands(1, s.From, s.To)
	g.free(ops...)

	if s.From.Format == s.To.Format {
		g.emit("MOV"+s.To.Format.String(), "", ops[0].text, ops[1].text)

		return
	}

	g.emit("CVT"+s.From.Format.String()+s.To.Format.String(), "", ops[0].text, ops[1].text)
}

// clears are the instructions that clear a floating value's bytes, by its
// size: a floating zero is all zero bits in every format.
var clears = map[int]string{4: "CLRL", 8: "CLRQ", 16: "CLRO"}

// compareFloat writes a FloatCmp's statements, then its CMPx, which sets N
// and Z as a signed comparison of the first with the second. Under
// /OPTIMIZE a comparison with zero is TSTx, which sets them the same way
// from its one operand.
func (g *routineGen) compareFloat(c *ir.FloatCmp) {
	for _, s := range c.Before {
		g.statement(s)
	}

	if g.floatZero(c.Right) {
		ops := g.floatOperands(0, c.Left)
		g.free(ops...)
		g.emit("TST"+c.Left.Format.String(), "", ops[0].text)

		return
	}

	ops := g.floatOperands(0, c.Left, c.Right)
	g.free(ops...)
	g.emit("CMP"+c.Left.Format.String(), "", ops[0].text, ops[1].text)
}

// floatOperands places floating operands for one instruction, as
// packedOperands does: an element's index in a register held until the
// operands are freed. The last written of them are operands the
// instruction writes; the others it reads, and under /OPTIMIZE one of
// those that is a constant the instruction itself can hold is written as
// a literal (floatLiteral).
func (g *routineGen) floatOperands(written int, fs ...ir.Floating) []operand {
	ops := make([]operand, len(fs))

	for i, f := range fs {
		if lit, ok := g.floatLiteral(f); ok && i < len(fs)-written {
			ops[i] = operand{text: lit, reg: -1}

			continue
		}

		ops[i] = g.place(g.fitMem(f.At, numRegisters-i), f.Size())
	}

	return ops
}

// floatConstant is the floating constant an operand is, under /OPTIMIZE:
// a datum of the operand's own format, read whole.
func (g *routineGen) floatConstant(f ir.Floating) (*ir.Datum, bool) {
	d := f.At.Datum
	if !g.opts.Optimize || d == nil || d.Kind != ir.FloatDatum || d.Format != f.Format || f.Complex ||
		f.At.Index != nil || f.At.Offset != 0 || f.At.Bit != nil {
		return nil, false
	}

	return d, true
}

// floatZero reports whether an operand is the constant zero, under
// /OPTIMIZE.
func (g *routineGen) floatZero(f ir.Floating) bool {
	d, ok := g.floatConstant(f)

	return ok && d.Float.IsZero()
}

// floatLiteral is a floating constant as a literal operand, under
// /OPTIMIZE, if the VAX has a short literal for it.
//
// A VAX instruction's operand can be a "short literal": six bits in the
// operand's own byte, which for a floating instruction stand for one of
// 64 values, the numbers (8+f)/16 times 2 to the e for f and e from 0 to
// 7: 0.5, 0.5625, ..., 1.0, 1.125, ..., 2.0, ..., 120.0. An operand
// written that way needs no constant in memory and no read of it. MACRO
// chooses the short literal by itself for a number that has one, so the
// operand is written as the number, #1.5. Every such value is a small
// multiple of 1/32, which a decimal fraction writes exactly, so MACRO's
// conversion of the text can't round it to anything else.
//
// (Zero has no short literal; floatMove and compareFloat use instructions
// that need none. Other constants stay in memory, written there in hex,
// since a decimal number's last bit could depend on the assembler that
// converts it.)
func (g *routineGen) floatLiteral(f ir.Floating) (string, bool) {
	d, ok := g.floatConstant(f)
	if !ok || d.Float.IsZero() {
		return "", false
	}

	if _, short := vaxfloat.FindShortLiteral(d.Float); !short {
		return "", false
	}

	text := strconv.FormatFloat(d.Float.Float64(), 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}

	return "#" + text, true
}

// sameFloat reports whether two floating operands are one place, known
// without an index.
func sameFloat(a, b ir.Floating) bool {
	return a.Format == b.Format && a.At.Index == nil && b.At.Index == nil &&
		a.At.Slot == b.At.Slot && a.At.Datum == b.At.Datum && a.At.Static == b.At.Static && a.At.Offset == b.At.Offset
}

// writeFloat writes a floating value of format f as longwords in hex, the
// format's bytes (ir.FloatBytes), the value as PL/I writes it in the
// comment (PHASE-119's Decision 15): .LONG ^X00004080 is F's 1.0.
func writeFloat(w interface {
	Statement(label, opcode, operands, comment string)
}, f vaxfloat.Format, v vaxfloat.Value) {
	b := ir.FloatBytes(f, v)
	words := make([]string, len(b)/4)

	for i := range words {
		n := uint32(b[4*i]) | uint32(b[4*i+1])<<8 | uint32(b[4*i+2])<<16 | uint32(b[4*i+3])<<24
		words[i] = fmt.Sprintf("^X%08X", n)
	}

	comment := fmt.Sprintf("%s_floating %s", f, v.Text('E', floatDigits(f)))
	w.Statement("", ".LONG", strings.Join(words, ","), comment)
}

// floatDigits is how many digits after the point a comment writes a value
// of format f with: enough to tell any two apart.
func floatDigits(f vaxfloat.Format) int {
	return (100*int(f.Precision())+331)/332 - 1
}
