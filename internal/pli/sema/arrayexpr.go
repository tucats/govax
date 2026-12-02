package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// This file is IBM's array expressions and cross sections, and the array
// built-ins SUM, PROD, ANY, ALL, and POLY, a govax extension
// (docs/planning/PHASE-135 - Errata.md, subtask 9; Part A's B1 and B2).
//
// VAX-11 PL/I assigns an array whole only from an array of its shape or
// from a scalar (10.1.5). IBM's PL/I computes any expression of arrays
// element by element: A = B + C * 2, A = -B, A = SQRT(B), with a scalar as
// any operand, and A(*, J), a cross section, wherever an array may stand.
//
// Sema writes such an expression once, for one element: each whole array
// in it becomes an element whose subscripts are the loop's indices, Held
// values the IR keeps in slots of the frame (HeldIndex parts), and a cross
// section's * subscripts become the next indices. The statement is then an
// ArrayAssign, target(i, j) = value(i, j), whose ArrayLoop the IR makes
// loops of over the target's bounds, its first dimension outermost, as an
// array assignment's order is (row-major). A reduction, SUM(A * B), is an
// ArrayReduce: its own loop over its operand's shape, and an accumulator,
// another Held value, which its steps update.
//
// Every array in one expression must have the shape of the first: as many
// dimensions, and the same bounds where both are constants (ARRAYSHAPE).
// Bounds known only when the program runs are not compared (govax's
// choice; IBM's checks are its compiler's).

// HeldIndex is the first of the parts array loops' indices and
// accumulators are held in: each loop (arrayLoop) takes arrayParts of
// them, its indices from its base and its accumulators after them, so
// that a reduction inside an array assignment has parts of its own.
const HeldIndex HeldPart = 1000

// arrayParts are the parts each loop takes, and maxIndexes the most of
// them its indices may use (the most dimensions an array expression may
// have); its accumulators take the rest.
const (
	arrayParts = 16
	maxIndexes = 8
)

// ArrayLoop is the loops an array expression is computed in: one per
// looped dimension of Sym's array (a Locator's generation for a BASED
// one), Dims those dimensions in order, the first outermost, each the
// Held part Base+k its index is in. The loops run over the array's own
// bounds.
type ArrayLoop struct {
	Sym     *Symbol
	Locator Expr
	Dims    []int
	Base    HeldPart
	Pos     source.Pos
}

// ArrayAssign is an array assignment computed element by element:
// Target(i, j) = Value(i, j) for each position the Loop goes through,
// Target and Value written for one element.
type ArrayAssign struct {
	StmtBase
	Target, Value Expr
	Loop          *ArrayLoop
}

// ArrayReduce is SUM, PROD, ANY, ALL, or POLY of an array expression: the
// accumulators, Held parts, given Inits (Part and value) before the Loop,
// Steps after each element, in order, and the value Result, of type T.
type ArrayReduce struct {
	Fn     string
	Loop   *ArrayLoop
	Inits  []HeldValue
	Steps  []HeldValue
	Result Expr
	T      Type
	Pos    source.Pos
}

// HeldValue is a Held part given a value.
type HeldValue struct {
	Part  HeldPart
	T     Type
	Value Expr
}

func (e *ArrayReduce) Type() Type           { return e.T }
func (e *ArrayReduce) Position() source.Pos { return e.Pos }

// arrayCtx is the array expression being analyzed: its loop, its shape's
// reference once the first array is seen, and the next part free.
type arrayCtx struct {
	loop  *ArrayLoop
	shape *Array // the first array's, for ARRAYSHAPE
	dims  []int  // its looped dimensions
	parts int    // accumulators taken
}

// newArrayCtx starts an array expression's analysis, its loop's parts
// the next free ones.
func (a *analyzer) newArrayCtx(pos source.Pos) *arrayCtx {
	base := HeldIndex + HeldPart(a.arrayLoops*arrayParts)
	a.arrayLoops++

	return &arrayCtx{loop: &ArrayLoop{Base: base, Pos: pos}}
}

// index is the loop's k-th index, a FIXED BINARY(31) Held value.
func (c *arrayCtx) index(k int, pos source.Pos) Expr {
	return &Held{Part: c.loop.Base + HeldPart(k), T: Binary(MaxBinary), Pos: pos}
}

// accumulator takes the loop's next accumulator part.
func (c *arrayCtx) accumulator() HeldPart {
	c.parts++

	return c.loop.Base + HeldPart(maxIndexes+c.parts-1)
}

// shaped checks an array's looped dimensions against the expression's
// shape, taking them as the shape if it is the first (the loop's symbol);
// it reports whether they match.
func (a *analyzer) shaped(c *arrayCtx, sym *Symbol, locator Expr, dims []int, pos source.Pos) bool {
	arr := sym.Array

	if c.shape == nil {
		if len(dims) > maxIndexes {
			a.notImpl(pos, "an array expression of more than 8 dimensions")

			return false
		}

		c.shape, c.dims = arr, dims
		c.loop.Sym, c.loop.Locator, c.loop.Dims = sym, locator, dims

		return true
	}

	if len(dims) != len(c.dims) {
		a.report("ARRAYSHAPE", pos, sym.QualifiedName(), len(dims), len(c.dims))

		return false
	}

	for k, d := range dims {
		e := c.dims[k]
		if arr.ConstantDim(d) && c.shape.ConstantDim(e) && arr.Bounds[d] != c.shape.Bounds[e] {
			a.report("ARRAYBOUNDS", pos, sym.QualifiedName(), k+1)

			return false
		}
	}

	return true
}

// arrayElement is a whole array r in an array expression: its element at
// the loop's indices. ok is false if its shape is wrong (reported).
func (a *analyzer) arrayElement(r *Ref) (Expr, bool) {
	c := a.arrayCtx
	n := len(r.Sym.Array.Bounds)

	dims := make([]int, n)
	for d := range dims {
		dims[d] = d
	}

	if !a.shaped(c, r.Sym, r.Locator, dims, r.Pos) {
		return nil, false
	}

	elem := &Elem{Sym: r.Sym, Pos: r.Pos, Locator: r.Locator}
	for d := range n {
		elem.Subscripts = append(elem.Subscripts, c.index(d, r.Pos))
	}

	return elem, true
}

// crossSection makes a cross section's * subscripts, at the dimensions
// stars says, the loop's indices; ok is false if it isn't in an array
// expression (CROSSSECT) or its shape is wrong.
func (a *analyzer) crossSection(sym *Symbol, stars []int, pos source.Pos, subs []Expr) ([]Expr, bool) {
	c := a.arrayCtx
	if c == nil {
		a.report("CROSSSECT", pos, sym.QualifiedName())

		return nil, false
	}

	if !a.shaped(c, sym, nil, stars, pos) {
		return nil, false
	}

	for k, d := range stars {
		subs[d] = c.index(k, pos)
	}

	return subs, true
}

// arrayOperands reports whether an expression has a whole array or a
// cross section in it outside a built-in that takes an array whole
// (HBOUND, LBOUND, DIMENSION, SUM and its family): an array expression.
func (a *analyzer) arrayOperands(e ast.Expr) bool {
	found := false

	var walk func(ast.Expr)

	walk = func(x ast.Expr) {
		if found || x == nil {
			return
		}

		switch x := x.(type) {
		case *ast.Name, *ast.Qualified:
			found = a.wholeArrayRef(x)
		case *ast.Apply:
			if name, ok := x.Fn.(*ast.Name); ok && a.find(name) == nil && arrayWhole[name.Name] {
				return
			}

			for _, arg := range x.Args {
				if _, star := arg.(*ast.Star); star {
					found = true

					return
				}

				walk(arg)
			}

			found = found || a.wholeArrayRef(x)
		case *ast.Infix:
			walk(x.Left)
			walk(x.Right)
		case *ast.Prefix:
			walk(x.Operand)
		}
	}

	walk(e)

	return found
}

// arrayWhole are the built-ins whose argument is an array as a whole.
var arrayWhole = map[string]bool{
	"HBOUND": true, "LBOUND": true, "DIMENSION": true, "DIM": true,
	"SUM": true, "PROD": true, "ANY": true, "ALL": true, "POLY": true,
	"STRING": true, "SIZE": true, "ADDR": true,
}

// reducers are IBM's array built-ins, ArrayReduce's.
var reducers = map[string]bool{"SUM": true, "PROD": true, "ANY": true, "ALL": true, "POLY": true}

// wholeArrayRef reports whether a reference names an array with fewer
// subscripts written than it has dimensions.
func (a *analyzer) wholeArrayRef(e ast.Expr) bool {
	parts, ok := flatten(e)
	if !ok {
		return false
	}

	sym, ambiguous := a.block.Resolve(partNames(parts))
	if sym == nil || ambiguous != nil || sym.Class != Variable || sym.Array == nil {
		return false
	}

	written := 0
	for _, p := range parts {
		written += len(p.args)
	}

	return written == 0
}

// arrayAssign analyzes an assignment whose value is an array expression,
// or whose target is a cross section: target(i, j) = value(i, j),
// element by element (ArrayAssign).
func (a *analyzer) arrayAssign(base StmtBase, target, value ast.Expr) Stmt {
	outer := a.arrayCtx
	c := a.newArrayCtx(base.Pos)
	a.arrayCtx = c

	defer func() { a.arrayCtx = outer }()

	t := a.target(target)
	if t == nil {
		return nil
	}

	if r, ok := t.(*Ref); ok && isWhole(r) {
		elem, good := a.arrayElement(r)
		if !good {
			return nil
		}

		t = elem
	}

	if c.shape == nil {
		// A scalar target: no array expression after all (A = B + 1 with
		// A scalar is the value's arrays' mistake, reported as before).
		a.arrayCtx = outer

		return a.assignTo(base, []ast.Expr{target}, value)
	}

	if t.Type().Kind == Structure {
		a.notImpl(base.Pos, "an array expression of structures")

		return nil
	}

	v := a.expr(value)
	if v.Type().Kind == Invalid {
		return nil
	}

	converted, ok := a.convertTo(v, t.Type(), value.Position(), "ASSIGNCVT")
	if !ok {
		return nil
	}

	return &ArrayAssign{StmtBase: base, Target: t, Value: converted, Loop: c.loop}
}

// arrayReduce types SUM, PROD, ANY, ALL (one argument, an array
// expression) or POLY (an array expression of one dimension and a scalar)
// (ArrayReduce).
func (a *analyzer) arrayReduce(c *builtinCall) Expr {
	most := 1
	if c.name == "POLY" {
		most = 2
	}

	if !a.argCount(c, most, most) {
		return &broken{pos: c.pos}
	}

	outer := a.arrayCtx
	ctx := a.newArrayCtx(c.pos)
	a.arrayCtx = ctx

	x := a.expr(c.args[0])

	a.arrayCtx = outer

	switch t := x.Type(); {
	case t.Kind == Invalid:
		return &broken{pos: c.pos}
	case ctx.shape == nil:
		a.report("NOTARRAYARG", c.pos, c.name)

		return &broken{pos: c.pos}
	}

	r := &ArrayReduce{Fn: c.name, Loop: ctx.loop, Pos: c.pos}

	var ok bool

	switch c.name {
	case "SUM", "PROD":
		ok = a.sumProd(r, ctx, x, c)
	case "ANY", "ALL":
		ok = a.anyAll(r, ctx, x, c)
	case "POLY":
		ok = a.poly(r, ctx, x, c)
	}

	if !ok {
		return &broken{pos: c.pos}
	}

	return r
}

// sumProd fills in SUM or PROD: FIXED elements' sum is FIXED of the most
// digits for their base and their scale, an integer product FIXED of the
// most digits, any other product FLOAT; FLOAT elements' either is their
// type (IBM's rules, the most digits VAX-11 PL/I's 31).
func (a *analyzer) sumProd(r *ArrayReduce, ctx *arrayCtx, x Expr, c *builtinCall) bool {
	t := x.Type()
	if !t.IsArithmetic() {
		a.report("BUILTINTYPE", x.Position(), c.name, "an arithmetic array expression", t.String())

		return false
	}

	var rt Type

	switch {
	case t.IsFloat():
		rt = t
	case c.name == "SUM":
		rt = Fixed(t.Kind, MaxBinary, t.Scale)
	case t.Scale == 0:
		rt = Fixed(t.Kind, MaxBinary, 0)
	default:
		rt = Float(FloatDecimal, t.Precision, a.gFloat)
	}

	acc := ctx.accumulator()
	held := &Held{Part: acc, T: rt, Pos: c.pos}

	op, start := Add, int64(0)
	if c.name == "PROD" {
		op, start = Mul, 1
	}

	init, ok := a.convertTo(&Const{T: Decimal(1), Value: big.NewInt(start), Pos: c.pos}, rt, c.pos, "")
	if !ok {
		return false
	}

	step, ok := a.convertTo(a.arithmetic(c.pos, op, held, x), rt, c.pos, "")
	if !ok {
		return false
	}

	r.Inits = []HeldValue{{Part: acc, T: rt, Value: init}}
	r.Steps = []HeldValue{{Part: acc, T: rt, Value: step}}
	r.Result, r.T = held, rt

	return true
}

// anyAll fills in ANY or ALL: the elements as bit strings, or'd or and'ed
// together, the result their length.
func (a *analyzer) anyAll(r *ArrayReduce, ctx *arrayCtx, x Expr, c *builtinCall) bool {
	x = a.bitOperand(x, "for "+c.name)

	t := x.Type()
	if t.Kind != Bit {
		return false
	}

	rt := Bits(t.Length)
	acc := ctx.accumulator()
	held := &Held{Part: acc, T: rt, Pos: c.pos}

	op, fill := Or, "0"
	if c.name == "ALL" {
		op, fill = And, "1"
	}

	bits := ""
	for range t.Length {
		bits += fill
	}

	r.Inits = []HeldValue{{Part: acc, T: rt, Value: &Const{T: rt, Text: bits, Pos: c.pos}}}
	r.Steps = []HeldValue{{Part: acc, T: rt, Value: &Logical{Op: op, Left: held, Right: x, T: rt}}}
	r.Result, r.T = held, rt

	return true
}

// poly fills in POLY(x, y): x(m) + x(m+1)*y + ... + x(n)*y**(n-m), x a
// FLOAT array expression of one dimension and y converted to its type; the
// sum and the power of y kept as they go.
func (a *analyzer) poly(r *ArrayReduce, ctx *arrayCtx, x Expr, c *builtinCall) bool {
	t := x.Type()

	switch {
	case !t.IsFloat():
		a.report("BUILTINTYPE", x.Position(), c.name, "a FLOAT array expression", t.String())

		return false
	case len(ctx.dims) != 1:
		a.report("BUILTINTYPE", x.Position(), c.name, "an array of one dimension", "one of more")

		return false
	}

	y, ok := a.convertTo(a.expr(c.args[1]), t, c.args[1].Position(), "")
	if !ok {
		return false
	}

	sumPart, powerPart, yPart := ctx.accumulator(), ctx.accumulator(), ctx.accumulator()
	sum := &Held{Part: sumPart, T: t, Pos: c.pos}
	power := &Held{Part: powerPart, T: t, Pos: c.pos}
	yHeld := &Held{Part: yPart, T: t, Pos: c.pos}

	zero, _ := a.convertTo(&Const{T: Decimal(1), Value: big.NewInt(0), Pos: c.pos}, t, c.pos, "")
	one, _ := a.convertTo(&Const{T: Decimal(1), Value: big.NewInt(1), Pos: c.pos}, t, c.pos, "")

	nextSum, ok1 := a.convertTo(a.arithmetic(c.pos, Add, sum, a.arithmetic(c.pos, Mul, x, power)), t, c.pos, "")
	nextPower, ok2 := a.convertTo(a.arithmetic(c.pos, Mul, power, yHeld), t, c.pos, "")

	if !ok1 || !ok2 {
		return false
	}

	r.Inits = []HeldValue{{Part: yPart, T: t, Value: y}, {Part: sumPart, T: t, Value: zero}, {Part: powerPart, T: t, Value: one}}
	r.Steps = []HeldValue{{Part: sumPart, T: t, Value: nextSum}, {Part: powerPart, T: t, Value: nextPower}}
	r.Result, r.T = sum, t

	return true
}

// Reduces are the array built-ins in an expression, outermost first, not
// looking inside one (its own loop has the ones inside it). The IR
// computes them before a test that reads them is built, since a test's
// parts are straight-line code and a reduction is a loop.
func Reduces(e Expr) []*ArrayReduce {
	var found []*ArrayReduce

	var walk func(Expr)

	walk = func(x Expr) {
		switch x := x.(type) {
		case nil:
		case *ArrayReduce:
			found = append(found, x)
		case *Arith:
			walk(x.Left)
			walk(x.Right)
		case *Compare:
			walk(x.Left)
			walk(x.Right)
		case *Logical:
			walk(x.Left)
			walk(x.Right)
		case *Concat:
			walk(x.Left)
			walk(x.Right)
		case *Power:
			walk(x.Base)
			walk(x.Exponent)
		case *Unary:
			walk(x.Operand)
		case *Convert:
			walk(x.Operand)
		case *Substr:
			walk(x.String)
			walk(x.Start)
			walk(x.Length)
		case *Shared:
			walk(x.Of)
		case *StringOf:
			walk(x.Of)
		case *Unspec:
			walk(x.Of)
		case *StringLength:
			walk(x.Of)
		case *Relocate:
			walk(x.Of)
			walk(x.Area)
		case *BuiltinCall:
			for _, a := range x.Args {
				walk(a)
			}
		case *FuncCall:
			for _, a := range x.Args {
				walk(a.Value)
			}
		case *Elem:
			for _, s := range x.Subscripts {
				walk(s)
			}

			walk(x.Locator)
		case *Ref:
			walk(x.Locator)
		}
	}

	walk(e)

	return found
}
