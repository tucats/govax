// Package strfn implements the string built-in functions of PL/I, such as
// INDEX, TRANSLATE, and VERIFY, as Go functions on Go strings.
//
// The compiler sometimes has to compute a string function itself, instead of
// generating code for it. This package has the only definition for those
// cases:
//
//   - The preprocessor (internal/pli/prep) calls the functions for expressions
//     in % statements.
//   - Semantic analysis (internal/pli/sema) computes a function whose
//     arguments are all constants.
//   - Lowering and the optimizer (internal/pli/ir and internal/pli/opt) build
//     the tables that TRANSLATE, SEARCH, and VERIFY use at run time.
//
// The run-time library has the same functions in assembly language. Both
// must return the same results, because /OPTIMIZE and constant arguments
// decide which one computes a given expression.
//
// # Conventions
//
// A CHARACTER value is a Go string with a byte for each character. A BIT value
// is a string of the characters 0 and 1, with the first bit first
// (section 8.4 of the 1983 manual). Most functions work on either form.
//
// Positions start at 1, as in PL/I, and 0 means "not found". For example,
// Index("BANANA", "AN") is 2, and Index("BANANA", "X") is 0.
//
// Some functions have a companion that checks the arguments, such as
// [SubstrOK] for [Substr] and [CopyOK] for [Copy]. Call it first. A caller
// reports its own error when the arguments are not valid.
//
// The package imports nothing from the compiler, so any pass can use it.
//
// # Testing
//
// TestManualExamples checks the examples of the manual, and TestBits checks the
// functions on bit strings. If you change a function, verify that the routine
// in internal/plirtl still agrees with it. The programs of testdata/pli test
// that routine.
package strfn
