// Package macgen is what govax's compilers share of writing MACRO-32
// (PHASE-119's Decision 4, PHASE-120's subtask 2): the FORTRAN compiler
// (internal/fortran) and the PL/I compiler (internal/pli) each choose their
// own instructions, but both write them through this package.
//
//   - Writer lays out a .MAR file a line at a time, in the columns MACRO
//     programmers use (opcode at 8, operands at 16, a comment at 40), never
//     writing a line MACRO can't read: a long comment is split, control
//     characters are made visible, and a source line copied as a comment
//     (SourceLineAt) is continued.
//   - Code is a routine's instructions as a list, between the code
//     generator's choosing them and Writer's writing them, so that passes
//     can improve them. Bound says how many bytes an instruction can
//     assemble to at most, which is how a pass knows a branch reaches.
//   - Peephole and Branches are those passes: short forms of single
//     instructions (MOVL #0,R0 is CLRL R0), and short branches, threaded
//     jumps, and loops closed with SOBGTR, AOBLEQ, and ACBL.
//   - Names is the rule for a module's symbols: PREFIX.NAME, with a
//     numbered form past MACRO's 31 characters.
//
// The package knows nothing of either language. What a pass must know of a
// variable (whether it is volatile, what it may overlap) comes in as a
// Variable, which each compiler fills in by its language's rules: a FORTRAN
// dummy argument overlaps nothing that is changed, by the standard's rule,
// while a PL/I parameter may overlap anything.
package macgen
