package codegen

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/ir"
)

// This file is how the code generator keeps an expression within the
// registers there are.
//
// # The problem
//
// An expression is computed in the scratch registers, R0 to R5. Most take
// one or two:
//
//	X = (A + B) * (C - D);      ADDL3 A,B,R0
//	                            SUBL3 D,C,R1
//	                            MULL3 R0,R1,X
//
// While A + B waits in R0 for the other operand, R0 is "held"; the more
// values wait at once, the more registers are held, and a deeply nested
// expression, or one whose operands are array elements in an enclosing
// block (each of which keeps registers of its own, see below), could want
// more than six. There is no seventh, so before any code is written for a
// statement, its expressions are "fitted": a part that would take the
// count past the registers free is computed first, by itself, into a
// longword in the frame (a "spill slot", $X1, $X2, ...), and the expression
// reads it from there, which takes no register:
//
//	MULL3 ...,...,$X1(FP)       the part, computed beforehand
//	...
//	ADDL3 $X1(FP),R0,R1         and used where it was
//
// A value has no side effects, so computing a part of it earlier changes
// nothing.
//
// # What is counted
//
// Two numbers describe a value, and the functions here that give them
// follow, case by case, the functions that write the code (operand,
// compute, place, placeOptimized): a change to one of those needs the same
// change here.
//
//   - holds: the registers the value's operand keeps until the instruction
//     that uses it is written. A constant or a variable holds none (#5,
//     T.I(FP)); a computed value holds the one it is in; an array element
//     holds its index's register (T.A(FP)[R0]), and under /OPTIMIZE may
//     hold two, a base address and an index (8(R1)[R0]).
//   - peak: the most registers in use at any moment while the operand is
//     being made, those it holds at the end included.
//
// For an operation on two operands, the first is made, and then held while
// the second is made: the peak is the larger of the first's peak and the
// first's holds plus the second's peak. Which goes first matters: the
// harder one should, while nothing is held yet.
//
// # Two measures
//
// The code generator's first measure, need, is the textbook one (Sethi
// and Ullman's numbering), which supposes every operand holds exactly one
// register or none. It decides the order of an operation's operands, and
// it is kept for that: the code written without /OPTIMIZE must stay what
// it was, instruction for instruction (it is held to what VMS assembled).
// But it undercounts an operand that holds a register where it supposes
// none (a member of a structure a pointer addresses) or two where it
// supposes one, so fitting goes by both: a value fits when neither need
// nor peak, the exact count, is more than the registers there are.
//
// # The floor
//
// However much is spilled, some things can't be computed in one register:
// an element of an array in an enclosing block has that block's frame
// address in one register while its index is in another. Two registers
// (minRegisters) are enough for anything once its parts are spilled. So a
// part that would be left fewer than two, because of what is held around
// it, is spilled whole, computed while all the registers are free (sub).
// The statements' code (routine.go and the rest) keeps to the same floor
// from its side: an instruction with several memory operands narrows each
// to one register where the ones after it would be left short (at).

// minRegisters is the fewest free registers that fitting can bring any
// value within.
const minRegisters = 2

// VerifyRegisters makes the code generator check, for every operand it
// makes, that the operand holds the registers this file's holds says it
// does and took no more than its peak, and panic if not. The tests set it
// (in an init function, before any compilation runs); govax doesn't, since
// a miscount that happens to leave enough registers is harmless.
var VerifyRegisters bool

// need is how many registers computing v takes, by Sethi and Ullman's
// rule. A constant or a variable needs none, since a VAX instruction takes
// it where it is (#5, SQUARES.I(FP)). An operation needs one for its value;
// if both its operands need registers, as many as the harder one, or one
// more when they need as many each, since the first's value is held while
// the second is computed. Computing the harder operand first is what makes
// that the least: with a value held, the easier one still has room.
//
// It is the measure that orders an operation's operands (rightFirst); see
// the file's comment for why peak, the exact count, is beside it.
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

// memNeed is need's count for a place: its index's and its frame's, each
// at least one. Under /OPTIMIZE a place at an offset from an address in
// memory (a parameter's member, P->X) has the address in a register too
// (placeOptimized's base).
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
	return m.Deferred && m.Offset != 0 && m.Slot != nil && !m.Slot.InRegister
}

// needPair is need of an operation on two operands.
func (g *routineGen) needPair(left, right ir.Value) int {
	a, b := g.need(left), g.need(right)
	if a == b {
		return a + 1
	}

	return max(a, b, 1)
}

// holds is how many registers v's operand keeps (operand): none for a
// constant or a variable used where it is, a place's own count for a
// value read from memory (shape), and one for anything computed.
func (g *routineGen) holds(v ir.Value) int {
	switch v := v.(type) {
	case *ir.Const, *ir.Symbolic, *ir.Register, *ir.Arg:
		return 0
	case *ir.Load:
		_, keeps := g.shape(v.From, int(v.W))

		return keeps
	}

	return 1
}

// peak is the most registers in use while v's operand is made (operand),
// those it holds afterwards included.
func (g *routineGen) peak(v ir.Value) int {
	switch v := v.(type) {
	case *ir.Const, *ir.Symbolic, *ir.Register, *ir.Arg:
		return 0
	case *ir.Load:
		most, _ := g.shape(v.From, int(v.W))

		return most
	}

	return g.computePeak(v)
}

// computePeak is the most registers in use while v is computed into a
// register (compute): at least the one it ends in. Each case follows
// compute's.
func (g *routineGen) computePeak(v ir.Value) int {
	switch v := v.(type) {
	case *ir.Load:
		most, _ := g.shape(v.From, int(v.W))

		return max(most, 1)

	case *ir.Addr:
		_, size := addressSuffix(v.Of)
		most, _ := g.shape(v.Of, size)

		return max(most, 1)

	case *ir.Convert:
		return max(g.peak(v.From), 1)

	case *ir.Op:
		if v.Right == nil {
			return max(g.peak(v.Left), 1)
		}

		if v.Kind == ir.BitAnd {
			if _, ok := v.Right.(*ir.Const); ok {
				return max(g.peak(v.Left), 1)
			}

			// The complement's register is taken while both operands are
			// held (bitAnd).
			return max(g.pairPeak(v.Left, v.Right), g.holds(v.Left)+g.holds(v.Right)+1)
		}

		return max(g.pairPeak(v.Left, v.Right), 1)

	case *ir.Wide:
		return max(g.pairPeak(v.Left, v.Right), 1)

	case *ir.Field:
		// The position, then the size, then the place, each held while
		// the next is made. (A position or a size is a "leaf", which is
		// not always free: one in an enclosing block's frame holds the
		// register the frame's address is in.)
		pos, size := g.bitPosition(v.At.Bit, 0), v.Size
		at, _ := g.shape(byteMem(v.At), 1)
		held := g.holds(pos) + g.holds(size)

		return max(g.peak(pos), g.holds(pos)+g.peak(size), held+at, 1)

	case *ir.BitOrder:
		// The left operand in a register, the right held beside it, and
		// then the result's register beside both (bitOrder).
		return max(g.computePeak(v.Left), 1+g.peak(v.Right), 2+g.holds(v.Right))
	}

	return 1
}

// pairPeak is the most registers in use while an operation's two operands
// are made, in the order pair makes them: the first's peak, or what the
// first holds with the second's peak.
func (g *routineGen) pairPeak(left, right ir.Value) int {
	first, second := left, right
	if g.rightFirst(left, right) {
		first, second = right, left
	}

	return max(g.peak(first), g.holds(first)+g.peak(second))
}

// rightFirst reports whether an operation's right operand is made before
// its left one. Without /OPTIMIZE that is when it needs more registers by
// need, as it has always been. Under /OPTIMIZE, where an operand may hold
// two registers, it is whichever order has the lower peak, and need's
// answer when they are the same.
func (g *routineGen) rightFirst(left, right ir.Value) bool {
	byNeed := g.need(right) > g.need(left)
	if !g.opts.Optimize {
		return byNeed
	}

	leftFirst := max(g.peak(left), g.holds(left)+g.peak(right))
	rightFirst := max(g.peak(right), g.holds(right)+g.peak(left))

	if leftFirst != rightFirst {
		return rightFirst < leftFirst
	}

	return byNeed
}

// shape is the two counts of a place's operand (place): the most
// registers in use while it is made, and those it keeps. It follows place
// without /OPTIMIZE and placeOptimized with, case by case.
func (g *routineGen) shape(m ir.Mem, size int) (peak, keeps int) {
	scaled := m.Scale == size || (size == 1 && m.Scale == 1)

	if g.opts.Optimize {
		// The base (placeOptimized's base): another activation's frame
		// address, or the address a member is at an offset from, in a
		// register; anything else is an operand as it is.
		basePeak, base := 0, 0

		switch _, inCell := cellOf(m.Frame); {
		case m.Frame != nil && inCell && !(m.Deferred && m.Offset != 0):
			// The frame's address is in a register cell, used where it
			// is.
		case m.Frame != nil && inCell:
			basePeak, base = 1, 1
		case m.Frame != nil:
			basePeak, base = g.computePeak(m.Frame), 1
		case needsAddress(m):
			basePeak, base = 1, 1
		}

		if m.Index == nil {
			return basePeak, base
		}

		// An index a register cell holds, of the operand's own scale, is
		// used where it is.
		if _, ok := cellOf(m.Index); ok && scaled {
			return basePeak, base
		}

		// The index is computed while the base is held.
		peak = max(basePeak, base+g.computePeak(m.Index))

		if scaled || size == 1 {
			return peak, base + 1
		}

		// A wider operand at an offset in bytes: the element's address is
		// made in the index's register and the base's given back.
		return peak, 1
	}

	// A member a register cell's pointer addresses (memberPlace).
	if m.Deferred && m.Offset != 0 && m.Index == nil && m.Frame == nil && m.Slot != nil && m.Slot.InRegister {
		return 0, 0
	}

	// An offset past an address becomes an index of bytes, or part of
	// one, computed into a register.
	offsetIndex := m.Deferred && m.Offset != 0
	index := 0

	switch {
	case m.Index != nil:
		index = g.computePeak(m.Index)
	case offsetIndex:
		index = 1
	}

	if m.Frame != nil {
		// framePlace: the frame's address in a register, the index
		// computed beside it, and the element's address left in the first.
		frame := g.computePeak(m.Frame)
		if index == 0 {
			return frame, 1
		}

		return max(frame, 1+index), 1
	}

	if index == 0 {
		return 0, 0
	}

	if _, ok := cellOf(m.Index); ok && scaled && !offsetIndex {
		return 0, 0
	}

	return index, 1
}

// baseHeld is the registers a place's base keeps while its index is
// computed: one for another activation's frame, and under /OPTIMIZE one
// for the address a member is at an offset from.
func (g *routineGen) baseHeld(m ir.Mem) int {
	if m.Frame != nil || (g.opts.Optimize && needsAddress(m)) {
		return 1
	}

	return 0
}

// weight is the measure fitting goes by: the larger of need and peak (the
// file's comment says why there are two).
func (g *routineGen) weight(v ir.Value) int {
	return max(g.need(v), g.peak(v))
}

// room is how many registers are free now.
func (g *routineGen) room() int {
	n := 0

	for _, taken := range g.inUse {
		if !taken {
			n++
		}
	}

	return n
}

// verified is operand's check under VerifyRegisters: make is the function
// that makes v's operand, run between two counts of the registers held.
func (g *routineGen) verified(v ir.Value, make func() operand) operand {
	before, high := numRegisters-g.room(), g.high
	g.high = before

	o := make()

	if got, want := numRegisters-g.room()-before, g.holds(v); got != want {
		panic(fmt.Sprintf("codegen: %s: an operand (%T) holds %d registers where the count says %d", g.r.Name, v, got, want))
	}

	if got, most := g.high-before, g.peak(v); got > most {
		panic(fmt.Sprintf("codegen: %s: an operand (%T) took %d registers where the count says %d", g.r.Name, v, got, most))
	}

	g.high = max(high, g.high)

	return o
}

// fit returns v with any part that would take it past the registers free
// now computed first into a spill slot in the frame ($Xn) and loaded from
// there. The code computing those parts is written now, before the code
// that uses them: a value has no side effects, so the order doesn't
// matter. Only a deeply nested expression needs this: one needing seven
// registers by need has at least 64 leaves.
func (g *routineGen) fit(v ir.Value) ir.Value {
	return g.fitIn(v, g.room())
}

// fitIn is fit with only n registers to use, all of them free now: fewer
// than there are while something else is held (an indexed target's index,
// routine.go's assign). The value returned has a weight of n or less,
// given that n is at least minRegisters or the value fits already; a part
// with less room than that goes through sub.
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
		// The position and the size are made operands that compute
		// nothing (leaf). One read from an enclosing block's frame still
		// holds a register; where that would leave the place short, it is
		// read into a spill slot too.
		pos, size := g.bitPosition(v.At.Bit, n), g.leaf(v.Size, n)

		if n-g.holds(pos)-g.holds(size) < minRegisters {
			pos, size = g.unheld(pos), g.unheld(size)
		}

		at := g.fitMem(byteMem(v.At), n-g.holds(pos)-g.holds(size))
		at.Bit = pos

		return &ir.Field{At: at, Size: size, Signed: v.Signed}

	case *ir.BitOrder:
		// A BitOrder fits as an operation of its two operands does, with a
		// register more for its result.
		var left, right ir.Value

		if n-1 >= minRegisters {
			op := g.fitOp(&ir.Op{Kind: ir.Add, Left: v.Left, Right: v.Right}, n-1).(*ir.Op)
			left, right = op.Left, op.Right
		} else {
			left, right = g.fitIn(v.Left, n), g.sub(v.Right, n-1, n)
		}

		// The right operand is held beside the left one's register and
		// the result's.
		if 2+g.holds(right) > n || 1+g.peak(right) > n {
			right = g.unheld(right)
		}

		return &ir.BitOrder{Left: left, Right: right}
	}

	return v
}

// sub is fitIn for a part of a value that has n registers while the rest
// of the value holds others, all being the registers free now, before any
// of the value is computed. A part left fewer than minRegisters, which
// fitIn can't always bring it within, is computed whole into a spill slot
// now, while it has them all.
func (g *routineGen) sub(v ir.Value, n, all int) ir.Value {
	if n >= minRegisters || g.weight(v) <= n {
		return g.fitIn(v, n)
	}

	return g.spill(g.fitIn(v, all))
}

// unheld is v as an operand that holds no register: v itself if it holds
// none, else read into a spill slot. v is one that takes at most
// minRegisters to compute (a leaf, or a value already fitted).
func (g *routineGen) unheld(v ir.Value) ir.Value {
	if g.holds(v) == 0 {
		return v
	}

	return g.spill(v)
}

// leaf is v as an operand that computes nothing: a constant, a symbol's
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

// bitPosition is a bit field's position as an operand that computes
// nothing (leaf): #0 for none.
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

// fitMem is a place with its parts fitted into n registers, all free now:
// its frame's address, computed first, and its index, computed while the
// base is held (baseHeld).
func (g *routineGen) fitMem(m ir.Mem, n int) ir.Mem {
	all := n

	if m.Frame != nil {
		// Another activation's frame, held in a register while the place
		// is used: its static link's walk spilled if it needs too many.
		limit := max(n-1, 1)

		m.Frame = g.sub(m.Frame, limit, all)
		for g.weight(m.Frame) > limit {
			m.Frame = g.spill(m.Frame)
		}
	}

	n = max(n-g.baseHeld(m), 0)

	if m.Index != nil {
		m.Index = g.sub(m.Index, n, all)
		for g.weight(m.Index) > n {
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

// fitOp fits an operation into limit registers, spilling its harder
// operand until it fits. While it is need that is over, the harder
// operand is the one need says, as it has always been; once only peak is,
// the one peak says.
func (g *routineGen) fitOp(v *ir.Op, limit int) ir.Value {
	n := &ir.Op{Kind: v.Kind, Left: g.fitIn(v.Left, limit)}
	if v.Right != nil {
		n.Right = g.fitIn(v.Right, limit)
	}

	for {
		measure := g.need
		if g.need(n) <= limit {
			if g.peak(n) <= limit {
				break
			}

			measure = g.peak
		}

		// Nothing left to spill: both operands are in memory already.
		if g.weight(n.Left) == 0 && (n.Right == nil || g.weight(n.Right) == 0) {
			break
		}

		if n.Right == nil || measure(n.Left) >= measure(n.Right) {
			n.Left = g.spill(n.Left)
		} else {
			n.Right = g.spill(n.Right)
		}
	}

	return n
}

// at is the operand for place m, size bytes wide, in an instruction that
// has more other memory operands still to make after this one: the place
// fitted into the registers free now, and its operand narrowed to one
// register (single) if, holding two, it would leave the later ones fewer
// than minRegisters each.
func (g *routineGen) at(m ir.Mem, size, more int) operand {
	o := g.place(g.fitMem(m, g.room()), size)

	if o.also > 0 && g.room() < minRegisters*more {
		o = g.single(o, size)
	}

	return o
}

// single is an operand that holds two registers, a base and an index
// (8(R1)[R0], placeOptimized), made one that holds one: the place's
// address computed into the index's register, and the base's given back.
//
//	MOVAL 8(R1)[R0],R0      the operand is then (R0)
//
// The MOVA instruction is the one of the operand's size, since the index
// is multiplied by that.
func (g *routineGen) single(o operand, size int) operand {
	if o.also == 0 {
		return o
	}

	letter := map[int]string{1: "B", 2: "W", 4: "L", 8: "Q", 16: "O"}[size]
	g.emit("MOVA"+letter, "", o.text, register(o.reg))
	g.inUse[o.also-1] = false

	return operand{text: "(" + register(o.reg) + ")", reg: o.reg}
}
