// Package mthfn is the mathematics of MTHRTL's functions (internal/mthrtl):
// the square root, exponential, logarithms, trigonometric and hyperbolic
// functions and their inverses, each computed on arbitrary-precision numbers
// and rounded once to an F, D, G, or H_floating value. It knows nothing of
// the machine: internal/mthrtl makes the MTH$ routines a program calls from
// these functions, and a compiler folding a constant argument (the PL/I
// compiler's SQRT(2E0)) calls the same function, so its value is the
// routine's to the bit.
//
// # Files
//
// engine.go is the functions on arbitrary-precision numbers (math/big's
// big.Float), written once for every format; explog.go is the square root,
// exponential, and logarithm functions; trig.go, on enginetrig.go's part of
// the engine, is the trigonometric functions and their inverses, in radians
// and degrees; hyperbolic.go, on enginehyper.go's, is the hyperbolic
// functions. This file has the function types, the domain errors, and the
// exported names.
package mthfn

import (
	"fmt"

	"github.com/tucats/govax/internal/vaxfloat"
	"github.com/tucats/govax/internal/vmsdef"
)

// Function computes one of the library's functions of one floating argument,
// rounded to format f. Its error says why it has no result:
// vaxfloat.ErrOverflow or vaxfloat.ErrUnderflow, or a DomainError.
type Function func(f vaxfloat.Format, x vaxfloat.Value) (vaxfloat.Value, error)

// BinaryFunction is a function of two floating arguments: MTH$ATAN2's sine and
// cosine. Its errors are a Function's.
type BinaryFunction func(f vaxfloat.Format, a, b vaxfloat.Value) (vaxfloat.Value, error)

// PairFunction computes two results of one floating argument, rounded to
// format f: MTH$SINCOS's sine and cosine. The only error is
// vaxfloat.ErrUnderflow, for a first result too small for the format, and the
// results are still good: that first result is 0.0, and the second is right.
type PairFunction func(f vaxfloat.Format, x vaxfloat.Value) (first, second vaxfloat.Value, err error)

// The package's own names for the types, as its files were written.
type (
	function       = Function
	binaryFunction = BinaryFunction
	pairFunction   = PairFunction
)

// DomainError is an argument a function isn't defined on, as the condition
// value its routine signals (MTH$_SQUROONEG for a square root of a negative
// number).
type DomainError uint32

func (d DomainError) Error() string { return "argument out of the function's domain" }

// The domain errors.
var (
	ErrLogZeroNeg = DomainError(vmsdef.LibrarySymbols["MTH$_LOGZERNEG"])
	ErrSqrtNeg    = DomainError(vmsdef.LibrarySymbols["MTH$_SQUROONEG"])
	ErrInvalidArg = DomainError(vmsdef.LibrarySymbols["MTH$_INVARGMAT"])

	// ErrNoAngle is MTH$_INVARGMAT for ATAN2 of (0, 0), which is the one
	// failure of an H routine that leaves the result through its first
	// argument untouched, on VMS 7.1 (testdata/mth77): the others store the
	// reserved operand there first. errors.Is finds ErrInvalidArg in it.
	ErrNoAngle = fmt.Errorf("%w: no angle at the origin", ErrInvalidArg)
)

// The package's own names for the errors.
var (
	errLogZeroNeg = ErrLogZeroNeg
	errSqrtNeg    = ErrSqrtNeg
	errInvalidArg = ErrInvalidArg
	errNoAngle    = ErrNoAngle
)

// The functions, by the routine family each computes: Sqrt is MTH$SQRT,
// MTH$DSQRT, MTH$GSQRT, and MTH$HSQRT, the format the caller's.
var (
	Sqrt  Function = squareRoot
	Exp   Function = exp
	Log   Function = naturalLog
	Log2  Function = base2Log
	Log10 Function = base10Log

	Sin  Function = sine
	Cos  Function = cosine
	Tan  Function = tangent
	SinD Function = sineDegrees
	CosD Function = cosineDegrees
	TanD Function = tangentDegrees

	SinCos  PairFunction = sineCosine
	SinCosD PairFunction = sineCosineDegrees

	Asin  Function = arcSine
	Acos  Function = arcCosine
	Atan  Function = arcTangent
	AsinD Function = arcSineDegrees
	AcosD Function = arcCosineDegrees
	AtanD Function = arcTangentDegrees

	Atan2  BinaryFunction = arcTangent2
	Atan2D BinaryFunction = arcTangent2Degrees

	Sinh  Function = hyperbolicSine
	Cosh  Function = hyperbolicCosine
	Tanh  Function = hyperbolicTangent
	Atanh Function = arcHyperbolicTangent
)

// The engine's functions on big.Float values, at a precision in bits, that
// MTHRTL's complex functions and OTS$ powers are built on, with the
// precision a format's routines work at and the one rounding to the format.
var (
	Exponential      = exponential
	Logarithm        = logarithm
	SinCosBig        = sinCos
	SinhCoshBig      = sinhCosh
	Atan2Big         = arcTan2
	NewFloat         = newFloat
	Rounded          = rounded
	WorkingPrecision = workingPrecision
)

// The engine's working precisions: ScratchBits is what a function works at
// beyond the precision it was asked for, ExponentialOutOfRange the exponent
// of an argument too large for any format's exponential.
const (
	ScratchBits           = scratchBits
	ExponentialOutOfRange = exponentialOutOfRange
)
