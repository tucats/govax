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
// is in must unwind the blocks between, Phase 127's (NOTIMPL here).

// labelType is a LABEL value's type.
var labelType = Type{Kind: LabelValue}

// LabelConst is a label constant of the block being analyzed, or an element
// of one of its label arrays with a constant subscript, as a value: its
// statement in the current activation. Name is the label as written, PART(2)
// for an element.
type LabelConst struct {
	Name string
	Pos  source.Pos
}

func (e *LabelConst) Type() Type            { return labelType }
func (e *LabelConst) Position() source.Pos { return e.Pos }

// Goto is a GOTO statement (14.6): to the statement labeled Label (a label
// constant or a constant element of a label array), to an element of the
// label array Array by the subscript Index (FIXED BINARY(31)), or through
// Var, a LABEL variable or element.
type Goto struct {
	StmtBase
	Label string
	Array *Symbol
	Index Expr
	Var   Expr
}

// Select is a SELECT group (14.5): each WHEN's tests in order, the first
// true one's action run; none true runs Otherwise, and with no OTHERWISE
// (HasOtherwise false) is the ERROR condition.
type Select struct {
	StmtBase
	Whens        []*When
	Otherwise    Stmt
	HasOtherwise bool
	EndPos       source.Pos
}

// When is one WHEN clause: its tests, bit strings each, and its action.
type When struct {
	Tests  []Expr
	Action Stmt
}

// elementName is a label array's element's name: PART(2).
func elementName(name string, k int64) string {
	return fmt.Sprintf("%s(%d)", name, k)
}

// labelConst is a label used as a value: a label constant of the block, or
// one of its label array's elements given a constant subscript (k ≥ 0
// with element). A label of another block needs its activation's frame,
// which an outer block's label gets with the static link (a later
// subtask's): NOTIMPL until then.
func (a *analyzer) labelConst(sym *Symbol, pos source.Pos, k int64, element bool) Expr {
	switch {
	case sym.Block != a.block:
		a.notImpl(pos, "a label of another block, "+sym.Name+", as a value")
	case element && !slices.Contains(sym.Subscripts, k):
		a.report("NOLABEL", pos, elementName(sym.Name, k))
	case element:
		return &LabelConst{Name: elementName(sym.Name, k), Pos: pos}
	case sym.Subscripts != nil:
		a.report("ARRAYSCALAR", pos, sym.Name)
	default:
		return &LabelConst{Name: sym.Name, Pos: pos}
	}

	return &broken{pos: pos}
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
			if sym.Block != a.block {
				a.notImpl(t.Pos, "a GOTO out of its block, to "+sym.Name)

				return nil
			}

			if sym.Subscripts != nil {
				a.report("ARRAYSCALAR", t.Pos, sym.Name)

				return nil
			}

			stmt.Label = sym.Name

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
		stmt.Label = c.Name

		return stmt
	}

	stmt.Var = v

	return stmt
}

// gotoElement is GOTO PART(e), PART a label array of the block.
func (a *analyzer) gotoElement(stmt *Goto, sym *Symbol, pos source.Pos, arg ast.Expr) Stmt {
	if sym.Block != a.block {
		a.notImpl(pos, "a GOTO out of its block, to "+sym.Name)

		return nil
	}

	index := a.toBinary(a.integer(a.expr(arg)))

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

	if s.End != nil {
		stmt.EndPos = s.End.Pos
	}

	for _, w := range s.Whens {
		when := &When{}

		for _, t := range w.Tests {
			test := a.test(t, "WHEN")
			ok = ok && test.Type().Kind != Invalid
			when.Tests = append(when.Tests, test)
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
