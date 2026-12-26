package codegen

import (
	"fmt"
	"strconv"

	"github.com/tucats/govax/internal/fortran/ir"
)

// CHARACTER values (Decision 2 of docs/planning/PHASE-78 - FORTRAN expressions and
// types.md): an assignment is a MOVC3 or MOVC5, a comparison a CMPC3 or
// CMPC5. Each takes its operands, a length and an address for each value,
// computed before it runs, and leaves R0 to R5 (MOVC) or R0 to R3 (CMPC)
// changed, so lowering makes sure that no register holds a value across
// one, and the entry mask saves the ones from R2 up for the caller.

// blank is a fill character's operand: MOVC5 fills a destination longer
// than its source with it, and CMPC5 compares the shorter string as though
// it went on in it (section 2.3.3 of the language manual: "the shorter
// operand is treated as if it were extended on the right with blanks").
const blank = "#^A/ /"

// unsigned are the branch conditions after a CMPC, by the comparison that
// holds. CMPC compares characters as unsigned bytes, setting C as CMPL
// sets it for unsigned longwords, so its order is the unsigned branches'
// (BLSSU, BGTRU, ...), which is ASCII's.
var unsigned = map[ir.Operator]string{
	ir.Eq: "EQL", ir.Ne: "NEQ", ir.Lt: "LSSU", ir.Le: "LEQU", ir.Gt: "GTRU", ir.Ge: "GEQU",
}

// textOperands computes the length and address operands of the character
// values given, in order: each value's length, then its address. Each is
// fitted to the register budget alone; together they hold at most three
// registers each (a length's, and an address's base and index), so the pool
// always has room for the next.
func (g *routineGen) textOperands(texts ...ir.Text) []operand {
	g.holdingNothing()

	ops := make([]operand, 0, 2*len(texts))

	for _, t := range texts {
		ops = append(ops, g.eval(g.fit(t.Len)), g.mem(g.fitMem(t.Mem)))
	}

	return ops
}

// holdingNothing checks that no register holds a value, as lowering
// promises before a MOVC or a CMPC, which would change it.
func (g *routineGen) holdingNothing() {
	for i, busy := range g.inUse {
		if busy {
			panic(fmt.Sprintf("codegen: %s: R%d holds a value across a character instruction", g.r.Name, i))
		}
	}
}

// changes notes that an instruction leaves R0 to Rn changed: the routine
// saves the ones from R2 up for its caller.
func (g *routineGen) changes(n int) {
	for i := 0; i <= n; i++ {
		g.used[i] = true
	}
}

// constantLength is a length that is a constant, and whether it is one.
func constantLength(e ir.Expr) (int, bool) {
	if c, ok := e.(*ir.Const); ok {
		return int(c.Int()), true
	}

	return 0, false
}

// charMove writes Dst = Src: MOVC3 when both lengths are constants and the
// source is at least as long as the destination (a longer one is cut), or
// when they are the same expression (a concatenation's part moved into its
// temporary), and MOVC5 otherwise, which fills with blanks a destination
// longer than its source.
//
//	MOVC3   #8,PROG.T,PROG.S
//	MOVC5   #3,PROG.$K1,#^A/ /,#8,PROG.S
func (g *routineGen) charMove(s *ir.CharMove) {
	if s.Pieces {
		g.movePieces(s)

		return
	}

	srcLen, srcOK := constantLength(s.Src.Len)
	dstLen, dstOK := constantLength(s.Dst.Len)
	same := ir.ExprText(s.Src.Len) == ir.ExprText(s.Dst.Len)

	if same && !srcOK {
		// One length, computed once.
		ops := g.textOperands(s.Src)
		d := g.mem(g.fitMem(s.Dst.Mem))
		g.emit("MOVC3", ir.None, ops[0].text, ops[1].text, d.text)
		g.free(append(ops, d)...)
		g.changes(5)

		return
	}

	ops := g.textOperands(s.Src, s.Dst)

	if srcOK && dstOK && srcLen >= dstLen {
		g.emit("MOVC3", ir.None, ops[2].text, ops[1].text, ops[3].text)
	} else {
		g.emit("MOVC5", ir.None, ops[0].text, ops[1].text, blank, ops[2].text, ops[3].text)
	}

	g.free(ops...)
	g.changes(5)
}

// movePieces writes Dst = Src for a move an optimizer marked Pieces (opt's
// moves.go): the bytes a quadword at a time from the lowest address up, then
// a longword, a word, and a byte for what is left. The two places are known
// to be the same place or to share nothing, and the length is a constant.
//
//	MOVQ    PROG.B,PROG.A
//	MOVQ    PROG.B+8,PROG.A+8
//	MOVL    PROG.B+16,PROG.A+16
//
// Unlike MOVC3 these change no register, so the routine needn't save R2 to
// R5 for them. A place whose address isn't a plain symbol (an element chosen
// by a subscript, what a dummy argument points at) has its address computed
// once into a register, and each piece is a displacement from it:
//
//	MOVAB   PROG.HELD[R0],R1
//	MOVQ    PROG.Q,(R1)
//	MOVQ    PROG.Q+8,8(R1)
func (g *routineGen) movePieces(s *ir.CharMove) {
	n, _ := constantLength(s.Dst.Len)

	src, srcRegs := g.pieceBase(g.fitMem(s.Src.Mem))
	dst, dstRegs := g.pieceBase(g.fitMem(s.Dst.Mem))

	for at := 0; at < n; {
		t := ir.Byte

		switch left := n - at; {
		case left >= 8:
			t = ir.Quad
		case left >= 4:
			t = ir.Long
		case left >= 2:
			t = ir.Word
		}

		g.emit("MOV"+t.String(), ir.None, src(at, t), dst(at, t))
		at += t.Size()
	}

	g.free(srcRegs, dstRegs)
}

// pieceBase prepares the place m, a Byte place, for movePieces: it returns a
// function giving the operand for a piece of type t that is off bytes into
// the place, and the registers the place holds meanwhile, as an operand to
// free afterwards.
func (g *routineGen) pieceBase(m *ir.Mem) (func(off int, t ir.Type) string, operand) {
	// A cell or a datum with no subscript is a symbol and an offset, or a
	// displacement from FP: each piece names its own.
	if m.Ptr == nil && m.Param == nil && m.Index == nil && !(m.Cell != nil && m.Cell.Register != 0) {
		return func(off int, t ir.Type) string {
			piece := *m
			piece.Offset += off
			piece.T = t

			return g.mem(&piece).text
		}, operand{}
	}

	// A place at an address a register cell holds, with no subscript: the
	// pieces are displacements from that register.
	if l, ok := m.Ptr.(*ir.Load); ok && m.Index == nil && inCell(l) {
		base := register(l.Mem.Cell.Register)

		return func(off int, _ ir.Type) string { return displaced(m.Offset+off, base) }, operand{}
	}

	// Anything else: the address computed once.
	a := g.eval(&ir.Addr{Mem: m})
	base := a.text

	return func(off int, _ ir.Type) string { return displaced(off, base) }, a
}

// displaced is the operand for the place off bytes past the address in the
// register named base: (R1), 8(R1).
func displaced(off int, base string) string {
	if off == 0 {
		return "(" + base + ")"
	}

	return strconv.Itoa(off) + "(" + base + ")"
}

// charCompare writes the CMPC3 (for two lengths known to be the same) or
// CMPC5 of a character comparison, and returns the branch condition for the
// comparison's holding.
func (g *routineGen) charCompare(e *ir.CharCmp) string {
	xLen, xOK := constantLength(e.X.Len)
	yLen, yOK := constantLength(e.Y.Len)

	ops := g.textOperands(e.X, e.Y)

	if xOK && yOK && xLen == yLen {
		g.emit("CMPC3", ir.None, ops[0].text, ops[1].text, ops[3].text)
	} else {
		g.emit("CMPC5", ir.None, ops[0].text, ops[1].text, blank, ops[2].text, ops[3].text)
	}

	g.free(ops...)
	g.changes(3)

	return unsigned[e.Op]
}

// charComparison computes a character comparison's value, a LOGICAL: -1 if
// it holds, 0 if not. The register is taken after the CMPC, which changes
// R0 to R3; and since CLRL would change the condition codes, each value has
// its own branch.
//
//	CMPC5   ...
//	BGEQU   unit.$5           (the comparison's opposite)
//	MNEGL   #1,R0
//	BRB     unit.$6
//	unit.$5:
//	CLRL    R0
//	unit.$6:
func (g *routineGen) charComparison(e *ir.CharCmp) operand {
	cc := g.charCompare(e)
	r := g.alloc(ir.Long)

	no, done := g.newLabel(), g.newLabel()
	g.emit("B"+opposite[cc], ir.None, no)
	g.emit("MNEGL", ir.Long, "#1", register(r))
	g.emit("BRB", ir.None, done)
	g.label(no, "")
	g.emit("CLRL", ir.Long, register(r))
	g.label(done, "")

	return inRegister(r, ir.Long)
}

// charIndex writes INDEX(X, Y), a CharIndex: MATCHC searches X for Y, and
// leaves Z set and in R2 the bytes of X after the match if it finds it. The
// register is taken after the MATCHC, as charComparison's is, and the value
// is the base (X's length plus 1, less Y's: a constant or a temporary) less
// R2, or 0.
//
//	MATCHC  #2,PROG.$K1,#10,PROG.S
//	BNEQ    unit.$5
//	SUBL3   R2,#9,R0
//	BRB     unit.$6
//	unit.$5:
//	CLRL    R0
//	unit.$6:
func (g *routineGen) charIndex(e *ir.CharIndex) operand {
	ops := g.textOperands(e.Y, e.X)
	g.emit("MATCHC", ir.None, ops[0].text, ops[1].text, ops[2].text, ops[3].text)
	g.free(ops...)
	g.changes(3)

	r := g.alloc(ir.Long)
	if r == 2 {
		panic(fmt.Sprintf("codegen: %s: MATCHC's R2 taken for INDEX's value", g.r.Name))
	}

	base := g.eval(e.Base)
	no, done := g.newLabel(), g.newLabel()
	g.emit("BNEQ", ir.None, no)
	g.emit("SUBL3", ir.Long, "R2", base.text, register(r))
	g.emit("BRB", ir.None, done)
	g.label(no, "")
	g.emit("CLRL", ir.Long, register(r))
	g.label(done, "")
	g.free(base)

	return inRegister(r, ir.Long)
}
