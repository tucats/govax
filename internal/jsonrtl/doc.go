// Package jsonrtl holds JSONRTL.EXE, the JSON library of govax, with its
// sources.
//
// JSON is the text format that programs on other systems exchange data
// in. A VAX program gives the routine JSON$PARSE a text, and then asks the
// library about what the text holds, one item at a time: what type an item
// is (JSON$TYPE), what its value is (JSON$INTEGER, JSON$STRING, ...), and
// what the elements of an array or the members of an object are
// (JSON$ELEMENT, JSON$MEMBER). JSON$FREE releases the document. The
// library checks that the text is JSON and nothing more.
// docs/JSON-LIBRARY.md is the guide for a program's author.
//
// The library is written in MACRO-32, not in Go. Its routines run as VAX
// code, as the routines of FTNRTL do, and they call only what VMS has: the
// general run-time library LIBRTL, and RMS. VMS has no such library, so
// its names and its facility are those of govax. The sources are also an
// example of how a shareable image is written, and the system volume has
// them in SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON].
//
// # Files
//
//	src/jsonmac.mar      the macros that define the public names ($JSONDEF)
//	                     and the layout of a parsed document ($JSNDEF)
//	src/json_vector.mar  the transfer vector: one entry for each routine,
//	                     at an offset that never changes
//	src/json_*.mar       the routines, one module for each subject
//	jsonrtl.opt          the LINK options that build the image
//	buildjsonrtl.com     the DCL procedure that builds the image on govax
//	jsonrtl.exe          the committed image
//
// The long comment in json_vector.mar is a guide to reading the sources.
// Start there. The Go code in this package only embeds the files and
// returns the image ([Image]).
//
// # Finding the library
//
// RUN and LINK look for JSONRTL as they look for any shareable image: a
// logical name first, then SYS$SHARE, and then the host. The image in this
// package is the last choice (package builtinimage). LINK resolves a name
// that starts with JSON$ from the library without an options file.
//
// # Definitions
//
// A program takes the type codes (JSON$K_...) and the condition values
// (JSON$_...) from the module $JSONDEF of the system macro library,
// FORSYSDEF.TLB, or PLIGSYSDEF.TLB. Those come from package vmsdef
// (jsondefs.go, jsonmessages.go), which also has the texts of the
// messages. The library's own macro file defines the same names, so that
// its source directory builds on its own. TestDefinitionsAgree in the
// build package fails when the two differ.
//
// # Adding a routine
//
//  1. Write the routine in the module for its subject.
//  2. Add an entry at the end of the vector. Never insert one, because
//     linked programs hold the offsets.
//  3. Raise the minor number of GSMATCH in jsonrtl.opt.
//  4. Add the name at the end of vmsdef.JSONRoutines, and declare it for
//     PL/I in internal/pli/sysdef.
//  5. Run "go generate ./internal/jsonrtl".
//  6. Update TestImage in jsonrtl/build, which checks the offsets and the
//     GSMATCH value.
//
// Package buildver explains how the packages jsonrtl/build and
// jsonrtl/mkjsonrtl keep the image in step with the sources.
// docs/planning/PHASE-213 - JSON library.md records the design.
package jsonrtl
