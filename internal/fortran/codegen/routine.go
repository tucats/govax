package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/fortran/ast"
	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/macgen"
)

// routineGen is the code generator's state for one routine.
type routineGen struct {
	r     *ir.Routine
	names *routineNames

	// defined are the names the module's routines and entry points define.
	defined map[string]bool

	// owner is each cell's routine, for a cell of another routine's: an
	// internal procedure's host's.
	owner map[*ir.Cell]*ir.Routine

	// bases names the common blocks' first bytes.
	bases *namer
	src   *sourceLines

	// debugTable says the program was compiled with /DEBUG (debugtable.go), and
	// lineLabels are the FORTRAN lines it has labeled so far.
	debugTable bool
	lineLabels map[int]bool

	// debugStructs are the structures the routine's table describes, in the order
	// first needed, and their names in it (debugtable.go's structName).
	debugStructs     []*sema.Structure
	debugStructNames map[*sema.Structure]string

	// localAlign is the module's $LOCAL section's alignment (localAlignment).
	localAlign int

	// pre is what comes before the routine's .ENTRY in $CODE: the source
	// lines up to its header statement. code is everything after it.
	pre  macgen.Writer
	code macgen.Code

	// improve, if not nil, is an optimizer's instruction passes (Options).
	improve func(*macgen.Code)

	// scope is the expansion the block being written belongs to (enter);
	// nil in the routine's own code.
	scope *ir.Inline

	// labels are the blocks' labels, made when first needed; targets
	// are the blocks some branch goes to, which need one.
	labels  map[*ir.Block]string
	targets map[*ir.Block]bool

	// compiler counts the compiler's own labels ($1, $2, ...).
	compiler int

	// inUse are the registers holding values now, and used those the
	// routine has used at all, for its entry mask.
	inUse, used [numRegisters]bool

	// cellRegister are the registers register cells hold for the whole routine, which
	// no expression may take.
	cellRegister [numRegisters]bool

	// spills are the cells holding parts of expressions too complex for
	// the registers ($X1, ...), and spillFree those not in use.
	spills    []*ir.Cell
	spillFree []*ir.Cell

	// extra are the read-only constants the code uses as operands that
	// lowering didn't make ($F1, ...): REAL constants, which can't be
	// immediate operands.
	extra []*ir.Datum

	// literals are the floating short literals, S^#v, for the constants'
	// names that have one, and pending the constants named only for emit to
	// decide on (constant).
	literals map[string]string
	pending  map[string]*ir.Const

	// note is a comment for the next instruction written.
	note string

	// frameBase is the register a frame cell's displacement is from in the block being
	// written: FP, or in a variable format expression frameBaseRegister.
	frameBase string

	// set is what the last instruction wrote and whose condition codes
	// it left: a TST of it right after is not needed. Empty when the
	// condition codes say nothing known, as after a label, which another
	// branch may reach.
	set     string
	setType ir.Type
}

// newRoutineGen starts generating r.
func newRoutineGen(r *ir.Routine, names *namer, src *sourceLines) *routineGen {
	prefix := r.Name
	if !r.Global() {
		prefix = names.internal(r.Host.Name, r.Local)
	}

	return &routineGen{
		r:       r,
		names:   names.routine(prefix),
		bases:   names,
		src:     src,
		labels:  map[*ir.Block]string{},
		targets: map[*ir.Block]bool{},

		frameBase: "FP",
	}
}

// generate writes the routine's code into pre and code.
func (g *routineGen) generate() {
	// The source lines up to the unit's header go before .ENTRY (into pre).
	g.src.through(&g.pre, g.r.Unit.AST.Header)

	// A host's code takes its lines only up to its CONTAINS statement: the
	// internal procedures' come with their code, which follows, and the host's
	// END after them.
	if contains := containsStatement(g.r.Unit.AST); contains != nil && contains.Source != nil {
		g.src.limit = contains.Source.Last

		defer func() { g.src.limit = -1 }()
	}

	// Two preparations: which blocks are jumped to (and so need labels),
	// and which registers the optimizer gave to variables for good.
	g.findTargets()
	g.noteCellRegisters()

	expressions := ir.ExpressionBlocks(g.r)

	// Then the blocks in their layout order. Each is told which block
	// follows it, because a jump to the next block can be left out: control
	// falls through into it.
	for i, b := range g.r.Blocks {
		var next *ir.Block
		if i+1 < len(g.r.Blocks) {
			next = g.r.Blocks[i+1]
		}

		g.frameBase = "FP"
		if expressions[b] {
			g.frameBase = register(frameBaseRegister)
		}

		g.block(b, next)
	}

	g.enter(nil)
	g.frameBase = "FP"

	// The rest of the unit's lines, its END among them when nothing came
	// of it (after a RETURN).
	if body := g.r.Unit.AST.Body; len(body) > 0 {
		g.source(body[len(body)-1])
	}

	// A routine longer than a branch reaches has its long jumps made JMPs
	// (macgen.Far), which like the instruction passes goes by what facts
	// tells the list of the routine's symbols.
	g.facts()
	macgen.Far(&g.code)

	// Under /OPTIMIZE, the instruction passes (opt.Improve) rework the list
	// of instructions just made, before Generate writes it.
	if g.improve != nil {
		g.improve(&g.code)
	}
}

// noteCellRegisters keeps the register cells' registers from the expressions, and has
// the entry mask save them: what keeps a value in R6 across a CALLS is that every
// routine called saves what it uses (Decision 3 of docs/planning/PHASE-84 - FORTRAN optimizer.md).
func (g *routineGen) noteCellRegisters() {
	for _, c := range g.r.Cells {
		if c.Register != 0 {
			for i := range c.T.Width() {
				g.cellRegister[c.Register+i], g.used[c.Register+i] = true, true
			}
		}
	}

	// The frame's base in a variable format expression is kept from them the same way,
	// and because it is among the registers used, ExpressionRegisters keeps it from the
	// allocator too.
	if g.needsFrameBase() {
		g.cellRegister[frameBaseRegister], g.used[frameBaseRegister] = true, true
	}

	// So is the host's FP in an internal procedure that reaches its host's frame.
	if g.r.HostFrame {
		g.cellRegister[hostBaseRegister], g.used[hostBaseRegister] = true, true
	}
}

// hostBaseRegister holds, in an internal procedure that reaches its host's frame,
// the host's FP, which its hidden last argument gives (ir/lowerinternal.go): a host's
// frame cell is its displacement from it, HOST.X(R10). Each entry loads it.
const hostBaseRegister = numRegisters - 2

// frameBaseRegister holds the frame's base in a variable format expression, where FP
// is the expression's routine's and not the frame's (ir/lowervfe.go). The code generator
// reaches registers from R0 up, so the last of them is the least likely to cost anything.
const frameBaseRegister = numRegisters - 1

// needsFrameBase says whether the routine's variable format expressions may touch a
// frame cell: it has expressions, and a frame. A reentrant routine has one even if
// FrameSize says none yet, since a spill cell made while its code is written goes there.
func (g *routineGen) needsFrameBase() bool {
	return len(g.r.VFEs) > 0 && (g.r.Reentrant || g.r.FrameSize > 0)
}

// ExpressionRegisters says which registers routine r's expressions use, each from its
// number, when no register cell is in the way: the code generated for nothing, for an
// optimizer to see which registers it can have.
func ExpressionRegisters(r *ir.Routine) [numRegisters]bool {
	g := newRoutineGen(r, &namer{}, &sourceLines{limit: -1})
	g.generate()

	return g.used
}

// source adds to the code the source lines up to the end of the statement stmt.
//
// The lines are written once, in order, and MACRO numbers each instruction,
// for a traceback, by the line whose comment came last before it
// (internal/asm's compilerline.go). Code expanded in line (enter) is another
// routine's, whose lines are elsewhere in the file, written already or yet to
// come: its statements get a repeat mark instead, ";   12=", which gives the
// line's number without its text. Once such a mark is written, the routine's
// own statements need one too wherever no line of theirs is written before
// their code, or their instructions would be numbered as the other routine's.
func (g *routineGen) source(stmt ast.Stmt) {
	if g.scope != nil {
		g.repeatLine(stmt)

		return
	}

	var w macgen.Writer

	before := g.src.next
	g.src.through(&w, stmt)

	if stmt != nil {
		g.debugLabel(&w, stmt, g.src.next != before)
	}

	g.code.AddText(w.Lines())

	switch {
	case g.src.next != before:
		g.src.marked = 0
	case g.src.marked != 0:
		g.repeatLine(stmt)
	}
}

// repeatLine writes a repeat mark for the statement stmt's line, unless the
// last one written was for that line.
func (g *routineGen) repeatLine(stmt ast.Stmt) {
	if n, ok := g.src.number(stmt); ok && n != g.src.marked {
		g.code.AddText([]string{dbgtable.RepeatLine(n)})
		g.src.marked = n
	}
}

// enter writes, before a block's code, the comments that tell a traceback
// whose code it is (ir.Block's Inline, internal/dbgtable's InlineBegin): the
// stretches of code expanded in line that end where the block before it
// ended, and those that begin with this block.
//
// The blocks are written one after another, each either the routine's own
// code (scope nil) or inside one or more expansions, each within the one
// before: OUTER's call of MIDDLE expanded, and in it MIDDLE's call of INNER.
// Going from one block to the next, the expansions both are in stay open;
// the rest of the last block's are ended, innermost first, and the rest of
// this block's begun, outermost first.
func (g *routineGen) enter(scope *ir.Inline) {
	if scope == g.scope {
		return
	}

	// The chains, outermost first.
	chain := func(s *ir.Inline) []*ir.Inline {
		var list []*ir.Inline
		for ; s != nil; s = s.Parent {
			list = append([]*ir.Inline{s}, list...)
		}

		return list
	}

	was, now := chain(g.scope), chain(scope)

	same := 0
	for same < len(was) && same < len(now) && was[same] == now[same] {
		same++
	}

	var lines []string

	for range was[same:] {
		lines = append(lines, dbgtable.InlineEnd())
	}

	for _, s := range now[same:] {
		line, _ := g.src.number(s.Call)
		lines = append(lines,
			"; "+s.Routine+"'s code, in place of the call on line "+strconv.Itoa(line)+":",
			dbgtable.InlineBegin(s.Routine, line))
	}

	g.code.AddText(lines)
	g.scope = scope
}

// findTargets notes the blocks a jump or branch goes to: all but those
// reached only by falling into them from the block before. A block's
// terminator names its next block only to say that control goes on
// there, which takes no instruction.
func (g *routineGen) findTargets() {
	for _, e := range g.r.Entries {
		if e.First != nil {
			g.targets[e.First] = true
		}
	}

	for _, v := range g.r.VFEs {
		for _, b := range v.Cases {
			g.targets[b] = true
		}
	}

	for i, b := range g.r.Blocks {
		var next *ir.Block
		if i+1 < len(g.r.Blocks) {
			next = g.r.Blocks[i+1]
		}

		switch t := b.End.(type) {
		case *ir.Jump:
			if t.To != next {
				g.targets[t.To] = true
			}

		case *ir.Branch:
			for _, to := range []*ir.Block{t.True, t.False} {
				if to != next {
					g.targets[to] = true
				}
			}

		case *ir.Switch:
			// The table names every target, even the next block.
			for _, to := range t.Targets {
				g.targets[to] = true
			}

			if t.Else != next {
				g.targets[t.Else] = true
			}

		case *ir.Sign:
			for _, to := range []*ir.Block{t.Neg, t.Zero, t.Pos} {
				if to != next {
					g.targets[to] = true
				}
			}
		}
	}
}

// block writes one block's code. A block with a FORTRAN label has the
// label's statement's lines before it, and its label always (it names
// the statement, for someone reading the file or debugging); a block
// other blocks branch to gets a compiler label.
func (g *routineGen) block(b *ir.Block, next *ir.Block) {
	g.enter(b.Inline)

	for _, e := range g.r.Entries {
		if e.First == b {
			g.source(e.Source)
		}
	}

	switch {
	case b.Label != 0:
		if l := g.r.Unit.Labels[b.Label]; l != nil {
			g.source(l.Stmt)
		}

		g.code.AddLabel(g.blockLabel(b), b.Note, true)
		g.set = ""

	case g.targets[b]:
		g.label(g.blockLabel(b), b.Note)
	}

	if b.Rotated {
		g.noteRotated(b)
	}

	for _, s := range b.Stmts {
		g.source(s.Source())

		switch s := s.(type) {
		case *ir.Assign:
			g.assign(s)
		case *ir.CharMove:
			g.charMove(s)
		case *ir.Call:
			g.call(s)
		case *ir.StackAllocate:
			g.stackAllocate(s)
		case *ir.StackRelease:
			g.stackRelease(s)
		case *ir.StackMark:
			g.stackMark(s)
		}

		g.endStatement()
	}

	g.source(b.End.Source())
	g.terminator(b.End, next)
	g.endStatement()
}

// noteRotated has the first instruction of a block moved to the bottom of its loop say
// where it's from, since the source lines stay in order (Decision 12 of docs/planning/PHASE-84 -
// FORTRAN optimizer.md).
func (g *routineGen) noteRotated(b *ir.Block) {
	from := b.End.Source()
	if len(b.Stmts) > 0 {
		from = b.Stmts[0].Source()
	}

	if from != nil {
		g.note = "from line " + strconv.Itoa(from.Base().Pos.Line)
	}
}

// blockLabel is the label of block b: unit.Ln for the block that starts
// at FORTRAN label n, the compiler's unit.$n for another.
//
// A routine may have a variable named L10 as well as a statement labeled
// 10, and both would be unit.L10. The label is then unit.L.10: a period
// can't be part of a FORTRAN name, so nothing else of the routine's is
// named that.
func (g *routineGen) blockLabel(b *ir.Block) string {
	if l, ok := g.labels[b]; ok {
		return l
	}

	var l string

	if b.Label != 0 {
		name := "L" + strconv.Itoa(b.Label)
		if g.variableNamed(name) {
			name = "L." + strconv.Itoa(b.Label)
		}

		l = g.names.symbol(name)
	} else {
		l = g.newLabel()
	}

	g.labels[b] = l

	return l
}

// variableNamed reports whether the routine has a variable or a dummy
// argument named name, whose symbol a label must keep clear of.
func (g *routineGen) variableNamed(name string) bool {
	for _, c := range g.r.Cells {
		if c.Name == name {
			return true
		}
	}

	for _, p := range g.r.Params {
		if p.Name == name {
			return true
		}
	}

	return false
}

// descriptorFieldNote is the comment for storing what the compiler knows of a
// frame descriptor's longword at offset (ir.Descriptor.Fixed).
func descriptorFieldNote(d *ir.Descriptor, offset int) string {
	switch {
	case offset == 0:
		return fmt.Sprintf("the descriptor's length, %d, type, and class", d.Length)
	case offset == ir.PointerOffset:
		return "no string yet"
	case offset == 8:
		return "its flags and dimensions"
	case offset == ir.ArsizeOffset:
		return "the array's size in bytes"
	case offset < d.LowerOffset(0) && d.Strides != nil:
		return fmt.Sprintf("dimension %d's stride", (offset-d.StrideOffset(0))/4+1)
	case offset < d.LowerOffset(0):
		return fmt.Sprintf("dimension %d's multiplier", (offset-d.MultiplierOffset(0))/4+1)
	case (offset-d.LowerOffset(0))%8 == 0:
		return fmt.Sprintf("dimension %d's lower bound", (offset-d.LowerOffset(0))/8+1)
	}

	return fmt.Sprintf("dimension %d's upper bound", (offset-d.LowerOffset(0))/8+1)
}

// newLabel is a new compiler label: unit.$1, unit.$2, ...
func (g *routineGen) newLabel() string {
	g.compiler++

	return g.names.symbol("$" + strconv.Itoa(g.compiler))
}

// assign writes Dst = Src, with a comment for the compiler's own cells.
func (g *routineGen) assign(s *ir.Assign) {
	if c := s.Dst.Cell; c != nil && s.Dst.Index == nil {
		switch c.Kind {
		case ir.CountCell:
			g.note = c.Loop + "'s count"

			if op, ok := s.Src.(*ir.Op); ok && op.Op == ir.Sub {
				if ld, ok := op.X.(*ir.Load); ok && ld.Mem.Cell == c {
					g.note = "one pass fewer"
				}
			}

		case ir.LimitCell:
			g.note = c.Loop + "'s limit"

		case ir.StepCell:
			g.note = c.Loop + "'s step"

		case ir.DescriptorCell:
			if _, known := s.Src.(*ir.Const); known && c.Frame {
				g.note = descriptorFieldNote(c.Desc, s.Dst.Offset)
			}
		}
	}

	if s.Moved != nil {
		g.note = "from line " + strconv.Itoa(s.Moved.Base().Pos.Line)
	}

	if s.InPlace {
		g.storeInPlace(s)

		return
	}

	g.store(s.Src, s.Dst)
}

// stackAllocate takes storage from the stack below the frame, SP moved down by
// the size and back to a longword, and stores its address:
//
//	SUBL2   SUB.W+12,SP          storage known only now
//	BICL2   #3,SP
//	MOVL    SP,SUB.W+4
//
// CALLS and RET don't mind where SP is, and RET puts it back where the caller
// left it, so a routine's return gives the storage back by itself.
func (g *routineGen) stackAllocate(s *ir.StackAllocate) {
	v := g.eval(g.fit(s.Size))
	g.note = "storage of a size known only now"
	g.emit("SUBL2", ir.None, v.text, "SP")
	g.free(v)
	g.emit("BICL2", ir.None, "#3", "SP")

	d := g.mem(g.fitMem(s.Dst))
	g.emit("MOVL", ir.Long, "SP", d.text)
	g.free(d)
}

// stackRelease gives back the stack storage taken since SP was To's value.
func (g *routineGen) stackRelease(s *ir.StackRelease) {
	v := g.eval(g.fit(s.To))
	g.note = "the statement's storage given back"
	g.emit("MOVL", ir.None, v.text, "SP")
	g.free(v)
}

// stackMark stores SP where the statement's StackRelease will find it.
func (g *routineGen) stackMark(s *ir.StackMark) {
	d := g.mem(g.fitMem(s.Dst))
	g.note = "where the statement's storage starts"
	g.emit("MOVL", ir.Long, "SP", d.text)
	g.free(d)
}

// call writes a CALLS: each argument pushed, from the last to the first
// (the calling standard's order, so the first is at 4(AP)), then the
// call, then a function's value stored from R0. A value wider than a
// longword is pushed whole, MOVQ or MOVO to -(SP), which leaves its
// longwords in memory's order, the first at the lowest address; the count
// CALLS gives is in longwords.
func (g *routineGen) call(s *ir.Call) {
	count := 0

	for i := len(s.Args) - 1; i >= 0; i-- {
		a := s.Args[i]

		// A routine's address, which LINK fixes up for a routine in a
		// shareable image as it does a CALLS's.
		if a.Routine != "" {
			g.emit("PUSHAB", ir.None, "G^"+a.Routine)

			count++

			continue
		}

		if a.Ref != nil {
			m := g.mem(g.fitMem(a.Ref))
			g.emit(pushAddress(a.Ref), ir.None, m.text)
			g.free(m)

			count++

			continue
		}

		v := g.eval(g.fit(a.Value))

		switch t := a.Value.Type(); t.Size() {
		case 8:
			g.emit("MOVQ", ir.None, v.text, "-(SP)")
		case 16:
			g.emit("MOVO", ir.None, v.text, "-(SP)")
		default:
			g.emit("PUSHL", ir.None, v.text)
		}

		g.free(v)

		count += a.Value.Type().Width()
	}

	if s.Through != nil {
		m := g.mem(g.fitMem(s.Through))
		g.emit("CALLS", ir.None, "#"+strconv.Itoa(count), m.text)
		g.free(m)
	} else if s.Local {
		// An internal procedure of this module, at its local label. The
		// host's name may have periods of its own (a module procedure's,
		// M.P), and the inner's can't, so the last period divides them:
		// the label must be made from the same two parts as the routine's
		// own (newRoutineGen's), or a name past 31 characters, numbered,
		// would be numbered differently here.
		at := strings.LastIndexByte(s.Routine, '.')
		host, inner := s.Routine[:at], s.Routine[at+1:]
		g.emit("CALLS", ir.None, "#"+strconv.Itoa(count), g.bases.internal(host, inner))
	} else {
		g.emit("CALLS", ir.None, "#"+strconv.Itoa(count), "G^"+s.Routine)
	}

	if s.Result != nil {
		// The value is in R0 (R0 and R1 for a D, G, or COMPLEX*8 value, R0
		// to R3 for an OTS$..._R3 routine's), which nothing may use until it
		// is stored. A routine that returns a value in R2 and R3 doesn't
		// keep them for its caller, so this routine's entry mask must save
		// them for its own.
		w := s.Result.T.Width()
		for i := range w {
			g.inUse[i], g.used[i] = true, true
		}

		d := g.mem(g.fitMem(s.Result))

		for i := range w {
			g.inUse[i] = false
		}

		g.move(s.Result.T, "R0", d.text)
		g.free(d)
	}
}

// pushAddress is the instruction that pushes the address of m: PUSHAB
// for an I/O control block, PUSHAQ for a descriptor (a quadword, at
// least), and for a value or an array of them the letter of its type. The
// letter only scales an index (addressOp).
func pushAddress(m *ir.Mem) string {
	switch {
	case m.Datum != nil && (m.Datum.Kind == ir.ControlDatum || m.Datum.Kind == ir.FormatDatum ||
		m.Datum.Kind == ir.NamelistDatum):
		return "PUSHAB"
	case m.Datum != nil && m.Datum.Kind == ir.DescriptorDatum,
		m.Cell != nil && m.Cell.Kind == ir.DescriptorCell:
		return "PUSHAQ"
	}

	return addressOp("PUSHA", m)
}

// terminator writes a block's terminator, next being the block laid out
// after it, which control reaches without an instruction.
func (g *routineGen) terminator(t ir.Terminator, next *ir.Block) {
	switch t := t.(type) {
	case *ir.Jump:
		if t.To != next {
			g.emit("BRW", ir.None, g.blockLabel(t.To))
		}

	case *ir.Branch:
		switch {
		case t.True == t.False:
			if t.True != next {
				g.emit("BRW", ir.None, g.blockLabel(t.True))
			}
		case t.False == next:
			g.branchTo(t.Cond, true, g.blockLabel(t.True))
		case t.True == next:
			g.branchTo(t.Cond, false, g.blockLabel(t.False))
		default:
			g.branchTo(t.Cond, true, g.blockLabel(t.True))
			g.emit("BRW", ir.None, g.blockLabel(t.False))
		}

	case *ir.Return:
		if t.Value != nil {
			switch {
			case t.VFE:
				g.note = "the expression's value"
			case g.r.Kind == ir.Main:
				g.note = "SS$_NORMAL"
			case g.r.Kind == ir.Subroutine:
				g.note = "the alternate return's number"
			default:
				g.note = "the function's value"
			}

			// A zero of any type is cleared, which reads nothing: CLRL R0, or
			// CLRD R0 for a REAL*8's 0.0 (R0 and R1), not a move from $PDATA.
			if c, ok := t.Value.(*ir.Const); ok && c.IsZero() && clearable(c.T) {
				g.emit("CLR"+c.T.String(), c.T, "R0")
			} else {
				v := g.eval(g.fit(t.Value))
				g.move(t.Value.Type(), v.text, "R0")
				g.free(v)
			}
		}

		g.emit("RET", ir.None)

	case *ir.Switch:
		g.caseTable(t, next)

	case *ir.Sign:
		g.sign(t, next)

	case *ir.IndirectJump:
		g.indirectJump(t)

	case *ir.NoReturn:
		// Nothing: the call before it doesn't return.
	}
}

// caseTable writes a Switch, a computed GO TO or a SELECT CASE's table:
// CASEL, which takes its index less the base (1 for a computed GO TO) and, if that is no more than the limit (one less than the
// number of targets), adds the table's word at that position to the
// table's own address and goes there; otherwise it goes on past the
// table. Each word is a target's distance from the table, which MACRO
// computes, and which reaches as far as BRW does.
//
//	CASEL   SUB.K,#1,#2
//	SUB.$3:                       (the table)
//	.WORD   SUB.L10-SUB.$3
//	.WORD   SUB.L20-SUB.$3
//	.WORD   SUB.L30-SUB.$3
//	(out of range: on to Else)
func (g *routineGen) caseTable(t *ir.Switch, next *ir.Block) {
	index := g.eval(g.fit(t.Index))
	g.free(index)

	if _, ok := t.Index.(*ir.CallValue); ok {
		g.note = "the alternate return's number"
	}

	g.emit("CASEL", ir.None, index.text, "#"+strconv.Itoa(int(t.Base)), "#"+strconv.Itoa(len(t.Targets)-1))

	table := g.newLabel()
	g.label(table, "")

	for _, to := range t.Targets {
		g.emit(".WORD", ir.None, g.blockLabel(to)+"-"+table)
	}

	if t.Else != next {
		g.emit("BRW", ir.None, g.blockLabel(t.Else))
	}
}

// sign writes an arithmetic IF: a TST of the value (or none, if the
// instruction that computed it set the condition codes), then a branch for
// each of the three cases but one, which the code falls into or reaches by
// BRW. Cases that go to the same place are one branch: IF (X) 10,10,20
// is BLEQ to 10 (around a BRW, as every branch is) and BRW to 20.
func (g *routineGen) sign(t *ir.Sign, next *ir.Block) {
	if t.Neg == t.Zero && t.Zero == t.Pos {
		if t.Neg != next {
			g.emit("BRW", ir.None, g.blockLabel(t.Neg))
		}

		return
	}

	// The cases, by the condition that goes to each: two when two
	// targets are the same, else three.
	type branch struct {
		op ir.Operator
		to *ir.Block
	}

	var cases []branch

	switch {
	case t.Neg == t.Zero:
		cases = []branch{{ir.Le, t.Neg}, {ir.Gt, t.Pos}}
	case t.Zero == t.Pos:
		cases = []branch{{ir.Lt, t.Neg}, {ir.Ge, t.Zero}}
	case t.Neg == t.Pos:
		cases = []branch{{ir.Eq, t.Zero}, {ir.Ne, t.Neg}}
	default:
		cases = []branch{{ir.Lt, t.Neg}, {ir.Eq, t.Zero}, {ir.Gt, t.Pos}}
	}

	// The case whose target comes next needs no instruction; without one,
	// the last case is a BRW alone, the others having been tested.
	last := len(cases) - 1

	for i, c := range cases {
		if c.to == next {
			cases[i], cases[last] = cases[last], cases[i]

			break
		}
	}

	v := g.fit(t.Value)
	g.compare(comparing{op: ir.Eq, t: v.Type(), x: g.eval(v), test: true})

	for _, c := range cases[:last] {
		g.around("B"+opposite[conditions[c.op]], nil, g.blockLabel(c.to))
	}

	if cases[last].to != next {
		g.emit("BRW", ir.None, g.blockLabel(cases[last].to))
	}
}

// indirectJump writes an assigned GO TO: JMP to the address the variable
// holds, through it by deferred mode (JMP @SUB.K). A variable that is
// itself reached by deferred or indexed mode (a dummy argument, @n(AP))
// can't be deferred again, so its value goes to a register first.
func (g *routineGen) indirectJump(t *ir.IndirectJump) {
	v := g.eval(g.fit(&ir.Load{Mem: t.Through}))

	if v.isRegister() || strings.ContainsAny(v.text, "@[") {
		g.free(v)

		r := g.alloc(ir.Long)
		g.move(ir.Long, v.text, register(r))
		g.emit("JMP", ir.None, "("+register(r)+")")
		g.free(inRegister(r, ir.Long))

		return
	}

	g.emit("JMP", ir.None, "@"+v.text)
	g.free(v)
}

// endStatement ends an IR statement's code: its registers and spill
// cells are free for the next.
func (g *routineGen) endStatement() {
	for i, busy := range g.inUse {
		if busy {
			panic(fmt.Sprintf("codegen: %s: R%d still in use after a statement", g.r.Name, i))
		}
	}

	g.spillFree = append(g.spillFree[:0], g.spills...)
}

// entryMask is the routine's register save mask: the registers from R2
// up that its code uses, which the calling standard says a routine must
// preserve (R0 and R1 are scratch). Integer overflow isn't enabled (the
// mask's IV bit), as VAX FORTRAN's /CHECK=NOOVERFLOW leaves it.
func (g *routineGen) entryMask() string {
	var regs []string

	for i := 2; i < numRegisters; i++ {
		if g.used[i] {
			regs = append(regs, register(i))
		}
	}

	// With /CHECK=OVERFLOW the mask's IV bit makes CALLS set PSL<IV>, so that integer
	// overflow in this routine traps; RET puts back the caller's.
	if g.r.Checks.Overflow {
		regs = append(regs, "IV")
	}

	return "^M<" + strings.Join(regs, ",") + ">"
}

// emit writes an instruction: its opcode and operands, with the comment
// noted for it, if any. wrote is the type of the value its last operand
// receives, ir.None if it writes none; its condition codes then describe
// that value, which lets a test of it right after be left out.
func (g *routineGen) emit(opcode string, wrote ir.Type, operands ...string) {
	for i, o := range operands {
		lit, ok := g.literals[o]
		if !ok {
			continue
		}

		switch c := g.pending[o]; {
		case floatingOperand(opcode, i):
			operands[i] = lit
		case c != nil:
			operands[i] = g.datum(c)
		}
	}

	g.code.AddInstruction(opcode, g.note, operands)
	g.note = ""

	g.set = ""
	if wrote != ir.None && len(operands) > 0 {
		g.set, g.setType = operands[len(operands)-1], wrote
	}
}

// label writes a label, with a comment. Since another branch may come
// to it, nothing is known of the condition codes after it.
func (g *routineGen) label(name, comment string) {
	g.code.AddLabel(name, comment, false)
	g.set = ""
}

// containsStatement is the unit's CONTAINS statement, or nil.
func containsStatement(u *ast.Unit) *ast.StmtBase {
	for _, s := range u.Body {
		if c, ok := s.(*ast.ContainsStmt); ok {
			return c.Base()
		}
	}

	return nil
}

// clearable reports whether a value of type t in registers is set to zero by
// one CLR instruction: CLRB, CLRW, CLRL, CLRQ, CLRF, CLRD, CLRG.
func clearable(t ir.Type) bool {
	switch t {
	case ir.Byte, ir.Word, ir.Long, ir.Quad, ir.Float, ir.Double, ir.GFloat:
		return true
	}

	return false
}
