package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Exponentiation (PHASE-123's A.6). The VAX has no instruction for it, so
// a FLOAT power, sema's Power, is a call of one of MTHRTL's OTS$ routines,
// the ones FORTRAN's ** uses. They take their arguments by value, the
// values themselves in the argument list rather than their addresses: an F
// value or a longword one longword, a D or G value two, an H value four.
// The result comes back in registers, R0, R0:R1, or R0 to R3 for H, which
// the _R3 at the end of OTS$POWHJ_R3's name says it changes.
//
// The routine is chosen by the power's format and whether the exponent is
// an integer, which sema decided (sema's power.go):
//
//	format  integer exponent  FLOAT exponent
//	F       OTS$POWRJ         OTS$POWRR
//	D       OTS$POWDJ         OTS$POWDD
//	G       OTS$POWGJ         OTS$POWGG
//	H       OTS$POWHJ_R3      OTS$POWHH_R3
//
// So, with X FLOAT BINARY(24) and I FIXED BINARY(15), X**I is I made a
// longword and pushed, X pushed after it, CALLS #2,G^OTS$POWRJ, and MOVL R0
// into the result. A FIXED power to a small constant (IBM's cases A and B) never
// gets here: sema wrote it as multiplications.
//
// The routines raise the conditions: OTS$POWxJ of 0 to a power of 0 or
// less, and OTS$POWxx of a negative base or of 0 to a power of 0 or less,
// signal MTH$_UNDEXP; a result too large MTH$_FLOOVEMAT; one too small is
// 0, or, under OPTIONS(UNDERFLOW), whose FU the routines look at, an
// underflow condition. Until Phase 127's ON-units they reach VMS's
// catch-all.

// The OTS$ powers by format: of an integer exponent, and of a FLOAT one.
var (
	integerPowers = map[vaxfloat.Format]string{
		vaxfloat.F: "OTS$POWRJ", vaxfloat.D: "OTS$POWDJ", vaxfloat.G: "OTS$POWGJ", vaxfloat.H: "OTS$POWHJ_R3",
	}
	floatPowers = map[vaxfloat.Format]string{
		vaxfloat.F: "OTS$POWRR", vaxfloat.D: "OTS$POWDD", vaxfloat.G: "OTS$POWGG", vaxfloat.H: "OTS$POWHH_R3",
	}
)

// power lowers a Power into *into if it isn't nil and has no index (the
// call changes the registers an index would be in), else into a temporary,
// moved to *into afterwards if it was given.
func (l *lowerer) power(e *sema.Power, into *Floating) Floating {
	f := e.T.Format
	s := &Power{Base: l.fltAs(e.Base, f)}

	if e.Exponent.Type().IsFloat() {
		s.Routine, s.Real = floatPowers[f], l.fltAs(e.Exponent, f)
	} else {
		s.Routine, s.Integer = integerPowers[f], l.long(e.Exponent)
	}

	if into != nil && into.At.Index == nil {
		s.To = *into
	} else {
		s.To = l.floatTemp(f)
	}

	l.add(s)

	if into != nil && into.At.Index != nil {
		l.add(&FloatMove{To: *into, From: s.To})

		return *into
	}

	return s.To
}
