package sema

import (
	"fmt"
	"slices"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// SELECT, GOTO, and label data (14.5, 14.6; Phase 125's A.3 and A.4).
//
// A label is a statement's label constant, or an element of a label array
// (PART(2): labels make PART an array whose elements are those). A label
// value is a statement and the block activation it is in: two longwords,
// the statement's address and the activation's frame (PHASE-119's Decision
// 10), so a LABEL variable is a LabelValue of 8 bytes. GOTO goes to a
// label constant, to an element of a label array by a computed subscript
// (a CASEL table), or through a LABEL variable; a GOTO out of the block it
// is in unwinds the blocks between when the program runs (PLIG$GOTO).

// labelType is a LABEL value's type.
var labelType = Type{Kind: LabelValue}

// LabelConst is a label constant of the block being analyzed, or an element
// of one of its label arrays with a constant subscript, as a value: its
// statement in the current activation. Name is the label as written, PART(2)
// for an element.
type LabelConst struct {
	Name string
	Pos  source.Pos

	// Block is the label's block when it is a block around this one (the
	// value's frame is then that block's activation's, reached through
	// the static links); nil for this block's own.
	Block *Block
}

func (e *LabelConst) Type() Type            { return labelType }
func (e *LabelConst) Position() source.Pos { return e.Pos }

// LabelElement is an element of the label array Array chosen by Index, a
// FIXED BINARY(31) value known only when the program runs, as a value:
// L = PART(I). It is the element's LabelConst when the program runs, and
// the ERROR condition if no statement has that subscript, as GOTO PART(I)
// is (14.6.1). Block is the array's block when it is one around this one,
// as LabelConst's.
type LabelElement struct {
	Array *Symbol
	Index Expr
	Pos   source.Pos
	Block *Block
}

func (e *LabelElement) Type() Type           { return labelType }
func (e *LabelElement) Position() source.Pos { return e.Pos }

// Goto is a GOTO statement (14.6): to the statement labeled Label (a label
// constant or a constant element of a label array), to an element of the
// label array Array by the subscript Index (FIXED BINARY(31)), or through
// Var, a LABEL variable or element. A Label of a block around this one has
// Block, that block: a non-local GOTO, which ends the activations between
// (PHASE-127's A.7).
type Goto struct {
	StmtBase
	Label string
	Block *Block
	Array *Symbol
	Index Expr
	Var   Expr
}

// Select is a SELECT group (14.5): each WHEN's tests in order, the first
// true one's action run; none true runs Otherwise, and with no OTHERWISE
// (HasOtherwise false) is the ERROR condition.
type Select struct {
	StmtBase

	// Subject is SELECT (expression)'s, IBM's (a govax extension): a
	// constant, or a Held value (HeldSelect) the IR gives Value before the
	// first WHEN; each WHEN's test is then a comparison with it, = by
	// 12.2.2's rules. nil for SELECT;.
	Subject, Value Expr

	Whens        []*When
	Otherwise    Stmt
	HasOtherwise bool
	EndPos       source.Pos
}

// When is one WHEN clause: its tests, bit strings each, and its action.
// Stacked says of each test that it makes a string on the stack (test).
type When struct {
	Tests   []Expr
	Stacked []bool
	Action  Stmt
}

// elementName is a label array's element's name: PART(2).
func elementName(name string, k int64) string {
	return fmt.Sprintf("%s(%d)", name, k)
}

// labelConst is a label used as a value: a label constant of the block or
// of a block around it, or one of a label array's elements given a constant
// subscript (k ≥ 0 with element). An outer block's label's value has that
// block's activation's frame, found through the static links.
func (a *analyzer) labelConst(sym *Symbol, pos source.Pos, k int64, element bool) Expr {
	var outer *Block
	if sym.Block != a.block {
		outer = sym.Block
		a.upLevel(sym)
	}

	switch {
	case element && !slices.Contains(sym.Subscripts, k):
		a.report("NOLABEL", pos, elementName(sym.Name, k))
	case element:
		return &LabelConst{Name: elementName(sym.Name, k), Pos: pos, Block: outer}
	case sym.Subscripts != nil:
		a.report("ARRAYSCALAR", pos, sym.Name)
	default:
		return &LabelConst{Name: sym.Name, Pos: pos, Block: outer}
	}

	return &broken{pos: pos}
}

// computedLabelElement is an element of the label array sym chosen by index, a
// computed integer, as a value (LabelElement).
func (a *analyzer) computedLabelElement(sym *Symbol, pos source.Pos, index Expr) Expr {
	var outer *Block
	if sym.Block != a.block {
		outer = sym.Block
		a.upLevel(sym)
	}

	return &LabelElement{Array: sym, Index: a.toBinary(index), Pos: pos, Block: outer}
}

// gotoStmt analyzes GOTO (14.6): a label constant of the block, an element
// of one of its label arrays (a constant subscript naming one statement, a
// computed one chosen when the program runs), or a LABEL variable or
// element.
func (a *analyzer) gotoStmt(base StmtBase, s *ast.Goto) Stmt {
	stmt := &Goto{StmtBase: base}

	switch t := s.Target.(type) {
	case *ast.Name:
		if sym := a.find(t); sym != nil && sym.Class == Label {
			if sym.Subscripts != nil {
				a.report("ARRAYSCALAR", t.Pos, sym.Name)

				return nil
			}

			stmt.Label = sym.Name

			if sym.Block != a.block {
				stmt.Block = sym.Block
				a.upLevel(sym)
			}

			return stmt
		}
	case *ast.Apply:
		if fn, ok := t.Fn.(*ast.Name); ok && len(t.Args) == 1 {
			if sym := a.find(fn); sym != nil && sym.Class == Label && sym.Subscripts != nil {
				return a.gotoElement(stmt, sym, fn.Pos, t.Args[0])
			}
		}
	}

	v := a.expr(s.Target)

	switch t := v.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind != LabelValue:
		a.report("NOTLABEL", v.Position(), t.String())

		return nil
	}

	if c, ok := v.(*LabelConst); ok {
		stmt.Label, stmt.Block = c.Name, c.Block

		return stmt
	}

	stmt.Var = v

	return stmt
}

// gotoElement is GOTO PART(e), PART a label array of the block, or of a
// block around it with a constant subscript.
func (a *analyzer) gotoElement(stmt *Goto, sym *Symbol, pos source.Pos, arg ast.Expr) Stmt {
	index := a.toBinary(a.integer(a.expr(arg)))

	if sym.Block != a.block {
		stmt.Block = sym.Block
		a.upLevel(sym)
	}

	switch t := index.Type(); {
	case t.Kind == Invalid:
		return nil
	case !t.IsInteger():
		a.report("NOTINT", index.Position(), "this "+t.String()+" value")

		return nil
	}

	if k, ok := intConst(index); ok {
		if !slices.Contains(sym.Subscripts, k) {
			a.report("NOLABEL", index.Position(), elementName(sym.Name, k))

			return nil
		}

		stmt.Label = elementName(sym.Name, k)

		return stmt
	}

	stmt.Array, stmt.Index = sym, index

	return stmt
}

// selectStmt analyzes a SELECT group (14.5): each WHEN's tests, then its
// action; then OTHERWISE's.
func (a *analyzer) selectStmt(base StmtBase, s *ast.Select) Stmt {
	stmt := &Select{StmtBase: base}
	ok := true

	if s.Subject != nil {
		ok = a.selectSubject(stmt, s.Subject)
	}

	if s.End != nil {
		stmt.EndPos = s.End.Pos
	}

	for _, w := range s.Whens {
		when := &When{}

		for _, t := range w.Tests {
			test, stacked := a.whenTest(stmt, t)
			ok = ok && test.Type().Kind != Invalid
			when.Tests = append(when.Tests, test)
			when.Stacked = append(when.Stacked, stacked)
		}

		when.Action = a.action(w.Action)
		stmt.Whens = append(stmt.Whens, when)
	}

	if s.Otherwise != nil {
		stmt.HasOtherwise = true
		stmt.Otherwise = a.action(s.Otherwise.Action)
	}

	if !ok {
		return nil
	}

	return stmt
}

// selectSubject analyzes SELECT (e)'s e, held for the WHEN clauses to
// compare with: a computational value whose size is known when compiling
// (one made on the stack, or of a * extent, is NOTIMPL), or a constant,
// which needs no holding.
func (a *analyzer) selectSubject(stmt *Select, e ast.Expr) bool {
	value := a.expr(e)
	t := value.Type()

	switch {
	case t.Kind == Invalid:
		return false
	case !computational(t):
		a.report("SELECTSUBJ", value.Position(), t.String())

		return false
	case t.Star || t.MaxStar:
		a.notImpl(value.Position(), "SELECT with a string whose length is known only when the program runs")

		return false
	}

	if c, ok := value.(*Const); ok {
		stmt.Subject = c

		return true
	}

	stmt.Subject = &Held{Part: HeldSelect, T: t, Pos: value.Position()}
	stmt.Value = value

	return true
}

// whenTest is a WHEN's test: a test of its own in SELECT;, or in SELECT
// (e) a comparison of e with the WHEN's expression.
func (a *analyzer) whenTest(stmt *Select, e ast.Expr) (Expr, bool) {
	if stmt.Subject == nil {
		return a.test(e, "WHEN")
	}

	outer, before := a.stackOK, a.stackUsed
	a.stackOK = true

	defer func() { a.stackOK = outer }()

	value := a.expr(e)
	if value.Type().Kind == Invalid {
		return value, false
	}

	return a.compare(e.Position(), Eq, stmt.Subject, value), a.stackUsed > before
}
