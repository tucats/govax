package sema

import (
	"errors"
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Complex data, IBM's COMPLEX mode, a govax extension
// (docs/planning/PHASE-136 - PLI COMPLEX.md, Part A).
//
// A complex value is two values of one real arithmetic type side by side
// in storage, the real part first: COMPLEX FLOAT BINARY(53) is two
// D_floating (or G_floating) quadwords, as FORTRAN's COMPLEX*16 is. The VAX
// has no complex instructions, so analysis splits complex arithmetic into
// real arithmetic on the parts, which the rest of the compiler already
// knows how to type, convert, fold, and lower (A.11's decision 2). A
// complex expression is one of three forms:
//
//   - a place: a variable, an element, a function's value (Ref, Elem,
//     FuncCall), whose parts are Part nodes, the imaginary one the place
//     moved past the real one;
//   - a Pair: two real expressions, the parts, built by this file with the
//     analyzer's own arithmetic, so each derived type, each conversion,
//     FIXED's scales, and constant folding are the real rules. A constant,
//     38+27I, is a Pair of two constants;
//   - a ComplexOp: a value the IR computes into a temporary by calling a
//     routine (a FLOAT quotient, a power, a mathematical built-in).
//
// A part used more than once (each of a product's operands' parts is used
// twice) is computed once, Shared, unless it is a constant or a variable's
// part, which cost nothing to read again.
//
// IBM's rules (A.4): the operands' base, scale, and precision are the real
// rules', and a real operand is complex with an imaginary part of 0 of its
// own type. With y = (a, b) and z = (c, d):
//
//	y + z = (a + c, b + d)          y - z = (a - c, b - d)
//	y * z = (a*c - b*d, b*c + a*d)
//	y / z = ((a*c + b*d) / (c*c + d*d), (b*c - a*d) / (c*c + d*d))
//
// each part computed in the operands' derived types and converted to the
// result's part type, the real derived type of the two operands' parts.
// FIXED quotients follow the formula exactly (A.10's question 2); a FLOAT
// one is OTS$DIVC's (A.8). An operand that is real makes its zero part drop
// out: (a, b) * c is (a*c, b*c) and (a, b) / c is (a/c, b/c), which for
// FIXED is the formula's value exactly and for FLOAT the more exact
// (A.10's question 5).

// Pair is a complex value of type T as its two parts, Re and Im, real
// expressions of T's part type exactly (pair makes them so).
type Pair struct {
	Re, Im Expr
	T      Type
}

// Part is the real part, or with Imag the imaginary part, of a complex
// value that has a place: a variable, an element, a function's value, a
// ComplexOp's temporary, or any of those Shared or Placed. Its type is the
// value's part type. As an assignment's target it is IBM's REAL and IMAG
// pseudovariables.
type Part struct {
	Of   Expr
	Imag bool
}

// Placed stands for a value of type T whose place the IR has worked out
// already and holds (internal/pli/ir's placed map): so the IR can store a
// complex value's two parts through two Parts of one place without
// computing its subscripts twice. Of is the expression it was, if any,
// whose storage it is in (for the IR's overlap tests). Sema never makes
// one.
type Placed struct {
	Of Expr
	T  Type
}

// ComplexOpKind is what a ComplexOp computes.
type ComplexOpKind int

// The operations a ComplexOp computes.
const (
	// ComplexDiv is Args[0] / Args[1], both of T: OTS$DIVC, OTS$DIVCD_R3,
	// OTS$DIVCG_R3, or PLIGRTL's PLIG$DIVCH.
	ComplexDiv ComplexOpKind = iota

	// ComplexPowInt is Args[0] ** Args[1], Args[0] of T and Args[1] a
	// FIXED BINARY(31) integer: OTS$POWCJ and its kind.
	ComplexPowInt

	// ComplexPow is Args[0] ** Args[1], both of T: PLIGRTL's PLIG$CPOW,
	// IBM's special cases, then OTS$POWCC and its kind.
	ComplexPow

	// ComplexFn is the mathematical built-in Fn of Args[0], of T: MTHRTL's
	// MTH$Cx (SQRT, EXP, LOG, SIN, COS), or PLIGRTL's for H_floating.
	ComplexFn
)

// ComplexOp is a complex FLOAT value of type T the IR computes by calling
// a routine, into a temporary of its own.
type ComplexOp struct {
	Op   ComplexOpKind
	Fn   Fn
	Args []Expr
	T    Type
	Pos  source.Pos
}

// complexOpNames are the operations as the dump writes them.
var complexOpNames = map[ComplexOpKind]string{
	ComplexDiv: "CDIV", ComplexPowInt: "CPOWJ", ComplexPow: "CPOW", ComplexFn: "CFN",
}

func (e *Pair) Type() Type      { return e.T }
func (e *Part) Type() Type      { return e.Of.Type().Real() }
func (e *Placed) Type() Type    { return e.T }
func (e *ComplexOp) Type() Type { return e.T }

func (e *Pair) Position() source.Pos { return e.Re.Position() }
func (e *Part) Position() source.Pos { return e.Of.Position() }
func (e *Placed) Position() source.Pos {
	if e.Of == nil {
		return source.Pos{}
	}

	return e.Of.Position()
}
func (e *ComplexOp) Position() source.Pos { return e.Pos }

// zeroOf is a constant 0 of the real arithmetic type t: a real operand's
// imaginary part.
func zeroOf(t Type, pos source.Pos) *Const {
	if t.IsFloat() {
		return &Const{T: t, Float: vaxfloat.FromInt(0), Pos: pos, Exact: true}
	}

	return &Const{T: t, Value: new(big.Int), Pos: pos}
}

// parts are a complex expression's real and imaginary parts, each a real
// expression; a real one's are itself and 0 of its type. A place's parts
// are Parts of it, of it Shared when it calls a function (a function's
// value, an element with one in a subscript) or is a ComplexOp, so it is
// computed once for both.
func (a *analyzer) parts(e Expr) (re, im Expr) {
	t := e.Type()

	switch x := e.(type) {
	case *Pair:
		return x.Re, x.Im
	case *broken:
		return e, e
	}

	if !t.IsComplex() {
		return e, zeroOf(t, e.Position())
	}

	if _, ok := e.(*ComplexOp); ok {
		e = &Shared{Of: e}
	} else {
		e = once(e)
	}

	return &Part{Of: e}, &Part{Of: e, Imag: true}
}

// reusable is a part that an expression is about to use twice: a constant,
// a variable's part, or a value already computed once as it is, anything
// else Shared, so that it is computed once.
func reusable(e Expr) Expr {
	switch x := e.(type) {
	case *Const, *Ref, *Shared, *Placed, *broken:
		return e
	case *Part:
		if _, ok := x.Of.(*Shared); ok {
			return e
		}

		if r, ok := x.Of.(*Ref); ok && r.Locator == nil {
			return e
		}
	}

	return &Shared{Of: e}
}

// toPart is a real value made exactly the part type t: as it is if it is
// of t; a constant converted now; anything else converted when the program
// runs.
func (a *analyzer) toPart(e Expr, t Type) Expr {
	switch u := e.Type(); {
	case u.Kind == Invalid, u == t:
		return e
	}

	if c, ok := e.(*Const); ok {
		converted, good := a.convertConst(c, t)
		if !good {
			return &broken{pos: c.Pos}
		}

		return converted
	}

	return &Convert{Operand: e, T: t}
}

// pair is the complex value of type t whose parts are re and im, each made
// t's part type; broken if either part is.
func (a *analyzer) pair(re, im Expr, t Type) Expr {
	re, im = a.toPart(re, t.Real()), a.toPart(im, t.Real())
	if re.Type().Kind == Invalid || im.Type().Kind == Invalid {
		return &broken{pos: re.Position()}
	}

	return &Pair{Re: re, Im: im, T: t}
}

// complexType is the type of left op right when either is complex: the real
// derived type of their parts (arith.go's table), complex; "" or the
// message that says why there is none.
func (a *analyzer) complexType(op Op, lt, rt Type) (Type, string) {
	t, problem := arithResult(op, lt.Real(), rt.Real(), a.gFloat)
	if problem != "" {
		return invalid, problem
	}

	return ComplexOf(t), ""
}

// complexArith types + - * / with a complex operand (the file's comment).
// left and right are arithmetic, real or complex, the other operand
// converted already where it was a string.
func (a *analyzer) complexArith(opPos source.Pos, op Op, left, right Expr) Expr {
	pos := left.Position()

	t, problem := a.complexType(op, left.Type(), right.Type())
	if problem != "" {
		a.report(problem, opPos, op.String())

		return &broken{pos: pos}
	}

	arith := func(op Op, l, r Expr) Expr { return a.arithmetic(opPos, op, l, r) }
	lc, rc := left.Type().IsComplex(), right.Type().IsComplex()
	ra, ia := a.parts(left)
	rb, ib := a.parts(right)

	switch op {
	case Add, Sub:
		re := arith(op, ra, rb)

		switch {
		case !rc:
			return a.pair(re, ia, t)
		case !lc && op == Add:
			return a.pair(re, ib, t)
		case !lc:
			return a.pair(re, a.negate(ib, opPos), t)
		}

		return a.pair(re, arith(op, ia, ib), t)

	case Mul:
		switch {
		case !rc:
			rb = reusable(rb)

			return a.pair(arith(Mul, ra, rb), arith(Mul, ia, rb), t)
		case !lc:
			ra = reusable(ra)

			return a.pair(arith(Mul, ra, rb), arith(Mul, ra, ib), t)
		}

		ra, ia, rb, ib = reusable(ra), reusable(ia), reusable(rb), reusable(ib)

		return a.pair(
			arith(Sub, arith(Mul, ra, rb), arith(Mul, ia, ib)),
			arith(Add, arith(Mul, ia, rb), arith(Mul, ra, ib)), t)
	}

	// Division.
	if !rc {
		rb = reusable(rb)

		return a.pair(arith(Div, ra, rb), arith(Div, ia, rb), t)
	}

	if t.Real().IsFloat() {
		return a.complexDiv(opPos, left, right, t)
	}

	// FIXED: IBM's formula, in FIXED.
	ra, ia, rb, ib = reusable(ra), reusable(ia), reusable(rb), reusable(ib)
	den := reusable(arith(Add, arith(Mul, rb, rb), arith(Mul, ib, ib)))

	if !lc {
		// a real dividend's zero imaginary part drops out.
		return a.pair(arith(Div, arith(Mul, ra, rb), den), arith(Div, a.negate(arith(Mul, ra, ib), opPos), den), t)
	}

	return a.pair(
		arith(Div, arith(Add, arith(Mul, ra, rb), arith(Mul, ia, ib)), den),
		arith(Div, arith(Sub, arith(Mul, ia, rb), arith(Mul, ra, ib)), den), t)
}

// complexDiv is a FLOAT quotient of complex values of type t: two
// constants folded as OTS$DIVCx computes it, anything else a ComplexOp.
func (a *analyzer) complexDiv(opPos source.Pos, left, right Expr, t Type) Expr {
	left, right = a.asComplex(left, t), a.asComplex(right, t)
	if left.Type().Kind == Invalid || right.Type().Kind == Invalid {
		return &broken{pos: opPos}
	}

	if x, y, ok := constPairs(left, right); ok {
		return a.foldComplexDiv(opPos, x, y, t)
	}

	return &ComplexOp{Op: ComplexDiv, Args: []Expr{left, right}, T: t, Pos: opPos}
}

// constPairs reports whether both expressions are complex constants, and
// returns them.
func constPairs(x, y Expr) (*Pair, *Pair, bool) {
	p, pok := x.(*Pair)
	q, qok := y.(*Pair)

	if !pok || !qok || !isConstPair(p) || !isConstPair(q) {
		return nil, nil, false
	}

	return p, q, true
}

// isConstPair reports whether a Pair's parts are both constants.
func isConstPair(p *Pair) bool {
	_, re := p.Re.(*Const)
	_, im := p.Im.(*Const)

	return re && im
}

// foldComplexDiv is x / y for complex FLOAT constants of type t, as
// OTS$DIVCx computes it (vaxfloat.ComplexDivScaled, an instruction at a
// time); a division by (0, 0) is CONSTZERODIV, a part too large
// CONSTOVERFLOW.
func (a *analyzer) foldComplexDiv(pos source.Pos, x, y *Pair, t Type) Expr {
	f := t.Format
	value := func(e Expr) vaxfloat.Value {
		v, _ := floatOf(e.(*Const), f)

		return v
	}

	re, im, err := vaxfloat.ComplexDivScaled(f, value(x.Re), value(x.Im), value(y.Re), value(y.Im))

	switch {
	case errors.Is(err, vaxfloat.ErrDivideByZero):
		a.report("CONSTZERODIV", pos)

		return &broken{pos: pos}
	case errors.Is(err, vaxfloat.ErrOverflow):
		a.report("CONSTOVERFLOW", pos, "a part of the quotient", t.String())

		return &broken{pos: pos}
	}

	part := t.Real()

	return &Pair{Re: &Const{T: part, Float: re, Pos: pos}, Im: &Const{T: part, Float: im, Pos: pos}, T: t}
}

// asComplex is an arithmetic value, real or complex, as one of the complex
// type t exactly: itself if it is of t, else a Pair of its parts converted
// (a real value's imaginary part 0).
func (a *analyzer) asComplex(e Expr, t Type) Expr {
	if e.Type() == t {
		return e
	}

	re, im := a.parts(e)

	return a.pair(a.convertPart(re, t.Real()), a.convertPart(im, t.Real()), t)
}

// convertPart is a real value converted to the real arithmetic type t, of
// any kind: a constant now, any other when the program runs.
func (a *analyzer) convertPart(e Expr, t Type) Expr {
	from := e.Type()
	if from.Kind == Invalid || from == t {
		return e
	}

	if c, ok := e.(*Const); ok {
		converted, good := a.convertConst(c, t)
		if !good {
			return &broken{pos: c.Pos}
		}

		return converted
	}

	return &Convert{Operand: e, T: t}
}

// negate is -e of a real arithmetic value: a constant folded.
func (a *analyzer) negate(e Expr, pos source.Pos) Expr {
	if c, ok := e.(*Const); ok {
		return negate(c, pos)
	}

	if e.Type().Kind == Invalid {
		return e
	}

	return &Unary{Op: Neg, Operand: e, T: e.Type(), Pos: pos}
}

// complexNeg is prefix - of a complex value: each part negated.
func (a *analyzer) complexNeg(e Expr, pos source.Pos) Expr {
	re, im := a.parts(e)

	return a.pair(a.negate(re, pos), a.negate(im, pos), e.Type())
}

// complexCompare is left op right with a complex operand: = and ^= only
// (IBM, 63), each part compared in the parts' derived type, = true when
// both are equal, ^= when either differs; anything else COMPLEXUSE.
func (a *analyzer) complexCompare(opPos source.Pos, op Op, left, right Expr) Expr {
	if op != Eq && op != Ne {
		a.report("COMPLEXUSE", opPos, "in a comparison by "+op.String())

		return &broken{pos: left.Position()}
	}

	ra, ia := a.parts(left)
	rb, ib := a.parts(right)
	re := a.compare(opPos, op, ra, rb)
	im := a.compare(opPos, op, ia, ib)

	if re.Type().Kind == Invalid || im.Type().Kind == Invalid {
		return &broken{pos: left.Position()}
	}

	join := And
	if op == Ne {
		join = Or
	}

	rc, rconst := re.(*Const)
	ic, iconst := im.(*Const)

	switch {
	case rconst && iconst && join == And:
		return bitConst(rc.True() && ic.True(), opPos)
	case rconst && iconst:
		return bitConst(rc.True() || ic.True(), opPos)
	case rconst && rc.True() == (join == And):
		return im // the real parts leave it to the imaginary ones
	case rconst:
		return re // and settle it
	case iconst && ic.True() == (join == And):
		return re
	case iconst:
		return im
	}

	return &Logical{Op: join, Left: re, Right: im, T: bit1}
}

// imaginary is an imaginary constant, 27I (A.3): the number's type,
// complex, its real part 0.
func (a *analyzer) imaginary(e Expr) Expr {
	c, ok := e.(*Const)
	if !ok {
		return e
	}

	return &Pair{Re: zeroOf(c.T, c.Pos), Im: c, T: ComplexOf(c.T)}
}

// convertComplex is convertTo's work when either type is complex (A.6): a
// complex value to a complex type part by part; a real one to a complex
// type as its real part, the imaginary part 0; a complex one to a real
// type as its real part, the imaginary part ignored (an arithmetic, BIT,
// or PICTURE target alike).
func (a *analyzer) convertComplex(value Expr, to Type, pos source.Pos, warn string) (Expr, bool) {
	from := value.Type()

	switch {
	case from.IsComplex() && to.IsComplex():
		if from == to {
			return value, true
		}

		re, im := a.parts(value)
		re, ok1 := a.convertTo(re, to.Real(), pos, warn)
		im, ok2 := a.convertTo(im, to.Real(), pos, warn)

		if !ok1 || !ok2 {
			return value, false
		}

		v := a.pair(re, im, to)

		return v, v.Type().Kind != Invalid
	case to.IsComplex() && (from.IsArithmetic() || from.Kind == Picture || from.Kind == Bit):
		re, ok := a.convertTo(value, to.Real(), pos, warn)
		if !ok {
			return value, false
		}

		v := a.pair(re, zeroOf(to.Real(), value.Position()), to)

		return v, v.Type().Kind != Invalid
	case from.IsComplex() && (to.IsArithmetic() || to.Kind == Picture || to.Kind == Bit):
		re, _ := a.parts(value)

		return a.convertTo(re, to, pos, warn)
	case from.IsComplex() && to.Kind == Character:
		if warn != "" {
			a.report(warn, value.Position(), from.String(), to.String())
		}

		return a.complexText(value, to), true
	case to.IsComplex() && from.Kind == Character:
		if warn != "" {
			a.report(warn, value.Position(), from.String(), to.String())
		}

		return a.complexFromText(value, to)
	}

	a.notImpl(pos, "converting "+from.String()+" to "+to.String())

	return value, false
}

// complexPower is left ** right when either is complex (A.4): IBM's cases
// A and B for a complex FIXED base and a small unsigned integer constant,
// written as the products (power.go's products, each a complex product);
// otherwise FLOAT, the base complex of the operands' FLOAT type (Table 25,
// or the base's own when it is FLOAT and the exponent an integer, case C),
// to a real integer exponent by OTS$POWCJ's kind (ComplexPowInt), to any
// other, made complex, by PLIGRTL's PLIG$CPOWx (ComplexPow), IBM's
// special cases first. A constant base to a constant integer is folded as
// OTS$POWCJ computes it.
func (a *analyzer) complexPower(opPos source.Pos, left, right Expr) Expr {
	lt, rt := left.Type(), right.Type()
	integer := !rt.IsComplex() && rt.IsInteger()

	if n, ok := powerCount(right); ok && lt.IsComplex() && lt.Real().IsFixed() && (lt.Precision+1)*n-1 <= MaxDecimal {
		return a.products(opPos, left, n)
	}

	t := lt.Real()
	if !t.IsFloat() || !integer {
		t = floatResult(lt.Real(), rt.Real(), a.gFloat)
	}

	ct := ComplexOf(t)
	base := a.asComplex(a.floatParts(left, t), ct)

	if base.Type().Kind == Invalid {
		return base
	}

	if integer {
		exponent := right
		if rt.Kind == FixedDecimal {
			exponent = a.toBinary(right)
		}

		if exponent.Type().Kind == Invalid {
			return exponent
		}

		if folded := a.foldComplexPower(base, exponent, ct); folded != nil {
			return folded
		}

		return &ComplexOp{Op: ComplexPowInt, Args: []Expr{base, exponent}, T: ct, Pos: opPos}
	}

	exponent := a.asComplex(a.floatParts(right, t), ct)
	if exponent.Type().Kind == Invalid {
		return exponent
	}

	return &ComplexOp{Op: ComplexPow, Args: []Expr{base, exponent}, T: ct, Pos: opPos}
}

// floatParts is an arithmetic value, real or complex, whose parts are made
// FLOAT of type t when they are FIXED: as it is if they are FLOAT already
// (asComplex then converts their format).
func (a *analyzer) floatParts(e Expr, t Type) Expr {
	if e.Type().Real().IsFloat() {
		return e
	}

	if !e.Type().IsComplex() {
		return a.convertPart(e, t)
	}

	re, im := a.parts(e)

	return a.pair(a.convertPart(re, t), a.convertPart(im, t), ComplexOf(t))
}

// foldComplexPower is base ** exponent for a complex FLOAT constant base and
// an integer constant exponent, as OTS$POWCJ computes it (PowerBySquaring
// of OTS$MULCx's and OTS$DIVCx's step forms); nil when it isn't to be
// folded: anything but constants, 0 to a power of 0 or less, or a step
// that overflows, underflows, or divides by zero, all left to the routine.
func (a *analyzer) foldComplexPower(base, exponent Expr, t Type) Expr {
	p, ok := base.(*Pair)
	e, eok := exponent.(*Const)

	if !ok || !eok || !isConstPair(p) || !e.Rat().IsInt() || !e.Rat().Num().IsInt64() {
		return nil
	}

	f := t.Format

	x, err1 := floatOf(p.Re.(*Const), f)
	y, err2 := floatOf(p.Im.(*Const), f)
	n := e.Rat().Num().Int64()

	if err1 != nil || err2 != nil || x.IsZero() && y.IsZero() && n <= 0 {
		return nil
	}

	type cv struct{ re, im vaxfloat.Value }

	mul := func(l, r cv) (cv, error) {
		re, im, err := vaxfloat.ComplexMulSteps(f, l.re, l.im, r.re, r.im)

		return cv{re, im}, err
	}
	div := func(l, r cv) (cv, error) {
		re, im, err := vaxfloat.ComplexDivScaled(f, l.re, l.im, r.re, r.im)

		return cv{re, im}, err
	}

	v, err := vaxfloat.PowerBySquaring(cv{x, y}, cv{re: vaxfloat.FromInt(1)}, n, mul, div)
	if err != nil {
		return nil
	}

	part := t.Real()

	return &Pair{Re: &Const{T: part, Float: v.re, Pos: p.Re.Position()}, Im: &Const{T: part, Float: v.im, Pos: p.Re.Position()}, T: t}
}

// ComplexTextForm is a complex constant as the character string it
// converts to (IBM's rule, A.6): the real part's TextForm, then the
// imaginary part's without its leading blanks, always signed, then I, no
// blanks between, the whole right-justified in twice the real part's
// width and 1 (IBM's 2p+7 for FIXED DECIMAL(p,q), 2p+17 for FLOAT
// DECIMAL(p)): FIXED DECIMAL(2,1) 1.2+0.3I is "   1.2+0.3I". PLIGRTL's
// PLIG$$COMPLEX_TEXT makes the same.
func ComplexTextForm(p *Pair) string {
	re := TextForm(p.Re.(*Const))
	im := strings.TrimLeft(TextForm(p.Im.(*Const)), " ")

	if !strings.HasPrefix(im, "-") {
		im = "+" + im
	}

	text := re + im + "I"

	return strings.Repeat(" ", max(0, 2*len(re)+1-len(text))) + text
}

// complexText converts a complex value to a character target of type to:
// a constant now, its ComplexTextForm fitted to the target; any other a
// Convert to its TextLength's characters, which PLIGRTL's PLIG$CVT_TEXT
// makes when the program runs, and the target's store fits.
func (a *analyzer) complexText(value Expr, to Type) Expr {
	if p, ok := value.(*Pair); ok && isConstPair(p) {
		text := ComplexTextForm(p)

		return convertString(&Const{T: Char(len(text)), Text: text, Pos: p.Position()}, to)
	}

	return &Convert{Operand: value, T: Char(TextLength(value.Type()))}
}

// SplitComplex splits a string written as a complex value (A.6) into its
// real and imaginary parts' texts: the part after the central sign (a + or
// - neither first nor just after an E) and before a final I is the
// imaginary part, what is before it the real part; with an I and no
// central sign the real part is empty (0); with no I the whole is the real
// part and the imaginary part is empty. Blanks at either end are dropped.
// PLIGRTL's COMPLEX_FROM_TEXT splits by the same rule.
func SplitComplex(text string) (re, im string) {
	s := strings.Trim(text, " ")
	if s == "" || (s[len(s)-1] != 'I' && s[len(s)-1] != 'i') {
		return s, ""
	}

	s = s[:len(s)-1]

	for i := 1; i < len(s); i++ {
		if (s[i] == '+' || s[i] == '-') && s[i-1] != 'E' && s[i-1] != 'e' {
			return s[:i], s[i:]
		}
	}

	return "", s
}

// complexFromText converts a character value to the complex type to: a
// constant now, its parts read as A.1.4's numbers (CONSTCONV, and a
// conversion left to the program, if either isn't one); any other when the
// program runs, by PLIGRTL's PLIG$CVT_FROM_TEXT.
func (a *analyzer) complexFromText(value Expr, to Type) (Expr, bool) {
	c, isConst := value.(*Const)
	if !isConst {
		return &Convert{Operand: value, T: to}, true
	}

	reText, imText := SplitComplex(c.Text)
	parts := make([]Expr, 2)

	for i, text := range []string{reText, imText} {
		v, scale, ok := ParseNumber(text)
		if !ok {
			a.report("CONSTCONV", c.Pos, quoted(c.Text), to.String())

			return &Convert{Operand: value, T: to}, true
		}

		number := &Const{T: Fixed(FixedDecimal, max(1, len(new(big.Int).Abs(v).String())), scale), Value: v, Pos: c.Pos}

		converted, good := a.convertConst(number, to.Real())
		if !good {
			return &broken{pos: c.Pos}, false
		}

		parts[i] = converted
	}

	return &Pair{Re: parts[0], Im: parts[1], T: to}, true
}
