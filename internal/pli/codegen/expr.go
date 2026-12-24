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
//
// An operand may hold a second register: /OPTIMIZE's 8(R1)[R0] has a base
// address in one and an index in the other (placeOptimized). It is kept as
// the register's number plus one in also, so that the zero value, which
// every operand written as operand{text: ..., reg: ...} has, means none.
type operand struct {
	text string
	reg  int
	also int
}

// register is the name of register n: R0.
func register(n int) string {
	switch n {
	case ir.FP:
		return "FP"
	case ir.AP:
		return "AP"
	}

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
// one from 0 to 63 a short literal by itself. A VALUE variable's is its
// symbol, #SS$_NORMAL, whose value the linker gives.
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
func (g *routineGen) need(v ir.Value) int {
	switch v := v.(type) {
	case *ir.Addr:
		return max(g.memNeed(v.Of), 1)
	case *ir.Load:
		// An element's index is in a register while the instruction that
		// reads the element runs: A(FP)[R0]; so is another activation's
		// frame, reached through the static link: I(R1).
		return g.memNeed(v.From)
	case *ir.Convert:
		return max(g.need(v.From), 1)
	case *ir.Op:
		if v.Right == nil {
			return max(g.need(v.Left), 1)
		}

		// & complements its right operand into a register of its own
		// first, while the left one is held.
		if v.Kind == ir.BitAnd {
			return g.needPair(v.Left, v.Right) + 1
		}

		return g.needPair(v.Left, v.Right)
	case *ir.Wide:
		return g.needPair(v.Left, v.Right)
	case *ir.Field:
		// Its position and size are leaves (fitIn), and its place's index
		// is held while EXTZV runs.
		return max(g.memNeed(v.At), 1)
	case *ir.BitOrder:
		return g.needPair(v.Left, v.Right) + 1
	}

	return 0
}

// memNeed is the registers a place holds while an instruction uses it:
// its index's and its frame's, each at least one. Under /OPTIMIZE a place
// at an offset from an address in memory (a parameter's member, P->X) has
// the address in a register too (placeOptimized's base).
func (g *routineGen) memNeed(m ir.Mem) int {
	n := 0

	if m.Index != nil {
		n += max(g.need(m.Index), 1)
	}

	switch {
	case m.Frame != nil:
		n += max(g.need(m.Frame), 1)
	case g.opts.Optimize && m.Index != nil && needsAddress(m):
		n++
	}

	return n
}

// needsAddress reports whether a place is at an offset from an address
// held in memory, so that reaching it takes the address in a register
// first: 8(R1) after MOVL P,R1. (At no offset it is @P, and an address a
// register cell holds is used where it is.)
func needsAddress(m ir.Mem) bool {
	return m.Deferred && m.Offset != 0 && m.Slot != nil && m.Slot.Register == 0
}

// needPair is need of an operation on two operands.
func (g *routineGen) needPair(left, right ir.Value) int {
	a, b := g.need(left), g.need(right)
	if a == b {
		return a + 1
	}

	return max(a, b, 1)
}

// fit returns v with any part that would take it past the registers there
// are computed first into a spill slot in the frame ($Xn) and loaded from
// there. The code computing those parts is written now, before the code
// that uses them: a value has no side effects, so the order doesn't
// matter. Only a deeply nested expression needs this: one needing seven
// registers has at least 64 leaves.
func (g *routineGen) fit(v ir.Value) ir.Value {
	return g.fitIn(v, numRegisters)
}

// fitIn is fit with only n registers to use: one fewer while an indexed
// target's index is held (routine.go's statement).
func (g *routineGen) fitIn(v ir.Value, n int) ir.Value {
	switch v := v.(type) {
	case *ir.Load:
		return &ir.Load{From: g.fitMem(v.From, n), W: v.W}

	case *ir.Addr:
		return &ir.Addr{Of: g.fitMem(v.Of, n)}

	case *ir.Convert:
		return &ir.Convert{To: v.To, From: g.fitIn(v.From, n)}

	case *ir.Op:
		return g.fitOp(v, n)

	case *ir.Wide:
		// A Wide fits as an operation of its two operands does.
		op := g.fitOp(&ir.Op{Kind: ir.Mul, Left: v.Left, Right: v.Right}, n).(*ir.Op)

		return &ir.Wide{Kind: v.Kind, Left: op.Left, Right: op.Right, Shift: v.Shift}

	case *ir.Field:
		at := g.fitMem(byteMem(v.At), n)
		at.Bit = g.bitPosition(v.At.Bit, n)

		return &ir.Field{At: at, Size: g.leaf(v.Size, n), Signed: v.Signed}

	case *ir.BitOrder:
		// A BitOrder fits as an operation of its two operands does, with a
		// register more for its result.
		op := g.fitOp(&ir.Op{Kind: ir.Add, Left: v.Left, Right: v.Right}, n-1).(*ir.Op)

		return &ir.BitOrder{Left: op.Left, Right: op.Right}
	}

	return v
}

// leaf is v as an operand that takes no register: a constant, a symbol's
// value, or a load from a place without an index, as it is; anything else
// computed into a spill slot first, fitted into n registers.
func (g *routineGen) leaf(v ir.Value, n int) ir.Value {
	switch x := v.(type) {
	case *ir.Const, *ir.Symbolic:
		return v
	case *ir.Load:
		if x.From.Index == nil {
			return v
		}
	}

	return g.spill(g.fitIn(v, n))
}

// bitPosition is a bit field's position as an operand that takes no
// register (leaf): #0 for none.
func (g *routineGen) bitPosition(bit ir.Value, n int) ir.Value {
	if bit == nil {
		return &ir.Const{Value: 0, W: ir.Long}
	}

	return g.leaf(bit, n)
}

// byteMem is a place without its bit position: the byte a bit field is
// counted from.
func byteMem(m ir.Mem) ir.Mem {
	m.Bit = nil

	return m
}

// fitMem is a place with its index fitted into n registers.
func (g *routineGen) fitMem(m ir.Mem, n int) ir.Mem {
	if m.Frame != nil {
		// Another activation's frame, held in a register while the place
		// is used: its static link's walk spilled if it needs too many.
		m.Frame = g.fitIn(m.Frame, max(n-1, 1))
		for g.need(m.Frame) > max(n-1, 1) {
			m.Frame = g.spill(m.Frame)
		}

		n--
	} else if g.opts.Optimize && m.Index != nil && needsAddress(m) {
		// The address the place is reached through is in a register while
		// its index is computed (placeOptimized).
		n = max(n-1, 1)
	}

	if m.Index != nil {
		m.Index = g.fitIn(m.Index, n)
		for g.need(m.Index) > n {
			m.Index = g.spill(m.Index)
		}
	}

	return m
}

// direct reports whether a place is an operand as it is (mem), with no
// index or frame to compute first, nor an offset past an address (a
// structure parameter's member), which becomes an index.
func direct(m ir.Mem) bool {
	return m.Index == nil && m.Frame == nil && !(m.Deferred && m.Offset != 0)
}

// fitOp fits an operation into n registers, spilling its harder operand
// until it fits.
func (g *routineGen) fitOp(v *ir.Op, limit int) ir.Value {
	n := &ir.Op{Kind: v.Kind, Left: g.fitIn(v.Left, limit)}
	if v.Right != nil {
		n.Right = g.fitIn(v.Right, limit)
	}

	for g.need(n) > limit {
		if n.Right == nil || g.need(n.Left) >= g.need(n.Right) {
			n.Left = g.spill(n.Left)
		} else {
			n.Right = g.spill(n.Right)
		}
	}

	return n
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

		if o.also > 0 {
			g.inUse[o.also-1] = false
		}
	}
}

// mem is the operand for a place without an index: a frame slot's symbol
// from FP (SQUARES.I(FP), SQUARES.$D1+4(FP)), a datum's (SQUARES.$K1), or a
// STATIC variable's (SQUARES.TABLE+4, G^NAME; statics.go).
func (g *routineGen) mem(m ir.Mem) string {
	if m.Index != nil || m.Frame != nil {
		panic("codegen: an indexed place, or one in another activation, where none can be")
	}

	if m.Deferred {
		if m.Offset != 0 {
			panic("codegen: an offset from a place reached through an address, where no index can be")
		}

		if m.Slot.Arg > 0 {
			return "@" + strconv.Itoa(4*m.Slot.Arg) + "(AP)"
		}

		if m.Slot.Register > 0 {
			return "(" + register(m.Slot.Register) + ")"
		}

		return "@" + g.slotSymbol(m.Slot) + "(FP)"
	}

	if m.Slot != nil && m.Slot.Arg > 0 {
		return strconv.Itoa(4*m.Slot.Arg+m.Offset) + "(AP)"
	}

	if m.Slot != nil && m.Slot.Register > 0 {
		if m.Offset != 0 {
			panic("codegen: an offset from a register cell")
		}

		return register(m.Slot.Register)
	}

	if m.Slot != nil {
		return withOffset(g.slotSymbol(m.Slot), m.Offset) + "(FP)"
	}

	if m.Static != nil {
		return staticPlace(g.module, m.Static, m.Offset)
	}

	return withOffset(g.names.Symbol(m.Datum.Name), m.Offset)
}

// place is the operand for a place an instruction reads or writes size
// bytes at: mem's, or for an element with an index, the index computed
// into a register and the VAX's indexed mode, which adds the register
// times the operand's size (1 for an address or a character string's
// byte, MOVAB, MOVC3): SQUARES.A-40(FP)[R0]. An index of another scale is
// multiplied to bytes first; then a byte operand is indexed by it, and any
// other reached through the element's address, MOVAB ...[R0],R0 and (R0).
// The register is held until the operand is freed.
func (g *routineGen) place(m ir.Mem, size int) operand {
	if g.opts.Optimize {
		return g.placeOptimized(m, size)
	}

	if p, ok := g.memberPlace(m); ok {
		return p
	}

	// A place reached through an address can't have a displacement after
	// the deferral: its offset becomes (part of) an index of bytes.
	if m.Deferred && m.Offset != 0 {
		offset := &ir.Const{Value: int64(m.Offset), W: ir.Long}

		switch {
		case m.Index == nil:
			m.Index = offset
		case m.Scale == 1:
			m.Index = &ir.Op{Kind: ir.Add, Left: m.Index, Right: offset}
		default:
			bytes := &ir.Op{Kind: ir.Mul, Left: m.Index, Right: &ir.Const{Value: int64(m.Scale), W: ir.Long}}
			m.Index = &ir.Op{Kind: ir.Add, Left: bytes, Right: offset}
		}

		m.Offset, m.Scale = 0, 1
	}

	if m.Frame != nil {
		return g.framePlace(m, size)
	}

	if m.Index == nil {
		return operand{text: g.mem(m), reg: -1}
	}

	base := m
	base.Index = nil

	// An index a register cell holds, which needs no scaling, is used
	// where it is.
	if load, ok := m.Index.(*ir.Load); ok && load.W == ir.Long && load.From.Slot != nil && load.From.Slot.Register > 0 &&
		load.From.Index == nil && !load.From.Deferred && (m.Scale == size || (size == 1 && m.Scale == 1)) {
		return operand{text: g.mem(base) + "[" + register(load.From.Slot.Register) + "]", reg: -1}
	}

	idx := g.compute(m.Index, "")
	r := idx.text

	if m.Scale == size {
		return operand{text: g.mem(base) + "[" + r + "]", reg: idx.reg}
	}

	if m.Scale != 1 {
		g.emit("MULL2", "", immediate(int64(m.Scale)), r)
	}

	if size == 1 {
		return operand{text: g.mem(base) + "[" + r + "]", reg: idx.reg}
	}

	g.emit("MOVAB", "", g.mem(base)+"["+r+"]", r)

	return operand{text: "(" + r + ")", reg: idx.reg}
}

// addressSuffix is the letter of the MOVA or PUSHA instruction that takes
// a place's address, and the size its index is scaled by: an element of 2,
// 4, or 8 bytes by MOVAW, MOVAL, or MOVAQ, whose indexed mode multiplies
// the index itself; anything else by MOVAB, the index made bytes first.
func addressSuffix(m ir.Mem) (string, int) {
	if m.Index != nil {
		switch m.Scale {
		case 2:
			return "W", 2
		case 4:
			return "L", 4
		case 8:
			return "Q", 8
		}
	}

	return "B", 1
}

// addressOf is the operand of the instruction that takes a place's
// address, and that instruction's letter: MOVAW ...[R0] for a word
// element.
func (g *routineGen) addressOf(m ir.Mem) (operand, string) {
	letter, size := addressSuffix(m)

	return g.place(m, size), letter
}

// address computes a place's address into a register, for code that
// reaches several parts of it: n(R0).
func (g *routineGen) address(m ir.Mem) operand {
	p, letter := g.addressOf(m)
	g.free(p)

	r := g.alloc()
	g.emit("MOVA"+letter, "", p.text, register(r))

	return operand{text: register(r), reg: r}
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
	case *ir.Symbolic:
		return operand{text: "#" + v.Name, reg: -1}
	case *ir.Register:
		return operand{text: register(v.N), reg: -1}
	case *ir.Arg:
		return operand{text: strconv.Itoa(4*v.N) + "(AP)", reg: -1}
	case *ir.Load:
		return g.place(v.From, int(v.W))
	}

	return g.compute(v, "")
}

// pair computes an operation's two operands, the one needing more
// registers first (need).
func (g *routineGen) pair(left, right ir.Value) (operand, operand) {
	if g.need(right) > g.need(left) {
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
	if direct(m) {
		g.compute(v, g.mem(m))

		return
	}

	to := g.place(m, int(v.Width()))
	g.compute(v, to.text)
	g.free(to)
}

// framePlace is the operand for a place in another activation's frame: the
// frame's FP computed into a register (the static link walked), then the
// slot's displacement from it, I(R1), or through it, @I(R1); with an
// index, the element's address made in that register first.
func (g *routineGen) framePlace(m ir.Mem, size int) operand {
	fr := g.compute(m.Frame, "")
	base := withOffset(g.slotSymbol(m.Slot), m.Offset) + "(" + fr.text + ")"

	if m.Deferred {
		base = "@" + base
	}

	if m.Index == nil {
		return operand{text: base, reg: fr.reg}
	}

	idx := g.compute(m.Index, "")
	if m.Scale != 1 {
		g.emit("MULL2", "", immediate(int64(m.Scale)), idx.text)
	}

	g.emit("MOVAB", "", base+"["+idx.text+"]", fr.text)
	g.free(idx)

	return operand{text: "(" + fr.text + ")", reg: fr.reg}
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

	case *ir.Symbolic:
		t := target()
		g.emit("MOV"+suffix(v.W), "", "#"+v.Name, t.text)

		return t

	case *ir.Register:
		t := target()
		g.emit("MOVL", "", register(v.N), t.text)

		return t

	case *ir.Arg:
		t := target()
		g.emit("MOVL", "", strconv.Itoa(4*v.N)+"(AP)", t.text)

		return t

	case *ir.Load:
		from := g.place(v.From, int(v.W))
		g.free(from)
		t := target()
		g.emit("MOV"+suffix(v.W), "", from.text, t.text)

		return t

	case *ir.Addr:
		of, letter := g.addressOf(v.Of)
		g.free(of)
		t := target()
		g.emit("MOVA"+letter, "", of.text, t.text)

		return t

	case *ir.GlobalAddr:
		t := target()
		g.emit("MOVAB", "", "G^"+v.Name, t.text)

		return t

	case *ir.CodeAddr:
		t := target()
		g.emit("MOVAB", "", g.codeAddr(v), t.text)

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

		if v.Kind == ir.BitAnd {
			return g.bitAnd(v, target)
		}

		l, r := g.pair(v.Left, v.Right)
		g.free(l, r)
		t := target()

		if v.Kind == ir.Ash {
			g.emit("ASHL", "", r.text, l.text, t.text)

			return t
		}

		g.arithmetic(v.Kind, l.text, r.text, t.text)

		return t

	case *ir.Wide:
		l, r := g.pair(v.Left, v.Right)
		g.free(l, r)
		t := target()
		g.wideOp(v, l.text, r.text, t.text)

		return t

	case *ir.Field:
		pos, size := g.operand(g.bitPosition(v.At.Bit, 0)), g.operand(v.Size)
		base := g.place(byteMem(v.At), 1)
		g.free(base, pos, size)
		t := target()
		opcode := "EXTZV"
		if v.Signed {
			opcode = "EXTV"
		}

		g.emit(opcode, "", pos.text, size.text, base.text, t.text)

		return t

	case *ir.BitOrder:
		return g.bitOrder(v, dst)
	}

	panic(fmt.Sprintf("codegen: a value of type %T", v))
}

// bitAnd writes l & r: BICL3 clears in its second operand the bits set in
// its first, so that is r complemented: a constant's when compiling, any
// other's by MCOML into a register taken while l and r are held, so the
// result, which may go in one of theirs, can't be it.
func (g *routineGen) bitAnd(v *ir.Op, target func() operand) operand {
	if k, ok := v.Right.(*ir.Const); ok {
		x := g.operand(v.Left)
		g.free(x)
		t := target()
		g.emit("BICL3", "", immediate(int64(^int32(k.Value))), x.text, t.text)

		return t
	}

	l, r := g.pair(v.Left, v.Right)
	c := g.alloc()
	g.emit("MCOML", "", r.text, register(c))
	g.free(l, r)
	t := target()
	g.emit("BICL3", "", register(c), l.text, t.text)
	g.inUse[c] = false

	return t
}

// bitOrder writes a BitOrder: -1, 0, or 1 as the left bit string is less
// than, equal to, or greater than the right. The differing bits are XORL3's;
// FFS finds the lowest, the first in PL/I's order, and BBS tests the left
// string there.
//
//	XORL3 r,l,t     the bits that differ
//	BEQL  2         none: equal, t is 0
//	FFS   #0,#32,t,t  the first of them
//	BBS   t,l,1     set in the left: greater
//	MNEGL #1,t
//	BRB   2
//	1:  MOVL #1,t
//	2:
func (g *routineGen) bitOrder(v *ir.BitOrder, dst string) operand {
	l := g.compute(v.Left, "")
	r := g.operand(v.Right)
	reg := g.alloc()
	t := register(reg)

	greater, done := g.newLabel(), g.newLabel()
	g.emit("XORL3", "", r.text, l.text, t)
	g.emit("BEQL", "", done)
	g.emit("FFS", "", "#0", "#32", t, t)
	g.emit("BBS", "", t, l.text, greater)
	g.emit("MNEGL", "", "#1", t)
	g.emit("BRB", "", done)
	g.code.AddLabel(greater, "", false)
	g.emit("MOVL", "", "#1", t)
	g.code.AddLabel(done, "", false)
	g.free(l, r)

	if dst == "" {
		return operand{text: t, reg: reg}
	}

	g.emit("MOVL", "", t, dst)
	g.inUse[reg] = false

	return operand{text: dst, reg: -1}
}

// wideOp writes a Wide operation into dst through the routine's quadword
// slot, $Q (made at the first use): the quadword at $Q, EDIV's remainder,
// which nothing reads, 8 bytes in.
//
//	WideMul, k bits:  EMUL l,r,#0,$Q     the exact product
//	                  EDIV #2^k,$Q,dst,$Q+8
//	WideDiv, s bits:  EMUL #1,l,#0,$Q    the dividend sign-extended
//	                  ASHQ #s,$Q,$Q      shifted (no overflow: s < 64-31)
//	                  EDIV r,$Q,dst,$Q+8
//
// EDIV truncates toward zero and traps when the quotient doesn't fit a
// longword (IV) or the divisor is 0. 2^31 is no longword, so a product
// shifted 31 bits is divided by -2^31 and negated.
func (g *routineGen) wideOp(v *ir.Wide, left, right, dst string) {
	if g.wide == nil {
		g.frame += 12
		g.wide = &ir.Slot{Name: "$Q", Kind: ir.Temporary, Offset: -g.frame, Size: 12, Note: "a quadword product or dividend"}
	}

	q := g.mem(ir.Mem{Slot: g.wide})
	rem := g.mem(ir.Mem{Slot: g.wide, Offset: 8})

	if v.Kind == ir.WideMul {
		g.emit("EMUL", "", left, right, "#0", q)

		if v.Shift == 31 {
			g.emit("EDIV", "", "#^X80000000", q, dst, rem)
			g.emit("MNEGL", "", dst, dst)

			return
		}

		g.emit("EDIV", "", immediate(int64(1)<<v.Shift), q, dst, rem)

		return
	}

	g.emit("EMUL", "", "#1", left, "#0", q)
	g.emit("ASHQ", "", immediate(int64(v.Shift)), q, q)
	g.emit("EDIV", "", right, q, dst, rem)
}

// arithmetic writes left op right into dst: the two-operand form when dst
// is the operand the instruction changes (ADDL2 #1,SQUARES.I(FP)), else the
// three-operand one. The VAX's subtract and divide take the subtrahend and
// the divisor first: SUBL3 sub,min,dif and DIVL3 divr,divd,quo.
func (g *routineGen) arithmetic(kind ir.OpKind, left, right, dst string) {
	name := map[ir.OpKind]string{
		ir.Add: "ADDL", ir.Sub: "SUBL", ir.Mul: "MULL", ir.Div: "DIVL",
		ir.BitOr: "BISL", ir.BitXor: "XORL",
	}[kind]

	switch kind {
	case ir.Add, ir.Mul, ir.BitOr, ir.BitXor:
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
