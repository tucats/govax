package ir

// /CHECK=BOUNDS (docs/planning/PHASE-132 - PLI compiler usability.md,
// Decision 4): a subscript outside its dimension's bounds, or a SUBSTR's
// start or length outside its string, is the ERROR condition, raised by
// PLIG$ERROR with a code whose cause is ONCODE: PLI$_SUBRANGEn for the
// n-th subscript, PLI$_SUBSTR2 and PLI$_SUBSTR3 for SUBSTR's second and
// third arguments (the User's Guide's messages; VMS's choice between
// SUBRANGE and SUBRANGEn isn't known, govax's is the one that says more).
// Without /CHECK nothing is checked, and a reference outside its array or
// string reaches whatever is there, as the manual allows.
//
// A constant subscript out of range is sema's compile-time SUBRANGE
// error, so only computed ones are checked here.

// PLIG$ERROR's codes for /CHECK.
const (
	// ErrorSubrange1 is the first subscript's; the n-th's is
	// ErrorSubrange1+n-1, through the eighth's.
	ErrorSubrange1 = 10

	// ErrorSubstr2 and ErrorSubstr3 are SUBSTR's second and third
	// arguments'.
	ErrorSubstr2 = 18
	ErrorSubstr3 = 19

	// ErrorSubrange is a subscript past the eighth's, PLI$_SUBRANGE.
	ErrorSubrange = 20
)

// subrangeCode is PLIG$ERROR's code for the subscript of dimension dim
// (from 0).
func subrangeCode(dim int) int64 {
	if dim < 8 {
		return int64(ErrorSubrange1 + dim)
	}

	return ErrorSubrange
}

// checking reports whether /CHECK=BOUNDS is in force.
func (l *lowerer) checking() bool {
	return l.ctx.opts.CheckBounds
}

// checkedLong is a value held in a temporary longword, so that a check and
// its use read it once computed: v itself if it is a constant.
func (l *lowerer) checkedLong(v Value, note string) Value {
	if _, ok := v.(*Const); ok {
		return v
	}

	slot := l.temporary(Temporary, 4, note)
	l.add(&Assign{To: Mem{Slot: slot}, Value: v})

	return &Load{From: Mem{Slot: slot}, W: Long}
}

// checkRange adds the check that low <= v <= high, raising ERROR with the
// code given if it fails.
func (l *lowerer) checkRange(v, low, high Value, code int64) {
	l.add(&When{
		If: &Or{
			Left:  &Cmp{Rel: Lt, Left: v, Right: low},
			Right: &Cmp{Rel: Gt, Left: v, Right: high},
		},
		Then: []Stmt{&Call{Routine: ErrorRoutine, Args: []Value{&Const{Value: code, W: Long}}}},
	})
}

// checkedSubscript is a computed subscript of dimension dim with constant
// bounds, checked against them under /CHECK.
func (l *lowerer) checkedSubscript(v Value, dim int, lower, upper int64) Value {
	if !l.checking() {
		return v
	}

	v = l.checkedLong(v, "a subscript")
	l.checkRange(v, &Const{Value: lower, W: Long}, &Const{Value: upper, W: Long}, subrangeCode(dim))

	return v
}

// checkSubstr adds SUBSTR's checks under /CHECK, given i-1 (skip), j if
// it was written (nil if not), and the string's length: 0 <= i-1 <=
// LENGTH(s), and 0 <= j <= LENGTH(s) - (i-1) (19.2).
func (l *lowerer) checkSubstr(skip, j, length Value) {
	zero := &Const{Value: 0, W: Long}

	l.checkRange(skip, zero, length, ErrorSubstr2)

	if j != nil {
		l.checkRange(j, zero, &Op{Kind: Sub, Left: length, Right: skip}, ErrorSubstr3)
	}
}
