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
	pos := g.operand(g.bitPosition(fitted.At.Bit, g.room()))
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

	left := g.charOperand(c.Left.At)
	right := g.charOperand(c.Right.At)
	g.free(left, right)
	g.emit("CMPB", "", left.text, right.text)

	return true
}

// charOperand is a one-character string's byte as an operand: a
// constant's as an immediate, any other's place.
func (g *routineGen) charOperand(at ir.Mem) operand {
	if d := at.Datum; d != nil && d.Kind == ir.TextDatum && at.Index == nil && at.Offset < len(d.Text) {
		// A byte's immediate, from -128 to 127 as MACRO takes one.
		return operand{text: immediate(int64(int8(d.Text[at.Offset]))), reg: -1}
	}

	return g.at(at, 1, 1)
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

	base := g.at(to, 1, 0)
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

	from := g.charOperand(m.From.At)
	to := g.at(m.To.At, 1, 0)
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
	if m.Slot.InRegister {
		return operand{text: strconv.Itoa(m.Offset) + "(" + register(m.Slot.Register) + ")", reg: -1}, true
	}

	if !g.opts.Optimize {
		return operand{}, false
	}

	r := g.alloc()
	g.emit("MOVL", "", g.mem(ir.Mem{Slot: m.Slot}), register(r))

	return operand{text: strconv.Itoa(m.Offset) + "(" + register(r) + ")", reg: r}, true
}

// acblLoop is a BY loop's step and test, the last statement and the
// terminator of its block:
//
//	I = I + STEP;
//	IF (STEP >= 0 & I <= LIMIT) | (STEP < 0 & I >= LIMIT) THEN GOTO BODY;
//
// lowering's inRange, which ACBL LIMIT,STEP,I,BODY does in one
// instruction: it adds STEP to I and branches if I is at most LIMIT for a
// step of 0 or more, at least LIMIT for a negative one, trapping on
// overflow as ADDL does (IV).
type acblLoop struct {
	index       ir.Mem
	step, limit ir.Value
	body, after *ir.Block
}

// addCompareBranch reports block b's ACBL loop, nil if it doesn't end in
// one.
func (g *routineGen) addCompareBranch(b *ir.Block) *acblLoop {
	branch, ok := b.End.(*ir.Branch)
	if !ok || len(b.Stmts) == 0 {
		return nil
	}

	inc, ok := b.Stmts[len(b.Stmts)-1].(*ir.Assign)
	if !ok || inc.To.Index != nil || inc.To.Frame != nil || inc.To.Bit != nil || inc.Value.Width() != ir.Long {
		return nil
	}

	add, ok := inc.Value.(*ir.Op)
	if !ok || add.Kind != ir.Add {
		return nil
	}

	if load, ok := add.Left.(*ir.Load); !ok || load.From != inc.To || load.W != ir.Long {
		return nil
	}

	or, ok := branch.If.(*ir.Or)
	if !ok {
		return nil
	}

	up, okUp := or.Left.(*ir.And)
	down, okDown := or.Right.(*ir.And)

	if !okUp || !okDown {
		return nil
	}

	matches := func(a *ir.And, sign, rel ir.Relation) (ir.Value, bool) {
		s, ok1 := a.Left.(*ir.Cmp)
		t, ok2 := a.Right.(*ir.Cmp)

		if !ok1 || !ok2 || len(s.Before) > 0 || len(t.Before) > 0 || s.Rel != sign || t.Rel != rel {
			return nil, false
		}

		if zero, ok := s.Right.(*ir.Const); !ok || zero.Value != 0 || !sameLeaf(s.Left, add.Right) {
			return nil, false
		}

		if load, ok := t.Left.(*ir.Load); !ok || load.From != inc.To {
			return nil, false
		}

		return t.Right, true
	}

	limitUp, ok1 := matches(up, ir.Ge, ir.Le)
	limitDown, ok2 := matches(down, ir.Lt, ir.Ge)

	if !ok1 || !ok2 || !sameLeaf(limitUp, limitDown) || !isLeaf(add.Right) || !isLeaf(limitUp) {
		return nil
	}

	return &acblLoop{index: inc.To, step: add.Right, limit: limitUp, body: branch.Then, after: branch.Else}
}

// isLeaf reports whether a value is an operand as it stands: a constant or
// a load of a place without an index.
func isLeaf(v ir.Value) bool {
	switch v := v.(type) {
	case *ir.Const:
		return true
	case *ir.Load:
		return v.W == ir.Long && v.From.Index == nil && v.From.Frame == nil && v.From.Bit == nil
	}

	return false
}

// sameLeaf reports whether two leaves are the same operand.
func sameLeaf(a, b ir.Value) bool {
	switch x := a.(type) {
	case *ir.Const:
		y, ok := b.(*ir.Const)

		return ok && x.Value == y.Value
	case *ir.Load:
		y, ok := b.(*ir.Load)

		return ok && x.From == y.From && x.W == y.W
	}

	return false
}

// writeACBL writes block b's ACBL loop: the ACBL, which reaches a word
// away, branching round a BRW so that it reaches anywhere (the
// instruction passes take the BRW out where the body is near), then the
// way out.
func (g *routineGen) writeACBL(b *ir.Block) {
	loop := g.addCompareBranch(b)

	limit, step := g.operand(loop.limit), g.operand(loop.step)
	index := g.place(loop.index, 4)
	g.free(limit, step, index)

	again, past := g.newLabel(), g.newLabel()
	g.emit("ACBL", "a BY loop's step and test", limit.text, step.text, index.text, again)
	g.emit("BRB", "", past)
	g.code.AddLabel(again, "", false)
	g.emit("BRW", "", g.labels[loop.body])
	g.code.AddLabel(past, "", false)

	if loop.after != g.next {
		g.emit("BRW", "", g.labels[loop.after])
	}

	g.release()
}

// placeOptimized is place under /OPTIMIZE: the operand for a place an
// instruction reads or writes size bytes at.
//
// The VAX's addressing modes can do most of the arithmetic of finding an
// element, and place (without /OPTIMIZE) uses only some of them. An operand
// has two parts:
//
//   - a base, which is one of: a symbol from FP or a static symbol
//     (T.A(FP)); the longword there used as an address (@T.P(FP)); a
//     displacement from any register (8(R1)); or a register's address
//     alone ((R1));
//   - and optionally an index in square brackets ([R0]), a register the
//     machine multiplies by the operand's size (1, 2, 4, or 8 bytes) and
//     adds to the base.
//
// So the member at offset 8 of the element I of an array of longwords that
// a parameter addresses, which place reaches in four instructions,
//
//	MULL3   #4,I,R0         the element's offset in bytes
//	ADDL2   #8,R0           and the member's
//	MOVAB   @4(AP)[R0],R0   the address
//	...     (R0)
//
// is one load of the parameter's address and an operand:
//
//	MOVL    4(AP),R1
//	...     8(R1)[R0]       R0 holding I
//
// The cases, by the base:
//
//   - a place in another activation's frame (m.Frame): the frame's address
//     goes in a register, the static link walked, and the base is the
//     slot's symbol from it, T.A(R1);
//   - a place at an offset from an address held in a slot (a parameter's
//     member, P->X): the address goes in a register, and the base is the
//     offset from it, 8(R1). An address a register cell holds is used
//     where it is, 8(R6);
//   - any other: what mem writes (T.A(FP), @T.P(FP), T.K, (R6)).
//
// and then, if the place has an index: where its scale is the operand's
// size, the index register in brackets, a register cell's own register if
// a cell holds it; otherwise the index is multiplied to bytes, and either
// indexes a byte operand or, for a wider one (whose index the machine
// would multiply again), is made the element's address, as place does.
//
// The registers the operand holds, at most two, are free again when the
// operand is freed.
func (g *routineGen) placeOptimized(m ir.Mem, size int) operand {
	base, held := g.base(m)

	if m.Index == nil {
		return operand{text: base, reg: held}
	}

	second := func(o operand) operand {
		if held >= 0 {
			o.also = held + 1
		}

		return o
	}

	// What the machine multiplies the index by is the operand's size: an
	// index of that scale is used as it is.
	scaled := m.Scale == size || (size == 1 && m.Scale == 1)

	if cell, ok := cellOf(m.Index); ok && scaled {
		return operand{text: base + "[" + register(cell) + "]", reg: held}
	}

	if scaled {
		idx := g.compute(m.Index, "")

		return second(operand{text: base + "[" + idx.text + "]", reg: idx.reg})
	}

	// The index in bytes, the multiplication written as part of the
	// index's own value so that it is one instruction with it (MULL3
	// I,#12,R0) where the index is a variable.
	bytes := m.Index
	if m.Scale != 1 {
		bytes = &ir.Op{Kind: ir.Mul, Left: m.Index, Right: &ir.Const{Value: int64(m.Scale), W: ir.Long}}
	}

	idx := g.compute(bytes, "")

	if size == 1 {
		return second(operand{text: base + "[" + idx.text + "]", reg: idx.reg})
	}

	// An operand wider than a byte, at an offset in bytes: its address.
	g.emit("MOVAB", "", base+"["+idx.text+"]", idx.text)

	if held >= 0 {
		g.inUse[held] = false
	}

	return operand{text: "(" + idx.text + ")", reg: idx.reg}
}

// cellOf reports whether a value is a longword a register cell holds, and
// which register.
func cellOf(v ir.Value) (int, bool) {
	load, ok := v.(*ir.Load)
	if !ok || load.W != ir.Long || load.From.Slot == nil || !load.From.Slot.InRegister ||
		load.From.Index != nil || load.From.Deferred || load.From.Frame != nil || load.From.Offset != 0 {
		return 0, false
	}

	return load.From.Slot.Register, true
}

// base is the first part of placeOptimized's operand, the place without
// its index, and the register it holds, -1 for none.
func (g *routineGen) base(m ir.Mem) (string, int) {
	m.Index, m.Bit = nil, nil

	switch {
	case m.Frame != nil:
		// The other activation's frame pointer in a register: the one a
		// register cell holds it in (the static link, kept in a
		// register), or one it is computed into.
		at := g.slotSymbol(m.Slot)

		var fr operand
		if cell, ok := cellOf(m.Frame); ok {
			fr = operand{text: register(cell), reg: -1}
		} else {
			fr = g.compute(m.Frame, "")
		}

		if !m.Deferred {
			return withOffset(at, m.Offset) + "(" + fr.text + ")", fr.reg
		}

		if m.Offset == 0 {
			return "@" + at + "(" + fr.text + ")", fr.reg
		}

		// At an offset from an address held in that frame: the address
		// takes the frame pointer's place in the register, or a register
		// of its own if the frame pointer's is a cell's.
		to := fr
		if fr.reg < 0 {
			r := g.alloc()
			to = operand{text: register(r), reg: r}
		}

		g.emit("MOVL", "", at+"("+fr.text+")", to.text)

		return strconv.Itoa(m.Offset) + "(" + to.text + ")", to.reg

	case m.Deferred && m.Offset != 0 && m.Slot != nil:
		if m.Slot.InRegister {
			return strconv.Itoa(m.Offset) + "(" + register(m.Slot.Register) + ")", -1
		}

		r := g.alloc()
		g.emit("MOVL", "", g.mem(ir.Mem{Slot: m.Slot}), register(r))

		return strconv.Itoa(m.Offset) + "(" + register(r) + ")", r
	}

	return g.mem(m), -1
}
