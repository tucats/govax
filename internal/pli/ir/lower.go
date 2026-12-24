package ir

import (
	"fmt"
	"math/big"

	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// PLIGRTL's routines the lowered code calls (Part A's A.7).
const (
	Stop = "PLIG$STOP"

	// The stream statements' calls (PHASE-128's A.4): a statement's
	// begin, an item, and its end; OPEN and CLOSE.
	IOBegin   = "PLIG$IO_BEGIN"
	IOPut     = "PLIG$IO_PUT"
	IOGet     = "PLIG$IO_GET"
	IOEnd     = "PLIG$IO_END"
	OpenFile  = "PLIG$OPEN"
	CloseFile = "PLIG$CLOSE"

	// The record statements' calls (PHASE-129's A.14), one each.
	ReadRtn    = "PLIG$READ"
	WriteRtn   = "PLIG$WRITE"
	RewriteRtn = "PLIG$REWRITE"
	DeleteRtn  = "PLIG$DELETE"
)

// Normal is SS$_NORMAL, the status a main procedure returns (5.2: "a
// value of 1 is always returned").
const Normal = 1

// Lower turns an analyzed program into routines. It reports nothing: it is
// run only on a program sema found no error in, and anything it can't
// lower is a compiler bug, a panic.
func Lower(p *sema.Program) *Program {
	return LowerWith(p, Options{})
}

// Options are lowering's choices.
type Options struct {
	// Optimize is /OPTIMIZE: lowering may write the forms only /OPTIMIZE
	// uses (Decision 7 of docs/planning/PHASE-131 - PLI optimizer.md): a
	// whole bit array of one value filled a byte at a time (fillBits), and
	// S = S || x appended where S's characters end (appendInPlace).
	Optimize bool

	// CheckBounds is /CHECK=BOUNDS: each computed subscript and each
	// SUBSTR's start and length is checked when the program runs
	// (lowercheck.go).
	CheckBounds bool

	// Debug is /DEBUG with symbols: the program is to have the debugger's
	// table of its variables (Program.DebugSymbols).
	Debug bool
}

// LowerWith is Lower, with the choices given.
func LowerWith(p *sema.Program, opts Options) *Program {
	prog := &Program{DebugSymbols: opts.Debug}
	ctx := &lowering{prog: prog, opts: opts, statics: newStatics(p, prog), vars: map[*sema.Symbol]*Slot{}, routines: map[*sema.Block]*Routine{}, lowerers: map[*sema.Block]*lowerer{}}

	for _, b := range p.Procedures {
		lowerBlock(ctx, b, nil, b.Name)
	}

	return prog
}

// lowering is what every routine of a compilation shares while it is
// lowered: the program its routines are added to, in order, each before
// those nested in it; its STATIC variables; and every block's variables'
// slots, so that a nested block finds an outer block's (varMem).
type lowering struct {
	opts     Options
	prog     *Program
	statics  *statics
	vars     map[*sema.Symbol]*Slot
	routines map[*sema.Block]*Routine

	// lowerers are the blocks' lowerers, each kept while its block's
	// nested blocks are lowered, so that a non-local GOTO finds the block
	// its label starts in the routine around it (outerLabel).
	lowerers map[*sema.Block]*lowerer

	// stars are the parameters with * bounds' slots (lowerstar.go).
	stars map[*sema.Symbol]*starSlots

	// sized are the slots of structures' members whose sizes are found
	// when their blocks start (lowersized.go).
	sized map[*sema.Symbol]*sizedSlots
}

// nestedName is a nested block's routine's name (PHASE-119's Decision 9):
// outer.inner for a procedure, outer.BEGIN$n for a begin block, n the line
// its BEGIN is on, as VAX-11 PL/I's traceback names one, and outer.ON$n
// for an ON-unit, n the line its unit starts on (govax's name).
func nestedName(outer string, b *sema.Block) string {
	name := outer + "." + b.Name

	if b.Kind == sema.BeginBlock {
		// The block is named for the line it starts on, as the listing
		// numbers it: VAX-11 PL/I's traceback shows it as BEGIN%n.
		line := 0
		if b.Pos.Line != nil {
			line = b.Pos.Line.Listing
		}

		name = fmt.Sprintf("%s.BEGIN$%d", outer, line)
		if b.OnUnit {
			name = fmt.Sprintf("%s.ON$%d", outer, line)
		}
	}

	return shortRoutineName(name, outer, b.Pos)
}

// maxSymbol is the longest symbol MACRO-32 takes (macgen's MaxSymbol).
const maxSymbol = 31

// shortRoutineName is name, a nested routine's MACRO name made of its outer
// routine's and its own, or, if that would pass MACRO's 31 characters, a
// shorter one: as much of outer as fits, then .$R and the line and column
// the routine starts at (OUTER.$R158C5), which no other routine of the
// compilation has. Its PL/I name is the debugger's table's to give, and
// the storage map's.
func shortRoutineName(name, outer string, pos source.Pos) string {
	if len(name) <= maxSymbol {
		return name
	}

	line := 0
	if pos.Line != nil {
		line = pos.Line.Listing
	}

	suffix := fmt.Sprintf(".$R%dC%d", line, pos.Column)

	return outer[:min(len(outer), maxSymbol-len(suffix))] + suffix
}

// frameOf is the frame pointer of the activation of an outer routine whose
// frame a place is in: the static link walked from this routine out (A.6),
// one Load per block between.
func (l *lowerer) frameOf(target *Routine) Value {
	var v Value

	for r := l.r; r != target; r = r.Parent {
		link := Mem{Slot: r.Link, Frame: v}
		v = &Load{From: link, W: Long}
	}

	return v
}

// lowerer lowers one block into a routine.
type lowerer struct {
	r *Routine

	// ioState is the state slot of the GET or PUT being lowered, and
	// ioRoutine its item routine (lowerstream.go).
	ioState   *Slot
	ioRoutine string
	ioField   *Slot

	// ioData is whether the GET or PUT being lowered is DATA's
	// (lowerdata.go), ioEdit whether it is EDIT's.
	ioData, ioEdit bool

	ctx   *lowering
	block *sema.Block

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
	exits map[*sema.Do]*Block

	// continues are each DO group's continuation, the block its body's
	// statements end in, before its END's test and step: where an
	// ITERATE of it goes.
	continues map[*sema.Do]*Block

	// collecting is how deep collect is: code that can't make blocks of
	// its own. reduced are the array built-ins already computed for the
	// test being built (hoistReduces), by their places.
	collecting int
	reduced    map[*sema.ArrayReduce]Mem

	iterated map[*sema.Do]bool
	labels   map[string]*Block

	// stack is the statement being lowered's strings made on the stack,
	// nil where none may be (withStack).
	stack *stackScope

	// resultRegs is a function's value's slot when it is returned in
	// R0:R1, nil otherwise; shared are the places of the Shared
	// expressions computed so far.
	resultRegs *Mem
	shared     map[*sema.Shared]Mem

	// placed are the places of the Placed expressions complex values'
	// stores made (lowercomplex.go).
	placed map[*sema.Placed]Mem

	// entryTargets are the ENTRY statements' places in the body, where
	// their entry points' prologues go.
	entryTargets map[*sema.EntryPoint]*Block
}

// lowerBlock lowers a procedure: its variables' slots, the INITIAL
// assignments that start each activation, its statements, and the return
// at its END.
func lowerBlock(ctx *lowering, b *sema.Block, parent *Routine, name string) *Routine {
	st := ctx.statics
	l := &lowerer{
		r: &Routine{
			Name:      name,
			Main:      b.Main,
			Underflow: b.Underflow,
			Pos:       b.Pos,
			EndPos:    b.EndPos,
			FrameSize: b.FrameSize,
			Parent:    parent,
			Begin:     b.Kind == sema.BeginBlock,
			OnUnit:    b.OnUnit,
			Block:     b,
		},
		ctx:    ctx,
		counts: map[string]int{},
		data:   map[string]*Datum{},
		vars:   map[*sema.Symbol]*Slot{},
		exits:  map[*sema.Do]*Block{},

		continues: map[*sema.Do]*Block{},
		reduced:   map[*sema.ArrayReduce]Mem{},
		iterated:  map[*sema.Do]bool{},
		labels:    map[string]*Block{},

		entryTargets: map[*sema.EntryPoint]*Block{},
		statics:      st,
	}

	for _, sym := range b.Symbols {
		if sym.Class != sema.Variable {
			continue
		}

		if static := st.bySym[sym]; static != nil {
			l.r.Statics = append(l.r.Statics, static)
		}

		if sym.Home() != sema.FrameHome || sym.Parameter {
			continue
		}

		slot := &Slot{
			Name:     sym.Name,
			Kind:     Variable,
			Offset:   sym.Offset,
			Size:     sym.Size(),
			Sym:      sym,
			Note:     variableNote(sym),
			Routine:  l.r,
			Indirect: sym.Type.Star || sym.Array != nil && sym.Array.Dynamic || sym.Member != nil && sym.Member.Sized,
		}

		l.r.Slots = append(l.r.Slots, slot)
		l.vars[sym] = slot
		ctx.vars[sym] = slot
	}

	// The routine goes in before any nested in it, so the MACRO file
	// defines an outer routine's slots' symbols before a nested one uses
	// them.
	ctx.prog.Routines = append(ctx.prog.Routines, l.r)
	ctx.routines[b] = l.r
	ctx.lowerers[b] = l
	l.block = b

	l.current = l.newBlock("")
	l.add(&Line{Pos: b.Pos})

	// A nested block's caller passes its static link, the parent's frame
	// pointer, in R1: saved first, before anything can change R1.
	if parent != nil {
		l.r.Link = l.hold(Control, 4, "the static link, the parent block's FP")
		l.r.Link.Name = "$LINK"
		l.add(&Assign{To: Mem{Slot: l.r.Link}, Value: &Register{N: R1}})
	}

	if b.OnUnit {
		l.r.ArgList = l.hold(Control, 4, "the ON-unit's argument list: the signal and mechanism arrays")
		l.r.ArgList.Name = "$ARGLIST"
		l.add(&Assign{To: Mem{Slot: l.r.ArgList}, Value: &Register{N: AP}})
	}

	l.establish(b)
	l.functionResult(&b.Signature)
	l.parameters(&b.Signature)
	l.runTimeExtents(b)
	l.dynamicArrays(b)
	l.sizedStructures(b)

	// Every entry point's parameters have their slots before the body is
	// lowered, whichever entry the body's code was reached by.
	for _, ep := range b.Entries {
		for _, p := range ep.Params {
			l.paramSlot(p)
		}
	}

	// The block's internal procedures, each a routine of its own, made
	// once whatever calls it (a begin block's is made where it stands).
	for _, nb := range b.Blocks {
		if nb.Kind == sema.ProcedureBlock {
			lowerBlock(ctx, nb, l.r, nestedName(name, nb))
		}
	}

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

		if b.ResultBy != sema.NoResult && !b.Mixed {
			// A function's END reached: no value to return (13.1.6).
			l.errorCall(ErrorNoReturn)
		} else {
			l.current.End = &Return{Status: &Const{Value: l.endStatus(), W: Long}}
		}
	}

	for _, ep := range b.Entries {
		l.entryPrologue(b, ep, parent)
	}

	return l.r
}

// entryPrologue lowers an ENTRY statement's entry point (A.9), after the
// body: what the routine's own start does (the static link saved, the
// function value's place and the entry's own parameters' addresses taken
// from its argument list, the run-time extents and AUTOMATIC INITIAL
// made), then a jump to the ENTRY statement's place in the body.
func (l *lowerer) entryPrologue(b *sema.Block, ep *sema.EntryPoint, parent *Routine) {
	target := l.entryTargets[ep]
	if target == nil {
		return
	}

	held := len(l.taken)
	first := l.newBlock("the entry point " + ep.Name)
	l.current = first
	l.add(&Line{Pos: ep.Pos})

	if parent != nil {
		l.add(&Assign{To: Mem{Slot: l.r.Link}, Value: &Register{N: R1}})
	}

	l.establish(b)
	l.functionResult(&ep.Signature)
	l.parameters(&ep.Signature)
	l.runTimeExtents(b)
	l.dynamicArrays(b)
	l.sizedStructures(b)

	for _, sym := range b.Symbols {
		if sym.Class == sema.Variable && sym.Home() == sema.FrameHome {
			l.initials(sym)
		}
	}

	l.jumpTo(target)
	l.giveBack(held)
	l.r.Entries = append(l.r.Entries, &Entry{Name: entryName(parent, ep), First: first})
}

// entryTarget is the block an ENTRY statement's entry point goes to: the
// statement's place in the body, made the first time.
func (l *lowerer) entryTarget(ep *sema.EntryPoint) *Block {
	if b := l.entryTargets[ep]; b != nil {
		return b
	}

	b := l.pending("the ENTRY statement " + ep.Name)
	l.entryTargets[ep] = b

	return b
}

// returning is the terminator of a RETURN: from a begin block, 1 (A.5);
// from a function whose value is in R0:R1, that value; else SS$_NORMAL.
func (l *lowerer) returning() Terminator {
	switch {
	case l.r.Begin:
		return &Return{Status: &Const{Value: 1, W: Long}}
	case l.resultRegs != nil:
		return &Return{Result: l.resultRegs}
	}

	return &Return{Status: &Const{Value: Normal, W: Long}}
}

// functionResult gives a function's value its place (sema's Result, functions.go):
// for a value in R0:R1, a frame slot of eight bytes, which the routine's
// RETURN loads; for a hidden argument's, a slot holding the address the
// first argument gives (a class VS descriptor's string's, for VARYING), or
// for RETURNS(CHARACTER(*)), the class D descriptor's own.
func (l *lowerer) functionResult(sig *sema.Signature) {
	sym := sig.Result
	if sym == nil {
		return
	}

	// The procedure's entry points share the value's slot: the first
	// prologue lowered makes it.
	slot := l.vars[sym]

	switch {
	case slot != nil:
	case sig.ResultBy == sema.ResultInRegisters:
		slot = l.hold(Control, max(8, sym.Size()), "the function's value, returned in R0:R1")
		slot.Name, slot.Kind, slot.Sym = sym.Name, Variable, sym
		l.resultRegs = &Mem{Slot: slot}
	case sig.ResultBy == sema.ResultByDynamicDescriptor:
		slot = l.hold(Control, 4, "the address of the class D descriptor of the function's value")
		slot.Name, slot.Sym = sym.Name, sym
	default:
		slot = l.hold(Control, 4, "the address of the function's value")
		slot.Name, slot.Kind, slot.Sym, slot.Indirect = sym.Name, Variable, sym, true
		slot.Note = "the address of the function's value, " + sym.Type.String()
	}

	l.vars[sym], l.ctx.vars[sym] = slot, slot

	switch sig.ResultBy {
	case sema.ResultInRegisters:
	case sema.ResultByDynamicDescriptor, sema.ResultByReference:
		l.add(&Assign{To: Mem{Slot: slot}, Value: &Arg{N: 1}})
	case sema.ResultByVaryingDescriptor:
		// A class VS descriptor: its pointer, at 4, is the string's
		// address.
		desc := Mem{Slot: l.hold(Control, 4, "a descriptor's address")}
		l.add(&Assign{To: desc, Value: &Arg{N: 1}})
		l.add(&Assign{To: Mem{Slot: slot}, Value: &Load{From: Mem{Slot: desc.Slot, Deferred: true, Offset: 4}, W: Long}})
	}
}

// endStatus is what the routine returns in R0 at its END: SS$_NORMAL from
// a procedure, 0 from a begin block (its RETURN returning 1, A.5).
func (l *lowerer) endStatus() int64 {
	if l.r.Begin {
		return 0
	}

	return Normal
}

// begin lowers a begin block (14.2): its routine, called with this
// activation's FP as its static link; when it returns 1 (a RETURN in it,
// which returns from the procedure around it, 13.1.6), this routine
// returns too.
func (l *lowerer) begin(s *sema.Begin) {
	r := lowerBlock(l.ctx, s.Block, l.r, nestedName(l.r.Name, s.Block))
	status := Mem{Slot: l.temporary(Temporary, 4, "a begin block's ending")}
	l.add(&Call{Routine: r.Name, Link: &Register{N: FP}, Result: &status})

	returned := l.pending("a RETURN in the begin block")
	after := l.pending("after the begin block")
	l.current.End = &Branch{If: &Cmp{Rel: Eq, Left: &Load{From: status, W: Long}, Right: &Const{Value: 1, W: Long}}, Then: returned, Else: after}
	l.place(returned)
	l.current.End = l.returning()
	l.place(after)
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

	slot := &Slot{Name: l.name(prefix), Kind: kind, Offset: -l.r.FrameSize, Size: size, Note: note, Routine: l.r}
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

	key := fmt.Sprintf("descriptor %d %d %d %d %d %t %d %s %v %d", d.Class, d.Dtype, d.Length, d.Digits, d.Scale, d.BinaryScale, d.Pos, points, d.Bounds, d.ArraySize)

	return l.datum(key, func() *Datum { return &Datum{Kind: DescriptorDatum, Descriptor: &d} })
}

// initials assigns a variable's INITIAL value, or a structure's members'
// in the order declared (10.2.1).
func (l *lowerer) initials(sym *sema.Symbol) {
	if sym.Initial != nil {
		l.initialList(sym)
	}

	// An AUTOMATIC area, made now, has its first longword zero (9.5.1.2).
	if sym.Type.Kind == sema.AreaValue && sym.Type.Length >= 4 && sym.Array == nil && sym.Member == nil {
		l.zeroArea(l.varMem(sym))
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
	if inSized(sym) {
		return l.sizedPlace(sym)
	}

	offset, bit := memberPlace(sym)

	if sym.Member != nil {
		sym = sym.Member.Major
	}

	if static := l.statics.bySym[sym]; static != nil {
		return Mem{Static: static, Offset: offset, Bit: bit}
	}

	slot, ok := l.vars[sym]
	if !ok {
		// An outer block's variable, in its activation's frame (A.6).
		if slot, ok = l.ctx.vars[sym]; !ok {
			panic("ir: no slot for " + sym.Name)
		}
	}

	m := Mem{Slot: slot, Offset: offset, Bit: bit, Deferred: slot.Indirect}
	if slot.Routine != l.r {
		m.Frame = l.frameOf(slot.Routine)
	}

	if sym.Type.Kind == sema.Bit && sym.Type.Star {
		// A BIT(*) parameter's string starts at the bit its slot holds
		// after the address and the length (DSC$L_POS).
		m.Bit = &Load{From: Mem{Slot: slot, Offset: 8, Frame: m.Frame}, W: Long}
	}

	return m
}

// memberPlace is where a structure member is in its major structure: a
// byte offset, and the bit in that byte where an unaligned bit string
// starts (nil if on a byte); 0 and nil for any other variable.
func memberPlace(sym *sema.Symbol) (int, Value) {
	if sym.Member == nil {
		return 0, nil
	}

	var bit Value
	if b := sym.Member.Offset % 8; b != 0 {
		bit = &Const{Value: b, W: Long}
	}

	return int(sym.Member.Offset / 8), bit
}

// symMem is a variable's place as a reference with a locator reaches it:
// a BASED variable's (or its member's) at the pointer the locator gives,
// loaded into a temporary at each reference (9.5.5); any other
// variable's, varMem's.
func (l *lowerer) symMem(sym *sema.Symbol, locator sema.Expr) Mem {
	switch sym.Home() {
	case sema.ControlledHome:
		return l.generation(sym)
	case sema.DefinedHome:
		return l.definedMem(sym)
	}

	if locator == nil || sym.Home() != sema.BasedHome {
		return l.varMem(sym)
	}

	offset, bit := memberPlace(sym)

	// A CHARACTER(N) BASED's place is like a CHARACTER(*) parameter's: a
	// slot holding its address and its length, N computed now.
	if sym.Type.Star && sym.Extent != nil {
		ptr := l.temporary(Temporary, 8, "a based string's address and length")
		l.add(&Assign{To: Mem{Slot: ptr}, Value: l.long(locator)})
		l.add(&Assign{To: Mem{Slot: ptr, Offset: 4}, Value: l.long(sym.Extent)})

		return Mem{Slot: ptr, Deferred: true}
	}

	ptr := l.temporary(Temporary, 4, "a based variable's address")
	l.add(&Assign{To: Mem{Slot: ptr}, Value: l.long(locator)})
	m := Mem{Slot: ptr, Deferred: true, Offset: offset, Bit: bit}

	// After a REFER'd member, a place moves on by the lengths the REFER'd
	// members before it have now, each its object's value (sema's
	// refer.go).
	if len(sym.ReferAfter) > 0 {
		m = after(m, l.referSizes(sym.ReferAfter, locator))
	}

	// A REFER'd member is a string (or area) of its object's length: its
	// place holds its address and that length, as a CHARACTER(*)'s.
	if sym.Refer != nil {
		place := l.temporary(Temporary, 8, "a REFER'd member's address and length")
		l.add(&Assign{To: Mem{Slot: place}, Value: &Addr{Of: m}})
		l.add(&Assign{To: Mem{Slot: place, Offset: 4}, Value: l.referLength(sym, locator)})

		return Mem{Slot: place, Deferred: true}
	}

	return m
}

// referLength is a REFER'd member's length now: its object's value, in
// the storage the locator gives; a REFER'd array's, its elements' bytes,
// from its objects.
func (l *lowerer) referLength(sym *sema.Symbol, locator sema.Expr) Value {
	if sym.IsReferArray() {
		return l.basedSize(sym, locator)
	}

	obj := sym.Refer.Object
	v := &Load{From: l.symMem(obj, locator), W: WidthOf(obj.Type)}

	if v.W == Long {
		return v
	}

	return &Convert{To: Long, From: v}
}

// referSizes is the sum of REFER'd members' lengths now, in bytes.
func (l *lowerer) referSizes(members []*sema.Symbol, locator sema.Expr) Value {
	var sum Value

	for _, m := range members {
		n := l.heldLength(l.referLength(m, locator))
		if sum == nil {
			sum = n
		} else {
			sum = &Op{Kind: Add, Left: sum, Right: n}
		}
	}

	return l.heldLength(sum)
}

// relocate is a locator converted between POINTER and OFFSET (9.5.1.2):
// its value, if not null (0), plus the area's address (to a pointer) or
// minus it (to an offset).
func (l *lowerer) relocate(e *sema.Relocate) Value {
	v := Mem{Slot: l.temporary(Temporary, 4, "a pointer or offset converted")}
	l.add(&Assign{To: v, Value: l.long(e.Of)})

	op := Sub
	if e.T.Kind == sema.PointerValue {
		op = Add
	}

	l.add(&When{
		If:   &Cmp{Rel: Ne, Left: &Load{From: v, W: Long}, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Assign{To: v, Value: &Op{Kind: op, Left: &Load{From: v, W: Long}, Right: &Addr{Of: l.placeOf(e.Area)}}}},
	})

	return &Load{From: v, W: Long}
}

// zeroArea makes an area's first longword zero, as it must be whenever an
// area of at least four bytes is made (9.5.1.2).
func (l *lowerer) zeroArea(at Mem) {
	l.add(&Assign{To: at, Value: &Const{Value: 0, W: Long}})
}

// A CONTROLLED variable's generations (9.6; Phase 126's A.6) are blocks of
// the heap, each with a header before the variable's storage, the newest's
// address in the variable's anchor (statics.go's anchor):
//
//	+0	the previous generation's header, 0 for the first
//	+4	how many generations there are with this one, ALLOCATION's value
//	+8	the variable's length, for a CHARACTER(N) whose N was computed
//		when the generation was allocated
//	+12	reserved
//	+16	the variable
const (
	genPrevious = 0
	genCount    = 4
	genExtent   = 8
	genHeader   = 16
)

// newest loads a controlled variable's anchor into a temporary: its
// newest generation's header, 0 if it has none.
func (l *lowerer) newest(sym *sema.Symbol) Mem {
	t := Mem{Slot: l.temporary(Temporary, 4, "the newest generation of "+sym.Name)}
	l.add(&Assign{To: t, Value: &Load{From: l.varMem(sym), W: Long}})

	return t
}

// generation is a reference to a controlled variable's (or its member's)
// storage, in its newest generation; with none it is the ERROR condition
// (PLIG$ERROR code 5). A CHARACTER(N)'s place holds its address and the
// length its generation was made with, as a CHARACTER(*) parameter's.
func (l *lowerer) generation(sym *sema.Symbol) Mem {
	major := sym
	if sym.Member != nil {
		major = sym.Member.Major
	}

	t := l.checkedNewest(major)
	offset, bit := memberPlace(sym)

	if controlledArray(major) {
		// An array whose bounds are computed: its elements after its
		// generation's descriptor (lowerctlarray.go).
		offset += descBytes(len(major.Array.Bounds))
	}

	if sym.Type.Star {
		place := Mem{Slot: l.temporary(Temporary, 8, "a controlled string's address and length")}
		l.add(&Assign{To: place, Value: &Op{Kind: Add, Left: &Load{From: t, W: Long}, Right: &Const{Value: genHeader, W: Long}}})
		l.add(&Assign{To: Mem{Slot: place.Slot, Offset: 4}, Value: &Load{From: Mem{Slot: t.Slot, Deferred: true, Offset: genExtent}, W: Long}})

		return Mem{Slot: place.Slot, Deferred: true}
	}

	return Mem{Slot: t.Slot, Deferred: true, Offset: genHeader + offset, Bit: bit}
}

// checkedNewest is a controlled variable's newest generation's header,
// loaded into a temporary (newest); with none it is the ERROR condition
// (PLIG$ERROR code 5).
func (l *lowerer) checkedNewest(sym *sema.Symbol) Mem {
	t := l.newest(sym)
	l.add(&When{
		If:   &Cmp{Rel: Eq, Left: &Load{From: t, W: Long}, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Call{Routine: ErrorRoutine, Args: []Value{&Const{Value: ErrorNoGeneration, W: Long}}}},
	})

	return t
}

// allocateGeneration lowers ALLOCATE of a controlled variable: a block of
// the variable's size and the header, linked to the generation before it,
// counted, and made the newest.
func (l *lowerer) allocateGeneration(s *sema.Allocate) {
	sym := s.Sym

	if controlledArray(sym) {
		l.allocateArrayGeneration(sym)

		return
	}

	size := Mem{Slot: l.temporary(Temporary, 4, "the generation's length")}
	l.add(&Assign{To: size, Value: l.long(s.Size)})

	block := l.pushGeneration(sym, size)

	if t := sym.Type; t.Kind == sema.AreaValue && (t.Star || t.Length >= 4) && sym.Array == nil {
		l.zeroArea(Mem{Slot: block.Slot, Deferred: true, Offset: genHeader})
	}
}

// pushGeneration makes a controlled variable's new generation of size
// bytes and the header, linked to the generation before it, counted, and
// made the newest; it returns the temporary holding its header's address.
func (l *lowerer) pushGeneration(sym *sema.Symbol, size Mem) Mem {
	block := Mem{Slot: l.temporary(Temporary, 4, "the new generation")}
	total := &Op{Kind: Add, Left: &Load{From: size, W: Long}, Right: &Const{Value: genHeader, W: Long}}
	l.add(&Call{Routine: AllocateRoutine, Args: []Value{total}, Result: &block})

	prev := l.newest(sym)
	header := func(field int) Mem { return Mem{Slot: block.Slot, Deferred: true, Offset: field} }

	l.add(&Assign{To: header(genPrevious), Value: &Load{From: prev, W: Long}})
	l.add(&Assign{To: header(genCount), Value: &Const{Value: 1, W: Long}})
	l.add(&When{
		If: &Cmp{Rel: Ne, Left: &Load{From: prev, W: Long}, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Assign{To: header(genCount), Value: &Op{Kind: Add,
			Left: &Load{From: Mem{Slot: prev.Slot, Deferred: true, Offset: genCount}, W: Long}, Right: &Const{Value: 1, W: Long}}}},
	})
	l.add(&Assign{To: header(genExtent), Value: &Load{From: size, W: Long}})
	l.add(&Assign{To: l.varMem(sym), Value: &Load{From: block, W: Long}})

	return block
}

// freeGeneration lowers FREE of a controlled variable: its newest
// generation given back, the one before it the newest; with none, the
// ERROR condition.
func (l *lowerer) freeGeneration(sym *sema.Symbol) {
	t := l.newest(sym)
	l.add(&When{
		If:   &Cmp{Rel: Eq, Left: &Load{From: t, W: Long}, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Call{Routine: ErrorRoutine, Args: []Value{&Const{Value: ErrorNoGeneration, W: Long}}}},
	})
	l.add(&Assign{To: l.varMem(sym), Value: &Load{From: Mem{Slot: t.Slot, Deferred: true, Offset: genPrevious}, W: Long}})
	l.add(&Call{Routine: FreeRoutine, Args: []Value{&Load{From: t, W: Long}}})
}

// allocation is ALLOCATION(x): the newest generation's count, 0 with none.
func (l *lowerer) allocation(sym *sema.Symbol) Value {
	t := l.newest(sym)
	l.add(&When{
		If:   &Cmp{Rel: Ne, Left: &Load{From: t, W: Long}, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Assign{To: t, Value: &Load{From: Mem{Slot: t.Slot, Deferred: true, Offset: genCount}, W: Long}}},
	})

	return &Load{From: t, W: Long}
}

// controlledAddr is ADDR of a whole controlled variable: its newest
// generation's storage, or null with none (9.6.2).
func (l *lowerer) controlledAddr(sym *sema.Symbol) Value {
	t := l.newest(sym)
	l.add(&When{
		If:   &Cmp{Rel: Ne, Left: &Load{From: t, W: Long}, Right: &Const{Value: 0, W: Long}},
		Then: []Stmt{&Assign{To: t, Value: &Op{Kind: Add, Left: &Load{From: t, W: Long}, Right: &Const{Value: genHeader, W: Long}}}},
	})

	return &Load{From: t, W: Long}
}

// definedMem is a defined variable's (or its member's) place (9.7): its
// base reference's, lowered now so that the base's subscripts are
// evaluated at each reference, moved on by POSITION (a character's or a
// bit's) and by the member's place in its structure.
func (l *lowerer) definedMem(sym *sema.Symbol) Mem {
	major := sym
	if sym.Member != nil {
		major = sym.Member.Major
	}

	m := l.placeOf(major.Defined)

	if major.Position != nil {
		pos := &Op{Kind: Sub, Left: l.long(major.Position), Right: &Const{Value: 1, W: Long}}

		if bitsOnly(major) {
			m = bitAt(m, pos)
		} else {
			m = after(m, pos)
		}
	}

	offset, bit := memberPlace(sym)
	if offset != 0 {
		m = after(m, &Const{Value: int64(offset), W: Long})
	}

	if bit != nil {
		m = bitAt(m, bit)
	}

	return m
}

// bitsOnly reports whether a structure's every scalar is an unaligned bit
// string, so that a position in it counts bits.
func bitsOnly(sym *sema.Symbol) bool {
	only := true

	var visit func(*sema.Symbol)
	visit = func(s *sema.Symbol) {
		if !s.IsStructure() {
			if s.Type.Kind != sema.Bit {
				only = false
			}

			return
		}

		for _, m := range s.Member.Members {
			visit(m)
		}
	}

	visit(sym)

	return only
}

// The PLIGRTL routines of ALLOCATE and FREE (PLIRTL_STORAGE).
const (
	AllocateRoutine = "PLIG$ALLOCATE"
	FreeRoutine     = "PLIG$FREE"
)

// allocate lowers ALLOCATE (9.5.3): PLIG$ALLOCATE given the size, its
// address stored in the pointer.
func (l *lowerer) allocate(s *sema.Allocate) {
	if s.Sym.Home() == sema.ControlledHome {
		l.allocateGeneration(s)

		return
	}

	at := Mem{Slot: l.temporary(Temporary, 4, "ALLOCATE's storage")}

	// A structure with REFER: its elements computed first, its size the
	// constant part and theirs, each stored in its object once the
	// storage is got (10.2.2.2).
	size := l.long(s.Size)
	values := make([]Value, len(s.Refers))

	// An array whose bounds are computed: its elements' bytes, its bound
	// expressions evaluated now.
	if arr := s.Sym.Array; arr != nil && arr.Dynamic && arr.Owner == s.Sym {
		size = l.basedSize(s.Sym, nil)
	}

	for i, r := range s.Refers {
		values[i] = l.heldLength(l.long(r.Value))

		if !r.Member.IsReferArray() {
			size = &Op{Kind: Add, Left: size, Right: values[i]}
		}
	}

	// A REFER'd array's bytes: its element's size times the product of its
	// extents, each REFER'd upper bound the value just computed for it.
	for _, m := range referArrays(s.Refers) {
		count := Value(&Const{Value: 1, W: Long})

		for k, b := range m.Array.Bounds {
			upper := Value(&Const{Value: b.Upper, W: Long})

			for i, r := range s.Refers {
				if r.Member == m && r.Dim == k {
					upper = values[i]
				}
			}

			extent := l.heldLength(&Op{Kind: Add, Left: &Op{Kind: Sub, Left: upper, Right: &Const{Value: b.Lower, W: Long}},
				Right: &Const{Value: 1, W: Long}})
			at := extent.(*Load).From
			l.add(&When{
				If:   &Cmp{Rel: Lt, Left: extent, Right: &Const{Value: 0, W: Long}},
				Then: []Stmt{&Assign{To: at, Value: &Const{Value: 0, W: Long}}},
			})
			count = &Op{Kind: Mul, Left: count, Right: extent}
		}

		size = &Op{Kind: Add, Left: size, Right: &Op{Kind: Mul, Left: count, Right: &Const{Value: int64(m.Type.Size()), W: Long}}}
	}

	l.add(&Call{Routine: AllocateRoutine, Args: []Value{size}, Result: &at})

	// An OFFSET locator is given the storage's pointer as an offset in its
	// area: less the area's address (9.5.1.2). The storage is never at 0.
	var located Value = &Load{From: at, W: Long}
	if s.SetArea != nil {
		located = &Op{Kind: Sub, Left: located, Right: &Addr{Of: l.placeOf(s.SetArea)}}
	}

	l.add(&Assign{To: l.placeOf(s.Set), Value: located})

	for i, r := range s.Refers {
		obj := (*sema.Symbol)(nil)
		if r.Member.IsReferArray() {
			obj = r.Member.Array.Objects[r.Dim]
		} else {
			obj = r.Member.Refer.Object
		}

		l.add(&Assign{To: l.symMem(obj, s.Set), Value: narrowed(values[i], WidthOf(obj.Type))})
	}

	if t := s.Sym.Type; t.Kind == sema.AreaValue && (t.Star || t.Length >= 4) && s.Sym.Array == nil {
		l.zeroArea(Mem{Slot: at.Slot, Deferred: true})
	}
}

// referArrays are the REFER'd arrays among ALLOCATE's REFER elements, each
// once, in order.
func referArrays(inits []sema.ReferInit) []*sema.Symbol {
	var out []*sema.Symbol

	for _, r := range inits {
		if r.Member.IsReferArray() && (len(out) == 0 || out[len(out)-1] != r.Member) {
			out = append(out, r.Member)
		}
	}

	return out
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
	case *sema.Stream:
		l.withStack(func() { l.stream(s) })
	case *sema.Open:
		l.withStack(func() { l.open(s) })
	case *sema.Close:
		l.withStack(func() { l.closeFile(s) })
	case *sema.Record:
		l.withStack(func() { l.record(s) })
	case *sema.FileBuiltin:
		l.withStack(func() { l.fileBuiltin(s) })
	case *sema.StreamItems:
		l.streamItems(s.Items)
	case *sema.Return:
		l.returnStmt(s)
	case *sema.EntryStmt:
		l.place(l.entryTarget(s.Entry))
	case *sema.Begin:
		l.begin(s)
	case *sema.Call:
		l.withStack(func() { l.callStmt(s) })
	case *sema.ArrayAssign:
		l.arrayAssign(s)
	case *sema.Allocate:
		l.allocate(s)

		for _, more := range s.Also {
			l.allocate(more)
		}
	case *sema.Free:
		for _, item := range append([]*sema.Free{s}, s.Also...) {
			if item.Locator == nil {
				l.freeGeneration(item.Sym)
			} else {
				l.add(&Call{Routine: FreeRoutine, Args: []Value{l.long(item.Locator)}})
			}
		}
	case *sema.Stop:
		l.add(&Call{Routine: Stop})
		l.current.End = &NoReturn{}
	case *sema.On:
		l.on(s)
	case *sema.Revert:
		l.revert(s)
	case *sema.Resignal:
		l.add(&Call{Routine: ResignalRtn})
	case *sema.Signal:
		l.signal(s)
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
// Sema allows such strings only where the code runs straight through to
// that end: an assignment, a stream or record I/O statement, a CALL, a
// RETURN's value, and a test, whose value is computed before its branch
// (branchStacked).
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
		panic("ir: a string made on the stack outside a statement that gives it back")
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

// callStmt lowers CALL (13.1.4): the arguments, then the call of the
// routine callee names, with the static link it needs.
func (l *lowerer) callStmt(s *sema.Call) {
	args := l.arguments(s.Args)
	name, via, link := l.callee(s.Callee)
	l.add(&Call{Routine: name, Via: via, Args: args, Link: link})
}

// parameters gives each of a procedure's parameters its slot, the address
// of its argument, copied there from the argument list at entry (A.7): a
// CHARACTER(*) parameter's argument is a class S descriptor, whose address
// and length the slot holds.
func (l *lowerer) parameters(sig *sema.Signature) {
	for i, sym := range sig.Params {
		slot := l.paramSlot(sym)
		if slot == nil {
			continue
		}

		arg := &Arg{N: i + 1}
		if sig.HiddenResult() {
			arg.N++
		}

		if sym.Array != nil && sym.Array.Star {
			// The table finds the descriptor in the argument list, which
			// is where it is at every point of the routine.
			if d := l.debugSlots(sym); d.Arg == 0 {
				d.Arg = arg.N
			} else if d.Arg != arg.N {
				d.Arg = -1
			}

			l.starEntry(sym, slot, arg)

			continue
		}

		if sym.Member != nil && sym.Member.Sized {
			l.sizedParameter(sym, slot, arg)

			continue
		}

		if !sym.Type.Star && !sym.Type.MaxStar {
			l.add(&Assign{To: Mem{Slot: slot}, Value: arg})

			continue
		}

		// A CHARACTER(*)'s class S descriptor, a CHARACTER(*) VARYING's
		// class VS, or a BIT(*)'s class UBS: the string's address (a
		// VARYING one's length word's), then DSC$W_LENGTH (in bits for
		// UBS) or DSC$W_MAXSTRLEN, and for UBS DSC$L_POS, its first bit.

		desc := Mem{Slot: l.hold(Control, 4, "a descriptor's address")}
		l.add(&Assign{To: desc, Value: arg})
		deferred := desc
		deferred.Deferred = true

		pointer := deferred
		pointer.Offset = 4
		l.add(&Assign{To: Mem{Slot: slot}, Value: &Load{From: pointer, W: Long}})

		if sym.Type.Kind == sema.AreaValue {
			// An AREA(*)'s extent, DSC$W_LENGTH unsigned: up to 65,535.
			l.add(&Assign{To: Mem{Slot: slot, Offset: 4}, Value: &Field{At: deferred, Size: &Const{Value: 16, W: Long}}})

			continue
		}

		l.add(&Assign{To: Mem{Slot: slot, Offset: 4}, Value: &Convert{To: Long, From: &Load{From: deferred, W: Word}}})

		if sym.Type.Kind == sema.Bit {
			pos := deferred
			pos.Offset = 8
			l.add(&Assign{To: Mem{Slot: slot, Offset: 8}, Value: &Load{From: pos, W: Long}})
		}
	}
}

// paramSlot is a parameter's slot, made the first time: it holds its
// argument's address (and a CHARACTER(*) one's length too, or a
// CHARACTER(*) VARYING one's maximum). A parameter
// of several entry points has one slot. nil for a parameter sema found
// wrong.
func (l *lowerer) paramSlot(sym *sema.Symbol) *Slot {
	if sym.Type.Kind == sema.Invalid {
		return nil
	}

	if slot := l.vars[sym]; slot != nil {
		return slot
	}

	size := 4

	switch {
	case sym.Type.Star && sym.Type.Kind == sema.Bit:
		size = 12
	case sym.Type.Star || sym.Type.MaxStar:
		size = 8
	}

	slot := l.hold(Control, size, "the parameter "+sym.Name+"'s address")
	slot.Name, slot.Kind, slot.Sym, slot.Indirect = sym.Name, Variable, sym, true
	slot.Note = "the address of " + variableNote(sym)
	l.vars[sym] = slot
	l.ctx.vars[sym] = slot

	return slot
}

// runTimeExtents lays out a block's AUTOMATIC CHARACTER(n) strings and
// AREA(n) areas whose n is an expression (A.7): n computed (a negative
// one made 0), and that many bytes made on the stack for the block's
// life, their address and length in the variable's slot; an area's first
// longword made zero.
func (l *lowerer) runTimeExtents(b *sema.Block) {
	for _, sym := range b.Symbols {
		if sym.Extent == nil || sym.Home() != sema.FrameHome || sym.Array != nil {
			continue
		}

		slot := l.vars[sym]
		length := Mem{Slot: slot, Offset: 4}
		l.add(&Assign{To: length, Value: l.long(sym.Extent)})
		l.add(&When{
			If:   &Cmp{Rel: Lt, Left: &Load{From: length, W: Long}, Right: &Const{Value: 0, W: Long}},
			Then: []Stmt{&Assign{To: length, Value: &Const{Value: 0, W: Long}}},
		})
		l.add(&StackAlloc{Size: &Load{From: length, W: Long}, To: Mem{Slot: slot}})

		if sym.Type.Kind == sema.AreaValue {
			// An area made now has its first longword zero (9.5.1.2),
			// when it has one.
			l.add(&When{
				If:   &Cmp{Rel: Ge, Left: &Load{From: length, W: Long}, Right: &Const{Value: 4, W: Long}},
				Then: []Stmt{&Assign{To: Mem{Slot: slot, Deferred: true}, Value: &Const{Value: 0, W: Long}}},
			})
		}
	}
}

// areaDesc is an area's argument to an AREA(*) parameter: the address of
// a descriptor of it, made now, DSC$W_LENGTH its extent (a word, sema
// having seen that a constant one fits) and DSC$A_POINTER its address,
// as the User's Manual's ALLOCATE_IN_AREA reads it. Its class and type
// are S and Z, govax's choice (unconfirmed: the manual reads only the
// length and the pointer).
func (l *lowerer) areaDesc(v sema.Expr) Value {
	at := l.placeOf(v)
	t := v.Type()

	var extent Value = &Const{Value: int64(t.Length), W: Long}
	if t.Star {
		extent = &Load{From: Mem{Slot: at.Slot, Offset: at.Offset + 4, Frame: at.Frame}, W: Long}
	}

	d := Descriptor{Class: ClassS, Dtype: DtypeZ}
	slot := l.temporary(DescriptorSlot, d.Size(), "an area's descriptor")
	held := Mem{Slot: l.temporary(Temporary, 4, "an area's extent")}

	l.add(&Move{To: Text{At: Mem{Slot: slot}, Length: d.Size()}, From: Text{At: Mem{Datum: l.descriptor(d)}, Length: d.Size()}})
	l.add(&Assign{To: held, Value: extent})
	l.add(&Move{To: Text{At: Mem{Slot: slot}, Length: 2}, From: Text{At: held, Length: 2}})
	l.add(&Assign{To: Mem{Slot: slot, Offset: 4}, Value: &Addr{Of: at}})

	return &Addr{Of: Mem{Slot: slot}}
}

// arguments are a call's arguments, each an address (13.1.8.2): a variable
// passed by reference, its place's (a CHARACTER(*) parameter's argument a
// class S descriptor of it); any other value converted to its parameter's
// type in a dummy argument, a temporary, whose address is passed.
func (l *lowerer) arguments(args []*sema.Argument) []Value {
	values := make([]Value, len(args))

	for i, arg := range args {
		pt := arg.Param.Type

		switch {
		case arg.ArrayDesc:
			values[i] = l.arrayDescArg(arg.Value)
		case arg.Dope:
			values[i] = l.dopeArg(arg.Value, arg.Param)
		case arg.Omitted:
			// B.2.3: a zero longword, which a VMS routine reads as the
			// argument not given.
			values[i] = &Const{Value: 0, W: Long}
		case arg.ByValue:
			values[i] = l.valueArg(arg)
		case arg.ByDesc:
			values[i] = l.descriptorArg(arg)
		case arg.As != nil && !arg.ByRef:
			values[i] = &Addr{Of: l.dummy(arg.Value, *arg.As)}
		case arg.Param.Pass == sema.PassAny:
			values[i] = &Addr{Of: l.placeOf(arg.Value)}
		case pt.Star && pt.Kind == sema.AreaValue:
			values[i] = l.areaDesc(arg.Value)
		case pt.Star && pt.Kind == sema.Bit && arg.ByRef:
			values[i] = l.bitDesc(l.bitsOf(arg.Value))
		case pt.Star && pt.Kind == sema.Bit:
			values[i] = l.bitDummy(arg.Value)
		case pt.MaxStar && arg.ByRef:
			values[i] = &Addr{Of: l.vsDescriptor(l.placeOf(arg.Value), arg.Value.Type(), "a class VS descriptor")}
		case pt.MaxStar:
			values[i] = l.varyingDummy(arg.Value)
		case pt.Star && arg.ByRef:
			values[i] = &Addr{Of: l.textItem(l.textOf(arg.Value))}
		case pt.Star:
			// A copy of the character value, its own length.
			from := l.textOf(arg.Value)
			to := Text{At: l.room(from.Length, lengthValue(from), "a dummy argument"), Length: from.Length, Len: from.Len}
			l.add(&Move{To: to, From: from})
			values[i] = &Addr{Of: l.textItem(to)}
		case arg.ByRef:
			values[i] = &Addr{Of: l.placeOf(arg.Value)}
		default:
			at := Mem{Slot: l.temporary(Temporary, max(pt.Size(), 1), "a dummy argument")}
			l.storeHeld(at, pt, l.holdValue(arg.Value))
			values[i] = &Addr{Of: at}
		}
	}

	return values
}
