package opt

import (
	"slices"

	"github.com/tucats/govax/internal/pli/ir"
)

// Ranges that depend on where a value is read.
//
// # The idea
//
// ranges.go finds one range for each life of a variable: the smallest
// that holds everything stored into it. That says nothing useful of a
// loop's counter:
//
//	DO I = 1 TO 500;
//	    ...
//	END;
//
// I is stored 1, and then I + 1 over and over; the range of everything
// stored is "1 or more". Yet inside the loop I is at most 500, because
// the loop's test says so: control gets to the body only when I <= 500
// was true. This file adds what tests say.
//
// It matters most for a FIXED BINARY(15) counter (words.go). Each store
// into one checks that the value fits a word,
//
//	I = I + 1          ADDL3 #1,R5,R0 / CVTLW R0,R0 / CVTWL R0,R5
//
// and the check can go only if I + 1 is known to fit: here it is at most
// 501. Without the check the step is INCL R5, and with the test after it
// the one instruction AOBLEQ.
//
// # How it works
//
// For each block, a range for every variable at the block's top (the
// same variables ranges.go follows: longwords only the routine's own
// statements store). Then, in the block:
//
//   - an assignment gives its variable the range of the value assigned,
//     worked out from the ranges the variables have at that statement;
//   - any other statement that stores into one (a call's result) leaves
//     it any longword;
//   - and where the block ends in a test, each way out of it learns what
//     the test says. On the way taken when I <= LIMIT is true, I is no
//     more than LIMIT's highest value; on the other way, I is more than
//     LIMIT's lowest. A test made with & gives both its parts' news on
//     the way taken when it is true (both parts were), and one made with
//     | does on the way taken when it is false (neither was).
//
// A block's ranges at its top are, for each variable, the smallest range
// holding what every block that leads to it leaves on its way there. A
// way a test shows can't be taken (I <= 500 false, when I is known to be
// 3) leaves nothing.
//
// A loop makes that circular: the body's ranges depend on the bottom's,
// which depend on the body's. So the ranges are found by rounds, as
// ranges.go's are. They start with nothing known to reach any block but
// the routine's entries, and each round widens them with what the round
// before found, until a round changes nothing. A counter stepped by 1
// would take one round per trip, so after a few rounds an end of a range
// that still moves isn't moved by one more step but jumps: to the next
// of the variable's marks, the numbers its range is likely to stop at.
// Those are the values the routine's tests compare it with (500 here,
// and the numbers either side), the limits of a byte and a word, and at
// last the limits of a longword. So I's range in the body goes 1 to 1, 1
// to 2, 1 to 3, and then 1 to 500, where it stays: I + 1 at the bottom
// is at most 501, and on the way back up the test cuts that to 500.
// (Compiler texts call the jump widening, and the marks its thresholds.)
//
// A jump may overshoot. Whatever the rounds end with is safe, though:
// every value the program can produce is inside it. And from safe
// ranges, working each block's ranges out once more gives ranges that
// are safe too, and sometimes narrower, so two such further rounds are
// made. (Narrowing, in the texts.) They can't always undo an overshoot,
// which is why the marks matter: where a loop holds another loop, the
// inner one passes the outer counter's too-wide range round and round
// itself, and no further round shrinks it.
//
// # What a range here promises
//
// The same as ranges.go's: when control is at the statement, the
// variable's value is in the range. The entries of a routine promise
// nothing, so everything is any longword there: the first block, an
// ENTRY statement's, and a block reached from outside by a GOTO out of a
// nested procedure or an ON-unit, where the variables hold what they held
// when the stack was unwound.
//
// A read's range is this file's and ranges.go's both: the value is in
// each, so it is in the part they share.

// flowRanges are the ranges of a routine's variables at each block's top.
type flowRanges struct {
	// slots numbers the variables followed; a state is a range for
	// each, by number.
	slots map[*ir.Slot]int

	// in is the state at each block's top; a block not there was never
	// found to be reached.
	in map[*ir.Block][]interval

	// marks are, for each variable, the values an end of its range jumps
	// to when it keeps moving, in ascending order.
	marks [][]int64
}

// findFlow works out the routine's ranges by place. rg has the ranges by
// web already (they are used while these are found), and private are the
// variables followed.
func (rg *ranges) findFlow(r *ir.Routine, g *Graph, private map[*ir.Slot]bool) {
	fl := &flowRanges{slots: map[*ir.Slot]int{}, in: map[*ir.Block][]interval{}}

	// Numbered in the frame's order, then the parameters' slots, which
	// are in no frame (as findWebs numbers them).
	for _, list := range [][]*ir.Slot{r.Slots, r.Params} {
		for _, slot := range list {
			if _, seen := fl.slots[slot]; private[slot] && !seen {
				fl.slots[slot] = len(fl.slots)
			}
		}
	}

	if len(fl.slots) == 0 {
		return
	}

	rg.flow = fl
	rg.findMarks(g)

	anything := make([]interval, len(fl.slots))
	for i := range anything {
		anything[i] = wholeLong
	}

	// out is the state at each block's bottom, before its test.
	out := map[*ir.Block][]interval{}

	// arriving is the state at b's top that the blocks before it leave:
	// nil if none of them is known to get there.
	arriving := func(b *ir.Block) []interval {
		if g.IsEntry(b) {
			return anything
		}

		var state []interval

		for _, p := range g.Preds(b) {
			if out[p] == nil {
				continue
			}

			for _, way := range rg.leaving(p, b, out[p]) {
				if state == nil {
					state = append([]interval(nil), way...)

					continue
				}

				for i := range state {
					state[i] = state[i].join(way[i])
				}
			}
		}

		return state
	}

	// The first stage: rounds that only widen, and after a block has
	// been widened patient times, an end that moves jumps to its
	// variable's next mark.
	const patient = 3

	visits := map[*ir.Block]int{}

	for changed := true; changed; {
		changed = false

		for _, b := range g.Order {
			state := arriving(b)
			if state == nil {
				continue
			}

			if old := fl.in[b]; old != nil {
				same := true

				for i := range state {
					grown := old[i].join(state[i])

					if grown != old[i] {
						same = false

						if visits[b] >= patient {
							if grown.lo < old[i].lo {
								grown.lo = markBelow(fl.marks[i], grown.lo)
							}

							if grown.hi > old[i].hi {
								grown.hi = markAbove(fl.marks[i], grown.hi)
							}
						}
					}

					state[i] = grown
				}

				if same {
					continue
				}
			}

			fl.in[b] = state
			out[b] = rg.through(b, state)
			visits[b]++
			changed = true
		}
	}

	// The second stage: each block's ranges from what now leads to it,
	// twice over.
	for range 2 {
		for _, b := range g.Order {
			if state := arriving(b); state != nil {
				fl.in[b] = append([]interval(nil), state...)
				out[b] = rg.through(b, fl.in[b])
			}
		}
	}

	rg.env, rg.envBlock = nil, nil
}

// findMarks gathers each variable's marks: the ends of the ranges its
// tests compare it with, and one either side of each (a loop that tests
// I <= 500 leaves I at 501), then the limits every variable has.
func (rg *ranges) findMarks(g *Graph) {
	fl := rg.flow

	found := make([]map[int64]bool, len(fl.slots))
	for i := range found {
		found[i] = map[int64]bool{}

		for _, limit := range []int64{-32768, -128, -1, 0, 1, 127, 32767} {
			found[i][limit] = true
		}
	}

	var gather func(ir.Cond)

	gather = func(c ir.Cond) {
		switch c := c.(type) {
		case *ir.Not:
			gather(c.Of)
		case *ir.And:
			gather(c.Left)
			gather(c.Right)
		case *ir.Or:
			gather(c.Left)
			gather(c.Right)
		case *ir.Cmp:
			for _, side := range [][2]ir.Value{{c.Left, c.Right}, {c.Right, c.Left}} {
				load, ok := side[0].(*ir.Load)
				if !ok || load.W != ir.Long || !plainSlot(load.From) {
					continue
				}

				n, ok := fl.slots[load.From.Slot]
				if !ok {
					continue
				}

				// (By web: the ranges by place aren't found yet.)
				if other := rg.of(side[1]); !other.empty() {
					for _, v := range []int64{other.lo, other.hi} {
						for _, near := range []int64{v - 1, v, v + 1} {
							if near > wholeLong.lo && near < wholeLong.hi {
								found[n][near] = true
							}
						}
					}
				}
			}
		}
	}

	for _, b := range g.Order {
		if branch, ok := b.End.(*ir.Branch); ok {
			rg.at = site{b, len(b.Stmts)}
			gather(branch.If)
		}
	}

	fl.marks = make([][]int64, len(found))

	for i, set := range found {
		for v := range set {
			fl.marks[i] = append(fl.marks[i], v)
		}

		slices.Sort(fl.marks[i])
	}
}

// markAbove is the lowest of a variable's marks that is v or more, and
// markBelow the highest that is v or less; past the last mark, the
// longword's own limit.
func markAbove(marks []int64, v int64) int64 {
	for _, m := range marks {
		if m >= v {
			return m
		}
	}

	return wholeLong.hi
}

func markBelow(marks []int64, v int64) int64 {
	for _, m := range slices.Backward(marks) {
		if m <= v {
			return m
		}
	}

	return wholeLong.lo
}

// through is the state at the bottom of block b, given the state at its
// top.
func (rg *ranges) through(b *ir.Block, top []interval) []interval {
	state := append([]interval(nil), top...)

	for i, st := range b.Stmts {
		rg.at, rg.env = site{b, i}, state
		rg.step(st, state)
	}

	// (Where the block's test is read.)
	rg.at = site{b, len(b.Stmts)}

	return state
}

// step changes state, the ranges before statement st, to those after it.
func (rg *ranges) step(st ir.Stmt, state []interval) {
	n, ok := rg.flow.slots[definesSlot(st)]
	if !ok {
		return
	}

	stored := wholeLong

	if a, ok := st.(*ir.Assign); ok {
		// (A value with no range yet reads a variable nothing is known
		// to store: any longword will do for it.)
		if v := rg.of(a.Value); !v.empty() {
			stored = v
		}
	}

	state[n] = stored
}

// leaving are the states in which control goes from block p to block b,
// given the state at p's bottom: that state, with what p's test says on
// the way to b. There is one for each way the test can come out that
// leads to b, and none if the test shows control can't go that way.
func (rg *ranges) leaving(p, b *ir.Block, bottom []interval) [][]interval {
	branch, ok := p.End.(*ir.Branch)
	if !ok {
		return [][]interval{bottom}
	}

	rg.at = site{p, len(p.Stmts)}

	var ways [][]interval

	if branch.Then == b {
		ways = append(ways, rg.learn(branch.If, true, bottom)...)
	}

	if branch.Else == b {
		ways = append(ways, rg.learn(branch.If, false, bottom)...)
	}

	return ways
}

// learn is what is known where condition c came out as holds says, given
// the state in which it was tested: a state for each way that can
// happen, none if it can't.
func (rg *ranges) learn(c ir.Cond, holds bool, state []interval) [][]interval {
	switch c := c.(type) {
	case *ir.Not:
		return rg.learn(c.Of, !holds, state)

	case *ir.And, *ir.Or:
		var left, right ir.Cond

		and, isAnd := c.(*ir.And)
		if isAnd {
			left, right = and.Left, and.Right
		} else {
			or := c.(*ir.Or)
			left, right = or.Left, or.Right
		}

		// A & B true, or A | B false: both parts came out the same way,
		// the right one tested in what the left one left.
		if isAnd == holds {
			var ways [][]interval

			for _, way := range rg.learn(left, holds, state) {
				ways = append(ways, rg.learn(right, holds, way)...)
			}

			return ways
		}

		// A & B false, or A | B true: the left part alone settled it, or
		// the left part didn't and the right part did.
		ways := rg.learn(left, holds, state)

		for _, way := range rg.learn(left, !holds, state) {
			ways = append(ways, rg.learn(right, holds, way)...)
		}

		// A long test of many parts has many ways; past a few, nothing
		// is learned, which is always safe to say.
		if len(ways) > 8 {
			break
		}

		return ways

	case *ir.Cmp:
		if len(c.Before) != 0 {
			break
		}

		rel := c.Rel
		if !holds {
			rel = notRelation(rel)
		}

		rg.env = state
		a, b := rg.of(c.Left), rg.of(c.Right)

		if a.empty() || b.empty() {
			break
		}

		// What each side can be, given the other's range and that the
		// relation holds.
		switch rel {
		case ir.Lt:
			a.hi, b.lo = min(a.hi, b.hi-1), max(b.lo, a.lo+1)
		case ir.Le:
			a.hi, b.lo = min(a.hi, b.hi), max(b.lo, a.lo)
		case ir.Gt:
			a.lo, b.hi = max(a.lo, b.lo+1), min(b.hi, a.hi-1)
		case ir.Ge:
			a.lo, b.hi = max(a.lo, b.lo), min(b.hi, a.hi)
		case ir.Eq:
			a = interval{max(a.lo, b.lo), min(a.hi, b.hi)}
			b = a
		case ir.Ne:
			// Only an end of a range can be cut off: I <> 0 with I from
			// 0 to 9 leaves 1 to 9.
			a, b = without(a, b), without(b, a)
		}

		if a.empty() || b.empty() {
			return nil
		}

		learned := state

		for _, side := range []struct {
			v     ir.Value
			known interval
		}{{c.Left, a}, {c.Right, b}} {
			load, ok := side.v.(*ir.Load)
			if !ok || load.W != ir.Long || !plainSlot(load.From) {
				continue
			}

			n, ok := rg.flow.slots[load.From.Slot]
			if !ok || learned[n] == side.known {
				continue
			}

			if &learned[0] == &state[0] {
				learned = append([]interval(nil), state...)
			}

			learned[n] = side.known
		}

		return [][]interval{learned}
	}

	return [][]interval{state}
}

// without is range a, given that its value isn't b's: a less an end of
// it, if b is a single value at that end.
func without(a, b interval) interval {
	if b.lo != b.hi {
		return a
	}

	if a.lo == b.lo {
		a.lo++
	} else if a.hi == b.lo {
		a.hi--
	}

	return a
}

// notRelation is the relation that holds exactly when rel doesn't.
func notRelation(rel ir.Relation) ir.Relation {
	switch rel {
	case ir.Eq:
		return ir.Ne
	case ir.Ne:
		return ir.Eq
	case ir.Lt:
		return ir.Ge
	case ir.Le:
		return ir.Gt
	case ir.Gt:
		return ir.Le
	}

	return ir.Lt
}

// moveTo says where the values asked about next are read: statement i of
// block b, or b's test with i the number of its statements. It keeps
// rg.env, the variables' ranges there, by going through the block's
// statements up to that one. (The simplifier, the one user, asks in
// order, a block at a time, and rewrites each statement after asking
// about it; a rewritten statement stores the same value, so going
// through it gives ranges as good.)
func (rg *ranges) moveTo(b *ir.Block, i int) {
	rg.at = site{b, i}

	if rg.flow == nil {
		return
	}

	if rg.envBlock != b || i < rg.envAt {
		rg.envBlock, rg.envAt, rg.env = b, 0, nil

		if top := rg.flow.in[b]; top != nil {
			rg.env = append([]interval(nil), top...)
		}
	}

	for ; rg.envAt < i; rg.envAt++ {
		if rg.env != nil {
			rg.at = site{b, rg.envAt}
			rg.step(b.Stmts[rg.envAt], rg.env)
		}
	}

	rg.at = site{b, i}
}
