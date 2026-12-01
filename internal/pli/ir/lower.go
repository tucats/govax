package ir

import (
	"fmt"
	"math/big"

	"github.com/tucats/govax/internal/pli/sema"
)

// GOVAX$PLIRTL's routines the lowered code calls (Part A's A.7).
const (
	PutBegin = "PLIG$PUT_BEGIN"
	PutItem  = "PLIG$PUT_ITEM"
	PutEnd   = "PLIG$PUT_END"
	Stop     = "PLIG$STOP"
)

// Normal is SS$_NORMAL, the status a main procedure returns (5.2: "a
// value of 1 is always returned").
const Normal = 1

// Lower turns an analyzed program into routines. It reports nothing: it is
// run only on a program sema found no error in, and anything it can't
// lower is a compiler bug, a panic.
func Lower(p *sema.Program) *Program {
	prog := &Program{}
	st := newStatics(p, prog)

	for _, b := range p.Procedures {
		prog.Routines = append(prog.Routines, lowerBlock(b, st))
	}

	return prog
}

// lowerer lowers one block into a routine.
type lowerer struct {
	r *Routine

	// current is the block statements are added to.
	current *Block

	// free are temporaries a finished statement gave back, for a later
	// statement to use again; taken are those the statement being lowered
	// holds.
	free, taken []*Slot

	// counts number the temporaries by their prefix ($T, $E, $D), and
	// data the constant data by its contents, so each datum is made once.
	counts map[string]int
	data   map[string]*Datum

	// vars are the variables' slots, by symbol; statics the program's
	// STATIC variables.
	vars    map[*sema.Symbol]*Slot
	statics *statics

	// helds are the places of the limit and step of the controlled DO
	// being lowered (sema's Held).
	helds map[sema.HeldPart]Mem

	// exits are each DO group's exit, the block after its END, where a
	// LEAVE of it goes; labels each labeled statement's block, by its
	// label (PART(2) for a label array's element).
	exits  map[*sema.Do]*Block
	labels map[string]*Block

	// stack is the statement being lowered's strings made on the stack,
	// nil where none may be (withStack).
	stack *stackScope
}

// lowerBlock lowers a procedure: its variables' slots, the INITIAL
// assignments that start each activation, its statements, and the return
// at its END.
func lowerBlock(b *sema.Block, st *statics) *Routine {
	l := &lowerer{
		r: &Routine{
			Name:      b.Name,
			Main:      b.Main,
			Underflow: b.Underflow,
			Pos:       b.Pos,
			EndPos:    b.EndPos,
			FrameSize: b.FrameSize,
		},
		counts:  map[string]int{},
		data:    map[string]*Datum{},
		vars:    map[*sema.Symbol]*Slot{},
		exits:   map[*sema.Do]*Block{},
		labels:  map[string]*Block{},
		statics: st,
	}

	for _, sym := range b.Symbols {
		if sym.Class != sema.Variable {
			continue
		}

		if static := st.bySym[sym]; static != nil {
			l.r.Statics = append(l.r.Statics, static)
		}

		if sym.Home() != sema.FrameHome {
			continue
		}

		slot := &Slot{
			Name:   sym.Name,
			Kind:   Variable,
			Offset: sym.Offset,
			Size:   sym.Size(),
			Sym:    sym,
			Note:   variableNote(sym),
		}

		l.r.Slots = append(l.r.Slots, slot)
		l.vars[sym] = slot
	}

	l.current = l.newBlock("")
	l.add(&Line{Pos: b.Pos})

	// 11.1.5: an AUTOMATIC variable's initial value "assigned at block
	// activation", in the order the variables were declared. A STATIC
	// one's is in its program section (statics.go).
	for _, sym := range b.Symbols {
		if sym.Class == sema.Variable && sym.Home() == sema.FrameHome {
			l.initials(sym)
		}
	}

	l.statements(b.Body)

	if l.current.End == nil {
		l.add(&Line{Pos: b.EndPos})
		l.current.End = &Return{Status: &Const{Value: Normal, W: Long}}
	}

	return l.r
}

// newBlock adds a block to the routine's layout, after the others.
func (l *lowerer) newBlock(note string) *Block {
	block := &Block{Name: fmt.Sprintf("B%d", len(l.r.Blocks)+1), Note: note}
	l.r.Blocks = append(l.r.Blocks, block)

	return block
}

// add adds a statement to the current block. After a terminator (code a
// RETURN or STOP has made unreachable) it starts a block of its own, which
// nothing jumps to, so the code is still written and every block ends with
// a terminator.
func (l *lowerer) add(s Stmt) {
	if l.current.End != nil {
		l.current = l.newBlock("unreachable")
	}

	l.current.Stmts = append(l.current.Stmts, s)
}

// end ends the current block with a terminator and goes on in next, which
// must already be in the layout.
func (l *lowerer) end(t Terminator, next *Block) {
	if l.current.End == nil {
		l.current.End = t
	}

	l.current = next
}

// place adds a block to the layout and makes it the current one, the
// block before it falling into it if it has no terminator.
func (l *lowerer) place(b *Block) {
	b.Name = fmt.Sprintf("B%d", len(l.r.Blocks)+1)
	l.r.Blocks = append(l.r.Blocks, b)
	l.end(&Jump{To: b}, b)
}

// pending is a block not yet in the layout: placed later, with place.
func (l *lowerer) pending(note string) *Block {
	return &Block{Note: note}
}

// name numbers a temporary or datum: $T1, $T2, ...
func (l *lowerer) name(prefix string) string {
	l.counts[prefix]++

	return fmt.Sprintf("%s%d", prefix, l.counts[prefix])
}

// temporary takes a frame slot of a kind and size for the statement being
// lowered: one a finished statement gave back if there is one, else a new
// one beneath the others, aligned to a longword. statement gives it back
// at the statement's end.
func (l *lowerer) temporary(kind SlotKind, size int, note string) *Slot {
	slot := l.hold(kind, size, note)
	l.taken = append(l.taken, slot)

	return slot
}

// hold takes a slot as temporary does, but for longer than a statement:
// the caller gives it back with release. A controlled DO's limit and step
// are held until the loop ends.
func (l *lowerer) hold(kind SlotKind, size int, note string) *Slot {
	for i, slot := range l.free {
		if slot.Kind == kind && slot.Size == size {
			l.free = append(l.free[:i], l.free[i+1:]...)

			return slot
		}
	}

	prefix := map[SlotKind]string{Temporary: "$T", Control: "$E", DescriptorSlot: "$D", PackedTemporary: "$P", FloatTemporary: "$F"}[kind]
	l.r.FrameSize += (size + 3) &^ 3

	slot := &Slot{Name: l.name(prefix), Kind: kind, Offset: -l.r.FrameSize, Size: size, Note: note}
	l.r.Slots = append(l.r.Slots, slot)

	return slot
}

// release gives back a slot taken with hold.
func (l *lowerer) release(slot *Slot) {
	l.free = append(l.free, slot)
}

// datum returns the routine's datum with the key's contents, making it
// with make the first time.
func (l *lowerer) datum(key string, make func() *Datum) *Datum {
	if d, ok := l.data[key]; ok {
		return d
	}

	d := make()
	d.Name = l.name("$K")
	l.data[key] = d
	l.r.Data = append(l.r.Data, d)

	return d
}

// text is a character string constant's datum.
func (l *lowerer) text(s string) *Datum {
	return l.datum("text "+s, func() *Datum { return &Datum{Kind: TextDatum, Text: s} })
}

// packed is a FIXED DECIMAL constant's datum, of digits digits.
func (l *lowerer) packed(v *big.Int, digits int) *Datum {
	return l.datum(fmt.Sprintf("packed %d %s", digits, v), func() *Datum {
		return &Datum{Kind: PackedDatum, Value: new(big.Int).Set(v), Digits: digits}
	})
}

// longDatum is a FIXED BINARY constant's datum, a longword.
func (l *lowerer) longDatum(v int64) *Datum {
	return l.datum(fmt.Sprintf("long %d", v), func() *Datum {
		return &Datum{Kind: LongDatum, Value: big.NewInt(v)}
	})
}

// descriptor is a descriptor's datum: complete if d.Points is set, a
// prototype if not.
func (l *lowerer) descriptor(d Descriptor) *Datum {
	points := ""
	if d.Points != nil {
		points = d.Points.Name
	}

	key := fmt.Sprintf("descriptor %d %d %d %d %d %t %d %s", d.Class, d.Dtype, d.Length, d.Digits, d.Scale, d.BinaryScale, d.Pos, points)

	return l.datum(key, func() *Datum { return &Datum{Kind: DescriptorDatum, Descriptor: &d} })
}

// control is a PUT statement's control block.
func (l *lowerer) control(skip int) *Datum {
	return l.datum(fmt.Sprintf("control %d", skip), func() *Datum {
		return &Datum{Kind: ControlDatum, Skip: skip}
	})
}

// initials assigns a variable's INITIAL value, or a structure's members'
// in the order declared (10.2.1).
func (l *lowerer) initials(sym *sema.Symbol) {
	if sym.Initial != nil {
		l.initialList(sym)
	}

	if sym.Member != nil {
		for _, m := range sym.Member.Members {
			l.initials(m)
		}
	}
}

// varMem is a variable's place, its slot or its Static: a structure
// member's is its major structure's, at the member's offset (its first
// element's, for an array).
//
// An unaligned bit string's member may start inside a byte: its place's
// Bit says where.
func (l *lowerer) varMem(sym *sema.Symbol) Mem {
	offset := 0

	var bit Value

	if sym.Member != nil {
		offset = int(sym.Member.Offset / 8)
		if b := sym.Member.Offset % 8; b != 0 {
			bit = &Const{Value: b, W: Long}
		}

		sym = sym.Member.Major
	}

	if static := l.statics.bySym[sym]; static != nil {
		return Mem{Static: static, Offset: offset, Bit: bit}
	}

	slot, ok := l.vars[sym]
	if !ok {
		panic("ir: no slot for " + sym.Name)
	}

	return Mem{Slot: slot, Offset: offset, Bit: bit}
}

// statements lowers a list of statements.
func (l *lowerer) statements(stmts []sema.Stmt) {
	for _, s := range stmts {
		l.statement(s)
	}
}

// statement lowers one statement, with a Line where its code starts. Its
// temporaries are given back at its end; a DO's body is statements of
// their own, so their temporaries go back as each ends.
func (l *lowerer) statement(s sema.Stmt) {
	held := len(l.taken)

	// A labeled statement starts a block a GOTO can go to.
	if label := s.Base().Label; label != "" {
		l.place(l.labelBlock(label))
	}

	l.add(&Line{Pos: s.Base().Pos})

	switch s := s.(type) {
	case *sema.Assign:
		l.withStack(func() { l.assign(s) })
	case *sema.If:
		l.ifStmt(s)
	case *sema.Do:
		l.do(s)
	case *sema.Put:
		l.withStack(func() { l.put(s) })
	case *sema.Return:
		l.current.End = &Return{Status: &Const{Value: Normal, W: Long}}
	case *sema.Stop:
		l.add(&Call{Routine: Stop})
		l.current.End = &NoReturn{}
	case *sema.Leave:
		l.leave(s)
	case *sema.Goto:
		l.gotoStmt(s)
	case *sema.Select:
		l.selectStmt(s)
	case *sema.Null:
	default:
		panic(fmt.Sprintf("ir: statement %T", s))
	}

	l.giveBack(held)
}

// giveBack gives back the temporaries taken since the count of taken ones
// was held, for later code to use again.
func (l *lowerer) giveBack(held int) {
	l.free = append(l.free, l.taken[held:]...)
	l.taken = l.taken[:held]
}

// jumpTo ends the current block with a jump to b, unless it has already
// ended (a RETURN or STOP as a group's last statement).
func (l *lowerer) jumpTo(b *Block) {
	if l.current.End == nil {
		l.current.End = &Jump{To: b}
	}
}

// stackScope is an assignment's or PUT's strings made on the stack (A.8):
// the slot the stack pointer was saved in by the first, nil until then.
type stackScope struct {
	save *Mem
}

// withStack lowers a statement that may make strings on the stack, and
// gives the room back at its end, so that a loop doesn't grow the stack.
// Sema allows such strings only in assignments and PUT statements, whose
// code runs straight through.
func (l *lowerer) withStack(lower func()) {
	outer := l.stack
	l.stack = &stackScope{}

	lower()

	if l.stack.save != nil {
		l.add(&RestoreSP{From: *l.stack.save})
	}

	l.stack = outer
}

// stackSpace makes room for size bytes on the stack, a longword value, and
// returns the place, reached through a slot holding its address. The first
// in a statement saves the stack pointer.
func (l *lowerer) stackSpace(size Value, note string) Mem {
	if l.stack == nil {
		panic("ir: a string made on the stack outside an assignment or PUT")
	}

	if l.stack.save == nil {
		save := Mem{Slot: l.temporary(Temporary, 4, "the stack pointer at the statement's start")}
		l.add(&SaveSP{To: save})
		l.stack.save = &save
	}

	ptr := l.temporary(Temporary, 4, note)
	l.add(&StackAlloc{Size: size, To: Mem{Slot: ptr}})

	return Mem{Slot: ptr, Deferred: true}
}
