// Package lbrrtl implements the routines of LBRSHR.EXE, the VMS librarian,
// which programs call to read and change library files.
//
// A library is one file that holds many modules, such as object modules,
// macros, or help topics. An index finds a module by its key, which is
// usually its name. The LBR$ routines open a library, look up keys, read and
// write the records of a module, and display help text.
//
// The library format is not in this package. internal/lbr reads and writes
// it, and the LIBRARY command uses the same code. This package converts the
// arguments of a call and keeps the state of each open library. Files are
// found and opened through internal/rms.
//
// # Path from a program to a routine
//
// The program's image refers to LBRSHR and an offset in its transfer vector,
// a table with one fixed entry for each routine. internal/rtlimage builds the
// LBRSHR.EXE in SYS$SHARE from its MACRO-32 sources (src/lbr_*.mar). Behind
// each entry is a stub whose XFC instruction runs a Go routine from this
// package, found by the library's number and the offset. A program run by the
// console reaches the same routine through a stub in system space, by a
// numeric code. An entry with no routine here signals the NOTIMPL message.
//
// # Files
//
//   - routines.go has the Routines table and [Register].
//   - control.go has the control indexes. LBR$INI_CONTROL returns a small
//     number that stands for one library, and later calls pass it. The state
//     behind it belongs to the running image
//     (corevms.Environment.ImageData), and is discarded when the image ends.
//   - records.go reads modules, and write.go changes them. history.go has the
//     update history.
//   - hold.go controls the sharing of a library among processes. A library
//     that is being changed is held, and another process waits for it. The
//     LIBRARY command uses the same hold.
//   - nam.go handles the NAM block that a caller may pass to identify the
//     file.
//   - help.go has LBR$GET_HELP and LBR$OUTPUT_HELP, over internal/help. They
//     call back routines of the program, so they run on a goroutine of their
//     own (corevms.Environment.Callback).
//
// # Reading and updating
//
// A library opened for reading is read whole into memory. A library opened to
// be created or updated is an lbr.Updater, which changes the library's blocks
// as the VMS librarian does. LBR$CLOSE or LBR$FLUSH writes them to the file. A
// change to the Updater must keep the resulting blocks identical to those of
// VMS, because the oracle tests compare them.
//
// # Adding a routine
//
// Write a corevms.ShimFunc and add a row to Routines. Set CallsBack if the
// routine calls the program. TestTables checks the names against the symbol
// table of LBRSHR in internal/vmsdef.
//
// # Testing
//
// TestLBR90Oracle, TestLBR90WOracle, and TestLBR90XOracle in internal/console
// compare the routines with output recorded on VMS 7.1 (testdata/help90).
// The rules come from chapter 12 of the OpenVMS Utility Routines Manual. See
// also "docs/planning/PHASE-90 - VMS help.md" and
// "docs/planning/PHASE-155 - library updates.md".
package lbrrtl
