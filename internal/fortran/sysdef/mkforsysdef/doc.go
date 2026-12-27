// Command mkforsysdef writes the govax FORTRAN definition modules as a text
// library.
//
//	go run ./internal/fortran/sysdef/mkforsysdef [file]
//
// The file is FORSYSDEF.TLB in the current directory by default. The command
// has no options.
//
// A maintainer runs it with "go generate ./internal/sysdeflib", which writes
// the committed copy, forsysdef.tlb. The system volume carries that copy as
// SYS$LIBRARY:FORSYSDEF.TLB. Run it after a change to the modules in
// internal/fortran/sysdef or to the values in internal/vmsdef.
//
// No compilation needs the file, because the FORTRAN command has the same
// modules built in and searches them last. The library exists so that a user
// can read the modules with LIBRARY/LIST and LIBRARY/EXTRACT, or can supply a
// changed copy.
//
// The contents are the modules that package sysdef generates. The dates in
// the library are all sysdef.LibraryTime, so the bytes do not depend on the
// time of the build. The library also names the govax version that built it.
// internal/buildver decides that version. It first rebuilds the library with
// the version that the existing file names, and keeps the file if nothing
// else changed. Otherwise it writes a library that names the version in
// cmd/govax/tools/buildver.txt. Run the command in the govax source tree, so
// that it can find that file.
//
// TestCommittedLibraries in internal/sysdeflib fails if the committed copy
// does not match the modules. docs/planning/PHASE-195 - build versions.md
// describes the version rules.
package main
