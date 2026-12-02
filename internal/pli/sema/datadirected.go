package sema

import (
	"maps"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// Data-directed transmission, GET DATA and PUT DATA (PHASE-134), govax's
// one extension from IBM's PL/I (Enterprise PL/I's Language Reference,
// chapter 12). In the stream each value travels with its variable's name,
// as an assignment: PUT DATA(A, S) writes
//
//	A= 3 S.X= 'ab' S.Y(1)= 2.5 S.Y(2)= 0;
//
// and GET DATA(A, S) reads such assignments, in any order, up to a
// semicolon, assigning each to the variable it names.
//
// Sema's part is the data list's items and the statement's name table.
// An item names a variable, with the name the stream will carry: a scalar,
// an array, or a structure, qualified as any reference may be, but never
// pointer-qualified (DATALOCATOR: P->X's name in the stream would be X's,
// which isn't how the program reached it). GET's items are never
// subscripted (DATASUBSCRIPT), since the input says which elements it
// assigns; PUT's may name one element (A(I), written with I's value) or
// be repetitive, ((A(I) DO I = 1 TO N)). Only computational values move
// (DATATYPE): arithmetic, CHARACTER, BIT, and PICTURE; a structure's other
// members are left out of it. IBM's restrictions on BASED and DEFINED
// variables hold (DATABASED, DATADEFINED).
//
// The name table is every element variable the statement may move, each
// a scalar, an array, or a structure's leaf, with its fully qualified
// name and how many subscripts its elements take (its inherited
// dimensions counted). GET DATA's code finds the name the input gives in
// it; PUT DATA's writes each one's name before its value.

// DataName is one entry of a GET or PUT DATA statement's name table.
type DataName struct {
	// Sym is the element variable: a scalar, an array, or a structure's
	// leaf (never a structure).
	Sym *Symbol

	// Name is its fully qualified name, as the stream carries it, in
	// capitals: IN.PRICE.RETAIL.
	Name string

	// Dims is how many subscripts one of its elements takes, inherited
	// dimensions counted: 0 for a scalar.
	Dims int

	// Locator is the pointer a BASED variable is reached through, its
	// declared one, as the item's reference has it; nil for any other.
	Locator Expr
}

// dataNames gathers a statement's name table, each variable once, in the
// order its items first name them.
type dataNames struct {
	list []*DataName
	seen map[*Symbol]bool
}

// add puts an element variable in the table, if it isn't there already.
func (n *dataNames) add(sym *Symbol, locator Expr) {
	if n.seen[sym] {
		return
	}

	n.seen[sym] = true

	dims := 0
	if sym.Array != nil {
		dims = len(sym.Array.Bounds)
	}

	n.list = append(n.list, &DataName{
		Sym: sym, Name: strings.ToUpper(sym.QualifiedName()), Dims: dims, Locator: locator,
	})
}

// dataOption analyzes a GET's or PUT's DATA option: each item of its data
// list, and the name table they make; with no list, the default list
// (defaultData).
func (a *analyzer) dataOption(stmt *Stream, o *ast.Option) bool {
	stmt.Mode = DataMode
	names := &dataNames{seen: map[*Symbol]bool{}}

	if o.Items == nil {
		a.defaultData(stmt, o.Pos, names)
		stmt.Names = names.list

		return true
	}

	ok := true

	for _, item := range o.Items {
		if e := a.dataDirectedItem(item, stmt.Get, names); e != nil {
			stmt.Items = append(stmt.Items, e)
		} else {
			ok = false
		}
	}

	stmt.Names = names.list

	return ok
}

// defaultData is a DATA option's default list (PHASE-134's A.6): "all
// computational variables that could be named in a data-directed
// statement", which govax takes as every variable whose name is known at
// the statement, its own block's and every containing block's, less those
// a name of an inner block hides; each as if the list had named it, and
// left out, silently, if it couldn't be named there (a constant, a
// READONLY variable for a GET, one of no computational type, a BASED
// variable with no declared pointer, a DEFINED one IBM's rules refuse).
// They are taken in the order declared, block by block, the outermost
// first. Structures' members aren't names of their own here: a structure
// brings its computational leaves. A parameter of a procedure with ENTRY
// statements is left out too, since the entry the procedure was called
// through may not have it (govax's choice).
func (a *analyzer) defaultData(stmt *Stream, pos source.Pos, names *dataNames) {
	seen := map[string]bool{}

	var blocks [][]*Symbol

	for b := a.block; b != nil; b = b.Parent {
		var own []*Symbol

		for _, sym := range b.Symbols {
			if seen[sym.Name] {
				continue
			}

			seen[sym.Name] = true

			if sym.Parameter && len(b.Entries) > 0 {
				continue
			}

			if sym.Class == Variable && (sym.Member == nil || sym.Member.Major == sym) && !sym.broken {
				own = append(own, sym)
			}
		}

		blocks = append(blocks, own)
	}

	for i := len(blocks) - 1; i >= 0; i-- {
		for _, sym := range blocks[i] {
			e := a.quietly(func() Expr {
				return a.dataDirectedItem(&ast.Name{Name: sym.Name, Pos: pos}, stmt.Get, names)
			})
			if e != nil {
				stmt.Items = append(stmt.Items, e)
			}
		}
	}
}

// quietly analyzes something whose messages nobody should see: it returns
// what f returns, or nil if f reported an error, and reports nothing (the
// messages, and the record of what was reported, as they were before).
func (a *analyzer) quietly(f func() Expr) Expr {
	messages, reported := a.messages, a.reported
	a.messages, a.reported = &diag.List{}, maps.Clone(reported)

	e := f()
	scratch := a.messages

	a.messages, a.reported = messages, reported

	if worst, any := scratch.Worst(); any && worst >= diag.Error {
		return nil
	}

	return e
}

// dataDirectedItem analyzes one item of a DATA list, adding the element
// variables it names to the name table: for a GET a variable as a whole,
// for a PUT perhaps one element of an array, or a repetitive item of
// them. It returns nil if the item was reported.
func (a *analyzer) dataDirectedItem(e ast.Expr, get bool, names *dataNames) Expr {
	switch e := e.(type) {
	case *ast.DataDo:
		if get {
			a.report("DATAREPEAT", e.Pos)

			return nil
		}

		return a.dataDo(e, func(item ast.Expr) Expr { return a.dataDirectedItem(item, get, names) })
	case *ast.Name, *ast.Qualified, *ast.Apply:
	case *ast.Locate:
		a.report("DATALOCATOR", e.Position())

		return nil
	default:
		a.report("DATAITEM", e.Position(), "an expression")

		return nil
	}

	subscripted, located := dataItemForm(e)

	switch {
	case located:
		a.report("DATALOCATOR", e.Position())

		return nil
	case subscripted && get:
		a.report("DATASUBSCRIPT", e.Position())

		return nil
	}

	var r Expr
	if get {
		r = a.target(e)
	} else {
		r = a.listItem(e)
	}

	if r == nil || r.Type().Kind == Invalid {
		return nil
	}

	sym := nodeOf(r)
	if sym == nil {
		a.report("DATAITEM", e.Position(), "a function's value or a constant")

		return nil
	}

	if _, isElem := r.(*Elem); subscripted && (!isElem || sym.IsStructure()) {
		a.report("DATAELEMENT", e.Position())

		return nil
	}

	if !a.dataStorageOK(sym, e) {
		return nil
	}

	leaves := computationalLeaves(sym)
	if len(leaves) == 0 {
		a.report("DATATYPE", e.Position(), sym.QualifiedName(), sym.Type.String())

		return nil
	}

	var locator Expr

	switch r := r.(type) {
	case *Ref:
		locator = r.Locator
	case *Elem:
		locator = r.Locator
	}

	for _, leaf := range leaves {
		names.add(leaf, locator)
	}

	return r
}

// dataItemForm reports whether a DATA item's reference has subscripts
// anywhere in it (A(I), S(2).X), and whether it is pointer-qualified
// anywhere (P->S.X).
func dataItemForm(e ast.Expr) (subscripted, located bool) {
	for {
		switch x := e.(type) {
		case *ast.Apply:
			subscripted = true
			e = x.Fn
		case *ast.Qualified:
			e = x.Base
		case *ast.Locate:
			return subscripted, true
		default:
			return subscripted, false
		}
	}
}

// computationalLeaves are the element variables a DATA item names: a
// scalar or array of a computational type itself; a structure's leaves of
// computational types (each UNION member among them), in the order
// declared. Its other leaves are left out (govax's choice: a structure
// holding a POINTER may still be written, its pointer not).
func computationalLeaves(sym *Symbol) []*Symbol {
	if !sym.IsStructure() {
		if computational(sym.Type) {
			return []*Symbol{sym}
		}

		return nil
	}

	var leaves []*Symbol

	for _, m := range sym.Member.Members {
		leaves = append(leaves, computationalLeaves(m)...)
	}

	return leaves
}

// dataStorageOK checks IBM's restrictions on a DATA item's storage (its
// major structure's, for a member): a DEFINED variable must be a
// character string or picture defined on a whole variable, at a constant
// POSITION if it has one (DATADEFINED); a BASED variable must be reached
// through its declared pointer, by a chain that ends in a variable neither
// BASED nor DEFINED, and not through an OFFSET (DATABASED). The
// declaration's base and locator were analyzed when the item's reference
// was (locate).
func (a *analyzer) dataStorageOK(sym *Symbol, e ast.Expr) bool {
	major := sym
	if sym.Member != nil {
		major = sym.Member.Major
	}

	switch major.Home() {
	case DefinedHome:
		_, onElement := major.Defined.(*Elem)
		_, onWhole := major.Defined.(*Ref)

		position := major.Position == nil
		if !position {
			_, position = intConst(major.Position)
		}

		textual := true

		for _, leaf := range computationalLeaves(sym) {
			textual = textual && (leaf.Type.Kind == Character || leaf.Type.Kind == Picture)
		}

		if onElement || !onWhole || !position || !textual {
			a.report("DATADEFINED", e.Position(), major.Name)

			return false
		}
	case BasedHome:
		if !pointerChain(major, 0) {
			a.report("DATABASED", e.Position(), major.Name)

			return false
		}
	}

	return true
}

// pointerChain reports whether a BASED variable's declared locator is a
// POINTER found in a variable that is neither DEFINED nor (unless it, in
// turn, passes) BASED. depth stops a declaration that leads back to itself.
func pointerChain(major *Symbol, depth int) bool {
	q := major.locator
	if q == nil || q.Type().Kind != PointerValue || depth > 16 {
		return false
	}

	p := nodeOf(q)
	if p == nil {
		return false
	}

	if p.Member != nil {
		p = p.Member.Major
	}

	switch p.Home() {
	case DefinedHome:
		return false
	case BasedHome:
		return pointerChain(p, depth+1)
	}

	return true
}
