package opt

import (
	"maps"
	"math/bits"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/pli/codegen"
	"github.com/tucats/govax/internal/pli/ir"
)

// Registers: values kept in registers instead of the frame.
//
// # What the pass is for
//
// As lowered, every variable and every temporary of a PL/I procedure
// lives in its stack frame, and each use of one is a memory reference.
// The VAX has sixteen registers, and an operand in a register costs no
// memory reference at all. This pass decides which values live in which
// registers (a compiler's register allocation).
//
// Twelve registers can hold values, R0 to R11, and they differ in what
// keeping a value in one costs:
//
//   - R6 to R11 nothing but this pass uses. A routine's entry mask can
//     name them, which makes CALLS save them and RET restore them: so a
//     value in R6 survives any call the routine makes, and the routine's
//     caller gets its own R6 back. Each one named costs two memory
//     references every time the routine is called.
//   - R2 to R5 are saved the same way, but the code generator also
//     computes expressions in them, and some instructions change them by
//     themselves (MOVC3, the packed decimal ones).
//   - R0 and R1 are never saved: a routine returns its value in them, and
//     any routine called may change them. They cost nothing, and they are
//     the code generator's first two registers for expressions.
//
// So a value that isn't needed across a call can often live in R0 or R1
// for nothing, which is what makes a small procedure cheap to call; the
// section "The scratch registers" below is how the pass shares R0 to R5
// with the code generator.
//
// # Lives, not variables
//
// Phase 131's allocator gave a register to a variable for the whole
// routine, so six variables used them up. But most values are needed for
// a short stretch of a routine: a loop's counter while the loop runs, a
// subscript for one statement. Two values that are never needed at the
// same time can share a register. So the things that get registers here
// are webs (webs.go): one life of a slot, a set of stores and the reads
// that see them. The variable I, used for one loop and then for another,
// is two webs, and each may get any register, or none.
//
// # When two webs can't share: interference
//
// A web is live at a point of the routine if its value may still be read
// later: some path leads from the point to a read of the web without
// passing a store into it first. A register holds one value, so two webs
// that are both live at some point need two registers: they interfere.
//
// Liveness is worked out block by block, backward (liveness, below): what
// is live at a block's bottom is what is live at the top of any block
// after it; going up through the block, a store ends a web's life (above
// the store the old value is of no interest) and a read begins it. Then
// one more walk up each block draws the interferences: at each store,
// the web stored interferes with every other web live just after it.
// (One exception: after X = Y, X and Y hold the same value, so that
// store alone doesn't make them interfere, and they may well share a
// register, which makes the copy an instruction that does nothing and
// goes.)
//
// # Coloring
//
// What is left is a puzzle with a famous name: give each web one of the
// colors (registers) so that no two webs that interfere have the same
// one. The method is Chaitin's, with Briggs's improvement:
//
//   - A web with fewer neighbors than there are registers it may have can
//     always be colored, whatever its neighbors get. So set it aside and
//     forget its interferences; that may leave others with few enough.
//     Repeat.
//   - If every web left has too many, set aside the one that is cheapest
//     to leave in memory for its number of neighbors (it may still get a
//     color: its neighbors may not use them all).
//   - Then take the webs back in the reverse order, giving each a
//     register none of its neighbors has, the cheapest there is for it
//     (choose). A web for which none is left stays in the frame.
//
// "Cheapest" is by what a register would save: each read or store of the
// web is a memory reference saved, counted eight times for each loop it
// is in, since a loop's body runs many times (weigh).
//
// # A register must earn its save
//
// Naming a register in the entry mask costs two memory references on
// every call of the routine: CALLS pushes it and RET pops it. So after
// coloring, the references each register from R2 up saves are added up,
// and a register that saves no more than it costs is given back: its
// webs stay in the frame. (A loop's variables always earn it; two uses in
// a procedure's straight-line code don't.) A register the routine's code
// changes anyway, for an expression or by a MOVC3, is in the mask
// already and costs nothing more, and R0 and R1 never cost anything.
//
// # The scratch registers
//
// R0 to R5 are also where the code generator computes each statement's
// expressions, and what some instructions change as a side effect. Before
// giving any register out, the pass has the code generator write the
// routine once and say, for each statement (codegen.Survey):
//
//   - how many registers the statement's own values need at once (its
//     need), and
//   - which registers its instructions change by themselves (its fixed
//     registers): R0 and R1 for any call, R0 to R5 for a MOVC3, R0 to R3
//     for a CMPC3 or a packed decimal instruction.
//
// A web is busy at a statement if the statement reads or stores it or it
// is live after it. From that:
//
//   - A web busy at a statement can't have one of the statement's fixed
//     registers (forbid). One exception: a call's own result, which the
//     call leaves in R0, may stay there.
//   - At every statement, the webs in scratch registers and the
//     statement's need must fit in the six together (fits): otherwise the
//     code generator would have to compute parts of an expression into
//     the frame, which costs more than the web's register saves.
//   - The code generator takes the lowest free register for each value.
//     A web in R0 pushes a statement's values up to R1 and R2, and R2 is
//     then one more register for the entry mask to save. choose counts
//     that as part of what a register costs a web.
//
// A web a non-local GOTO may come back to (below) can't be in R0 or R1,
// which the unwinding doesn't restore.
//
// What the pass decided it leaves for the code generator in the
// routine's Held: for each statement, the scratch registers that hold
// webs there, which it keeps its own values out of.
//
// # Which slots
//
// A slot's webs may have registers only if everything that reads or
// changes the slot is the routine's own code, a longword at a time
// (cellCandidates): a variable or temporary of the routine's frame, four
// bytes, not one whose address goes anywhere (the author's answer 3 of
// docs/planning/PHASE-131 - PLI optimizer.md: storage an AST routine
// could reach is never held in a register), one an ON-unit can see, one
// a nested routine reaches through the static link, or the frame's link
// and ON-unit slots, which the condition handler reads from the frame.
//
// # Slots PLIGRTL is given the address of
//
// One exception is allowed in. A variable a PUT or GET statement names
// has its address passed to PLIGRTL (in a descriptor), for the
// length of that statement's calls. Such a slot keeps its place in the
// frame as its home: before a statement that calls PLIGRTL the
// register's value is stored there, and after one that may store
// through the address (GET), the register is loaded from it. To the
// analysis, such a call is a read of the slot, and for GET a store too
// (touches): so a web's life reaches to the PUT that prints it, and GET
// begins a new one.
//
// # Floating values
//
// A floating value is a candidate too (floatCandidates): the VAX's
// floating instructions take a register as an operand as readily as
// memory. A FLOAT BINARY(24) value, four bytes, is in one register. A
// FLOAT BINARY(53) value, eight bytes, is in two that follow each other,
// which the instruction names by the first: ADDD3 R2,R4,R6 adds the value
// in R2 and R3 to the one in R4 and R5 and leaves the sum in R6 and R7.
// So such a web has a width of two: it takes two registers side by side,
// it is in the way of any neighbor that wants either, and everything the
// pass asks about a register it asks about both (units).
//
//	S = S + X(I) * Y(I);     MULD3  X[R6],Y[R6],T.$F1(FP)      before
//	                         ADDD2  T.$F1(FP),T.S(FP)
//
//	                         MULD3  X[R6],Y[R6],R0             after
//	                         ADDD2  R0,R8
//
// A function's floating value comes back in R0 and R1, and so does a
// mathematical routine's (SQRT): the web that receives it may stay there,
// as a call's longword result stays in R0. A mathematical routine is
// given its arguments' addresses, so a value passed to one has its frame
// slot written before the call (touches), as PLIGRTL's have.
//
// Where the pass itself copies a floating value between its register and
// its frame slot, it copies the bits (MOVL, MOVQ), not the number: a
// floating move faults on bits that are no number, which is what a
// variable not yet set may hold, and the program as written wouldn't have
// moved it.
//
// # Addresses
//
// Two kinds of slot hold an address that doesn't change while the routine
// runs, and each use of one is a memory reference that a register would
// save:
//
//   - A parameter is passed by reference: the argument list has its
//     address, at 4(AP), 8(AP), ... Every use of the parameter reads that
//     address and then what it points to (the operand @4(AP) is two
//     memory references). With the address in a register it is one:
//
//     Q.ROWS = 1;         MOVL  #1,@8(AP)        MOVL  8(AP),R1    once
//     Q.COLS = 1;         MOVL  8(AP),R0         MOVL  #1,(R1)
//     MOVL  #1,4(R0)         MOVL  #1,4(R1)
//
//     Such a web has no store: its value is what the argument list holds.
//     If it gets a register, the pass loads the register at the routine's
//     entry; if it doesn't, nothing changes, and each use reads the
//     argument list as before. (That a web without a register costs
//     nothing is why this is done here and not by a statement added
//     beforehand, which would be a loss whenever no register was free.)
//   - The static link, the enclosing block's frame address, which a
//     nested procedure reaches that block's variables through, arrives in
//     R1 and is stored in the frame at entry. If other code reads it from
//     the frame (a procedure nested deeper that reaches past this one; an
//     ON-unit's condition built-ins), that copy stays, written as before,
//     and only this routine's own reads use the register (homed).
//     Otherwise it is a value like any other, and often stays in R1.
//
// # Ways in by an unwind
//
// A block a nested routine's GOTO reaches is entered with R2 to R11 as
// they were at the call the GOTO came out of (the unwinding of the stack
// restores them from the frames it removes), and R0 and R1 as the
// unwinding left them. Nothing in the graph says which call that was, so
// a web that is live at such a block is taken to be live everywhere, and
// so to interfere with every other web: it has one register throughout,
// as under Phase 131's allocator, and not R0 or R1.
//
// # After the pass
//
// A web with a register is a register cell (ir.Slot.InRegister): a slot
// that isn't in the frame, which the code generator writes as the
// register (R7), or (R7) for a place reached through an address the
// register holds. The routine's Registers list them, for the entry mask
// and the storage map.

// numRegs is how many registers the allocator gives out, R0 to R11, and
// numScratch how many of them, from R0, the code generator computes
// expressions in too.
const (
	numRegs    = 12
	numScratch = 6
)

// free are the registers that cost nothing to use: R0 and R1, which no
// entry mask saves.
const free = 0b11

// What things cost and save, in the units weigh adds up: half a memory
// reference, so that an instruction can be counted as half of one. The
// author's order of goals is fewer memory references first, then fewer
// instructions.
const (
	// useSaving is what a read or store of a web saves by being in a
	// register: one memory reference, and no instruction.
	useSaving = 2

	// syncCost is what keeping a web's home up costs at each PLIGRTL
	// call: an instruction that stores the register there, or loads it
	// back, which is one more memory reference and one more instruction.
	syncCost = 3

	// saveCost is what naming a register in the entry mask costs each
	// time the routine is called: a memory reference to save it and one
	// to restore it. A register is kept only if its webs save more than
	// twice that, counting each use once: outside loops a use on one
	// side of an IF may not run at all, so the count flatters.
	saveCost = 2 * (2 * useSaving)
)

// Registers is the pass.
func Registers(r *ir.Routine, s *Storage) {
	if len(r.Blocks) == 0 || !flat(r) {
		return
	}

	// Each read is rewritten for the web it belongs to, in place: so no
	// two statements may hold the same value node (unshare.go).
	unshare(r)

	a := &allocator{r: r, s: s, g: NewGraph(r)}

	if !a.findCandidates() {
		return
	}

	a.liveness()
	a.interferences()
	a.weigh()
	a.scratch()
	a.color()
	a.settle()
	a.rewrite()
}

// bitset is a set of small numbers (webs, by their numbers), a bit each.
type bitset []uint64

func newBitset(n int) bitset    { return make(bitset, (n+63)/64) }
func (b bitset) has(n int) bool { return b[n/64]&(1<<(n%64)) != 0 }
func (b bitset) add(n int)      { b[n/64] |= 1 << (n % 64) }
func (b bitset) remove(n int)   { b[n/64] &^= 1 << (n % 64) }
func (b bitset) addAll(c bitset) {
	for i, w := range c {
		b[i] |= w
	}
}
func (b bitset) same(c bitset) bool { return slices.Equal(b, c) }

// clone is a copy of the set.
func (b bitset) clone() bitset { return slices.Clone(b) }

// removeAll takes out of b every member of c.
func (b bitset) removeAll(c bitset) {
	for i := range b {
		b[i] &^= c[i]
	}
}

// keepOnly takes out of b every member that isn't one of c's, and
// reports whether it took any.
func (b bitset) keepOnly(c bitset) bool {
	changed := false

	for i := range b {
		if kept := b[i] & c[i]; kept != b[i] {
			b[i] = kept
			changed = true
		}
	}

	return changed
}

// each calls f on each number in the set, in order.
func (b bitset) each(f func(int)) {
	for i, w := range b {
		for ; w != 0; w &= w - 1 {
			n := 0
			for w&(1<<n) == 0 {
				n++
			}

			f(i*64 + n)
		}
	}
}

// allocator is the pass's state for one routine.
type allocator struct {
	r *ir.Routine
	s *Storage
	g *Graph

	// slots are the candidates; synced those of them whose address
	// PLIGRTL is given, or a procedure they are confined to
	// (confined.go), which keep a home in the frame.
	slots, synced map[*ir.Slot]bool

	// held is heldAt's: what each descriptor holds at each call of a
	// block.
	held map[*ir.Block]map[*ir.Call]map[*ir.Slot][]*ir.Slot

	// ioGiven is what each stream I/O call's statement has been given
	// by then, block by block (ioGivenAt), found when first asked for.
	ioGiven map[*ir.Block]map[*ir.Call]map[*ir.Slot]bool

	// byRef are the floating candidates that some mathematical routine
	// is given the address of (a MathCall's argument): at that call the
	// frame slot must hold the value, as at a PLIGRTL call for a synced
	// slot.
	byRef map[*ir.Slot]bool

	// args are the candidates that are parameters' addresses in the
	// argument list, and homed those whose frame slot is written at
	// every store though a register holds the value too (the file's
	// comment, "Addresses").
	args, homed map[*ir.Slot]bool

	// ws are the candidates' webs; webs those of them that the routine
	// reads or stores, numbered from 0 (number).
	ws     *webSet
	webs   []*web
	number map[*web]int

	// readsAt and storesAt are the webs each statement or terminator
	// reads and stores, by their numbers. A web read through the slot's
	// address (PLIGRTL's read of a home) is in readsAt too.
	readsAt, storesAt map[site][]int

	// liveOut are the webs live at each block's bottom; everywhere those
	// taken to be live at every point (the file's comment, "Ways in by
	// an unwind").
	liveOut    map[*ir.Block]bitset
	everywhere bitset

	// unwound are those of everywhere that are live where a non-local
	// GOTO comes in (the others are /DEBUG's whole variables).
	unwound bitset

	// neighbors are each web's interferences; copies the webs each is
	// copied to or from by a plain assignment, which would do well to
	// share its register.
	neighbors []bitset
	copies    [][]int

	// pairs are the copies again, each with how often it runs (a weight
	// of 8 for each loop it is in), for coalesce.
	pairs []copyPair

	// saving is what each web's being in a register saves, in memory
	// references weighted by loops, less what keeping its home costs.
	saving []int

	// register is each web's register, -1 for none: for a web that takes
	// two (width), the first of them.
	register []int

	// width is how many registers each web takes: one, or two for a
	// floating value of eight bytes (the file's comment, "Floating
	// values"), which is in a register and the one after it.
	width []int

	// What the scratch registers' sharing needs (the file's comment,
	// "The scratch registers"), each by the statement's or terminator's
	// place: busyAt the webs busy there and keptAt those of them whose
	// value must come through unchanged; need and fixed what
	// codegen.Survey said of its code.
	busyAt, keptAt map[site][]int
	need           map[site]int
	fixed          map[site]uint8

	// sitesOf are the places each web is busy at. forbid are the
	// registers each web can't have, a bit each. hint is the register a
	// web's value arrives in or leaves by (a call's result is in R0, a
	// function's value goes back in R0, the static link comes in R1),
	// which costs an instruction less if the web has it; -1 for none.
	sitesOf [][]site
	forbid  []uint16
	hint    []int

	// While coloring: scratchAt are the scratch registers given to webs
	// so far that are busy at each place, and inMask the registers from
	// R2 up that the routine's entry mask will name whatever else is
	// decided.
	scratchAt map[site]uint8
	inMask    [numRegs]bool

	// assumed are the slots the survey of the statements' needs took to
	// be in registers (survey), which settle checks against what the
	// coloring gave.
	assumed map[*ir.Slot]bool
}

// copyPair is a plain assignment of one web to another, X = Y.
type copyPair struct {
	to, from, weight int
}

// touches is findWebs's touching for the synced slots: a statement that
// calls a PLIGRTL routine reads the slots that call may hold the address
// of, and stores into them unless the routine only reads (rtlTouches);
// and a call of a procedure of the compilation reads each confined slot
// it is given the address of, and stores into it if the procedure may
// store through its parameter (confined.go).
func (a *allocator) touches(b *ir.Block, i int) (reads, stores []*ir.Slot) {
	// A mathematical routine reads its arguments through their
	// addresses: SQRT(S) is given S's frame slot.
	reads = a.passed(b.Stmts[i])

	if len(a.synced) == 0 {
		return reads, nil
	}

	// What PLIGRTL may read (rtlRead) and store (rtlStored) of the
	// slots it is given, at this statement (rtlTouches).
	rtlRead, rtlStored := a.rtlTouches(b, b.Stmts[i])

	// given are the slots this statement gives a procedure of the
	// compilation the address of, each with what the procedure may do
	// through it (confined.go). Only such a call touches a confined
	// slot: no other statement, and no other call of the same
	// procedure, has its address.
	given := map[*ir.Slot]confinement{}

	if call, ok := b.Stmts[i].(*ir.Call); ok && call.Via == nil {
		if callee := a.s.sum.byName[call.Routine]; callee != nil {
			for _, arg := range call.Args {
				if slot := addressed(arg); slot != nil && a.synced[slot] {
					given[slot] = max(given[slot], a.s.sum.confined[slot][callee])
				}
			}
		}
	}

	if rtlRead == nil && len(given) == 0 {
		return reads, nil
	}

	// In the frame's order, so that the webs come out the same each time.
	for _, slot := range a.r.Slots {
		if !a.synced[slot] {
			continue
		}

		read := rtlRead != nil && rtlRead(slot) || given[slot] != unconfined
		stored := rtlStored != nil && rtlStored(slot) || given[slot] == confinedWrite

		if read && !slices.Contains(reads, slot) {
			reads = append(reads, slot)
		}

		if stored {
			stores = append(stores, slot)
		}
	}

	return reads, stores
}

// rtlTouches says which slots PLIGRTL may read and which it may store
// into at a statement: two tests of a slot, both nil if the statement
// calls none of PLIGRTL's routines.
//
// A slot is PLIGRTL's to touch only through an address the program gave
// it (Summary.rtl). Which call can use which address:
//
//   - A routine that isn't one of the stream I/O family (ioFamily) uses
//     only what this call gives it: the slots whose addresses are its
//     arguments, and those a descriptor among its arguments holds
//     (descriptors.go; where the block doesn't show what the descriptor
//     holds, any slot it is ever given, Summary.described).
//   - A stream I/O routine may also use what an earlier call of its
//     statement was given (GET STRING's source, kept from PLIG$IO_BEGIN
//     on): the slots its statement's calls were given so far
//     (ioGivenAt), or, where the block doesn't show the statement from
//     its start, every slot any stream I/O call is given
//     (Summary.rtlIO).
//
// A routine stores only through the arguments it may store through
// (storesThrough: none for one that only reads, the target alone for a
// conversion), and no routine stores into a slot that no storing routine
// was ever given (Summary.rtlWritten).
//
// Before this, every call of PLIGRTL was taken to touch every slot
// PLIGRTL is given anywhere in the routine: a variable printed once at
// the end was written to the frame before, and read back after, each
// string operation in a loop that never saw it.
func (a *allocator) rtlTouches(b *ir.Block, st ir.Stmt) (read, stored func(*ir.Slot) bool) {
	var callees []Callee

	for _, c := range a.s.StmtEffects(st).Calls {
		if c.rtl() {
			callees = append(callees, c)
		}
	}

	if len(callees) == 0 {
		return nil, nil
	}

	sum := a.s.sum

	// A call statement of one PLIGRTL routine is all that lowering
	// writes. Anything else is taken the old way: every slot.
	call, ok := st.(*ir.Call)
	if !ok || call.Via != nil || len(callees) != 1 || call.Routine != callees[0].Name {
		return func(slot *ir.Slot) bool { return sum.rtl[slot] },
			func(slot *ir.Slot) bool { return sum.rtl[slot] }
	}

	// What this call is given: read, and stored if the routine may store
	// through that argument (storesThrough).
	ownRead, ownStored := map[*ir.Slot]bool{}, map[*ir.Slot]bool{}

	own := func(slot *ir.Slot, n int) {
		ownRead[slot] = true

		if storesThrough(call.Routine, n) {
			ownStored[slot] = true
		}
	}

	for n, arg := range call.Args {
		slot := addressed(arg)

		switch {
		case slot == nil:
		case slot.Kind == ir.DescriptorSlot:
			if held, known := a.heldAt(b)[call][slot]; known {
				for _, of := range held {
					own(of, n)
				}
			} else {
				for of := range sum.described[slot] {
					own(of, n)
				}
			}
		default:
			own(slot, n)
		}
	}

	io, writes := ioFamily(call.Routine), !onlyReads(call.Routine)

	// kept says whether a stream I/O routine may still have a slot's
	// address from an earlier call: one of its own statement's calls
	// was given it (ioGivenAt), or, where the block doesn't show the
	// statement from its start, any stream I/O call was.
	kept := func(slot *ir.Slot) bool { return sum.rtlIO[slot] }

	if io {
		if given, known := a.ioGivenAt(b)[call]; known {
			kept = func(slot *ir.Slot) bool { return given[slot] }
		}
	}

	read = func(slot *ir.Slot) bool {
		return sum.rtl[slot] && (ownRead[slot] || io && kept(slot))
	}

	stored = func(slot *ir.Slot) bool {
		return sum.rtlWritten[slot] && (ownStored[slot] || io && writes && kept(slot))
	}

	return read, stored
}

// ioGivenAt is, for each stream I/O call of block b whose statement the
// block shows from its start, the slots the statement's calls have been
// given the addresses of up to and including that call. It is found once
// for each block.
//
// A GET or PUT statement is a PLIG$IO_BEGIN, a call for each item, and a
// PLIG$IO_END, and every one of them is given the address of the
// statement's state block as its first argument. PLIG$IO_BEGIN clears
// that block, and the block is the only place PLIGRTL keeps a program's
// address from one call to the next (GET STRING's source, PUT STRING's
// target, a GET DATA item's name and place). So a call can reach only
// what a call of its own statement was given, at or before it:
//
//	PUT LIST(TOTAL);        the calls of this statement read TOTAL
//	PUT LIST('done');       those of this one can't: its PLIG$IO_BEGIN
//	                        cleared the state they share
//
// Without this, every PUT and GET of a routine was taken to read every
// variable any of them prints, and a variable printed once had to have
// its frame copy right at each of them: a life that ran through them
// all, and a cost at each that often left it no register.
//
// A statement whose calls are spread over several blocks (an item with
// a test or a loop in it) shows only some of them here; a call met
// before its statement's PLIG$IO_BEGIN in this block has no entry, and
// the caller falls back on every slot any stream I/O call is given.
func (a *allocator) ioGivenAt(b *ir.Block) map[*ir.Call]map[*ir.Slot]bool {
	if given, done := a.ioGiven[b]; done {
		return given
	}

	if a.ioGiven == nil {
		a.ioGiven = map[*ir.Block]map[*ir.Call]map[*ir.Slot]bool{}
	}

	out := map[*ir.Call]map[*ir.Slot]bool{}

	// open are the statements begun in this block and what their calls
	// have been given so far, by their state blocks.
	open := map[*ir.Slot]map[*ir.Slot]bool{}

	for _, st := range b.Stmts {
		call, ok := st.(*ir.Call)
		if !ok || call.Via != nil || !ioFamily(call.Routine) || len(call.Args) == 0 {
			continue
		}

		state := addressed(call.Args[0])
		if state == nil {
			continue
		}

		if call.Routine == ir.IOBegin {
			open[state] = map[*ir.Slot]bool{}
		}

		before, known := open[state]
		if !known {
			continue
		}

		// A set of its own for each call: an earlier call's must not
		// grow with what a later one is given.
		given := maps.Clone(before)

		for _, arg := range call.Args {
			slot := addressed(arg)

			switch {
			case slot == nil:
			case slot.Kind == ir.DescriptorSlot:
				if held, shown := a.heldAt(b)[call][slot]; shown {
					for _, of := range held {
						given[of] = true
					}
				} else {
					for of := range a.s.sum.described[slot] {
						given[of] = true
					}
				}
			default:
				given[slot] = true
			}
		}

		open[state], out[call] = given, given
	}

	a.ioGiven[b] = out

	return out
}

// heldAt is what each descriptor holds at each call of block b, where
// that is known (descriptors.go), found once for each block.
func (a *allocator) heldAt(b *ir.Block) map[*ir.Call]map[*ir.Slot][]*ir.Slot {
	if held, done := a.held[b]; done {
		return held
	}

	if a.held == nil {
		a.held = map[*ir.Block]map[*ir.Call]map[*ir.Slot][]*ir.Slot{}
	}

	a.held[b] = descriptorsHeld(b)

	return a.held[b]
}

// passed are the candidate slots a statement passes by reference to a
// mathematical routine: a MathCall's arguments.
func (a *allocator) passed(st ir.Stmt) []*ir.Slot {
	call, ok := st.(*ir.MathCall)
	if !ok {
		return nil
	}

	var list []*ir.Slot

	for _, arg := range call.Args {
		if slot := arg.At.Slot; slot != nil && a.slots[slot] && a.byRef[slot] && !slices.Contains(list, slot) {
			list = append(list, slot)
		}
	}

	return list
}

// findCandidates finds the candidate slots and their webs, and reports
// whether there are any.
func (a *allocator) findCandidates() bool {
	a.slots, a.synced = map[*ir.Slot]bool{}, map[*ir.Slot]bool{}

	for slot := range cellCandidates(a.r, a.s) {
		a.slots[slot] = true

		if a.s.sum.given(slot) {
			a.synced[slot] = true
		}
	}

	// The floating values (the file's comment, "Floating values").
	floats, byRef := floatCandidates(a.r, a.s)
	a.byRef = byRef

	for slot := range floats {
		a.slots[slot] = true

		if a.s.sum.given(slot) {
			a.synced[slot] = true
		}
	}

	// The addresses (the file's comment, "Addresses"): the parameters'
	// in the argument list, and the static link. And the slots whose
	// frame copy is kept up whatever register holds the value: the link,
	// and those the debugger finds a place through.
	a.args, a.homed = map[*ir.Slot]bool{}, map[*ir.Slot]bool{}

	args, link := addressSlots(a.r, a.s)

	for _, slot := range args {
		a.slots[slot], a.args[slot] = true, true
	}

	if link != nil {
		a.slots[link] = true

		// The frame's copy of the link is read by the routines nested in
		// this one that reach past it, an ON-unit's by the condition
		// built-ins, and any routine's by the debugger, which finds an
		// enclosing block's variables through it (/DEBUG's table gives
		// the link's place in the frame); otherwise by nothing, and the
		// register is enough.
		if a.r.OnUnit || a.s.reachedByNested(link) || a.s.sum.wholeVariables {
			a.homed[link] = true
		}
	}

	for slot := range a.slots {
		if a.s.sum.debugged[slot] {
			a.homed[slot] = true
		}
	}

	if len(a.slots) == 0 {
		return false
	}

	a.ws = findWebs(a.r, a.g, a.slots, a.touches)

	// With /DEBUG's symbols, a variable the program declares is one web,
	// so that it has one register, and (liveness) for the whole routine:
	// the debugger's table says one place for a variable, and the
	// debugger may ask for it at any statement, also one after the
	// program's last use of the value, when its register would otherwise
	// hold something else. The compiler's own temporaries, which the
	// debugger doesn't show, keep their webs.
	if a.s.sum.wholeVariables {
		a.ws.join(func(slot *ir.Slot) bool { return slot.Sym != nil })
	}

	a.number = map[*web]int{}

	for _, w := range a.ws.webs {
		if len(w.reads) > 0 || len(w.stores) > 0 {
			a.number[w] = len(a.webs)
			a.webs = append(a.webs, w)
		}
	}

	a.width = make([]int, len(a.webs))

	for n, w := range a.webs {
		a.width[n] = 1
		if w.slot.Size == 8 {
			a.width[n] = 2
		}
	}

	a.readsAt, a.storesAt = map[site][]int{}, map[site][]int{}

	for n, w := range a.webs {
		for _, at := range w.reads {
			a.readsAt[at] = append(a.readsAt[at], n)
		}

		for _, at := range w.stores {
			a.storesAt[at] = append(a.storesAt[at], n)
		}
	}

	return len(a.webs) > 0
}

// liveness finds the webs live at each block's bottom.
//
// Going up through a block from the webs live at its bottom: a statement's
// stores take webs out (above the store, the value about to be replaced
// isn't wanted), then its reads put webs in. What that leaves at the
// block's top is live at the bottom of every block that leads to it. As
// with forward.go's facts, a loop makes this circular, so it starts with
// nothing live anywhere and adds, round after round, until nothing is
// added.
func (a *allocator) liveness() {
	n := len(a.webs)
	a.liveOut = map[*ir.Block]bitset{}
	liveIn := map[*ir.Block]bitset{}

	for _, b := range a.g.Order {
		a.liveOut[b], liveIn[b] = newBitset(n), newBitset(n)
	}

	for changed := true; changed; {
		changed = false

		// Bottom up: a block after the blocks it leads to, loops aside,
		// so that most of the work is done in one round.
		for k := len(a.g.Order) - 1; k >= 0; k-- {
			b := a.g.Order[k]
			live := newBitset(n)

			for _, succ := range a.g.Succs(b) {
				live.addAll(liveIn[succ])
			}

			a.liveOut[b] = slices.Clone(live)
			a.up(b, live, nil)

			if !live.same(liveIn[b]) {
				liveIn[b] = live
				changed = true
			}
		}
	}

	// A web live where an unwind comes in is live everywhere.
	a.everywhere, a.unwound = newBitset(n), newBitset(n)

	for _, b := range a.g.Order {
		if unwoundInto(a.r, a.g, b) {
			a.everywhere.addAll(liveIn[b])
			a.unwound.addAll(liveIn[b])
		}
	}

	// And so is a variable's one web under /DEBUG (findCandidates).
	if a.s.sum.wholeVariables {
		for w, x := range a.webs {
			if x.slot.Sym != nil {
				a.everywhere.add(w)
			}
		}
	}
}

// up goes up through block b from live, the webs live at its bottom,
// leaving in live those live at its top. Before each statement's stores
// are taken out, at calls at(i, stored, live): the statement's place, the
// webs it stores, and the webs live just after it.
func (a *allocator) up(b *ir.Block, live bitset, at func(i int, stored []int, live bitset)) {
	for i := len(b.Stmts); i >= 0; i-- {
		here := site{b, i}
		stored := a.storesAt[here]

		if at != nil {
			at(i, stored, live)
		}

		for _, w := range stored {
			live.remove(w)
		}

		for _, w := range a.readsAt[here] {
			live.add(w)
		}
	}
}

// interferences finds which webs can't share a register.
func (a *allocator) interferences() {
	n := len(a.webs)
	a.neighbors = make([]bitset, n)
	a.copies = make([][]int, n)

	for w := range a.neighbors {
		a.neighbors[w] = newBitset(n)
	}

	join := func(x, y int) {
		if x != y {
			a.neighbors[x].add(y)
			a.neighbors[y].add(x)
		}
	}

	for _, b := range a.g.Order {
		a.up(b, slices.Clone(a.liveOut[b]), func(i int, stored []int, live bitset) {
			// X = Y: the web copied from, which the store doesn't make
			// interfere with the web copied to.
			from := -1

			if i < len(b.Stmts) {
				if c, ok := b.Stmts[i].(*ir.Assign); ok && plainSlot(c.To) {
					if load, ok := c.Value.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
						if w := a.ws.read[siteSlot{site{b, i}, load.From.Slot}]; w != nil {
							from = a.number[w]
						}
					}
				}

				// And a floating value moved to another of its format.
				if c, ok := b.Stmts[i].(*ir.FloatMove); ok && c.From.Format == c.To.Format && plainSlot(c.To.At) && plainSlot(c.From.At) {
					if w := a.ws.read[siteSlot{site{b, i}, c.From.At.Slot}]; w != nil {
						from = a.number[w]
					}
				}
			}

			for _, x := range stored {
				live.each(func(y int) {
					if y != from {
						join(x, y)
					}
				})

				if from >= 0 && from != x {
					a.copies[x] = append(a.copies[x], from)
					a.copies[from] = append(a.copies[from], x)

					weight := 1
					if l := a.g.LoopOf(b); l != nil {
						for range min(l.Depth, 8) {
							weight *= 8
						}
					}

					a.pairs = append(a.pairs, copyPair{to: x, from: from, weight: weight})
				}
			}
		})
	}

	a.everywhere.each(func(x int) {
		for y := range n {
			join(x, y)
		}
	})

	// The webs live where the routine is entered hold their values from
	// the start, with no store to draw their interferences at: each
	// interferes with the others. (These are the parameters' addresses,
	// loaded at entry; a variable read before it is ever stored is such a
	// web too, and its value is whatever was there.)
	for _, b := range a.g.Order {
		if b != a.r.Blocks[0] && !slices.ContainsFunc(a.r.Entries, func(e *ir.Entry) bool { return e.First == b }) {
			continue
		}

		live := slices.Clone(a.liveOut[b])
		a.up(b, live, nil)

		live.each(func(x int) {
			live.each(func(y int) { join(x, y) })
		})
	}
}

// scratch finds what the scratch registers' sharing with the code
// generator needs (the file's comment, "The scratch registers"): where
// each web is busy, what each statement's code needs and changes, and
// from those the registers each web can't have.
func (a *allocator) scratch() {
	n := len(a.webs)
	a.busyAt, a.keptAt = map[site][]int{}, map[site][]int{}
	a.need, a.fixed = map[site]int{}, map[site]uint8{}
	a.sitesOf = make([][]site, n)
	a.forbid = make([]uint16, n)
	a.hint = make([]int, n)

	for w := range a.hint {
		a.hint[w] = -1
	}

	// A web live everywhere may be come back to by an unwind, which
	// leaves R0 and R1 as it likes.
	a.everywhere.each(func(w int) { a.forbid[w] |= free })

	// And if some call may store through the slot's address (a GET's
	// target, a variable given to a procedure that assigns to its
	// parameter: confined.go), the web gets no register at all. The
	// register of such a slot is brought up to date after each of those
	// calls (rewrite). A call that doesn't return skips that: the
	// procedure stores through its parameter and then leaves by a GOTO
	// to a label of this routine, or raises a condition whose ON-unit
	// does. At the label the register would hold what the variable was
	// before the call, and nothing in the graph says which call a GOTO
	// came out of. (A slot that calls only read through needs nothing:
	// its register is never behind its home.)
	a.unwound.each(func(w int) {
		if a.s.sum.givenWritten(a.webs[w].slot) {
			a.forbid[w] = 1<<numRegs - 1
		}
	})

	survey := a.survey()

	for _, b := range a.g.Order {
		a.up(b, slices.Clone(a.liveOut[b]), func(i int, stored []int, live bitset) {
			here := site{b, i}

			var node any = b.End
			if i < len(b.Stmts) {
				node = b.Stmts[i]
			}

			use := survey[node]
			a.need[here], a.fixed[here] = use.Need, use.Fixed

			// Busy: live after the statement, stored by it, or read by
			// it; and every web that is live everywhere. Kept: those of
			// them live after it that it doesn't store.
			busy := newBitset(n)
			busy.addAll(live)
			busy.addAll(a.everywhere)

			for _, w := range a.readsAt[here] {
				busy.add(w)
			}

			kept := slices.Clone(busy)

			for _, w := range a.readsAt[here] {
				if !live.has(w) && !a.everywhere.has(w) {
					kept.remove(w)
				}
			}

			for _, w := range stored {
				busy.add(w)
				kept.remove(w)
			}

			// A call leaves its result in R0, and the code after it
			// reads nothing else: the web that is only the result may
			// have the registers the call changes.
			result := -1

			if slot := arrivesInR0(node); slot != nil {
				if w := a.ws.stored[siteSlot{here, slot}]; w != nil {
					// (Not one the call also reads: that value must
					// come through the pushing of the arguments.)
					if x, ok := a.number[w]; ok && !slices.Contains(a.readsAt[here], x) {
						result = x
						a.hint[x] = 0
					}
				}
			}

			busy.each(func(w int) {
				a.busyAt[here] = append(a.busyAt[here], w)
				a.sitesOf[w] = append(a.sitesOf[w], here)

				if w != result {
					a.forbid[w] |= uint16(use.Fixed)
				}
			})

			kept.each(func(w int) { a.keptAt[here] = append(a.keptAt[here], w) })

			a.hints(here, node)
		})
	}

	// The registers from R2 up that the routine's code changes without
	// any web in a scratch register: its statements' own values, which
	// take the lowest registers, and their instructions' fixed ones.
	for here, need := range a.need {
		for reg := 2; reg < need; reg++ {
			a.inMask[reg] = true
		}

		for reg := 2; reg < numScratch; reg++ {
			if a.fixed[here]&(1<<reg) != 0 {
				a.inMask[reg] = true
			}
		}
	}
}

// survey asks the code generator what each statement's code needs of the
// scratch registers and changes in them (codegen.Survey), with the slots
// that are likely to get registers written as if they had them.
//
// That matters because a value in a register is one the statement no
// longer needs a register of its own for. A store through a parameter's
// address, Q.COLS = 1, first loads the address:
//
//	MOVL  8(AP),R0          one register needed
//	MOVL  #1,4(R0)
//
// but with the address in a register already it needs none:
//
//	MOVL  #1,4(R1)
//
// Asked about the code as it is before any register is given out, the
// code generator would say the statement needs a register, and the pass
// would think the address couldn't have R1 without pushing that need
// into R2. So each slot with a web that a register would save something
// for is, for the length of the survey, marked as a register cell (in a
// register the code generator's own values never use). The answer is
// then right for the webs that do get registers, which is most of them,
// and too low for a statement whose web doesn't. Which slots were taken
// for registers is kept (assumed), and once the coloring is done settle
// goes over the statements the guess was wrong for.
func (a *allocator) survey() map[any]codegen.Scratch {
	was := map[*ir.Slot]ir.Slot{}
	a.assumed = map[*ir.Slot]bool{}

	for w, x := range a.webs {
		if _, done := was[x.slot]; !done && a.saving[w] > 0 {
			was[x.slot] = *x.slot
			a.assumed[x.slot] = true
			x.slot.InRegister, x.slot.Register, x.slot.Arg = true, numRegs-a.width[w], 0
		}
	}

	survey := codegen.Survey(a.r)

	for slot, old := range was {
		*slot = old
	}

	return survey
}

// hints notes the webs whose value comes from, or goes to, a particular
// register at a statement or terminator: a web copied from R1 (the static
// link, at the routine's entry) would do well to be in R1, and a function
// whose value is a web returns it in R0.
func (a *allocator) hints(here site, node any) {
	switch x := node.(type) {
	case *ir.Assign:
		if reg, ok := x.Value.(*ir.Register); ok && reg.N < numRegs && plainSlot(x.To) {
			if w := a.ws.stored[siteSlot{here, x.To.Slot}]; w != nil {
				a.hint[a.number[w]] = reg.N
			}
		}

	case *ir.Return:
		if load, ok := x.Status.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
			if w := a.ws.read[siteSlot{here, load.From.Slot}]; w != nil {
				a.hint[a.number[w]] = 0
			}
		}

		// A function's value in R0 and R1 (a floating one).
		if x.Result != nil && plainSlot(*x.Result) {
			if w := a.ws.read[siteSlot{here, x.Result.Slot}]; w != nil {
				a.hint[a.number[w]] = 0
			}
		}
	}
}

// arrivesInR0 is the slot a statement stores the value a routine left in
// R0 (and R1) into, as the last thing it does: a call's result, and the
// result of a MathCall or a Power that comes back in registers. nil for
// any other statement.
func arrivesInR0(node any) *ir.Slot {
	switch x := node.(type) {
	case *ir.Call:
		if x.Result != nil && plainSlot(*x.Result) {
			return x.Result.Slot
		}
	case *ir.MathCall:
		if plainSlot(x.To.At) && x.To.Size() <= 8 {
			return x.To.At.Slot
		}
	case *ir.Power:
		if plainSlot(x.To.At) && x.To.Size() <= 8 {
			return x.To.At.Slot
		}
	}

	return nil
}

// fits reports whether web w may have scratch register reg: at every
// place w is busy, the webs in scratch registers there, with w, must
// leave the statement's own values the registers they need, and two at
// least if they need any (the code generator's floor, codegen's fit.go).
// It also counts, in pushed, the registers from R2 up that would be new
// to the entry mask because the statements' values, which take the lowest
// registers free, would be pushed up into them.
func (a *allocator) fits(w, reg int) (ok bool, pushed int) {
	var added [numScratch]bool

	mine := a.units(w, reg)

	for _, here := range a.sitesOf[w] {
		need := a.need[here]
		if need == 0 {
			continue
		}

		taken := a.scratchAt[here] | uint8(mine)

		if room := numScratch - bits.OnesCount8(taken); room < max(need, 2) {
			return false, 0
		}

		// The statement's values take the lowest free registers: the
		// highest of them is what may be new to the mask.
		top := 0

		for left := need; left > 0; top++ {
			if taken&(1<<top) == 0 {
				left--
			}
		}

		for r := 2; r < top; r++ {
			if taken&(1<<r) == 0 && !a.inMask[r] && !added[r] {
				added[r] = true
				pushed++
			}
		}
	}

	return true, pushed
}

// choose is the register for web w, none of whose neighbors has one of
// taken: the one that adds the fewest registers to the entry mask, and
// among those the one the web's value arrives in or leaves by (hint), then
// the one a web it is copied to or from has (copy), then a register above
// the scratch ones that is in the mask already, then the highest scratch
// register, which leaves the low ones to the statements' own values. -1
// if it may have none.
func (a *allocator) choose(w int, taken uint16, copy int) int {
	best, bestCost, bestRank := -1, 0, 0

	for reg := numRegs - a.width[w]; reg >= 0; reg-- {
		mine := a.units(w, reg)
		if (taken|a.forbid[w])&mine != 0 {
			continue
		}

		// Each of the web's registers that the entry mask doesn't have
		// yet is one more to save.
		cost := 0

		for unit := reg; unit < reg+a.width[w]; unit++ {
			if free&(1<<unit) == 0 && !a.inMask[unit] {
				cost++
			}
		}

		if reg < numScratch {
			ok, pushed := a.fits(w, reg)
			if !ok {
				continue
			}

			cost += pushed
		}

		rank := 0

		switch {
		case reg == a.hint[w]:
			rank = 3
		case reg == copy:
			rank = 2
		case reg >= numScratch:
			rank = 1
		}

		if best < 0 || cost < bestCost || (cost == bestCost && rank > bestRank) {
			best, bestCost, bestRank = reg, cost, rank
		}
	}

	return best
}

// units is the registers web w has if its register is reg, a bit each:
// reg, and for a web two registers wide the one after it.
func (a *allocator) units(w, reg int) uint16 {
	return (1<<a.width[w] - 1) << reg
}

// take gives web w register reg: the places it is busy at know of it,
// and the entry mask has it, with any register the statements' values
// are pushed up into.
func (a *allocator) take(w, reg int) {
	a.register[w] = reg

	for unit := reg; unit < reg+a.width[w]; unit++ {
		if unit >= 2 {
			a.inMask[unit] = true
		}
	}

	if reg >= numScratch {
		return
	}

	mine := uint8(a.units(w, reg))

	for _, here := range a.sitesOf[w] {
		a.scratchAt[here] |= mine

		taken, top := a.scratchAt[here], 0

		for left := a.need[here]; left > 0 && top < numScratch; top++ {
			if taken&(1<<top) == 0 {
				left--

				if top >= 2 {
					a.inMask[top] = true
				}
			}
		}
	}
}

// weigh finds what each web's register would save.
//
// A read or a store of the web in a block is one memory reference saved
// (useSaving), counted 8 times for each loop the block is in: a guess,
// the usual one, at how often the block runs. Where PLIGRTL reads the
// web's home the register must first be stored there, and where it may
// have stored into the home the register is loaded back: each an
// instruction the frame slot wouldn't need (syncCost).
//
// The costs matter most for a loop's variable that a call in the loop is
// given the address of. In a register it would be stored to its home and
// loaded back on every trip, two instructions to save the two references
// of stepping it in memory: no gain, and the webs come out with nothing
// saved, so it stays in the frame, where one ACBL steps and tests it.
func (a *allocator) weigh() {
	a.saving = make([]int, len(a.webs))

	for _, b := range a.g.Order {
		weight := 1

		if l := a.g.LoopOf(b); l != nil {
			for range min(l.Depth, 8) {
				weight *= 8
			}
		}

		// current are the webs whose home is known to hold the
		// register's value at this point of the block.
		current := map[int]bool{}

		for i := 0; i <= len(b.Stmts); i++ {
			here := site{b, i}

			var (
				named []*ir.Slot
				times map[*ir.Slot]int
			)

			if i < len(b.Stmts) {
				named = readsOfSlots(b.Stmts[i], nil, a.slots)
				times = readCounts(b.Stmts[i], nil, a.slots)

				// A store into a register saves a write to memory, but
				// for a slot whose frame copy is kept up (homed), which
				// is written all the same (rewrite).
				if slot := definesSlot(b.Stmts[i]); slot != nil && a.slots[slot] && !a.homed[slot] {
					if w := a.ws.stored[siteSlot{here, slot}]; w != nil {
						a.saving[a.number[w]] += useSaving * weight
					}
				}
			} else {
				named = readsOfSlots(nil, b.End, a.slots)
				times = readCounts(nil, b.End, a.slots)
			}

			// What the statement passes by reference is read from its
			// frame slot whatever register holds it: nothing saved.
			var passed []*ir.Slot
			if i < len(b.Stmts) {
				passed = a.passed(b.Stmts[i])
			}

			// Each read the statement makes of the slot is a read from
			// memory saved: four subscripts of J are four.
			for _, slot := range named {
				if w := a.ws.read[siteSlot{here, slot}]; w != nil && !slices.Contains(passed, slot) {
					a.saving[a.number[w]] += useSaving * weight * times[slot]
				}
			}

			if i == len(b.Stmts) {
				continue
			}

			// The home kept up: stored before the call, loaded after.
			// A home that is right already isn't stored again (current,
			// as where the stores are made, at the end of this file):
			// a PUT's PLIG$IO_BEGIN, PLIG$IO_PUT, and PLIG$IO_END cost
			// a printed variable one store, not three.
			read, stored := a.touches(b, i)

			for _, slot := range read {
				if w := a.ws.read[siteSlot{here, slot}]; w != nil && (!slices.Contains(named, slot) || slices.Contains(passed, slot)) {
					if n := a.number[w]; !current[n] {
						a.saving[n] -= syncCost * weight
						current[n] = true
					}
				}
			}

			// A store into the register leaves the home behind.
			for _, n := range a.storesAt[here] {
				delete(current, n)
			}

			for _, slot := range stored {
				if w := a.ws.stored[siteSlot{here, slot}]; w != nil {
					a.saving[a.number[w]] -= syncCost * weight
					current[a.number[w]] = true
				}
			}
		}
	}

	// A parameter's address in a register is loaded there once, at the
	// routine's entry: a memory reference, and an instruction that the
	// routine otherwise doesn't have at all (@4(AP) is an operand, not
	// an instruction), counted here as much as a reference. So a
	// parameter must be used three times, or in a loop, to have a
	// register: twice would save one reference for one instruction more.
	for w, x := range a.webs {
		if a.args[x.slot] {
			a.saving[w] -= 2 * useSaving
		}
	}
}

// color gives the webs their registers (the file's comment, "Coloring"
// and "A register must earn its save").
func (a *allocator) color() {
	n := len(a.webs)
	a.register = make([]int, n)

	// Only a web a register would save something for is in the puzzle.
	in := newBitset(n)
	degree := make([]int, n)

	for w := range n {
		if a.saving[w] > 0 {
			in.add(w)
		}
	}

	joined := a.coalesce(in)

	// A web's degree is the registers its neighbors take: one that takes
	// two counts twice.
	in.each(func(w int) {
		a.neighbors[w].each(func(x int) {
			if in.has(x) {
				degree[w] += a.width[x]
			}
		})
	})

	// Set the webs aside, one at a time.
	var aside []int

	left := slices.Clone(in)

	for {
		next, easy := -1, false

		left.each(func(w int) {
			switch {
			case easy:
			case degree[w]*a.width[w] < numRegs-bits.OnesCount16(a.forbid[w]):
				// Sure of a color: the first such, in the webs' order.
				// (A web that takes two registers needs two side by
				// side, and each register a neighbor has can spoil two
				// such places.)
				next, easy = w, true
			case next < 0 || a.saving[w]*(degree[next]+1) < a.saving[next]*(degree[w]+1):
				// Else the least saving for each neighbor it would free
				// (compared by cross-multiplying, to stay in integers).
				next = w
			}
		})

		if next < 0 {
			break
		}

		left.remove(next)
		aside = append(aside, next)

		a.neighbors[next].each(func(x int) {
			if left.has(x) {
				degree[x] -= a.width[next]
			}
		})
	}

	// Take them back, last first, each getting a register no neighbor
	// has, the cheapest there is for it (choose).
	for w := range a.register {
		a.register[w] = -1
	}

	a.scratchAt = map[site]uint8{}
	base := a.inMask

	for k := len(aside) - 1; k >= 0; k-- {
		w := aside[k]
		taken := uint16(0)

		a.neighbors[w].each(func(x int) {
			if reg := a.register[x]; reg >= 0 {
				taken |= a.units(x, reg)
			}
		})

		// The register of a web this one is copied to or from, if this
		// one may have it: the copy is then an instruction that does
		// nothing, and goes.
		copy := -1

		for _, x := range a.copies[w] {
			if reg := a.register[x]; reg >= 0 && taken&a.units(w, reg) == 0 {
				copy = reg

				break
			}
		}

		if reg := a.choose(w, taken, copy); reg >= 0 {
			a.take(w, reg)
		}
	}

	// A register that doesn't save more than its save and restore cost
	// is given back. R0 and R1 aren't saved, and a register the routine's
	// code changes whatever the webs do (base) is saved anyway.
	// (A web in two registers saves through both: half through each.)
	var saved [numRegs]int

	for w, reg := range a.register {
		for unit := reg; reg >= 0 && unit < reg+a.width[w]; unit++ {
			saved[unit] += a.saving[w] / a.width[w]
		}
	}

	for w, reg := range a.register {
		for unit := reg; reg >= 0 && unit < reg+a.width[w]; unit++ {
			if unit >= 2 && !base[unit] && saved[unit] <= saveCost {
				a.register[w] = -1
			}
		}
	}

	// A web that was joined to another has the other's register.
	// (Through however many joins: a web may stand for one that was
	// itself joined into another later.)
	for w := range a.register {
		last := w
		for joined[last] != last {
			last = joined[last]
		}

		a.register[w] = a.register[last]
	}
}

// settle makes sure, now that the webs' registers are decided, that every
// statement's code still has the scratch registers it needs, and takes
// registers back from webs where it doesn't.
//
// While coloring, a web is given a scratch register only if every
// statement it is busy at keeps the registers its code needs (fits). But
// what a statement needs was asked of the code generator with every
// promising slot written as a register (survey), and not every web gets
// one: some lose out in the coloring, and some are given a register and
// then lose it because it wouldn't earn its place in the entry mask. For
//
//	A(I) = A(J) + 1
//
// with I and J taken to be in registers the answer is "no register
// needed": ADDL3 #1,A[R7],A[R6]. With J in the frame after all, the code
// must load J to index by it, and needs one. If by then webs hold all six
// scratch registers across the statement, which a need of none allowed,
// there is nowhere to load it: the code generator would stop the
// compilation ("out of registers").
//
// The code generator can write any statement with two scratch registers
// free, computing parts of it into the frame if it must (codegen's
// fit.go). So the rule here: a statement that touches a web the survey
// took to be in a register and that has none must have two free. Where it
// hasn't, the web that would lose least gives up its scratch register
// and stays in the frame (which is always possible: the frame slot is
// where the value was before this pass). That web is then itself one the
// survey was wrong about, so the check starts again; each round takes a
// register from one web, so it ends.
func (a *allocator) settle() {
	// The webs a statement or terminator reads or stores, by place.
	touched := func(here site) []int {
		return slices.Concat(a.readsAt[here], a.storesAt[here])
	}

	// The scratch registers the webs busy at a place hold.
	taken := func(here site) uint8 {
		const scratch = 1<<numScratch - 1

		var mask uint8

		for _, w := range a.busyAt[here] {
			if reg := a.register[w]; reg >= 0 {
				mask |= uint8(a.units(w, reg) & scratch)
			}
		}

		return mask
	}

	// Whether the code at a place may be short of registers.
	short := func(here site) bool {
		room := numScratch - bits.OnesCount8(taken(here))
		if room >= 2 {
			return false
		}

		if a.need[here] > room {
			return true
		}

		for _, w := range touched(here) {
			if a.register[w] < 0 && a.assumed[a.webs[w].slot] {
				return true
			}
		}

		return false
	}

	// The places in a fixed order, so that the same program always
	// compiles to the same code.
	var places []site

	for _, b := range a.g.Order {
		for i := range len(b.Stmts) + 1 {
			places = append(places, site{b, i})
		}
	}

	for again := true; again; {
		again = false

		for _, here := range places {
			if !short(here) {
				continue
			}

			// The web in a scratch register here that saves least.
			loser := -1

			for _, w := range a.busyAt[here] {
				if reg := a.register[w]; reg >= 0 && reg < numScratch && (loser < 0 || a.saving[w] < a.saving[loser]) {
					loser = w
				}
			}

			if loser < 0 {
				break
			}

			a.register[loser] = -1
			again = true
		}
	}
}

// coalesce joins webs that a copy connects and that don't interfere, so
// that they get one register and the copy is no instruction at all:
//
//	T = A + B;        ADDL3  A,B,R0
//	X = T;            MOVL   R0,R6      gone, if T and X are one web:
//	                                    ADDL3 A,B,R6
//
// (Two webs that are both wanted at some point interfere, and can't be
// joined: after PREV = P in a loop that then moves P on, PREV and P are
// different values. The copies that go are those where one web's life
// ends as the other's begins, which is what a copy usually is.)
//
// Coloring alone gets this by luck: the second of the two to be colored
// asks for the first one's register (choose), which it can't have if
// something else took it, or if the first was put in a register the
// second may not have (one a CMPC3 changes, when the second lives across
// the CMPC3). Joined beforehand, the two are one web to the coloring,
// with both webs' neighbors and both webs' forbidden registers.
//
// Joining can make coloring harder: the joined web has more neighbors
// than either. So two webs are joined only if the result is still sure
// of a register (Briggs's conservative test: it has fewer neighbors than
// registers it may have). The copies that run most often are tried
// first.
//
// in are the webs being colored; a web joined into another leaves it. The
// result says, for each web, the web that stands for it (itself, if it
// wasn't joined into another).
func (a *allocator) coalesce(in bitset) []int {
	joined := make([]int, len(a.webs))
	for w := range joined {
		joined[w] = w
	}

	// find is the web that stands for w now.
	find := func(w int) int {
		for joined[w] != w {
			w = joined[w]
		}

		return w
	}

	pairs := slices.Clone(a.pairs)
	slices.SortStableFunc(pairs, func(x, y copyPair) int { return y.weight - x.weight })

	for _, p := range pairs {
		x, y := find(p.to), find(p.from)
		if x == y || !in.has(x) || !in.has(y) || a.neighbors[x].has(y) || a.width[x] != a.width[y] {
			continue
		}

		forbid := a.forbid[x] | a.forbid[y]

		// The joined web's neighbors, among the webs being colored.
		count := 0

		both := slices.Clone(a.neighbors[x])
		both.addAll(a.neighbors[y])
		both.each(func(z int) {
			if in.has(z) {
				count += a.width[z]
			}
		})

		if count*a.width[x] >= numRegs-bits.OnesCount16(forbid) {
			continue
		}

		// y goes into x.
		joined[y] = x
		in.remove(y)

		a.neighbors[y].each(func(z int) {
			a.neighbors[x].add(z)
			a.neighbors[z].add(x)
		})

		a.forbid[x] = forbid
		a.saving[x] += a.saving[y]
		a.sitesOf[x] = append(a.sitesOf[x], a.sitesOf[y]...)
		a.copies[x] = append(a.copies[x], a.copies[y]...)

		if a.hint[x] < 0 {
			a.hint[x] = a.hint[y]
		}
	}

	return joined
}

// rewrite makes each web that has a register a register cell: its reads
// and stores name the cell, and where PLIGRTL is given its slot's
// address, the frame slot, its home, is stored before the call and loaded
// after it.
func (a *allocator) rewrite() {
	// One cell for a slot and a register, however many webs of the slot
	// have that register.
	type key struct {
		slot *ir.Slot
		reg  int
	}

	cells := map[key]*ir.Slot{}
	cellOf := make([]*ir.Slot, len(a.webs))

	for w, reg := range a.register {
		if reg < 0 {
			continue
		}

		home := a.webs[w].slot
		k := key{home, reg}

		if cells[k] == nil {
			cells[k] = &ir.Slot{Name: home.Name, Kind: home.Kind, Size: home.Size, Sym: home.Sym, Note: home.Note,
				Routine: a.r, Indirect: home.Indirect, InRegister: true, Register: reg}
			a.r.Registers = append(a.r.Registers, cells[k])
		}

		cellOf[w] = cells[k]
	}

	if len(a.r.Registers) == 0 {
		return
	}

	// The storage map lists the cells by register, then by name.
	slices.SortStableFunc(a.r.Registers, func(x, y *ir.Slot) int {
		if x.Register != y.Register {
			return x.Register - y.Register
		}

		return strings.Compare(x.Name, y.Name)
	})

	// A slot all of whose webs are in one register is in that register
	// wherever it is used: what /DEBUG's table can say of it
	// (ir.Slot.Cell). Any other cell holds its slot only in places.
	whole := map[*ir.Slot]*ir.Slot{}
	mixed := map[*ir.Slot]bool{}

	for w := range a.webs {
		home, cell := a.webs[w].slot, cellOf[w]

		switch first, seen := whole[home]; {
		case !seen:
			whole[home] = cell
		case first != cell:
			mixed[home] = true
		}
	}

	for k, cell := range cells {
		switch {
		case mixed[k.slot] || whole[k.slot] != cell:
			cell.Partial = true
		case a.args[k.slot]:
			// A parameter's address is in the argument list as long as
			// the routine runs, and in a register only from its first
			// use to its last: the debugger's table says the first.
			cell.Partial = true
		case a.homed[k.slot]:
			// The debugger finds this one in the frame, which is kept
			// up (below): a register holds a value only while the
			// routine still has a use for it, and the debugger may ask
			// at any time.
		default:
			k.slot.Cell = cell
		}
	}

	// What the code generator is told of each statement (ir.Hold): the
	// scratch registers that hold webs busy there, and those of them it
	// must leave as they are.
	a.r.Held = map[any]ir.Hold{}

	holdAt := func(here site) ir.Hold {
		var h ir.Hold

		// (The scratch registers are the low six bits of a web's.)
		const scratch = 1<<numScratch - 1

		for _, w := range a.busyAt[here] {
			if reg := a.register[w]; reg >= 0 {
				h.Busy |= uint8(a.units(w, reg) & scratch)
			}
		}

		for _, w := range a.keptAt[here] {
			if reg := a.register[w]; reg >= 0 {
				h.Kept |= uint8(a.units(w, reg) & scratch)
			}
		}

		return h
	}

	// loaded is whether the parameters' addresses have been loaded
	// (below).
	loaded := false

	for _, b := range a.g.Order {
		var out []ir.Stmt

		// current are the synced webs whose home holds the register's
		// value already: a run of PLIGRTL calls (a PUT's IO_BEGIN,
		// IO_PUT, IO_END) needs one store before the first.
		current := map[int]bool{}

		for i := 0; i <= len(b.Stmts); i++ {
			here := site{b, i}

			// What the statement passes by reference (a mathematical
			// routine's arguments) stays the frame slot, which is made
			// current before it.
			var passed []*ir.Slot
			if i < len(b.Stmts) {
				passed = a.passed(b.Stmts[i])
			}

			rw := &rewriter{
				mem: func(m ir.Mem) ir.Mem {
					if slices.Contains(passed, m.Slot) {
						return m
					}

					if w := a.ws.read[siteSlot{here, m.Slot}]; w != nil && m.Frame == nil {
						if cell := cellOf[a.number[w]]; cell != nil {
							m.Slot = cell
						}
					}

					return m
				},
				stored: func(m ir.Mem) ir.Mem {
					if w := a.ws.stored[siteSlot{here, m.Slot}]; w != nil && plainSlot(m) {
						if cell := cellOf[a.number[w]]; cell != nil {
							m.Slot = cell
						}
					}

					return m
				},
			}

			hold := holdAt(here)

			// add puts a statement of the pass's own beside the one
			// here: a store of a home or a load of a cell, which needs
			// no register of its own and changes none but the cell it
			// loads (the web loaded's, -1 for a store).
			add := func(sync ir.Stmt, loaded int) {
				h := ir.Hold{Busy: hold.Busy, Kept: hold.Busy}
				if loaded >= 0 {
					h.Kept &^= uint8(a.units(loaded, a.register[loaded]) & (1<<numScratch - 1))
				}

				a.r.Held[sync] = h
				out = append(out, sync)
			}

			// The parameters' addresses that have registers are loaded
			// at the routine's entry, after the statements that read
			// what the caller left in registers (the static link, in
			// R1), which a load might otherwise overwrite.
			if b == a.r.Blocks[0] && !loaded && (i == len(b.Stmts) || !arrives(b.Stmts[i])) {
				loaded = true

				for w, x := range a.webs {
					if a.args[x.slot] && cellOf[w] != nil {
						add(&ir.Assign{To: ir.Mem{Slot: cellOf[w]}, Value: &ir.Load{From: ir.Mem{Slot: x.slot}, W: ir.Long}}, w)
					}
				}
			}

			if i == len(b.Stmts) {
				rw.term(b.End)
				a.r.Held[b.End] = hold

				break
			}

			st := b.Stmts[i]
			a.r.Held[st] = hold
			read, stored := a.touches(b, i)

			// Before the call, each home PLIGRTL may read is made
			// current. (Taking a slot's address is no read of it, so
			// the statement itself, rewritten after, still names the
			// home where it passes the address.)
			for _, slot := range read {
				w := a.ws.read[siteSlot{here, slot}]
				if w == nil || cellOf[a.number[w]] == nil || current[a.number[w]] {
					continue
				}

				add(bitCopy(slot, cellOf[a.number[w]]), -1)
				current[a.number[w]] = true
			}

			// (What the statement itself stores, a call's result, is
			// asked before its slots are renamed.)
			named := definesSlot(st)

			rw.stmt(st)
			out = append(out, st)

			// A store into a cell leaves its home behind.
			for _, w := range a.storesAt[here] {
				delete(current, w)
			}

			// But a slot whose frame copy others read (homed: the
			// static link, and what the debugger finds a place through)
			// has its home written with every store the statement
			// names.
			if named != nil && a.homed[named] {
				if w := a.ws.stored[siteSlot{here, named}]; w != nil && cellOf[a.number[w]] != nil {
					add(bitCopy(named, cellOf[a.number[w]]), -1)
					current[a.number[w]] = true
				}
			}

			// After a call that may have stored into a home, the cell is
			// loaded from it, unless the statement's own store (a call's
			// result) came last.
			for _, slot := range stored {
				w := a.ws.stored[siteSlot{here, slot}]
				if w == nil || cellOf[a.number[w]] == nil || slot == named {
					continue
				}

				add(bitCopy(cellOf[a.number[w]], slot), a.number[w])
				current[a.number[w]] = true
			}
		}

		b.Stmts = out
	}
}

// bitCopy is a statement that copies a slot's bytes to another of its
// size, a home's to its register cell or back: a longword's as a longword
// (MOVL), a quadword's as a quadword (MOVQ). A floating value is copied as
// those bits too, not by a floating move, which would fault on a value
// that is no floating number (a variable never set), where the program as
// written moves nothing at all.
func bitCopy(to, from *ir.Slot) ir.Stmt {
	if to.Size == 8 {
		return &ir.Move{To: ir.Text{At: ir.Mem{Slot: to}, Length: 8}, From: ir.Text{At: ir.Mem{Slot: from}, Length: 8}, Apart: true}
	}

	return &ir.Assign{To: ir.Mem{Slot: to}, Value: &ir.Load{From: ir.Mem{Slot: from}, W: ir.Long}}
}

// floatCandidates are the slots that hold a floating value and may be
// kept in registers (the file's comment, "Floating values"): a slot of
// four bytes (FLOAT BINARY(24), one register) or eight (FLOAT BINARY(53),
// two), every reference to which, in the routine, is a floating operand
// of the slot's whole size and one format, read or stored where it is.
//
// That leaves out a slot some statement reaches in parts or as something
// else (a complex value's half, its bytes as a string) and one whose
// address is taken. A mathematical routine takes its arguments by
// reference: a slot passed to one may still be a candidate (byRef says
// which are passed), its frame slot written before the call. As for
// longwords, a slot an ON-unit or a nested
// routine could reach is left out, and so, with /DEBUG's symbols, is a
// variable the program declares: the debugger is told only of longwords
// in registers.
func floatCandidates(r *ir.Routine, s *Storage) (candidates, byRef map[*ir.Slot]bool) {
	// Every reference to each slot, of any kind; an address taken.
	refs := map[*ir.Slot]int{}
	bad := map[*ir.Slot]bool{}

	all := &rewriter{
		inner: true,
		value: func(v ir.Value) ir.Value {
			if a, ok := v.(*ir.Addr); ok && a.Of.Slot != nil {
				// An address given only to calls that use it while
				// they run (Summary.given: PLIGRTL's, and those of
				// procedures the slot is confined to) leaves the slot
				// a candidate: the allocator keeps the frame slot up
				// around each such call (touches). Any other address
				// taken, or the address of a part, refuses it.
				if !plainSlot(a.Of) || !s.sum.given(a.Of.Slot) {
					bad[a.Of.Slot] = true
				}
			}

			return v
		},
		mem: func(m ir.Mem) ir.Mem {
			if m.Slot != nil {
				refs[m.Slot]++
			}

			return m
		},
		stored: func(m ir.Mem) ir.Mem {
			if m.Slot != nil {
				refs[m.Slot]++
			}

			return m
		},
	}

	// The references that are whole floating operands, and their format.
	whole := map[*ir.Slot]int{}
	format := map[*ir.Slot]ir.Floating{}

	use := func(f ir.Floating) {
		slot := f.At.Slot
		if slot == nil {
			return
		}

		if !plainSlot(f.At) || f.Complex || f.Size() != slot.Size {
			bad[slot] = true

			return
		}

		if old, seen := format[slot]; seen && old.Format != f.Format {
			bad[slot] = true
		}

		format[slot] = f
		whole[slot]++
	}

	byRef = map[*ir.Slot]bool{}

	var cond func(ir.Cond)

	cond = func(c ir.Cond) {
		switch c := c.(type) {
		case *ir.FloatCmp:
			use(c.Left)
			use(c.Right)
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

	for _, b := range r.Blocks {
		all.stmts(b.Stmts)
		all.term(b.End)

		for _, st := range b.Stmts {
			switch x := st.(type) {
			case *ir.Float:
				use(x.Left)
				use(x.Right)
				use(x.To)
			case *ir.FloatMove:
				use(x.From)
				use(x.To)
			case *ir.LongToFloat:
				use(x.To)
			case *ir.FloatToLong:
				use(x.From)
			case *ir.Power:
				use(x.Base)
				use(x.Real)
				use(x.To)
			case *ir.MathCall:
				// The arguments are passed by reference: read from the
				// frame slot, which the allocator keeps up at the call
				// (touches).
				for _, arg := range x.Args {
					use(arg)

					if arg.At.Slot != nil {
						byRef[arg.At.Slot] = true
					}
				}

				// A result too long for R0 and R1 is written through
				// its address.
				if x.To.Size() > 8 {
					if x.To.At.Slot != nil {
						bad[x.To.At.Slot] = true
					}
				} else {
					use(x.To)
				}
			case *ir.Call:
				// A function's value from R0 and R1.
				if x.Quad && x.Result != nil && plainSlot(*x.Result) && x.Result.Slot.Size == 8 {
					whole[x.Result.Slot]++
				}
			}
		}

		switch t := b.End.(type) {
		case *ir.Branch:
			cond(t.If)
		case *ir.Return:
			// The function's own value, moved to R0 and R1.
			if t.Result != nil && plainSlot(*t.Result) && t.Result.Slot.Size == 8 {
				whole[t.Result.Slot]++
			}
		}
	}

	touched := touchedInCondition(r, s)
	candidates = map[*ir.Slot]bool{}

	for _, slot := range r.Slots {
		switch {
		case slot.Size != 4 && slot.Size != 8,
			bad[slot] || whole[slot] == 0 || whole[slot] != refs[slot] || touched[slot],
			format[slot].At.Slot == nil && slot.Size == 4,
			slot.Kind != ir.Variable && slot.Kind != ir.Temporary && slot.Kind != ir.FloatTemporary,
			s.sum.taken[slot] || s.sum.escaped[slot] || s.reachedByNested(slot),
			s.sum.wholeVariables && slot.Sym != nil:
			continue
		}

		candidates[slot] = true
	}

	return candidates, byRef
}

// touchedInCondition are the slots PLIGRTL, or a procedure a slot is
// confined to, may touch from inside a branch's condition: a home can't
// be written and read back around such a call (the pass keeps homes up
// around statements), so the slot stays in memory.
func touchedInCondition(r *ir.Routine, s *Storage) map[*ir.Slot]bool {
	touched := map[*ir.Slot]bool{}

	for _, b := range r.Blocks {
		for _, c := range s.TermEffects(b.End).Calls {
			for _, slot := range r.Slots {
				if s.sum.given(slot) && s.CallTouches(c, whole(slot)) {
					touched[slot] = true
				}
			}
		}
	}

	return touched
}

// unwoundInto reports whether block b is entered other than by the
// routine's own paths and its calls: by a GOTO from a nested routine, or
// through a LABEL value.
func unwoundInto(r *ir.Routine, g *Graph, b *ir.Block) bool {
	started := b == r.Blocks[0] || slices.ContainsFunc(r.Entries, func(e *ir.Entry) bool { return e.First == b })

	return g.IsEntry(b) && !started
}

// arrives reports whether a statement only takes in what the caller left
// in a register, or marks a source line: what a routine's entry block
// begins with.
func arrives(st ir.Stmt) bool {
	switch x := st.(type) {
	case *ir.Line:
		return true
	case *ir.Assign:
		_, ok := x.Value.(*ir.Register)

		return ok
	}

	return false
}

// addressSlots are the slots that hold an address the routine never
// changes, which may be in registers by rules of their own (the file's
// comment, "Addresses"): args, the parameters' addresses in the argument
// list (ir.Slot.Arg), and link, the static link's slot, nil if it is no
// candidate.
//
// Each must be read only as a longword or as the address of what it
// points to, and by this routine's own code; an argument's slot is never
// written, and the link's only where the routine is entered, from the
// register the caller passed it in.
func addressSlots(r *ir.Routine, s *Storage) (args []*ir.Slot, link *ir.Slot) {
	mine := map[*ir.Slot]bool{}
	for _, slot := range r.Params {
		mine[slot] = true
	}

	if r.Link != nil {
		mine[r.Link] = true
	}

	if len(mine) == 0 {
		return nil, nil
	}

	bad := map[*ir.Slot]bool{}
	reads, plain, longs := map[*ir.Slot]int{}, map[*ir.Slot]int{}, map[*ir.Slot]int{}

	count := eachRead(func(v ir.Value, m *ir.Mem) {
		if m != nil && mine[m.Slot] {
			reads[m.Slot]++

			switch {
			case m.Frame != nil:
				bad[m.Slot] = true
			case m.Deferred:
			case m.Index == nil && m.Bit == nil && m.Offset == 0:
				plain[m.Slot]++
			default:
				bad[m.Slot] = true
			}
		}

		if load, ok := v.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
			longs[load.From.Slot]++
		}
	})

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			count.stmt(st)

			for _, p := range s.StmtEffects(st).Writes {
				// (A store through a parameter's address writes what
				// the address points to, not the slot that holds it.)
				if p.Kind != InFrame || p.Slot == nil || !mine[p.Slot] {
					continue
				}

				// The link, taken from the register it arrives in, is
				// the one store allowed.
				if x, ok := st.(*ir.Assign); !ok || p.Slot != r.Link || !plainSlot(x.To) || !arrives(st) {
					bad[p.Slot] = true
				}
			}
		}

		count.term(b.End)
	}

	ok := func(slot *ir.Slot) bool {
		return slot.Size == 4 && !bad[slot] && reads[slot] > 0 && plain[slot] == longs[slot]
	}

	for _, slot := range r.Params {
		if ok(slot) {
			args = append(args, slot)
		}
	}

	if r.Link != nil && ok(r.Link) {
		link = r.Link
	}

	return args, link
}

// cellCandidates are the slots that may be register cells, with their
// weights.
func cellCandidates(r *ir.Routine, s *Storage) map[*ir.Slot]int {
	plainReads, longLoads := map[*ir.Slot]int{}, map[*ir.Slot]int{}
	bad := map[*ir.Slot]bool{}
	weight := map[*ir.Slot]int{}

	g := NewGraph(r)

	for _, b := range r.Blocks {
		w := 1
		if l := g.LoopOf(b); l != nil {
			for range l.Depth {
				w *= 8
			}
		}

		count := eachRead(func(v ir.Value, m *ir.Mem) {
			if m != nil && m.Slot != nil {
				switch {
				case m.Frame != nil:
					bad[m.Slot] = true
				case m.Deferred:
					weight[m.Slot] += w
				case m.Index == nil && m.Bit == nil && m.Offset == 0:
					plainReads[m.Slot]++
					weight[m.Slot] += w
				default:
					bad[m.Slot] = true
				}
			}

			if load, ok := v.(*ir.Load); ok && plainSlot(load.From) && load.W == ir.Long {
				longLoads[load.From.Slot]++
			}
		})

		for _, st := range b.Stmts {
			count.stmt(st)
			checkWrites(st, s, bad, weight, w)
		}

		count.term(b.End)
	}

	for slot := range touchedInCondition(r, s) {
		bad[slot] = true
	}

	candidates := map[*ir.Slot]int{}

	for _, slot := range r.Slots {
		switch {
		case slot.Size != 4 || bad[slot] || plainReads[slot] != longLoads[slot],
			slot.Kind != ir.Variable && slot.Kind != ir.Temporary && slot.Kind != ir.Control,
			slot == r.Link || slot == r.ArgList || slot == r.OnTable,
			s.sum.taken[slot] || s.sum.escaped[slot] || s.reachedByNested(slot):
			continue
		}

		if weight[slot] > 0 {
			candidates[slot] = weight[slot]
		}
	}

	return candidates
}

// checkWrites marks bad each slot a statement writes other than by a
// longword store of the whole of it, and weighs the stores.
func checkWrites(st ir.Stmt, s *Storage, bad map[*ir.Slot]bool, weight map[*ir.Slot]int, w int) {
	ok := map[*ir.Slot]bool{}

	var whole func(ir.Stmt)

	whole = func(st ir.Stmt) {
		switch x := st.(type) {
		case *ir.Assign:
			if plainSlot(x.To) && x.Value.Width() == ir.Long {
				ok[x.To.Slot] = true
			}
		case *ir.Call:
			if x.Result != nil && plainSlot(*x.Result) && !x.Quad {
				ok[x.Result.Slot] = true
			}
		case *ir.PackedToLong:
			if plainSlot(x.To) {
				ok[x.To.Slot] = true
			}
		case *ir.FloatToLong:
			if plainSlot(x.To) {
				ok[x.To.Slot] = true
			}
		case *ir.When:
			for _, y := range x.Then {
				whole(y)
			}

			for _, y := range x.Else {
				whole(y)
			}
		}
	}

	whole(st)

	for _, p := range s.StmtEffects(st).Writes {
		if p.Kind != InFrame || p.Slot == nil {
			continue
		}

		if !ok[p.Slot] || p.Whole || p.Offset != 0 || p.Size != 4 {
			bad[p.Slot] = true
		}

		weight[p.Slot] += w
	}
}

// onlyReads reports whether a PLIGRTL routine changes nothing its
// arguments address but its own state: the stream output routines, and
// the string functions whose value is a position or a count, which they
// return in R0.
func onlyReads(name string) bool {
	switch name {
	case "PLIG$IO_BEGIN", "PLIG$IO_PUT", "PLIG$IO_END",
		ir.StringIndex, ir.StringSearch, ir.StringVerify, ir.StringSearchTable, ir.StringVerifyTable,
		ir.StringIndexr, ir.StringSearchr, ir.StringVerifyr, ir.StringTally:
		return true
	}

	return strings.HasPrefix(name, "PLIG$PUT_")
}

// cellsOf are the names of the routine's register cells, each once, for
// tests.
func cellsOf(r *ir.Routine) []string {
	var names []string

	for _, c := range r.Registers {
		if !slices.Contains(names, c.Name) {
			names = append(names, c.Name)
		}
	}

	slices.Sort(names)

	return names
}
