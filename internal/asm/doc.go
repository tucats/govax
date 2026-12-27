// Package asm implements the VAX assembler in govax. It translates MACRO-32,
// the assembly language of the VAX, into VAX instructions and data.
//
// An assembler reads a program in which each statement names one machine
// instruction, one item of data, or one directive (an order to the assembler
// itself), and produces the bytes that the statements stand for:
//
//	COUNT:  .LONG   5               ; a label, a directive, and its operand
//	LOOP:   ADDL2   R1,R0           ; an instruction: C0 51 50
//	        SOBGTR  R2,LOOP         ; branches back to the label LOOP
//
// Most of the work is in the names. LOOP stands for an address, and the
// assembler has to work out which one. It may not know yet, because the label
// is further down the file, or it may never know, because the label is in
// another file. The sections below describe how the package handles both.
//
// # Callers
//
// The package has two kinds of caller, and an [Assembler] is set to one of
// two dialects to suit them:
//
//   - [DialectMACRO] is VAX MACRO-32 itself. The MACRO command (package
//     dclcmd) uses it to produce an object module and a listing. So do the
//     FORTRAN and PL/I commands, because both compilers write MACRO-32, and
//     the packages that build the committed images (package rtlbuild).
//   - [DialectConsole], the default, is the language of the console command
//     ASM (package machine). It assembles straight into the memory of the
//     emulated machine. It adds directives that make no sense in an object
//     module, such as .REGION, .SCB, and .SHIM. The debugger command
//     DEPOSIT/INSTRUCTION uses this dialect too.
//
// The two dialects share the expression evaluator, the instruction encoder,
// the symbol table, and the directive table. They differ in the directives
// that they allow, in the location of what they assemble, and in error
// handling. The console dialect stops at the first error. The MACRO dialect
// records each error and continues, so that one assembly reports them all.
//
// The package does not read or write files. The caller passes the source as a
// string, supplies functions that find .INCLUDE files and macro libraries,
// and writes the results. The instruction table comes from package cpu, so
// the assembler and the processor cannot disagree about an opcode. The
// opposite translation, from bytes to text, is in package disasm.
//
// # An assembly from start to finish
//
// The MACRO command makes these calls:
//
//	a := asm.New(false)
//	a.SetDialect(asm.DialectMACRO)
//	a.SetMacroLibraries(libraries...)
//	a.SetListing(true)
//	_, err := a.Assemble(source)
//	module, err := a.Object(asm.ObjectOptions{...})
//	lines := a.Listing(asm.ListingOptions{...})
//
// Real MACRO reads its source twice. This assembler reads it once, and then
// completes the values that it could not compute earlier. Each line takes the
// following path:
//
//  1. runSource (source.go) hands the line to the macro definition that is
//     being collected, if there is one.
//  2. statement (assembler.go) joins continuation lines, removes the comment,
//     and converts to uppercase everything outside quoted text.
//  3. assembleStatement (assembler.go) defines a label, if there is one. It
//     then tries the rest of the line as an assignment, a directive, a macro
//     call, and an instruction, in that order. A macro therefore hides an
//     instruction of the same name.
//  4. Each byte that a statement produces is stored in the current program
//     section, and the location counter moves past it.
//
// When the source ends, finish (reloc.go) completes the values that are still
// waiting. [Assembler.Object] then converts the result to an object module.
//
// # Program sections and the location counter
//
// The location counter, written "." in a program, is the address at which the
// next byte goes. A program section, or psect, is a named region with a
// location counter of its own. A program uses psects to separate code, constant
// data, and variables, although the source mixes them:
//
//	        .PSECT  DATA,NOEXE,WRT
//	COUNT:  .LONG   5
//	        .PSECT  CODE,EXE,NOWRT
//	START:  .WORD   0
//
// Attributes such as EXE and WRT tell the linker what the section may be used
// for (psect.go). The linker gathers the pieces of each psect from all the
// modules and chooses their addresses. While assembling, therefore, an address
// in a psect is only an offset from a base that nobody knows yet. Such a psect
// is called relocatable.
//
// The type section (section.go) represents a location counter in both
// dialects. In the console dialect there are two sections, P0 and S0, and
// their base addresses are known. In the MACRO dialect every psect is a
// section. Assembly begins in the absolute psect, and moves to the blank psect
// when code or data appears before any .PSECT directive.
//
// # Expressions, fixups, and relocation
//
// Expressions are evaluated in 32 bits. All binary operators have the same
// priority and apply from left to right, so 1+2*3 is 9. Angle brackets group
// (value.go).
//
// The value of an expression is either a constant or a tree of the type rexpr
// (reloc.go). The tree is used when a constant is not possible, because the
// expression contains a symbol that is not defined yet or the base of a
// relocatable psect. The assembler then stores a placeholder and
// records a fixup, which names the place, the form of the value, and the
// tree. A fixup ends in one of two ways:
//
//   - The missing symbol is defined, the value becomes a constant, and the
//     assembler stores it.
//   - The value still depends on a relocatable base or on a symbol that no
//     statement defined. The fixup becomes a relocation, which is an
//     instruction to the linker to compute and store the value.
//
// The tree keeps the shape in which the expression was written, because real
// MACRO passes the expression to the linker without simplifying it. EXT+4
// becomes three linker commands: push EXT, push 4, and add. The one exception is
// the difference of two labels in the same psect, which is a constant. Do not
// simplify other trees, or the object modules stop matching those of real MACRO.
//
// An instruction is encoded as an opcode followed by one operand specifier for
// each operand (opcode.go, operand.go). The assembler does not lengthen a
// branch that turns out not to reach its target. It reports an error.
//
// # Symbols
//
// The symbol table is in symbol.go. A label such as 10$ is a local label. It
// is visible only between two ordinary labels, so every routine can have its
// own 10$. An undefined symbol is external in the MACRO dialect, and the linker
// supplies it, unless the program disables that rule with .DISABLE GLOBAL.
//
// # Macros and macro libraries
//
// A macro is a named piece of source text with parameters. A call is replaced
// by the text, with the arguments substituted, and the result is assembled as
// if it had been written there. A repeat block assembles its text several
// times. The comments at the top of macros.go, macroargs.go, repeat.go, and
// macroattr.go teach these features to a reader who has not met them.
//
// The text of an expansion becomes a new source on top of the source stack
// (source.go), and .INCLUDE files use the same stack. The stack is also what
// lets an error report the line of the call and the line in the macro.
//
// A macro library is a librarian file with one module for each macro. When a
// statement names an unknown operation, the assembler searches the libraries,
// loads the definition, and calls it (maclib.go). The system macros, such as
// $EXIT_S and $FAB, come from such a library. [SystemMacros] returns the
// library that is built into govax.
//
// # Object modules and debug records
//
// Real MACRO writes its object records in the order of the source, not the
// order of the psects. The MACRO dialect therefore records each step of its
// output as an event (output.go), and [Assembler.Object] replays the events
// (object.go). The same rule explains overwrite.go: if a program stores twice
// in one place, both stores are written, and the last one wins in the linker.
//
// An object module also describes the program to the traceback facility and to
// the debugger. Traceback records name the routines, and are on by default.
// Debugger records add the symbols, their data types, and the line-number table
// (debug.go), and are requested by /DEBUG or .ENABLE DEBUG. Package obj defines
// both formats.
//
// The compilers put special comments in the MACRO that they write.
// compilerline.go recognizes them and records the lines of the FORTRAN or PL/I
// source, and the stretches of code that were expanded in line, in the
// traceback records. Package dbgtable defines the comments. A MACRO file
// without them assembles exactly as real MACRO would assemble it.
//
// # Listings and messages
//
// A listing shows each source line beside the bytes that it produced. Those
// bytes may not be final until the assembly ends, so listing.go only records
// what each line stored. The pages are laid out afterwards:
//
//   - listpage.go lays out the source pages.
//   - listctl.go implements the directives that choose the lines to show.
//   - listclose.go lays out the symbol table, the psect synopsis, and the
//     statistics.
//   - xref.go lays out the cross-reference.
//   - update.go adds the marks of MACRO/UPDATE.
//
// govax reports an error with a condition of its own (package vmserrors).
// macmsg.go translates it to the message that real MACRO gives for the same
// problem. terminal.go produces the lines that the MACRO command displays.
//
// # Common changes
//
// To add a directive, add an entry to the table directives (directive.go). The
// entry states the dialects that allow the directive and the function that
// assembles it. If the directive stores data, also add its type to
// dataDirectiveTypes (debug.go), so that the debugger displays the data
// correctly. To add an error, add its MACRO message to macroIdents (macmsg.go).
// An instruction is added in package cpu, not here.
//
// When the behavior is in doubt, real MACRO decides. A committed image also
// depends on this package, so a change here may require "go generate" (package
// buildver).
//
// # Testing
//
// The tests compare the output with files that VAX MACRO produced on VMS, in
// testdata/mar and in the probe directories that the tests name.
// TestFixtureLadderObjects and TestOracleObjects compare object modules record
// by record, TestDebugRecords compares debugger records, and other tests
// compare listings. TestGoldenFixtures compares the console dialect with stored
// results. Run it with -update to rewrite them after a deliberate change.
//
// # Further reading
//
//   - docs/MACRO32-MANUAL.md describes the language for its users.
//   - docs/DEBUG-RECORDS.md describes the debugger records.
//   - docs/planning/PHASE-27 - MACRO32 objects.md, PHASE-28 - MACRO32
//     macros.md, and PHASE-29 - MACRO 32 listings.md record the evidence for
//     the rules.
//   - The VAX MACRO and Instruction Set Reference Manual is the authority on
//     the language, and the VMS Linker Utility Manual on the object language.
package asm
