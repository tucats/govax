package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Complex values (docs/planning/PHASE-136 - PLI COMPLEX.md; sema's
// complex.go). A complex value is two values of its part type side by
// side, the real part first, so a complex place is a Mem of the whole and
// its imaginary part the same Mem moved one part along (partPlace): an
// element's index still counts whole values, and the code generator
// multiplies it by the element's size (Mem's Scale).
//
// Sema has split the arithmetic into real expressions on the parts, so
// lowering a complex value is lowering two real ones. A Pair is stored
// part by part (storePair), with the real part computed into a temporary
// first when the imaginary part could read the target, so that
// Z = Z * W reads Z's old real part: the imaginary part's last instruction
// writes the target only after it has read its operands, as a real
// operation's does (lowerfloat.go). A place (a variable, an element, a
// function's value) is copied whole. A ComplexOp is a call (complexOp):
//
//	F, D, G quotient    OTS$DIVC, OTS$DIVCD_R3, OTS$DIVCG_R3, the parts by
//	                    value, the result in R0 and up (a complex Power)
//	F, D, G ** integer  OTS$POWCJ, OTS$POWCDJ_R3, OTS$POWCGJ_R3, likewise
//	H quotient, H ** integer, any ** complex, functions
//	                    PLIGRTL's and MTHRTL's routines by reference
//	                    (a complex MathCall): F in R0:R1, D, G, H through
//	                    a hidden first argument
//
// A ComplexOp's value goes in a temporary of its own, which its parts are
// read from.

// The run-time routines of the complex operations, by format.
var (
	complexQuotients   = map[vaxfloat.Format]string{vaxfloat.F: "OTS$DIVC", vaxfloat.D: "OTS$DIVCD_R3", vaxfloat.G: "OTS$DIVCG_R3", vaxfloat.H: "PLIG$DIVCH"}
	complexIntPowers   = map[vaxfloat.Format]string{vaxfloat.F: "OTS$POWCJ", vaxfloat.D: "OTS$POWCDJ_R3", vaxfloat.G: "OTS$POWCGJ_R3", vaxfloat.H: "PLIG$CHPOWJ"}
	complexPowers      = map[vaxfloat.Format]string{vaxfloat.F: "PLIG$CPOWF", vaxfloat.D: "PLIG$CPOWD", vaxfloat.G: "PLIG$CPOWG", vaxfloat.H: "PLIG$CPOWH"}
	complexFunctionFix = map[vaxfloat.Format]string{vaxfloat.F: "MTH$C", vaxfloat.D: "MTH$CD", vaxfloat.G: "MTH$CG", vaxfloat.H: "PLIG$CH"}
)

// ComplexFunction is the routine computing the mathematical built-in fn
// (SQRT, EXP, LOG, SIN, COS) of a complex value of format f: MTH$CSQRT,
// MTH$CDSQRT, MTH$CGSQRT, PLIG$CHSQRT, ...; ABS is MTH$CABS's kind.
func ComplexFunction(fn sema.Fn, f vaxfloat.Format) string {
	return complexFunctionFix[f] + fn.String()
}

// partPlace is the place of a complex value's real or imaginary part.
func (l *lowerer) partPlace(e *sema.Part) Mem {
	at := l.complexPlace(e.Of)
	if e.Imag {
		at = imagPlace(at, e.Of.Type())
	}

	return at
}

// imagPlace is the imaginary part's place of a complex value of type t at
// at: one part along.
func imagPlace(at Mem, t sema.Type) Mem {
	return after(at, &Const{Value: int64(t.Real().Size()), W: Long})
}

// complexPlace is where a complex value is: a place's own (a variable's, an
// element's, a function's value's), or a temporary a Pair or ComplexOp is
// computed into.
func (l *lowerer) complexPlace(e sema.Expr) Mem {
	switch e := e.(type) {
	case *sema.Pair:
		at := Mem{Slot: l.temporary(Temporary, e.T.Size(), "a complex value")}
		l.storePair(l.placedAt(at, e.T, nil), e)

		return at
	case *sema.ComplexOp:
		return l.complexOp(e)
	case *sema.Convert:
		// From characters (sema's complexFromText): PLIG$CVT_FROM_TEXT
		// reads both parts.
		at := Mem{Slot: l.temporary(Temporary, e.T.Size(), "a complex value")}
		l.fromText(l.textOf(e.Operand), e.T, at)

		return at
	}

	return l.placeOf(e)
}

// complexItem is the class 192 descriptor (ClassComplex) of the complex
// value of type t at at, in the frame: its header, then each part's class
// SD descriptor, copied from the part's prototype and given the part's
// address.
func (l *lowerer) complexItem(t sema.Type, at Mem) Mem {
	slot := l.temporary(DescriptorSlot, 28, "a complex item's descriptor")
	// The header: length 0, data type 0, and the class in the high byte,
	// a longword whose sign bit is set.
	l.add(&Assign{To: Mem{Slot: slot}, Value: &Const{Value: int64(ClassComplex)<<24 - 1<<32, W: Long}})

	part := t.Real()

	var d Descriptor

	switch part.Kind {
	case sema.FixedDecimal:
		d = decimalItem(part)
	case sema.FixedBinary:
		d = binaryItem(part, WidthOf(part))
	default:
		d = floatItem(part)
	}

	proto := l.descriptor(d)

	for i, offset := range []int{4, 16} {
		of := at
		if i == 1 {
			of = imagPlace(at, t)
		}

		l.add(&Move{To: Text{At: Mem{Slot: slot, Offset: offset}, Length: 12}, From: Text{At: Mem{Datum: proto}, Length: 12}})
		l.add(&Assign{To: Mem{Slot: slot, Offset: offset + 4}, Value: &Addr{Of: of}})
	}

	return Mem{Slot: slot}
}

// fromText stores the complex value of type t a string reads as (A.6) at
// at: PLIGRTL's PLIG$CVT_FROM_TEXT, its target class 192. That reads into
// packed and floating parts only, so a complex FIXED BINARY(p,q) value is
// read into a complex FIXED DECIMAL(31, max(q,0)) first, which keeps every
// fractional digit that matters (as textToLong does for a real one), then
// each part converted.
func (l *lowerer) fromText(text Text, t sema.Type, at Mem) {
	part := t.Real()

	if part.Kind != sema.FixedBinary {
		l.add(&Call{Routine: ConvertFromText, Args: []Value{&Addr{Of: l.textItem(text)}, &Addr{Of: l.complexItem(t, at)}}})

		return
	}

	dec := sema.ComplexOf(sema.Fixed(sema.FixedDecimal, sema.MaxDecimal, max(part.Scale, 0)))
	temp := Mem{Slot: l.temporary(Temporary, dec.Size(), "a complex value read as decimal")}
	l.add(&Call{Routine: ConvertFromText, Args: []Value{&Addr{Of: l.textItem(text)}, &Addr{Of: l.complexItem(dec, temp)}}})
	l.copyComplex(l.placedAt(at, t, nil), l.placedAt(temp, dec, nil))
}

// placedAt is a Placed expression for a place of type t already worked out,
// of, if it isn't nil, the expression whose storage it is in.
func (l *lowerer) placedAt(at Mem, t sema.Type, of sema.Expr) *sema.Placed {
	p := &sema.Placed{Of: of, T: t}

	if l.placed == nil {
		l.placed = map[*sema.Placed]Mem{}
	}

	l.placed[p] = at

	return p
}

// steady is a place made safe to use twice: an index computed into a
// temporary, so that storing one part can't move the place of the other
// (a subscript reading the array being stored).
func (l *lowerer) steady(at Mem) Mem {
	switch at.Index.(type) {
	case nil, *Const, *Load:
		return at
	}

	temp := l.temporary(Temporary, 4, "a complex element's index")
	l.add(&Assign{To: Mem{Slot: temp}, Value: at.Index})
	at.Index = &Load{From: Mem{Slot: temp}, W: Long}

	return at
}

// storeComplex stores a complex value at a complex target of the same type
// (sema converted it).
func (l *lowerer) storeComplex(target, e sema.Expr) {
	defer l.forgetShared()()

	t := target.Type()
	to := l.placedAt(l.steady(l.placeOf(target)), t, target)

	if p, ok := e.(*sema.Pair); ok {
		l.storePair(to, p)

		return
	}

	l.copyComplex(to, e)
}

// copyComplex stores the complex value e, a place or a ComplexOp, at the
// target to: copied whole when the types are the same, else part by part,
// each converted.
func (l *lowerer) copyComplex(to *sema.Placed, e sema.Expr) {
	t := to.Type()

	if e.Type() == t {
		n := t.Size()
		l.add(&Move{To: Text{At: l.placed[to], Length: n}, From: Text{At: l.complexPlace(e), Length: n}})

		return
	}

	from := l.placedAt(l.complexPlace(e), e.Type(), e)
	part := t.Real()
	l.store(&sema.Part{Of: to}, convertedTo(&sema.Part{Of: from}, part))
	l.store(&sema.Part{Of: to, Imag: true}, convertedTo(&sema.Part{Of: from, Imag: true}, part))
}

// convertedTo is a real value as a store of type t takes it: as it is when
// its kind is t's (or both are FLOAT), which the store lines up, else
// converted (a Convert, as sema writes one).
func convertedTo(e sema.Expr, t sema.Type) sema.Expr {
	if u := e.Type(); u.Kind == t.Kind || u.IsFloat() && t.IsFloat() {
		return e
	}

	return &sema.Convert{Operand: e, T: t}
}

// storePair stores a Pair's two parts at the complex place to: when either
// part is a constant, which reads nothing, the other first and it last;
// otherwise the real part into a temporary, the imaginary part, then the
// temporary, so that neither part's value reads a part already changed.
func (l *lowerer) storePair(to *sema.Placed, p *sema.Pair) {
	re, im := &sema.Part{Of: to}, &sema.Part{Of: to, Imag: true}
	_, reConst := p.Re.(*sema.Const)
	_, imConst := p.Im.(*sema.Const)

	switch {
	case imConst:
		l.store(re, p.Re)
		l.store(im, p.Im)
	case reConst:
		l.store(im, p.Im)
		l.store(re, p.Re)
	default:
		part := p.T.Real()
		temp := l.placedAt(Mem{Slot: l.temporary(Temporary, part.Size(), "a complex value's real part")}, part, nil)
		l.store(temp, p.Re)
		l.store(im, p.Im)
		l.store(re, temp)
	}
}

// forgetShared returns a function that forgets the Shared values computed
// since it was called: a complex value's parts read each of its operands
// twice, Shared, and the next statement that lowers the same tree (a DO's
// test lowered again) must compute them again, its temporaries given back.
func (l *lowerer) forgetShared() func() {
	before := map[*sema.Shared]bool{}
	for s := range l.shared {
		before[s] = true
	}

	return func() {
		for s := range l.shared {
			if !before[s] {
				delete(l.shared, s)
			}
		}
	}
}

// holdComplex holds a complex value for several targets: a variable where
// it is, anything else in a temporary of its own.
func (l *lowerer) holdComplex(e sema.Expr) held {
	defer l.forgetShared()()

	if _, ok := e.(*sema.Ref); ok {
		return held{cplx: l.placeOf(e), isComplex: true}
	}

	t := e.Type()
	at := Mem{Slot: l.temporary(Temporary, t.Size(), "a complex value for a statement")}
	to := l.placedAt(at, t, nil)

	if p, ok := e.(*sema.Pair); ok {
		l.storePair(to, p)
	} else {
		l.copyComplex(to, e)
	}

	return held{cplx: at, isComplex: true}
}

// storeHeldComplex stores a held value at a place of type t when either is
// complex: a complex value at a complex place, copied or converted part by
// part; a complex one at a real place, its real part (A.6). A real value
// is never held for a complex place: sema converted it to a Pair.
func (l *lowerer) storeHeldComplex(to Mem, t sema.Type, h held) {
	switch {
	case !h.isComplex && h.isText:
		// A string read as a complex value.
		l.fromText(h.text, t, to)

		return
	case !h.isComplex:
		panic("ir: a real value held for a complex place")
	}

	from := l.placedAt(h.cplx, h.typ, nil)

	switch {
	case t.Kind == sema.Character:
		// IBM's text of both parts.
		n := sema.TextLength(h.typ)
		dst := Text{At: Mem{Slot: l.temporary(Temporary, n, "a converted value")}, Length: n}
		l.toText(l.complexItem(h.typ, h.cplx), dst)
		l.storeText(to, t, dst)
	case t.IsArithmetic():
		l.store(l.placedAt(to, t, nil), convertedTo(&sema.Part{Of: from}, t))
	case !t.IsComplex():
		// A bit string or a picture: the real part's conversion.
		l.storeHeld(to, t, l.holdValue(&sema.Part{Of: from}))
	default:
		l.copyComplex(l.placedAt(to, t, nil), from)
	}
}

// complexOp computes a ComplexOp into a temporary of its own, and returns
// the temporary's place.
func (l *lowerer) complexOp(e *sema.ComplexOp) Mem {
	f := e.T.Format
	at := Mem{Slot: l.temporary(Temporary, e.T.Size(), "a complex value")}
	to := Floating{At: at, Format: f, Complex: true}

	arg := func(i int) Floating {
		return Floating{At: l.complexPlace(e.Args[i]), Format: f, Complex: true}
	}

	switch e.Op {
	case sema.ComplexDiv:
		if f == vaxfloat.H {
			l.add(&MathCall{Routine: complexQuotients[f], To: to, Args: []Floating{arg(0), arg(1)}})

			break
		}

		l.add(&Power{Routine: complexQuotients[f], To: to, Base: arg(0), Real: arg(1)})
	case sema.ComplexPowInt:
		if f == vaxfloat.H {
			// PLIG$CHPOWJ takes its integer by reference: a longword.
			n := Mem{Slot: l.temporary(Temporary, 4, "an integer exponent")}
			l.add(&Assign{To: n, Value: l.long(e.Args[1])})
			l.add(&MathCall{Routine: complexIntPowers[f], To: to, Args: []Floating{arg(0)}, Long: &n})

			break
		}

		base := arg(0)
		l.add(&Power{Routine: complexIntPowers[f], To: to, Base: base, Integer: l.long(e.Args[1])})
	case sema.ComplexPow:
		l.add(&MathCall{Routine: complexPowers[f], To: to, Args: []Floating{arg(0), arg(1)}})
	case sema.ComplexFn:
		l.add(&MathCall{Routine: ComplexFunction(e.Fn, f), To: to, Args: []Floating{arg(0)}})
	}

	return at
}
