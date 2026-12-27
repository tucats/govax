// Package build builds FCALC.EXE from the Fortran 90 sources in package fcalc.
//
// [Build] does the work of these commands, which are in BUILDFCALC.COM:
//
//	$ FORTRAN/G_FLOATING FCPLATFORM
//	  ... each module, in the order of compiles.txt ...
//	$ MACRO FCPLATFORM
//	  ... each module ...
//	$ LINK FCALC,FCPLATFORM,FCKINDS,...,FCSTATE
//
// It compiles each module with package fortran, assembles the result with
// package asm, and links the modules with package link. Everything stays in
// memory. When a source has a USE statement, the compiler needs a description of
// the module that it names. The FORTRAN command writes that description to a
// file (NAME.F90$MOD), and Build keeps it in a map. The sources are compiled with
// /OPTIMIZE, the default, and any compiler, assembler, or linker message is an
// error.
//
// The build is reproducible. The times are fixed, and the symbols of the link
// come from the tables and images in govax (dclcmd.BuiltinSources). Package
// buildver explains why this matters, why a build package is separate, and how
// the generator (fcalc/mkfcalc) and TestCommittedImage use it.
package build
