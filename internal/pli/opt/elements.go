package opt

import (
	"slices"
	"strconv"

	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Loop elements: an array element that a loop keeps using is held in a
// temporary for the loop, and so in a register.
//
// # Background, for a reader new to this
//
// The inner loop of a matrix product adds into one element of the result:
//
//	DO K = 1 TO 40;
//	    C(I, J) = C(I, J) + A(I, K) * B(K, J);
//	END;
//
// I and J don't change in this loop, so C(I, J) is the same eight bytes of
// memory on every trip, read and written forty times. A scalar variable in
// its place would be in a register (registers.go). An element of an array
// can't be given a register by the allocator, which deals in whole slots;
// but for the length of this loop the element is as good as a scalar, and
// this pass says so:
//
//	as it was                         with the element held
//
//	                                  P:  $L1 = C(I, J)        before the loop
//	B:  C(I, J) = C(I, J) + ...       B:  $L1 = $L1 + ...
//	    if K <= 40 goto B                 if K <= 40 goto B
//	                                  E:  C(I, J) = $L1        on the way out
//
// $L1 is an ordinary temporary, which the allocator then puts in a
// register: the loop's two memory references a trip become one read
// before the loop and one write after it. (This is "scalar replacement",
// or "register promotion", in the books.)
//
// # When it is right
//
// The element must be the same storage on every trip, and nothing in the
// loop may reach that storage any other way. So, for a loop and a slot:
//
//   - every mention of the slot in the loop is an access of one element,
//     written the same way each time (the same offset and subscript), as
//     a longword or as a floating value of one format. Two different
//     elements of one array might be the same element (C(I, J) and C(J,
//     I), when I = J), so a loop that uses two is left alone;
//   - the subscript is computed from slots nothing in the loop changes;
//   - no other statement of the loop can touch the slot: no call that
//     could read or change it, no store through an address that could
//     point into it (what the Summary knows of where addresses go:
//     effects.go);
//   - the slot is one the program's own statements own: its address isn't
//     taken (an AST routine could then change it at any moment, and
//     Decision 1 of the phase keeps such storage in memory), no nested
//     routine reaches it, and no ON-unit can see it;
//   - the routine has no block that a GOTO from another routine can come
//     into. Such a GOTO would leave the loop without passing its exits,
//     with the element's value still in the temporary.
//
// The element is read before the loop whether or not the first trip
// would have read it, so one of its accesses must be in a block that
// runs on every trip: then the loop was going to touch that storage
// anyway, and the early read can't be of a place the program never
// meant to reach.
//
// # What it does
//
// A block before the loop (a preheader, invariant.go) loads the element
// into a new temporary; every access in the loop becomes an access of the
// temporary; and, if the loop stores into the element, a new block on
// each edge that leaves the loop stores the temporary back. A RETURN
// inside the loop needs no store: the slot is the routine's own, and gone
// with it.
//
// A longword is copied in and out as bits (MOVL). A floating element is
// copied by a floating move, so that the temporary is a floating value
// through and through and can have a register; but a floating move faults
// on storage that holds no floating number (an element never set), so a
// floating element is held only if the loop reads it, as a floating
// value, on every trip: then the program was going to fault there anyway.
//
// Innermost loops go first. What one loop leaves at its edges (the load
// and the store) is itself an access of the element, so the loop around
// it holds the element too, where the subscript is fixed there as well.
//
// Nothing is done under /DEBUG, whose debugger reads elements from
// memory.

// LoopElements is the pass.
func LoopElements(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 || !flat(r) || s.sum.wholeVariables {
		return
	}

	// Each round holds one element of one loop, and looks at the routine
	// afresh.
	for {
		g := NewGraph(r)

		// A block entered from outside the routine's own flow: a
		// non-local GOTO's target.
		for _, b := range g.Order {
			if g.IsEntry(b) && b != r.Blocks[0] && !slices.ContainsFunc(r.Entries, func(e *ir.Entry) bool { return e.First == b }) {
				return
			}
		}

		held := false

		// Innermost first: Loops has outer loops before inner ones.
		for i := len(g.Loops) - 1; i >= 0 && !held; i-- {
			held = holdElement(r, g, g.Loops[i], s)
		}

		if !held {
			return
		}
	}
}

// element is one element of a slot as a loop uses it.
type element struct {
	// at is the place as the loop's statements write it; key says the
	// same as text, to tell one element of the slot from another.
	at  ir.Mem
	key string

	// float is whether it is used as a floating value, of format; else
	// as a longword.
	float  bool
	format vaxfloat.Format

	// accesses and stores are how many times the loop uses it and how
	// many of those store into it; everyTrip, whether one is in a block
	// that runs on every trip, and readEveryTrip, whether one that
	// reads it is.
	accesses, stores         int
	everyTrip, readEveryTrip bool
}

// size is the element's size in bytes.
func (e *element) size() int {
	if e.float {
		return e.format.Size()
	}

	return 4
}

// eachAccess calls f for each access of a longword or a floating value in
// a statement (or, with st nil, a terminator) that this pass knows how to
// redirect: a longword loaded anywhere in it, a longword assigned, and
// the operands of a floating operation, move, or comparison. f is given
// the place itself, to change if it likes.
func eachAccess(st ir.Stmt, t ir.Terminator, f func(m *ir.Mem, float bool, format vaxfloat.Format, store bool)) {
	loads := &rewriter{inner: true, value: func(v ir.Value) ir.Value {
		if l, ok := v.(*ir.Load); ok && l.W == ir.Long {
			f(&l.From, false, 0, false)
		}

		return v
	}}

	floating := func(x *ir.Floating, store bool) {
		if x.At.Slot != nil && !x.Complex {
			f(&x.At, true, x.Format, store)
		}
	}

	if st == nil {
		loads.term(t)

		if br, ok := t.(*ir.Branch); ok {
			eachFloatCmp(br.If, func(c *ir.FloatCmp) {
				floating(&c.Left, false)
				floating(&c.Right, false)
			})
		}

		return
	}

	loads.stmt(st)

	switch x := st.(type) {
	case *ir.Assign:
		if x.Value.Width() == ir.Long {
			f(&x.To, false, 0, true)
		}
	case *ir.Float:
		floating(&x.Left, false)
		floating(&x.Right, false)
		floating(&x.To, true)
	case *ir.FloatMove:
		floating(&x.From, false)
		floating(&x.To, true)
	}
}

// eachFloatCmp calls f for each floating comparison in a condition.
func eachFloatCmp(c ir.Cond, f func(*ir.FloatCmp)) {
	switch c := c.(type) {
	case *ir.FloatCmp:
		f(c)
	case *ir.And:
		eachFloatCmp(c.Left, f)
		eachFloatCmp(c.Right, f)
	case *ir.Or:
		eachFloatCmp(c.Left, f)
		eachFloatCmp(c.Right, f)
	case *ir.Not:
		eachFloatCmp(c.Of, f)
	}
}

// elementKey is text that two places of one slot share only if they are
// written the same way: the offset, the scale, and the subscript. "" for a
// place that isn't an element this pass can hold: one reached through an
// address or another frame, a bit field, a subscript that isn't plain
// arithmetic on slots, or a whole scalar (which is the allocator's).
func elementKey(r *ir.Routine, m ir.Mem, size int) string {
	slot := m.Slot
	if slot == nil || slot.Routine != r || slot.InRegister || slot.Arg != 0 || m.Deferred || m.Frame != nil || m.Bit != nil {
		return ""
	}

	index := "-"

	switch {
	case m.Index != nil:
		if index = exprKey(m.Index); index == "" {
			return ""
		}
	case m.Offset == 0 && slot.Size == size:
		return ""
	}

	return strconv.Itoa(m.Offset) + "/" + strconv.Itoa(m.Scale) + "/" + index
}

// holdElement holds one element of one slot through loop l, if there is
// one that can be, and reports whether it did.
func holdElement(r *ir.Routine, g *Graph, l *Loop, s *Storage) bool {
	if g.IsEntry(l.Header) {
		return false
	}

	// The blocks that run on every trip: those dominating every latch.
	everyTrip := func(b *ir.Block) bool {
		for _, latch := range l.Latches {
			if !g.Dominates(b, latch) {
				return false
			}
		}

		return true
	}

	var (
		// mentions are how many places of each slot the loop's code
		// names, in any way; elements each slot's one element, and
		// spoiled the slots that have more than one, or are used some
		// other way too.
		mentions = map[*ir.Slot]int{}
		elements = map[*ir.Slot]*element{}
		spoiled  = map[*ir.Slot]bool{}
		order    []*ir.Slot

		// effects are what each statement and terminator of the loop
		// does, with how many times it names each slot.
		effects []Effects
		named   []map[*ir.Slot]int
	)

	for _, b := range l.Blocks {
		// A GOTO through a LABEL variable leaves by an edge that can't
		// be given a block of its own.
		if _, ok := b.End.(*ir.JumpVia); ok {
			return false
		}

		every := everyTrip(b)

		for i := 0; i <= len(b.Stmts); i++ {
			var (
				st ir.Stmt
				t  ir.Terminator
			)

			here := map[*ir.Slot]int{}
			count := &copier{place: func(m ir.Mem) ir.Mem {
				if m.Slot != nil {
					mentions[m.Slot]++
					here[m.Slot]++
				}

				return m
			}}

			if i < len(b.Stmts) {
				st = b.Stmts[i]
				count.stmt(st)
				effects = append(effects, s.StmtEffects(st))
			} else {
				t = b.End
				count.term(t)
				effects = append(effects, s.TermEffects(t))
			}

			// A test with an & or an | reads some of its operands only
			// some of the time (cse.go's guardedValues): what it reads
			// isn't taken to be read on every trip.
			every := every
			if t != nil && guardedValues(t) != nil {
				every = false
			}

			named = append(named, here)

			eachAccess(st, t, func(m *ir.Mem, float bool, format vaxfloat.Format, store bool) {
				size := 4
				if float {
					size = format.Size()
				}

				key := elementKey(r, *m, size)
				if key == "" {
					return
				}

				e := elements[m.Slot]

				switch {
				case e == nil:
					e = &element{at: ir.CloneMem(*m), key: key, float: float, format: format}
					elements[m.Slot] = e
					order = append(order, m.Slot)
				case e.key != key || e.float != float || e.format != format:
					spoiled[m.Slot] = true
				}

				e.accesses++
				e.everyTrip = e.everyTrip || every

				if store {
					e.stores++
				} else {
					e.readEveryTrip = e.readEveryTrip || every
				}
			})
		}
	}

	for _, slot := range order {
		e := elements[slot]
		whole := placeOf(ir.Mem{Slot: slot}, slot.Size)

		// Every mention an access of the one element, on every trip;
		// and the slot the program's own.
		if spoiled[slot] || e.accesses != mentions[slot] || !e.everyTrip ||
			s.sum.taken[slot] || s.reachedByNested(slot) || s.OnVisible(whole) {
			continue
		}

		// (A floating element is loaded by a floating move, which
		// the loop's own first read must have made safe.)
		if e.float && !e.readEveryTrip {
			continue
		}

		// The subscript fixed, and nothing else in the loop able to
		// touch the slot.
		index := slotsOf(e.at.Index)
		fixed := true

		for i, eff := range effects {
			if changesAny(s, eff, index) || (named[i][slot] == 0 && s.Touches(eff, whole, false)) {
				fixed = false

				break
			}
		}

		if !fixed {
			continue
		}

		hold(r, g, l, e)

		return true
	}

	return false
}

// hold rewrites loop l to keep element e in a temporary: loaded in a
// preheader, used in place of the element throughout, and stored back on
// each edge out if the loop stores into it.
func hold(r *ir.Routine, g *Graph, l *Loop, e *element) {
	temp := newTemporary(r, "$L", "an element held through its loop")

	if e.float {
		// A floating temporary of the element's size, in room of its
		// own (newTemporary made a longword's).
		temp.Kind = ir.FloatTemporary

		if e.size() == 8 {
			r.FrameSize += 4
			temp.Offset, temp.Size = -r.FrameSize, 8
		}
	}

	held := ir.Mem{Slot: temp}

	// The copies in and out: a longword's bits, or a floating move (the
	// file's comment says why each).
	copyBits := func(to, from ir.Mem) ir.Stmt {
		if e.float {
			return &ir.FloatMove{To: ir.Floating{At: to, Format: e.format}, From: ir.Floating{At: from, Format: e.format}}
		}

		return &ir.Assign{To: to, Value: &ir.Load{From: from, W: ir.Long}}
	}

	// The loop's accesses.
	for _, b := range l.Blocks {
		redirect := func(m *ir.Mem, float bool, format vaxfloat.Format, _ bool) {
			size := 4
			if float {
				size = format.Size()
			}

			if m.Slot == e.at.Slot && elementKey(r, *m, size) == e.key {
				*m = held
			}
		}

		for _, st := range b.Stmts {
			eachAccess(st, nil, redirect)
		}

		eachAccess(nil, b.End, redirect)
	}

	// The store back, on each edge out of the loop: a block of its own
	// right after the block the edge leaves, which only that edge goes
	// through.
	if e.stores > 0 {
		for _, b := range slices.Clone(l.Blocks) {
			var done []*ir.Block

			for _, out := range g.Succs(b) {
				if l.Contains(out) || slices.Contains(done, out) {
					continue
				}

				done = append(done, out)

				exit := &ir.Block{
					Name:   b.Name + "X",
					Note:   "a loop's element stored",
					Stmts:  []ir.Stmt{copyBits(ir.CloneMem(e.at), held)},
					End:    &ir.Jump{To: out},
					Inline: b.Inline,
				}

				// (A block may leave the loop for two places: each
				// edge's block gets a name of its own.)
				for slices.ContainsFunc(r.Blocks, func(x *ir.Block) bool { return x.Name == exit.Name }) {
					exit.Name += "X"
				}

				retarget(b.End, out, exit)

				at := slices.Index(r.Blocks, b)
				r.Blocks = slices.Insert(r.Blocks, at+1, exit)
			}
		}
	}

	// The load, before the loop. (After the exits are in place: the
	// preheader goes in the layout before the header, which moves the
	// blocks after it.)
	preheader(r, g, l, []ir.Stmt{copyBits(held, ir.CloneMem(e.at))})
}

// retarget changes every way terminator t goes to block from into going
// to block to.
func retarget(t ir.Terminator, from, to *ir.Block) {
	switch end := t.(type) {
	case *ir.Jump:
		if end.To == from {
			end.To = to
		}
	case *ir.Branch:
		if end.Then == from {
			end.Then = to
		}

		if end.Else == from {
			end.Else = to
		}
	case *ir.Switch:
		for i, target := range end.Targets {
			if target == from {
				end.Targets[i] = to
			}
		}

		if end.Default == from {
			end.Default = to
		}
	}
}
