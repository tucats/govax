package codegen

import (
	"fmt"
	"strconv"

	"github.com/tucats/govax/internal/pli/ir"
)

// numRegisters is how many registers expressions use: R0 to R5 (Part A's
// A.6). They are the registers the character instructions (MOVC3, CMPC5)
// change anyway, so a routine that moves strings saves them already, and
// R6 to R11 are left for Phase 131's optimizer to keep variables in. A
// routine's entry mask saves the ones from R2 up that it uses or that an
// instruction it runs changes.
const numRegisters = 6

// operand is an instruction's operand as MACRO writes it (SQUARES.I(FP),
// #5, R0), with the register it holds, -1 for none, to be given back once
// the instruction that uses it is written.
type operand struct {
	text string
	reg  int
}

// register is the name of register n: R0.
func register(n int) string {
	return "R" + strconv.Itoa(n)
}

// suffix is the letter an instruction's name has for a width: MOVB, MOVW,
// MOVL.
func suffix(w ir.Width) string {
	switch w {
	case ir.Byte:
		return "B"
	case ir.Word:
		return "W"
	}

	return "L"
}

// immediate is a constant as an immediate operand: #5, #-7. MACRO makes
// one from 0 to 63 a short literal by itself.
func immediate(v int64) string {
	return "#" + strconv.FormatInt(v, 10)
}

// need is how many registers computing v takes, by Sethi and Ullman's
// rule. A constant or a variable needs none, since a VAX instruction takes
// it where it is (#5, SQUARES.I(FP)). An operation needs one for its value;
// if both its operands need registers, as many as the harder one, or one
// more when they need as many each, since the first's value is held while
// the second is computed. Computing the harder operand first is what makes
// that the least: with a value held, the easier one still has room.
func need(v ir.Value) int {
	switch v := v.(type) {
	case *ir.Addr:
		return 1
	case *ir.Convert:
		return max(need(v.From), 1)
	case *ir.Op:
		if v.Right == nil {
			return max(need(v.Left), 1)
		}

		a, b := need(v.Left), need(v.Right)
		if a == b {
			return a + 1
		}

		return max(a, b, 1)
	}

	return 0
}

// fit returns v with any part that would take it past the registers there
// are computed first into a spill slot in the frame ($Xn) and loaded from
// there. The code computing those parts is written now, before the code
// that uses them: a value has no side effects, so the order doesn't
// matter. Only a deeply nested expression needs this: one needing seven
// registers has at least 64 leaves.
func (g *routineGen) fit(v ir.Value) ir.Value {
	switch v := v.(type) {
	case *ir.Convert:
		return &ir.Convert{To: v.To, From: g.fit(v.From)}

	case *ir.Op:
		n := &ir.Op{Kind: v.Kind, Left: g.fit(v.Left)}
		if v.Right != nil {
			n.Right = g.fit(v.Right)
		}

		for need(n) > numRegisters {
			if n.Right == nil || need(n.Left) >= need(n.Right) {
				n.Left = g.spill(n.Left)
			} else {
				n.Right = g.spill(n.Right)
			}
		}

		return n
	}

	return v
}

// spill computes v, a longword, into a spill slot and returns the load of
// it. A slot the statement isn't using is used again; each statement gives
// its slots back at its end (statement).
func (g *routineGen) spill(v ir.Value) ir.Value {
	var slot *ir.Slot

	if n := len(g.spillFree); n > 0 {
		slot, g.spillFree = g.spillFree[n-1], g.spillFree[:n-1]
	} else {
		g.frame += 4
		slot = &ir.Slot{
			Name:   "$X" + strconv.Itoa(len(g.spills)+1),
			Kind:   ir.Temporary,
			Offset: -g.frame,
			Size:   4,
			Note:   "a part of an expression",
		}
		g.spills = append(g.spills, slot)
	}

	g.spillTaken = append(g.spillTaken, slot)
	m := ir.Mem{Slot: slot}
	g.store(m, v)

	return &ir.Load{From: m, W: ir.Long}
}

// alloc takes the lowest free register, noting that the routine uses it.
func (g *routineGen) alloc() int {
	for i := range numRegisters {
		if !g.inUse[i] {
			g.inUse[i] = true
			g.uses(i)

			return i
		}
	}

	// fit keeps every value within the registers there are.
	panic(fmt.Sprintf("codegen: %s: out of registers", g.r.Name))
}

// uses notes that the routine changes registers, so that the entry mask
// saves those from R2 up for the caller.
func (g *routineGen) uses(regs ...int) {
	for _, r := range regs {
		g.used[r] = true
	}
}

// free gives back the registers the operands hold.
func (g *routineGen) free(ops ...operand) {
	for _, o := range ops {
		if o.reg >= 0 {
			g.inUse[o.reg] = false
		}
	}
}

// mem is the operand for a place: a frame slot's symbol from FP
// (SQUARES.I(FP), SQUARES.$D1+4(FP)) or a datum's (SQUARES.$K1).
func (g *routineGen) mem(m ir.Mem) string {
	if m.Slot != nil {
		return withOffset(g.slotSymbol(m.Slot), m.Offset) + "(FP)"
	}

	return withOffset(g.names.Symbol(m.Datum.Name), m.Offset)
}

// withOffset is sym+offset as MACRO writes it: SQUARES.A, SQUARES.A+4.
func withOffset(sym string, offset int) string {
	switch {
	case offset > 0:
		return sym + "+" + strconv.Itoa(offset)
	case offset < 0:
		return sym + "-" + strconv.Itoa(-offset)
	}

	return sym
}

// operand is v as an operand: a constant or a variable as it stands,
// anything else computed into a register.
func (g *routineGen) operand(v ir.Value) operand {
	switch v := v.(type) {
	case *ir.Const:
		return operand{text: immediate(v.Value), reg: -1}
	case *ir.Load:
		return operand{text: g.mem(v.From), reg: -1}
	}

	return g.compute(v, "")
}

// pair computes an operation's two operands, the one needing more
// registers first (need).
func (g *routineGen) pair(left, right ir.Value) (operand, operand) {
	if need(right) > need(left) {
		r := g.operand(right)
		l := g.operand(left)

		return l, r
	}

	l := g.operand(left)
	r := g.operand(right)

	return l, r
}

// store writes the code that stores v at m, in v's width.
func (g *routineGen) store(m ir.Mem, v ir.Value) {
	g.compute(v, g.mem(m))
}

// compute writes the code that computes v into dst, an operand in memory
// or a register's name; with dst "", into a register it takes, which the
// operand returned holds. An operation's operands are computed first and
// their registers given back before the result's is taken, so the result
// can go in one of them: CVTWL J,R0 then ADDL2 #1,R0.
func (g *routineGen) compute(v ir.Value, dst string) operand {
	// target is the result's place, a register taken now if dst is "".
	target := func() operand {
		if dst != "" {
			return operand{text: dst, reg: -1}
		}

		r := g.alloc()

		return operand{text: register(r), reg: r}
	}

	switch v := v.(type) {
	case *ir.Const:
		t := target()
		if v.Value == 0 {
			g.emit("CLR"+suffix(v.W), "", t.text)
		} else {
			g.emit("MOV"+suffix(v.W), "", immediate(v.Value), t.text)
		}

		return t

	case *ir.Load:
		t := target()
		g.emit("MOV"+suffix(v.W), "", g.mem(v.From), t.text)

		return t

	case *ir.Addr:
		t := target()
		g.emit("MOVAB", "", g.mem(v.Of), t.text)

		return t

	case *ir.Convert:
		from := g.operand(v.From)
		g.free(from)
		t := target()
		g.emit("CVT"+suffix(v.From.Width())+suffix(v.To), "", from.text, t.text)

		return t

	case *ir.Op:
		if v.Kind == ir.Neg {
			x := g.operand(v.Left)
			g.free(x)
			t := target()
			g.emit("MNEGL", "", x.text, t.text)

			return t
		}

		l, r := g.pair(v.Left, v.Right)
		g.free(l, r)
		t := target()
		g.arithmetic(v.Kind, l.text, r.text, t.text)

		return t
	}

	panic(fmt.Sprintf("codegen: a value of type %T", v))
}

// arithmetic writes left op right into dst: the two-operand form when dst
// is the operand the instruction changes (ADDL2 #1,SQUARES.I(FP)), else the
// three-operand one. The VAX's subtract and divide take the subtrahend and
// the divisor first: SUBL3 sub,min,dif and DIVL3 divr,divd,quo.
func (g *routineGen) arithmetic(kind ir.OpKind, left, right, dst string) {
	name := map[ir.OpKind]string{ir.Add: "ADDL", ir.Sub: "SUBL", ir.Mul: "MULL", ir.Div: "DIVL"}[kind]

	switch kind {
	case ir.Add, ir.Mul:
		switch dst {
		case left:
			g.emit(name+"2", "", right, dst)
		case right:
			g.emit(name+"2", "", left, dst)
		default:
			g.emit(name+"3", "", left, right, dst)
		}

	default:
		if dst == left {
			g.emit(name+"2", "", right, dst)
		} else {
			g.emit(name+"3", "", right, left, dst)
		}
	}
}
