package codegen

import (
	"strconv"

	"github.com/tucats/govax/internal/pli/ir"
)

// The shorter forms only /OPTIMIZE chooses (Decision 7 of
// docs/planning/PHASE-131 - PLI optimizer.md), so that /NOOPTIMIZE's
// output stays what it was. Each is the same work in fewer instructions:
//
//   - a test of one bit, EXTZV into a register, TSTL, and a branch, is BBS
//     or BBC, which test the bit where it is (bitTest);
//   - a comparison of two constants, which lowering writes for MOD by a
//     constant (TSTL #13), is settled when compiling (constantTest);
//   - a comparison of two strings of one character, CMPC3 #1, is CMPB
//     (oneCharacter), which leaves R0 to R3 alone;
//   - storing a constant into one bit at a known place, INSV, is BISB2 or
//     BICB2 of the bit's mask (constantBit);
//   - a move of one character to or from an element, its address made in
//     a register and then (R0), is one MOVB with an index (shortMove);
//   - a member of a based structure at a constant offset, its offset made
//     an index, MOVL #4,R0 then MOVAB @P[R0],R0, is the pointer loaded and
//     4(R0) (place).

// bitTest writes a test of one bit, a Cmp of an EXTZV field one bit long
// with 0, as BBS or BBC, reporting whether the condition was one. Like
// branchOn, it branches round a BRW on the opposite bit, which the
// instruction passes turn round where the target is near.
func (g *routineGen) bitTest(c *ir.Cmp, sense bool, target string) bool {
	field, ok := c.Left.(*ir.Field)
	zero, isZero := c.Right.(*ir.Const)

	if !ok || !isZero || zero.Value != 0 || field.Signed || (c.Rel != ir.Eq && c.Rel != ir.Ne) {
		return false
	}

	if size, ok := field.Size.(*ir.Const); !ok || size.Value != 1 {
		return false
	}

	for _, s := range c.Before {
		g.statement(s)
	}

	fitted := g.fit(field).(*ir.Field)
	pos := g.operand(g.bitPosition(fitted.At.Bit, 0))
	base := g.place(byteMem(fitted.At), 1)
	g.free(base, pos)

	// The branch goes to target when the bit is set if that is what the
	// condition's holding (sense) means: X ^= 0 holding, or X = 0 not.
	set := (c.Rel == ir.Ne) == sense
	opposite := map[bool]string{true: "BBC", false: "BBS"}[set]

	past := g.newLabel()
	g.emit(opposite, "", pos.text, base.text, past)
	g.emit("BRW", "", target)
	g.code.AddLabel(past, "", false)

	return true
}

// constantTest settles a comparison of two constants when compiling: a
// BRW to target if its holding is sense, else nothing. It reports whether
// the comparison was one.
func (g *routineGen) constantTest(c *ir.Cmp, sense bool, target string) bool {
	left, okL := c.Left.(*ir.Const)
	right, okR := c.Right.(*ir.Const)

	if !okL || !okR {
		return false
	}

	for _, s := range c.Before {
		g.statement(s)
	}

	var holds bool

	switch a, b := left.Value, right.Value; c.Rel {
	case ir.Eq:
		holds = a == b
	case ir.Ne:
		holds = a != b
	case ir.Lt:
		holds = a < b
	case ir.Le:
		holds = a <= b
	case ir.Gt:
		holds = a > b
	case ir.Ge:
		holds = a >= b
	}

	if holds == sense {
		g.emit("BRW", "a test settled when compiling", target)
	}

	return true
}

// oneCharacter writes a comparison of two strings of one character each
// as CMPB, a constant's character as an immediate, reporting whether it
// was one. CMPB sets the condition codes as CMPC3 does for its one byte,
// so the unsigned branch after it is the same.
func (g *routineGen) oneCharacter(c *ir.TextCmp) bool {
	if c.Left.Len != nil || c.Right.Len != nil || c.Left.Length != 1 || c.Right.Length != 1 {
		return false
	}

	for _, s := range c.Before {
		g.statement(s)
	}

	left := g.charOperand(c.Left.At, numRegisters)
	right := g.charOperand(c.Right.At, numRegisters-1)
	g.free(left, right)
	g.emit("CMPB", "", left.text, right.text)

	return true
}

// charOperand is a one-character string's byte as an operand: a
// constant's as an immediate, any other's place.
func (g *routineGen) charOperand(at ir.Mem, regs int) operand {
	if d := at.Datum; d != nil && d.Kind == ir.TextDatum && at.Index == nil && at.Offset < len(d.Text) {
		// A byte's immediate, from -128 to 127 as MACRO takes one.
		return operand{text: immediate(int64(int8(d.Text[at.Offset]))), reg: -1}
	}

	return g.place(g.fitMem(at, regs), 1)
}

// constantBit writes an Insert of a constant into one bit at a constant
// position as BISB2 or BICB2 of the bit's mask in its byte, reporting
// whether it was one.
func (g *routineGen) constantBit(s *ir.Insert) bool {
	size, okSize := s.Size.(*ir.Const)
	value, okValue := s.Value.(*ir.Const)

	if !okSize || !okValue || size.Value != 1 {
		return false
	}

	to := byteMem(s.To)
	bit := int64(0)

	if s.To.Bit != nil {
		k, ok := s.To.Bit.(*ir.Const)
		if !ok || k.Value < 0 {
			return false
		}

		bit = k.Value
	}

	to.Offset += int(bit / 8)
	mask := immediate(1 << (bit % 8))

	base := g.place(g.fitMem(to, numRegisters), 1)
	g.free(base)

	if value.Value&1 != 0 {
		g.emit("BISB2", "", mask, base.text)
	} else {
		g.emit("BICB2", "", mask, base.text)
	}

	return true
}

// oneByteMove writes a move of one character as one MOVB, each place
// indexed where it has an index, reporting whether it was one.
func (g *routineGen) oneByteMove(m *ir.Move) bool {
	if m.To.Length != 1 || m.From.Length != 1 || m.To.Len != nil || m.From.Len != nil {
		return false
	}

	from := g.charOperand(m.From.At, numRegisters)
	to := g.place(g.fitMem(m.To.At, numRegisters-1), 1)
	g.free(from, to)
	g.emit("MOVB", "", from.text, to.text)

	return true
}

// memberPlace is a place reached through an address at a constant offset
// with no index (a based structure's member: P->NEXT), as the address
// loaded into a register and the offset from it, 4(R0), where place would
// make the offset an index of bytes. It reports false for any other.
func (g *routineGen) memberPlace(m ir.Mem) (operand, bool) {
	if !m.Deferred || m.Offset == 0 || m.Index != nil || m.Frame != nil || m.Slot == nil {
		return operand{}, false
	}

	// A pointer a register cell holds: the offset from it.
	if m.Slot.Register > 0 {
		return operand{text: strconv.Itoa(m.Offset) + "(" + register(m.Slot.Register) + ")", reg: -1}, true
	}

	if !g.opts.Optimize {
		return operand{}, false
	}

	r := g.alloc()
	g.emit("MOVL", "", g.mem(ir.Mem{Slot: m.Slot}), register(r))

	return operand{text: strconv.Itoa(m.Offset) + "(" + register(r) + ")", reg: r}, true
}
