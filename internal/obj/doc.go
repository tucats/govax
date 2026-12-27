// Package obj reads, writes, displays, and checks VAX/VMS object modules.
//
// An object module is what an assembler or a compiler produces from one
// source file. It holds machine code and data that cannot run yet, because the
// code refers to addresses that nobody has chosen and to routines in other
// modules. The linker combines object modules into an executable image and
// fills in those addresses. An object file (.OBJ) holds one or more modules.
//
// Package asm uses this package to write modules, package link to read them,
// package lbr to store them in libraries, and package anl to display them for
// ANALYZE/OBJECT. The package knows only the format. It does not link anything.
//
// # The object language
//
// The format is called the VAX object language. Chapter 7 of the VMS 5.0
// Linker Utility Manual specifies it. A module is a sequence of variable-length
// records, and the first byte of each record is its type:
//
//   - Header records (HDR) come first. The main module header (MHD) names the
//     module, and the next header (LNM) names the language processor. Optional
//     headers hold text such as the title.
//   - Global symbol directory records (GSD) define the program sections
//     (psects), the named regions of code and data, and define or refer to
//     global symbols.
//   - Text information and relocation records (TIR) hold the code and data.
//   - Debugger (DBG) and traceback (TBT) records describe the program to the
//     debugger and to the traceback facility.
//   - Link option records (LNK) name more files for the linker to search.
//   - One end of module record (EOM or EOMW) comes last. It holds the severity
//     of the worst error in the compilation and the transfer address, which is
//     where the program starts.
//
// TIR records are programs, not plain bytes. Their commands drive a small stack
// machine inside the linker. For the source expression EXT+4, the module has
// these commands:
//
//	STA_GBL EXT     push the value of the global symbol EXT
//	STA_UB 4        push the constant 4
//	OPR_ADD         add the top two values
//	STO_L           store the result as a longword and move past it
//
// The command STORE IMMEDIATE copies bytes that need no computation. DBG and
// TBT records use the same commands, but the linker stores their bytes in the
// debug symbol table of the image instead of its code.
//
// # Reading and writing
//
// [Decode] converts records to a [Module] and [Encode] converts them back. The
// module keeps every record in order, so Encode(Decode(records)) reproduces the
// original records byte for byte. Keep that property when you add a record
// type. TestRoundTrip and TestRealObjects check it.
//
// A program that creates a module uses a [Builder], which packs symbols and
// commands into records. The builder ends each record where VAX MACRO would,
// so that modules from govax can be compared with modules from VMS.
//
// [Check] applies the rules of the object language and returns a list of
// problems. [Dump] writes a readable description of a module.
//
// # Organization
//
//   - module.go defines the record types and their encoding.
//   - codes.go defines the numeric codes, from the tables in package vmsdef.
//   - tir.go defines the TIR commands and their operands ([Op], [Command]).
//   - builder.go, check.go, and dump.go hold the functions described above.
//   - dst.go reads and writes debug symbol table (DST) records, the content of
//     TBT and DBG records. dbg.go builds the records for symbols and source
//     files, and dbglines.go packs the line-number table.
//   - varfile.go stores records in a host file. A host file has no records, so
//     each one is preceded by its length, as on an ODS-2 volume.
//
// # Damaged files
//
// Users can give LINK, LIBRARY, and ANALYZE any file. A decoding function must
// therefore return an error for bad input and never panic, and it must check a
// size before it uses it. The fuzz tests in fuzz_test.go enforce this rule.
//
// # Further reading
//
// docs/DEBUG-RECORDS.md describes the DST records. docs/planning/PHASE-27 -
// MACRO32 objects.md and PHASE-29 - MACRO 32 listings.md record the evidence
// for the record layouts. The test data is in testdata/mar.
package obj
