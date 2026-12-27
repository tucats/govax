// Package pcalc holds PCALC.EXE, a scientific calculator written in PL/I, with
// its sources.
//
// PCALC is the calculator of package fcalc, rewritten in VAX-11 PL/I. It is a
// large test of the PL/I compiler, and an example of a complete PL/I program.
// govax ships it as SYS$SYSTEM:PCALC.EXE on the system volume, and the sources
// are in SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC] with a procedure that builds them.
// Section 18 of docs/PLI-MANUAL.md describes the program.
//
// This Go package does no calculation. It embeds the files and returns them by
// name. Package sysvol copies them to the system volume.
//
// # Files
//
//	src/*.pli           the sources. Each file matches a module of FCALC.
//	src/*.inc           the declarations that other files need: constants,
//	                    structures, and procedures. PL/I has no modules, so a
//	                    source reads them with %INCLUDE.
//	src/compiles.txt    the order of compilation
//	buildpcalc.com      the DCL procedure that builds PCALC.EXE on govax
//	pcalc.exe           the committed image
//
// # Changing PCALC
//
// Run "go generate ./internal/pcalc" after a change to a source, or to the
// compiler. The image is committed because compiling its 11,000 lines every time
// that govax starts would be too slow. Package buildver explains how the
// packages pcalc/build and pcalc/mkpcalc keep it in step with the sources.
//
// PCALC and FCALC should give the same answers, so a correction to one often
// belongs in the other. TestPcalcMilestone, in package console, runs PCALC on the
// scripts of FCALC (testdata/fcalc) in each mode of the compiler. testdata/pcalc
// has small programs that compare one file at a time with its FCALC module.
//
// docs/planning/PHASE-133 - PLI milestone.md records the design.
package pcalc
