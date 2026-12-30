// Package builtinimage lists the shareable images that are built into govax.
//
// A shareable image is a library that a program uses without copying it. When a
// program runs, the system must find the file of each shareable image that the
// program names. govax carries some of these images inside its own executable,
// so that programs run even when the file is missing or when there is no system
// volume:
//
//   - FTNRTL.EXE, the run-time library of the FORTRAN compiler (package ftnrtl).
//   - PLIGRTL.EXE, the run-time library of the PL/I compiler (package plirtl).
//   - DCLSHR.EXE, the routines behind the DCL commands that are written as
//     programs, such as TYPE (package dclshr).
//   - JSONRTL.EXE, the JSON library (package jsonrtl).
//   - The VMS run-time libraries, such as LIBRTL.EXE and MTHRTL.EXE (package
//     rtlimage).
//
// # Two uses
//
// The commands RUN and LINK locate a shareable image by name. They look for a
// logical name, then in SYS$SHARE, and then in directories of the host. [Find]
// is the last place in that search. A user can therefore replace a built-in
// library by defining a logical name.
//
// LINK also resolves the name of a routine that no input file defines. It asks
// the images in the table [Images], in order. Each [Image] has the prefix of its
// routine names, such as FTN$, and LINK asks an image only about names with that
// prefix. The images of package rtlimage are not in the table, because LINK
// finds their symbols where it finds those of the VMS libraries.
//
// # Adding an image
//
// Add a row to Images. The locator and LINK need no change. The package that
// holds the image must not import package dclcmd, or the imports form a cycle.
//
// docs/planning/PHASE-119 - PLI support.md (Decision 14) and PHASE-175 - RTL
// images.md record the design.
package builtinimage
