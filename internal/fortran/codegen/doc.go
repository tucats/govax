// Package codegen is the last pass of the FORTRAN compiler, its code
// generator. It converts the intermediate representation of package ir to VAX
// MACRO-32 source text.
//
// The driver, package fortran, calls [Generate] with the routines of a file
// and [Options]. The FORTRAN command then assembles the result into an object
// file, or writes it as a .MAR file for /MACRO. This package also supplies
// the storage maps for the listing. The code that writes and improves
// instructions in general, without knowledge of FORTRAN, is in
// internal/macgen, which the PL/I compiler also uses.
//
// A code generator has two tasks. It chooses the instructions and addressing
// modes for each operation of the program, and it writes the result as a file
// that another program can read.
//
// # Background: the VAX
//
// The VAX has 16 registers. R0 to R11 are for values. AP points at the
// argument list of the current call, FP at its stack frame, and SP at the top
// of the stack. PC is the address of the next instruction.
//
// Nearly every instruction accepts any operand straight from memory, in any
// addressing mode. The arithmetic instructions have a form with two operands
// (ADDL2 A,B adds A to B) and a form with three (ADDL3 A,B,C stores the sum
// in C). The last letter before the digit is the type of the operands, such
// as L for a longword and F for F_floating.
//
// # Choosing instructions
//
// The operations in an expression tree need registers only for the values
// inside the tree. The leaves, which are variables, constants, and array
// elements, are operands in place. For I = J*K + L in a routine T whose
// variables are all static, the code is
//
//	MULL3   T.J,T.K,R0
//	ADDL3   R0,T.L,T.I
//
// The last operation writes directly to its target. If the target is also an
// operand, the form with two operands is used, so I = I + J is ADDL2 T.J,T.I.
// Adding or subtracting 1 uses INCL or DECL.
//
// The functions of expr.go implement this. The function operand returns the
// text for an operand, and computes the value into a register if no text can
// represent it.
//
// # Registers for expressions
//
// Values inside a tree use the lowest register that is free. A D_floating or
// G_floating value needs two consecutive registers and an H_floating value
// four, which an instruction names by the first.
//
// The order in which operands are computed determines how many registers a
// tree needs. The rule of Sethi and Ullman gives the smallest number: compute
// first the operand that needs more registers, because its result is then
// held in only one while the other is computed. The function need counts the
// registers. If an expression needs more than a fixed budget, fit first
// computes its largest parts into cells in memory, $X1 and so on. This is
// called spilling. The registers therefore never run out.
//
// A routine can change R0 and R1 freely, but it must preserve R2 to R11. It
// names the ones that it uses in its entry mask, and the CALLS instruction
// saves them. The code generator holds no value of an expression in a
// register across a call, because lowering removed the calls from
// expressions. The optimizer assigns R6 to R11 to variables, and this package
// uses the registers that it finds in the cells. [ExpressionRegisters] tells
// the optimizer which registers the expressions of a routine need.
//
// # Places as operands
//
//   - A variable is its symbol.
//   - A dummy argument is @n(AP), the variable whose address is n bytes into
//     the argument list.
//   - An array element uses indexed mode, base[Rx]. The hardware multiplies
//     Rx by the size of the operand and adds it to the address of the base.
//     The constant offset is part of the base, so V(I) of V(1:10) is
//     T.V-4[R0]. A dummy array has no room for an offset in @n(AP), so the
//     offset is part of the index.
//   - A place whose address is computed when the program runs is reached
//     through memory if possible, as in @4(R0), and otherwise with the
//     address in a register.
//   - In an internal procedure, a variable in the stack frame of the host is
//     reached through R10, which the procedure loads with the frame pointer
//     of the host.
//
// # Constants
//
// An integer constant is an immediate operand, #n, which MACRO encodes as a
// short literal if it fits. The compiler does not let MACRO convert
// floating-point constants. It computes their bits with internal/vaxfloat,
// which rounds as the processor does. The bits appear in one of three ways:
//
//   - A value that a floating-point short literal can represent exactly is
//     written as one, such as S^#1.0, where an instruction reads a
//     floating-point operand.
//   - A move of a constant writes the bits as an integer, such as MOVL
//     #^X00004080,T.X.
//   - Any other constant is read-only data in the $PDATA program section,
//     with a name such as $KF1.
//
// # Conditions and branches
//
// A comparison is a CMP instruction, or a TST for a comparison with zero, and
// a branch on the condition codes (cond.go). The TST is omitted if the
// instruction before it already set the codes for the value. A LOGICAL value
// is tested by its lowest bit, with BLBS and BLBC. The operators .NOT.,
// .AND., and .OR. in a condition become branches, so the second operand is
// skipped if the first determines the result.
//
// The conditional branches of the VAX reach only 127 bytes, and the length of
// the code between is not known while instructions are chosen. A branch to a
// distant block is therefore the opposite condition around a BRW, which
// reaches 32K:
//
//	TSTL    T.I               ; I .GT. 0?
//	BLEQ    T.$1              ; no, continue
//	BRW     T.L10             ; yes, to label 10
//	T.$1:
//
// This form is always correct. Under /OPTIMIZE the pass Branches of
// internal/macgen replaces it with BGTR T.L10 if the target is near enough.
// In a very long routine, the function Far of internal/macgen replaces a BRW
// that cannot reach its target. A block that follows the block before it
// needs no branch.
//
// A comparison of CHARACTER values uses CMPC3 or CMPC5 (chars.go), which
// compare bytes as unsigned numbers, so the unsigned branches follow. An
// assignment uses MOVC3 or MOVC5. These instructions change R0 to R5.
//
// # The list of instructions
//
// The instructions, labels, and source lines of a routine are collected in a
// list, a macgen.Code, and written when the routine is complete. The
// instruction passes of the optimizer work on the list. The driver passes
// them in as the function Options.Improve, because package opt imports this
// package and the reverse is not possible. code.go supplies the facts about
// FORTRAN variables that those passes need, such as whether two operands can
// overlap.
//
// # The MACRO file
//
// The file is intended to be read. Someone who traces the behavior of a
// program should find the FORTRAN statement next to its instructions. Each
// routine has a storage map in comments, its static storage in $LOCAL, its
// read-only data in $PDATA, and its code in $CODE. Each common block is a
// program section of its own. source.go writes each source line before the
// instructions that it became, together with the comments and declarations
// around it.
//
// Everything that a routine owns has a name that starts with the name of the
// routine (names.go). T.I is the variable I of routine T, T.L10 is the
// FORTRAN label 10, T.$C1 is the count of a loop, and T.$2 is a label of the
// compiler. MACRO permits a period in a symbol and FORTRAN does not permit
// one in a name, so these names never clash with names in the program.
//
// A routine with ENTRY statements has one more .ENTRY for each. Its code
// copies the addresses of the arguments to the cells that the body uses, and
// branches to the statement.
//
// With /DEBUG, debugtable.go writes the lines that describe the variables to
// the debugger (package dbgtable). The code of a call that was expanded in
// line lies between two marker comments (enter, in routine.go), so that a
// traceback can name the procedure.
//
// # Code organization
//
//   - generate.go has Generate, the program sections, the storage maps,
//     common blocks, and descriptors.
//   - routine.go has blocks, statements, calls, terminators, and entry masks.
//   - expr.go has expressions and operands. cond.go has conditions, and
//     chars.go has CHARACTER values.
//   - code.go, names.go, source.go, and debugtable.go have the subjects
//     described above.
//
// # Maintenance rules
//
//   - An instruction that changes registers implicitly, such as MOVC3, must
//     be used only where no register holds a value, and its registers must be
//     in the entry mask.
//   - Code that the debugger symbols require must not change the
//     instructions. TestDebugChangesNoCode in package fortran verifies this.
//   - The size of the code between a branch and its target is unknown here.
//     Always use the long form, and leave shortening to macgen.
//   - The passes of internal/macgen reason about every instruction and
//     operand form that appears here. Check them when you use a new one, and
//     in particular the size that Code.Bound computes for it. TestBoundsHold
//     in package opt compares those sizes with the output of the assembler.
//
// # Testing
//
// TestGolden compares the MACRO for each program in testdata with a .mar
// file, and assembles the file with internal/asm, which must report no
// message. "go test ./internal/fortran/codegen -update" rewrites the files.
// TestSelection checks the instructions for single statements. TestSpill
// checks expressions that need more registers than the budget, and
// TestFarBranches checks distant targets. In internal/console,
// TestFortranCodeRuns links compiled programs and runs them.
//
// # Further reading
//
// Section 10 of docs/FORTRAN-INTERNALS.md is a guided tour of this pass.
// docs/planning/PHASE-74 - FORTRAN plan.md has the decisions about names,
// sections, and constants. The language manual cited in the comments is the
// 1988 VAX FORTRAN Language Reference Manual.
package codegen
