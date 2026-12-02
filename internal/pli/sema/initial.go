package sema

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// INITIAL (the 1983 manual's 11.1.5, 10.1.3, 10.2.1; PHASE-121's A.7).
//
// A variable's INITIAL list gives its elements values in row-major order
// (a scalar is one element): each item a value, perhaps after an
// iteration factor saying how many successive elements take it, or * for
// elements left as they are:
//
//	DECLARE TABLE(3, 4) FIXED INITIAL((4) 0, 1, 2, (2) *, (4) 9);
//
// gives TABLE's first row zeros, then 1 and 2, skips two elements, and
// gives the last row nines. An item's factors (there may be several, as
// (2)(3)0, which gives six elements 0) are multiplied out here.
//
// Each item is analyzed once, its value converted to the variable's type
// as an assignment would convert it. A STATIC variable's items must be
// constants, with constant factors; an AUTOMATIC one's may be any scalar
// expression, and its factors too, which the block's entry code computes
// at each activation. Neither may use a variable or function of the
// variable's own block other than a parameter (11.1.5): at activation they
// haven't values yet. A list giving more values than the variable has
// elements is an error when its factors are constants; when one isn't,
// the entry code stops at the last element (VAX-11 PL/I's compiler "does
// not check ... until run time", 10.1.3; govax stops quietly, unconfirmed).

// InitItem is one item of a variable's INITIAL list, analyzed: a value for
// a run of successive elements.
type InitItem struct {
	Pos source.Pos

	// Count is how many successive elements the item gives its value: the
	// product of its iteration factors that are constants, 1 if none is
	// written.
	Count int64

	// Factors are the item's iteration factors that aren't constants,
	// FIXED BINARY values the entry code computes, each multiplying Count;
	// nil when every factor is a constant.
	Factors []Expr

	// Value is the value, converted to the variable's type (its elements');
	// nil for *, which leaves the elements as they are.
	Value Expr
}

// InitialText is an analyzed INITIAL list as the dump writes it: (3) 0,
// *, 'A', (N*2) 1.
func InitialText(items []*InitItem) string {
	parts := make([]string, len(items))

	for i, item := range items {
		var factors []string

		if item.Count != 1 || item.Factors != nil {
			factors = append(factors, fmt.Sprint(item.Count))
		}

		for _, f := range item.Factors {
			factors = append(factors, Expression(f))
		}

		text := "*"
		if item.Value != nil {
			text = Expression(item.Value)
		}

		if factors != nil {
			text = "(" + strings.Join(factors, "*") + ") " + text
		}

		parts[i] = text
	}

	return strings.Join(parts, ", ")
}

// initial reads a variable's INITIAL list, in the variable's block, once
// every declaration has been read. A list reported wrong leaves the
// variable without one.
func (a *analyzer) initial(sym *Symbol, attr *ast.Attr) {
	a.initialOf = sym
	defer func() { a.initialOf = nil }()

	// A member of a STATIC structure is STATIC: its home is the
	// structure's.
	static := sym.Home() != FrameHome
	elements := int64(1)

	if sym.Array != nil {
		elements = sym.Array.Count
	}

	var (
		items []*InitItem
		total int64
		known = true
		ok    = true
	)

	for _, written := range attr.Initial {
		item, good := a.initItem(sym, written, static)
		if !good {
			ok = false

			continue
		}

		items = append(items, item)

		if item.Factors != nil {
			known = false
		}

		total += item.Count
	}

	// An array whose bounds are computed takes what its count allows when
	// the program runs, an excess dropped.
	runTime := sym.Array != nil && sym.Array.Dynamic

	switch {
	case !ok:
		return
	case runTime:
	case known && total > elements && sym.Array == nil:
		a.report("TOOMANYINIT", attr.Pos, sym.QualifiedName(), total)

		return
	case known && total > elements:
		a.report("INITCOUNT", attr.Pos, sym.QualifiedName(), elements, total)

		return
	}

	sym.Initial = items
}

// initItem analyzes one item of a list: its factors multiplied out, and its
// value converted to the variable's type. It reports whether the item was
// right.
func (a *analyzer) initItem(sym *Symbol, written *ast.InitItem, static bool) (*InitItem, bool) {
	item := &InitItem{Pos: written.Pos, Count: 1}
	ok := true

	// (2)(3)0 is an item whose Inner is (3)0.
	for written.Factor != nil {
		factor := a.factor(written.Factor, static)

		switch f := factor.(type) {
		case nil:
			ok = false
		case *Const:
			item.Count *= f.Value.Int64()
		default:
			item.Factors = append(item.Factors, f)
		}

		if written.Inner == nil {
			break
		}

		written = written.Inner
	}

	// Many elements of a constant count are an error of the list's, which
	// the caller reports; a count past any array's is reported here.
	if item.Count > 1<<31 {
		a.report("INITCOUNT", written.Pos, sym.QualifiedName(), elementsOf(sym), item.Count)

		ok = false
	}

	if written.Star {
		return item, ok
	}

	value := a.expr(written.Value)
	if value.Type().Kind == Invalid {
		return item, false
	}

	converted, good := a.convertTo(value, sym.Type, written.Value.Position(), "INITCVT")
	if !good {
		return item, false
	}

	_, isConst := converted.(*Const)
	if p, ok := converted.(*Pair); ok {
		isConst = isConstPair(p) // a complex constant
	}

	if static && !isConst && !sameValueSymbol(converted, sym.Type) {
		a.report("INITSTATIC", written.Value.Position(), sym.QualifiedName(), "value")

		return item, false
	}

	item.Value = converted

	return item, ok
}

// sameValueSymbol reports whether a STATIC variable's INITIAL value is a
// VALUE global symbol of the variable's own type, which the linker gives
// its value: "A variable declared with the VALUE attribute can be specified
// as a value to initialize another variable; it must have the same data
// type" (the User's Guide's 15.2.2).
func sameValueSymbol(e Expr, t Type) bool {
	r, ok := e.(*Ref)

	return ok && r.Sym.Home() == ValueHome && r.Sym.Type == t
}

// elementsOf is how many elements a variable has, 1 for a scalar.
func elementsOf(sym *Symbol) int64 {
	if sym.Array != nil {
		return sym.Array.Count
	}

	return 1
}

// factor analyzes an iteration factor: a nonnegative integer, a constant
// for a STATIC variable. It returns a FIXED BINARY value, a Const when it
// is a constant, or nil when it was reported.
func (a *analyzer) factor(e ast.Expr, static bool) Expr {
	value := a.integer(a.expr(e))
	t := value.Type()

	switch {
	case t.Kind == Invalid:
		return nil
	case !t.IsInteger():
		a.notImpl(e.Position(), "a "+t.String()+" iteration factor")

		return nil
	}

	value = a.toBinary(value)
	if value.Type().Kind == Invalid {
		return nil
	}

	c, isConst := value.(*Const)

	switch {
	case isConst && c.Value.Sign() < 0:
		a.report("INITFACTOR", c.Pos, c.Value.String())

		return nil
	case !isConst && static:
		a.report("INITSTATIC", e.Position(), a.initialOf.QualifiedName(), "iteration factor")

		return nil
	}

	return value
}

// initialUse checks a name an INITIAL list uses (11.1.5: "Variables and
// functions (except for parameters) occurring in an initial element must
// not be declared in the same block as the variable being initialized").
// One that is reported comes back broken, so nothing more is said of it.
// Outside an INITIAL list it returns the symbol as it is.
func (a *analyzer) initialUse(sym *Symbol, pos source.Pos) *Symbol {
	of := a.initialOf

	switch {
	case of == nil || sym.Parameter || sym.broken:
		return sym
	case sym.Class != Variable && sym.Class != Entry:
		return sym
	case sym.Block != of.Block:
		return sym
	}

	a.report("INITLOCAL", pos, sym.QualifiedName(), of.QualifiedName())

	return ambiguousSym(sym.Name)
}

// externalOf is the external procedure a block is in (the block itself for
// one), where a name used undeclared there is declared (11.1.1); the file
// block for the file block.
func externalOf(b *Block) *Block {
	for b.Kind != FileBlock && b.Parent.Kind != FileBlock {
		b = b.Parent
	}

	return b
}
