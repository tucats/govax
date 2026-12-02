package ir

import (
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/pli/sema"
)

// SELECT, GOTO, and LABEL values (PHASE-125's A.3 and A.4).
//
// Every labeled statement starts a block of its own (labelBlock), so a
// GOTO is a jump to it: to a label constant's block, through a CASEL table
// for a label array's element chosen when the program runs (Switch), or to
// the address a LABEL value holds (JumpVia). A LABEL value is the block's
// address and this activation's FP (SetLabel), so two are equal when both
// longwords are. A SELECT is its WHEN clauses' tests in turn, each true one
// going to its action.
//
// What PL/I calls the ERROR condition here (an unmatched SELECT, a label
// array's element that labels nothing) is PLIGRTL's PLIG$ERROR(code).
// A GOTO through a LABEL value of another activation, or to a label of an
// outer block, is a non-local GOTO: PLIGRTL's PLIG$GOTO.

// ErrorRoutine is PLIGRTL's routine for the ERROR condition where the
// compiled code finds it, given one of the codes below (by value): it
// signals PLI$_ERROR with the code's cause (PLIRTL_CONTROL.MAR).
const ErrorRoutine = "PLIG$ERROR"

// PLIG$ERROR's codes.
const (
	ErrorSelect   = 1 // no WHEN of a SELECT true, and no OTHERWISE
	// 2 was a GOTO through a label of another activation, before
	// PLIG$GOTO; unused since.
	ErrorNoLabel  = 3 // a GOTO to a label array's element that labels nothing
	ErrorNoReturn = 4 // a function's END reached without a RETURN

	// ErrorNoGeneration is a CONTROLLED variable used or freed with no
	// generation (9.6).
	ErrorNoGeneration = 5
)

// labelBlock is the block a label's statement starts, made the first time
// the label is named (a GOTO may come before it).
func (l *lowerer) labelBlock(name string) *Block {
	if b := l.labels[name]; b != nil {
		return b
	}

	b := l.pending(name + ":")
	l.labels[name] = b

	return b
}

// errorCall ends the current block with PLIG$ERROR(code), which doesn't
// return.
func (l *lowerer) errorCall(code int64) {
	l.add(&Call{Routine: ErrorRoutine, Args: []Value{&Const{Value: code, W: Long}}})
	l.current.End = &NoReturn{}
}

// GotoRtn is PLIGRTL's non-local GOTO: PLIG$GOTO(address, frame)
// ends the activations between the caller's and frame's, then goes to
// address in frame's activation (PLIRTL_GOTO.MAR).
const GotoRtn = "PLIG$GOTO"

// outerLabel is the block a label of an outer block starts, in that block's
// routine, marked for the routine's code to export it.
func (l *lowerer) outerLabel(block *sema.Block, name string) (*Routine, *Block) {
	outer := l.ctx.lowerers[block]
	b := outer.labelBlock(name)
	b.Exported = true

	return outer.r, b
}

// gotoStmt lowers GOTO (14.6).
func (l *lowerer) gotoStmt(s *sema.Goto) {
	switch {
	case s.Label != "" && s.Block != nil:
		// A non-local GOTO: the outer block's activation, through the
		// static links, and its statement's address.
		r, b := l.outerLabel(s.Block, s.Label)
		l.add(&Call{Routine: GotoRtn, Args: []Value{&CodeAddr{Routine: r, Block: b}, l.frameOf(r)}})
		l.current.End = &NoReturn{}
	case s.Label != "":
		l.current.End = &Jump{To: l.labelBlock(s.Label)}
	case s.Array != nil && s.Block != nil:
		// An outer block's label array's element, chosen when the program
		// runs: the subscript compared with each element's, and a
		// non-local GOTO to the one it is.
		index := Mem{Slot: l.temporary(Temporary, 4, "a label array's subscript")}
		l.add(&Assign{To: index, Value: widened(l.long(s.Index))})

		for _, k := range s.Array.Subscripts {
			there, next := l.pending("the subscript's element"), l.pending("the next element")
			l.current.End = &Branch{If: &Cmp{Rel: Eq, Left: &Load{From: index, W: Long}, Right: &Const{Value: k, W: Long}}, Then: there, Else: next}
			l.place(there)

			r, b := l.outerLabel(s.Block, fmt.Sprintf("%s(%d)", s.Array.Name, k))
			l.add(&Call{Routine: GotoRtn, Args: []Value{&CodeAddr{Routine: r, Block: b}, l.frameOf(r)}})
			l.current.End = &NoReturn{}
			l.place(next)
		}

		l.errorCall(ErrorNoLabel)
	case s.Array != nil:
		subs := s.Array.Subscripts
		low, high := slices.Min(subs), slices.Max(subs)
		missing := l.pending("a label array's element that labels nothing")
		targets := make([]*Block, high-low+1)

		for i := range targets {
			k := low + int64(i)

			targets[i] = missing
			if slices.Contains(subs, k) {
				targets[i] = l.labelBlock(fmt.Sprintf("%s(%d)", s.Array.Name, k))
			}
		}

		l.current.End = &Switch{Index: widened(l.long(s.Index)), Low: low, Targets: targets, Default: missing}
		l.place(missing)
		l.errorCall(ErrorNoLabel)
	default:
		l.current.End = &JumpVia{At: l.placeOf(s.Var)}
	}

	l.place(l.pending("after a GOTO"))
}

// selectStmt lowers a SELECT group (14.5): each WHEN's tests in order, the
// first true one going to its action; none true to OTHERWISE's action, or
// with no OTHERWISE to PLIG$ERROR.
func (l *lowerer) selectStmt(s *sema.Select) {
	after := l.pending("after the SELECT")

	// SELECT (e): e held before the first WHEN compares with it. The map's
	// entry is put back after the group, since a SELECT in an action
	// holds its own, and a later WHEN's test is lowered after the action.
	if s.Value != nil {
		t := s.Value.Type()
		slot := l.hold(Control, t.Size(), "SELECT's expression")
		if l.helds == nil {
			l.helds = map[sema.HeldPart]Mem{}
		}

		saved, had := l.helds[sema.HeldSelect]

		l.helds[sema.HeldSelect] = Mem{Slot: slot}
		l.withStack(func() { l.store(s.Subject, s.Value) })

		defer func() {
			if had {
				l.helds[sema.HeldSelect] = saved
			} else {
				delete(l.helds, sema.HeldSelect)
			}

			l.release(slot)
		}()
	}

	for _, w := range s.Whens {
		action := l.pending("WHEN's action")

		for i, t := range w.Tests {
			next := l.pending("WHEN's next test")
			l.branchStacked(t, w.Stacked[i], action, next)
			l.place(next)
		}

		rest := l.pending("the next WHEN")
		l.jumpTo(rest)
		l.place(action)
		l.statement(w.Action)
		l.jumpTo(after)
		l.place(rest)
	}

	if s.HasOtherwise {
		l.statement(s.Otherwise)
	} else {
		// No WHEN was true: the SELECT's ERROR, which a traceback shows at
		// the SELECT statement's line, not the last WHEN's (ours).
		l.add(&Line{Pos: s.Base().Pos})
		l.errorCall(ErrorSelect)
	}

	l.jumpTo(after)
	l.place(after)
}

// storeLabel stores a LABEL or ENTRY value: a label constant's (its block
// and this activation's frame), an entry constant's (its routine and the
// static link its call needs), or a variable's two longwords copied.
func (l *lowerer) storeLabel(to Mem, e sema.Expr) {
	switch c := e.(type) {
	case *sema.LabelConst:
		if c.Block != nil {
			r, b := l.outerLabel(c.Block, c.Name)
			l.add(&SetLabel{To: to, Block: b, Routine: r, Frame: l.frameOf(r)})

			return
		}

		l.add(&SetLabel{To: to, Block: l.labelBlock(c.Name)})

		return
	case *sema.EntryConst:
		name, _, link := l.callee(c.Callee)
		l.add(&SetEntry{To: to, Routine: name, Link: link})

		return
	case *sema.LabelElement:
		l.storeLabelElement(to, c)

		return
	}

	l.add(&Move{To: Text{At: to, Length: 8}, From: Text{At: l.placeOf(e), Length: 8}})
}

// storeLabelElement stores the label value of a label array's element
// chosen when the program runs (sema.LabelElement) at to: the subscript
// compared with each element's in turn, the one it equals stored, and with
// none the ERROR condition, as GOTO's (gotoStmt).
func (l *lowerer) storeLabelElement(to Mem, e *sema.LabelElement) {
	index := Mem{Slot: l.temporary(Temporary, 4, "a label array's subscript")}
	l.add(&Assign{To: index, Value: widened(l.long(e.Index))})

	after := l.pending("after a label array's element")

	for _, k := range e.Array.Subscripts {
		there, next := l.pending("the subscript's element"), l.pending("the next element")
		l.current.End = &Branch{If: &Cmp{Rel: Eq, Left: &Load{From: index, W: Long}, Right: &Const{Value: k, W: Long}}, Then: there, Else: next}
		l.place(there)
		l.storeLabel(to, &sema.LabelConst{Name: fmt.Sprintf("%s(%d)", e.Array.Name, k), Pos: e.Pos, Block: e.Block})
		l.jumpTo(after)
		l.place(next)
	}

	l.errorCall(ErrorNoLabel)
	l.place(after)
}

// labelPlace is a LABEL or ENTRY value's place: a variable's or
// element's, or a constant's made in a temporary.
func (l *lowerer) labelPlace(e sema.Expr) Mem {
	switch e.(type) {
	case *sema.LabelConst, *sema.EntryConst, *sema.LabelElement:
		at := Mem{Slot: l.temporary(Temporary, 8, pairNote(e.Type()))}
		l.storeLabel(at, e)

		return at
	}

	return l.placeOf(e)
}

// labelCond is LABEL or ENTRY values compared (14.6, 13.2.1.2): equal when
// both longwords, the address and the activation, are.
func (l *lowerer) labelCond(e *sema.Compare) Cond {
	var left, right Mem

	before := l.collect(func() {
		left, right = l.labelPlace(e.Left), l.labelPlace(e.Right)
	})

	second := func(m Mem) Mem {
		m.Offset += 4

		return m
	}

	var same Cond = &And{
		Left:  &Cmp{Rel: Eq, Left: &Load{From: left, W: Long}, Right: &Load{From: right, W: Long}, Before: before},
		Right: &Cmp{Rel: Eq, Left: &Load{From: second(left), W: Long}, Right: &Load{From: second(right), W: Long}},
	}

	if e.Op == sema.Ne {
		same = &Not{Of: same}
	}

	return same
}

// pairNote names a LABEL or ENTRY value, for a slot's note.
func pairNote(t sema.Type) string {
	if t.Kind == sema.EntryValue {
		return "an ENTRY value"
	}

	return "a LABEL value"
}
