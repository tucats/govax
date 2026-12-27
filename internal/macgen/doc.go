// Package macgen writes MACRO-32 source files for the govax compilers.
//
// The FORTRAN and PL/I compilers translate a program to MACRO-32, the assembly
// language of the VAX, and the assembler (package asm) turns that into an
// object module. Each compiler chooses its own instructions, but both use this
// package to hold the instructions, improve them, and write them. The package
// knows nothing of either language.
//
// # The path of a routine
//
// A code generator fills a [Code] with the instructions and labels of one
// routine. The list then goes through these passes, and Write produces the
// text:
//
//	code generator -> Far -> Peephole -> Branches -> Code.Write -> Writer
//
// Each pass has one task:
//
//   - [Far] replaces a BRW that might not reach its target with a JMP. Only a
//     very long routine needs it.
//   - [Peephole] replaces single instructions with shorter ones. MOVL #0,R0
//     becomes CLRL R0.
//   - [Branches] shortens branches, removes jumps to jumps, and closes loops
//     with the loop instructions of the VAX (SOBGTR, AOBLEQ, and ACBL).
//
// The code generators always call Far. Peephole and Branches run only under
// /OPTIMIZE, from the lists of passes in the two opt packages. The optimizers
// add passes of their own that work on the same list.
//
// # Branch distances
//
// Many VAX branches hold the distance to the target in one signed byte, and
// so reach about 127 bytes. BRW has a word and reaches 32,767. A
// JMP reaches any address. The assembler does not correct a branch that is too
// short. A code generator does not know the distances, so it writes the long
// form, and Branches shortens it where that is safe.
//
// The decision rests on [Code.Bound], which returns the most bytes that an
// instruction can occupy. The sum of the bounds is an upper limit on the
// distance. A bound that is too small produces a program that does not
// assemble, so check the bound when a compiler starts to use a new operand
// form. TestBoundsHold in each opt package compares the bounds with what the
// assembler produces.
//
// Far must run before Branches. Branches relies on distances that only become
// shorter, and Far makes code longer.
//
// # What a pass may assume
//
// A pass that moves or combines references to a variable must know whether that
// is safe. The compiler states it in a [Variable]: whether the variable is
// volatile, and what storage it may share. The answer depends on the language.
// FORTRAN lets a compiler assume that a dummy argument overlaps nothing that is
// changed, and PL/I does not. An operand that has no Variable, and is not a
// register, must be left alone.
//
// # The layout of the file
//
// A [Writer] produces the file one line at a time, in the columns that MACRO
// programmers use: the opcode at column 8, the operands at 16, and a comment at
// 40. It never writes a line that MACRO cannot read. A line longer than 132
// characters is split, and control characters in a comment are made visible.
// Writer.SourceLineAt copies a line of the source program as a comment. Package
// dbgtable describes why the form of that comment matters.
//
// [Names] chooses the symbols. The variable I of the routine SQUARES is
// SQUARES.I. Neither language allows a period in a name, so these symbols cannot
// collide with others. A name longer than the 31 characters that MACRO accepts
// is given a numbered form. [ASCII] writes a text as the operands of .ASCII
// directives.
//
// # Testing
//
// The tests in this package check each rule on short pieces of code. The tests
// TestFortranOptimizerRandom and TestPLIOptimizerRandom in package console compile
// random programs with and without /OPTIMIZE and compare the results.
//
// docs/FORTRAN-INTERNALS.md and docs/PLI-INTERNALS.md describe the two compilers.
// docs/planning/PHASE-84 - FORTRAN optimizer.md and PHASE-131 - PLI optimizer.md
// explain the passes.
package macgen
