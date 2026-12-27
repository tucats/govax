// Package listing lays out the listing of the FORTRAN compiler, the file that
// the /LIST qualifier writes.
//
// The messages of a compiler tell a programmer what is wrong. A listing shows
// it in place, next to the source, together with facts that the source does
// not show, such as where each variable is in storage.
//
// This package does only the layout. The driver, package fortran, collects
// the lines from package source, the messages from every pass, the storage
// maps from package codegen, and the cross references from package sema
// (listinginput.go). It passes them to [Make] as an [Input], and Make returns
// the lines of the listing. The FORTRAN command writes them to the file. This
// package knows nothing of how the facts were determined.
//
// # Contents of a listing
//
// A page starts with a heading of two lines. The lines of the source follow,
// each with its number. A line from an INCLUDE file has its include depth
// before the number. The messages about a line appear below it:
//
//	SQUARES                                  27-DEC-2026 14:49:28 GOVAX FORTRAN V1.0-115        Page 1
//	                                         DUA0:[WORK]X.FOR;1
//
//	     6        N = N + I
//	     7        GO TO 30
//	                    ^
//	%FORT-E-UNDEFLBL, statement label 30 is never defined
//	     8     20 CONTINUE
//
// If the compilation has no errors, a storage map for each program unit
// follows the source. It states the type and the place of each variable. The
// optimizer can keep a variable in a register, and the map then shows the
// register:
//
//	Storage map for SQUARES, the main program
//	  I  INTEGER  $LOCAL+0  SQUARES.I
//
// With /CROSS_REFERENCE, the map is followed by the line numbers at which
// each name and label appears. D marks the line that defines it, and A a line
// that assigns a value to it:
//
//	Cross reference for SQUARES                 (D defined, A assigned, a blank is used)
//	  I     INTEGER   2D  5A  6
//	  N     INTEGER   2D  4A  6A  6   8
//	  MAX   constant  3D  5
//	  20    label     5   7D
//
// A listing is written even if the compilation fails, because that is when it
// is most useful. It then has no storage maps, and its cross reference
// includes only what semantic analysis reached.
//
// The layout is specific to govax, in the style of the listings of the MACRO
// assembler. It is not the layout of VAX FORTRAN, and no program should
// depend on its columns.
//
// # Options and pages
//
// [Show] is the setting of the /SHOW qualifier, which selects parts of the
// listing, and [DefaultShow] is its default. show.go also applies the
// keywords of the qualifier. A page is 132 columns wide. Its length comes
// from the logical name LIB$LP_LINES, which the FORTRAN command translates.
// Each program unit starts a new page, and the TITLE and SUBTITLE directives
// change the heading.
//
// # Adding a section
//
// To add a section, add a field to Input for its text, supply it in
// listinginput.go, and lay it out from Make. If a user should be able to omit
// the section, add a keyword to show.go. Leave the computation of the facts
// in the pass that knows them.
//
// # Testing
//
// The tests build an Input directly and compare the lines, so they do not run
// the compiler. TestLayout is the main one. The tests of package fortran
// compile programs and check that the Input is complete.
//
// # Further reading
//
// Section 19 of docs/FORTRAN-INTERNALS.md describes listings and the /CHECK
// qualifier. docs/planning/PHASE-85 - FORTRAN compiler usability.md has the
// design. docs/FORTRAN-MANUAL.md describes the qualifiers for a user.
package listing
