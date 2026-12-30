// Package sysdef supplies the PL/I definition modules of govax. A program
// includes one by name to use the VMS system services, the LIB$ routines, and
// their constants.
//
// The PLI command (internal/dclcmd/includelib.go) calls [Module] when a
// program contains %INCLUDE module; with no quotation marks. It searches the
// libraries of the command first, then PLI$LIBRARY and
// SYS$LIBRARY:PLISYSDEF.TLB, and this package last. The build programs of the
// images that are written in PL/I call Module directly.
//
// # Purpose of the modules
//
// VMS programs refer to status codes, function codes, and services by name.
// PL/I has none of these names built in:
//
//	%INCLUDE $SSDEF;                 /* SS$_NORMAL and the other codes */
//	%INCLUDE SYS$ASSIGN;             /* the entry SYS$ASSIGN */
//
//	STATUS = SYS$ASSIGN('TT:', CHANNEL, , );
//	IF STATUS ^= SS$_NORMAL THEN STOP;
//
// On VMS, the names come from the library PLISYSDEF.TLB, which is the property
// of DIGITAL. govax does not copy it. Each module here is generated from the
// tables of govax or written from the manuals.
//
// # Kinds of modules
//
//   - Constants. Each family of values, such as $SSDEF, $IODEF, and $JPIDEF,
//     is a module of %REPLACE statements, for example
//     "%REPLACE SS$_NORMAL BY 1;". The values come from internal/vmsdef,
//     which the FORTRAN modules use too. A name from %REPLACE is a constant, so
//     it can appear where PL/I requires one. A value with bit 31 set is written
//     as a negative number, because FIXED BINARY(31) is signed. $PLIDEF has
//     the condition values of PL/I itself.
//   - Structures. The files in modules/ are written by hand. $STSDEF describes
//     a status value, $CHFDEF the arguments of a condition handler, and
//     PLI_FILE_DISPLAY the information that the DISPLAY built-in subroutine
//     returns. $STSDEF and $CHFDEF begin with generated constants. A constant
//     that has the same name as a structure member is omitted, because the
//     %REPLACE would change the member.
//   - Entry declarations. There is a module for each system service (SYS$),
//     each LIB$ routine, each HFS$ routine of the govax host file library,
//     each JSON$ routine of the govax JSON library, and the CLI$ routines that
//     read a command line. A declaration tells the compiler how to pass each
//     argument.
//
// A name that a program does not use costs nothing. %REPLACE produces no code,
// and a BASED structure has no storage of its own.
//
// # Files
//
//   - sysdef.go: Module, [Names], and the constant modules.
//   - services.go: the declarations of the system services. The arguments are
//     in services_generated.go.
//   - routines.go: the declarations of the LIB$ routines. The arguments are in
//     routines_generated.go.
//   - hfs.go: the declarations of the HFS$ routines.
//   - json.go: the declarations of the JSON$ routines.
//   - library.go: [Library], which writes all the modules as a VMS text
//     library.
//   - modules/: the modules written by hand, embedded in govax.
//
// The command in the subdirectory gen writes the two generated files. The
// command in mkpligsysdef writes the text library.
//
// # Changes
//
//   - To correct a generated declaration, add an entry to serviceOverrides or
//     routineOverrides. Do not edit the generated files.
//   - To add a structure, write a file in modules/ from a manual that govax may
//     use. The project never copies the text of a VMS library.
//   - After any change, run "go generate ./internal/sysdeflib". It updates
//     pligsysdef.tlb, the copy of the library on the system volume, and a test
//     fails if that copy is out of date.
//
// # Testing
//
// TestEveryModuleCompiles compiles each module, and TestAllModulesTogether
// compiles them in one program, which finds names that conflict.
// TestServicesMatchMacros compares the arguments of the services with the
// macros of govax. TestManualCalls compiles calls that the manuals show.
//
// Section 14 of docs/PLI-INTERNALS.md describes the modules, and
// docs/planning/PHASE-130 - PLI and VMS.md has the design.
package sysdef
