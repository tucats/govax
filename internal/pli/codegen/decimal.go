package codegen

import (
	"github.com/tucats/govax/internal/pli/ir"
)

// Packed decimal (PHASE-123's A.8): each of lowering's Decimal and Shift
// statements is one of the VAX's packed instructions, each operand a length
// in digits (an immediate) and the address of its first byte. Lowering has
// lined the operands' scales up, so the instructions see integers.
//
//	Decimal Add  ADDP6 add.len,add, add2.len,add2, sum.len,sum
//	             ADDP4 add.len,add, sum.len,sum when the sum is the left operand
//	Decimal Sub  SUBP6 sub.len,sub, min.len,min, dif.len,dif (dif = min - sub)
//	             SUBP4 when the difference is the minuend
//	Decimal Mul  MULP  mulr.len,mulr, muld.len,muld, prod.len,prod
//	Decimal Div  DIVP  divr.len,divr, divd.len,divd, quo.len,quo (quo = divd / divr)
//	Shift        ASHP  count, src.len,src, round, dst.len,dst (round 0: truncate;
//	             5 for ROUND, half away from zero)
//	             MOVP  len,src,dst for a copy of one length
//	DecimalCmp   CMPP3 len,src1,src2, or CMPP4 for two lengths, then a signed branch
//
// The packed instructions use R0 to R3 (ADDP4, SUBP4, ASHP, MOVP, CMPP) or R0
// to R5 (the six-operand ones, MULP, DIVP) for their work, so nothing is
// kept in a register across one; an element's index is in a register only
// while its instruction's operands are read, which the VAX does before it
// changes any register.

// decimal writes a Decimal statement.
func (g *routineGen) decimal(s *ir.Decimal) {
	if (s.Kind == ir.Add || s.Kind == ir.Sub) && samePacked(s.To, s.Left) {
		ops := g.packedOperands(s.Right, s.To)
		g.free(ops...)
		g.clobber(0, 1, 2, 3)

		name := map[ir.OpKind]string{ir.Add: "ADDP4", ir.Sub: "SUBP4"}[s.Kind]
		g.emit(name, "", digits(s.Right), ops[0].text, digits(s.To), ops[1].text)

		return
	}

	// The VAX takes the subtrahend and the divisor first.
	first, second := s.Left, s.Right
	if s.Kind == ir.Sub || s.Kind == ir.Div {
		first, second = s.Right, s.Left
	}

	ops := g.packedOperands(first, second, s.To)
	g.free(ops...)
	g.clobber(0, 1, 2, 3, 4, 5)

	name := map[ir.OpKind]string{ir.Add: "ADDP6", ir.Sub: "SUBP6", ir.Mul: "MULP", ir.Div: "DIVP"}[s.Kind]
	g.emit(name, "", digits(first), ops[0].text, digits(second), ops[1].text, digits(s.To), ops[2].text)
}

// shift writes a Shift statement: MOVP for a copy, else ASHP.
func (g *routineGen) shift(s *ir.Shift) {
	ops := g.packedOperands(s.From, s.To)
	g.free(ops...)
	g.clobber(0, 1, 2, 3)

	if s.Count == 0 && s.From.Digits == s.To.Digits {
		g.emit("MOVP", "", digits(s.From), ops[0].text, ops[1].text)

		return
	}

	round := "#0"
	if s.Round {
		round = "#5"
	}

	g.emit("ASHP", "", immediate(int64(s.Count)), digits(s.From), ops[0].text, round, digits(s.To), ops[1].text)
}

// compareDecimal writes a DecimalCmp's statements, then its CMPP3 or CMPP4,
// which sets N and Z as a signed comparison of the first with the second.
func (g *routineGen) compareDecimal(c *ir.DecimalCmp) {
	for _, s := range c.Before {
		g.statement(s)
	}

	ops := g.packedOperands(c.Left, c.Right)
	g.free(ops...)
	g.clobber(0, 1, 2, 3)

	if c.Left.Digits == c.Right.Digits {
		g.emit("CMPP3", "", digits(c.Left), ops[0].text, ops[1].text)

		return
	}

	g.emit("CMPP4", "", digits(c.Left), ops[0].text, digits(c.Right), ops[1].text)
}

// packedOperands places packed operands for one instruction: each a byte
// address, an element's index in a register held until the operands are
// freed, so each later one has fewer to compute its index in (at). (A
// conversion, which places one of these and then its other side, has
// room for both whatever the first holds.)
func (g *routineGen) packedOperands(ps ...ir.Packed) []operand {
	ops := make([]operand, len(ps))

	for i, p := range ps {
		ops[i] = g.at(p.At, 1, len(ps)-1-i)
	}

	return ops
}

// digits is a packed operand's length operand, its digits: #5.
func digits(p ir.Packed) string {
	return immediate(int64(p.Digits))
}

// samePacked reports whether two packed operands are one place of one
// length, known without an index.
func samePacked(a, b ir.Packed) bool {
	return a.Digits == b.Digits && a.At.Index == nil && b.At.Index == nil &&
		a.At.Slot == b.At.Slot && a.At.Datum == b.At.Datum && a.At.Static == b.At.Static && a.At.Offset == b.At.Offset
}
