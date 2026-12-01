package codegen

import (
	"fmt"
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
		ops := g.floatOperands(s.Left, s.To)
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
		ops := g.floatOperands(other, s.To)
		g.free(ops...)
		g.emit(name+"2", "", ops[0].text, ops[1].text)

		return
	}

	// The VAX takes the subtrahend and the divisor first.
	first, second := s.Left, s.Right
	if s.Kind == ir.Sub || s.Kind == ir.Div {
		first, second = s.Right, s.Left
	}

	ops := g.floatOperands(first, second, s.To)
	g.free(ops...)
	g.emit(name+"3", "", ops[0].text, ops[1].text, ops[2].text)
}

// floatMove writes a FloatMove: MOVx, or CVTxy between formats.
func (g *routineGen) floatMove(s *ir.FloatMove) {
	ops := g.floatOperands(s.From, s.To)
	g.free(ops...)

	if s.From.Format == s.To.Format {
		g.emit("MOV"+s.To.Format.String(), "", ops[0].text, ops[1].text)

		return
	}

	g.emit("CVT"+s.From.Format.String()+s.To.Format.String(), "", ops[0].text, ops[1].text)
}

// compareFloat writes a FloatCmp's statements, then its CMPx, which sets N
// and Z as a signed comparison of the first with the second.
func (g *routineGen) compareFloat(c *ir.FloatCmp) {
	for _, s := range c.Before {
		g.statement(s)
	}

	ops := g.floatOperands(c.Left, c.Right)
	g.free(ops...)
	g.emit("CMP"+c.Left.Format.String(), "", ops[0].text, ops[1].text)
}

// floatOperands places floating operands for one instruction, as
// packedOperands does: an element's index in a register held until the
// operands are freed.
func (g *routineGen) floatOperands(fs ...ir.Floating) []operand {
	ops := make([]operand, len(fs))

	for i, f := range fs {
		ops[i] = g.place(g.fitMem(f.At, numRegisters-i), f.Format.Size())
	}

	return ops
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
