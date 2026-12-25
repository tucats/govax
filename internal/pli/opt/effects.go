package opt

import (
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Effects: what a statement reads and writes, what a call may touch that
// the statement doesn't name, and which statements can raise a condition
// (Decisions 4 and 5 of docs/planning/PHASE-131 - PLI optimizer.md, and
// the author's answer 2).
//
// # What a call may touch
//
// A call may read or change any storage the callee can reach: STATIC and
// EXTERNAL data, anything through an address, a slot whose address the
// program takes (passed by reference, named by ADDR, put in a
// descriptor). It may also reach an outer block's variables through the
// static link, if it is a nested procedure:
//
//	OUTER: PROCEDURE OPTIONS(MAIN);
//	    DECLARE (SUM, STEP) FIXED BINARY(31);
//	    ...
//	    DO I = 1 TO 100; SUM = SUM + F(I); END;
//	F:  PROCEDURE(K) RETURNS(FIXED BINARY(31));
//	    RETURN(K * STEP);
//	END F;
//	END OUTER;
//
// F reads STEP and never SUM, so SUM can stay in a register across the
// calls of F. Which outer variables each nested routine reaches, by
// itself, through what it calls, and through the ON-units it establishes,
// is the Summary's to say, for the whole compilation at once (answer 2).
// A routine called through an ENTRY value, or an ON-unit, which the
// condition handler calls, can't be traced to its callers; what such a
// routine reaches may be touched by any call of a routine the
// compilation doesn't have (PLIRTL's, an external procedure's), and is
// ON-visible.
//
// # What can raise a condition
//
// An ON-unit may read any variable it can name whenever a condition is
// raised, so a value kept in a register must be in memory then (Decision
// 5). The statements that can raise are calls, packed decimal and
// floating operations, conversions, and longword arithmetic that can
// overflow (the entry mask's IV makes it trap); Effects.Raises says
// which, and a pass treats such a statement as reading every ON-visible
// place.

// Effects are what one statement, terminator, or block does to storage.
type Effects struct {
	// Reads and Writes are the places it names.
	Reads, Writes []Place

	// Calls are the routines it calls.
	Calls []Callee

	// Unknown is set if it calls a routine the compilation doesn't have
	// (Calls has a nil), which may touch any reachable storage and call
	// any routine of the compilation's whose address went out.
	Unknown bool

	// Raises is set if it can raise a condition.
	Raises bool

	// Labels are the blocks it makes LABEL values of.
	Labels []*ir.Block
}

// Callee is a routine a statement calls: Routine an internal one, nil for
// one the compilation doesn't have, Name its name ("" through an ENTRY
// value).
type Callee struct {
	Routine *ir.Routine
	Name    string
}

// rtl reports whether the callee is one of PLIGRTL's routines, which
// read and write what the arguments of its calls address, keep such an
// address only while one statement's calls go on (GET STRING's target,
// from PLIG$IO_BEGIN to PLIG$IO_END), and never in a place the program
// can read.
func (c Callee) rtl() bool {
	return strings.HasPrefix(c.Name, "PLIG$")
}

// ioFamily reports whether a PLIGRTL routine is one of the stream I/O
// routines, which work together through a statement's state block: an
// address one of them is given (GET STRING's source, PUT STRING's target,
// a GET DATA item) may be used by another, up to the statement's
// PLIG$IO_END. Every other PLIGRTL routine reads and stores only through
// what that one call gives it.
func ioFamily(name string) bool {
	return strings.HasPrefix(name, "PLIG$IO_") || strings.HasPrefix(name, "PLIG$PUT_") || strings.HasPrefix(name, "PLIG$GET_")
}

// Summary is what each routine of a compilation can reach of the others'
// storage, found for the whole program at once.
type Summary struct {
	// reaches are, for each routine, the slots of other routines' frames
	// it may read or write: by itself through the static link, through
	// the nested routines it calls, and through the ON-units it
	// establishes, to their end.
	reaches map[*ir.Routine]map[*ir.Slot]bool

	// unknown are the routines that call, directly or through those they
	// call, a routine the compilation doesn't have.
	unknown map[*ir.Routine]bool

	// escaped are the slots a routine whose address went out (an ON-unit,
	// an ENTRY value's) may reach: what any call may touch through the
	// static link, since any callee may raise a condition or call through
	// an ENTRY value, and the ON-visible slots.
	escaped map[*ir.Slot]bool

	// taken are the slots whose address the program takes, other than
	// for PLIGRTL's calls: an address that can go anywhere.
	taken map[*ir.Slot]bool

	// rtl are the slots whose address goes only to PLIGRTL's calls,
	// directly or in a descriptor: what such a call may touch, and no
	// other.
	rtl map[*ir.Slot]bool

	// rtlWritten are those of rtl whose address goes to a PLIGRTL
	// routine that may store through it (GET's targets), not only read
	// (PUT's items): a slot in rtl and not here still holds only what the
	// routine's own statements stored.
	rtlWritten map[*ir.Slot]bool

	// rtlIO are those of rtl whose address goes to one of PLIGRTL's
	// stream I/O routines (ioFamily), which may keep it from one call to
	// another of a statement. described are, for each descriptor slot,
	// the slots whose addresses it is ever given. With them the register
	// allocator works out which of PLIGRTL's calls can touch a slot
	// (allocator.touches).
	rtlIO     map[*ir.Slot]bool
	described map[*ir.Slot]map[*ir.Slot]bool

	// confined are the slots whose address goes, besides to PLIGRTL,
	// only to procedures of the compilation that can't keep it
	// (confined.go): for each such slot, the procedures it is given to,
	// and whether each only reads through the address (confinedRead) or
	// may store through it (confinedWrite). Only a call of one of those
	// procedures can touch the slot, and only while it runs.
	confined map[*ir.Slot]map[*ir.Routine]confinement

	// debugged are the slots /DEBUG's table finds a name's place through
	// when the place is worked out as the program runs (ir.DebugSlots:
	// the address past a member whose size is computed, say). The
	// debugger reads them from the frame at any time, so the frame's
	// copy is kept up wherever else the value is held (registers.go).
	debugged map[*ir.Slot]bool

	// wholeVariables is whether each of the program's variables must be
	// in one place for the whole of its routine's run, for the debugger
	// (ir.Program.DebugSymbols).
	wholeVariables bool

	// byName are the routines by their names.
	byName map[string]*ir.Routine

	// needsLink are the routines that need the static link they're given
	// (linkage.go's findNeedsLink).
	needsLink map[*ir.Routine]bool
}

// Summarize finds a program's Summary.
func Summarize(prog *ir.Program) *Summary {
	s := &Summary{
		reaches:    map[*ir.Routine]map[*ir.Slot]bool{},
		unknown:    map[*ir.Routine]bool{},
		escaped:    map[*ir.Slot]bool{},
		taken:      map[*ir.Slot]bool{},
		rtl:        map[*ir.Slot]bool{},
		rtlWritten: map[*ir.Slot]bool{},
		rtlIO:      map[*ir.Slot]bool{},
		confined:   map[*ir.Slot]map[*ir.Routine]confinement{},
		debugged:   map[*ir.Slot]bool{},

		wholeVariables: prog.DebugSymbols,
		byName:         map[string]*ir.Routine{},
		needsLink:      map[*ir.Routine]bool{},
	}

	for _, d := range prog.Debug {
		for _, slot := range []*ir.Slot{d.Descriptor, d.Past, d.Place} {
			if slot != nil {
				s.debugged[slot] = true
			}
		}
	}

	// Where addresses go, for taken and rtl: a descriptor slot's are
	// wherever the descriptor goes.
	stored := map[*ir.Slot]map[*ir.Slot]bool{}
	descToRTL, descOut := map[*ir.Slot]bool{}, map[*ir.Slot]bool{}
	descToWriter, descToIO := map[*ir.Slot]bool{}, map[*ir.Slot]bool{}
	descRTL, descWriter := map[*ir.Slot]bool{}, map[*ir.Slot]bool{}

	for _, r := range prog.Routines {
		s.byName[r.Name] = r
		s.reaches[r] = map[*ir.Slot]bool{}
	}

	// Each routine's own: the outer slots it names, the routines it calls
	// or establishes, and whose addresses go out.
	callees := map[*ir.Routine][]*ir.Routine{}
	escaping := map[*ir.Routine]bool{}

	// given are the addresses of slots passed to procedures of the
	// compilation, each with the procedure and the argument: taken or
	// confined, which is settled below, when every routine has been
	// looked at.
	var given []givenArg

	for _, r := range prog.Routines {
		if r.OnUnit {
			escaping[r] = true
		}

		st := &Storage{r: r, sum: s}
		w := &walker{s: st}

		for _, b := range r.Blocks {
			w.collect = &Effects{}
			w.held = descriptorsHeld(b)
			w.block(b)

			for _, p := range append(w.collect.Reads, w.collect.Writes...) {
				if p.Kind == InFrame && p.Slot != nil && p.Slot.Routine != nil && p.Slot.Routine != r {
					s.reaches[r][p.Slot] = true
				}
			}

			for _, c := range w.collect.Calls {
				if c.Routine == nil {
					s.unknown[r] = true
				} else {
					callees[r] = append(callees[r], c.Routine)
				}
			}
		}

		for name := range w.named {
			if c := s.byName[name]; c != nil {
				escaping[c] = true
				callees[r] = append(callees[r], c)
			}
		}

		for slot := range w.taken {
			s.taken[slot] = true
		}

		given = append(given, w.given...)

		for slot := range w.toRTL {
			s.rtl[slot] = true
		}

		for slot := range w.toWriter {
			s.rtlWritten[slot] = true
		}

		for d := range w.descToWriter {
			descToWriter[d] = true
		}

		for slot := range w.toIO {
			s.rtlIO[slot] = true
		}

		for d := range w.descRTL {
			descRTL[d] = true
		}

		for d := range w.descWriter {
			descWriter[d] = true
		}

		for d := range w.descToIO {
			descToIO[d] = true
		}

		for d, slots := range w.stored {
			if stored[d] == nil {
				stored[d] = map[*ir.Slot]bool{}
			}

			for slot := range slots {
				stored[d][slot] = true
			}
		}

		for d := range w.descToRTL {
			descToRTL[d] = true
		}

		for d := range w.descOut {
			descOut[d] = true
		}
	}

	// The addresses given to the compilation's own procedures: confined
	// where the procedure can't keep what it is given, taken where it
	// might (confined.go).
	s.settleGiven(prog, given, descRTL, descOut, descWriter)

	// (A descriptor whose own address the program keeps, in a slot, is
	// out as well: whatever reads through that address reads what the
	// descriptor holds.)
	for d, slots := range stored {
		for slot := range slots {
			if descOut[d] || s.taken[d] {
				s.taken[slot] = true
			}

			if descToRTL[d] {
				s.rtl[slot] = true
			}

			if descToWriter[d] {
				s.rtlWritten[slot] = true
			}

			if descToIO[d] {
				s.rtlIO[slot] = true
			}
		}
	}

	s.described = stored

	// To their end: a routine reaches what its callees reach (but its own
	// slots), and calls unknown routines if they do.
	for changed := true; changed; {
		changed = false

		for _, r := range prog.Routines {
			for _, c := range callees[r] {
				for slot := range s.reaches[c] {
					if slot.Routine != r && !s.reaches[r][slot] {
						s.reaches[r][slot] = true
						changed = true
					}
				}

				if s.unknown[c] && !s.unknown[r] {
					s.unknown[r] = true
					changed = true
				}
			}
		}
	}

	for r := range escaping {
		for slot := range s.reaches[r] {
			s.escaped[slot] = true
		}
	}

	s.findNeedsLink(prog)

	return s
}

// Storage is what a routine's analyses know of storage: the program's
// Summary, seen from the routine.
type Storage struct {
	r   *ir.Routine
	sum *Summary
}

// NewStorage is routine r's Storage, with the program's Summary.
func NewStorage(r *ir.Routine, sum *Summary) *Storage {
	return &Storage{r: r, sum: sum}
}

// CallTouches reports whether a call may read or change place p.
func (s *Storage) CallTouches(c Callee, p Place) bool {
	if s.Reachable(p) {
		return true
	}

	if p.Kind != InFrame || p.Slot == nil {
		return false
	}

	if c.rtl() && s.sum.rtl[p.Slot] {
		return true
	}

	callee := c.Routine

	// A procedure given the slot's address (and unable to keep it:
	// confined.go) reads or stores through it.
	if callee != nil && s.sum.confined[p.Slot][callee] != unconfined {
		return true
	}

	// What an ON-unit reaches, any call may touch: the callee can raise a
	// condition, and an ON-unit an active block established runs.
	if s.sum.escaped[p.Slot] {
		return true
	}

	if callee != nil && s.sum.reaches[callee][p.Slot] {
		return true
	}

	// An outer block's slot: another call of the outer block's own
	// nested routines may reach it in ways this routine can't trace
	// (through an ENTRY value made there), so a call of an unknown
	// routine may touch any of it.
	return callee == nil && !c.rtl() && p.Slot.Routine != nil && p.Slot.Routine != s.r
}

// OnVisible reports whether an ON-unit can read place p when a condition
// is raised: it is reachable through an address, or a slot an ON-unit or
// a routine called through an ENTRY value reaches.
func (s *Storage) OnVisible(p Place) bool {
	if s.Reachable(p) {
		return true
	}

	if p.Kind != InFrame || p.Slot == nil {
		return false
	}

	return s.sum.escaped[p.Slot] || (p.Slot.Routine != nil && p.Slot.Routine != s.r)
}

// Escaping reports whether a place is storage that something the routine
// doesn't see may change between its statements, an AST routine say: the
// author's answer 3's storage, which no pass keeps in a register or reads
// out of a loop. It is what an address can reach.
func (s *Storage) Escaping(p Place) bool {
	return s.Reachable(p)
}

// StmtEffects are what a statement does.
func (s *Storage) StmtEffects(st ir.Stmt) Effects {
	w := &walker{s: s, collect: &Effects{}}
	w.stmt(st)

	return *w.collect
}

// TermEffects are what a terminator does.
func (s *Storage) TermEffects(t ir.Terminator) Effects {
	w := &walker{s: s, collect: &Effects{}}
	w.term(t)

	return *w.collect
}

// BlockEffects are what a whole block does.
func (s *Storage) BlockEffects(b *ir.Block) Effects {
	w := &walker{s: s, collect: &Effects{}}
	w.block(b)

	return *w.collect
}

// Touches reports whether a statement's effects may read (or, with
// write, change) place p: by naming it, or by a call that may touch it.
func (s *Storage) Touches(e Effects, p Place, write bool) bool {
	list := e.Writes
	if !write {
		list = append(append([]Place(nil), e.Reads...), e.Writes...)
	}

	for _, q := range list {
		if s.Conflict(p, q) {
			return true
		}
	}

	for _, c := range e.Calls {
		if s.CallTouches(c, p) {
			return true
		}
	}

	return !write && e.Raises && s.OnVisible(p)
}

// walker collects a statement's effects.
type walker struct {
	s       *Storage
	collect *Effects

	// named, taken, toRTL, stored, descToRTL, and descOut are for
	// Summarize: named the routines whose addresses are taken, taken the
	// slots whose addresses go anywhere, toRTL those that go to a
	// PLIGRTL call, stored the slots whose addresses each descriptor
	// slot is given, and descToRTL and descOut the descriptor slots that
	// go to PLIGRTL's calls and to others.
	named              map[string]bool
	taken, toRTL       map[*ir.Slot]bool
	stored             map[*ir.Slot]map[*ir.Slot]bool
	descToRTL, descOut map[*ir.Slot]bool

	// toWriter and descToWriter are the slots and descriptor slots of
	// toRTL and descToRTL that go to a PLIGRTL routine that may store
	// through what it is given (Summary.rtlWritten).
	toWriter, descToWriter map[*ir.Slot]bool

	// descRTL and descWriter are every descriptor slot that goes to a
	// PLIGRTL call, and to one that may store through it. (descToRTL and
	// descToWriter are only those whose contents weren't known at the
	// call, so that every slot they are ever given must be taken to go
	// along.)
	descRTL, descWriter map[*ir.Slot]bool

	// toIO and descToIO are the slots and descriptor slots of toRTL and
	// descToRTL that go to one of PLIGRTL's stream I/O routines
	// (Summary.rtlIO).
	toIO, descToIO map[*ir.Slot]bool

	// held is what each descriptor holds at each call of the block being
	// walked, where that is known (descriptors.go), and now the call
	// statement being walked. Only Summarize, which walks whole blocks,
	// has them.
	held map[*ir.Call]map[*ir.Slot][]*ir.Slot
	now  *ir.Call

	// given are the routine's own slots whose addresses are arguments of
	// calls of the compilation's procedures, for Summarize to settle
	// (Summary.confined, or taken).
	given []givenArg
}

// mark adds slot to a set, making it first if it is nil.
func mark(set *map[*ir.Slot]bool, slot *ir.Slot) {
	if *set == nil {
		*set = map[*ir.Slot]bool{}
	}

	(*set)[slot] = true
}

// addressed is the slot an address value is of, if it is one's in this
// or an outer frame, not reached through another address.
func addressed(v ir.Value) *ir.Slot {
	if a, ok := v.(*ir.Addr); ok && a.Of.Slot != nil && !a.Of.Deferred {
		return a.Of.Slot
	}

	return nil
}

// read notes a place read. A descriptor slot's is noted for the Summary
// too (descOut): lowering only builds descriptors and gives their
// addresses to calls, but the code of a procedure expanded in line
// (inline.go) reads the descriptor its caller built, as the procedure read
// its parameter's: the address the descriptor holds is then in the hands
// of this routine's own statements, which may store through it, exactly
// as a routine given the descriptor could.
func (w *walker) read(p Place) {
	w.collect.Reads = append(w.collect.Reads, p)

	if p.Kind == InFrame && p.Slot != nil && p.Slot.Kind == ir.DescriptorSlot {
		mark(&w.descOut, p.Slot)
	}
}

func (w *walker) write(p Place) { w.collect.Writes = append(w.collect.Writes, p) }

// mem reads the values a place's position depends on.
func (w *walker) mem(m ir.Mem) {
	w.value(m.Index)
	w.value(m.Bit)
	w.value(m.Frame)
}

// readMem and writeMem name a place and read what its position needs.
func (w *walker) readMem(m ir.Mem, size int) {
	w.mem(m)
	w.read(placeOf(m, size))
	w.through(m)
}

func (w *walker) writeMem(m ir.Mem, size int) {
	w.mem(m)
	w.write(placeOf(m, size))
	w.through(m)
}

// outerAddress counts taking the address of an outer block's slot (a PUT
// LIST item in an ON-unit, say) as reading and writing it, so that the
// Summary knows the routine reaches it.
func (w *walker) outerAddress(m ir.Mem) {
	if m.Frame != nil && m.Slot != nil {
		p := placeOf(m, m.Slot.Size)
		w.read(p)
		w.write(p)
	}
}

// through reads the slot holding a place's address.
func (w *walker) through(m ir.Mem) {
	if m.Deferred && m.Slot != nil {
		w.read(placeOf(ir.Mem{Slot: m.Slot, Frame: m.Frame}, 4))
	}
}

func (w *walker) text(t ir.Text, write bool) {
	w.mem(t.At)
	w.through(t.At)
	w.value(t.Len)

	if write {
		w.write(textPlace(t))
	} else {
		w.read(textPlace(t))
	}
}

func (w *walker) packed(p ir.Packed, write bool) {
	w.mem(p.At)
	w.through(p.At)

	if write {
		w.write(packedPlace(p))
	} else {
		w.read(packedPlace(p))
	}
}

func (w *walker) float(f ir.Floating, write bool) {
	if f.At == (ir.Mem{}) {
		return
	}

	w.mem(f.At)
	w.through(f.At)

	if write {
		w.write(floatPlace(f))
	} else {
		w.read(floatPlace(f))
	}
}

// value reads what a value reads, and notes the addresses it takes.
func (w *walker) value(v ir.Value) {
	switch v := v.(type) {
	case nil:
	case *ir.Load:
		w.readMem(v.From, int(v.W))
	case *ir.Addr:
		w.mem(v.Of)
		w.through(v.Of)
		w.outerAddress(v.Of)

		if v.Of.Slot != nil && !v.Of.Deferred {
			mark(&w.taken, v.Of.Slot)
		}
	case *ir.GlobalAddr:
		if w.named == nil {
			w.named = map[string]bool{}
		}

		w.named[v.Name] = true
	case *ir.Op:
		w.value(v.Left)
		w.value(v.Right)

		switch v.Kind {
		case ir.BitAnd, ir.BitOr, ir.BitXor:
		default:
			w.collect.Raises = true
		}
	case *ir.Wide:
		w.value(v.Left)
		w.value(v.Right)
		w.collect.Raises = true
	case *ir.Convert:
		w.value(v.From)

		if v.To < v.From.Width() {
			w.collect.Raises = true
		}
	case *ir.Field:
		w.mem(v.At)
		w.through(v.At)
		w.read(fieldPlace(v.At))
		w.value(v.Size)
	case *ir.BitOrder:
		w.value(v.Left)
		w.value(v.Right)
	}
}

// cond reads what a condition reads.
func (w *walker) cond(c ir.Cond) {
	switch c := c.(type) {
	case *ir.Cmp:
		w.stmts(c.Before)
		w.value(c.Left)
		w.value(c.Right)
	case *ir.TextCmp:
		w.stmts(c.Before)
		w.text(c.Left, false)
		w.text(c.Right, false)
	case *ir.DecimalCmp:
		w.stmts(c.Before)
		w.packed(c.Left, false)
		w.packed(c.Right, false)
	case *ir.FloatCmp:
		w.stmts(c.Before)
		w.float(c.Left, false)
		w.float(c.Right, false)
	case *ir.And:
		w.cond(c.Left)
		w.cond(c.Right)
	case *ir.Or:
		w.cond(c.Left)
		w.cond(c.Right)
	case *ir.Not:
		w.cond(c.Of)
	}
}

func (w *walker) stmts(list []ir.Stmt) {
	for _, st := range list {
		w.stmt(st)
	}
}

// call notes a call of the routine named, and where its arguments'
// addresses go.
func (w *walker) call(name string, args []ir.Value) {
	c := Callee{Routine: w.s.sum.byName[name], Name: name}
	w.collect.Calls = append(w.collect.Calls, c)

	if c.Routine == nil {
		w.collect.Unknown = true
	}

	w.collect.Raises = true

	for i, a := range args {
		slot := addressed(a)

		switch {
		case slot == nil:
			w.value(a)
		case slot.Kind == ir.DescriptorSlot && c.rtl():
			// (For confined.go, which asks where a descriptor goes.)
			mark(&w.descRTL, slot)

			if storesThrough(c.Name, i) {
				mark(&w.descWriter, slot)
			}

			// What the descriptor holds goes to PLIGRTL: the slots it
			// holds at this call, where the block shows them
			// (descriptors.go), else whatever it is ever given.
			if held, known := w.held[w.now][slot]; known {
				for _, of := range held {
					mark(&w.toRTL, of)

					if storesThrough(c.Name, i) {
						mark(&w.toWriter, of)
					}

					if ioFamily(c.Name) {
						mark(&w.toIO, of)
					}
				}
			} else {
				mark(&w.descToRTL, slot)

				if storesThrough(c.Name, i) {
					mark(&w.descToWriter, slot)
				}

				if ioFamily(c.Name) {
					mark(&w.descToIO, slot)
				}
			}

			w.mem(a.(*ir.Addr).Of)
			w.outerAddress(a.(*ir.Addr).Of)
		case slot.Kind == ir.DescriptorSlot:
			mark(&w.descOut, slot)
			w.value(a)
		case c.rtl():
			mark(&w.toRTL, slot)

			if storesThrough(c.Name, i) {
				mark(&w.toWriter, slot)
			}

			if ioFamily(c.Name) {
				mark(&w.toIO, slot)
			}

			w.mem(a.(*ir.Addr).Of)
			w.outerAddress(a.(*ir.Addr).Of)
		case c.Routine != nil && slot.Routine == w.s.r && a.(*ir.Addr).Of.Frame == nil:
			// One of the routine's own slots, to a procedure of the
			// compilation: whether the address can go further is the
			// Summary's to find.
			w.given = append(w.given, givenArg{slot, c.Routine, i + 1})
			w.mem(a.(*ir.Addr).Of)
		default:
			w.value(a)
		}
	}
}

// stmt collects one statement's effects.
func (w *walker) stmt(st ir.Stmt) {
	switch s := st.(type) {
	case *ir.Line, *ir.SetHandler:
	case *ir.Assign:
		// An address stored in a descriptor slot goes where the
		// descriptor goes.
		if slot := addressed(s.Value); slot != nil && s.To.Slot != nil && s.To.Slot.Kind == ir.DescriptorSlot && !s.To.Deferred {
			if w.stored == nil {
				w.stored = map[*ir.Slot]map[*ir.Slot]bool{}
			}

			if w.stored[s.To.Slot] == nil {
				w.stored[s.To.Slot] = map[*ir.Slot]bool{}
			}

			w.stored[s.To.Slot][slot] = true
			w.mem(s.Value.(*ir.Addr).Of)
			w.outerAddress(s.Value.(*ir.Addr).Of)
		} else {
			w.value(s.Value)
		}

		w.writeMem(s.To, int(s.Value.Width()))
	case *ir.Move:
		w.text(s.From, false)
		w.text(s.To, true)
	case *ir.Fill:
		w.writeMem(s.To, s.Length)
	case *ir.Insert:
		w.value(s.Value)
		w.value(s.Size)
		w.mem(s.To)
		w.through(s.To)
		w.write(fieldPlace(s.To))
	case *ir.Call:
		if s.Via != nil {
			for _, a := range s.Args {
				w.value(a)
			}

			w.readMem(*s.Via, 8)
			w.collect.Calls = append(w.collect.Calls, Callee{})
			w.collect.Unknown = true
			w.collect.Raises = true
		} else {
			w.now = s
			w.call(s.Routine, s.Args)
			w.now = nil
		}

		w.value(s.Link)

		if s.Result != nil {
			size := 4
			if s.Quad {
				size = 8
			}

			w.writeMem(*s.Result, size)
		}
	case *ir.Decimal:
		w.packed(s.Left, false)
		w.packed(s.Right, false)
		w.packed(s.To, true)
		w.collect.Raises = true
	case *ir.Shift:
		w.packed(s.From, false)
		w.packed(s.To, true)
		w.collect.Raises = true
	case *ir.Float:
		w.float(s.Left, false)
		w.float(s.Right, false)
		w.float(s.To, true)
		w.collect.Raises = true
	case *ir.FloatMove:
		w.float(s.From, false)
		w.float(s.To, true)
		w.collect.Raises = true
	case *ir.LongToPacked:
		w.value(s.From)
		w.packed(s.To, true)
		w.collect.Raises = true
	case *ir.PackedToLong:
		w.packed(s.From, false)
		w.writeMem(s.To, 4)
		w.collect.Raises = true
	case *ir.LongToFloat:
		w.value(s.From)
		w.float(s.To, true)
		w.collect.Raises = true
	case *ir.FloatToLong:
		w.float(s.From, false)
		w.writeMem(s.To, 4)
		w.collect.Raises = true
	case *ir.Power:
		w.float(s.Base, false)
		w.float(s.Real, false)
		w.value(s.Integer)
		w.float(s.To, true)
		w.collect.Raises = true
	case *ir.MathCall:
		for _, a := range s.Args {
			w.float(a, false)
		}

		if s.Long != nil {
			w.readMem(*s.Long, 4)
		}

		w.float(s.To, true)
		w.collect.Raises = true
	case *ir.When:
		w.cond(s.If)
		w.stmts(s.Then)
		w.stmts(s.Else)
	case *ir.SetLabel:
		w.value(s.Frame)
		w.writeMem(s.To, 8)

		if s.Routine == nil {
			w.collect.Labels = append(w.collect.Labels, s.Block)
		}
	case *ir.SetEntry:
		w.value(s.Link)
		w.writeMem(s.To, 8)

		if w.named == nil {
			w.named = map[string]bool{}
		}

		w.named[s.Routine] = true
	case *ir.SaveSP:
		w.writeMem(s.To, 4)
	case *ir.RestoreSP:
		w.readMem(s.From, 4)
	case *ir.StackAlloc:
		w.value(s.Size)
		w.writeMem(s.To, 4)
	default:
		// A statement this walker doesn't know: it may do anything, as a
		// call of an unknown routine may.
		w.collect.Calls = append(w.collect.Calls, Callee{})
		w.collect.Unknown = true
		w.collect.Raises = true
	}
}

// term collects a terminator's effects.
func (w *walker) term(t ir.Terminator) {
	switch t := t.(type) {
	case *ir.Branch:
		w.cond(t.If)
	case *ir.Return:
		w.value(t.Status)

		if t.Result != nil {
			w.readMem(*t.Result, 8)
		}
	case *ir.Switch:
		w.value(t.Index)
	case *ir.JumpVia:
		w.readMem(t.At, 8)
	}
}

// block collects a block's statements' and terminator's effects.
func (w *walker) block(b *ir.Block) {
	w.stmts(b.Stmts)
	w.term(b.End)
}
