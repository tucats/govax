// Command mkpligsysdef writes the PL/I definition modules of govax
// (internal/pli/sysdef) as a VMS text library, so that a user can read them
// with LIBRARY/LIST and LIBRARY/EXTRACT.
//
// The command "go generate ./internal/sysdeflib" runs it. The result is
// committed there as pligsysdef.tlb, and the system volume has it as
// SYS$LIBRARY:PLIGSYSDEF.TLB. The name differs from PLISYSDEF.TLB, the library
// of VMS, so that both can be present. To run the command by hand:
//
//	go run ./internal/pli/sysdef/mkpligsysdef [file]
//
// The file is PLIGSYSDEF.TLB in the current directory by default. The command
// has no options.
//
// The compiler does not need this library. The PLI command has the same
// modules built in, and it searches them last.
//
// # Build version
//
// The library contains the version of govax that made it. The command reads
// the current version from cmd/govax/tools/buildver.txt, so run it inside the
// govax source tree. If the existing file already has the right contents, the
// command keeps it, with its old version. Thus a new build of govax does not
// change the committed file. internal/buildver implements this rule, and
// docs/planning/PHASE-195 - build versions.md explains it. The dates in the
// library are always sysdef.LibraryTime, so the output is reproducible.
package main
