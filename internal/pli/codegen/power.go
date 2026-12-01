package codegen

import (
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Exponentiation (PHASE-123's A.6; the IR's lowerpower.go): a Power is a
// call of an OTS$ routine with its arguments by value, pushed last first,
// then the result moved from the registers it comes back in:
//
//	PUSHL   n                 the exponent: a longword, or a floating value as the base
//	MOVQ    X,-(SP)           the base: PUSHL for F, MOVQ for D and G, MOVO for H
//	CALLS   #3,G^OTS$POWDJ    the count is of longwords
//	MOVQ    R0,Y              MOVL for F, MOVO (R0 to R3) for H
//
// The moves copy bits: a floating MOV would fault on a reserved operand,
// which the routine leaves in R0 only when a handler continued from its
// condition.

// moves are the instructions that copy a floating format's bytes.
var moves = map[int]string{4: "MOVL", 8: "MOVQ", 16: "MOVO"}

// power writes a Power.
func (g *routineGen) power(s *ir.Power) {
	words := 0

	if s.Integer != nil {
		o := g.operand(g.fit(s.Integer))
		g.free(o)
		g.emit("PUSHL", "", o.text)

		words++
	} else {
		words += g.pushFloat(s.Real)
	}

	words += g.pushFloat(s.Base)

	g.uses(0, 1)

	if s.To.Format == vaxfloat.H {
		g.uses(2, 3)
	}

	g.emit("CALLS", "", immediate(int64(words)), "G^"+s.Routine)

	to := g.place(g.fitMem(s.To.At, numRegisters), s.To.Format.Size())
	g.free(to)
	g.emit(moves[s.To.Format.Size()], "", "R0", to.text)
}

// pushFloat pushes a floating value onto the stack, an argument by value,
// and returns how many longwords it took.
func (g *routineGen) pushFloat(f ir.Floating) int {
	ops := g.floatOperands(f)
	g.free(ops...)

	size := f.Format.Size()
	if size == 4 {
		g.emit("PUSHL", "", ops[0].text)
	} else {
		g.emit(moves[size], "", ops[0].text, "-(SP)")
	}

	return size / 4
}
