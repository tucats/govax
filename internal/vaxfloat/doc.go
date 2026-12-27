// Package vaxfloat implements VAX floating point: the four VAX formats, their
// layouts in memory, and arithmetic that is rounded as a VAX rounds it. It also
// converts to and from the IEEE, IBM, and CRAY formats.
//
// The package has no dependency on the CPU and imports nothing from govax. Every
// part of govax that needs a VAX floating value uses it, including the processor
// (internal/cpu), the assembler, the mathematics library (internal/mthrtl), and
// the FORTRAN and PL/I compilers when they evaluate constant expressions.
//
// # The need for a separate implementation
//
// VAX formats are not IEEE formats, so the float64 type of Go cannot represent
// them exactly. D_floating has 56 significant bits, and float64 has 53. The
// rounding also differs. A result that lies exactly between two values rounds
// away from zero on a VAX. IEEE arithmetic rounds it to the even one. Do not
// calculate a VAX result in float64. The error appears only in the last bit, and
// only for some operands.
//
// # The formats
//
// Each [Format] is a sign bit, a biased exponent, and a fraction with a hidden
// leading 1 bit. The value is 0.1fff...f (binary) times 2 to the power
// (exponent - bias), so the fraction is always at least one half:
//
//	format  size  exponent bits  bias   fraction bits  precision
//	F       4     8              128    23             24
//	D       8     8              128    55             56
//	G       8     11             1024   52             53
//	H       16    15             16384  112            113
//
// If the exponent field is zero, the sign decides the meaning. With the sign
// clear, the value is zero, whatever the fraction holds. With the sign set, it is
// a reserved operand, and an instruction that reads it takes a fault. A VAX has
// no infinities, no NaNs, no denormalized numbers, and no negative zero.
//
// In memory the bits are stored as 16-bit words. The word with the sign and the
// exponent comes first, at the lowest address, and the low byte of each word
// comes first. If the bytes are read as a little-endian integer, as the CPU
// reads any operand, the words are therefore in the opposite order from their
// significance. For example, 1.5 in F_floating is the longword ^X000040C0, not
// ^X40C00000.
//
// # Values and rounding
//
// The package works with the following two types:
//
//   - [Bits] is an operand as it lies in memory.
//   - [Value] is an exact number that belongs to no format. It is held as a
//     big.Float and never changes after it is created.
//
// [Unpack] converts Bits to a Value, and [Pack] converts back. [Add], [Sub],
// [Mul], [Div], and [Sqrt] round the exact result once, to the format that the
// caller names. Rounding twice can change the last bit, so a new operation must
// also round once. [MulExact] and [AddExact] do not round, for a caller that
// combines several steps.
//
// An operation reports [ErrReserved], [ErrOverflow], [ErrUnderflow], or
// [ErrDivideByZero]. The caller decides what the condition means. internal/cpu
// turns it into a VAX exception, and a compiler turns it into a diagnostic.
//
// # Files
//
// The files are as follows:
//
//   - format.go: the formats and their bit layouts.
//   - value.go: Value, conversion, rounding, and the basic operations.
//   - emod.go and poly.go: the EMOD and POLY instructions, which keep extra bits
//     in their intermediate results.
//   - power.go: integer powers and complex arithmetic, in the order of steps that
//     the run-time library uses. The compilers use the same code, so a constant
//     expression has the value that the program would calculate.
//   - model.go: the Fortran 90 numeric inquiry functions, such as EPSILON.
//   - foreign.go: the IEEE, IBM, and CRAY formats.
//   - grid.go: rounding to any format in any rounding mode.
//
// # Testing
//
// TestVMSVectors checks results against the vectors in vms_vectors_test.go,
// which come from instructions that ran on VMS 7.1 (testdata/insn35). Rounding
// ties and the limits of each format have tests of their own.
//
// # Further reading
//
// The VAX Architecture Reference Manual defines the formats and the instructions.
// The design is in docs/planning/PHASE-35 - octaword instructions.md, and the
// foreign formats are in docs/planning/PHASE-114 - FORTRAN CONVERT.md.
package vaxfloat
