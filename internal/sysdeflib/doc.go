// Package sysdeflib holds two text libraries of system definitions, one for
// FORTRAN and one for PL/I.
//
// A program that calls VMS needs the names and values that VMS defines, such as
// the condition codes and the layout of the control blocks. Each language has
// them as a set of modules, which a program reads with an INCLUDE statement. On
// VMS the modules are in a text library in SYS$LIBRARY. The two files here are
// the govax libraries:
//
//   - FORSYSDEF.TLB for FORTRAN. Its modules come from the package
//     internal/fortran/sysdef.
//   - PLIGSYSDEF.TLB for PL/I. Its modules come from internal/pli/sysdef. The
//     name differs from that of the VMS library, PLISYSDEF.TLB, so that both
//     can be on one system.
//
// The compilers do not read these files. The same modules are built into the
// compilers, which search them last. The libraries are for the user, who can
// read a module with LIBRARY/EXTRACT, or copy and change it. Package sysvol
// copies the libraries to the system volume.
//
// # Rebuilding the libraries
//
// "go generate ./internal/sysdeflib" runs the commands mkforsysdef and
// mkpligsysdef, which are beside the modules in the two sysdef packages. Run it
// after a change to a module or to the librarian (package lbr). A library is
// rewritten only if its contents change, by the rule that package buildver
// explains. The system volume of a user is therefore updated only when there is
// something new. TestCommittedLibraries fails if a library is out of date.
package sysdeflib
