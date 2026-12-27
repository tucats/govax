// Package mthrtl implements the routines of MTHRTL.EXE, the mathematics
// run-time library of VMS.
//
// It has the MTH$ routines, such as the square root, the logarithms, and the
// trigonometric functions. It also has the OTS$ routines for powers and
// complex arithmetic that VMS keeps with them. Any program may call them,
// whether it was written in MACRO, compiled by govax, or linked on VMS. The
// FORTRAN library (internal/ftnrtl) is separate and does not include them.
//
// # Path from a program to a routine
//
// A program's image refers to MTHRTL and an offset in its transfer vector, a
// table at the start of the image with one fixed entry for each routine. The
// offsets stay the same when the library changes, so an older program still
// finds its routines.
//
// The vector has 402 entries of 8 bytes, under 404 names
// (vmsdef.ImageSymbols). internal/rtlimage builds the MTHRTL.EXE in SYS$SHARE
// from its MACRO-32 sources (src/mth_*.mar). Behind each entry is a stub whose
// XFC instruction runs a Go routine from this package, found by a key that
// names the entry. A program run by the console reaches the same routine
// through a stub in system space, by a numeric code.
//
// An entry is reached in one of two ways, and its stub must match:
//
//   - By CALLS or CALLG, with an argument list and a call frame. The routine
//     is a corevms.ShimFunc. The MTH$ routines receive their arguments by
//     reference, and the OTS$ routines receive them by value.
//   - By JSB, with the arguments in registers and no call frame. The routine
//     is a corevms.JSBShimFunc. These are the MTH$ names that end in _Rn, where
//     n is the highest register that the routine may change. Names such as
//     OTS$POWHH_R3 are CALL entries. Their suffix describes a result in
//     registers R0 to R3.
//
// Every entry has a routine except MTH$$REDUCE_, which is internal to the VMS
// library. Its stubs signal the NOTIMPL message.
//
// # Conditions
//
// A routine with no result to return, such as the square root of a negative
// number, signals a condition such as MTH$_SQUROONEG (condition.go). In the
// image, the condition is raised by VAX code, as it is on VMS. The Go routine
// leaves it for its stub, and the stub calls the library's error routine,
// MTH$$SIGNAL. A condition handler therefore finds the same call frames that it
// would find on VMS.
//
// # Files
//
//   - routines.go has the tables of routines and [Register].
//   - function.go builds the routines of a table from a mathematical function
//     and a floating format. The functions themselves are in
//     internal/mthrtl/mthfn.
//   - float.go moves floating values between vaxfloat and the VAX's registers
//     and memory.
//   - floating.go has the simple functions, such as absolute value,
//     truncation, remainder, and conversion.
//   - integer.go has the functions of word and longword arguments, including
//     the bit functions.
//   - extreme.go has the maximum and minimum functions.
//   - complex.go has the functions of complex numbers.
//   - random.go has the random number generator.
//   - ots.go has the OTS$ routines. Their integer powers and complex
//     arithmetic are in internal/vaxfloat, which the FORTRAN compiler uses for
//     constants.
//
// # Adding or changing a routine
//
// Each routine is one row of a table in routines.go. The row has no code or
// offset, because both follow from the routine's name and the symbol table in
// internal/vmsdef. TestVector and TestTables check the rows, and
// TestRegisterLayouts checks the registers of the JSB entries. Change a
// mathematical function in mthfn, not here, so that the PL/I compiler computes
// the same constants.
//
// # Testing
//
// TestMTH77Oracle in internal/console compares the routines with the results of
// VMS 7.1 (testdata/mth77). See also "docs/planning/PHASE-77 - MTHRTL.md" and
// "docs/planning/PHASE-175 - RTL images.md".
package mthrtl
