// Package rtlbuild builds a run-time library image from its MACRO-32 sources.
//
// A run-time library is a set of routines that compiled programs call, for
// input and output, for example. On VMS it is a shareable image, which many
// programs use without a copy of their own. govax has its own libraries of this
// kind, such as FTNRTL.EXE and PLIGRTL.EXE, and this package builds them.
//
// [Build] does the work of these commands, in memory and in Go:
//
//	$ MACRO FTN_VECTOR
//	$ MACRO FTN_CONTROL
//	  ... each module that the options file names ...
//	$ LINK/SHAREABLE=FTNRTL/NOSYSLIB FTNRTL/OPTIONS
//
// It reads the LINK options file, assembles each module that the file names
// (package asm), and links the results (package link). The module FTN_VECTOR
// comes from the file ftn_vector.mar in the source directory. An assembler
// warning or any linker message is an error, because the sources of a library
// should cause none.
//
// # Callers
//
// Three packages describe their libraries with a [Library] value and call
// Build: internal/ftnrtl/build, internal/plirtl/build, and
// internal/rtlimage/build. Package buildver explains how a build package, its
// generator, and its test work together, and why the version is a parameter.
//
// The images of rtlimage need two of the options. Their modules share macros,
// which Build first collects in a macro library (Library.MacroLibrary). They are
// also linked without traceback records, as the VMS libraries are
// (Library.NoTraceback).
//
// # Reproducible output
//
// The same sources and version always produce the same image. The creation time
// of each module and the link time come from Library.Time. The /NOSYSLIB
// qualifier keeps the VMS libraries of the developer out of the link. References
// to system services and to LIB$ routines are resolved from the tables of govax
// (dclcmd.GovaxSymbols).
//
// # Transfer vectors
//
// A program refers to a routine in a shareable image by its offset in the image.
// An offset must therefore never change, even when the routines do. Each
// library begins with a transfer vector, a table with one small entry for each
// routine, which jumps to the routine. New entries go at the end. In the govax
// libraries FTNRTL and PLIGRTL, each new entry also raises the minor number of
// GSMATCH in the options file, so that an older library refuses a program that
// needs the new entry. The comments in internal/ftnrtl/mar/ftn_vector.mar explain
// the vector in detail.
package rtlbuild
