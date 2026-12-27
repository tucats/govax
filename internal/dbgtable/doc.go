// Package dbgtable defines the special comments that the govax compilers write
// into a MACRO-32 file for the tools that read the file afterwards.
//
// The FORTRAN and PL/I compilers produce MACRO-32 source, which the assembler
// translates to an object module. MACRO-32 knows nothing of the original
// language. It has no way to state that an instruction came from line 12 of a
// PL/I program, or that a label is a 2 by 3 array. The compilers therefore
// state these facts in comments. Real VAX MACRO ignores them, and the govax
// assembler, traceback facility, and debugger recognize them.
//
// The package is a leaf: it imports no other package of govax. The compilers
// write these comments and the tools read them, and neither side should depend
// on the other. A form that is only for FORTRAN is in the package
// internal/fortran/dbgtable.
//
// # Source lines
//
// Each source line appears as a comment before the code that it produced. The
// comment has a semicolon, the line number in five columns, two blanks, and the
// text. An included line has the depth of the inclusion first:
//
//	;   12      I = I + 1;
//	;1  13      DECLARE X FIXED;
//
// Both compilers write this form ([SourceLine] reads it). The code is not
// always in the order of the source. The test of a loop, for example, can
// follow the body. When code for an earlier line continues, the compiler writes
// a repeat mark, which is the number and an equals sign:
//
//	;   12=
//
// # Traceback markers
//
// A marker at the top of the file tells the assembler to number the traceback
// records by these comments. [PLIMarker] is the marker for PL/I. It also makes
// the assembler name the routines as VAX-11 PL/I does ([PLIRoutine]). The
// FORTRAN marker is in internal/fortran/dbgtable.
//
// # Code expanded in line
//
// An optimizing compiler can copy the code of a small routine to the place
// where it is called. The call disappears, and with it the row that a traceback
// would display. The compilers write a comment at each end of such code
// ([InlineBegin], [InlineEnd]). The assembler turns the comments into records
// ([InlineRecordName]), and package dbgsym restores the missing rows.
//
// # Variables
//
// Under /DEBUG, a compiler also writes a table of the variables of the program.
// Each line of the table is a comment that starts with [Prefix]. It gives the
// name of a variable, its type, its place in memory, and its bounds, so that
// the debugger can display X as the source language would. The two languages
// share the notation for a place and for bounds (table.go). plitable.go has the
// PL/I lines and explains each field. [ParsePLI] reads them.
//
// debug.go interprets the keywords of the /DEBUG qualifier for both compilers.
//
// # Changing a form
//
// A writer and a reader must change together. The writers are in the codegen
// packages of the two compilers and in package macgen. The readers are
// compilerline.go in package asm, traceline.go in package machine, inline.go in
// package dbgsym, and the FORTRAN and PL/I files of package debugger.
//
// docs/planning/PHASE-132 - PLI compiler usability.md describes the design.
package dbgtable
