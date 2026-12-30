// Package sysdef supplies the definition modules that a FORTRAN program
// includes to use VMS, such as INCLUDE '($SSDEF)'.
//
// # Background
//
// VMS identifies almost everything by a number with a name. SS$_NORMAL is the
// status 1, and IO$_READVBLK is the function code for a read. A program that
// calls a system service needs those names. In VAX FORTRAN they come from
// text modules in the library SYS$LIBRARY:FORSYSDEF.TLB, and the program
// includes the modules that it needs.
//
// govax generates equivalent modules as FORTRAN source, from the values that
// internal/vmsdef already has. They are built into the compiler, so a program
// can include them even if no library is present.
//
// # Callers
//
// The FORTRAN command searches the text libraries first and this package last
// (internal/dclcmd, includelib.go). A library on the command line or a
// changed FORSYSDEF.TLB therefore takes precedence. The same command uses the
// modules to answer the Fortran 90 statement USE for the STARLET modules
// (internal/dclcmd, fortranstarlet.go).
//
// [Module] returns the lines of one module and [Names] lists the modules. The
// text of all the modules is generated once, when a compilation first asks
// for one. The callers share the lines and must not change them. [Library]
// produces the modules as a text library, for the command mkforsysdef.
//
// # Modules of constants
//
// Most modules are a family of constants, the names that the VMS definition
// file of the same name defines. Each name is declared and given its value in
// two statements, so that the module has the same meaning under /NOI4 and
// IMPLICIT NONE:
//
//	INTEGER*4 SS$_ABORT
//	PARAMETER (SS$_ABORT = '0000002C'X)
//
// A module is a set of name prefixes. A name belongs to the module that has
// its longest matching prefix. LIB$_ belongs to $LIBDEF and LIB$K_DCF to
// $LIBDCFDEF, for example, so no name is in two modules. The table of
// prefixes is DefinitionFamilies in internal/vmsdef, which the PL/I modules
// share.
//
// A program pays nothing for the names that it does not use. A PARAMETER
// statement generates no code or storage. An EXTERNAL statement from a module
// of a text library generates no .EXTRN directive unless the unit uses the
// name (Symbol.Linked in package sema).
//
// # Modules generated in other ways
//
// Four modules are more than a list of constants:
//
//   - $SYSSRVNAM declares each system service as an INTEGER*4 function, from
//     the lists of services in internal/vmsdef.
//   - $FORIOSDEF has a FOR$IOS_ name for each FOR$_ condition. Its value is
//     the number that IOSTAT= returns for that error, or -1 for an end of
//     file. These names are unconfirmed, because no VMS copy of the module
//     was available to compare.
//   - $CHFDEF has structures as well as constants. They describe the argument
//     list of a condition handler, its signal array, and its mechanism array.
//   - $HFSDEF is specific to govax. It has the constants and conditions of
//     HFSRTL, the host file library, and declares each of its routines as an
//     INTEGER*4 function.
//   - $JSONDEF is specific to govax too. It has the type codes and
//     conditions of JSONRTL, the JSON library, and declares each of its
//     routines as an INTEGER*4 function.
//
// # Adding a module
//
// To add a module of constants, add its name and prefixes to
// DefinitionFamilies in internal/vmsdef. The PL/I compiler receives the
// module at the same time. A module of any other form needs a function here
// that generates its lines, and an entry in the function built (sysdef.go).
//
// After a change, run "go generate ./internal/sysdeflib". It rebuilds the
// committed libraries, and TestCommittedLibraries in that package fails until
// it is done.
//
// Clean-room rule: the values come from internal/vmsdef, never from the text
// of a DIGITAL library.
//
// # Testing
//
// TestEveryModuleCompiles compiles a program with each module under IMPLICIT
// NONE. TestAllModulesTogether includes every module in one unit, which fails
// if two modules define the same name. TestHandlerLayouts checks the
// structures of $CHFDEF, and TestLibrary checks the text library.
//
// # Further reading
//
// docs/planning/PHASE-83 - FORTRAN and VMS.md has the design. PHASE-156 -
// host file system library.md in the same directory describes HFSRTL.
package sysdef
