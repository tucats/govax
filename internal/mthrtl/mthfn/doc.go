// Package mthfn computes the mathematical functions of MTHRTL, the VMS
// mathematics library.
//
// It has the square root, the exponential, the logarithms, and the
// trigonometric and hyperbolic functions and their inverses. A [Function] is
// given a floating format and an argument, and returns the result in that
// format. The formats are the four of the VAX (F, D, G, and H), from
// internal/vaxfloat.
//
// The package knows nothing of the machine. internal/mthrtl builds the MTH$
// routines that a program calls from these functions. The PL/I compiler calls
// the same functions to compute a constant such as SQRT(2E0), so the constant
// equals the routine's result to the last bit.
//
// # Method
//
// The Go math package is not suitable. Its results can differ in the last bit
// from one host to another, and a float64 can't hold every G or H value. Each
// function here therefore works on arbitrary-precision numbers (big.Float). It
// computes with 40 bits more than the format has and rounds once, at the end.
// The result is correctly rounded except in about one case in 2^40, where it
// differs by one unit in the last place.
//
// # Files
//
//   - mthfn.go has the function types, the errors, and the exported names.
//   - engine.go has the common part of the arithmetic, including the precisions
//     and the constants.
//   - explog.go has the square root, the exponential, and the logarithms.
//   - trig.go has the trigonometric functions, in radians and degrees, over
//     enginetrig.go.
//   - hyperbolic.go has the hyperbolic functions, over enginehyper.go.
//
// # Rules
//
//   - Set the precision of every big.Float with [NewFloat]. A big.Float with no
//     precision adopts that of its first operand.
//   - Round to the format only once. A second rounding can change the last bit.
//   - Do not change a value that a shared constant returns.
//   - Report an argument outside a function's domain as a [DomainError], whose
//     value is the condition that MTHRTL signals. Report a result out of range
//     as vaxfloat.ErrOverflow or vaxfloat.ErrUnderflow.
//
// The tests compare each function with a reference computed by another method
// (internal/mthrtl/mthfn/mthtest). See also
// "docs/planning/PHASE-77 - MTHRTL.md".
package mthfn
