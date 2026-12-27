// Package listing formats the listing file of the PL/I compiler, which the
// command PLI/LIST writes.
//
// [Make] is the entry point. It receives an [Input], which holds what the
// passes of the compiler recorded, and returns the lines of the file.
// internal/pli builds the Input (listinginput.go, mapinput.go, and
// machinecode.go there), and internal/dclcmd writes the lines to the file.
// This package opens no files and does no analysis of the program. It
// decides only how each fact appears on the page.
//
// # Purpose of a listing
//
// A compiler listing is the printed record of one compilation. On a VAX,
// programmers debugged from it: the listing numbers each source line, shows
// how the compiler understood the nesting of the program, and prints each
// message under the line that caused it. Optional parts show where each
// variable is stored, where each name is used, and which instructions each
// statement became. A compilation with errors produces a listing also,
// because that is when the programmer needs it most.
//
// # Order of the contents
//
// A listing has these parts, in order:
//
//   - The source lines, with the messages in place.
//   - With /MACHINE_CODE, the generated instructions. A value of the
//     qualifier puts them between the source lines or before them instead.
//   - With /SHOW=MAP, the storage map: a table of names for each block, the
//     Psect Synopsis, the Procedure Definition Map, and the command line.
//     The storage map is omitted after an error, because storage was never
//     assigned.
//   - With /CROSS_REFERENCE, the lines that use each name. The names of a
//     block follow the storage map of that block.
//   - With /SHOW=STATISTICS, the figures for each pass.
//
// The 1983 manual describes the options in Tables 3-1 and 3-2. The VAX-11
// PL/I User's Guide prints samples in Figures A-1 to A-4. Where neither
// source shows a detail, the layout is the choice of govax.
//
// # Source lines
//
// Each source line has a line number, a nesting level, and a mark:
//
//	5   2        DO I = 1 TO W;
//	      T  W -> MAX - 1
//	      T  MAX -> 6
//	      E  DO I = 1 TO 6 - 1;
//
// The level is 1 in an external procedure. It increases by 1 in each
// internal procedure, begin block, and DO group. The marks are:
//
//   - | for a line that holds only a comment
//   - * for a line that the preprocessor skipped
//   - P for a line of a preprocessor procedure
//   - I for a line from an %INCLUDE file
//
// The T and E lines come from the preprocessor, which replaces names before
// the program is parsed. A T line (/SHOW=TRACE) shows one replacement. The E
// line (/SHOW=EXPANSION) shows the source line after all of them. Both are
// built from lex.Origin, the record in each token of the replacement that
// made it.
//
// # Pages
//
// The listing is divided into pages for a line printer. Each page starts
// with a form feed and a heading, which holds the title, the compiler
// version, the date, and the page number. Input.PageLines is the page
// length, 60 lines by default. The pager type in listing.go counts the
// lines, so every part must write through it. The program can control the
// listing with %PAGE, %TITLE, %SBTTL, and the %LIST and %NOLIST statements,
// which arrive as Input.Controls.
//
// # Files
//
//   - listing.go: Input, Make, the pager, headings, and source lines.
//   - levels.go: [Levels] and [Statements], which walk the syntax tree for
//     the nesting level and the statements, and [Ident].
//   - replacements.go: the T and E lines.
//   - show.go: [Show], the set of /SHOW options, and [DefaultShow].
//   - storagemap.go: the storage map and the cross reference.
//   - machine.go: the instructions for /MACHINE_CODE.
//
// # Maintenance
//
// A new kind of statement that contains other statements needs a case in
// levels.go. Without it, the statements inside appear at the wrong level.
//
// A new /SHOW option needs a field in Show and an entry in showOptions,
// which supplies the NO form also. If the option prints a fact that the
// compiler does not record yet, add a field to Input and fill it in
// internal/pli.
//
// # Testing
//
// listing_test.go compiles small programs with internal/pli and compares the
// lines. Each part has its own test, such as TestLevelsAndMarks,
// TestReplacements, TestStorageMap, and TestCrossReference.
//
// Section 16 of docs/PLI-INTERNALS.md follows one listing from the passes to
// the page.
package listing
