// Package fcalc holds FCALC.EXE, a scientific calculator written in Fortran 90,
// with its sources.
//
// FCALC is a large test of the FORTRAN compiler, and an example for readers who
// are learning Fortran 90 and numerical programming. govax ships it as a tool.
// It is SYS$SYSTEM:FCALC.EXE on the system volume, and the sources are in
// SYS$SYSROOT:[SYSHLP.EXAMPLES.FCALC] with a procedure that builds them.
// Section 13 of docs/FORTRAN-MANUAL.md describes the program. Package pcalc
// holds the same calculator in PL/I.
//
// This Go package does no calculation. It embeds the files and returns them by
// name. Package sysvol copies them to the system volume.
//
// # Files
//
//	src/*.f90           the sources, with one Fortran module in each file. The
//	                    last file, fcalc.f90, is the main program.
//	src/compiles.txt    the order of compilation. A module must come before
//	                    the modules that use it.
//	src/gfortran/       a version of the module FCPLATFORM for gfortran. It is
//	                    not shipped.
//	buildfcalc.com      the DCL procedure that builds FCALC.EXE on govax
//	fcalc.exe           the committed image
//
// FCPLATFORM is the only module that depends on the system. The gfortran version
// allows the program to run on the host, for comparison.
//
// # Changing FCALC
//
// Run "go generate ./internal/fcalc" after a change to a source, or to the
// compiler. The image is committed because compiling its 11,000 lines every time
// that govax starts would be too slow. Package buildver explains how the
// packages fcalc/build and fcalc/mkfcalc keep it in step with the sources.
//
// The sources are written to be read. Keep their comments suitable for someone
// who is new to the language.
//
// TestFcalcMilestone, in package console, runs FCALC on the scripts in
// testdata/fcalc and compares the output, in each mode of the compiler.
// docs/planning/PHASE-111 - Fortran 90 milestone.md records the design.
package fcalc
