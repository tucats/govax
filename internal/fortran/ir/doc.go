// Package ir defines the intermediate representation of the FORTRAN compiler,
// and contains the fifth pass, lowering, which converts the tree of package
// sema to it.
//
// The driver, package fortran, calls [LowerWith], which returns a [Routine]
// for each routine of the program. Package opt improves the routines under
// /OPTIMIZE, and package codegen converts them to MACRO-32.
//
// # The purpose of an intermediate representation
//
// After semantic analysis the program is a tree that still resembles FORTRAN.
// A DO statement contains its body, and an array element is an array and its
// subscripts. The code generator needs a form that is closer to the machine,
// in which every step is explicit: where each value is in memory, which steps
// run one after another, and where control continues. Lowering makes the
// implicit rules of FORTRAN explicit, so that the code generator only has to
// choose instructions:
//
//   - A DO loop becomes the computation of its iteration count, a test, and
//     the steps at its end (section 5.3.1.1 of the 1988 language manual).
//   - An IF block becomes branches around its blocks.
//   - An array element becomes an address. It has the address of the array, a
//     constant offset, and an index that the hardware multiplies by the size
//     of an element.
//   - An array assignment becomes a nest of loops.
//   - PRINT becomes calls of the run-time library, FTNRTL, with a descriptor
//     for each item.
//   - An argument that is not a variable becomes a temporary variable, whose
//     address is passed.
//   - END becomes a return, with the value of a function or the status of a
//     main program.
//
// # Basic blocks
//
// The code of a routine is a list of basic blocks ([Block]). A basic block is
// a sequence of statements that always execute together, one after another.
// Nothing jumps into the middle of a block. A block ends with a terminator,
// which states where control continues:
//
//   - [Jump] continues at one block.
//   - [Branch] tests a condition and selects one of two blocks.
//   - [Switch] selects a block by an index, for a computed GO TO, a CASE, or
//     an alternate return.
//   - [Sign] selects one of three blocks by the sign of a value, for the
//     arithmetic IF.
//   - [IndirectJump] jumps through a variable that an ASSIGN statement set.
//     It lists the blocks that it can reach.
//   - [Return] leaves the routine. [NoReturn] follows a call that never
//     returns, such as STOP.
//
// Blocks make control flow visible. A pass can see which blocks can follow
// which, without knowledge of the statements that produced them. This is what
// an optimizer needs.
//
// # Statements
//
// A block contains few kinds of statement:
//
//   - [Assign] stores a value.
//   - [CharMove] copies text or a record, and fills the rest with blanks if
//     necessary.
//   - [Call] calls a routine by the VAX calling standard.
//   - [StackAllocate], [StackRelease], and [StackMark] manage storage on the
//     stack whose size is known only when the program runs, such as an
//     automatic array.
//
// # Expression trees
//
// The values in statements are expression trees: constants, loads from
// memory, addresses, and operations. Many compilers use one operation per
// statement instead, with a name for every intermediate value. A tree suits
// the VAX better, because its instructions accept any operand straight from
// memory. I = J*K + L needs two instructions and one register between them:
//
//	MULL3   J,K,R0
//	ADDL3   R0,L,I
//
// The tree shows the code generator which operands are leaves, which the
// instruction can name in place.
//
// A function reference is an exception. Lowering removes every call from its
// expression, puts it before the statement, and stores its value in a
// temporary. The code generator therefore never holds the value of a partial
// expression in a register across a call. The optimizer does keep variables
// in R6 to R11 across calls, because a called routine must preserve those
// registers.
//
// # Places
//
// A [Mem] is a place in memory. It has a base, a constant offset, and an
// optional index. The base is one of the following:
//
//   - A [Cell] is a variable, or a temporary of the compiler. FORTRAN
//     variables are static, so most cells are in the $LOCAL program section,
//     where semantic analysis placed them. A cell can also be in a common
//     block, in the stack frame for an AUTOMATIC variable or a RECURSIVE
//     routine, or in a register, if the optimizer chose that.
//   - A [Datum] is read-only data in the $PDATA program section, such as a
//     constant that is passed by reference, a text, or a descriptor.
//   - A [Param] is a dummy argument. It has no storage of its own. The
//     longword in the argument list has the address of the variable of the
//     caller. In a unit with ENTRY statements the position of that longword
//     depends on the entry point, so each entry point copies the address to a
//     cell (lowerentry.go).
//   - An address computed when the program runs, in the field Ptr.
//
// The names of the cells and data that lowering adds contain a $, which
// cannot clash with a FORTRAN name in the same form. $C1 is the count of a
// loop, $S1 the step, $T1 a temporary, $D1 a descriptor, $K1 a constant, and
// $IO1 an I/O control block. One statement uses a temporary, and the next can
// use it again.
//
// # Values that need special treatment
//
//   - COMPLEX. An expression becomes two trees, one for the real part and one
//     for the imaginary part (lowercomplex.go), so the code generator has no
//     complex arithmetic. A complex value as a whole is only moved, passed,
//     or returned. Its type is then Quad, Octa, or Hexa, which are names for
//     its size.
//   - CHARACTER. A value is a [Text], which is a place and a length.
//     Assignment is the statement CharMove. Comparison is the expression
//     [CharCmp], which can appear only where no register is in use, because
//     the VAX string instructions change R0 to R5. Elsewhere lowering stores
//     its result in a temporary first. A CHARACTER argument is passed by
//     descriptor, a block that has the address and the length. The parts of a
//     concatenation are moved into a temporary (lowerchars.go).
//   - Records. A field is the place of the record with an offset added
//     (lowerfield.go). Assignment of a whole record is a CharMove of its
//     length.
//   - Arrays with bounds that are known only when the program runs. A
//     descriptor in a cell ($B1) has the bounds, and the entry points fill it
//     in (lowerbounds.go).
//   - Pointers and allocatable arrays. A class NCA descriptor states where
//     the elements are. A descriptor inside a record is a located cell while
//     lowering works, and locate.go replaces it before lowering ends. No
//     other package sees one.
//   - Checks. [InRange] tests a subscript for /CHECK=BOUNDS, and [Guard]
//     tests a pointer for /CHECK=POINTERS.
//
// # An example
//
// The subroutine
//
//	    SUBROUTINE SUMUP(T, N, S)
//	    INTEGER N, T(10)
//	    S = 0
//	    DO 100 K = 1, N
//	100 S = S + T(K)
//	    END
//
// is lowered to the following routine, as [Dump] writes it. @N is the
// variable to which the dummy argument N points. @T-4[K] is the place at the
// address of T, less 4, plus 4 times K. That is T(K), because the first
// element is T(1).
//
//	routine SUMUP subroutine
//	  param T       L  argument 1
//	  param N       L  argument 2
//	  param S       F  argument 3
//	  cell  K       L  $LOCAL+0    variable K
//	  cell  $C1     L  $LOCAL+4    DO 100's count
//	  $LOCAL is 8 bytes
//	B1:
//	  ; line 3
//	  assign @S = 0.0
//	  ; line 4
//	  assign $C1 = @N
//	  assign K = 1
//	  branch le.L($C1, 0) B3 B2
//	B2: L100  ; DO 100's body
//	  ; line 5
//	  assign @S = add.F(@S, cvt.LF(@T-4[K]))
//	  assign K = add.L(K, 1)
//	  assign $C1 = sub.L($C1, 1)
//	  branch gt.L($C1, 0) B2 B3
//	B3:
//	  ; line 6
//	  return
//
// The letter in an operation is its type: L for a longword, F for F_floating.
// The iteration count, (N - 1 + 1)/1, has become N, because lowering combines
// the constants of a sum as it builds an expression. The count is computed
// before K is set, as the language requires. A count of zero or less skips
// the body.
//
// Every statement records the FORTRAN statement that it came from. The code
// generator uses this to write each source line as a comment above its
// instructions.
//
// # Code organization
//
// ir.go defines the representation, and is the file to read first. dump.go
// prints it, and check.go verifies it. The other files are lowering. lower.go
// starts it and lays out storage. The names of the others state their
// subjects:
//
//   - lowerstmt.go and lowerselect.go have statements and control.
//     lowerexpr.go, lowerintrinsic.go, and lowerpower.go have expressions.
//   - lowerarray.go has array assignments, which it converts to loops.
//     lowerwhere.go, lowerforall.go, lowertransform.go, and lowerfuse.go have
//     related forms.
//   - lowerargs.go has the passing of arguments, lowerentry.go has entry
//     points, and lowerinternal.go has internal procedures, which reach the
//     storage of their host.
//   - lowerio.go, lowerfile.go, and lowervfe.go have input and output.
//
// # Maintenance rules
//
//   - [Check] verifies the structure of a routine: every block ends with a
//     terminator, every jump goes to a block of the routine, every place
//     belongs to the routine, and the types of the operands agree. The tests
//     run it on every routine that they lower, and package opt runs it after
//     each pass. If you add a rule that later passes depend on, add it to
//     Check.
//   - A new kind of statement, terminator, or expression requires cases in
//     check.go and dump.go, in codegen, and in the analyses of package opt
//     (walker.go and effects.go). An analysis that ignores a node can make
//     the optimizer produce an incorrect program.
//   - Lowering reports no errors. If a program is incorrect, package sema
//     must have rejected it.
//   - Values that are marked VOLATILE keep their mark in Mem, and every load
//     and store of them must remain.
//
// # Testing
//
// TestGolden lowers each program in testdata and compares its dump with an
// .ir file. "go test ./internal/fortran/ir -update" rewrites those files.
// TestCheck verifies that Check detects damaged routines.
//
// # Further reading
//
// Section 9 of docs/FORTRAN-INTERNALS.md is a guided tour of this pass. In
// docs/planning, PHASE-75 - FORTRAN first light.md has the original design,
// PHASE-89 - reentrant FORTRAN.md describes storage in the frame, and
// PHASE-102 - Fortran 90 array expressions.md describes loops for array
// assignments.
package ir
