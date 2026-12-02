package sema

import (
	"errors"
	"fmt"
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// The arithmetic and conversion built-in functions (PHASE-123's A.9, the
// 1983 manual's chapter 19). Each is typed by its own rule, (p,q) being
// its argument's precision and scale:
//
//	ABS(x)                  x's type
//	SIGN(x)                 FIXED BINARY(31): -1, 0, or 1
//	MAX(x,y), MIN(x,y)      FLOAT: the derived type; FIXED: the derived base,
//	                        (min(31, max(px-qx,py-qy) + q), q), q = max(qx,qy)
//	MOD(u,w)                FLOAT: the derived type; FIXED: the derived base,
//	                        (min(31, pw-qw+q), q), q = max(qu,qw);
//	                        u - w·FLOOR(u/w), and MOD(u,0) is u
//	FLOOR, CEIL, TRUNC(x)   FLOAT: x's type; FIXED: x's base, (min(31,p-q+1), 0)
//	ROUND(x,k)              x FIXED DECIMAL with q > 0: (max(1,min(p-q+k+1,31)), k),
//	                        half away from zero
//	ADD, MULTIPLY,          the derived base and mode, of precision (p,q) given
//	DIVIDE(x,y,p[,q])       as constants (q 0 if not, none for FLOAT)
//	BINARY, DECIMAL(x[,p[,q]])   FIXED or FLOAT as x, of that base; (p,q) or
//	                        x's converted precision (A.5)
//	FIXED(x,p[,q]), FLOAT(x,p)   of x's base
//
// Each is written as simply as the IR can compute it. The conversion
// built-ins, TRUNC of a FIXED value, FLOOR and CEIL of an integer, and ROUND
// to as many digits as x has or more are a Convert (the conversion's own
// truncation is what they ask for). ADD and MULTIPLY are the operation in its
// derived type, exact unless the 31-digit cap cut it, converted to (p,q);
// DIVIDE is the division done straight at (p,q), whose scale sets how far
// the IR shifts the dividend (a decimal one done at its natural scale first
// when q is smaller, since a dividend can't be shifted right exactly).
// The rest are a BuiltinCall, which the IR computes with a test or two
// (ir's lowerbuiltin.go).
//
// Constant arguments are folded, exactly for FIXED, and for FLOAT from the
// arguments rounded to the result's format, as the instructions would see
// them, the result rounded once. Worked through: MAX(1.5, 2) is
// DEC(min(31, max(1,1)+1), 1) = DEC(2,1), 2.0; MOD(-7, 3) is
// -7 - 3·FLOOR(-7/3) = -7 - 3·(-3) = 2, DEC(1); ROUND(2.345, 2) is
// DEC(max(1, min(4-3+2+1, 31)), 2) = DEC(4,2), 2.35.

// builtinCall is one reference of a built-in function, its arguments not
// yet analyzed: the name, where it stands, and what is in its parentheses.
type builtinCall struct {
	name string
	pos  source.Pos
	args []ast.Expr
}

// arithBuiltins are the built-ins this file and builtinmath.go type, by name.
var arithBuiltins map[string]func(*analyzer, *builtinCall) Expr

func init() {
	arithBuiltins = map[string]func(*analyzer, *builtinCall) Expr{
		"ABS":      (*analyzer).absBuiltin,
		"SIGN":     (*analyzer).signBuiltin,
		"MAX":      func(a *analyzer, c *builtinCall) Expr { return a.extremeBuiltin(c, FnMax) },
		"MIN":      func(a *analyzer, c *builtinCall) Expr { return a.extremeBuiltin(c, FnMin) },
		"MOD":      (*analyzer).modBuiltin,
		"FLOOR":    func(a *analyzer, c *builtinCall) Expr { return a.wholeBuiltin(c, FnFloor) },
		"CEIL":     func(a *analyzer, c *builtinCall) Expr { return a.wholeBuiltin(c, FnCeil) },
		"TRUNC":    func(a *analyzer, c *builtinCall) Expr { return a.wholeBuiltin(c, FnTrunc) },
		"ROUND":    (*analyzer).roundBuiltin,
		"ADD":      func(a *analyzer, c *builtinCall) Expr { return a.operationBuiltin(c, Add) },
		"MULTIPLY": func(a *analyzer, c *builtinCall) Expr { return a.operationBuiltin(c, Mul) },
		"DIVIDE":   func(a *analyzer, c *builtinCall) Expr { return a.operationBuiltin(c, Div) },
		"BINARY":   (*analyzer).convertBuiltin,
		"DECIMAL":  (*analyzer).convertBuiltin,
		"FIXED":    (*analyzer).convertBuiltin,
		"FLOAT":    (*analyzer).convertBuiltin,
	}

	for name, m := range mathFunctions {
		arithBuiltins[name] = func(a *analyzer, c *builtinCall) Expr { return a.mathBuiltin(c, m.fn) }
	}
}

// builtinValue is the value of a reference of the built-in function name,
// with args (nil for a reference without parentheses), and whether this
// phase computes the built-in at all.
func (a *analyzer) builtinValue(name string, pos source.Pos, args []ast.Expr) (Expr, bool) {
	if full, ok := builtinAliases[name]; ok {
		name = full
	}

	f := arithBuiltins[name]
	if f == nil {
		f = stringBuiltins[name]
	}

	if f == nil {
		f = boundBuiltins[name]
	}

	if f == nil {
		f = ibmStringBuiltins[name]
	}

	if f == nil {
		f = ibmIntegerBuiltins[name]
	}

	if f == nil {
		f = complexBuiltins[name]
	}

	if f == nil && reducers[name] {
		f = (*analyzer).arrayReduce
	}

	if f == nil {
		return nil, false
	}

	return f(a, &builtinCall{name: name, pos: pos, args: args}), true
}

// argCount reports whether a built-in was given from least to most
// arguments, with BUILTINARGS if not.
func (a *analyzer) argCount(c *builtinCall, least, most int) bool {
	n := len(c.args)
	if n >= least && n <= most {
		return true
	}

	want := fmt.Sprintf("%d arguments", least)

	switch {
	case most == least+1:
		want = fmt.Sprintf("%d or %d arguments", least, most)
	case most > least:
		want = fmt.Sprintf("from %d to %d arguments", least, most)
	case least == 1:
		want = "1 argument"
	}

	a.report("BUILTINARGS", c.pos, c.name, fmt.Sprintf("%s, not %d", want, n))

	return false
}

// arithArg analyzes a built-in's argument i, which must be arithmetic: a
// character string is converted to FIXED DECIMAL(31,0) with NOTARITH
// (arithOperand). A broken argument is returned as it is.
func (a *analyzer) arithArg(c *builtinCall, i int) Expr {
	return a.arithOperand(a.expr(c.args[i]), "as "+c.name+"'s argument")
}

// arithArgs analyzes a built-in's first n arguments, all arithmetic, and
// reports whether every one is good.
func (a *analyzer) arithArgs(c *builtinCall, n int) ([]Expr, bool) {
	args := make([]Expr, n)
	good := true

	for i := range args {
		args[i] = a.arithArg(c, i)
		good = good && args[i].Type().Kind != Invalid
	}

	return args, good
}

// absBuiltin types ABS(x).
func (a *analyzer) absBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.numericArg(c, 0)
	t := x.Type()

	if t.Kind == Invalid {
		return x
	}

	if t.IsComplex() {
		return a.complexAbs(c, x)
	}

	if k, ok := x.(*Const); ok {
		v, good := a.valueIn(k, t)
		if !good {
			return &broken{pos: c.pos}
		}

		return a.ratConst(c, v.Abs(v), t)
	}

	return &BuiltinCall{Fn: FnAbs, Args: []Expr{x}, T: t, Pos: c.pos}
}

// signBuiltin types SIGN(x).
func (a *analyzer) signBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.numericArg(c, 0)
	t := x.Type()

	if t.Kind == Invalid {
		return x
	}

	if t.IsComplex() {
		return a.complexAbs(c, x)
	}

	if k, ok := x.(*Const); ok {
		v, good := a.valueIn(k, t)
		if !good {
			return &broken{pos: c.pos}
		}

		return &Const{T: Binary(MaxBinary), Value: big.NewInt(int64(v.Sign())), Pos: c.pos}
	}

	return &BuiltinCall{Fn: FnSign, Args: []Expr{x}, T: Binary(MaxBinary), Pos: c.pos}
}

// extremeBuiltin types MAX(x,y) or MIN(x,y), by fn: two arguments in
// VAX-11 PL/I (A.13).
func (a *analyzer) extremeBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	args, good := a.arithArgs(c, 2)
	if !good {
		return &broken{pos: c.pos}
	}

	x, y := args[0], args[1]

	t, ok := a.pairType(c, x.Type(), y.Type(), func(l, r Type) Type {
		q := max(l.Scale, r.Scale)

		return fixedResult(l.Kind, max(l.Precision-l.Scale, r.Precision-r.Scale)+q, q)
	})
	if !ok {
		return &broken{pos: c.pos}
	}

	kx, xConst := x.(*Const)
	ky, yConst := y.(*Const)

	if xConst && yConst {
		vx, good1 := a.valueIn(kx, t)
		vy, good2 := a.valueIn(ky, t)

		if !good1 || !good2 {
			return &broken{pos: c.pos}
		}

		if cmp := vy.Cmp(vx); fn == FnMax && cmp > 0 || fn == FnMin && cmp < 0 {
			vx = vy
		}

		return a.ratConst(c, vx, t)
	}

	return a.pairCall(c, fn, x, y, t)
}

// modBuiltin types MOD(u,w).
func (a *analyzer) modBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	args, good := a.arithArgs(c, 2)
	if !good {
		return &broken{pos: c.pos}
	}

	u, w := args[0], args[1]

	t, ok := a.pairType(c, u.Type(), w.Type(), func(l, r Type) Type {
		q := max(l.Scale, r.Scale)

		return fixedResult(l.Kind, max(1, r.Precision-r.Scale+q), q)
	})
	if !ok {
		return &broken{pos: c.pos}
	}

	ku, uConst := u.(*Const)
	kw, wConst := w.(*Const)

	if uConst && wConst {
		vu, good1 := a.valueIn(ku, t)
		vw, good2 := a.valueIn(kw, t)

		if !good1 || !good2 {
			return &broken{pos: c.pos}
		}

		if vw.Sign() == 0 {
			return a.ratConst(c, vu, t)
		}

		quotient := new(big.Rat).SetInt(whole(new(big.Rat).Quo(vu, vw), FnFloor))

		return a.ratConst(c, new(big.Rat).Sub(vu, quotient.Mul(quotient, vw)), t)
	}

	return a.pairCall(c, FnMod, u, w, t)
}

// pairType is the type MAX, MIN, or MOD of operands of types l and r has:
// FLOAT of their derived type, or FIXED of their derived base by fixed,
// given the operands as that base sees them (a decimal integer as binary).
// A scaled decimal operand with a binary one is MIXEDSCALE, as for any
// operation.
func (a *analyzer) pairType(c *builtinCall, l, r Type, fixed func(l, r Type) Type) (Type, bool) {
	t, problem := arithResult(Add, l, r, a.gFloat)
	if problem != "" {
		a.report(problem, c.pos, c.name)

		return invalid, false
	}

	if t.IsFloat() {
		return t, true
	}

	if t.Kind == FixedBinary {
		l, r = asBinary(l), asBinary(r)
	}

	return fixed(l, r), true
}

// pairCall is the BuiltinCall of MAX, MIN, or MOD of type t, its operands
// made t's kind: FLOAT of t's type, or binary.
func (a *analyzer) pairCall(c *builtinCall, fn Fn, x, y Expr, t Type) Expr {
	x, y = a.ofKind(x, t), a.ofKind(y, t)
	if x.Type().Kind == Invalid || y.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{x, y}, T: t, Pos: c.pos}
}

// ofKind is an operand of a computation in type t made of t's kind, as an
// operation's operands are: FLOAT ones of t's type, a decimal integer met
// by binary made binary (arithmetic's toFloat and toBinary).
func (a *analyzer) ofKind(e Expr, t Type) Expr {
	switch {
	case t.IsFloat():
		return a.toFloat(e, t)
	case t.Kind == FixedBinary:
		return a.toBinary(e)
	}

	return e
}

// wholeBuiltin types FLOOR(x), CEIL(x), or TRUNC(x), by fn.
func (a *analyzer) wholeBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.arithArg(c, 0)
	xt := x.Type()

	if xt.Kind == Invalid {
		return x
	}

	t := xt
	if xt.IsFixed() {
		t = Fixed(xt.Kind, min(MaxDecimal, xt.Precision-xt.Scale+1), 0)
	}

	if k, ok := x.(*Const); ok {
		v, good := a.valueIn(k, xt)
		if !good {
			return &broken{pos: c.pos}
		}

		return a.ratConst(c, new(big.Rat).SetInt(whole(v, fn)), t)
	}

	if xt.IsFixed() && (xt.Scale <= 0 || fn == FnTrunc) {
		return &Convert{Operand: x, T: t}
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{x}, T: t, Pos: c.pos}
}

// whole is r made an integer by fn's rule: FnFloor toward minus infinity,
// FnCeil toward plus infinity, anything else toward zero.
func whole(r *big.Rat, fn Fn) *big.Int {
	q, m := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))

	switch {
	case fn == FnFloor && m.Sign() < 0:
		q.Sub(q, big.NewInt(1))
	case fn == FnCeil && m.Sign() > 0:
		q.Add(q, big.NewInt(1))
	}

	return q
}

// roundBuiltin types ROUND(x,k): x FIXED DECIMAL with a scale factor
// (A.14's question 5: anything else is BUILTINTYPE), k a constant from 0 to
// 31.
func (a *analyzer) roundBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 2, 2) {
		return &broken{pos: c.pos}
	}

	x := a.arithArg(c, 0)
	xt := x.Type()

	k, ok := integerConstant(c.args[1])

	switch {
	case !ok:
		a.reportUnlessBad(c.args[1], "CONPREC", c.args[1].Position(), c.name, "second")

		return &broken{pos: c.pos}
	case k < 0 || k > MaxDecimal:
		a.report("BADSCALE", c.args[1].Position(), c.name+"'s result", 0, MaxDecimal)

		return &broken{pos: c.pos}
	case xt.Kind == Invalid:
		return x
	case xt.Kind != FixedDecimal || xt.Scale <= 0:
		a.report("BUILTINTYPE", x.Position(), c.name, "a FIXED DECIMAL value with a scale factor", "a "+xt.String()+" value")

		return &broken{pos: c.pos}
	}

	digits := int(k)
	t := Fixed(FixedDecimal, max(1, min(xt.Precision-xt.Scale+digits+1, MaxDecimal)), digits)

	if kx, isConst := x.(*Const); isConst {
		return a.fixedConst(c, roundedRat(kx.Rat(), digits), t)
	}

	if digits >= xt.Scale {
		return &Convert{Operand: x, T: t}
	}

	return &BuiltinCall{Fn: FnRound, Args: []Expr{x}, T: t, Pos: c.pos}
}

// roundedRat is r rounded to k decimal places, half away from zero, as
// ASHP rounds by adding 5 to the first digit it drops.
func roundedRat(r *big.Rat, k int) *big.Rat {
	scale := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(k)), nil))
	n := new(big.Rat).Mul(r, scale)

	q, m := new(big.Int).QuoRem(n.Num(), n.Denom(), new(big.Int))

	// |m|/denominator ≥ 1/2 rounds the magnitude up.
	if twice := new(big.Int).Mul(new(big.Int).Abs(m), big.NewInt(2)); twice.Cmp(n.Denom()) >= 0 {
		q.Add(q, big.NewInt(int64(n.Sign())))
	}

	return new(big.Rat).Quo(new(big.Rat).SetInt(q), scale)
}

// operationBuiltin types ADD, MULTIPLY, or DIVIDE(x,y,p[,q]), op being the
// operation.
func (a *analyzer) operationBuiltin(c *builtinCall, op Op) Expr {
	if !a.argCount(c, 3, 4) {
		return &broken{pos: c.pos}
	}

	args, good := a.arithArgs(c, 2)
	if !good {
		return &broken{pos: c.pos}
	}

	x, y := args[0], args[1]

	derived, problem := arithResult(op, x.Type(), y.Type(), a.gFloat)
	if problem != "" {
		a.report(problem, c.pos, c.name)

		return &broken{pos: c.pos}
	}

	t, ok := a.resultType(c, derived.Kind, 2)
	if !ok {
		return &broken{pos: c.pos}
	}

	kx, xConst := x.(*Const)
	ky, yConst := y.(*Const)

	if xConst && yConst {
		if t.IsFloat() {
			return a.foldFloat(c.pos, op, kx, ky, t)
		}

		r := new(big.Rat)

		switch op {
		case Add:
			r.Add(kx.Rat(), ky.Rat())
		case Mul:
			r.Mul(kx.Rat(), ky.Rat())
		default:
			if ky.Rat().Sign() == 0 {
				a.report("CONSTZERODIV", c.pos)

				return &broken{pos: c.pos}
			}

			r.Quo(kx.Rat(), ky.Rat())
		}

		return a.fixedConst(c, r, t)
	}

	switch {
	case t.IsFloat():
		x, y = a.toFloat(x, t), a.toFloat(y, t)
	case op != Div:
		return a.converted(c, a.arithmetic(c.pos, op, x, y), t)
	case t.Kind == FixedBinary:
		x, y = a.toBinary(x), a.toBinary(y)
	}

	if x.Type().Kind == Invalid || y.Type().Kind == Invalid {
		return &broken{pos: c.pos}
	}

	if op == Div && t.IsFixed() {
		return a.fixedDivide(x, y, t)
	}

	return &Arith{Op: op, Left: x, Right: y, T: t}
}

// fixedDivide is DIVIDE(x,y,p,q) of FIXED operands of t's kind: the
// division done at t's scale, which sets the shift of the dividend (A.8),
// unless that is a shift the IR can't do. A decimal dividend would be
// shifted right, losing digits before the division where truncating the
// quotient loses them after: then the division is done at its natural
// scale, q1-q2, and the quotient truncated. A binary one shifted past a
// quadword's 63 bits is divided at a scale 63 bits from the dividend's
// and the quotient shifted the rest of the way.
func (a *analyzer) fixedDivide(x, y Expr, t Type) Expr {
	natural := x.Type().Scale - y.Type().Scale

	switch {
	case t.Kind == FixedDecimal && t.Scale < natural:
		return &Convert{Operand: &Arith{Op: Div, Left: x, Right: y, T: Fixed(FixedDecimal, MaxDecimal, natural)}, T: t}
	case t.Kind == FixedBinary && t.Scale-natural > 63:
		return &Convert{Operand: &Arith{Op: Div, Left: x, Right: y, T: Fixed(FixedBinary, MaxBinary, natural+63)}, T: t}
	}

	return &Arith{Op: Div, Left: x, Right: y, T: t}
}

// resultType is the type of kind a built-in's precision arguments give,
// from argument at: p, and q if it is given (FIXED only), each an integer
// constant (CONPREC) in 8.2.5's ranges, as a declaration's are; FLOAT past
// D_floating without /G_FLOAT made 53 bits or 15 digits (FLOATPREC).
func (a *analyzer) resultType(c *builtinCall, kind Kind, at int) (Type, bool) {
	who := c.name + "'s result"
	float := kind == FloatBinary || kind == FloatDecimal

	limit := MaxBinary

	switch kind {
	case FloatBinary:
		limit = MaxFloatBinary
	case FloatDecimal:
		limit = MaxFloatDecimal
	}

	p, ok := integerConstant(c.args[at])

	switch {
	case !ok:
		a.reportUnlessBad(c.args[at], "CONPREC", c.args[at].Position(), c.name, "precision")

		return invalid, false
	case p < 1 || p > int64(limit):
		a.report("BADPRECISION", c.args[at].Position(), who, limit)

		return invalid, false
	}

	if float {
		if len(c.args) > at+1 {
			a.report("FLOATSCALE", c.args[at+1].Position(), who)

			return invalid, false
		}

		if most := floatLimit(kind == FloatBinary, false); !a.gFloat && int(p) > most {
			a.report("FLOATPREC", c.args[at].Position(), who, p, most)

			p = int64(most)
		}

		return Float(kind, int(p), a.gFloat), true
	}

	if len(c.args) <= at+1 {
		return Fixed(kind, int(p), 0), true
	}

	low := int64(-MaxBinary)
	if kind == FixedDecimal {
		low = 0
	}

	q, ok := integerConstant(c.args[at+1])

	switch {
	case !ok:
		a.reportUnlessBad(c.args[at+1], "CONPREC", c.args[at+1].Position(), c.name, "scale factor")

		return invalid, false
	case q < low || q > p:
		a.report("BADSCALE", c.args[at+1].Position(), who, low, p)

		return invalid, false
	}

	return Fixed(kind, int(p), int(q)), true
}

// convertBuiltin types BINARY(x[,p[,q]]), DECIMAL(x[,p[,q]]), FIXED(x,p[,q]),
// or FLOAT(x,p): x converted to the type they name (A.5's rules).
func (a *analyzer) convertBuiltin(c *builtinCall) Expr {
	least, most := 1, 3

	switch c.name {
	case "FIXED":
		least = 2
	case "FLOAT":
		least, most = 2, 2
	}

	if !a.argCount(c, least, most) {
		return &broken{pos: c.pos}
	}

	// A string argument has a type of its own (12.4.2): a character string
	// FIXED DECIMAL(31,0), a bit string FIXED BINARY(31,0), so that
	// DECIMAL(char) and FLOAT(char,p), FLOAT DECIMAL(p), need no other
	// precision, and FLOAT(bit,p) is FLOAT BINARY(p). The result's type is
	// found from that, and the string converted straight to it, exact
	// until its one truncation or rounding (Phase 124's A.5), with no
	// warning: a conversion built-in is how not to be warned.
	x := a.expr(c.args[0])

	var str Expr

	switch t := x.Type(); t.Kind {
	case Character:
		str, x = x, &Convert{Operand: x, T: textOperand}
	case Bit:
		str, x = x, &Convert{Operand: x, T: Binary(MaxBinary)}
	}

	x = a.arithOperand(x, "as "+c.name+"'s argument")
	xt := x.Type()

	if xt.Kind == Invalid {
		return x
	}

	binary := xt.IsBinary()

	switch c.name {
	case "BINARY":
		binary = true
	case "DECIMAL":
		binary = false
	}

	kind := map[[2]bool]Kind{
		{false, false}: FixedDecimal, {false, true}: FixedBinary,
		{true, false}: FloatDecimal, {true, true}: FloatBinary,
	}[[2]bool{xt.IsFloat() || c.name == "FLOAT", binary}]

	if c.name == "FIXED" {
		kind = map[bool]Kind{false: FixedDecimal, true: FixedBinary}[binary]
	}

	var (
		t  Type
		ok bool
	)

	if len(c.args) > 1 {
		t, ok = a.resultType(c, kind, 1)
	} else {
		t, ok = a.convertedType(c, xt, kind)
	}

	if !ok {
		return &broken{pos: c.pos}
	}

	switch {
	case str != nil && str.Type().Kind == Character:
		converted, good := a.fromText(str, t)
		if !good {
			return &broken{pos: c.pos}
		}

		return converted
	case str != nil:
		converted, good := a.fromBits(str, t)
		if !good {
			return &broken{pos: c.pos}
		}

		return converted
	}

	return a.converted(c, x, t)
}

// convertedType is the type BINARY(x) or DECIMAL(x) converts x's type to,
// kind, with no precision given: A.5's converted precisions. A scaled FIXED
// DECIMAL x has none in binary (A.9: BINARY must be given a precision).
func (a *analyzer) convertedType(c *builtinCall, xt Type, kind Kind) (Type, bool) {
	p, q := xt.Precision, xt.Scale

	switch {
	case xt.Kind == kind:
		return xt, true
	case kind == FixedBinary && q != 0:
		a.report("BUILTINARGS", c.pos, c.name+" of a scaled FIXED DECIMAL value", "a precision, "+c.name+"(x,p)")

		return invalid, false
	case kind == FixedBinary:
		return Binary(BinaryFromDecimal(p)), true
	case kind == FixedDecimal && q < 0:
		return Decimal(min(MaxDecimal, DecimalFromBinary(p-q))), true
	case kind == FixedDecimal:
		return Fixed(FixedDecimal, min(MaxDecimal, DecimalFromBinary(p)), (100*q+331)/332), true
	case kind == FloatBinary:
		return Float(FloatBinary, min(bitsOfDigits(p), floatLimit(true, a.gFloat)), a.gFloat), true
	}

	return Float(FloatDecimal, min(xt.DecimalPrecision(), floatLimit(false, a.gFloat)), a.gFloat), true
}

// converted is a built-in's value e made type t: a constant converted now,
// a value of type t as it is, any other a Convert.
func (a *analyzer) converted(c *builtinCall, e Expr, t Type) Expr {
	switch k, ok := e.(*Const); {
	case e.Type().Kind == Invalid:
		return e
	case ok:
		converted, good := a.convertConst(k, t)
		if !good {
			return &broken{pos: c.pos}
		}

		converted.Pos = c.pos

		return converted
	case e.Type() == t:
		return e
	}

	return &Convert{Operand: e, T: t}
}

// valueIn is an arithmetic constant's value as a computation in type t
// sees it: a FIXED one's exactly, for FLOAT the value rounded to t's format
// (a constant too large for it CONSTOVERFLOW, too small zero).
func (a *analyzer) valueIn(k *Const, t Type) (*big.Rat, bool) {
	if !t.IsFloat() {
		return k.Rat(), true
	}

	v, err := floatOf(k, t.Format)
	if errors.Is(err, vaxfloat.ErrOverflow) {
		a.report("CONSTOVERFLOW", k.Pos, k.Literal(), t.String())

		return nil, false
	}

	return v.Rat(), true
}

// ratConst is a built-in's folded value r as a constant of arithmetic type
// t.
func (a *analyzer) ratConst(c *builtinCall, r *big.Rat, t Type) Expr {
	if !t.IsFloat() {
		return a.fixedConst(c, r, t)
	}

	v, err := vaxfloat.Round(t.Format, vaxfloat.FromRat(r))

	switch {
	case errors.Is(err, vaxfloat.ErrOverflow):
		a.report("CONSTOVERFLOW", c.pos, "the result", t.String())

		return &broken{pos: c.pos}
	case errors.Is(err, vaxfloat.ErrUnderflow):
		a.report("CONSTUNDERFLOW", c.pos, "the result", t.String())
	}

	return &Const{T: t, Float: v, Pos: c.pos}
}

// fixedConst is r as a constant of FIXED type t, its excess fractional
// digits truncated (A.1.1); one too large for t is CONSTOVERFLOW, as the
// same built-in of variables would be FIXEDOVERFLOW.
func (a *analyzer) fixedConst(c *builtinCall, r *big.Rat, t Type) Expr {
	n := scaled(r, t)
	if !fitsFixed(n, t) {
		a.report("CONSTOVERFLOW", c.pos, literal(r, t), t.String())

		return &broken{pos: c.pos}
	}

	return &Const{T: t, Value: n, Pos: c.pos}
}
