package opt

import (
	"math"

	"github.com/tucats/govax/internal/pli/ir"
)

// Ranges: between which two numbers a value must lie.
//
// # Why the optimizer wants to know
//
// Many rewrites are right only if some value can't be too big or too
// small. Two examples from simplify.go, which uses this file:
//
//   - MOD(X, 7) is X - (X/7)*7, and then 7 more if that came out
//     negative, which it can only if X is negative. If X is known to be 0
//     or more, the test for negative and the addition go.
//   - (X + 5) - 3 may be written X + 2 only if X + 5 can't overflow: if
//     it could, the first form would raise FIXEDOVERFLOW for an X the
//     second form accepts, and a program compiled with /OPTIMIZE must
//     raise the conditions it raises without (Decision 3 of
//     docs/planning/PHASE-205 - PLI performance.md).
//
// # What is known
//
// A range (an interval) is a lowest and a highest value, both included.
// Every longword lies in [-2^31, 2^31-1]; the useful ranges are narrower:
//
//   - a constant is itself;
//   - a FIXED BINARY(15) or (7) variable's value, read from its word or
//     byte, fits the word or byte;
//   - a bit string of n bits read as a number (RANK's eight bits, a
//     BIT(1) flag) is from 0 to 2^n - 1;
//   - x & m for a mask m of 0 or more is from 0 to m;
//   - sums, differences, products, and quotients have the ranges
//     arithmetic gives them from their operands';
//   - and a variable has the range of everything stored into it (below).
//
// A range is always a promise that can be kept: when nothing is known,
// it is the whole longword. An operation that would overflow traps
// instead of producing a value, so its result, when there is one, is
// still in the longword's range.
//
// # A variable's range
//
// A variable of the routine's own that only its own statements store
// into, a whole longword at a time (the same kind the register allocator
// may keep in a register), can only hold a value some store gave it. So
// its range is the smallest that holds every stored value's range. The
// stored values may depend on other variables' ranges, and on its own
// (I = I + 1), so the ranges are worked out together, by repeating until
// nothing changes:
//
//	N = 17;                          N is [17, 17]
//	N = MOD(N * 57 + 91, 211);       and [0, 210]: N is [0, 210]
//
// A variable that is stepped in a loop would take two thousand million
// rounds to reach its top that way, so after a few rounds any end of a
// range that is still moving is taken to its limit at once (compiler
// texts call this widening): I, started at 1 and stepped by 1, is [1,
// 2^31-1], which still says the useful thing, that I isn't negative.
//
// "Variable" here means one life of a slot, a web (webs.go), not the
// slot: lowering uses one temporary slot for one unrelated value after
// another, and the range of a MOD's remainder mustn't be widened by the
// call's result that the same slot held ten statements earlier. A read's
// range is its own web's, so asking for a range means saying where the
// read is (ranges.at).
//
// A web's range holds wherever the web is read. What holds only in some
// places ("I is at most 500 inside this loop", which the loop's test
// says) is flowranges.go's, and a read's range is the part the two
// share.
//
// # Variables read before they are given a value
//
// A PL/I variable that a program reads before assigning has whatever its
// storage held. Such a program is wrong, but it must not go wrong
// differently with /OPTIMIZE, so a web that may be read before it is
// stored (web.entry) has no range.

// interval is a range of values, both ends included. A lo above its hi
// means no value at all: the range of a variable nothing has been found
// to store into yet, while the ranges are being worked out.
type interval struct {
	lo, hi int64
}

// The range of every longword, and the range of no value.
var (
	wholeLong = interval{math.MinInt32, math.MaxInt32}
	noValue   = interval{1, 0}
)

func (a interval) empty() bool { return a.lo > a.hi }

// within reports whether every value of a is one of b's.
func (a interval) within(b interval) bool {
	return a.empty() || (a.lo >= b.lo && a.hi <= b.hi)
}

// isLong reports whether every value of a fits a longword, so that an
// operation whose exact result is in a can't overflow.
func (a interval) isLong() bool { return a.within(wholeLong) }

// join is the smallest range holding both a and b.
func (a interval) join(b interval) interval {
	switch {
	case a.empty():
		return b
	case b.empty():
		return a
	}

	return interval{min(a.lo, b.lo), max(a.hi, b.hi)}
}

// clamp is the part of a that a longword can hold: what an operation's
// result is in when the operation didn't trap.
func (a interval) clamp() interval {
	if a.empty() {
		return a
	}

	return interval{max(a.lo, wholeLong.lo), min(a.hi, wholeLong.hi)}
}

// The exact ranges of a sum, a difference, and a product, before any
// overflow: the ends are int64s, which hold any result of two longwords.
func (a interval) add(b interval) interval { return interval{a.lo + b.lo, a.hi + b.hi} }
func (a interval) sub(b interval) interval { return interval{a.lo - b.hi, a.hi - b.lo} }

func (a interval) mul(b interval) interval {
	p := []int64{a.lo * b.lo, a.lo * b.hi, a.hi * b.lo, a.hi * b.hi}

	return interval{min(p[0], p[1], p[2], p[3]), max(p[0], p[1], p[2], p[3])}
}

// ranges are what is known of a routine's values' ranges.
type ranges struct {
	// ws are the webs of the slots that have ranges: those of the
	// routine's own that only its statements store into (privateLongs).
	// webs are their ranges.
	ws   *webSet
	webs map[*web]interval

	// at is where the value being asked about is read: a variable's
	// range is that of the web the read there belongs to.
	at site

	// flow are the ranges by place (flowranges.go), nil if there are
	// none, and env the ranges of flow's variables where at says, nil
	// if nothing is known there. envBlock and envAt are how far moveTo
	// has brought env.
	flow     *flowRanges
	env      []interval
	envBlock *ir.Block
	envAt    int
}

// newRanges works out routine r's ranges.
func newRanges(r *ir.Routine, s *Storage) *ranges {
	rg := &ranges{webs: map[*web]interval{}}

	private := privateLongs(r, s)
	if len(private) == 0 || len(r.Blocks) == 0 || !flat(r) {
		return rg
	}

	g := NewGraph(r)
	rg.ws = findWebs(r, g, private, nil)

	// The ranges by place are found last, from the ranges by web.
	defer rg.findFlow(r, g, private)

	// Every store into a web that has a range, with the value stored
	// (nil for a store whose value isn't a longword expression: a call's
	// result, a conversion's).
	type store struct {
		web   *web
		at    site
		value ir.Value
	}

	var stores []store

	for _, w := range rg.ws.webs {
		if w.entry {
			continue
		}

		rg.webs[w] = noValue

		for _, at := range w.stores {
			st := store{web: w, at: at}

			if a, ok := at.block.Stmts[at.at].(*ir.Assign); ok {
				st.value = a.Value
			}

			stores = append(stores, st)
		}
	}

	// Round after round until nothing changes. A range only ever grows,
	// and after the first few rounds a growing end jumps to its limit, so
	// the rounds end.
	const patient = 4

	for round := 0; ; round++ {
		changed := false

		for _, st := range stores {
			stored := wholeLong

			if st.value != nil {
				rg.at = st.at
				stored = rg.of(st.value)
			}

			old := rg.webs[st.web]
			grown := old.join(stored)

			if grown == old {
				continue
			}

			if round >= patient && !old.empty() {
				if grown.lo < old.lo {
					grown.lo = wholeLong.lo
				}

				if grown.hi > old.hi {
					grown.hi = wholeLong.hi
				}
			}

			rg.webs[st.web] = grown
			changed = true
		}

		if !changed {
			break
		}
	}

	return rg
}

// ofSlot is the range of a slot read where rg.at says, and whether it has
// one.
func (rg *ranges) ofSlot(slot *ir.Slot) (interval, bool) {
	if rg.ws == nil {
		return wholeLong, false
	}

	w := rg.ws.read[siteSlot{rg.at, slot}]
	if w == nil {
		return wholeLong, false
	}

	known, ok := rg.webs[w]

	return known, ok
}

// of is the range of a value. While the ranges are being worked out, a
// value that reads a variable no store has reached yet has no range
// (noValue), and neither has anything computed from it.
func (rg *ranges) of(v ir.Value) interval {
	switch v := v.(type) {
	case *ir.Const:
		return interval{v.Value, v.Value}

	case *ir.Load:
		switch v.W {
		case ir.Byte:
			return interval{math.MinInt8, math.MaxInt8}
		case ir.Word:
			return interval{math.MinInt16, math.MaxInt16}
		}

		if plainSlot(v.From) {
			known, ok := rg.ofSlot(v.From.Slot)
			if !ok {
				known = wholeLong
			}

			// What is known of the variable just here (flowranges.go),
			// if that narrows it. (The two can only fail to overlap in
			// code that is never reached.)
			if rg.env != nil {
				if n, ok := rg.flow.slots[v.From.Slot]; ok {
					here := rg.env[n]
					if both := (interval{max(known.lo, here.lo), min(known.hi, here.hi)}); !known.empty() && !both.empty() {
						known = both
					}
				}
			}

			return known
		}

	case *ir.Convert:
		// To a wider type the value is the same; to a narrower one, it is
		// the same if it fits, and a trap if not.
		from := rg.of(v.From)
		if from.empty() {
			return from
		}

		to := widthRange(v.To)

		return interval{max(from.lo, to.lo), min(from.hi, to.hi)}

	case *ir.Field:
		// n bits read as a number: unsigned from 0, signed in two's
		// complement.
		if n, ok := v.Size.(*ir.Const); ok && n.Value >= 1 && n.Value < 32 {
			if v.Signed {
				return interval{-(int64(1) << (n.Value - 1)), int64(1)<<(n.Value-1) - 1}
			}

			return interval{0, int64(1)<<n.Value - 1}
		}

		if n, ok := v.Size.(*ir.Const); ok && n.Value == 0 {
			return interval{0, 0}
		}

	case *ir.BitOrder:
		return interval{-1, 1}

	case *ir.Op:
		return rg.ofOp(v)
	}

	return wholeLong
}

// widthRange is every value a signed integer of width w can hold: a
// byte's -128 to 127, a word's -32768 to 32767, a longword's.
func widthRange(w ir.Width) interval {
	bits := uint(8 * w)

	return interval{-(int64(1) << (bits - 1)), int64(1)<<(bits-1) - 1}
}

// ofOp is the range of an operation's result.
func (rg *ranges) ofOp(v *ir.Op) interval {
	a := rg.of(v.Left)
	if a.empty() {
		return a
	}

	if v.Kind == ir.Neg {
		return interval{-a.hi, -a.lo}.clamp()
	}

	b := rg.of(v.Right)
	if b.empty() {
		return b
	}

	switch v.Kind {
	case ir.Add:
		return a.add(b).clamp()
	case ir.Sub:
		// x - (x / k) * k, the remainder of x divided by a positive
		// constant k, as MOD is lowered: at most k - 1 in size, with x's
		// sign (DIVL truncates toward zero).
		if k, ok := remainderBy(v); ok {
			switch {
			case a.lo >= 0:
				return interval{0, k - 1}
			case a.hi <= 0:
				return interval{-(k - 1), 0}
			}

			return interval{-(k - 1), k - 1}
		}

		return a.sub(b).clamp()
	case ir.Mul:
		return a.mul(b).clamp()

	case ir.Div:
		// A quotient is no larger than its dividend (the divisor is at
		// least 1 in size, or the division traps), and for a divisor
		// that is one positive constant it is the ends' quotients, since
		// dividing by a positive number keeps values in order.
		if b.lo == b.hi && b.lo > 0 {
			return interval{a.lo / b.lo, a.hi / b.lo}
		}

		size := max(-a.lo, a.hi)

		return interval{-size, size}.clamp()

	case ir.BitAnd:
		// The bits two numbers share are no more than either has, if
		// either is 0 or more (its sign bit is clear, so the result's
		// is).
		switch {
		case a.lo >= 0 && b.lo >= 0:
			return interval{0, min(a.hi, b.hi)}
		case a.lo >= 0:
			return interval{0, a.hi}
		case b.lo >= 0:
			return interval{0, b.hi}
		}

	case ir.BitOr, ir.BitXor:
		// Of two numbers of 0 or more, with no bit above the larger's
		// highest.
		if a.lo >= 0 && b.lo >= 0 {
			top := int64(1)
			for top <= max(a.hi, b.hi) {
				top <<= 1
			}

			return interval{0, top - 1}
		}
	}

	return wholeLong
}

// remainderBy reports whether v is x - (x / k) * k for one variable x
// and a constant k above 0, and gives k.
func remainderBy(v *ir.Op) (int64, bool) {
	product, ok := isOp(v.Right, ir.Mul)
	if !ok {
		return 0, false
	}

	k, ok := constOf(product.Right)
	if !ok || k <= 0 {
		return 0, false
	}

	quotient, ok := isOp(product.Left, ir.Div)
	if !ok {
		return 0, false
	}

	if d, ok := constOf(quotient.Right); !ok || d != k {
		return 0, false
	}

	x, okX := v.Left.(*ir.Load)
	y, okY := quotient.Left.(*ir.Load)

	if !okX || !okY || !plainSlot(x.From) || !plainSlot(y.From) || x.From.Slot != y.From.Slot || x.W != ir.Long || y.W != ir.Long {
		return 0, false
	}

	return k, true
}

// eachStmt calls f on each statement of a list, and on the statements
// inside any of them (a When's, a comparison's), where flatten.go hasn't
// run.
func eachStmt(list []ir.Stmt, f func(ir.Stmt)) {
	var cond func(ir.Cond)

	cond = func(c ir.Cond) {
		switch c := c.(type) {
		case *ir.Cmp:
			eachStmt(c.Before, f)
		case *ir.TextCmp:
			eachStmt(c.Before, f)
		case *ir.DecimalCmp:
			eachStmt(c.Before, f)
		case *ir.FloatCmp:
			eachStmt(c.Before, f)
		case *ir.And:
			cond(c.Left)
			cond(c.Right)
		case *ir.Or:
			cond(c.Left)
			cond(c.Right)
		case *ir.Not:
			cond(c.Of)
		}
	}

	for _, st := range list {
		f(st)

		if w, ok := st.(*ir.When); ok {
			cond(w.If)
			eachStmt(w.Then, f)
			eachStmt(w.Else, f)
		}
	}
}

// privateLongs are the routine's longword variables and temporaries that
// nothing but its own statements can read or change, and that they read
// and change only whole: the slots the register allocator may keep in
// registers (registers.go's cellCandidates), whatever their use.
func privateLongs(r *ir.Routine, s *Storage) map[*ir.Slot]bool {
	private := map[*ir.Slot]bool{}

	for slot := range cellCandidates(r, s) {
		// A slot whose address goes to a PLIGRTL routine that stores
		// through it (GET LIST's target) may be a register cell, with care
		// around those calls, but its value is no longer only what the
		// routine's statements stored. One that PLIGRTL only reads (a
		// PUT LIST item) is.
		// The same of a slot given to a procedure it is confined to
		// (confined.go) that may store through its parameter.
		if !s.sum.givenWritten(slot) {
			private[slot] = true
		}
	}

	return private
}
