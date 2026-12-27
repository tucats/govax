// Package ftnrtl holds FTNRTL.EXE, the run-time library of the govax FORTRAN
// compiler, with its sources.
//
// A compiled FORTRAN program does arithmetic with its own instructions. For
// larger tasks, such as formatted output, it calls a routine in FTNRTL. The
// statement
//
//	WRITE (6,10) X
//
// becomes a call to start the statement, a call for the item X, and a call to
// end the statement. The names of the routines begin with FTN$. FTNRTL is a
// shareable image, so programs refer to it and do not contain copies of it.
//
// The library is written in MACRO-32, not in Go as LIBRTL is. Its routines run
// as VAX code, a user can trace and debug them like any other program, and they
// show how such a library is written on VMS. They do not call Go directly. They
// use the VMS system services, RMS, and the general run-time libraries.
//
// # Files
//
//	mar/ftn_vector.mar   the transfer vector: one entry for each routine, at
//	                     an offset that never changes
//	mar/ftn_*.mar        the routines, with one module for each subject
//	ftnrtl.opt           the LINK options that build the image
//	ftnrtl.exe           the committed image
//
// The long comment in ftn_vector.mar is a guide to reading the sources. Start
// there. The Go code in this package only embeds the files and returns the image
// ([Image]).
//
// # Finding the library
//
// RUN and LINK look for FTNRTL as they look for any shareable image: a logical
// name first, then SYS$SHARE, and then the host. The image in this package is
// the last choice (package builtinimage). To try a modified library, build it with
// MACRO and LINK/SHAREABLE and define the logical name FTNRTL to be the new
// file.
//
// # Adding a routine
//
//  1. Write the routine in the module for its subject.
//  2. Add an entry at the end of the vector. Never insert one, because compiled
//     programs hold the offsets.
//  3. Raise the minor number of GSMATCH in ftnrtl.opt.
//  4. Run "go generate ./internal/ftnrtl".
//  5. Update TestImage in ftnrtl/build, which checks the offsets and the
//     GSMATCH value.
//
// If the compiler calls the routine for an intrinsic function, add it to
// FTNRoutines in internal/fortran/sema. TestImage checks that each name in that
// list is in the image.
//
// Package buildver explains how the packages ftnrtl/build and ftnrtl/mkftnrtl
// keep the image in step with the sources. docs/FORTRAN-INTERNALS.md describes the
// library with the compiler, and docs/planning/PHASE-74 - FORTRAN plan.md records
// the design.
package ftnrtl
