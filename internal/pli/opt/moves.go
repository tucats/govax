package opt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
)

// Moves: short strings and structures copied without MOVC3 or MOVC5.
//
//	DECLARE 1 V LIKE VALUE;          /* 20 bytes */
//	R = V;
//	KEY = 'SYM';                     /* KEY is CHARACTER(8) */
//
// The VAX's character instructions copy any number of bytes in one
// instruction, but at a price:
//
//   - they leave their working values in R0 to R5, so a procedure that
//     runs one must save R2 to R5 when it is called and restore them when
//     it returns (the calling standard lets a procedure change only R0
//     and R1): eight memory references on every call, for a procedure
//     that may do little else;
//   - nothing the optimizer keeps in R0 to R5 can stay there across one;
//   - and they work a byte at a time.
//
// A string of a known, modest length can be copied by a few MOVQs and
// MOVLs instead, a quadword or a longword each, which change no register:
//
//	MOVC3   #20,T.V(FP),@12(AP)      before
//
//	MOVL    12(AP),R0                after
//	MOVQ    T.V(FP),(R0)
//	MOVQ    T.V+8(FP),8(R0)
//	MOVL    T.V+16(FP),16(R0)
//
// # When that is safe
//
// MOVC3 has one property the pieces lack. If the source and the target
// overlap, it still copies correctly (it copies from whichever end keeps
// it from reading a byte it has already written). Pieces copy in one
// direction only, so
//
//	SUBSTR(S, 9, 20) = SUBSTR(S, 1, 20)
//
// in pieces would read, for its second quadword, bytes its first had just
// overwritten. So this pass marks a move (ir.Move.Apart) only where the
// two places are known not to share a byte: different variables, a
// constant and a variable, or different parts of one variable; and where
// a parameter or a based variable is one side, only if the other side is
// storage no address can reach (Storage.Conflict has the rules). A move
// it can't prove apart stays a MOVC3, with one exception that lowering
// marks, not this pass (ir.Move.Whole): the assignment of one variable to
// another like it, whole. Of structures, arrays, and character-string
// variables alike, the language says the two must not overlap
// (Programming in VAX-11 PL/I's chapters on assignment), and pieces are
// right for the one overlap it allows, a variable assigned to itself.
// That is what a structure assigned between two parameters is, the most
// common move in a program of small procedures: PCALC's references fell
// by a fifth with it.
//
// # Constants padded when compiling
//
// A character constant assigned to a longer string is padded with blanks,
// which MOVC5 does when the program runs. The pass makes the padded
// constant itself, so the move is of two strings of one length, between
// constant data and a variable, which are always apart:
//
//	MOVC5   #3,T.$K1,#^A/ /,#8,T.KEY(FP)      before, $K1 is 'SYM'
//
//	MOVQ    T.$K7,T.KEY(FP)                   after, $K7 is 'SYM     '
//
// (A constant cut to a shorter string is its own first characters.)
//
// The code generator writes the pieces (codegen's shortMove), up to
// ir.MaxPieceMove bytes.

// Moves is the pass.
func Moves(r *ir.Routine, s *Storage) {
	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			m, ok := st.(*ir.Move)
			if !ok || m.To.Len != nil || m.From.Len != nil || m.To.Length > ir.MaxPieceMove || m.To.Length < 1 {
				// A length known only when the program runs, or too long.
				continue
			}

			padConstant(r, m)

			if m.To.Length == m.From.Length && !s.Conflict(textPlace(m.To), textPlace(m.From)) {
				m.Apart = true
			}
		}
	}
}

// padConstant makes a move of a character constant to a string of another
// length a move of a constant of that length: the constant cut, or padded
// with blanks, as PL/I's assignment does (12.1).
func padConstant(r *ir.Routine, m *ir.Move) {
	d := m.From.At.Datum
	if d == nil || d.Kind != ir.TextDatum || m.From.At.Index != nil || m.From.At.Bit != nil || m.To.Length == m.From.Length {
		return
	}

	first := m.From.At.Offset
	if first < 0 || first+m.From.Length > len(d.Text) {
		return
	}

	if m.To.Length < m.From.Length {
		// Cut: the constant's own first characters.
		m.From.Length = m.To.Length

		return
	}

	text := d.Text[first:first+m.From.Length] + strings.Repeat(" ", m.To.Length-m.From.Length)
	m.From = ir.Text{At: ir.Mem{Datum: textDatum(r, text)}, Length: m.To.Length}
}

// textDatum is the routine's character constant with the text given: one
// it has already, or a new one.
func textDatum(r *ir.Routine, text string) *ir.Datum {
	for _, d := range r.Data {
		if d.Kind == ir.TextDatum && d.Text == text {
			return d
		}
	}

	d := &ir.Datum{Name: newDatumName(r), Kind: ir.TextDatum, Text: text}
	r.Data = append(r.Data, d)

	return d
}

// newDatumName is a name no datum of the routine's has: lowering names
// them $K1, $K2, ..., so the next number after the highest.
func newDatumName(r *ir.Routine) string {
	n := 1

	for _, d := range r.Data {
		if rest, ok := strings.CutPrefix(d.Name, "$K"); ok {
			if k, err := strconv.Atoi(rest); err == nil && k >= n {
				n = k + 1
			}
		}
	}

	return "$K" + strconv.Itoa(n)
}
