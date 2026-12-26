package opt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/fortran/ast"
	"github.com/tucats/govax/internal/fortran/ir"
)

// Loop elements: an array element that a loop keeps using is held in a
// temporary for the length of the loop, and so, most likely, in a register.
//
// # Background, for a reader new to this
//
// The inner loop of this matrix product adds into one element of the result:
//
//	      DO 30 K = 1, N
//	         C(I,J) = C(I,J) + A(I,K)*B(K,J)
//	   30 CONTINUE
//
// I and J don't change in this loop, so C(I,J) is the same four bytes of
// memory on every iteration, read and written N times. A scalar variable in
// its place would be in a register for the loop (registers.go). The
// allocator can't do that for an element, because it deals in whole
// variables. But for the length of this loop the element is as good as a
// scalar, and this pass says so:
//
//	as it was                         with the element held
//
//	                                  $E1 = C(I,J)              before the loop
//	L: C(I,J) = C(I,J) + ...          L: $E1 = $E1 + ...
//	   IF (K .LE. N) GO TO L             IF (K .LE. N) GO TO L
//	                                  C(I,J) = $E1              on each way out
//
// $E1 is an ordinary temporary of the compiler's. The allocator, which runs
// later, gives a temporary that a loop uses a register before anything else,
// and then the loop's two memory references an iteration are one read before
// the loop and one write after it. The books call this "scalar replacement"
// or "register promotion".
//
// The same is done for any part of a variable that isn't the whole of a
// scalar: an element with a constant subscript, T(3), and a field of a
// record, P%COUNT, which the allocator doesn't take either. The comments
// here say "element" for all of them.
//
// # When it is right
//
// The element must be the same storage on every iteration, and nothing in
// the loop may reach that storage any other way. So, for a loop and an
// element:
//
//   - Its address doesn't change in the loop: nothing in the loop writes
//     what the subscript reads, or what the address is found through (an
//     adjustable array's descriptor, a pointer).
//
//   - Every other place the loop names is one that can't be the element
//     (places.go's Conflict). Another element of the same array can be:
//     A(I) and A(J) are one element when I = J, and the compiler can't
//     know. So a loop that uses A(J) and A(I) holds neither. Two uses are
//     "the same element" only when they are written the same way, the same
//     subscript expression on the same array, as the same type.
//
//     Two elements whose subscripts differ by a constant are the exception:
//     A(J) and A(J+1) are never one element, whatever J is, and nor are
//     the two halves of a COMPLEX element. Lowering writes such a pair with
//     one index and two offsets, A-4[J] and A+0[J], which is how they are
//     known (distinctElements). A loop can hold both.
//
//   - No call in the loop could read or change it
//     (Storage.ChangedByCall). A local array that no routine was ever given
//     the address of can be held through a call; an array in COMMON or a
//     dummy argument can't.
//
//   - It isn't VOLATILE, and its address isn't wanted in the loop (it isn't
//     passed to a routine, and isn't a CHARACTER value moved by address).
//
//   - The loop is one that code can be put before and after: it has one way
//     in (invariant.go's canPrecede), and no assigned GO TO in it, whose way
//     out can't be given a block. (A variable format expression's code is
//     never in a loop of the routine's: it runs under FTNRTL, during an I/O
//     statement's call, and whatever it reads is storage a call may read,
//     which the rule above keeps in memory through that call.)
//
// # Reading it early, writing it late
//
// The element is read before the loop, whether or not the first iteration
// would have read it, and written back on the way out, whether or not the
// loop changed it. Three rules keep that from being seen:
//
//   - The loop must be sure to use the element on its first iteration
//     (invariant.go's surely). Then the program was going to touch that
//     storage anyway, and the early read can't be of an address the program
//     never meant to compute. A loop whose only use of T(J) is under
//     IF (J .GT. 0) touches no element when J is 0, and T(0) is not T's.
//
//   - A floating element is read by a floating move, so that the temporary
//     is a floating value throughout and can have a register. A floating
//     move faults on storage that holds no floating number, as an element
//     never given a value may. So the use the loop is sure to make must be
//     a read: then the program was going to fault there anyway.
//
//   - Storage that may be read-only must be sure to be written. A dummy
//     argument's actual argument may be a constant, and what a pointer
//     points at is the caller's affair; a loop that only sometimes stores
//     into such an element isn't given a store on every way out. The
//     routine's own storage and COMMON can always be written (but a common
//     block the program marked NOWRITE can't, and isn't held).
//
// # What it does
//
// The first statement of the loop that uses the element says how it is
// written. A block before the loop (the one invariant.go made, or a new
// one) loads it into a new temporary. Every use in the loop becomes a use of
// the temporary. A new block on each edge that leaves the loop stores the
// temporary back. A loop the element is only read in is left alone: nothing
// in it can change the element, so invariant.go has already moved the read
// out, if it could.
//
// The loops are taken from the outside in, and an element goes in the
// smallest loop that has all of its uses and allows it, so that its
// register is free in the rest of an outer loop. The load and the store this
// pass writes are uses of the element too, in the loop around; they are
// never by themselves a reason to hold it there.
//
// A second run finds nothing to do: every element that could be held has
// been. DeadCode runs after a routine has changed, as it would on the second
// run of the passes, to take out a load that the loop overwrites before
// reading (S(J) = 0 at the top of the loop's body).
//
// # What a program can see
//
// What it can see of a variable in a register through a loop
// (registers.go's "What a program can see"): a handler that looks at a
// COMMON array after a fault in the loop sees the element as it was when the
// loop began. VOLATILE is how a program says an array must be right at every
// moment.

// elementRounds is how many times LoopElements looks at a routine at most.
const elementRounds = 8

// LoopElements is the pass.
//
// It comes after forward and dead code, and what it does gives them work: an
// element in a temporary is a value they can follow, where an element in
// memory was not. A constant stored into the element now reaches its uses,
// and a load that the loop overwrites before reading it (S(J) = 0 at the top
// of the loop's body) is a store nothing reads. So after a round that held
// something it runs those passes again, and then looks again itself, until a
// round holds nothing. (The passes are held to finding nothing on a second
// run of the whole list, TestPassesOnCorpus; this is what makes that so
// here, as it is in ranges.go.)
func LoopElements(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	for range elementRounds {
		h := &elementHolder{r: r, mover: newMover(r, nil), named: highestNamed(r, elementPrefix)}

		for _, b := range r.Blocks {
			if n, err := strconv.Atoi(strings.TrimPrefix(b.Name, exitPrefix)); err == nil && n > h.exits {
				h.exits = n
			}
		}

		// Each step holds one element in one loop and then looks at the
		// routine afresh, since holding one adds blocks, and so changes
		// the graph and the loops.
		held := false

		for h.step() {
			held = true
		}

		if !held {
			return
		}

		Forward(r)
		Unreachable(r)
		Temporaries(r)
		DeadCode(r)
	}
}

// elementPrefix begins the name of a temporary that holds an element, $E1,
// and exitPrefix the name of a block that stores one back, X1.
const (
	elementPrefix = "$E"
	exitPrefix    = "X"
)

// elementHolder is the pass's state for one routine.
type elementHolder struct {
	r *ir.Routine

	// g and s are the graph and what is known of the storage, made again for
	// each step.
	g *Graph
	s *Storage

	// mover makes the block before a loop. named and exits are how many
	// temporaries and exit blocks have been made, for their names.
	mover *mover
	named int
	exits int

	// loaded is what each loop's code does, worked out once a step.
	loaded map[*Loop]*loopUses
}

// use is one place that a loop's code names.
type use struct {
	m    *ir.Mem
	role memRole

	// key is the place as text (memKey): two uses with one key are the same
	// place, written the same way.
	key string

	block *ir.Block
	from  ast.Stmt

	// sure says the loop's first iteration is certain to make this use.
	// copy says it is in a statement that this pass wrote (isElementCopy).
	sure, copy bool
}

// loopUses is what one loop's code does: every place it names, in the order
// the code names them, with what its statements do to memory.
type loopUses struct {
	uses []use

	// effects are each statement's and terminator's (effects.go); writes is
	// every place any of them writes, and call whether any calls.
	effects []Effects
	writes  []Place
	call    bool
}

// step holds one element in one loop, and reports whether it found one.
func (h *elementHolder) step() bool {
	h.g = NewGraph(h.r)
	h.s = NewStorage(h.r)
	h.mover.c.s = h.s
	h.loaded = map[*Loop]*loopUses{}

	// The outer loops first: Loops has an outer loop before those inside it.
	for _, l := range h.g.Loops {
		for _, key := range h.eligible(l) {
			// The smallest loop inside this one that has all of the
			// element's uses and allows it too.
			in := l

			for narrowed := true; narrowed; {
				narrowed = false

				for _, child := range in.Children {
					if h.allIn(in, child, key) && contains(h.eligible(child), key) {
						in, narrowed = child, true

						break
					}
				}
			}

			h.hold(in, key)

			return true
		}
	}

	return false
}

// contains reports whether the list has the key.
func contains(list []string, key string) bool {
	for _, k := range list {
		if k == key {
			return true
		}
	}

	return false
}

// allIn reports whether every use in loop l of the element with this key is
// in the loop child, which is inside l.
func (h *elementHolder) allIn(l, child *Loop, key string) bool {
	for _, u := range h.usesOf(l).uses {
		if u.key == key && !child.Contains(u.block) {
			return false
		}
	}

	return true
}

// usable reports whether loop l is one that code can be put before and on
// each way out of.
func (h *elementHolder) usable(l *Loop) bool {
	if !canPrecede(h.g, l) {
		return false
	}

	for _, b := range l.Blocks {
		if _, jumps := b.End.(*ir.IndirectJump); jumps {
			return false
		}
	}

	return true
}

// usesOf is what loop l's code does, worked out once a round.
func (h *elementHolder) usesOf(l *Loop) *loopUses {
	if lu := h.loaded[l]; lu != nil {
		return lu
	}

	lu := &loopUses{}
	h.loaded[l] = lu

	for _, b := range l.Blocks {
		// sure is whether the first iteration is certain to get this far:
		// the block is one that every way round the loop and out of it
		// goes through, and no call has come before, which might not come
		// back.
		sure := surely(h.g, l, b)

		var (
			from ast.Stmt
			mine bool
			call bool
		)

		w := memWalker{visit: func(m *ir.Mem, role memRole, maybe bool) {
			lu.uses = append(lu.uses, use{
				m: m, role: role, key: memKey(m), block: b, from: from, copy: mine,

				// A call's value is stored when the call comes back.
				sure: sure && !maybe && !(call && role == roleWrite),
			})
		}}

		for _, st := range b.Stmts {
			_, call = st.(*ir.Call)
			from, mine = st.Source(), isElementCopy(st)

			w.stmt(st)

			e := h.s.StmtEffects(st)
			lu.effects = append(lu.effects, e)
			lu.writes = append(lu.writes, e.Writes...)
			lu.call = lu.call || e.Call

			if call {
				sure = false
			}
		}

		from, mine, call = b.End.Source(), false, false

		w.terminator(b.End)
		lu.effects = append(lu.effects, h.s.TermEffects(b.End))
	}

	return lu
}

// eligible lists the elements that loop l can hold, each by its key, in the
// order the loop's code first names them.
func (h *elementHolder) eligible(l *Loop) []string {
	if !h.usable(l) {
		return nil
	}

	var (
		lu   = h.usesOf(l)
		keys []string
		seen = map[string]bool{}
	)

	for _, u := range lu.uses {
		if seen[u.key] {
			continue
		}

		seen[u.key] = true

		if h.holdable(u.m) && h.examine(lu, u.key) != nil {
			keys = append(keys, u.key)
		}
	}

	return keys
}

// holdable reports whether m is a place this pass might hold: a value that
// fits a register, in storage that the program's statements name, and not
// the whole of a scalar variable, which is the allocator's.
func (h *elementHolder) holdable(m *ir.Mem) bool {
	switch m.T {
	case ir.Long, ir.Word, ir.Byte, ir.Float, ir.Double, ir.GFloat:
	default:
		return false
	}

	part := m.Index != nil || m.Offset != 0

	switch {
	case m.Cell != nil:
		c := m.Cell

		// The compiler's own cells are left alone: places.go knows a
		// descriptor's fields by their form.
		switch c.Kind {
		case ir.VariableCell, ir.ArrayCell, ir.ResultCell:
		default:
			return false
		}

		return part || c.Size != m.T.Size()

	case m.Param != nil:
		// A scalar dummy argument's whole value is the allocator's too.
		// (The allocator takes none without a symbol, a CHARACTER one,
		// or a pointer; lowering reaches those two through their
		// descriptors, by an address, the next case.)
		p := m.Param

		return part || p.Sym == nil || len(p.Sym.Dims) != 0 || p.T != m.T

	case m.Ptr != nil:
		// An element reached through an address: an adjustable or
		// allocatable array's, a record dummy's field, a pointer's target.
		// Its region says whether it is one of those (examine).
		return true
	}

	return false
}

// element is an element that a loop can hold.
type element struct {
	// at is the place, as the loop's first use of it writes it, and self
	// where that is (places.go).
	at   *ir.Mem
	self Place

	// own is how many uses the loop makes of it, and distant how many of
	// other elements that its place takes in but that can't be it
	// (distinctElements): together, every use in the loop of storage that
	// Conflict says could be the element's. A test compares that with what
	// effects.go says the loop's statements touch
	// (TestElementsAgreeWithEffects).
	own, distant int
}

// examine is the element with this key, if loop l can hold it by the rules
// at the top of the file, and nil if it can't. lu is what the loop's code
// does.
func (h *elementHolder) examine(lu *loopUses, key string) *element {
	var (
		e                            element
		writes                       int
		original, sure, read, stored bool
	)

	for _, u := range lu.uses {
		if u.key != key {
			continue
		}

		// A read, as an operand or as another place's index, or a store.
		// Not its address wanted; and not its value used as the address
		// of another place, which places.go knows by its form.
		if u.role != roleRead && u.role != roleIndex && u.role != roleWrite {
			return nil
		}

		if e.at == nil {
			e.at = u.m
		}

		e.own++
		original = original || !u.copy
		sure = sure || u.sure

		if u.role == roleWrite {
			writes++
			stored = stored || u.sure
		} else {
			read = read || u.sure
		}
	}

	// Something to gain: a store, in a statement of the program's. And a
	// use the first iteration is sure to make.
	if writes == 0 || !original || !sure {
		return nil
	}

	// (A floating element is loaded by a floating move, which the loop's own
	// read must have made safe.)
	if e.at.T.Floating() && !read {
		return nil
	}

	e.self = h.s.Place(e.at)
	if h.s.Volatile(e.self) || (lu.call && h.s.ChangedByCall(e.self)) {
		return nil
	}

	switch e.self.Region {
	case LocalRegion, FrameRegion, HostRegion, AllocatedRegion:

	case CommonRegion:
		if e.self.Common.Attrs.NoWrite {
			return nil
		}

	case DummyRegion, PointerRegion:
		// Storage that may be read-only is stored into only if the loop
		// was sure to.
		if !stored {
			return nil
		}

	default:
		// Storage that isn't the program's to change: a descriptor the
		// caller made, or a place reached through an address that
		// nothing is known of.
		return nil
	}

	// Its address the same on every iteration: nothing the loop writes, and
	// nothing a call in it may change, is read to find it.
	address := collector{s: h.s}
	address.address(e.at)

	for _, p := range address.e.Reads {
		if h.s.Volatile(p) || overlapsAny(p, lu.writes) || (lu.call && h.s.ChangedByCall(p)) {
			return nil
		}
	}

	// Nothing else in the loop able to be the element. A place whose
	// address is wanted, or a CHARACTER value, may reach all of the variable
	// it is in. A value read or written at a constant distance from the
	// element is another element (distinctElements), though its place, like
	// the element's, is "somewhere in the array".
	for _, u := range lu.uses {
		if u.key == key {
			continue
		}

		if u.role == roleAddress || u.role == roleText {
			if Conflict(h.s.Whole(u.m), e.self) {
				return nil
			}

			continue
		}

		if !Conflict(h.s.Place(u.m), e.self) {
			continue
		}

		if !distinctElements(u.m, e.at) {
			return nil
		}

		e.distant++
	}

	return &e
}

// distinctElements reports whether two places are sure to be different
// storage though Conflict can't say so: values of one type, found from the
// same base by the same index, at offsets at least a value's size apart.
// A(J) and A(J+1) are, and so are the two halves of one COMPLEX element;
// A(J) and A(K) are not, since J may be K.
func distinctElements(a, b *ir.Mem) bool {
	// The same type, base, and index: the two keys with their offsets left
	// out. (A key begins with the type.)
	x, y := *a, *b
	x.Offset, y.Offset = 0, 0

	if memKey(&x) != memKey(&y) {
		return false
	}

	distance := a.Offset - b.Offset
	if distance < 0 {
		distance = -distance
	}

	return distance >= a.T.Size()
}

// hold rewrites loop l to keep the element with this key in a temporary:
// loaded before the loop, used in place of the element throughout, and
// stored back on each edge out.
func (h *elementHolder) hold(l *Loop, key string) {
	var (
		at   *ir.Mem
		from ast.Stmt
	)

	for _, u := range h.usesOf(l).uses {
		if u.key == key {
			at, from = u.m, u.from

			break
		}
	}

	h.named++

	temp := newTemporary(h.r, elementPrefix+strconv.Itoa(h.named), at.T)
	held := func() *ir.Mem { return &ir.Mem{Cell: temp, T: at.T} }

	// The loop's uses. The replacer asks about each place once what is
	// inside it has been seen to; an element's subscript holds no use of the
	// element itself (examine refused it), so the key is still the one that
	// was found.
	rep := &replacer{place: func(m *ir.Mem) *ir.Mem {
		if memKey(m) == key {
			return held()
		}

		return nil
	}}

	for _, b := range l.Blocks {
		rep.rewrite(b, 0, len(b.Stmts))
	}

	// The store back, on each edge out of the loop: a block of its own,
	// which only that edge goes through, so that the loop's iterations pay
	// nothing for it.
	seen := map[Edge]bool{}

	for _, e := range l.Exits {
		if seen[e] {
			continue
		}

		seen[e] = true

		source := e.From.End.Source()
		store := ir.NewAssign(source, at, &ir.Load{Mem: held()})

		h.exits++

		out := &ir.Block{Name: exitPrefix + strconv.Itoa(h.exits), Note: leavingLoop, Stmts: []ir.Stmt{store}}
		out.End = ir.NewJump(source, e.To)

		redirect(e.From.End, e.To, out)
		layOutExit(h.r, e, out)
	}

	// The load, before the loop: at the end of the block that leads into
	// it, after whatever that block computes of the element's address.
	before := blockBefore(h.g, l, h.mover)

	load := ir.NewAssign(before.End.Source(), held(), &ir.Load{Mem: at})
	load.Moved = from

	before.Stmts = append(before.Stmts, load)
}

// isElementCopy reports whether st is a statement this pass wrote: an
// element loaded into its temporary before a loop, or stored back from it
// after. Such a statement is a use of the element in the loop around, and
// counts as one when that loop is asked about (it may be the element some
// other way); but uses of this kind alone are no reason to hold the element
// there, in a second temporary that would only be copied to the first.
func isElementCopy(st ir.Stmt) bool {
	a, ok := st.(*ir.Assign)
	if !ok {
		return false
	}

	if isElementTemporary(a.Dst) {
		return true
	}

	l, ok := a.Src.(*ir.Load)

	return ok && isElementTemporary(l.Mem)
}

// isElementTemporary reports whether m is one of this pass's temporaries.
func isElementTemporary(m *ir.Mem) bool {
	c := m.Cell

	return c != nil && c.Kind == ir.TempCell && strings.HasPrefix(c.Name, elementPrefix) && m.Index == nil && m.Ptr == nil
}

// blockBefore is the block just before loop l, which every way into the
// loop goes through and nothing else does: the one that's there, if it does
// nothing but go on to the loop, or a new one.
func blockBefore(g *Graph, l *Loop, m *mover) *ir.Block {
	var outside []*ir.Block

	for _, p := range g.Preds(l.Header) {
		if !l.Contains(p) {
			outside = append(outside, p)
		}
	}

	if len(outside) == 1 && l.Header != g.Routine.Blocks[0] {
		if _, jumps := outside[0].End.(*ir.Jump); jumps {
			return outside[0]
		}
	}

	return m.preheader(g, l)
}

// layOutExit puts block out, which is new on edge e out of a loop, in the
// routine's layout. A way out to what comes next goes straight on through
// the new block. One that needs its branch to stay short and its
// fall-through as it was has its block after the routine's code, as such a
// way out is seldom the common one.
func layOutExit(r *ir.Routine, e Edge, out *ir.Block) {
	blocks := r.Blocks

	for i, b := range blocks {
		if b != e.From {
			continue
		}

		_, jumps := b.End.(*ir.Jump)
		if jumps || (i+1 < len(blocks) && blocks[i+1] == e.To) {
			r.Blocks = append(blocks[:i+1:i+1], append([]*ir.Block{out}, blocks[i+1:]...)...)

			return
		}
	}

	r.Blocks = append(blocks, out)
}
