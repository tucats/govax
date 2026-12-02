package sema

import (
	"slices"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// References to variables (10.1.2, 10.2.3, 10.2.4).
//
// A reference is a name, or names joined by periods, each perhaps followed
// by subscripts: STATE(10).CAPITAL.NAME, STATE.CAPITAL(10).NAME, and
// STATE.CAPITAL.NAME(10) are one element (10.2.4). The parser makes such a
// reference a tree of ast.Qualified and ast.Apply nodes; flatten lays it out
// as a list of names, and the subscripts are taken in the order written,
// wherever they stand. The names find the variable (Block.Resolve), and the
// subscripts, as many as it has dimensions, inherited ones first, its
// element.

// refPart is one name of a reference with the subscripts written after
// it; lists counts their lists, since A(1)(2) is no PL/I reference.
type refPart struct {
	name  string
	pos   source.Pos
	args  []ast.Expr
	lists int
}

// flatten lays a reference out as its names: false if it isn't one of
// names, periods, and subscripts (a pointer-qualified reference is Phase
// 126's).
func flatten(e ast.Expr) ([]refPart, bool) {
	switch e := e.(type) {
	case *ast.Name:
		return []refPart{{name: e.Name, pos: e.Pos}}, true
	case *ast.Apply:
		parts, ok := flatten(e.Fn)
		if !ok {
			return nil, false
		}

		last := &parts[len(parts)-1]
		last.args = append(last.args, e.Args...)
		last.lists++

		return parts, true
	case *ast.Qualified:
		parts, ok := flatten(e.Base)
		if !ok {
			return nil, false
		}

		return append(parts, refPart{name: e.Field, pos: e.FieldPos}), true
	}

	return nil, false
}

// partNames are a reference's names in order.
func partNames(parts []refPart) []string {
	names := make([]string, len(parts))

	for i, p := range parts {
		names[i] = p.name
	}

	return names
}

// Resolve returns the variable a reference's names mean in the block
// (10.2.3): searching the block, then each around it, the first that
// declares a name the reference may mean. A name a reference may mean is
// one whose qualified name ends with the reference's last name and has its
// other names in order, perhaps with others between them (STATE.FLOWER for
// STATE.SYMBOLS.FLOWER). A block's own name (a scalar, an array, a major
// structure) is the complete qualification of a reference of one name, and
// wins over its members; a member whose qualified name is the whole
// reference wins over members it only partly qualifies. If no single name
// is left, the reference is ambiguous, and Resolve returns the names it may
// mean; nil, nil if no block declares any.
func (b *Block) Resolve(path []string) (*Symbol, []*Symbol) {
	last := path[len(path)-1]

	for in := b; in != nil; in = in.Parent {
		if len(path) == 1 {
			if sym := in.names[last]; sym != nil {
				return sym, nil
			}
		}

		var found, complete []*Symbol

		for _, m := range in.members[last] {
			match, whole := qualifies(m, path)
			if !match {
				continue
			}

			found = append(found, m)

			if whole {
				complete = append(complete, m)
			}
		}

		switch {
		case len(complete) == 1:
			return complete[0], nil
		case len(found) == 1:
			return found[0], nil
		case len(found) > 1:
			return nil, found
		}
	}

	return nil, nil
}

// qualifies reports whether a member may be what a reference's names mean,
// and whether they are its whole qualified name.
func qualifies(m *Symbol, path []string) (match, whole bool) {
	names := m.Path()

	if names[len(names)-1] != path[len(path)-1] {
		return false, false
	}

	i := 0

	for _, n := range names[:len(names)-1] {
		if i < len(path)-1 && n == path[i] {
			i++
		}
	}

	match = i == len(path)-1

	return match, match && len(names) == len(path)
}

// ambiguousSym stands for a name reported AMBIGUOUS: broken, so nothing
// more is said of it.
func ambiguousSym(name string) *Symbol {
	return &Symbol{Name: name, Class: Variable, broken: true, Type: invalid}
}

// resolve finds the variable a reference's names mean, reporting an
// ambiguous one; nil if no block declares one.
func (a *analyzer) resolve(path []string, pos source.Pos) *Symbol {
	sym, ambiguous := a.block.Resolve(path)
	if ambiguous != nil {
		a.report("AMBIGUOUS", pos, strings.Join(path, "."),
			ambiguous[0].QualifiedName(), ambiguous[1].QualifiedName())

		return ambiguousSym(path[len(path)-1])
	}

	if sym != nil {
		kind := RefUsed
		if a.assigning {
			kind, a.assigning = RefAssigned, false
		}

		sym.note(pos, kind)

		// A qualified reference, POINT.X, mentions the structures it
		// names too.
		if len(path) > 1 && sym.Member != nil {
			for up := sym.Member.Parent; up != nil; up = up.Member.Parent {
				if slices.Contains(path[:len(path)-1], up.Name) {
					up.note(pos, RefUsed)
				}
			}
		}

		a.upLevel(sym)

		return a.initialUse(sym, pos)
	}

	return nil
}

// RefKind is what a reference does to a name, for the cross reference.
type RefKind int

// The kinds of reference.
const (
	// RefUsed is a reference that reads the name, or calls or goes to it.
	RefUsed RefKind = iota

	// RefAssigned is a reference as a target: an assignment's, a DO's
	// control variable, a GET's, a SET option's, and the like.
	RefAssigned
)

// Mention is one reference to a name: where it is (its line nil if it
// came from no line of the source) and what it did.
type Mention struct {
	Pos  source.Pos
	Kind RefKind
}

// note records a reference to the symbol at pos. Some references are
// resolved twice (a CALL's entry, to judge it and then to call it): one
// at a place already noted is noted once, as an assignment if either was.
func (s *Symbol) note(pos source.Pos, kind RefKind) {
	if pos.Line == nil {
		return
	}

	for i, m := range s.Mentions {
		if m.Pos == pos {
			s.Mentions[i].Kind = max(m.Kind, kind)

			return
		}
	}

	s.Mentions = append(s.Mentions, Mention{Pos: pos, Kind: kind})
}

// ref types a reference that may be a whole aggregate: a variable (a whole
// array or structure as well as a scalar), an element, or, for a name
// with arguments that isn't a variable, a function or built-in's reference
// (apply). expr then insists on a scalar.
func (a *analyzer) ref(e ast.Expr) Expr {
	if l, ok := e.(*ast.Locate); ok {
		return a.locateRef(l, nil)
	}

	return a.locate(a.refRaw(e), nil)
}

// refRaw is ref's work, a based variable's reference not yet given its
// locator.
func (a *analyzer) refRaw(e ast.Expr) Expr {
	switch e := e.(type) {
	case *ast.Name:
		return a.name(e)
	case *ast.Apply:
		if _, isName := e.Fn.(*ast.Name); isName {
			return a.apply(e)
		}

		if inner, ok := e.Fn.(*ast.Apply); ok {
			// F(I)(...): an element of an array of entry variables,
			// invoked.
			if name, isName := inner.Fn.(*ast.Name); isName {
				if sym := a.find(name); isEntryArray(sym) {
					callee, ok := a.entryElement(sym, inner)
					if !ok {
						return &broken{pos: e.Position()}
					}

					return a.invoke(callee, name, e.Args, e.Position())
				}
			}
		}

		return a.qualified(e)
	case *ast.Qualified:
		return a.qualified(e)
	}

	return a.expr(e)
}

// qualified types a reference of several names, perhaps with subscripts:
// a structure member, or its element.
func (a *analyzer) qualified(e ast.Expr) Expr {
	parts, ok := flatten(e)
	if !ok {
		a.notImpl(e.Position(), "a pointer-qualified reference (->)")

		return &broken{pos: e.Position()}
	}

	path := partNames(parts)

	sym := a.resolve(path, parts[0].pos)
	if sym == nil {
		a.report("NOMEMBER", parts[0].pos, strings.Join(path, "."))

		for _, p := range parts {
			for _, arg := range p.args {
				a.expr(arg)
			}
		}

		return &broken{pos: parts[0].pos}
	}

	return a.variableRef(sym, parts)
}

// variableRef types a reference to a variable once its names have found
// it: the whole variable with no subscripts, else an element, which takes
// a subscript for each dimension, inherited ones too (10.2.4.1).
func (a *analyzer) variableRef(sym *Symbol, parts []refPart) Expr {
	pos := parts[0].pos

	var subs []ast.Expr

	for _, p := range parts {
		subs = append(subs, p.args...)

		if p.lists > 1 && !sym.broken {
			a.report("SUBLISTS", p.pos, p.name)

			sym = ambiguousSym(sym.Name)
		}
	}

	switch {
	case sym.broken:
		for _, arg := range subs {
			a.expr(arg)
		}

		return &broken{pos: pos}
	case len(subs) == 0 && hasArgs(parts):
		// X(), with no subscripts at all: no reference to a variable.
		a.report("SUBSCRIPTS", pos, sym.QualifiedName(), dimensions(sym), 0)

		return &broken{pos: pos}
	case len(subs) == 0:
		return &Ref{Sym: sym, Pos: pos}
	case sym.Array == nil:
		a.report("NOTARRAY", pos, sym.QualifiedName())

		for _, arg := range subs {
			a.expr(arg)
		}

		return &broken{pos: pos}
	}

	return a.element(sym, subs, pos)
}

// hasArgs reports whether any name of a reference has a list after it.
func hasArgs(parts []refPart) bool {
	for _, p := range parts {
		if p.lists > 0 {
			return true
		}
	}

	return false
}

// dimensions is how many dimensions a variable has, inherited ones too.
func dimensions(sym *Symbol) int {
	if sym.Array == nil {
		return 0
	}

	return len(sym.Array.Bounds)
}

// scalar insists that a reference be a scalar value: a whole array or
// structure stands only where aggregate reads one (10.1.4: arithmetic
// "cannot have arrays as operands"; 10.2.3).
func (a *analyzer) scalar(e Expr) Expr {
	switch {
	case isWhole(e) && a.arrayCtx != nil:
		// In an array expression, the element at the loop's indices.
		if elem, ok := a.arrayElement(e.(*Ref)); ok {
			return elem
		}
	case isWhole(e):
		a.report("ARRAYSCALAR", e.Position(), e.(*Ref).Sym.QualifiedName())
	case e.Type().Kind == Structure:
		a.report("STRUCTSCALAR", e.Position(), refName(e))
	default:
		return e
	}

	return &broken{pos: e.Position()}
}

// refName is a reference's variable's name, for messages.
func refName(e Expr) string {
	switch e := e.(type) {
	case *Ref:
		return e.Sym.QualifiedName()
	case *Elem:
		return e.Sym.QualifiedName()
	}

	return "?"
}

// isAggregate reports whether an expression is a whole array or a
// structure (perhaps one element of an array of structures).
func isAggregate(e Expr) bool {
	return isWhole(e) || e.Type().Kind == Structure
}

// nodeOf is the variable an aggregate reference names.
func nodeOf(e Expr) *Symbol {
	switch e := e.(type) {
	case *Ref:
		return e.Sym
	case *Elem:
		return e.Sym
	}

	return nil
}

// unconnected reports whether a reference is an unconnected array, a whole
// member of an array of structures (10.2.4.2).
func unconnected(e Expr) bool {
	r, ok := e.(*Ref)

	return ok && inherits(r.Sym)
}

// aggregateBroken reports whether an aggregate has a member the subset
// can't compile (already reported): it can't be used whole.
func aggregateBroken(e Expr) bool {
	node := nodeOf(e)
	if node == nil || !node.IsStructure() {
		return false
	}

	bad := false

	eachBase(node, func(m *Symbol) {
		bad = bad || m.broken
	})

	return bad
}

// sameAggregate reports whether one aggregate can be assigned to another:
// arrays of the same type and bounds (10.1.4), or structures "identical in
// size and structure" (10.2.3), perhaps arrays of them of the same bounds.
func sameAggregate(x, y Expr) bool {
	if x.Type().Kind != Structure || y.Type().Kind != Structure {
		return isWhole(x) && isWhole(y) && sameArray(nodeOf(x), nodeOf(y))
	}

	if isWhole(x) != isWhole(y) {
		return false
	}

	if isWhole(x) && !sameBounds(nodeOf(x).Array, nodeOf(y).Array) {
		return false
	}

	return shapeKey(nodeOf(x)) == shapeKey(nodeOf(y))
}

// AggregateSize is how many bytes an aggregate reference takes: a whole
// connected array's every element, or one structure.
func AggregateSize(e Expr) int {
	if r, ok := e.(*Ref); ok {
		return r.Sym.Size()
	}

	return e.Type().Size()
}
