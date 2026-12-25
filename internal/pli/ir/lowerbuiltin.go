package ir

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// The arithmetic built-ins sema leaves as a BuiltinCall (PHASE-123's A.9;
// sema's builtinarith.go has the types). None is an instruction of the
// VAX's, so each is computed into a temporary of its type by a few
// statements, one or two of them a When, a test that stays inside the
// statements computing the value (so a built-in can be an operand of a
// condition, whose Before statements take no branch of their own):
//
//	ABS(x)      r = x; when x < 0, r = -x (MNEGL, SUBP6 from 0, MNEGx)
//	SIGN(x)     r = 0; when x > 0, r = 1, else when x < 0, r = -1
//	MAX(x,y)    r = x; when y > x, r = y (MIN: y < x); both at the result's
//	            scale or format first, so the comparison is exact
//	MOD(u,w)    when w = 0, r = u; else r = u - w·trunc(u/w), then when r
//	            and w have opposite signs, r = r + w, which makes trunc's
//	            remainder FLOOR's (u - w·FLOOR(u/w))
//	FLOOR(x)    binary: an arithmetic shift right by q, ASHL, which rounds
//	            toward minus infinity, as FLOOR does; CEIL is -FLOOR(-x).
//	            Decimal: r = x truncated to scale 0 (ASHP), then when x is
//	            less than r shifted back, r = r - 1 (CEIL: greater, + 1).
//	            FLOAT: r = MTH$xINT(x), truncated, then the same test
//	TRUNC(x)    FLOAT only (sema made a FIXED one a Convert): MTH$xINT
//	ROUND(x,k)  ASHP to scale k with the round operand 5: half away from
//	            zero
//	SQRT(x) ... the mathematical built-ins, ACOS to TANH: r = MTH$xSQRT(x),
//	            x made r's format, by mathRoutine's name
//
// MOD's quotient is exact: trunc(u/w) of two integers at one scale is DIVL
// or DIVP's quotient, and |w·trunc(u/w)| ≤ |u|, so the product needs no
// more digits than u. FLOAT's is MTHRTL's MTH$xMOD, the remainder of the
// truncated quotient computed exactly (as FORTRAN's AMOD): adding w to it
// is FLOOR's remainder, rounded once by the ADDx. MTH$xINT and MTH$xMOD
// take their arguments by reference (MathCall); an H result comes back
// through a hidden first argument.
//
// Worked through, with D FIXED DECIMAL(7,2) holding -2.50: FLOOR(D) is
// DEC(6): ASHP #-2 truncates -250 to -2 into a 6-digit temporary, ASHP #2
// moves -2 back to -200, CMPP finds -250 less, and SUBP4 makes the result
// -3.

// The MTH$ routines a built-in calls, by format: the whole part of a value,
// truncated (FORTRAN's AINT), and the remainder of a division whose
// quotient is truncated (AMOD).
var (
	wholeParts = map[vaxfloat.Format]string{
		vaxfloat.F: "MTH$AINT", vaxfloat.D: "MTH$DINT", vaxfloat.G: "MTH$GINT", vaxfloat.H: "MTH$HINT",
	}
	remainders = map[vaxfloat.Format]string{
		vaxfloat.F: "MTH$AMOD", vaxfloat.D: "MTH$DMOD", vaxfloat.G: "MTH$GMOD", vaxfloat.H: "MTH$HMOD",
	}
)

// when adds a When: the statements then and otherwise lower (otherwise
// nil for none), in lists of their own.
func (l *lowerer) when(c Cond, then, otherwise func()) {
	w := &When{If: c, Then: l.collect(then)}
	if otherwise != nil {
		w.Else = l.collect(otherwise)
	}

	l.add(w)
}

// oppositeSigns is the condition that a and b have opposite signs, neither
// 0, for MOD, made by cmp from a value and a relation to zero.
func oppositeSigns[T any](a, b T, cmp func(x T, rel Relation) Cond) Cond {
	return &Or{
		Left:  &And{Left: cmp(a, Lt), Right: cmp(b, Gt)},
		Right: &And{Left: cmp(a, Gt), Right: cmp(b, Lt)},
	}
}

// extremeRelation is the relation by which MAX or MIN takes its second
// operand: greater for MAX, less for MIN.
func extremeRelation(fn sema.Fn) Relation {
	if fn == sema.FnMin {
		return Lt
	}

	return Gt
}

// stable is a longword value that may be read more than once: a constant or
// a longword load as it is, anything else computed into a temporary.
func (l *lowerer) stable(v Value) Value {
	switch v := v.(type) {
	case *Const:
		return v
	case *Load:
		if v.W == Long {
			return v
		}
	}

	temp := l.temporary(Temporary, int(Long), "a built-in's operand")
	l.add(&Assign{To: Mem{Slot: temp}, Value: widened(v)})

	return &Load{From: Mem{Slot: temp}, W: Long}
}

// binaryBuiltin is a built-in's FIXED BINARY value, a longword at its type's
// scale.
func (l *lowerer) binaryBuiltin(e *sema.BuiltinCall) Value {
	zero := &Const{Value: 0, W: Long}

	switch e.Fn {
	case sema.FnIndex, sema.FnSearch, sema.FnVerify, sema.FnIndexr, sema.FnSearchr, sema.FnVerifyr, sema.FnTally:
		return l.stringPosition(e)
	case sema.FnIand, sema.FnIor, sema.FnIeor:
		kind := map[sema.Fn]OpKind{sema.FnIand: BitAnd, sema.FnIor: BitOr, sema.FnIeor: BitXor}[e.Fn]

		return &Op{Kind: kind, Left: l.long(e.Args[0]), Right: l.long(e.Args[1])}
	case sema.FnRaise2:
		// RAISE2(x, n) of an integer: x shifted n places, ASHL's.
		return &Op{Kind: Ash, Left: l.long(e.Args[0]), Right: l.long(e.Args[1])}
	case sema.FnIsll, sema.FnIsrl:
		return l.logicalShift(e)
	case sema.FnMaxlength:
		// A CHARACTER(*) VARYING parameter's maximum, its descriptor's.
		return l.maxLength(l.placeOf(e.Args[0]), e.Args[0].Type())
	case sema.FnOncode:
		return l.callValue(OncodeRtn, l.onArgs())
	case sema.FnDimension, sema.FnHbound, sema.FnLbound:
		return l.starBound(e)
	case sema.FnLineno:
		return l.callValue(LinenoRtn, l.long(e.Args[0]))
	case sema.FnPageno:
		return l.callValue(PagenoRtn, l.long(e.Args[0]))
	case sema.FnOnargslist:
		// The program can see the mechanism array: Program.SeesFrames.
		l.ctx.prog.SeesFrames = true

		return l.onArgs()
	case sema.FnAddr:
		// ADDR(x): x's address, a POINTER (9.5); a whole controlled
		// variable's newest generation's, or null (9.6.2).
		if r, ok := e.Args[0].(*sema.Ref); ok && r.Sym.Home() == sema.ControlledHome && (r.Sym.Member == nil || r.Sym.Member.Parent == nil) {
			return l.controlledAddr(r.Sym)
		}

		return &Addr{Of: l.placeOf(e.Args[0])}
	case sema.FnAllocation:
		return l.allocation(e.Args[0].(*sema.Ref).Sym)
	case sema.FnSize:
		if sizedWhole(e.Args[0]) {
			return l.sizedSize(e.Args[0].(*sema.Ref).Sym)
		}

		if r, ok := e.Args[0].(*sema.Ref); ok && runTimeWhole(r) {
			var size Value = &Const{Value: int64(r.Sym.Type.Size()), W: Long}
			if starString(r.Sym) {
				size = l.elementLength(r.Sym)
			}

			return &Op{Kind: Mul, Left: l.elementCount(r), Right: size}
		}

		// SIZE of a string whose length is the program's: that length.
		t := e.Args[0].Type()
		if t.Kind == sema.AreaValue {
			return &Load{From: Mem{Slot: l.placeOf(e.Args[0]).Slot, Offset: 4}, W: Long}
		}

		if t.Kind == sema.Bit {
			// A BIT(*) parameter's: its bits' bytes, rounded up.
			bits := l.bitsOf(e.Args[0]).size()

			return &Op{Kind: Div, Left: &Op{Kind: Add, Left: bits, Right: &Const{Value: 7, W: Long}}, Right: &Const{Value: 8, W: Long}}
		}

		if t.MaxStar {
			// A CHARACTER(*) VARYING parameter's: its length word and its
			// argument's maximum.
			return &Op{Kind: Add, Left: l.maxLength(l.placeOf(e.Args[0]), t), Right: &Const{Value: 2, W: Long}}
		}

		return lengthValue(l.textOf(e.Args[0]))
	case sema.FnInt, sema.FnPosint:
		return &Field{At: l.intField(e), Size: l.long(e.Args[2]), Signed: e.Fn == sema.FnInt}
	case sema.FnRank:
		// RANK(c): the character's code, 0 to 255, by EXTZV of its byte.
		return &Field{At: l.textOf(e.Args[0]).At, Size: &Const{Value: 8, W: Long}}
	case sema.FnSign:
		return l.sign(e.Args[0])
	case sema.FnFloor:
		return floorShift(l.long(e.Args[0]), e.Args[0].Type().Scale)
	case sema.FnCeil:
		return &Op{Kind: Neg, Left: floorShift(&Op{Kind: Neg, Left: l.long(e.Args[0])}, e.Args[0].Type().Scale)}
	}

	r := Mem{Slot: l.temporary(Temporary, int(Long), "a built-in's value")}
	result := &Load{From: r, W: Long}
	set := func(v Value) { l.add(&Assign{To: r, Value: v}) }
	cmp := func(v Value, rel Relation) Cond { return &Cmp{Rel: rel, Left: v, Right: zero} }
	q := e.T.Scale

	switch e.Fn {
	case sema.FnAbs:
		set(widened(l.long(e.Args[0])))
		l.when(cmp(result, Lt), func() { set(&Op{Kind: Neg, Left: result}) }, nil)
	case sema.FnMax, sema.FnMin:
		x, y := l.stable(l.binaryAt(e.Args[0], q)), l.stable(l.binaryAt(e.Args[1], q))
		set(x)
		l.when(&Cmp{Rel: extremeRelation(e.Fn), Left: y, Right: result}, func() { set(y) }, nil)
	case sema.FnMod:
		u, w := l.stable(l.binaryAt(e.Args[0], q)), l.stable(l.binaryAt(e.Args[1], q))

		// Under /OPTIMIZE, MOD by a power of two above zero is the
		// dividend's low bits: MOD(X, 8) is X & 7, one BICL3. That is
		// right for a negative X too: MOD's value for a positive divisor
		// is never negative (MOD(-1, 8) is 7), and in two's complement
		// the low three bits of -1 are 7. The form below, which this
		// replaces, never traps for such a divisor, and neither does
		// this.
		if k, ok := w.(*Const); ok && l.ctx.opts.Optimize && k.Value > 0 && k.Value&(k.Value-1) == 0 {
			set(&Op{Kind: BitAnd, Left: u, Right: &Const{Value: k.Value - 1, W: Long}})

			break
		}

		l.when(cmp(w, Eq), func() { set(u) }, func() {
			set(&Op{Kind: Sub, Left: u, Right: &Op{Kind: Mul, Left: &Op{Kind: Div, Left: u, Right: w}, Right: w}})
			l.when(oppositeSigns[Value](result, w, cmp), func() { set(&Op{Kind: Add, Left: result, Right: w}) }, nil)
		})
	default:
		panic(fmt.Sprintf("ir: %s as a binary value", e.Fn))
	}

	return result
}

// floorShift is FLOOR of v, a longword of scale q > 0: ASHL by -q, an
// arithmetic shift right, which rounds toward minus infinity.
func floorShift(v Value, q int) Value {
	return &Op{Kind: Ash, Left: v, Right: &Const{Value: int64(-q), W: Long}}
}

// sign is SIGN(x) of any arithmetic x: a longword temporary holding -1, 0,
// or 1, by x compared with zero in its own kind.
func (l *lowerer) sign(x sema.Expr) Value {
	var cmp func(Relation) Cond

	switch t := x.Type(); {
	case t.Kind == sema.FixedDecimal:
		p := l.dec(x)
		cmp = func(rel Relation) Cond { return &DecimalCmp{Rel: rel, Left: p, Right: l.zero()} }
	case t.IsFloat():
		f := l.flt(x)
		cmp = func(rel Relation) Cond { return &FloatCmp{Rel: rel, Left: f, Right: l.floatNumber(0, f.Format)} }
	default:
		v := l.stable(l.long(x))
		cmp = func(rel Relation) Cond { return &Cmp{Rel: rel, Left: v, Right: &Const{Value: 0, W: Long}} }
	}

	r := Mem{Slot: l.temporary(Temporary, int(Long), "a built-in's value")}
	set := func(n int64) func() {
		return func() { l.add(&Assign{To: r, Value: &Const{Value: n, W: Long}}) }
	}

	set(0)()
	l.when(cmp(Gt), set(1), func() { l.when(cmp(Lt), set(-1), nil) })

	return &Load{From: r, W: Long}
}

// floatNumber is the floating constant n in format f, exactly.
func (l *lowerer) floatNumber(n int64, f vaxfloat.Format) Floating {
	c := &sema.Const{T: sema.Type{Kind: sema.FloatBinary, Format: f}, Float: vaxfloat.FromInt(n), Exact: true}

	return Floating{At: Mem{Datum: l.floatDatum(c, f)}, Format: f}
}

// decBuiltin is a built-in's FIXED DECIMAL value, in a temporary of its
// type's precision, then moved into *into if into isn't nil.
func (l *lowerer) decBuiltin(e *sema.BuiltinCall, into *Packed) Packed {
	t := e.T
	r := l.packedTemp(t.Precision)
	cmp := func(p Packed, rel Relation) Cond { return &DecimalCmp{Rel: rel, Left: p, Right: l.zero()} }

	switch e.Fn {
	case sema.FnAbs:
		x := l.dec(e.Args[0])
		l.add(&Shift{To: r, From: x})
		l.when(cmp(x, Lt), func() { l.add(&Decimal{Kind: Sub, To: r, Left: l.zero(), Right: x}) }, nil)
	case sema.FnMax, sema.FnMin:
		x, y := l.decAt(e.Args[0], t.Scale), l.decAt(e.Args[1], t.Scale)
		l.add(&Shift{To: r, From: x})
		l.when(&DecimalCmp{Rel: extremeRelation(e.Fn), Left: y, Right: x}, func() { l.add(&Shift{To: r, From: y}) }, nil)
	case sema.FnMod:
		u, w := l.decAt(e.Args[0], t.Scale), l.decAt(e.Args[1], t.Scale)
		quotient, product := l.packedTemp(u.Digits), l.packedTemp(u.Digits)

		l.when(cmp(w, Eq), func() { l.add(&Shift{To: r, From: u}) }, func() {
			l.add(&Decimal{Kind: Div, To: quotient, Left: u, Right: w})
			l.add(&Decimal{Kind: Mul, To: product, Left: quotient, Right: w})
			l.add(&Decimal{Kind: Sub, To: r, Left: u, Right: product})
			l.when(oppositeSigns(r, w, cmp), func() { l.add(&Decimal{Kind: Add, To: r, Left: r, Right: w}) }, nil)
		})
	case sema.FnFloor, sema.FnCeil:
		x := l.dec(e.Args[0])
		q := e.Args[0].Type().Scale
		back := l.packedTemp(min(sema.MaxDecimal, t.Precision+q))
		one := Packed{At: Mem{Datum: l.packed(big.NewInt(1), 1)}, Digits: 1}

		l.add(&Shift{To: r, From: x, Count: -q})
		l.add(&Shift{To: back, From: r, Count: q})

		rel, kind := Lt, Sub
		if e.Fn == sema.FnCeil {
			rel, kind = Gt, Add
		}

		l.when(&DecimalCmp{Rel: rel, Left: x, Right: back}, func() {
			l.add(&Decimal{Kind: kind, To: r, Left: r, Right: one})
		}, nil)
	case sema.FnRound:
		x := l.dec(e.Args[0])
		l.add(&Shift{To: r, From: x, Count: t.Scale - e.Args[0].Type().Scale, Round: true})
	default:
		panic(fmt.Sprintf("ir: %s as a decimal value", e.Fn))
	}

	if into != nil {
		l.add(&Shift{To: *into, From: r})

		return *into
	}

	return r
}

// floatBuiltin is a built-in's FLOAT value, in a temporary of its type's
// format, then moved into *into if into isn't nil.
func (l *lowerer) floatBuiltin(e *sema.BuiltinCall, into *Floating) Floating {
	f := e.T.Format

	if e.Fn.IsMath() {
		return l.mathBuiltin(e, into)
	}

	if e.Fn == sema.FnAbs && e.Args[0].Type().IsComplex() {
		// A complex value's modulus: MTH$CABS and its kind, the value by
		// reference (lowercomplex.go).
		defer l.forgetShared()()

		z := Floating{At: l.complexPlace(e.Args[0]), Format: f, Complex: true}

		// The call's result can't go into an indexed place (it changes the
		// registers an index would be in): a temporary, then moved.
		r := l.floatTemp(f)
		l.add(&MathCall{Routine: ComplexFunction(sema.FnAbs, f), To: r, Args: []Floating{z}})

		if into != nil {
			l.add(&FloatMove{To: *into, From: r})

			return *into
		}

		return r
	}

	r := l.floatTemp(f)
	zero := l.floatNumber(0, f)
	cmp := func(x Floating, rel Relation) Cond { return &FloatCmp{Rel: rel, Left: x, Right: zero} }

	switch e.Fn {
	case sema.FnAbs:
		x := l.fltAs(e.Args[0], f)
		l.add(&FloatMove{To: r, From: x})
		l.when(cmp(x, Lt), func() { l.add(&Float{Kind: Neg, To: r, Left: x}) }, nil)
	case sema.FnMax, sema.FnMin:
		x, y := l.fltAs(e.Args[0], f), l.fltAs(e.Args[1], f)
		l.add(&FloatMove{To: r, From: x})
		l.when(&FloatCmp{Rel: extremeRelation(e.Fn), Left: y, Right: x}, func() { l.add(&FloatMove{To: r, From: y}) }, nil)
	case sema.FnMod:
		u, w := l.fltAs(e.Args[0], f), l.fltAs(e.Args[1], f)

		l.when(cmp(w, Eq), func() { l.add(&FloatMove{To: r, From: u}) }, func() {
			l.add(&MathCall{Routine: remainders[f], To: r, Args: []Floating{u, w}})
			l.when(oppositeSigns(r, w, cmp), func() { l.add(&Float{Kind: Add, To: r, Left: r, Right: w}) }, nil)
		})
	case sema.FnTrunc, sema.FnFloor, sema.FnCeil:
		x := l.fltAs(e.Args[0], f)
		l.add(&MathCall{Routine: wholeParts[f], To: r, Args: []Floating{x}})

		if e.Fn != sema.FnTrunc {
			one := l.floatNumber(1, f)

			rel, kind := Lt, Sub
			if e.Fn == sema.FnCeil {
				rel, kind = Gt, Add
			}

			l.when(&FloatCmp{Rel: rel, Left: x, Right: r}, func() {
				l.add(&Float{Kind: kind, To: r, Left: r, Right: one})
			}, nil)
		}
	default:
		panic(fmt.Sprintf("ir: %s as a floating value", e.Fn))
	}

	if into != nil {
		l.add(&FloatMove{To: *into, From: r})

		return *into
	}

	return r
}

// mathBuiltin is a mathematical built-in's value (sema's builtinmath.go):
// the MTH$ routine of its name and format called with its arguments, each
// made the result's format first. The result goes straight into into when
// that is given and has no index (the call changes the registers an index
// would be in), else into a temporary, then moved to into if into isn't
// nil.
func (l *lowerer) mathBuiltin(e *sema.BuiltinCall, into *Floating) Floating {
	f := e.T.Format

	args := make([]Floating, len(e.Args))
	for i, x := range e.Args {
		args[i] = l.fltAs(x, f)
	}

	var r Floating
	if into != nil && into.At.Index == nil {
		r = *into
	} else {
		r = l.floatTemp(f)
	}

	l.add(&MathCall{Routine: mathRoutine(e.Fn, len(args), f), To: r, Args: args})

	if into != nil && into.At.Index != nil {
		l.add(&FloatMove{To: *into, From: r})

		return *into
	}

	return r
}

// mathRoutine is the MTH$ routine computing fn of count arguments in format
// f: MTH$ and the format's letter (none for F) before the name, ATAN and
// ATAND of two arguments being the ATAN2 and ATAND2 families. F's
// logarithms are named for FORTRAN's ALOG: MTH$ALOG, MTH$ALOG10, MTH$ALOG2.
//
//	SQRT   MTH$SQRT  MTH$DSQRT  MTH$GSQRT  MTH$HSQRT
//	LOG    MTH$ALOG  MTH$DLOG   MTH$GLOG   MTH$HLOG
//	ATAN(y,x)   MTH$ATAN2  MTH$DATAN2  MTH$GATAN2  MTH$HATAN2
func mathRoutine(fn sema.Fn, count int, f vaxfloat.Format) string {
	name := fn.String()
	if count == 2 {
		name += "2"
	}

	letter := map[vaxfloat.Format]string{vaxfloat.F: "", vaxfloat.D: "D", vaxfloat.G: "G", vaxfloat.H: "H"}[f]
	if f == vaxfloat.F && strings.HasPrefix(name, "LOG") {
		letter = "A"
	}

	return "MTH$" + letter + name
}

// intField is INT's or POSINT's field's place: its storage's (a
// variable's, or an expression's value held in a temporary), moved on to
// bit p, 1 the first.
func (l *lowerer) intField(e *sema.BuiltinCall) Mem {
	x := e.Args[0]

	var at Mem
	if r := x; isPlace(r) {
		at = l.placeOf(r)
	} else {
		at = l.dummy(r, r.Type())
	}

	return bitAt(at, &Op{Kind: Sub, Left: l.long(e.Args[1]), Right: &Const{Value: 1, W: Long}})
}

// isPlace reports whether an expression is a variable's storage: a
// reference, an element, or a member.
func isPlace(e sema.Expr) bool {
	switch e.(type) {
	case *sema.Ref, *sema.Elem:
		return true
	}

	return false
}

// logicalShift is IBM's ISLL(x, n) or ISRL(x, n): x's 32 bits shifted n
// places with zeros in, 0 for n of 32 or more, a negative n taken as 0.
// ASHL would trap on the bits shifted out, so the field instructions do
// it: ISRL is EXTZV of x's bits from n, 32 - n of them; ISLL INSV of x's
// low 32 - n bits at bit n of a longword cleared first. n is clamped to 0
// to 32 first, a size of 0 giving 0.
func (l *lowerer) logicalShift(e *sema.BuiltinCall) Value {
	x := Mem{Slot: l.temporary(Temporary, 4, "ISLL's or ISRL's value")}
	n := Mem{Slot: l.temporary(Temporary, 4, "ISLL's or ISRL's count")}

	l.add(&Assign{To: x, Value: l.long(e.Args[0])})
	l.add(&Assign{To: n, Value: l.long(e.Args[1])})

	clamp := func(rel Relation, limit int64) {
		set, done := l.pending("ISLL's or ISRL's count clamped"), l.pending("ISLL's or ISRL's count in range")
		l.current.End = &Branch{If: &Cmp{Rel: rel, Left: &Load{From: n, W: Long}, Right: &Const{Value: limit, W: Long}}, Then: set, Else: done}
		l.place(set)
		l.add(&Assign{To: n, Value: &Const{Value: limit, W: Long}})
		l.place(done)
	}

	clamp(Lt, 0)
	clamp(Gt, 32)

	count := &Load{From: n, W: Long}
	size := &Op{Kind: Sub, Left: &Const{Value: 32, W: Long}, Right: count}

	if e.Fn == sema.FnIsrl {
		return &Field{At: Mem{Slot: x.Slot, Bit: count}, Size: size}
	}

	result := Mem{Slot: l.temporary(Temporary, 4, "ISLL's value")}
	l.add(&Assign{To: result, Value: &Const{Value: 0, W: Long}})
	l.add(&Insert{To: Mem{Slot: result.Slot, Bit: count}, Size: size, Value: &Load{From: x, W: Long}})

	return &Load{From: result, W: Long}
}
