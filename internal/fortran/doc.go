// Package fortran is the govax FORTRAN compiler. It compiles a source file in
// VAX FORTRAN, Fortran 90, or Fortran 95 to VAX MACRO-32.
//
// The package itself is only the driver, which runs the passes of the
// compiler in order. Each pass is a package below this one, with a doc.go
// that explains it. This comment describes how the parts fit together and
// defines the terms that the comments use.
//
// # The compiler from the outside
//
// A user compiles and runs a program with these DCL commands:
//
//	$ FORTRAN SQUARES      ! SQUARES.FOR -> SQUARES.OBJ
//	$ LINK SQUARES         ! SQUARES.OBJ -> SQUARES.EXE
//	$ RUN SQUARES
//
// The FORTRAN command (internal/dclcmd, fortran.go) reads the source file and
// calls [CompileAll]. The compiler returns MACRO-32 text. The command
// assembles that text in memory with internal/asm and writes the object file
// (fortranobject.go). With /MACRO it also writes the text as a .MAR file.
// "govax fortran" runs the same command from the shell of the host.
//
// LINK combines the object file with FTNRTL.EXE (internal/ftnrtl), the
// run-time library that performs all input and output for FORTRAN programs.
//
// # Passes
//
// A compiler is a series of passes. Each pass reads the result of the one
// before it and produces something closer to machine code:
//
//	source text
//	   |  source    lines and columns become statements
//	   |  lex       each statement becomes a list of tokens
//	   |  parse     the tokens become a syntax tree (ast)
//	   |  sema      names receive types and storage; rules are checked
//	   |  ir        the tree becomes basic blocks and simple operations
//	   |  opt       the blocks are improved (/OPTIMIZE)
//	   |  codegen   VAX instructions are chosen
//	MACRO-32 text
//
// The other packages support the passes:
//
//   - ast defines the syntax tree.
//   - diag has the messages of every pass.
//   - format parses the text of a FORMAT statement, for sema.
//   - listing lays out the file that /LIST writes.
//   - dbgtable defines the comments that describe variables to the debugger.
//   - sysdef supplies the modules of VMS definitions that a program can
//     include.
//
// The optimizer and the code generator share internal/macgen and
// internal/flow with the PL/I compiler (internal/pli).
//
// # The driver
//
// Compile, in compile.go, compiles one file. CompileAll compiles several
// files as one program. The driver stops after the pass in which errors make
// the next one useless, and otherwise continues, so that one compilation
// reports as many problems as possible. A listing is produced even if there
// were errors.
//
// The [Result] has the MACRO text, the listing, the messages, and the text of
// a module file for each Fortran 90 module. The command writes the files.
// debug.go implements the keywords of /DEBUG, and listinginput.go collects
// the facts for the listing.
//
// The compiler is plain Go. It knows nothing of the console, RMS, or the
// emulated machine. It cannot open a file, and it has no global state that
// changes, because the FORTRAN commands of two users can run at the same
// time. [Options] supplies what it needs from outside:
//
//   - Includes is a source.Opener, which finds the text for an INCLUDE
//     statement.
//   - Modules is a sema.ModuleFinder, which finds the module file for a USE
//     statement.
//   - Compiled is the time that appears in the output, so a compilation can
//     be repeated exactly.
//
// This makes every pass testable with strings alone.
//
// # Starting points
//
// docs/FORTRAN-INTERNALS.md is a guided tour that follows one small program
// through every pass. Read its first two sections before the code. Then read
// the doc.go of each pass, in order. A good first exercise is to compile a
// program of three lines with FORTRAN/MACRO, once with /NOOPTIMIZE and once
// without, and to compare the two .MAR files. Every FORTRAN line appears
// there as a comment above its instructions.
//
// Comments cite their sources briefly:
//
//   - "Section 5.3.1", or a table, figure, or appendix, refers to the 1988
//     VAX FORTRAN Language Reference Manual. For Fortran 90 the comments name
//     the standard.
//   - "Decision 10" or "subtask 4" is a numbered item in a phase document,
//     docs/planning/PHASE-nn - topic.md.
//   - "Unconfirmed" or "ours" marks a rule that neither a manual nor a run on
//     a real VAX settled.
//   - A statement about VMS behavior is based on probe programs that were run
//     on VMS. Their results are in directories of testdata.
//
// # Adding a language feature
//
// A new statement or form usually passes through every package. Work in the
// order of the passes, and test each one before you continue:
//
//  1. lex recognizes the statement, and ast and parse give it a node.
//  2. sema checks it and gives it a typed form.
//  3. ir lowers it, usually to operations that exist already. In that case
//     opt and codegen need no change.
//  4. A program in testdata/fortran or testdata/fortran90 at the root of the
//     repository runs it from start to finish. Work out the expected output
//     by hand, never by copying it from a run.
//  5. docs/FORTRAN-MANUAL.md describes it to the user.
//
// The doc.go of each package has its own instructions. An unsupported feature
// must be reported as NOTIMPL. A program that uses it must never compile to
// something wrong.
//
// # Testing
//
// Most tests compile a few lines and compare the result with a golden file in
// the testdata directory of the package. The -update flag of those tests
// rewrites the files. Read the differences before you accept them.
//
// In this package, TestNoF90Unchanged verifies that a change for Fortran 90
// does not affect older programs. TestConcurrentCompiles finds shared state
// when it runs with the race detector. TestDebugChangesNoCode verifies that
// /DEBUG does not change the instructions.
//
// The programs of the corpora run in internal/console, optimized and not
// optimized (TestFortranPrograms, TestFortran90Programs). Those tests are
// slow, so put a test in the packages of the compiler if you can.
//
// # Glossary: FORTRAN
//
//   - Program unit: a main program, a subroutine, a function, a BLOCK DATA
//     subprogram, or a module. A source file can have several.
//   - Module: a Fortran 90 unit that contains declarations and procedures for
//     other units, which refer to it with USE.
//   - Internal procedure: a procedure inside a program unit, its host, whose
//     names it can use.
//   - Fixed form: the layout of punched cards. Columns 1 to 5 have a
//     statement label, column 6 marks a continuation, and columns 7 to 72
//     have the statement. A C or * in column 1 makes a comment. Free form,
//     from Fortran 90, has no columns.
//   - Statement label: a number that names a statement, for GO TO, DO, and
//     FORMAT.
//   - Implicit typing: a name that is not declared is INTEGER if it starts
//     with I to N, and REAL otherwise, unless an IMPLICIT statement changes
//     this.
//   - Dummy argument: a name in the argument list of a subroutine or
//     function. It represents the variable that the caller passes, which is
//     the actual argument. FORTRAN passes the address, so an assignment to
//     the dummy argument changes the variable of the caller.
//   - COMMON block: storage that program units share by name. Each unit can
//     name the parts differently.
//   - EQUIVALENCE: a statement that makes two or more names share storage,
//     like a union in C.
//   - Hollerith constant: an old notation for text, such as 5HHELLO. It has a
//     count, an H, and that many characters.
//   - Intrinsic function: a function that the language defines, such as SQRT.
//   - Statement function: a function of one line inside a unit, such as F(X)
//     = X*X + 1.
//   - Unit, in input and output: a number that identifies a file or the
//     terminal, as in WRITE (6, 100). It is unrelated to a program unit.
//
// # Glossary: compilers
//
//   - Token: one word of a statement, such as a name, a number, or an
//     operator.
//   - Syntax tree (AST): a tree of Go structs whose shape is the grammar of
//     the program.
//   - Semantic analysis: the determination of what the tree means, such as
//     the type and the storage of each name.
//   - Symbol table: the table of the names in a unit and what is known about
//     each.
//   - Constant folding: the computation of a constant expression during
//     compilation, so that 2*3 becomes 6.
//   - Intermediate representation (IR): a form between the tree and the
//     machine code, simple enough to analyze.
//   - Lowering: the conversion of a construct, such as a DO loop, into
//     simpler steps.
//   - Basic block: a sequence of statements that always execute together. It
//     ends with a terminator, such as a branch, and nothing jumps into the
//     middle of it.
//   - Dominator: a block that every path to another block passes through.
//   - Temporary: storage that the compiler creates for a value between two
//     steps. Its name contains a $, as in $T1.
//   - Liveness: whether a value can still be read later. A store of a value
//     that is not live is dead.
//   - Web, or live range: a set of stores into a variable and the reads that
//     can see them.
//   - Inline expansion: the replacement of a call with a copy of the code of
//     the procedure.
//   - Register allocation: the choice of the values that are kept in
//     registers.
//
// # Glossary: the VAX and VMS
//
//   - MACRO-32: the assembly language of the VAX. A line is an instruction
//     (MOVL A,B copies A to B) or a directive to the assembler (.LONG 5
//     reserves a longword with the value 5).
//   - Byte, word, longword, quadword, octaword: 1, 2, 4, 8, and 16 bytes. The
//     last letter of an instruction usually indicates the size, as in MOVB,
//     MOVW, MOVL, and MOVQ.
//   - F, D, G, and H floating: the VAX floating-point formats. REAL*4 is F,
//     REAL*8 is D or G (/G_FLOATING), and REAL*16 is H. They differ from the
//     IEEE 754 formats of Go, so the compiler computes with
//     internal/vaxfloat.
//   - Registers: R0 to R11 for values, AP (argument pointer), FP (frame
//     pointer), SP (stack pointer), and PC (program counter).
//   - Calling standard: the rules for a call. CALLS pushes a count of the
//     arguments and calls a routine, which finds the arguments through AP. A
//     value is returned in R0, and in R1 if it has 8 bytes. The entry mask of
//     a routine lists the registers from R2 up that it changes. CALLS saves
//     them and RET restores them.
//   - Program section (psect): a named region that the linker combines from
//     all the object files. The compiler uses $CODE for instructions, $LOCAL
//     for static variables, and $PDATA for read-only data. Each COMMON block
//     and each module has a section of its own.
//   - Cell: the term in the IR for a variable or temporary. A datum is a
//     piece of read-only data.
//   - Descriptor: a small block that tells a called routine where a string or
//     an array is, and how large it is.
//   - Condition: the VMS form of an exception. A routine signals a condition
//     value, and handlers in the routines that called it can respond.
//   - Shareable image: the VMS form of a shared library. FTNRTL has the input
//     and output of FORTRAN, MTHRTL (internal/mthrtl) the mathematical
//     functions, and LIBRTL (internal/librtl) general routines.
//
// # Further reading
//
// In docs/planning, PHASE-74 - FORTRAN plan.md has the decisions about the
// VAX FORTRAN compiler, PHASE-99 - Fortran 90.md those about Fortran 90, and
// PHASE-206 - FORTRAN performance.md the latest work on the optimizer.
package fortran
