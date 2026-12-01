package sema

// The result-type table: the type of every arithmetic operation, the one
// place PL/I's rules for it live (docs/planning/PHASE-123 - PLI
// arithmetic.md, A.4; PHASE-119's Decision 7).
//
// 12.4.1 gives the derived base and scale of two operands: BINARY if either
// is BINARY, else DECIMAL; FLOAT if either is FLOAT, else FIXED. "All
// arithmetic operations except exponentiation are performed in the derived
// type of the two operands", and their results have that type. Neither VAX
// manual gives the derived precision of an operator, so it comes from IBM's
// tables (the review accepted each):
//
//	operands                       +  -                          *               /
//	DEC(p1,q1), DEC(p2,q2)         1+max(p1-q1,p2-q2)+q, q=max   1+p1+p2, q1+q2  N, N-p1+q1-q2   Tables 26, 27
//	BIN(p1), BIN(p2), unscaled     1+max(p1,p2)                  1+p1+p2         M, an integer   Table 26 (RULES(ANS))
//	BIN(p1,q1), BIN(p2,q2), scaled 1+max(p1-q1,p2-q2)+q, q=max   1+p1+p2, q1+q2  M, M-p1+q1-q2   Table 28 (RULES(IBM))
//	FLOAT, either                  FLOAT of the derived base, precision the larger    Table 25
//
// with M = N = 31, and every FIXED precision capped there (so that a result
// can pass 31 digits only by FIXEDOVERFLOW). A FIXED DECIMAL(p) operand
// meeting a binary one counts as FIXED BINARY(1+⌈3.32·p⌉) (Table 26's r);
// a scaled one may not meet FIXED BINARY at all (8.2.2.3, MIXEDSCALE). A
// decimal operand meeting FLOAT BINARY counts ⌈3.32·p⌉ bits (Table 25).
//
// Worked through: FIXED DECIMAL(5,2) + (3,1) is DEC(1+max(3,2)+2, 2) =
// DEC(6,2). FIXED DECIMAL(5,2) / (3,1) is DEC(31, 31-5+2-1) = DEC(31,27).
// 1/3 is DEC(31,30), and 25 + 1/3 is DEC(min(31, 1+max(1,2)+30), 30) =
// DEC(31,30), whose one integral digit can't hold 25: FIXEDOVERFLOW, IBM's
// famous example. With I FIXED BINARY(15), I+1 is BIN(1+max(15,5)) =
// BIN(16), the constant 1 counting as BIN(5). FIXED BINARY(31) + FLOAT
// BINARY(24) is FLOAT BINARY(31), D: the larger precision wins (8.2.3).

// arithResult is the type of left op right for Add, Sub, Mul, and Div, and
// "" or the identification of the message that says why there is none.
// gFloat is the compilation's /G_FLOAT.
func arithResult(op Op, left, right Type, gFloat bool) (Type, string) {
	switch {
	case left.IsFloat() || right.IsFloat():
		return floatResult(left, right, gFloat), ""
	case left.Kind == FixedDecimal && right.Kind == FixedDecimal:
		return decimalResult(op, left, right), ""
	case mixedScale(left, right):
		return invalid, "MIXEDSCALE"
	}

	return binaryResult(op, asBinary(left), asBinary(right)), ""
}

// mixedScale reports whether a scaled FIXED DECIMAL operand meets a FIXED
// BINARY one, which 8.2.2.3 forbids: "You cannot use fixed-point decimal
// data with a nonzero scale factor in calculations with binary integer
// variables" (8.2.1 calls every FIXED BINARY variable an integer one).
func mixedScale(left, right Type) bool {
	scaledDecimal := func(t Type) bool { return t.Kind == FixedDecimal && t.Scale != 0 }

	return scaledDecimal(left) && right.Kind == FixedBinary || scaledDecimal(right) && left.Kind == FixedBinary
}

// decimalResult is Tables 26 and 27's FIXED DECIMAL result.
func decimalResult(op Op, l, r Type) Type {
	p1, q1, p2, q2 := l.Precision, l.Scale, r.Precision, r.Scale

	switch op {
	case Add, Sub:
		q := max(q1, q2)

		return fixedResult(FixedDecimal, 1+max(p1-q1, p2-q2)+q, q)
	case Mul:
		return fixedResult(FixedDecimal, 1+p1+p2, q1+q2)
	}

	// A negative scale, which FIXED DECIMAL can't have, is made 0
	// (unconfirmed; A.4's third choice).
	return fixedResult(FixedDecimal, MaxDecimal, MaxDecimal-p1+q1-q2)
}

// binaryResult is Table 26's (both unscaled) or Table 28's (either scaled)
// FIXED BINARY result. Unscaled division is an integer, truncated toward
// zero (RULES(ANS), Phase 120's review).
func binaryResult(op Op, l, r Type) Type {
	p1, q1, p2, q2 := l.Precision, l.Scale, r.Precision, r.Scale

	switch op {
	case Add, Sub:
		q := max(q1, q2)

		return fixedResult(FixedBinary, 1+max(p1-q1, p2-q2)+q, q)
	case Mul:
		return fixedResult(FixedBinary, 1+p1+p2, q1+q2)
	}

	if q1 == 0 && q2 == 0 {
		return Binary(MaxBinary)
	}

	return fixedResult(FixedBinary, MaxBinary, MaxBinary-p1+q1-q2)
}

// fixedResult is a FIXED result of precision p and scale q, kept in what
// FIXED can hold: p at most 31; a scale past p (a capped product's) made p,
// dropping fractional digits as an assignment would (A.1.1); a decimal
// scale at least 0, a binary one at least -31 (unconfirmed: the tables
// leave the scale as it comes).
func fixedResult(kind Kind, p, q int) Type {
	p = min(p, MaxBinary)
	q = min(q, p)

	if kind == FixedDecimal {
		q = max(q, 0)
	} else {
		q = max(q, -MaxBinary)
	}

	return Fixed(kind, p, q)
}

// floatResult is Table 25's FLOAT result: the derived base, precision the
// larger of the operands' counted in it, capped at the format's limit.
func floatResult(left, right Type, gFloat bool) Type {
	kind := FloatDecimal
	if left.IsBinary() || right.IsBinary() {
		kind = FloatBinary
	}

	p := max(floatPrecision(left, kind), floatPrecision(right, kind))

	return Float(kind, min(p, floatLimit(kind == FloatBinary, gFloat)), gFloat)
}

// floatPrecision is an arithmetic operand's precision as a FLOAT of kind
// counts it: a decimal one's digits as ⌈3.32·p⌉ bits when the kind is
// binary, anything else its own.
func floatPrecision(t Type, kind Kind) int {
	if kind == FloatBinary && !t.IsBinary() {
		return bitsOfDigits(t.Precision)
	}

	return t.Precision
}

// floatLimit is the largest FLOAT precision (Table 8-3): 113 bits or 34
// digits under /G_FLOAT, 53 or 15 without it.
func floatLimit(binary, gFloat bool) int {
	switch {
	case binary && gFloat:
		return MaxFloatBinary
	case binary:
		return MaxDBinary
	case gFloat:
		return MaxFloatDecimal
	}

	return MaxDDecimal
}

// asBinary is a FIXED operand as a binary one sees it: a FIXED DECIMAL(p)
// as FIXED BINARY(1+⌈3.32·p⌉), at most 31 (Table 26's r). Only an unscaled
// decimal operand meets a binary one (mixedScale).
func asBinary(t Type) Type {
	if t.Kind == FixedDecimal {
		return Binary(BinaryFromDecimal(t.Precision))
	}

	return t
}

// bitsOfDigits is ⌈3.32·p⌉, the bits p decimal digits take (IBM's rule;
// 3.32 is log₂10 rounded), done in hundredths so that no floating point
// rounding can move the ceiling.
func bitsOfDigits(p int) int { return (332*p + 99) / 100 }

// compareType is the type two arithmetic operands are compared in: their
// derived type (12.2.2, 12.4.1), the same as for + (the precision doesn't
// matter to a comparison, only the base and the scales).
func compareType(left, right Type, gFloat bool) (Type, string) {
	return arithResult(Add, left, right, gFloat)
}
