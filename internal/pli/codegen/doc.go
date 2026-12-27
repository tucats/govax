// Package codegen is the last pass of the PL/I compiler. It translates the
// intermediate representation (IR) of a program into VAX instructions, and
// writes them as MACRO-32 assembly language.
//
// The driver, internal/pli, calls [Generate]. The input is an ir.Program, in
// which every rule of PL/I is already explicit. The work of this package is
// to choose instructions, to assign registers to the values that an
// expression computes, and to lay out a file that a person can read. The
// MACRO assembler then makes an object module of the text, and LINK makes an
// image.
//
// The optimizer, internal/pli/opt, uses [Survey] from this package to learn
// which registers each statement needs. The dependency goes in that
// direction only. Codegen receives the optimizer's passes over instructions
// as a function, [Options].Improve.
//
// # VAX background
//
// The VAX has sixteen registers. R0 to R11 are for general use, AP points to
// the arguments of the current call, FP to its stack frame, SP to the top of
// the stack, and PC to the next instruction. An operand of almost any
// instruction can be in memory:
//
//	ADDL3   SQUARES.J(FP),#5,R0     R0 = J + 5
//
// J is a longword in the frame of the procedure SQUARES. The name SQUARES.J
// is its displacement from FP, a negative number.
//
// A procedure begins with .ENTRY and an entry mask. The CALLS instruction
// builds a frame and saves the registers that the mask names, and RET
// restores them. A procedure must save each of R2 to R11 that it changes. R0
// and R1 are free for any use, and R0 returns a value. The mask can also
// enable two traps, IV for integer overflow and DV for decimal overflow,
// which become the PL/I condition FIXEDOVERFLOW.
//
// Most instructions set the condition codes, which a conditional branch such
// as BEQL or BGTR then tests.
//
// # Contents of the file
//
// The driver writes a header (.TITLE, .IDENT, and comments). Generate then
// writes, in order:
//
//   - $DSCDEF, the system macro that defines the descriptor codes, if a
//     descriptor needs it
//   - a map of the variables that are declared outside all procedures
//   - the sections of STATIC, EXTERNAL, GLOBALDEF, and GLOBALREF variables
//   - for each routine, a storage map, which is a comment table of the frame
//     and the definitions of its symbols
//   - with /DEBUG, the table that describes the variables to the debugger
//   - the constant data of the routine, in the psect $PDATA
//   - the instructions of the routine, in the psect $CODE
//   - .END, which names the main procedure
//
// Each PL/I statement appears as a comment before its instructions
// (source.go). A statement is shown whole and only once.
//
// # Names
//
// Every symbol of a routine has the name of the routine, a period, and a
// name of its own. SQUARES.I is a variable, SQUARES.$K1 is a constant, and
// SQUARES.$3 is a label. A PL/I name can start with a dollar sign itself. It
// then receives a second one, so that the variable $T1 is SQUARES.$$T1 and
// cannot collide with a compiler name.
//
// # Expressions and registers
//
// A constant or a variable needs no register, because an instruction can
// name it directly. Only a computed value does. I = J*K + 5 becomes:
//
//	MULL3   SQUARES.J(FP),SQUARES.K(FP),R0
//	ADDL3   R0,#5,SQUARES.I(FP)
//
// Codegen computes expressions in R0 to R5 and uses the lowest free register
// first. It decides which operand to compute first by the rule of Sethi and
// Ullman: the operand that needs more registers comes first. While the other
// is computed, the first occupies only one register.
//
// Some trees need more registers than are free. The code in fit.go finds
// them before any instruction is written, and moves part of the computation
// to a spill slot, $Xn, in the frame. To do that, it must predict exactly how
// many registers the functions in expr.go will use.
//
// With /OPTIMIZE, the register allocator keeps variables in registers, which
// can include R0 to R5. ir.Routine.Held tells codegen which of those are
// busy during each statement. Survey reports the reverse: how many of them a
// statement needs, and which specific ones its instructions change.
//
// # Instruction choices
//
//   - Arithmetic uses longwords. A word or byte variable is converted with
//     CVTWL or CVTBL, and the result is converted back with CVTLW or CVTLB.
//     The conversion back traps if the value does not fit.
//   - When the target is also an operand, the form with two operands is
//     used: I = I + 1 is ADDL2 #1,SQUARES.I(FP).
//   - An array element uses the indexed mode, ARRAYS.A-2(FP)[R0]. The
//     processor multiplies the index by the size of the operand. When the
//     size of the element differs, the code multiplies the index first.
//   - Division by a power of two uses DIVL3, and not a shift, because PL/I
//     truncates toward zero. A shift to the right rounds a negative number
//     down.
//   - The product or quotient of scaled numbers uses EMUL and EDIV with a
//     quadword in the frame, $Q.
//   - A string of 16 bytes or less is copied with MOVQ, MOVL, MOVW, and MOVB,
//     which change no register. A longer one uses MOVC3, or MOVC5 to pad with
//     blanks. Those two instructions change R0 to R5.
//   - Strings are compared with CMPC3 or CMPC5 and an unsigned branch.
//   - Packed decimal and floating instructions work on operands in memory
//     (decimal.go and float.go).
//   - A library routine is called with CALLS and a G^ address, because the
//     routine is in another image. Arguments are pushed in reverse order.
//   - A Switch becomes a CASEL instruction and a table of offsets.
//
// # Branches
//
// The code for a condition (jumpIf in routine.go) tests as little as it
// can. For A & B, the second test runs only if the first is true. No branch
// is written to the block that follows in the file.
//
// A VAX conditional branch reaches only 127 bytes. MACRO does not lengthen
// a branch that is too short, so the code uses a pair of branches that
// reaches much farther:
//
//	        BLEQ    SQUARES.$4
//	        BRW     SQUARES.$3
//	SQUARES.$4:
//
// macgen.Far handles a target that is too far even for BRW. With /OPTIMIZE,
// the branch pass of internal/macgen shortens the pair to one branch where
// one is enough.
//
// # Files
//
//   - generate.go: Generate, the storage map, and the constant data.
//   - routine.go: the blocks, statements, calls, and terminators of a
//     routine.
//   - expr.go: values, operands, and the register pool.
//   - fit.go: the register counts and the spill slots.
//   - scratch.go: Survey, and the registers that the optimizer holds.
//   - optforms.go: instructions that only /OPTIMIZE selects, such as BBS,
//     BISB2, and ACBL.
//   - decimal.go, float.go, power.go, and convert.go: the arithmetic types.
//   - statics.go: the sections of static storage.
//   - source.go: the source lines in the comments.
//   - inline.go: the marks around code that was expanded in line, from which
//     a traceback names the original procedure.
//   - debugtable.go: the debugger table, by way of internal/dbgtable.
//
// internal/macgen supplies the list of instructions, the text layout, and
// the passes over instructions. The FORTRAN compiler shares it.
//
// # Maintenance
//
// Keep these rules when you change the package:
//
//   - A change to operand, compute, or place in expr.go usually needs the
//     same change in the counts of fit.go. If they disagree, the generator
//     runs out of registers and panics. Tests set [VerifyRegisters], which
//     compares each prediction with what happened.
//   - The output of /NOOPTIMIZE is fixed by golden files. Put an improvement
//     in optforms.go or in internal/pli/opt, behind Options.Optimize.
//   - Record every register that an instruction changes, so that the entry
//     mask and Survey are correct.
//   - Code.Check verifies the labels and branches of each routine. A failure
//     is a panic, which the driver reports as COMPILERBUG. No wrong file is
//     written.
//
// # Testing
//
// TestGolden compares the generated files with testdata/*.mar and assembles
// each one with the MACRO assembler of govax. Run it with -update to rewrite
// them. TestSpills, TestFarBranches, and TestLabelRegisters cover the limits
// on registers and branches. The tests of internal/pli/opt check the counts
// of registers over the whole corpus. The programs of testdata/pli run from
// end to end in internal/console.
//
// Sections 4, 7, and 9 of docs/PLI-INTERNALS.md show the code for example
// programs.
package codegen
