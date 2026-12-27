// Package dclshr holds two VAX images and their sources: TYPE.EXE, the TYPE
// command written as a program, and DCLSHR.EXE, a library of routines for
// commands written that way.
//
// On VMS most DCL commands are programs. DCL, the command language
// interpreter, parses the command line and then runs an image, such as
// SYS$SYSTEM:TYPE.EXE, which asks DCL for the parameters and qualifiers and
// does the work. Most govax commands are Go code in internal/dclcmd instead.
// TYPE shows how a VMS command is written. Both images are PL/I, compiled by
// the PL/I compiler of govax, and they run as VAX instructions.
//
// # Execution of TYPE
//
// The TYPE verb in the DCL grammar (console.dcl) names the image with
// /image=SYS$SYSTEM:TYPE.EXE, so DCL runs it in the process that typed the
// command. The verb also has a Go handler, the Type method in
// internal/dclcmd. DCL uses the handler when the image is missing, and in
// process 1 of a multiuser system, which cannot run an image. TYPE.EXE reads
// a file on an ODS-2 volume through RMS, the VMS record services, and a file
// on the host through HFSRTL, the library in internal/hfsrtl.
//
// DCLSHR finds and selects the files. A program calls DCL$FILE_LIST to start
// a list, DCL$NEXT_FILE for each file, DCL$END_FILE_LIST at the end, and
// DCL$FILE_MESSAGE to report a problem with one file.
//
// # Files
//
//	src/dclshr_vector.mar  the transfer vector, in MACRO: one entry per routine
//	src/dclfiles.pli       the file list routines
//	src/dclselect.pli      the selection qualifiers: /SINCE, /EXCLUDE, ...
//	src/dclshr.inc         declarations of the routines, for a program to include
//	src/filelist.inc       the state of a file list between calls
//	src/rmsblocks.inc      the RMS control blocks as PL/I structures
//	src/type.pli           the TYPE command
//	src/typeout.inc        the state of its output
//	dclshr.opt, type.opt   the LINK options for the two images
//	builddclshr.com        the DCL procedure that builds them on govax
//	readme.txt             a guide to changing TYPE safely
//	mytype.cld             a verb, MYTYPE, for trying a changed TYPE.EXE
//	dclshr.exe, type.exe   the images, generated and committed
//
// The system volume has the images as SYS$SHARE:DCLSHR.EXE and
// SYS$SYSTEM:TYPE.EXE, and the sources in
// SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]. DCLSHR is also built into govax
// (internal/builtinimage), so a program that uses it runs even if the file is
// missing from the volume.
//
// # Changing the images
//
// After a change to a source or an options file, run
// "go generate ./internal/dclshr" and commit the images with the sources. The
// command is mkdclshr, and package build does the work.
//
// A program linked against DCLSHR records the offset of each entry in the
// transfer vector, not a name. An existing entry must therefore never move. To
// add a routine, put its entry at the end of the vector, declare it in
// dclshr.inc, and raise the minor number of GSMATCH in dclshr.opt. The image
// activator then refuses to run a new program with an old library. A new
// object module also needs a line in dclshr.opt and in builddclshr.com.
//
// # Testing
//
// TestCommittedImage in the build package fails when an image does not match
// its sources. The tests here run TYPE.EXE in a whole system.
// TestTypeHandlerCases deletes the images from the volume and checks that TYPE
// still works. TestBuildProcedure runs builddclshr.com. TestTypeImageOracles
// in internal/console compares TYPE.EXE with recorded VMS output.
//
// The design is in docs/planning/PHASE-154 - native TYPE.md. Host files are in
// docs/planning/PHASE-156 - host file system library.md.
package dclshr
