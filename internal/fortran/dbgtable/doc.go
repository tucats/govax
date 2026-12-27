// Package dbgtable defines the table that a FORTRAN program compiled with
// /DEBUG supplies to the debugger about its variables, and reads and writes
// the lines of that table.
//
// # Purpose
//
// The compiler writes MACRO-32, and the MACRO assembler writes the debugger
// records of the object file. Those records know a variable only as a label
// on a storage directive. They do not record that the variable is REAL, that
// an array is 2 by 3, or that a dummy argument is reached through the
// argument pointer. The compiler therefore writes these facts into the MACRO
// file as comments. They generate no code, and the debugger recognizes them.
//
// The package is used on both sides of that exchange. The code generator
// (internal/fortran/codegen, debugtable.go) writes the lines. The debugger
// (internal/debugger) reads them with [Parse]. The package depends only on
// internal/dbgtable, the shared leaf that defines the grammar common to
// FORTRAN and PL/I: the ;DBG$ prefix, and the notation for places and bounds.
// [Place], [Bound], and the kinds of place are aliases of the types there.
// The records that are specific to PL/I have the word PLI after the prefix,
// and Parse skips them.
//
// # Lines of the table
//
// Each line starts with ;DBG$ and a letter. This example describes a
// subroutine with one REAL array and one INTEGER variable:
//
//	;DBG$ E SUB85 SUB85
//	;DBG$ V SUB85 A RF 4 A:1 1:? SUB85.$B1
//	;DBG$ V SUB85 I I 4 S:SUB85.I - -
//
// The letters are the following:
//
//   - E states that an entry point belongs to a program unit. It has the unit
//     and the entry point.
//   - V describes a variable. It has the unit, the name, the type, the size
//     of an element in bytes, the place, the bounds, and the symbol of a
//     descriptor. The size of a CHARACTER variable is its length, or 0 if the
//     caller passes the length. The bounds are - for a scalar. The descriptor
//     contains the bounds that are not known until the program runs, and is -
//     if there is none.
//   - S describes a structure: the unit, the name, the size, and D for a
//     Fortran 90 derived type or R for a DEC record structure. The components
//     of a derived type are named with %, and those of a record with a
//     period.
//   - C describes one component of a structure: the unit, the structure, the
//     name, the offset, the type, the size of an element, and the bounds.
//   - B states where a breakpoint at an entry point stops. It names the entry
//     point and a line, whose label is UNIT.$LINEn. That line follows the
//     code that copies descriptors and prepares arguments.
//   - H names a variable that the optimizer keeps in a register during a
//     loop, and the register.
//
// # Types and places
//
// A type is a code: I for INTEGER, L for LOGICAL, CH for CHARACTER, REC:name
// for a record of the named structure. A real type is R and the letter of its
// VAX floating format, so RF is REAL*4 in F_floating. A complex type is C and
// the letter, except that the H format is CH16, because CH is CHARACTER. A
// pointer has the type of its target after a ^, as in ^RF.
//
// A place is a letter and a symbol or a number. S:SUB85.I is the static
// storage at that symbol, A:1 is the address in argument 1, F:-8 is an offset
// from the frame pointer, and R:6 is register 6. The constants of
// internal/dbgtable describe every kind.
//
// The following lines describe a derived type and a variable of that type:
//
//	;DBG$ S GEO POINT 8 D
//	;DBG$ C GEO POINT X 0 RF 4 -
//	;DBG$ C GEO POINT Y 4 RF 4 -
//	;DBG$ V GEO PT REC:POINT 8 S:GEO.PT - -
//
// A nested DEC structure without a name receives one that starts with $,
// which no FORTRAN name does. The place of a Fortran 90 pointer is the
// storage of the pointer itself. That storage is a longword with the address
// of the target, or 0 if the pointer is not associated. For a CHARACTER
// pointer it is a class S descriptor, and for an array pointer a class NCA
// descriptor. The bounds of an array pointer are all written ?:?.
//
// # The traceback marker
//
// [TracebackMarker] is a different comment, which the compiler writes at the
// top of the MACRO file unless /DEBUG=NOTRACEBACK is given. It tells the
// govax MACRO assembler that the source comments in the file number the
// FORTRAN lines. [FortranLine] reads the number from such a comment. The
// assembler (internal/asm) then records FORTRAN line numbers in the object
// file, and a traceback reports the FORTRAN line rather than the MACRO line.
//
// # Changing the table
//
// The writer and the reader must change together. Add the new field or letter
// to the function that writes the line (such as Var.Line or [StructureLine])
// and to Parse. Then have codegen supply it and the debugger use it. A change
// to the notation for places or bounds belongs in internal/dbgtable, because
// PL/I uses it too. TestRoundTrip and the tests beside it write lines and
// read them back.
//
// # Further reading
//
// docs/planning/PHASE-85 - FORTRAN compiler usability.md describes the
// reasons for the table, and PHASE-110 - Fortran 90 compiler usability.md in
// the same directory describes structures and pointers.
// docs/FORTRAN-INTERNALS.md, section 18, follows a variable from the compiler
// to the debugger.
package dbgtable
