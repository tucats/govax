package codegen

import (
	"github.com/tucats/govax/internal/pli/ir"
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

	if s.To.Size() > 8 {
		g.uses(2, 3)
	}

	g.emit("CALLS", "", immediate(int64(words)), "G^"+s.Routine)
	g.storeResult(s.To)
}

// storeResult moves a routine's floating result from R0 (and R1, R2, and
// R3 as its size needs) to its place. Those registers are held while the
// place's address is made: a variable of an enclosing block is reached
// through the block's link, which must go in another register.
func (g *routineGen) storeResult(f ir.Floating) {
	size := f.Size()
	held := size / 4

	for r := range held {
		g.inUse[r] = true
	}

	to := g.place(g.fitMem(f.At, numRegisters-held), size)

	for r := range held {
		g.inUse[r] = false
	}

	g.free(to)
	g.emit(moves[size], "", "R0", to.text)
}

// pushFloat pushes a floating value onto the stack, an argument by value,
// and returns how many longwords it took.
func (g *routineGen) pushFloat(f ir.Floating) int {
	// The value's bits, moved as integers: never a floating literal, which
	// an integer instruction would read as a small integer.
	from := g.place(g.fitMem(f.At, numRegisters), f.Size())
	g.free(from)

	size := f.Size()
	if size == 4 {
		g.emit("PUSHL", "", from.text)
	} else {
		g.emit(moves[size], "", from.text, "-(SP)")
	}

	return size / 4
}

// mathCall writes a MathCall, a call of an MTH$ routine with its arguments
// by reference, pushed last first, then the result moved from R0 (MOVL) or
// R0:R1 (MOVQ). An H routine's result is too long for the registers: it
// writes it through a hidden first argument, the result's address, pushed
// last.
//
//	PUSHAB  Y                 each argument's address
//	PUSHAB  X
//	CALLS   #2,G^MTH$DMOD
//	MOVQ    R0,R              (an H routine: PUSHAB R before the CALLS instead)
func (g *routineGen) mathCall(s *ir.MathCall) {
	push := func(m ir.Mem) {
		of, letter := g.addressOf(g.fitMem(m, numRegisters))
		g.free(of)
		g.emit("PUSHA"+letter, "", of.text)
	}

	count := len(s.Args)

	if s.Long != nil {
		push(*s.Long)
		count++
	}

	for i := len(s.Args) - 1; i >= 0; i-- {
		push(s.Args[i].At)
	}

	h := s.To.Size() > 8

	if h {
		push(s.To.At)
		count++
	}

	g.uses(0, 1)
	g.emit("CALLS", "", immediate(int64(count)), "G^"+s.Routine)

	if !h {
		g.storeResult(s.To)
	}
}
