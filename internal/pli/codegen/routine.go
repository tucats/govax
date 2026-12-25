package codegen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/sema"
)

// blank is a fill character's operand: MOVC5 fills a target longer than
// its source with it, and CMPC5 compares the shorter string as though it
// went on in it (12.1, 12.2.2).
const blank = "#^A/ /"

// routineGen is the code generator's state for one routine.
type routineGen struct {
	r      *ir.Routine
	names  *macgen.RoutineNames
	source *sourceLines

	// module is the module's namer, for the STATIC variables' symbols,
	// which aren't all the routine's.
	module *macgen.Names

	// code is the routine's instructions as macgen's list; head the source
	// lines before the PROCEDURE statement's code, written before .ENTRY;
	// frameItem the SUBL2 that makes the frame, whose size is known only
	// once the code is written.
	code      macgen.Code
	head      []string
	frameItem *macgen.Item

	// debug is the program's slots for /DEBUG's table (ir.DebugSlots),
	// while writeTable runs.
	debug map[*sema.Symbol]*ir.DebugSlots

	// tableRoutine, when set, is the block the table's lines name in
	// place of the routine's (writeFileTable's).
	tableRoutine string

	// opts are the code generator's choices (Options).
	opts Options

	// frame is the frame's size so far: lowering's, then the spill slots'.
	frame int

	// inUse are the registers holding values now; used those the routine
	// changes, for the entry mask.
	inUse [numRegisters]bool
	used  [numRegisters]bool

	// now is the statement whose code is being written, nil for a
	// block's end: for the message if the code can't be written.
	now ir.Stmt

	// scope is the Inline of the block whose code was written last: what
	// the marks in the MACRO file say is open (enter).
	scope *ir.Inline

	// high is the most registers in use at once since it was last set,
	// kept for the check of fit.go's counts (VerifyRegisters) and for
	// Survey.
	high int

	// What scratch.go keeps for the statement being written: held, how
	// many scratch registers hold register cells in it; fixed, the
	// registers its instructions change by themselves (clobber); mark,
	// where its code begins in the list. survey, when it isn't nil, is
	// where Survey's notes go: the code is being written only for them.
	held   int
	fixed  uint8
	mark   int
	survey map[any]Scratch

	// spills are the spill slots made ($Xn); spillFree those no statement
	// is using, spillTaken those the current statement is.
	spills, spillFree, spillTaken []*ir.Slot

	// wide is the slot a Wide operation's quadword and remainder are made
	// in ($Q), made at the first; nil until then. One serves the whole
	// routine: it is in use only from an EMUL to the EDIV after it.
	wide *ir.Slot

	// labels are the blocks' labels, for the blocks something goes to;
	// next is the block after the one being written, or nil; labelCount
	// numbers the routine's labels, the blocks' and the branches'.
	labels     map[*ir.Block]string
	next       *ir.Block
	labelCount int
}

// newRoutineGen makes the generator of r's code.
func newRoutineGen(r *ir.Routine, names *macgen.Names, source *sourceLines) *routineGen {
	return &routineGen{
		r:      r,
		names:  names.Routine(r.Name),
		module: names,
		source: source,
		frame:  r.FrameSize,
		labels: map[*ir.Block]string{},
		code:   macgen.Code{Displacements: map[string]int{}},
	}
}

// emit adds an instruction to the code: its opcode, a comment ("" for
// none), and its operands.
func (g *routineGen) emit(opcode, comment string, operands ...string) {
	g.code.AddInstruction(opcode, comment, operands)
}

// newLabel is a new label of the routine's: SQUARES.$1, SQUARES.$2, ...
func (g *routineGen) newLabel() string {
	g.labelCount++

	return g.names.Symbol("$" + strconv.Itoa(g.labelCount))
}

// slotSymbol is a slot's symbol. A PL/I name may start with a dollar sign
// (7.2.3.1), so a variable named $T1 must not become the temporary $T1's
// symbol: a variable's name starting with one gets another before it,
// and no name of the compiler's starts with two.
func (g *routineGen) slotSymbol(s *ir.Slot) string {
	// A slot of another routine (an outer block's variable, reached
	// through the static link) has that routine's symbol.
	names := g.names
	if s.Routine != nil && s.Routine != g.r {
		names = g.module.Routine(s.Routine.Name)
	}

	if s.Kind == ir.Variable && strings.HasPrefix(s.Name, "$") {
		return names.Symbol("$" + s.Name)
	}

	return names.Symbol(s.Name)
}

// generate writes the routine's code into g.code: the frame, then each
// block in layout order.
func (g *routineGen) generate() {
	// Only a block something goes to needs a label: not one control
	// reaches by going on to the next block (terminator).
	for i, b := range g.r.Blocks {
		var next *ir.Block
		if i+1 < len(g.r.Blocks) {
			next = g.r.Blocks[i+1]
		}

		switch end := b.End.(type) {
		case *ir.Jump:
			if end.To != next {
				g.target(end.To)
			}
		case *ir.Branch:
			switch next {
			case end.Then:
				g.target(end.Else)
			case end.Else:
				g.target(end.Then)
			default:
				g.target(end.Then)
				g.target(end.Else)
			}
		case *ir.Switch:
			for _, t := range end.Targets {
				g.target(t)
			}

			g.target(end.Default)
		}

		// A statement a LABEL value names needs its address, and so does
		// one a nested routine's code goes to.
		for _, st := range b.Stmts {
			if set, ok := st.(*ir.SetLabel); ok && set.Routine == nil {
				g.target(set.Block)
			}
		}

		if b.Exported {
			g.target(b)
		}
	}

	g.frameItem = &macgen.Item{Kind: macgen.Instruction, Opcode: "SUBL2", Comment: "the frame"}
	g.code.Items = append(g.code.Items, g.frameItem)

	// An ENTRY statement's entry point starts as the routine does: its
	// .ENTRY, whose mask is the routine's, and the frame (PHASE-125's
	// A.9). Both are known only once all the code is written.
	entries := map[*ir.Block]string{}
	for _, e := range g.r.Entries {
		entries[e.First] = e.Name
	}

	var entryItems, frameItems []*macgen.Item

	for i, b := range g.r.Blocks {
		g.next = nil
		if i+1 < len(g.r.Blocks) {
			g.next = g.r.Blocks[i+1]
		}

		if name, ok := entries[b]; ok {
			entry := &macgen.Item{Kind: macgen.Instruction, Opcode: ".ENTRY", Operands: []string{name}}
			frame := &macgen.Item{Kind: macgen.Instruction, Opcode: "SUBL2", Comment: "the frame"}
			entryItems, frameItems = append(entryItems, entry), append(frameItems, frame)
			g.code.Items = append(g.code.Items, entry)

			if g.r.Underflow {
				g.emit("BISPSW", "FU: floating underflow traps", "#^X40")
			}

			g.code.Items = append(g.code.Items, frame)
		}

		g.block(b, i == 0)
	}

	// The routine's end ends whatever code expanded in line was still
	// going on (inline.go).
	g.enter(nil)

	for _, e := range entryItems {
		e.Operands = append(e.Operands, g.mask())
	}

	// The frame is known now that the spill slots are: with none, its
	// SUBL2s go.
	frameItems = append(frameItems, g.frameItem)

	if g.frame == 0 {
		g.code.Items = slices.DeleteFunc(g.code.Items, func(it *macgen.Item) bool { return slices.Contains(frameItems, it) })
	} else {
		for _, f := range frameItems {
			f.Operands = []string{immediate(int64(g.frame)), "SP"}
		}
	}

	for _, s := range g.slots() {
		g.code.Displacements[g.slotSymbol(s)] = s.Offset
	}

	g.describeVariables()
}

// describeVariables tells the instruction passes (macgen.Code.Variables)
// what an operand naming a whole slot of the frame is: a place in the
// frame, which overlaps another slot only where their bytes do; or, for a
// slot that holds a parameter's address (@SYM(FP)), a place that may
// overlap anything, since a PL/I parameter is its argument's own storage
// (Decision 4 of docs/planning/PHASE-131 - PLI optimizer.md). Nothing in
// PL/I is volatile: an AST can reach only storage whose address was taken,
// which no pass keeps out of memory (the author's answer 3).
func (g *routineGen) describeVariables() {
	g.code.Variables = map[string]*macgen.Variable{}

	for _, s := range g.slots() {
		if s.Routine != nil && s.Routine != g.r {
			continue
		}

		if s.Indirect {
			g.code.Variables["@"+g.slotSymbol(s)+"(FP)"] = &macgen.Variable{Overlap: macgen.Unknown}

			continue
		}

		g.code.Variables[g.slotSymbol(s)+"(FP)"] = &macgen.Variable{Overlap: macgen.InStorage, Region: "frame", Offset: s.Offset, Size: s.Size}
	}
}

// target gives a block a label, if it hasn't one. An exported block's
// label is reached from outside the routine's code, by a nested routine,
// so no instruction pass may take it out (macgen.Code.Outside).
func (g *routineGen) target(b *ir.Block) {
	if g.labels[b] == "" {
		g.labels[b] = g.newLabel()
		if b.Exported {
			g.labels[b] = exportedLabel(g.names, b)

			if g.code.Outside == nil {
				g.code.Outside = map[string]bool{}
			}

			g.code.Outside[g.labels[b]] = true
		}
	}
}

// exportedLabel is the symbol of a block a nested routine names (a
// non-local GOTO's target, a LABEL value of an outer block's label):
// ROUTINE.$Gn, n the block's number, which the nested routine's code can
// write knowing only the routine and the block.
func exportedLabel(names *macgen.RoutineNames, b *ir.Block) string {
	return names.Symbol("$G" + strings.TrimPrefix(b.Name, "B"))
}

// codeAddr is a CodeAddr's operand: the exported label of another
// routine's block.
func (g *routineGen) codeAddr(v *ir.CodeAddr) string {
	return exportedLabel(g.module.Routine(v.Routine.Name), v.Block)
}

// slots are the frame's slots: lowering's, then the spill slots.
func (g *routineGen) slots() []*ir.Slot {
	slots := append(append([]*ir.Slot(nil), g.r.Slots...), g.spills...)
	if g.wide != nil {
		slots = append(slots, g.wide)
	}

	return slots
}

// block writes one basic block: its label if it has one, its statements,
// and its terminator.
func (g *routineGen) block(b *ir.Block, first bool) {
	if label := g.labels[b]; label != "" {
		g.code.AddLabel(label, b.Note, false)
	}

	g.enter(b.Inline)

	stmts := b.Stmts

	// A BY loop's step and test, as one ACBL (optforms.go).
	loop := (*acblLoop)(nil)
	if g.opts.Optimize {
		loop = g.addCompareBranch(b)
	}

	acbl := loop != nil && loop.body != g.next && g.labels[loop.body] != ""

	if acbl {
		stmts = stmts[:len(stmts)-1]
	}

	for i, s := range stmts {
		line, isLine := s.(*ir.Line)

		// Survey's code is thrown away: no source lines in it.
		if isLine && g.survey != nil {
			continue
		}

		// A line of code expanded in line is only named, by its number.
		if isLine && line.Inlined {
			g.code.AddText(g.source.mark(g.r, line.Pos))

			continue
		}

		// The source lines up to the PROCEDURE statement come before the
		// entry point, as the head.
		if isLine && first && i == 0 {
			g.head = g.source.statement(g.r, line.Pos)

			continue
		}

		// Each statement's code begins with the scratch registers that
		// hold register cells marked in use, and ends with scratch.go's
		// notes and checks.
		g.begin(s)
		g.now = s
		g.statement(s)
		g.finish(s)
	}

	g.now = nil

	if acbl {
		// The BY loop's step, its block's last statement, and the test
		// that ends the block are one piece of code.
		step := b.Stmts[len(b.Stmts)-1]

		g.begin(step, b.End)
		g.writeACBL(b)
		g.finish(step, b.End)

		return
	}

	g.begin(b.End)
	g.terminator(b.End)
	g.finish(b.End)
}

// statement writes one statement of a block. The registers and spill
// slots it uses are free again at its end.
func (g *routineGen) statement(s ir.Stmt) {
	defer g.release()

	switch s := s.(type) {
	case *ir.Line:
		g.code.AddText(g.source.statement(g.r, s.Pos))

	case *ir.Assign:
		g.assign(s)

	case *ir.Move:
		g.move(s)

	case *ir.Fill:
		g.fill(s)

	case *ir.Insert:
		g.insert(s)

	case *ir.Call:
		g.call(s)

	case *ir.SaveSP:
		g.emit("MOVL", "the stack pointer, saved", "SP", g.mem(s.To))

	case *ir.SetHandler:
		g.emit("MOVAB", "the frame's condition handler", "G^"+s.Routine, "(FP)")

	case *ir.SetLabel:
		if s.Routine != nil {
			at := g.address(g.fitMem(s.To, g.room()))
			g.emit("MOVAB", "a LABEL value: an outer block's statement", exportedLabel(g.module.Routine(s.Routine.Name), s.Block), "("+at.text+")")
			g.compute(g.fit(s.Frame), "4("+at.text+")")
			g.free(at)

			break
		}

		at := g.address(g.fitMem(s.To, g.room()))
		g.emit("MOVAB", "a LABEL value: the statement", g.labels[s.Block], "("+at.text+")")
		g.emit("MOVL", "and this activation's frame", "FP", "4("+at.text+")")
		g.free(at)

	case *ir.SetEntry:
		at := g.address(g.fitMem(s.To, g.room()))
		g.emit("MOVAB", "an ENTRY value: the routine", "G^"+s.Routine, "("+at.text+")")

		if s.Link == nil {
			g.emit("CLRL", "and no static link", "4("+at.text+")")
		} else {
			g.compute(g.fit(s.Link), "4("+at.text+")")
		}

		g.free(at)

	case *ir.RestoreSP:
		g.emit("MOVL", "the statement's stack room given back", g.mem(s.From), "SP")

	case *ir.StackAlloc:
		g.stackAlloc(s)

	case *ir.Power:
		g.power(s)

	case *ir.MathCall:
		g.mathCall(s)

	case *ir.When:
		g.when(s)

	case *ir.Decimal:
		g.decimal(s)

	case *ir.Shift:
		g.shift(s)

	case *ir.Float:
		g.float(s)

	case *ir.FloatMove:
		g.floatMove(s)

	case *ir.LongToPacked:
		g.longToPacked(s)

	case *ir.PackedToLong:
		g.packedToLong(s)

	case *ir.LongToFloat:
		g.longToFloat(s)

	case *ir.FloatToLong:
		g.floatToLong(s)

	default:
		panic(fmt.Sprintf("codegen: a statement of type %T", s))
	}
}

// when writes a When: its test, going past Then's code when the condition
// doesn't hold, to Else's if there is any.
//
//	(the test, to 1 if it fails)
//	(Then)
//	BRW 2             only with an Else
//	1:  (Else)
//	2:
func (g *routineGen) when(s *ir.When) {
	otherwise := g.newLabel()
	g.jumpIf(s.If, false, otherwise)

	for _, x := range s.Then {
		g.statement(x)
	}

	if len(s.Else) == 0 {
		g.code.AddLabel(otherwise, "", false)

		return
	}

	past := g.newLabel()
	g.emit("BRW", "", past)
	g.code.AddLabel(otherwise, "", false)

	for _, x := range s.Else {
		g.statement(x)
	}

	g.code.AddLabel(past, "", false)
}

// release gives back the spill slots a statement or a terminator used.
func (g *routineGen) release() {
	g.spillFree = append(g.spillFree, g.spillTaken...)
	g.spillTaken = nil
}

// assign writes an Assign: the value computed straight into its place.
// An element's index is computed first and held in a register (or two,
// placeOptimized), so the value has that many fewer to use.
func (g *routineGen) assign(s *ir.Assign) {
	if direct(s.To) {
		g.compute(g.fit(s.Value), g.mem(s.To))

		return
	}

	to := g.at(s.To, int(s.Value.Width()), 1)
	g.compute(g.fit(s.Value), to.text)
	g.free(to)
}

// maxMove is the most bytes one MOVC3 moves: its length is a word.
const maxMove = 65535

// move writes a Move. A string of 16 bytes or fewer copied whole goes by
// MOVQ, MOVL, MOVW, and MOVB, which change no register: a descriptor's
// prototype copied into the frame, a short constant, an element reached
// through its address. A longer one is a MOVC3, in pieces of 65,535 bytes
// for a whole array's copy, and one of another length a MOVC5, which fills
// with blanks or cuts (12.1); both change R0 to R5. A length found when the
// program runs (Text.Len) is the instruction's length operand, read from
// its place.
func (g *routineGen) move(m *ir.Move) {
	if g.opts.Optimize && g.oneByteMove(m) {
		return
	}

	same := ir.SameLength(m.To, m.From)

	// Under /OPTIMIZE a longer string goes in pieces too, if the optimizer
	// found that the two can't overlap (ir.Move.Apart) or the language
	// says they don't (ir.Move.Whole): MOVC3 would make the routine save
	// R2 to R5.
	pieces := m.To.Length <= 16 || (g.opts.Optimize && (m.Apart || m.Whole) && m.To.Length <= ir.MaxPieceMove)

	if same && m.To.Len == nil && pieces {
		g.shortMove(m)

		return
	}

	if same && m.To.Len == nil && m.To.Length > maxMove {
		g.longMove(m)

		return
	}

	// Up to four operands that may each hold registers: the two strings
	// and, where a length is read from memory, the lengths (at narrows an
	// operand that would leave the later ones short).
	lengths := 1
	if !same {
		lengths = 2
	}

	from := g.at(m.From.At, 1, 1+lengths)
	to := g.at(m.To.At, 1, lengths)
	toLen := g.length(m.To, lengths-1)
	g.clobber(0, 1, 2, 3, 4, 5)

	if same {
		g.free(from, to, toLen)
		g.emit("MOVC3", "", toLen.text, from.text, to.text)

		return
	}

	fromLen := g.length(m.From, 0)
	g.free(from, to, toLen, fromLen)
	g.emit("MOVC5", "", fromLen.text, from.text, blank, toLen.text, to.text)
}

// length is a string's length as a character instruction's word operand:
// an immediate, or the word or longword it is read from (a longword's low
// word is its value, a length being at most 32767). A length word reached
// through an address at an offset (a VARYING member of a based
// structure's) has that address in a register, which the caller frees
// with the instruction's other operands; more is how many operands that
// may hold registers come after it (at).
func (g *routineGen) length(t ir.Text, more int) operand {
	if t.Len == nil {
		return operand{text: immediate(int64(t.Length)), reg: -1}
	}

	from := t.Len.(*ir.Load).From
	if direct(from) {
		return operand{text: g.mem(from), reg: -1}
	}

	return g.at(from, 2, more)
}

// shortMove copies a short string by MOVQ, MOVL, MOVW, and MOVB: 16 bytes
// or fewer, or under /OPTIMIZE up to ir.MaxPieceMove where the two strings
// are apart (move). An element, whose place has an index, is reached
// through its address in a register, so each part is an offset from it.
//
// Under /OPTIMIZE a piece of a character constant shorter than a quadword
// is written into the instruction (MOVL #^X20202020, four blanks), which
// reads nothing from memory.
func (g *routineGen) shortMove(m *ir.Move) {
	var held []operand

	defer func() { g.free(held...) }()

	from, to := g.pieces(m.From.At, &held), g.pieces(m.To.At, &held)

	for k, n := 0, m.To.Length; n > 0; {
		size := 8
		for size > n {
			size /= 2
		}

		opcode := map[int]string{8: "MOVQ", 4: "MOVL", 2: "MOVW", 1: "MOVB"}[size]

		if value, ok := g.constantPiece(m.From.At, k, size); ok {
			g.emit(opcode, "", value, to(k))
		} else {
			g.emit(opcode, "", from(k), to(k))
		}

		k += size
		n -= size
	}
}

// pieces is how shortMove and fill name the parts of a place: a function
// that gives the operand for the bytes k past its start. The registers it
// holds while the parts are used are added to held, for the caller to
// free.
func (g *routineGen) pieces(p ir.Mem, held *[]operand) func(int) string {
	// A variable or a constant: its symbol and an offset.
	if p.Index == nil && p.Frame == nil && !p.Deferred {
		return func(k int) string {
			p := p
			p.Offset += k

			return g.mem(p)
		}
	}

	through := func(reg string, offset int) func(int) string {
		return func(k int) string {
			if offset+k == 0 {
				return "(" + reg + ")"
			}

			return strconv.Itoa(offset+k) + "(" + reg + ")"
		}
	}

	// Under /OPTIMIZE, a place reached through an address in a slot (a
	// parameter, P->X): the address, in the register cell that holds it
	// or loaded into a register, and offsets from it.
	if g.opts.Optimize && p.Index == nil && p.Frame == nil && p.Slot != nil {
		if p.Slot.InRegister {
			return through(register(p.Slot.Register), p.Offset)
		}

		r := g.alloc()
		g.emit("MOVL", "", g.mem(ir.Mem{Slot: p.Slot}), register(r))
		*held = append(*held, operand{text: register(r), reg: r})

		return through(register(r), p.Offset)
	}

	// Any other place (an element, a place in another frame): its address
	// made in a register.
	a := g.address(g.fitMem(p, g.room()))
	*held = append(*held, a)

	return through(a.text, 0)
}

// constantPiece is the size bytes k past the start of a character
// constant as an immediate operand, under /OPTIMIZE, for a piece shorter
// than a quadword (MACRO-32 takes no quadword immediate longer than a
// longword's value). The VAX stores a number's lowest byte first, so the
// first character is the value's lowest byte.
func (g *routineGen) constantPiece(at ir.Mem, k, size int) (string, bool) {
	d := at.Datum
	if !g.opts.Optimize || d == nil || d.Kind != ir.TextDatum || at.Index != nil || size > 4 ||
		at.Offset+k < 0 || at.Offset+k+size > len(d.Text) {
		return "", false
	}

	value := int64(0)
	for i := size - 1; i >= 0; i-- {
		value = value<<8 | int64(d.Text[at.Offset+k+i])
	}

	// Signed, of the piece's width, as MACRO takes an immediate.
	switch size {
	case 1:
		value = int64(int8(value))
	case 2:
		value = int64(int16(value))
	default:
		value = int64(int32(value))
	}

	return immediate(value), true
}

// fill writes a Fill. Under /OPTIMIZE a short one is stores of the byte
// repeated (CLRQ and CLRL for zeros), which change no register; any other
// is MOVC5 with nothing to copy, so that all of it is fill. MOVC5's
// source address is never read, but must be an address; the fill's own
// will do.
func (g *routineGen) fill(s *ir.Fill) {
	if !g.opts.Optimize || s.Length > ir.MaxPieceMove {
		to := g.mem(s.To)
		g.clobber(0, 1, 2, 3, 4, 5)
		g.emit("MOVC5", "", "#0", to, immediate(int64(int8(s.Byte))), immediate(int64(s.Length)), to)

		return
	}

	var held []operand

	defer func() { g.free(held...) }()

	to := g.pieces(s.To, &held)

	// The byte repeated through a longword: ^XFFFFFFFF for a bit array
	// set to ones.
	pattern := int64(int32(uint32(s.Byte) * 0x01010101))

	for k, n := 0, s.Length; n > 0; {
		size := 8
		for size > n {
			size /= 2
		}

		switch {
		case s.Byte == 0:
			g.emit(map[int]string{8: "CLRQ", 4: "CLRL", 2: "CLRW", 1: "CLRB"}[size], "", to(k))
		case size == 8:
			// No quadword immediate: two longwords.
			g.emit("MOVL", "", immediate(pattern), to(k))
			g.emit("MOVL", "", immediate(pattern), to(k+4))
		case size == 4:
			g.emit("MOVL", "", immediate(pattern), to(k))
		case size == 2:
			g.emit("MOVW", "", immediate(int64(int16(pattern))), to(k))
		default:
			g.emit("MOVB", "", immediate(int64(int8(pattern))), to(k))
		}

		k += size
		n -= size
	}
}

// longMove copies a whole array of more than 65,535 bytes in pieces, each a
// MOVC3. A whole array's place has no index.
func (g *routineGen) longMove(m *ir.Move) {
	g.clobber(0, 1, 2, 3, 4, 5)

	from, to := m.From.At, m.To.At

	for n := m.To.Length; n > 0; n -= maxMove {
		piece := min(n, maxMove)
		g.emit("MOVC3", "", immediate(int64(piece)), g.mem(from), g.mem(to))

		from.Offset += piece
		to.Offset += piece
	}
}

// call writes a Call: its arguments pushed last first, an address by
// PUSHAB, a longword by PUSHL; then CALLS. The routine is in another
// image (PLIGRTL), reached by a general addressing mode, G^.
func (g *routineGen) call(c *ir.Call) {
	for i := len(c.Args) - 1; i >= 0; i-- {
		switch a := c.Args[i].(type) {
		case *ir.Addr:
			of, letter := g.addressOf(g.fitMem(a.Of, g.room()))
			g.free(of)
			g.emit("PUSHA"+letter, "", of.text)
		case *ir.GlobalAddr:
			g.emit("PUSHAB", "", "G^"+a.Name)
		case *ir.CodeAddr:
			g.emit("PUSHAB", "", g.codeAddr(a))
		default:
			o := g.operand(g.fit(a))
			g.free(o)
			g.emit("PUSHL", "", o.text)
		}
	}

	g.clobber(0, 1)

	routine := "G^" + c.Routine

	if c.Via != nil {
		// Through an ENTRY value: its routine's address in a register
		// other than R1, which the link goes in after.
		was := g.inUse[1]
		g.inUse[1] = true
		at := g.compute(g.fit(&ir.Load{From: *c.Via, W: ir.Long}), "")
		g.inUse[1] = was
		routine = "(" + at.text + ")"

		defer g.free(at)
	}

	if c.Link != nil {
		g.compute(g.fit(c.Link), "R1")
	}

	g.emit("CALLS", "", immediate(int64(len(c.Args))), routine)

	switch {
	case c.Result != nil && c.Quad:
		g.emit("MOVQ", "the function's value", "R0", g.mem(*c.Result))
	case c.Result != nil:
		g.emit("MOVL", "", "R0", g.mem(*c.Result))
	}
}

// insert writes an Insert: INSV value,pos,size,base. The field's position
// and size are made operands that take no register first (leaf), then the
// value is computed, then the place's index, if it has one, is held while
// the INSV runs.
func (g *routineGen) insert(s *ir.Insert) {
	if g.opts.Optimize && g.constantBit(s) {
		return
	}

	pos, size := g.bitPosition(s.To.Bit, g.room()), g.leaf(s.Size, g.room())
	value := g.operand(g.fit(s.Value))

	// The position and the size, made last, may each take a register (a
	// variable of an enclosing block's): the place leaves them one each.
	base := g.at(byteMem(s.To), 1, 1)
	p, n := g.operand(pos), g.operand(size)
	g.free(value, base, p, n)
	g.emit("INSV", "", value.text, p.text, n.text, base.text)
}

// terminator writes how control leaves a block. Nothing is written to go
// to the next block in the layout.
func (g *routineGen) terminator(t ir.Terminator) {
	defer g.release()

	switch t := t.(type) {
	case *ir.Jump:
		if t.To != g.next {
			g.emit("BRW", "", g.labels[t.To])
		}

	case *ir.Branch:
		switch {
		case t.Then == g.next:
			g.jumpIf(t.If, false, g.labels[t.Else])
		case t.Else == g.next:
			g.jumpIf(t.If, true, g.labels[t.Then])
		default:
			g.jumpIf(t.If, false, g.labels[t.Else])
			g.emit("BRW", "", g.labels[t.Then])
		}

	case *ir.Return:
		if g.r.Main {
			// The main procedure's RETURN or END: FINISH first (Table
			// 15-1), while its frame and ON-units are there.
			g.emit("CALLS", "FINISH, at the main procedure's end", "#0", "G^"+ir.FinishRtn)
			g.clobber(0, 1)
		}

		if t.Result != nil {
			g.emit("MOVQ", "the function's value, in R0:R1", g.mem(*t.Result), "R0")
			g.uses(0, 1)
		} else {
			g.compute(g.fit(t.Status), "R0")
			g.uses(0)
		}

		g.emit("RET", "")

	case *ir.NoReturn:
		// After PLIG$STOP, which never returns.

	case *ir.Switch:
		g.switchTable(t)

	case *ir.JumpVia:
		g.jumpVia(t)

	default:
		panic(fmt.Sprintf("codegen: a terminator of type %T", t))
	}
}

// The branches after a comparison, by the relation that holds: signed
// after CMPL, unsigned after CMPC, which compares characters as unsigned
// bytes (ASCII's order, 12.2.2).
var (
	signedBranch   = [...]string{ir.Eq: "BEQL", ir.Ne: "BNEQ", ir.Lt: "BLSS", ir.Le: "BLEQ", ir.Gt: "BGTR", ir.Ge: "BGEQ"}
	unsignedBranch = [...]string{ir.Eq: "BEQL", ir.Ne: "BNEQ", ir.Lt: "BLSSU", ir.Le: "BLEQU", ir.Gt: "BGTRU", ir.Ge: "BGEQU"}
)

// inverse is the relation that holds when rel doesn't.
func inverse(rel ir.Relation) ir.Relation {
	return [...]ir.Relation{ir.Eq: ir.Ne, ir.Ne: ir.Eq, ir.Lt: ir.Ge, ir.Le: ir.Gt, ir.Gt: ir.Le, ir.Ge: ir.Lt}[rel]
}

// jumpIf writes code that goes to target if the condition's value is
// sense, and on to the code after it if not. & and | are tested only as
// far as they must be (12.3): for A & B to be true, A is tested and a false
// one goes past the test of B.
func (g *routineGen) jumpIf(c ir.Cond, sense bool, target string) {
	switch c := c.(type) {
	case *ir.Cmp:
		if g.opts.Optimize && (g.bitTest(c, sense, target) || g.constantTest(c, sense, target)) {
			return
		}

		g.compare(c)
		g.branchOn(signedBranch, c.Rel, sense, target)

	case *ir.TextCmp:
		if !g.opts.Optimize || !g.oneCharacter(c) {
			g.compareText(c)
		}

		g.branchOn(unsignedBranch, c.Rel, sense, target)

	case *ir.DecimalCmp:
		g.compareDecimal(c)
		g.branchOn(signedBranch, c.Rel, sense, target)

	case *ir.FloatCmp:
		g.compareFloat(c)
		g.branchOn(signedBranch, c.Rel, sense, target)

	case *ir.Not:
		g.jumpIf(c.Of, !sense, target)

	case *ir.And:
		if sense {
			past := g.newLabel()
			g.jumpIf(c.Left, false, past)
			g.jumpIf(c.Right, true, target)
			g.code.AddLabel(past, "", false)
		} else {
			g.jumpIf(c.Left, false, target)
			g.jumpIf(c.Right, false, target)
		}

	case *ir.Or:
		if sense {
			g.jumpIf(c.Left, true, target)
			g.jumpIf(c.Right, true, target)
		} else {
			past := g.newLabel()
			g.jumpIf(c.Left, true, past)
			g.jumpIf(c.Right, false, target)
			g.code.AddLabel(past, "", false)
		}

	default:
		panic(fmt.Sprintf("codegen: a condition of type %T", c))
	}
}

// branchOn writes the branch after a comparison: to target if rel's
// holding is sense. A conditional branch reaches only 127 bytes, so it
// branches round a BRW, which reaches anywhere in the routine: correct at
// any distance, and Phase 131's optimizer makes it one branch where that
// reaches. The branch round is on the opposite condition.
func (g *routineGen) branchOn(branches [6]string, rel ir.Relation, sense bool, target string) {
	if sense {
		rel = inverse(rel)
	}

	past := g.newLabel()
	g.emit(branches[rel], "", past)
	g.emit("BRW", "", target)
	g.code.AddLabel(past, "", false)
}

// compare writes a longword comparison: CMPL, or TSTL against 0.
func (g *routineGen) compare(c *ir.Cmp) {
	for _, s := range c.Before {
		g.statement(s)
	}

	left, right := g.fit(c.Left), g.fit(c.Right)

	if k, ok := right.(*ir.Const); ok && k.Value == 0 {
		x := g.operand(left)
		g.free(x)
		g.emit("TSTL", "", x.text)

		return
	}

	l, r := g.pair(left, right)
	g.free(l, r)
	g.emit("CMPL", "", l.text, r.text)
}

// compareText writes a character comparison: the statements computing its
// operands, then CMPC3 of strings of one length, else CMPC5 with a blank
// fill. Both change R0 to R3.
func (g *routineGen) compareText(c *ir.TextCmp) {
	for _, s := range c.Before {
		g.statement(s)
	}

	g.clobber(0, 1, 2, 3)

	l, r := c.Left, c.Right
	lengths := 2
	if ir.SameLength(l, r) {
		lengths = 1
	}

	left := g.at(l.At, 1, 1+lengths)
	right := g.at(r.At, 1, lengths)
	leftLen := g.length(l, lengths-1)

	if ir.SameLength(l, r) {
		g.free(left, right, leftLen)
		g.emit("CMPC3", "", leftLen.text, left.text, right.text)

		return
	}

	rightLen := g.length(r, 0)
	g.free(left, right, leftLen, rightLen)
	g.emit("CMPC5", "", leftLen.text, left.text, blank, rightLen.text, right.text)
}

// mask is the routine's entry mask: IV and DV, so integer and decimal
// overflow trap (FIXEDOVERFLOW, Part A's A.3.6), and the registers from R2
// up it changes, which the calling standard says it must give back.
func (g *routineGen) mask() string {
	parts := []string{"IV", "DV"}

	// The registers from R2 up that the code's own values used, and the
	// register cells', which a CALLS gives back to the caller only
	// because the mask names them. (R0 and R1 are never saved: a routine
	// returns its value in them, and no caller expects them back.)
	saved := g.used[:]

	var cells [12]bool
	for _, s := range g.r.Registers {
		cells[s.Register] = true

		// A cell of eight bytes (a FLOAT BINARY(53) value) is in its
		// register and the next.
		if s.Size == 8 {
			cells[s.Register+1] = true
		}
	}

	for r := 2; r < len(cells); r++ {
		if cells[r] || (r < len(saved) && saved[r]) {
			parts = append(parts, register(r))
		}
	}

	return "^M<" + strings.Join(parts, ",") + ">"
}

// stackAlloc writes a StackAlloc: the size rounded up to longwords in a
// register, subtracted from SP, and SP, the room's address, stored.
func (g *routineGen) stackAlloc(s *ir.StackAlloc) {
	size := g.compute(g.fit(s.Size), "")
	g.free(size)

	r := g.alloc()
	g.emit("ADDL3", "room on the stack, in longwords", "#3", size.text, register(r))
	g.emit("BICL2", "", "#3", register(r))
	g.emit("SUBL2", "", register(r), "SP")
	g.emit("MOVL", "", "SP", g.mem(s.To))
	g.free(operand{text: register(r), reg: r})
}

// switchTable writes a Switch: CASEL of the index from Low through a table
// of word displacements from the table's start, each a target's, then a
// BRW to the default for an index outside it. A Switch with no targets is
// only its BRW: CASEL's limit would be -1, which it reads unsigned, so the
// table it would index would cover all of memory.
func (g *routineGen) switchTable(t *ir.Switch) {
	if len(t.Targets) == 0 {
		g.emit("BRW", "a GOTO to a label array's element: none", g.labels[t.Default])

		return
	}

	index := g.compute(g.fit(t.Index), "")
	g.free(index)

	table := g.newLabel()
	g.emit("CASEL", "a GOTO to a label array's element", index.text, immediate(t.Low), immediate(int64(len(t.Targets)-1)))
	g.code.AddLabel(table, "", false)

	entries := make([]string, len(t.Targets))
	for i, b := range t.Targets {
		entries[i] = g.labels[b] + "-" + table
	}

	for i := 0; i < len(entries); i += 4 {
		g.emit(".WORD", "", strings.Join(entries[i:min(i+4, len(entries))], ","))
	}

	g.emit("BRW", "", g.labels[t.Default])
}

// jumpVia writes a JumpVia: the LABEL value's address into a register; its
// frame compared with FP, a nonlocal GOTO (another activation's) stopping
// the program through PLIG$ERROR until Phase 127; then JMP to the
// statement.
func (g *routineGen) jumpVia(t *ir.JumpVia) {
	at := g.address(g.fitMem(t.At, g.room()))
	local := g.newLabel()

	g.emit("CMPL", "a LABEL value of this activation?", "4("+at.text+")", "FP")
	g.emit("BEQL", "", local)
	g.emit("PUSHL", "no: a non-local GOTO, to its frame", "4("+at.text+")")
	g.emit("PUSHL", "and its statement", "0("+at.text+")")
	g.emit("CALLS", "", immediate(2), "G^"+ir.GotoRtn)
	g.code.AddLabel(local, "", false)
	g.emit("JMP", "", "@0("+at.text+")")
	g.free(at)
}
