// Package build builds PCALC.EXE from the PL/I sources in package pcalc.
//
// [Build] does the work of these commands, which are in BUILDPCALC.COM:
//
//	$ PLI/G_FLOAT PCPLATFORM
//	  ... each source, in the order of compiles.txt ...
//	$ LINK PCALC,PCPLATFORM,PCMESSAGES,...,PCSTATE
//
// It compiles each source with package pli, assembles the result with package
// asm, and links the modules with package link. Everything stays in memory. An
// %INCLUDE statement that names a file reads it from the source directory. One
// that names a module, such as LIB$FIND_FILE, reads it from the system
// definitions in package pli/sysdef. The sources are compiled with /OPTIMIZE, the
// default, and with /G_FLOAT, so that FLOAT BINARY(53) has the same format as
// REAL(8) in FCALC. Any compiler, assembler, or linker message is an error.
//
// The build is reproducible. The times are fixed, and the symbols of the link
// come from the tables and images in govax (dclcmd.BuiltinSources). Package
// buildver explains why this matters, why a build package is separate, and how
// the generator (pcalc/mkpcalc) and TestCommittedImage use it.
package build
