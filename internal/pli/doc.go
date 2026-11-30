// Package pli is govax's PL/I compiler: it compiles a VAX-11 PL/I source
// program into a VAX MACRO-32 source file, which the MACRO command
// assembles and LINK links against GOVAX$PLIRTL, govax's PL/I run-time library
// (docs/planning/PHASE-119 - PLI support.md).
//
//	$ PLI METRIC               ! METRIC.PLI -> METRIC.MAR
//	$ MACRO METRIC             ! METRIC.MAR -> METRIC.OBJ
//	$ LINK METRIC              ! METRIC.OBJ + GOVAX$PLIRTL.EXE -> METRIC.EXE
//	$ RUN METRIC
//
// # How a compiler is put together
//
// A compiler is a series of passes. Each reads what the one before it
// produced and hands on something a step closer to machine code. govax's
// PL/I compiler has these, each in a package of its own beneath this one,
// with a doc comment that explains its pass (Decision 4):
//
//   - source: reads the source files' lines into one stream of text,
//     keeping each character's file, line, and column, and takes out
//     comments; %INCLUDE brings in other files;
//   - prep: the preprocessor, PL/I's compile-time language of %
//     statements, which rewrites the program's text before the compiler
//     proper sees it;
//   - lex: splits the text into tokens (names, numbers, strings,
//     operators). PL/I has no reserved words, so a keyword is only a name
//     until the parser says otherwise;
//   - parse: recognizes each statement by its shape and builds a syntax
//     tree;
//   - sema: semantic analysis: blocks and scope, completing every
//     declaration's attributes by PL/I's defaults, typing every operation,
//     and laying out storage;
//   - ir: lowers the tree into a simpler intermediate representation of
//     basic blocks and expression trees;
//   - opt: improves the IR, optionally;
//   - codegen: chooses VAX instructions and writes the MACRO file.
//
// diag holds every pass's messages.
//
// The passes are built a phase at a time (PHASE-119's Part C). Since Phase
// 120 every pass but prep and opt is in place for a small subset of the
// language: Compile reads the source, %INCLUDE files and all, lexes,
// parses, and analyzes it, reporting what is wrong or not implemented yet;
// a program with no errors is lowered to the IR and its code generated, a
// MACRO file with each source line as a comment before its code. A fault in
// lowering or the code generator is COMPILERBUG, a fatal message, never a
// wrong file. The MACRO file is laid out by internal/macgen's Writer and
// Code, which the FORTRAN compiler shares (PHASE-119's Decision 4).
//
// The compiler is plain Go. It knows nothing of govax's console, RMS, or
// the emulated machine: the PLI command (internal/dclcmd/pli.go) reads the
// sources, from the host or a Files-11 volume, and writes the MACRO file
// Compile returns.
package pli
