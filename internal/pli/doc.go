// Package pli is the PL/I compiler of govax. It compiles VAX-11 PL/I source
// text into MACRO-32, the assembly language of the VAX.
//
// PL/I is a language that IBM designed in the 1960s for both scientific and
// commercial programs. DIGITAL sold a compiler for its subset G on the VAX.
// govax compiles the language of that product, with some extensions from the
// PL/I of IBM.
//
// This package is the driver. [Compile] runs the passes, and each pass is a
// package below this one. The callers of Compile are the PLI command
// (internal/dclcmd/pli.go) and the build programs for the images that govax
// writes in PL/I. The compiler is plain Go. It knows nothing of the console,
// RMS, or the emulated machine. The caller reads the source files and
// supplies an opener for %INCLUDE files, and it writes the results.
//
// # From source to image
//
//	$ PLI METRIC          METRIC.PLI is compiled to METRIC.OBJ
//	$ LINK METRIC         METRIC.OBJ and PLIGRTL.EXE become METRIC.EXE
//	$ RUN METRIC
//
// The compiler itself produces MACRO text. The PLI command assembles that
// text in memory and writes the object file. PLI/MACRO writes the MACRO file
// as well, with each source line as a comment before its instructions. Read
// that file first when you study what the compiler does.
//
// PLIGRTL.EXE is the run-time library (internal/plirtl). Generated code calls
// it for work that is too long for a few instructions, such as input and
// output, conditions, and long bit strings.
//
// # Passes
//
// A compiler is a series of passes. Each pass reads the result of the
// previous one and produces something a step closer to machine code:
//
//	source text
//	   |  source, lex, prep     characters become tokens
//	   |  parse                 tokens become a syntax tree (ast)
//	   |  sema                  names and expressions receive a meaning
//	   |  ir                    the tree becomes simple steps
//	   |  opt                   the steps are improved (optional)
//	   v  codegen               the steps become VAX instructions
//	MACRO-32 text
//
// The packages are:
//
//   - source reads the lines of a file into one text and removes comments. It
//     records the file, line, and column of each character.
//   - lex divides the text into tokens: names, numbers, strings, and
//     operators.
//   - prep is the preprocessor. It obeys the % statements, which change the
//     program before it is compiled. It calls source and lex for each file,
//     when it reaches that file.
//   - parse recognizes each statement and builds a syntax tree. The package
//     ast defines the tree.
//   - sema finds the declaration of each name, applies the default
//     attributes, gives each expression a type, and assigns storage.
//   - ir lowers the tree to an intermediate representation, in which control
//     flow and storage are explicit.
//   - opt improves the intermediate representation, and later the
//     instructions. It implements /OPTIMIZE, the default.
//   - codegen chooses instructions and writes the MACRO text.
//
// These packages support the passes:
//
//   - diag has the text of every message.
//   - listing formats the listing file.
//   - strfn defines the string built-in functions in Go, for strings that are
//     constant.
//   - picture has the rules of PICTURE.
//   - sysdef has the definition modules of VMS, which %INCLUDE finds.
//
// Three packages are shared with the FORTRAN compiler: internal/macgen, which
// writes MACRO text and has passes over instructions, internal/flow, which
// analyzes control flow, and internal/dbgtable, which writes the debugger
// table.
//
// # Flow of a compilation
//
// Compile takes [Options], which correspond to the qualifiers of the PLI
// command, and a list of [File] values. It returns a [Result]:
//
//  1. prep.Process reads every file and returns the tokens.
//  2. parse.Parse builds the tree. This pass is skipped after a fatal
//     message.
//  3. sema.AnalyzeWith checks the tree. It runs even if the parser found
//     errors, so that one compilation reports as many problems as possible.
//  4. If there is no error, the program is lowered, optimized, and written.
//     Warnings do not prevent this.
//
// Result.MACRO is nil after an error. [Result.MakeListing] builds the
// listing, which is useful with or without errors.
//
// A mistake in the compiler itself must never produce a wrong program without
// notice. ir.Check examines each routine after lowering and after each
// optimizer pass. A failed check, or any other panic in the later passes, is
// reported to the user as the fatal message COMPILERBUG.
//
// # Files
//
//   - compile.go: Options, Result, Compile, and the MACRO header.
//   - check.go: the keywords of /CHECK.
//   - listinginput.go: the input of the listing, and the statistics.
//   - mapinput.go: the storage map and the cross reference.
//   - machinecode.go: the instructions for /MACHINE_CODE.
//
// # Compiler state
//
// A compilation has no global state. Several compilations can run at the same
// time in one process, for several users of one system, and
// TestConcurrentCompiles tests that. Tables in the packages are read-only
// after initialization. Keep them so.
//
// # Common changes
//
// A new statement or option usually touches every pass, in this order: ast,
// parse, sema, ir, codegen if a new kind of step is needed, and
// internal/plirtl if the work belongs in the library. The documentation of
// each package describes its part. Then add a program to testdata/pli with
// its expected output, and update docs/PLI-MANUAL.md.
//
// Some images of govax are written in PL/I and committed as binary files:
// internal/pcalc, internal/dclshr, internal/what, and internal/mountcmd. If
// you change the generated code, run go generate for each of those packages.
//
// # Testing
//
// Each pass has golden files, which hold its output for small programs. The
// tests here cover the driver. TestCompilerBug verifies the handling of a
// panic.
//
// The programs in testdata/pli are the main test of the whole compiler. The
// expected output was derived by hand or from an independent model, never
// copied from a run. internal/console runs them in pliprograms_test.go, both
// with and without /OPTIMIZE. TestPLIOptimizerRandom compiles generated
// programs both ways. TestPLI137Oracle compares the behavior with output from
// a real VMS system.
//
// # Further reading
//
//   - docs/PLI-INTERNALS.md is a tour of the compiler. Section 4 follows one
//     program through every pass.
//   - docs/PLI-MANUAL.md describes the language and the command for users.
//   - docs/planning/PHASE-119 - PLI support.md records the main design
//     decisions, and PHASE-205 - PLI performance.md the recent work on the
//     optimizer.
//
// "The 1983 manual", in comments throughout the compiler, is Programming in
// VAX-11 PL/I. A number such as 14.1.4 is a section of it.
package pli
