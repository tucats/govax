// Package dbgsym reads the debug symbols of a VMS image. It answers questions
// such as "which routine contains this address?" and "which source line is
// this?" for the debugger, the traceback facility, and the disassembler.
//
// A program linked with traceback or with /DEBUG carries a debug symbol table
// (DST). It is a stream of variable-length records. The assembler writes them
// into the object module, and the linker copies them into the image with their
// addresses filled in. How much there is depends on the link:
//
//   - A traceback link, the default, has records for modules, routines, and
//     program sections. A program from a govax compiler also has a table of
//     its source lines.
//   - A /DEBUG link adds labels, data symbols with their types, constants, and
//     the table that maps lines to code. Two more tables stand beside the DST.
//     The debug module table lists the address ranges of each module (dmt.go).
//     The global symbol table lists the global symbols of the link (gst.go).
//   - A /NOTRACEBACK link has none, and [Read] returns [ErrNoDST].
//
// # Path names
//
// Two modules can each have a label LOOP, so the VMS debugger names things by
// path. DBGDIS\START is the routine START in the module DBGDIS.
// DBGDIS\START\LOOP is a label in that routine, and DBGDIS\COUNT is data in the
// module. [Program.Lookup] accepts these paths. The Scope field of a symbol is
// its path without its own name.
//
// # The main types
//
// [Read] returns a [Program] for an image. A Program has a [Module] for each
// source file, and a Module has its routines, data, symbols, and lines. The
// caller passes the address at which the image was loaded, because a shareable
// image does not run at the address where it was linked.
//
// The files fall into two groups. These read the tables:
//
//   - records.go splits the stream into records, and read.go interprets them.
//   - lines.go runs the line-number program. The table is stored as small
//     commands ("advance one line and 4 bytes") rather than as rows.
//   - source.go finds the source file and record for a line.
//   - inline.go finds code that a compiler expanded in line.
//
// These answer questions:
//
//   - symbolize.go names an address as the debugger does ([Program.Symbolize]).
//   - traceback.go names an address as the traceback facility does
//     ([Program.TraceName]). The two follow different rules, each taken from
//     the output of VMS.
//   - data.go finds the data symbol at an address and its type.
//   - renumber.go replaces the line numbers of a module.
//
// # Compiled programs
//
// The govax compilers write MACRO-32, and the assembler numbers the lines of
// that MACRO file under /DEBUG. [Module.Renumber] gives a module the line
// numbers of the FORTRAN or PL/I source instead. Package machine calls it with
// the numbers that it finds in the comments of the MACRO file (package
// dbgtable). [Module.ListingAt] still uses the original numbers.
//
// An optimizing compiler can expand a call in line, which means that the code
// of a routine is copied to the place of the call. No call is on the stack when
// that code runs. The compiler marks such code, and [Program.TraceName] uses
// the marks to return the rows that a traceback would have displayed for a real
// call.
//
// # Rules for maintainers
//
// An image can come from any user, so bad input must give an error and never a
// panic. FuzzRead and FuzzReadDST enforce this rule. Record types that the
// package does not interpret are counted in [Program].Skipped. TestReadEveryImage
// checks that the images that MACRO and LINK produce have none.
//
// # Further reading
//
// docs/DEBUG-RECORDS.md describes the record format. The rules for names were
// checked against the output of the VMS 7.3 debugger (testdata/dbg) and of the
// VMS 7.1 traceback facility (testdata/tb70). docs/planning/PHASE-41 - symbolic
// disassembly.md and PHASE-70 - traceback.md record the evidence.
package dbgsym
