// Package plirtl holds PLIGRTL.EXE, the run-time library of the govax PL/I
// compiler, with its sources.
//
// A compiled PL/I program calls this library for the work that its own
// instructions do not do: stream and record input and output, conversions,
// pictures, storage allocation, and conditions. A condition in PL/I is an event
// such as the end of a file, and an ON-unit is the code that handles it. The
// library finds the ON-unit and runs it. The names of the routines begin with
// PLIG$. PLIGRTL is a shareable image, so programs refer to it and do not
// contain copies of it.
//
// # Relation to the VMS library
//
// The library that VMS supplies for VAX-11 PL/I is PLIRTL.EXE, and its routines
// begin with PLI$. PLIGRTL has the same purpose but a design of its own. The
// different names allow both on one system. A program from the govax compiler
// needs PLIGRTL, and a program from the VMS compiler needs PLIRTL. The condition
// values are the same in both, so a program can test for PLI$_ENDFILE with
// either.
//
// # Files
//
//	mar/plirtl_vector.mar  the transfer vector: one entry for each routine, at
//	                       an offset that never changes
//	mar/plirtl_*.mar       the routines, with one module for each subject
//	plirtl.opt             the LINK options that build the image
//	plirtl.exe             the committed image
//
// The library is written in MACRO-32, for the reasons that package ftnrtl gives.
// The guide to reading such sources is in the FORTRAN library, in
// internal/ftnrtl/mar/ftn_vector.mar. The Go code in this package only embeds the
// files and returns the image ([Image]). On the system volume, the options file
// and the image are named PLIGRTL.
//
// # Changing the library
//
// To add a routine, write it in the module for its subject, add an entry at the
// end of the vector, and raise the minor number of GSMATCH in plirtl.opt. Never
// insert an entry, because compiled programs hold the offsets. Then run
// "go generate ./internal/plirtl", and update TestImage in plirtl/build. Package
// buildver explains how the packages plirtl/build and plirtl/mkplirtl keep the
// image in step with the sources.
//
// RUN and LINK use the image in this package only if they find no other PLIGRTL
// (package builtinimage). To try a modified library, build it with MACRO and
// LINK/SHAREABLE and define the logical name PLIGRTL to be the new file.
//
// docs/PLI-INTERNALS.md describes the library with the compiler, and
// docs/planning/PHASE-119 - PLI support.md records the design.
package plirtl
