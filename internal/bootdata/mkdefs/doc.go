// Command mkdefs writes internal/bootdata/files/starletdef.mar, the source of
// the symbol definition macros in the system macro library of govax.
//
// A MACRO program uses a macro such as $SSDEF to define the names of a family
// of constants, here the status codes SS$_NORMAL, SS$_ACCVIO, and so on. There
// is one macro per family, and together they define thousands of names. They
// are generated because the values must match VMS exactly.
//
// Run it with "go generate ./internal/bootdata", which sets the current
// directory to internal/bootdata and then runs mkstarlet to build the library.
// It has no options.
//
// # Inputs
//
//   - Lists of names and values, each a file defined.txt in a directory of
//     testdata. Almost all the values come from probe programs that ran on a
//     real VMS system, so they record what the macros of VMS define. The
//     variable defined in main.go names the lists. If two lists have the same
//     family, the first one supplies it.
//   - The table vmsdef.LibrarySymbols, for the families in the variable
//     libraryFamilies, which no probe covered.
//   - The table vmsdef.GovaxDefinitions, which has the constants that only
//     govax defines, such as SYI$_BUILD_TIME. They are added to the macro of
//     their family.
//
// The macros must not be written from the macro library of VMS. govax is a
// clean-room project, and only the output of VMS may be used.
//
// # Adding a family
//
// Put a defined.txt list in the testdata directory of the probe. In it, a line
// "# $LPDEF" starts a family, and each line after it is a name and a
// hexadecimal value, such as "LP$M_CR = 0x1". Add the path to the
// variable defined, run go generate, and commit starletdef.mar and the library.
//
// Further reading: docs/planning/PHASE-32 - STARLET.MLB.md.
package main
