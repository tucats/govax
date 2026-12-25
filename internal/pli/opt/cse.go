package opt

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Common subexpressions: a value a block computes more than once,
// computed once.
//
//	C(I, J) = C(I, J) + A(I, K) * B(K, J);
//
// of 40-by-40 arrays reads three elements, each at a subscript lowering
// writes as I*40 + J, I*40 + K, and K*40 + J; C's is computed twice, and
// I*40 three times:
//
//	        MULL3   T.I(FP),#40,R0
//	        ADDL2   T.J(FP),R0
//	        MULL3   T.I(FP),#40,R1
//	        ADDL2   T.K(FP),R1
//	        ...
//	        MULL3   T.I(FP),#40,R2
//	        ADDL2   T.J(FP),R2
//
// Each value computed twice, while nothing it reads changes, goes into a
// temporary ($Cn) before its first use, and each use reads the temporary.
// The largest such value is taken first, I*40 + J, then what is left
// repeated, I*40:
//
//	        MULL3   T.I(FP),#40,T.$C2(FP)
//	        ADDL3   T.$C2(FP),T.J(FP),T.$C1(FP)
//	        ...
//
// A value is one of FIXED BINARY operations on constants and loads of the
// routine's own slots (or the argument list's), not reached through an
// address, so that what may change it is a store into one of those
// slots, a call that may touch one, or for an ON-visible slot, anything
// that can raise a condition (Decision 5): forward.go's rule. Two uses of
// a value that can raise a condition become one evaluation, which can
// raise it once (Decision 6: IBM's manual says the same of its
// optimizer). The registers pass (registers.go) later keeps the
// temporaries where they are used most.

// CommonSubexpressions is the pass.
func CommonSubexpressions(r *ir.Routine, s *Storage) {
	for _, b := range r.Blocks {
		for commonOnce(r, b, s) {
		}
	}
}

// exprKey is a key that two values have alike if they are the same
// computation, "" for a value this pass and invariant.go don't work on.
func exprKey(v ir.Value) string {
	switch v := v.(type) {
	case *ir.Const:
		return "#" + strconv.FormatInt(v.Value, 10) + "." + strconv.Itoa(int(v.W))
	case *ir.Load:
		if !plainSlot(v.From) && !(v.From.Slot != nil && v.From.Slot.Arg > 0 && v.From.Index == nil && !v.From.Deferred) {
			return ""
		}

		// The slot is named by where it is, which no other slot of the
		// routine shares: its place in the frame, or in the argument
		// list, or its register. (Never by its address in the compiler's
		// own memory, %p: that differs from one compilation to the next,
		// and the order of two keys decides which of two computations is
		// taken first, so the same program would compile to different
		// code on different days.)
		slot := v.From.Slot

		return fmt.Sprintf("L%d/%d/%v%d+%d.%d", slot.Offset, slot.Arg, slot.InRegister, slot.Register, v.From.Offset, v.W)
	case *ir.Op:
		l, r := exprKey(v.Left), ""
		if v.Right != nil {
			r = exprKey(v.Right)
		}

		if l == "" || (v.Right != nil && r == "") {
			return ""
		}

		return "(" + v.Kind.String() + " " + l + " " + r + ")"
	case *ir.Convert:
		x := exprKey(v.From)
		if x == "" {
			return ""
		}

		return "(cvt" + strconv.Itoa(int(v.To)) + " " + x + ")"
	}

	return ""
}

// sizeOf is how large a value's tree is: its operations, constants, and
// loads counted.
func sizeOf(v ir.Value) int {
	switch v := v.(type) {
	case *ir.Op:
		n := 1 + sizeOf(v.Left)
		if v.Right != nil {
			n += sizeOf(v.Right)
		}

		return n
	case *ir.Convert:
		return 1 + sizeOf(v.From)
	}

	return 1
}

// isComputation reports whether a value is one worth a temporary: an
// operation, not a constant or a load, whose value is a longword, the
// temporary's width (a conversion to a word, CVTLW, isn't one).
func isComputation(v ir.Value) bool {
	switch v.(type) {
	case *ir.Op, *ir.Convert:
		return v.Width() == ir.Long && exprKey(v) != ""
	}

	return false
}

// slotsOf are the slots a value reads.
func slotsOf(v ir.Value) []*ir.Slot {
	var list []*ir.Slot

	(&rewriter{value: func(x ir.Value) ir.Value {
		if load, ok := x.(*ir.Load); ok && load.From.Slot != nil && !slices.Contains(list, load.From.Slot) {
			list = append(list, load.From.Slot)
		}

		return x
	}}).val(ir.CloneValue(v))

	return list
}

// changesAny reports whether a statement's effects may change what a value
// reading slots reads.
func changesAny(s *Storage, e Effects, slots []*ir.Slot) bool {
	for _, slot := range slots {
		p := placeOf(ir.Mem{Slot: slot}, slot.Size)
		if s.Touches(e, p, true) || (e.Raises && s.OnVisible(p)) {
			return true
		}
	}

	return false
}

// occurrence is a value computed by a block's statement (or its
// terminator, at len(b.Stmts)).
type occurrence struct {
	at    int
	value ir.Value
}

// computations calls f on each computation a statement or terminator
// reads at its top level, outermost first (rewriter visits innermost
// first; f gets them all).
func computations(st ir.Stmt, t ir.Terminator, f func(ir.Value)) {
	rw := &rewriter{value: func(v ir.Value) ir.Value {
		if isComputation(v) {
			f(v)
		}

		return v
	}}

	if st != nil {
		rw.stmt(st)
	} else {
		rw.term(t)
	}
}

// guardedValues are the values a branch's test computes only on some of
// the ways through it: every value in the right-hand side of an & or an
// |, at any depth.
//
//	IF N ^= 0 & 100 / N > 3 & 100 / N < 9 THEN ...
//
// The right side of & is looked at only if the left side held (and of |,
// only if it didn't), so 100 / N is never computed when N is 0. The test
// is one terminator of one block all the same, and "before the test" is
// a place that every way through it passes. A pass that computes a value
// once, before the statement that first uses it, must not take one of
// these for that first use: the program above would divide by zero. (It
// did, from Phase 131 until Phase 205 found it.) Such a value may still
// be read from a temporary that was given it earlier, on every way
// there.
//
// The leftmost comparison of a test is always made; what it computes
// isn't guarded. nil for a terminator that isn't a branch, or a test
// with no & or |.
func guardedValues(t ir.Terminator) map[ir.Value]bool {
	branch, ok := t.(*ir.Branch)
	if !ok {
		return nil
	}

	var guarded map[ir.Value]bool

	// (The rewriter changes nothing: it is given back each value as it
	// is.)
	mark := &rewriter{inner: true, value: func(v ir.Value) ir.Value {
		if guarded == nil {
			guarded = map[ir.Value]bool{}
		}

		guarded[v] = true

		return v
	}}

	var walk func(c ir.Cond, sometimes bool)

	walk = func(c ir.Cond, sometimes bool) {
		switch c := c.(type) {
		case *ir.And:
			walk(c.Left, sometimes)
			walk(c.Right, true)
		case *ir.Or:
			walk(c.Left, sometimes)
			walk(c.Right, true)
		case *ir.Not:
			walk(c.Of, sometimes)
		default:
			if sometimes {
				mark.cond(c)
			}
		}
	}

	walk(branch.If, false)

	return guarded
}

// commonOnce finds the largest computation block b makes twice with
// nothing between changing what it reads, gives it a temporary, and
// reports whether it found one.
func commonOnce(r *ir.Routine, b *ir.Block, s *Storage) bool {
	type window struct {
		key   string
		size  int
		uses  []occurrence
		slots []*ir.Slot
	}

	open := map[string]*window{}

	var found []*window

	closeAll := func(keep func(*window) bool) {
		for k, w := range open {
			if !keep(w) {
				if len(w.uses) > 1 {
					found = append(found, w)
				}

				delete(open, k)
			}
		}
	}

	for i := 0; i <= len(b.Stmts); i++ {
		var (
			st ir.Stmt
			t  ir.Terminator
		)

		if i < len(b.Stmts) {
			st = b.Stmts[i]
		} else {
			t = b.End
		}

		guarded := guardedValues(t)

		computations(st, t, func(v ir.Value) {
			key := exprKey(v)
			w := open[key]

			if w == nil {
				// The value's temporary is given its value before the
				// statement of the first use. A use that a test only
				// gets to some of the time (guardedValues) can't be
				// that first one: the value would then be computed
				// every time.
				if guarded[v] {
					return
				}

				w = &window{key: key, size: sizeOf(v), slots: slotsOf(v)}
				open[key] = w
			}

			w.uses = append(w.uses, occurrence{i, v})
		})

		if st != nil {
			e := s.StmtEffects(st)
			closeAll(func(w *window) bool { return !changesAny(s, e, w.slots) })
		}
	}

	closeAll(func(*window) bool { return false })

	if len(found) == 0 {
		return false
	}

	// The largest computation first; among equals, the first used; among
	// those (two in one statement), the least key, so the choice never
	// rests on the order a map's keys come out in (found's), and the same
	// program compiles to the same code every time.
	best := found[0]
	for _, w := range found[1:] {
		switch {
		case w.size != best.size:
			if w.size > best.size {
				best = w
			}
		case w.uses[0].at != best.uses[0].at:
			if w.uses[0].at < best.uses[0].at {
				best = w
			}
		case w.key < best.key:
			best = w
		}
	}

	temp := newTemporary(r, "$C", "a value computed once")
	first := best.uses[0].at
	value := ir.CloneValue(best.uses[0].value)

	// Each use reads the temporary, from the first statement through the
	// last that has one.
	last := best.uses[len(best.uses)-1].at

	for i := first; i <= last; i++ {
		replaceComputation(b, i, best.key, temp)
	}

	b.Stmts = slices.Insert(b.Stmts, first, ir.Stmt(&ir.Assign{To: ir.Mem{Slot: temp}, Value: value}))

	return true
}

// replaceComputation replaces each computation of the key in block b's
// statement i (its terminator at len(b.Stmts)) by a load of temp.
func replaceComputation(b *ir.Block, i int, key string, temp *ir.Slot) {
	rw := &rewriter{value: func(v ir.Value) ir.Value {
		if isComputation(v) && exprKey(v) == key {
			return &ir.Load{From: ir.Mem{Slot: temp}, W: ir.Long}
		}

		return v
	}}

	if i < len(b.Stmts) {
		rw.stmt(b.Stmts[i])
	} else {
		rw.term(b.End)
	}
}

// newTemporary is a new longword temporary of the routine's, below what
// its frame had: $Cn, $Hn, ...
func newTemporary(r *ir.Routine, prefix, note string) *ir.Slot {
	n := 1

	for _, slot := range r.Slots {
		if rest, ok := strings.CutPrefix(slot.Name, prefix); ok {
			if k, err := strconv.Atoi(rest); err == nil && k >= n {
				n = k + 1
			}
		}
	}

	r.FrameSize += 4
	slot := &ir.Slot{Name: prefix + strconv.Itoa(n), Kind: ir.Temporary, Offset: -r.FrameSize, Size: 4, Note: note, Routine: r}
	r.Slots = append(r.Slots, slot)

	return slot
}
