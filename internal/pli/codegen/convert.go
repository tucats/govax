package codegen

import (
	"github.com/tucats/govax/internal/pli/ir"
)

// Conversions (PHASE-123's A.8; the IR's lowerconvert.go): each of
// lowering's conversion statements is one VAX instruction.
//
//	LongToPacked  CVTLP src, dst.len,dst   (changes R0 to R3)
//	PackedToLong  CVTPL src.len,src, dst   (changes R0 to R3)
//	LongToFloat   CVTLx src, dst           (rounding)
//	FloatToLong   CVTxL src, dst           (truncating toward zero)
//
// CVTLP and CVTPL use R0 to R3 for their work, so, as with the other packed
// instructions, nothing is kept in a register across one: a value computed
// into a register is read, with every operand, before any of them changes.

// longToPacked writes a LongToPacked: CVTLP.
func (g *routineGen) longToPacked(s *ir.LongToPacked) {
	from := g.operand(g.fitIn(s.From, numRegisters-1))
	to := g.place(g.fitMem(s.To.At, numRegisters-1), 1)
	g.free(from, to)
	g.uses(0, 1, 2, 3)
	g.emit("CVTLP", "", from.text, digits(s.To), to.text)
}

// packedToLong writes a PackedToLong: CVTPL.
func (g *routineGen) packedToLong(s *ir.PackedToLong) {
	ops := g.packedOperands(s.From)
	to := g.place(g.fitMem(s.To, numRegisters-1), int(ir.Long))
	g.free(ops[0], to)
	g.uses(0, 1, 2, 3)
	g.emit("CVTPL", "", digits(s.From), ops[0].text, to.text)
}

// longToFloat writes a LongToFloat: CVTLx.
func (g *routineGen) longToFloat(s *ir.LongToFloat) {
	from := g.operand(g.fitIn(s.From, numRegisters-1))
	to := g.place(g.fitMem(s.To.At, numRegisters-1), s.To.Format.Size())
	g.free(from, to)
	g.emit("CVTL"+s.To.Format.String(), "", from.text, to.text)
}

// floatToLong writes a FloatToLong: CVTxL.
func (g *routineGen) floatToLong(s *ir.FloatToLong) {
	ops := g.floatOperands(0, s.From)
	to := g.place(g.fitMem(s.To, numRegisters-1), int(ir.Long))
	g.free(ops[0], to)
	g.emit("CVT"+s.From.Format.String()+"L", "", ops[0].text, to.text)
}
