package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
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

	// code is the routine's instructions as macgen's list; head the source
	// lines before the PROCEDURE statement's code, written before .ENTRY;
	// frameItem the SUBL2 that makes the frame, whose size is known only
	// once the code is written.
	code      macgen.Code
	head      []string
	frameItem *macgen.Item

	// frame is the frame's size so far: lowering's, then the spill slots'.
	frame int

	// inUse are the registers holding values now; used those the routine
	// changes, for the entry mask.
	inUse [numRegisters]bool
	used  [numRegisters]bool

	// spills are the spill slots made ($Xn); spillFree those no statement
	// is using, spillTaken those the current statement is.
	spills, spillFree, spillTaken []*ir.Slot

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
	if s.Kind == ir.Variable && strings.HasPrefix(s.Name, "$") {
		return g.names.Symbol("$" + s.Name)
	}

	return g.names.Symbol(s.Name)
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
		}
	}

	g.frameItem = &macgen.Item{Kind: macgen.Instruction, Opcode: "SUBL2", Comment: "the frame"}
	g.code.Items = append(g.code.Items, g.frameItem)

	for i, b := range g.r.Blocks {
		g.next = nil
		if i+1 < len(g.r.Blocks) {
			g.next = g.r.Blocks[i+1]
		}

		g.block(b, i == 0)
	}

	// The frame is known now that the spill slots are.
	if g.frame == 0 {
		g.code.Items = g.code.Items[1:]
	} else {
		g.frameItem.Operands = []string{immediate(int64(g.frame)), "SP"}
	}

	for _, s := range g.slots() {
		g.code.Displacements[g.slotSymbol(s)] = s.Offset
	}
}

// target gives a block a label, if it hasn't one.
func (g *routineGen) target(b *ir.Block) {
	if g.labels[b] == "" {
		g.labels[b] = g.newLabel()
	}
}

// slots are the frame's slots: lowering's, then the spill slots.
func (g *routineGen) slots() []*ir.Slot {
	return append(append([]*ir.Slot(nil), g.r.Slots...), g.spills...)
}

// block writes one basic block: its label if it has one, its statements,
// and its terminator.
func (g *routineGen) block(b *ir.Block, first bool) {
	if label := g.labels[b]; label != "" {
		g.code.AddLabel(label, b.Note, false)
	}

	for i, s := range b.Stmts {
		// The source lines up to the PROCEDURE statement come before the
		// entry point, as the head.
		if line, ok := s.(*ir.Line); ok && first && i == 0 {
			g.head = g.source.statement(line.Pos)

			continue
		}

		g.statement(s)
	}

	g.terminator(b.End)
}

// statement writes one statement of a block. The registers and spill
// slots it uses are free again at its end.
func (g *routineGen) statement(s ir.Stmt) {
	defer g.release()

	switch s := s.(type) {
	case *ir.Line:
		g.code.AddText(g.source.statement(s.Pos))

	case *ir.Assign:
		g.compute(g.fit(s.Value), g.mem(s.To))

	case *ir.Move:
		g.move(s)

	case *ir.Call:
		g.call(s)

	default:
		panic(fmt.Sprintf("codegen: a statement of type %T", s))
	}
}

// release gives back the spill slots a statement or a terminator used.
func (g *routineGen) release() {
	g.spillFree = append(g.spillFree, g.spillTaken...)
	g.spillTaken = nil
}

// move writes a Move. A string of 16 bytes or fewer copied whole goes by
// MOVQ, MOVL, MOVW, and MOVB, which change no register: a descriptor's
// prototype copied into the frame, a short constant. A longer one is a
// MOVC3, and one of another length a MOVC5, which fills with blanks or
// cuts (12.1); both change R0 to R5.
func (g *routineGen) move(m *ir.Move) {
	to, from := m.To.At, m.From.At

	if m.To.Length == m.From.Length && m.To.Length <= 16 {
		for n := m.To.Length; n > 0; {
			size := 8
			for size > n {
				size /= 2
			}

			g.emit(map[int]string{8: "MOVQ", 4: "MOVL", 2: "MOVW", 1: "MOVB"}[size], "", g.mem(from), g.mem(to))

			from.Offset += size
			to.Offset += size
			n -= size
		}

		return
	}

	g.uses(0, 1, 2, 3, 4, 5)

	if m.To.Length == m.From.Length {
		g.emit("MOVC3", "", immediate(int64(m.To.Length)), g.mem(from), g.mem(to))

		return
	}

	g.emit("MOVC5", "", immediate(int64(m.From.Length)), g.mem(from), blank, immediate(int64(m.To.Length)), g.mem(to))
}

// call writes a Call: its arguments pushed last first, an address by
// PUSHAB, a longword by PUSHL; then CALLS. The routine is in another
// image (GOVAX$PLIRTL), reached by a general addressing mode, G^.
func (g *routineGen) call(c *ir.Call) {
	for i := len(c.Args) - 1; i >= 0; i-- {
		switch a := c.Args[i].(type) {
		case *ir.Addr:
			g.emit("PUSHAB", "", g.mem(a.Of))
		default:
			o := g.operand(g.fit(a))
			g.free(o)
			g.emit("PUSHL", "", o.text)
		}
	}

	g.uses(0, 1)
	g.emit("CALLS", "", immediate(int64(len(c.Args))), "G^"+c.Routine)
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
		g.compute(g.fit(t.Status), "R0")
		g.uses(0)
		g.emit("RET", "")

	case *ir.NoReturn:
		// After PLIG$STOP, which never returns.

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
		g.compare(c)
		g.branchOn(signedBranch, c.Rel, sense, target)

	case *ir.TextCmp:
		g.compareText(c)
		g.branchOn(unsignedBranch, c.Rel, sense, target)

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

// compareText writes a character comparison: CMPC3 of strings of one
// length, else CMPC5 with a blank fill. Both change R0 to R3.
func (g *routineGen) compareText(c *ir.TextCmp) {
	g.uses(0, 1, 2, 3)

	l, r := c.Left, c.Right
	if l.Length == r.Length {
		g.emit("CMPC3", "", immediate(int64(l.Length)), g.mem(l.At), g.mem(r.At))

		return
	}

	g.emit("CMPC5", "", immediate(int64(l.Length)), g.mem(l.At), blank, immediate(int64(r.Length)), g.mem(r.At))
}

// mask is the routine's entry mask: IV and DV, so integer and decimal
// overflow trap (FIXEDOVERFLOW, Part A's A.3.6), and the registers from R2
// up it changes, which the calling standard says it must give back.
func (g *routineGen) mask() string {
	parts := []string{"IV", "DV"}

	for r := 2; r < numRegisters; r++ {
		if g.used[r] {
			parts = append(parts, register(r))
		}
	}

	return "^M<" + strings.Join(parts, ",") + ">"
}
