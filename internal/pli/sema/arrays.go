package sema

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// Arrays (PHASE-121's A.6; the 1983 manual's 10.1).
//
// A declaration's bounds are completed with its set (completeBounds): each
// dimension's lower bound 1 if not written, each bound an integer constant
// or, where the storage class allows (10.1.1), an expression the program
// computes, or * for a parameter or a descriptor. A variable whose bounds
// are all constants gets its Array (newArray): the bounds, the strides, and
// the virtual origin, from which an element's place is one multiply and add
// per subscript.
//
// Storage is row-major (10.1.5): the rightmost subscript varies fastest. In
// A(2:4, 0:9) FIXED BINARY(15), each element takes 2 bytes, so the second
// dimension's stride is 2 and the first's 10 × 2 = 20; element (I, J) is at
// (I − 2) × 20 + (J − 0) × 2 bytes from the array's start, which is
// I × 20 + J × 2 − 40: the virtual origin, −40, is where element (0, 0)
// would be.

// MaxDimensions is the most dimensions an array can have (10.1.1).
const MaxDimensions = 8

// maxVariable is the most bytes a variable can take: its size and every
// displacement within it must fit a longword.
const maxVariable = 1<<31 - 1

// Bound is one completed dimension of an array: its lower and upper bounds,
// constants unless LowerExpr or UpperExpr is set, an expression the program
// computes (Phase 125's); or * (Star) for a parameter or a descriptor,
// which takes its argument's bounds.
type Bound struct {
	Lower, Upper         int64
	LowerExpr, UpperExpr ast.Expr
	Star                 bool
}

// Array is how a variable's elements are laid out: its bounds (each a
// constant), each dimension's stride in bytes, the virtual origin, and the
// count of elements. An element's offset from the array's start is Origin
// plus each subscript times its dimension's stride.
//
// An array of unaligned bit strings is packed, each element at the bit
// after the one before (8.4.3: "only as many bits as are needed"), as is a
// member of an array of structures of nothing but unaligned bit strings:
// then Bits is set, and the strides and origin count bits, not bytes.
//
// A parameter (or an ENTRY's parameter descriptor) with * bounds, X(*),
// has Star set and no strides, origin, or count: its bounds and its
// elements' places are its argument's, which a class A descriptor gives
// when the program runs (docs/planning/PHASE-130 - PLI and VMS.md, A.11).
//
// An AUTOMATIC array whose bounds are expressions (10.1.1: "the extents of
// automatic data are evaluated at block entry") has Dynamic set: its first
// Computed dimensions are its own, or, for a member of an array of
// structures, its major structure's, and their bounds, strides, and count
// are found when its block starts, in the class A descriptor its block
// keeps for it (Lower and Upper are the major's bound expressions, each a
// FIXED BINARY(31) value, set on the major's Array alone). Any dimensions
// after them are a member's own, of constant bounds, with their strides
// and their share of the origin in Strides and Origin. A whole such array
// is its elements, one after another, from the first.
//
// Owner is the name whose own dimensions the computed ones are: the array
// itself, or the major structure of an array of structures, or, in a
// BASED structure, a member array whose bounds are REFER'd (10.2.2.2), for
// that member and the members in it. Lower and Upper are set on the
// owner's Array alone. A BASED array's bounds (AtReference) aren't kept
// anywhere: they are evaluated at ALLOCATE and again at every reference
// (9.5.3), and a REFER'd bound is its object's value at the reference,
// through the same locator (Objects, the object member for each REFER'd
// upper bound, nil for one that isn't).
type Array struct {
	Bounds  []Bound
	Strides []int64
	Origin  int64
	Count   int64
	Bits    bool
	Star    bool

	Dynamic      bool
	Computed     int
	Owner        *Symbol
	AtReference  bool
	Lower, Upper []Expr
	Objects      []*Symbol
}

// Described reports whether an array's bounds are found when the program
// runs, in a class A descriptor: its argument's (*) or its own (Dynamic).
func (arr *Array) Described() bool {
	return arr.Star || arr.Dynamic
}

// ConstantDim reports whether dimension i's bounds are constants: none of
// a parameter's with * bounds, but its members' own; none of the first
// Computed of an array whose bounds are computed, the rest.
func (arr *Array) ConstantDim(i int) bool {
	if arr.Owner != nil {
		return i >= arr.Computed
	}

	return !arr.Star && !arr.Dynamic
}

// newArray lays out an array of elements of size bytes with constant
// bounds: the rightmost dimension's stride is the element's size, each
// one to its left the stride to its right times that dimension's extent.
func newArray(bounds []Bound, size int64) *Array {
	arr := &Array{Bounds: bounds, Strides: make([]int64, len(bounds)), Count: 1}

	stride := size
	for i := len(bounds) - 1; i >= 0; i-- {
		arr.Strides[i] = stride
		arr.Origin -= bounds[i].Lower * stride

		extent := bounds[i].Upper - bounds[i].Lower + 1
		stride *= extent
		arr.Count *= extent
	}

	return arr
}

// Extent is how many elements dimension i has.
func (arr *Array) Extent(i int) int64 {
	return arr.Bounds[i].Upper - arr.Bounds[i].Lower + 1
}

// String is the array's bounds as PL/I writes them, lower bounds written
// out: (1:10, 0:4).
func (arr *Array) String() string {
	return boundsText(arr.Bounds)
}

// boundsText is completed bounds in parentheses: (1:10, *, 1:N).
func boundsText(bounds []Bound) string {
	parts := make([]string, len(bounds))

	for i, b := range bounds {
		lower, upper := fmt.Sprint(b.Lower), fmt.Sprint(b.Upper)

		if b.LowerExpr != nil {
			lower = ast.Expression(b.LowerExpr)
		}

		if b.UpperExpr != nil {
			upper = ast.Expression(b.UpperExpr)
		}

		parts[i] = lower + ":" + upper
		if b.Star {
			parts[i] = "*"
		}
	}

	return "(" + strings.Join(parts, ", ") + ")"
}

// sameBounds reports whether two arrays have the same bounds, dimension by
// dimension (10.1.4's "identical ... dimensions").
func sameBounds(x, y *Array) bool {
	if len(x.Bounds) != len(y.Bounds) {
		return false
	}

	for i := range x.Bounds {
		if x.Bounds[i].Lower != y.Bounds[i].Lower || x.Bounds[i].Upper != y.Bounds[i].Upper {
			return false
		}
	}

	return true
}

// completeBounds completes a set's dimensions (10.1.1), once its storage
// class is known: at most 8; * only in a parameter or a descriptor, and
// then in every dimension; each bound an integer, the lower 1 if not
// written and no greater than the upper; a bound that isn't constant only
// where the storage class allows one, which marks the set RunTimeBounds.
func (a *analyzer) completeBounds(who string, c *Attributes, where place) {
	if c.Dims == nil {
		return
	}

	if n := len(c.Dims); n > MaxDimensions {
		a.report("TOOMANYDIMS", c.word(fieldDimension).Pos, who, n)

		c.Broken = true

		return
	}

	stars := 0

	for _, b := range c.Dims {
		if b.Star {
			stars++
		}
	}

	switch {
	case stars > 0 && where != asParameter && !where.isDescriptor():
		a.report("STARBOUNDS", c.word(fieldDimension).Pos, who)

		c.Broken = true

		return
	case stars > 0 && stars < len(c.Dims):
		a.report("STARALL", c.word(fieldDimension).Pos, who)

		c.Broken = true

		return
	}

	c.Bounds = make([]Bound, len(c.Dims))

	for i, b := range c.Dims {
		if b.Star {
			c.Bounds[i].Star = true

			continue
		}

		lower, lowerOK := a.bound(who, c, b.Lower, 1)
		upper, upperOK := a.bound(who, c, b.Upper, 0)

		if !lowerOK || !upperOK {
			c.Broken = true

			continue
		}

		c.Bounds[i] = Bound{Lower: lower, Upper: upper}

		if b.Lower != nil && !isConstantBound(b.Lower) {
			c.Bounds[i].LowerExpr = b.Lower
		}

		if !isConstantBound(b.Upper) {
			c.Bounds[i].UpperExpr = b.Upper
		}

		if c.Bounds[i].LowerExpr != nil || c.Bounds[i].UpperExpr != nil {
			c.RunTimeBounds = true
		} else if lower > upper {
			// 10.1.1 says "less than", but (5:5) is one element: read as
			// "no greater than" (unconfirmed).
			a.report("BOUNDORDER", c.word(fieldDimension).Pos, i+1, who, lower, upper)

			c.Broken = true
		}
	}

	if c.RunTimeBounds {
		a.boundsAllowed(who, c, where)
	}
}

// bound is one bound's value: def if it isn't written, a constant's value,
// or 0 for an expression the program computes. ok is false if the bound
// was reported: a constant that isn't an integer, or * in a bound pair.
func (a *analyzer) bound(who string, c *Attributes, e ast.Expr, def int64) (int64, bool) {
	switch e := e.(type) {
	case nil:
		return def, true
	case *ast.BadExpr:
		return 0, false
	case *ast.Star:
		a.report("STARALL", e.Pos, who)

		return 0, false
	}

	if n, ok := integerConstant(e); ok {
		return n, true
	}

	if notInteger(e) {
		a.report("BADBOUND", e.Position(), who)

		return 0, false
	}

	return 0, true
}

// isConstantBound reports whether a bound is an integer constant
// expression.
func isConstantBound(e ast.Expr) bool {
	_, ok := integerConstant(e)

	return ok
}

// notInteger reports whether a bound is plainly not an integer: a string,
// a bit string, a number with a fraction, or a floating one. An expression
// with names in it is judged when the program runs.
func notInteger(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.String, *ast.BitString:
		return true
	case *ast.Number:
		return e.Token.Kind != lex.Number || e.Token.Scale != 0
	case *ast.Prefix:
		return notInteger(e.Operand)
	}

	return false
}

// boundsAllowed checks that a set whose bounds aren't all constants has a
// storage class that allows them (10.1.1): not STATIC, whose bounds are
// restricted integer expressions, and not a parameter or a descriptor,
// whose are constants or *.
func (a *analyzer) boundsAllowed(who string, c *Attributes, where place) {
	pos := c.word(fieldDimension).Pos

	switch {
	case where == asParameter:
		a.report("BOUNDCONST", pos, who, "integer constants or *", "a parameter")
	case where.isDescriptor():
		a.report("BOUNDCONST", pos, who, "integer constants or *", "a descriptor")
	case c.Storage == StaticStorage:
		if divides(c.Dims) {
			a.notImpl(pos, "DIVIDE in a STATIC array's bounds")
		} else {
			a.report("BOUNDCONST", pos, who, "integer constants", "STATIC")
		}
	default:
		return
	}

	c.Broken = true
}

// divides reports whether a bound uses DIVIDE, which a restricted integer
// expression may (10.1.1) and which this phase doesn't fold.
func divides(dims []*ast.Bound) bool {
	found := false

	for _, b := range dims {
		for _, e := range []ast.Expr{b.Lower, b.Upper} {
			walkExpr(e, func(x ast.Expr) {
				if apply, ok := x.(*ast.Apply); ok {
					if name, ok := apply.Fn.(*ast.Name); ok && name.Name == "DIVIDE" {
						found = true
					}
				}
			})
		}
	}

	return found
}

// boundsLocal checks an AUTOMATIC or DEFINED array's bounds that aren't
// constants: they may not use a variable or function declared in the
// array's own block, other than its parameters (10.1.1), since the
// block's storage is made before any of its variables has a value.
func (a *analyzer) boundsLocal(sym *Symbol) {
	set := sym.Attributes
	if set.Storage != AutomaticStorage && set.Storage != DefinedStorage {
		return
	}

	for _, b := range set.Bounds {
		for _, e := range []ast.Expr{b.LowerExpr, b.UpperExpr} {
			walkExpr(e, func(x ast.Expr) {
				name := nameOf(x)
				if name == nil || set.Broken {
					return
				}

				if other := sym.Block.Lookup(name.Name); other != nil && !other.Parameter &&
					(other.Class == Variable || other.Class == Entry) {
					a.report("BOUNDLOCAL", name.Pos, sym.Name, name.Name)

					set.Broken = true
				}
			})
		}
	}
}

// nameOf is the name an expression is, or applies arguments to; nil if
// it is neither.
func nameOf(e ast.Expr) *ast.Name {
	switch e := e.(type) {
	case *ast.Name:
		return e
	case *ast.Apply:
		if name, ok := e.Fn.(*ast.Name); ok {
			return name
		}
	}

	return nil
}

// layoutArray gives a variable with constant bounds its Array, once its
// element type is known; a variable too large for a longword's
// displacements is reported.
func (a *analyzer) layoutArray(sym *Symbol, set *Attributes) {
	size := int64(sym.Type.Size())
	packed := sym.Type.Kind == Bit && !set.Aligned

	if packed {
		size = int64(sym.Type.Length)
	}

	arr := newArray(set.Bounds, size)
	arr.Bits = packed

	// The count in big integers: eight dimensions of a million elements
	// each overflow an int64.
	total := big.NewInt(size)

	for i := range arr.Bounds {
		total.Mul(total, big.NewInt(arr.Extent(i)))
	}

	if packed {
		total.Add(total, big.NewInt(7))
		total.Div(total, big.NewInt(8))
	}

	if total.Cmp(big.NewInt(maxVariable)) > 0 {
		a.report("ARRAYBIG", sym.Pos, sym.Name, total.String())

		sym.broken = true
		sym.Type = invalid

		return
	}

	sym.Array = arr
}

// element types a subscripted reference to an array: as many subscripts
// as it has dimensions (a structure member's inherited ones first), each an
// integer value (10.1.2), a constant one within its dimension's bounds. *
// as a subscript, IBM's cross section, is no part of VAX-11 PL/I.
func (a *analyzer) element(sym *Symbol, subs []ast.Expr, pos source.Pos) Expr {
	arr := sym.Array

	if len(subs) != len(arr.Bounds) {
		a.report("SUBSCRIPTS", pos, sym.QualifiedName(), len(arr.Bounds), len(subs))

		return &broken{pos: pos}
	}

	elem := &Elem{Sym: sym, Pos: pos}
	a.boundsReached(sym)
	ok := true

	for i, arg := range subs {
		if star, isStar := arg.(*ast.Star); isStar {
			a.report("LEFTOUT", star.Pos, "an array cross section, with * as a subscript,")

			ok = false

			continue
		}

		value := a.integer(a.expr(arg))
		t := value.Type()

		switch {
		case t.Kind == Invalid:
			ok = false

			continue
		case !t.IsInteger():
			a.notImpl(arg.Position(), "a "+t.String()+" subscript")

			ok = false

			continue
		}

		if c, isConst := value.(*Const); isConst && arr.ConstantDim(i) {
			b := arr.Bounds[i]
			if !c.Value.IsInt64() || c.Value.Int64() < b.Lower || c.Value.Int64() > b.Upper {
				a.report("SUBRANGE", c.Pos, c.Value.String(), i+1, sym.QualifiedName(), b.Lower, b.Upper)

				ok = false

				continue
			}
		}

		value = a.toBinary(value)
		if value.Type().Kind == Invalid {
			ok = false
		}

		elem.Subscripts = append(elem.Subscripts, value)
	}

	if !ok {
		return &broken{pos: pos}
	}

	return elem
}

// aggregate types an expression that may be a whole array or structure: an
// assignment's value, a PUT LIST item. Anything else is an expression, as
// expr types it.
func (a *analyzer) aggregate(e ast.Expr) Expr {
	return a.aggregateChecked(a.aggregateStarOK(e))
}

// aggregateChecked is aggregate's check of a reference already typed.
func (a *analyzer) aggregateChecked(r Expr) Expr {
	if isStarWhole(r) || isDynamicWhole(r) {
		a.notImpl(r.Position(), "a whole array whose bounds or elements' length are known only when the program runs, "+
			"used here (its elements, an argument, an assignment, GET and PUT of it, and DIMENSION, HBOUND, and LBOUND are)")

		return &broken{pos: r.Position()}
	}

	if sizedWhole(r) {
		a.notImpl(r.Position(), "a structure whose members' extents are known only when the program runs, "+
			"used here (its members, an argument, an assignment, GET and PUT of it, ADDR, and SIZE are)")

		return &broken{pos: r.Position()}
	}

	if referWhole(r) {
		a.notImpl(r.Position(), "a structure with REFER in it used whole (its members are)")

		return &broken{pos: r.Position()}
	}

	return r
}

// aggregateDynamicOK is aggregate allowing a whole array whose bounds are
// computed, at its block's entry or, BASED, at the reference, or that has
// * bounds: of scalars, of structures, or a member of an array of
// structures (an unconnected array, 10.2.4.2); or a structure whose size
// is found when its block starts (sized.go). It is a GET's or PUT's item,
// which is its scalars one after another, or an assignment's value, whose
// target the assignment checks.
func (a *analyzer) aggregateDynamicOK(e ast.Expr) Expr {
	r := a.aggregateStarOK(e)

	if (isDynamicWhole(r) || isStarWhole(r) || sizedWhole(r)) && !referWhole(r) {
		return r
	}

	return a.aggregateChecked(r)
}

// runTimeAggregate reports whether an expression is a whole array, of
// scalars or of structures, or a member of an array of structures, whose
// bounds, or some of them, are known only when the program runs.
func runTimeAggregate(e Expr) bool {
	return isDynamicWhole(e) || isStarWhole(e)
}

// sameRunTimeArray reports whether two whole arrays, one or both with
// bounds known only when the program runs, can be assigned one to the
// other (10.1.4's identical attributes and dimensions; 10.2.3's identical
// structures): the same element type, or structures of the same shape,
// the same number of dimensions, and the same bounds where both are
// constants. The rest is checked when the program runs, under
// /CHECK=BOUNDS. Neither is a member of an array of structures (the
// caller has seen to that).
func sameRunTimeArray(x, y Expr) bool {
	if !isWhole(x) || !isWhole(y) {
		return false
	}

	xs, ys := nodeOf(x), nodeOf(y)

	switch {
	case xs.IsStructure() != ys.IsStructure():
		return false
	case xs.IsStructure():
		if shapeKey(xs) != shapeKey(ys) {
			return false
		}
	case xs.Type != ys.Type:
		return false
	}

	if len(xs.Array.Bounds) != len(ys.Array.Bounds) {
		return false
	}

	for i := range xs.Array.Bounds {
		if xs.Array.ConstantDim(i) && ys.Array.ConstantDim(i) && xs.Array.Bounds[i] != ys.Array.Bounds[i] {
			return false
		}
	}

	return true
}

// aggregateStarOK is aggregate allowing a whole array with * bounds: an
// argument, ANY's or another such parameter's, or the array built-ins'.
func (a *analyzer) aggregateStarOK(e ast.Expr) Expr {
	if a.initialOf != nil {
		return a.expr(e)
	}

	switch e.(type) {
	case *ast.Name, *ast.Apply, *ast.Qualified, *ast.Locate:
		return a.ref(e)
	}

	return a.expr(e)
}

// isWhole reports whether an expression is a whole array.
func isWhole(e Expr) bool {
	r, ok := e.(*Ref)

	return ok && r.Sym.Array != nil
}

// sameArray reports whether two whole arrays of scalars can be assigned
// one to the other (10.1.4): "identical data type attributes and
// dimensions".
func sameArray(x, y *Symbol) bool {
	return x.Type == y.Type && sameBounds(x.Array, y.Array)
}

// subscriptsText is an element's subscripts for the dump.
func subscriptsText(e *Elem) string {
	parts := make([]string, len(e.Subscripts))

	for i, s := range e.Subscripts {
		parts[i] = Expression(s)
	}

	return "(" + strings.Join(parts, ", ") + ")"
}

// walkExpr calls visit on an expression and on every expression in it.
func walkExpr(e ast.Expr, visit func(ast.Expr)) {
	if e == nil {
		return
	}

	visit(e)

	switch e := e.(type) {
	case *ast.Prefix:
		walkExpr(e.Operand, visit)
	case *ast.Infix:
		walkExpr(e.Left, visit)
		walkExpr(e.Right, visit)
	case *ast.Apply:
		walkExpr(e.Fn, visit)

		for _, arg := range e.Args {
			walkExpr(arg, visit)
		}
	case *ast.Qualified:
		walkExpr(e.Base, visit)
	case *ast.Locate:
		walkExpr(e.Pointer, visit)
		walkExpr(e.Target, visit)
	case *ast.Refer:
		walkExpr(e.Value, visit)
		walkExpr(e.Object, visit)
	}
}

// starArray gives a parameter or descriptor with * bounds its Array, or
// reports what can't have one yet (NOTIMPL): elements of a fixed size or
// CHARACTER(*), not structures, packed bit strings, or other strings of *
// length.
func (a *analyzer) starArray(sym *Symbol, set *Attributes, pos source.Pos) {
	t := sym.Type

	switch {
	case set.RunTimeBounds:
		a.notImpl(pos, "an array parameter with bounds that are expressions")
	case sym.IsStructure() || t.Kind == Structure:
		a.notImpl(pos, "an array of structures parameter with * bounds")
	case t.Kind == Bit && !set.Aligned:
		a.notImpl(pos, "an array of unaligned bit strings with * bounds")
	case t.Star && t.Kind == Character:
		// CHARACTER(*): each element's length is DSC$W_LENGTH.
		sym.Array = &Array{Bounds: set.Bounds, Star: true}

		return
	case t.Star || t.Size() == 0 || t.Kind == AreaValue:
		a.notImpl(pos, "an array of "+t.String()+" with * bounds")
	default:
		sym.Array = &Array{Bounds: set.Bounds, Star: true}

		return
	}

	sym.broken = true
}

// dynamicArray gives an AUTOMATIC array of scalars whose bounds are
// expressions, or whose elements are CHARACTER(n) strings of a computed
// length, its Array, Dynamic, or reports what such an array can't be
// yet (NOTIMPL): a BASED one whose elements' size is computed, unaligned bit
// strings (packed, so not a whole number of bytes), areas (each made empty
// at entry), or INITIAL of a BASED one (made at ALLOCATE).
func (a *analyzer) dynamicArray(sym *Symbol, set *Attributes) {
	t := sym.Type

	switch {
	case t.Kind == Bit && !set.Aligned:
		a.notImpl(sym.Pos, "an array of unaligned bit strings whose bounds aren't constants")
	case t.Star && (t.Kind != Character || set.Storage != AutomaticStorage):
		a.notImpl(sym.Pos, "an array of strings whose length is computed, unless it is AUTOMATIC")
	case t.Kind == AreaValue:
		a.notImpl(sym.Pos, "an array of areas whose bounds aren't constants")
	case set.word(fieldInitial) != nil && set.Storage == BasedStorage:
		a.notImpl(set.word(fieldInitial).Pos, "INITIAL of a BASED array whose bounds aren't constants")
	default:
		sym.Array = &Array{Bounds: set.Bounds, Dynamic: true, Computed: len(set.Bounds), Owner: sym,
			AtReference: set.Storage == BasedStorage}

		return
	}

	sym.broken = true
	sym.Type = invalid
}

// dynamicBounds analyzes the bound expressions of a block's arrays whose
// bounds are computed at its entry (Dynamic), the major structure's for
// an array of structures: each a FIXED BINARY(31) integer, a constant
// bound a constant.
func (a *analyzer) dynamicBounds(block *Block) {
	for _, sym := range block.Symbols {
		arr := sym.Array
		if sym.broken || arr == nil || !arr.Dynamic || arr.Owner != sym || arr.Objects != nil {
			continue
		}

		a.computedBounds(sym)
	}
}

// computedBounds analyzes the bound expressions of an array whose bounds
// are computed at its block's entry, its own or a sized member's.
func (a *analyzer) computedBounds(sym *Symbol) {
	arr := sym.Array

	bound := func(e ast.Expr, value int64, pos source.Pos) Expr {
		if e == nil {
			return &Const{T: Binary(MaxBinary), Value: big.NewInt(value), Pos: pos, Converted: true}
		}

		v := a.toBinary(a.integer(a.expr(e)))
		if t := v.Type(); t.Kind != Invalid && !t.IsInteger() {
			a.report("NOTINT", v.Position(), "this "+t.String()+" value")
		}

		return v
	}

	arr.Lower, arr.Upper = nil, nil

	for _, b := range arr.Bounds[:arr.Computed] {
		arr.Lower = append(arr.Lower, bound(b.LowerExpr, b.Lower, sym.Pos))
		arr.Upper = append(arr.Upper, bound(b.UpperExpr, b.Upper, sym.Pos))
	}
}

// boundsReached notes that a BASED array whose bounds are expressions is
// used in this block: they are evaluated again here, with the names they
// use found in the declaration's block, which a nested block reaches
// through its static link (the frames between).
func (a *analyzer) boundsReached(sym *Symbol) {
	arr := sym.Array
	if arr == nil || !arr.AtReference || arr.Owner == nil || arr.Owner.Array == nil || arr.Owner.Array.Objects != nil {
		return
	}

	for b := a.block; b != nil && b != arr.Owner.Block; b = b.Parent {
		b.UsesLink = true
	}
}

// isDynamicWhole reports whether an expression is a whole array whose
// bounds are computed when the program runs: at its block's entry, or, for
// a BASED one, at each reference.
func isDynamicWhole(e Expr) bool {
	r, ok := e.(*Ref)

	return ok && r.Sym.Array != nil && r.Sym.Array.Dynamic
}

// isStarWhole reports whether an expression is a whole array with *
// bounds.
func isStarWhole(e Expr) bool {
	r, ok := e.(*Ref)

	return ok && r.Sym.Array != nil && r.Sym.Array.Star
}
