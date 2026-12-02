package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// Areas and offsets (9.5.1.2; Phase 126's A.5). An AREA(n) is n bytes the
// program manages itself (VAX-11 PL/I has no ALLOCATE ... IN, the User's
// Guide's 18.2): its first longword is reserved and made zero whenever an
// area is made. An area is assigned only an area of its own extent, the
// whole copied, and stands in no other expression (AREAASSIGN).
//
// An OFFSET(A) is a byte offset from area A's start, 0 the null offset.
// It converts to and from a POINTER by A's address, null to null: by
// assignment (`pointer = offset` needs the offset variable's area,
// `offset = pointer` the target's), as a based variable's locator, and by
// the OFFSET(p, a) and POINTER(o, a) built-ins. A conversion with no area
// to go by is OFFSETAREA.

// offsetType is an OFFSET's type.
var offsetType = Type{Kind: OffsetValue}

// MaxArea is an area's largest extent, in bytes (9.5.1.2).
const MaxArea = 500_000_000

// MaxAreaDesc is the largest area an AREA(*) parameter can be given: its
// descriptor's DSC$W_LENGTH, a word, holds the extent (AREADESC).
const MaxAreaDesc = 65_535

// Relocate is a locator converted between POINTER and OFFSET (9.5.1.2):
// Of's value, nonzero, plus Area's address (to a pointer, T POINTER) or
// minus it (to an offset); null stays null.
type Relocate struct {
	Of   Expr
	Area Expr
	T    Type
	Pos  source.Pos
}

func (e *Relocate) Type() Type           { return e.T }
func (e *Relocate) Position() source.Pos { return e.Pos }

// completeArea completes an AREA's extent: a constant from 0 to MaxArea,
// an expression (a BASED area's, or one with REFER), or * for a parameter;
// AREA alone is 1000 bytes, IBM's default (unconfirmed: the 1983 manual
// shows AREA only with an extent).
func (a *analyzer) completeArea(who string, c *Attributes, where place) {
	switch e := c.Extent.(type) {
	case nil:
		c.Length = 1000
	case *ast.Star:
		if where != asParameter && !where.isDescriptor() {
			a.report("STAREXTENT", e.Pos, who)

			c.Broken = true

			return
		}

		c.StarExtent = true
	case *ast.BadExpr:
		c.Broken = true
	case *ast.Refer:
		c.RunTimeExtent = true
	default:
		n, ok := integerConstant(e)
		if !ok {
			c.RunTimeExtent = true

			return
		}

		if n < 0 || n > MaxArea {
			a.report("BADLENGTH", c.word(fieldData).Pos, "AREA", who, MaxArea)

			c.Broken = true

			return
		}

		c.Length = int(n)
	}
}

// offsetArea is the area an OFFSET variable's declaration names, analyzed
// once in its block; nil if it names none or isn't an area (OFFSETAREA,
// reported once).
func (a *analyzer) offsetArea(sym *Symbol) Expr {
	if sym.area != nil {
		if sym.area.Type().Kind != AreaValue {
			return nil
		}

		return sym.area
	}

	set := sym.Attributes
	if set == nil || set.Area == nil {
		sym.area = &broken{pos: sym.Pos}

		return nil
	}

	outer := a.block
	a.block = sym.Block
	area := a.ref(sym.Attributes.Area)
	a.block = outer

	if t := area.Type(); t.Kind != Invalid && t.Kind != AreaValue {
		a.report("OFFSETAREA", area.Position(), sym.Name)

		area = &broken{pos: area.Position()}
	}

	sym.area = area

	if area.Type().Kind == Invalid {
		return nil
	}

	return area
}

// areaOf is the area an offset value is relative to: an OFFSET variable's
// (or element's) declared area; nil for any other expression.
func (a *analyzer) areaOf(e Expr) Expr {
	var sym *Symbol

	switch r := e.(type) {
	case *Ref:
		sym = r.Sym
	case *Elem:
		sym = r.Sym
	case *Relocate:
		return r.Area
	default:
		return nil
	}

	area := a.offsetArea(sym)
	if area != nil {
		a.usesLocator(area)
	}

	return area
}

// relocate converts a locator value to the other kind of locator, by
// area; a null constant needs none. OFFSETAREA, at pos, without one.
func (a *analyzer) relocate(value Expr, to Type, area Expr, pos source.Pos) (Expr, bool) {
	if c, ok := value.(*Const); ok {
		return &Const{T: to, Value: c.Value, Text: c.Text, Pos: c.Pos, Converted: true}, true
	}

	if area == nil {
		a.report("OFFSETAREA", pos, Expression(value))

		return value, false
	}

	return &Relocate{Of: value, Area: area, T: to, Pos: value.Position()}, true
}

// offsetBuiltin types OFFSET(p, a) (19.2): p's offset in area a.
func (a *analyzer) offsetBuiltin(c *builtinCall) Expr {
	return a.locatorBuiltin(c, PointerValue, offsetType)
}

// pointerBuiltin types POINTER(o, a) (19.2): offset o's pointer in area a.
func (a *analyzer) pointerBuiltin(c *builtinCall) Expr {
	return a.locatorBuiltin(c, OffsetValue, pointerType)
}

// locatorBuiltin is OFFSET's and POINTER's work: the first argument a
// locator of the kind from, the second a reference to an area.
func (a *analyzer) locatorBuiltin(c *builtinCall, from Kind, to Type) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	x := a.expr(c.args[0])
	area := a.ref(c.args[1])

	switch {
	case x.Type().Kind == Invalid || area.Type().Kind == Invalid:
		return &broken{pos: c.pos}
	case x.Type().Kind != from:
		a.report("BUILTINTYPE", x.Position(), c.name, map[Kind]string{PointerValue: "a pointer", OffsetValue: "an offset"}[from], x.Type().String())

		return &broken{pos: c.pos}
	case area.Type().Kind != AreaValue:
		a.report("BUILTINTYPE", area.Position(), c.name, "an area", area.Type().String())

		return &broken{pos: c.pos}
	}

	if k, ok := x.(*Const); ok {
		return &Const{T: to, Value: new(big.Int).Set(k.Value), Text: k.Text, Pos: c.pos, Converted: true}
	}

	return &Relocate{Of: x, Area: area, T: to, Pos: c.pos}
}
