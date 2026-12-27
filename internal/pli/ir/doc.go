// Package ir defines the intermediate representation (IR) of the PL/I
// compiler, and contains lowering, the pass that produces it. Lowering
// translates the typed program from internal/pli/sema into simple steps.
//
// [LowerWith] is the entry point, and the driver (internal/pli) calls it. It
// returns a [Program], which internal/pli/opt can improve and which
// internal/pli/codegen turns into VAX instructions. The package reports no
// errors to the programmer, because sema has already found them all. The
// only choices it makes for the VAX are those that affect the shape of the
// code, such as the use of packed decimal temporaries. It never chooses
// registers.
//
// # Purpose of an intermediate representation
//
// After semantic analysis, the program still has the shape of PL/I. A DO
// statement contains its group, an IF contains its actions, and PUT contains
// a list of items. The code generator needs every step written down: where
// each value is, what runs after what, and where control goes next. Lowering
// is where the rules of PL/I become explicit code:
//
//   - A controlled DO becomes one evaluation of the start, limit, and step,
//     a test before each iteration, and an addition after it (section 14.1.4 of
//     the 1983 manual).
//   - An IF becomes a branch around its actions.
//   - The operators & and | in a test become conditions that are evaluated
//     only as far as necessary (section 12.3).
//   - INITIAL on an AUTOMATIC variable becomes assignments at the start of
//     the routine, which run at each activation (section 11.1.5).
//   - PUT and GET become calls of the run-time library, PLIGRTL.
//   - RETURN and the END of a procedure become a return of a value.
//
// # Example
//
// This loop:
//
//	DO I = 1 TO N;
//	    S = S + I;
//	END;
//
// becomes four basic blocks, shown here in outline:
//
//	entry:  $E1 = N              the limit, evaluated once
//	        I = 1
//	        jump test
//	test:   if I <= $E1 jump body, else done
//	body:   S = S + I
//	        I = I + 1
//	        jump test
//	done:   ...
//
// A basic block ([Block]) is a run of statements that control enters only at
// the top. A terminator ends each block and names the blocks that can
// follow. No jump goes to the middle of a block. This form lets the
// optimizer and the code generator reason about one block at a time.
//
// The terminators are [Jump], [Branch] on a condition, [Return],
// [NoReturn] after a call that never comes back, [Switch] for a jump through
// a table (a CASEL instruction), and [JumpVia] for a GOTO through a LABEL
// value.
//
// # Programs and routines
//
// A [Program] holds the routines of a compilation and its STATIC and
// EXTERNAL storage ([Static]). A [Routine] is one block of the PL/I program:
// a procedure, a begin block, or an ON-unit. An ENTRY statement adds an
// [Entry] to the routine that contains it.
//
// Each activation of a routine has a stack frame, which holds its AUTOMATIC
// variables. The register FP points to the frame, and the variables lie at
// negative offsets from it. Because each call makes a new frame, recursion
// needs nothing special.
//
// A nested block can use the variables of the block around it. Its caller
// passes the frame address of the outer block in R1, and the entry code saves
// that address in a slot named $LINK. The address is called the static link.
// To reach a variable that is two blocks out, the code follows two links.
// A begin block is lowered as a routine that is called from the place where
// it is written.
//
// A block with ON statements has a table of ON-units at the top of its
// frame, and a condition handler, which PLIGRTL supplies
// (lowercondition.go). An ON-unit is a routine that the handler calls.
//
// # Storage and places
//
// Storage has three forms:
//
//   - A [Slot] is a place in the frame: a variable of the program, or a
//     temporary that lowering adds.
//   - A [Datum] is constant data in the $PDATA psect, named $Kn. Equal data
//     are stored once.
//   - A Static is a STATIC, EXTERNAL, GLOBALDEF, or GLOBALREF variable.
//
// The prefix of a name tells what a temporary is: $T for a longword or
// string value, $E for a value that a loop keeps, $D for a descriptor, $P
// for a packed decimal value, and $F for a floating value. Most temporaries
// serve one statement, and a later statement reuses the space.
//
// A [Mem] names a place in storage, which an instruction can use as an
// operand. It is a slot, datum, or static with an offset. It can also have:
//
//   - Index and Scale, for an array element whose subscript is computed. For
//     A(2:4, 0:9) of two-byte elements, A(I, 3) has the index I*10 and the
//     scale 2, and the constant subscript 3 is part of the offset.
//   - Bit, for a bit string that starts inside a byte.
//   - Deferred, when the slot holds the address of the value and not the
//     value. Parameters and BASED variables use this form.
//   - Frame, for a slot of an outer block, which is reached by static links.
//
// # Values and conditions
//
// A binary integer expression is a tree of [Value] nodes, and not a list of
// single operations. VAX instructions accept operands directly from memory,
// so a tree shows the code generator which operands it can name in place.
// I = J*K + L needs MULL3 and ADDL3, with one register between them.
//
// Each Value has a width: byte, word, or longword. All FIXED BINARY
// arithmetic is done in longwords. A narrower variable is converted when it
// is loaded and converted back when it is stored. The store traps if the
// value does not fit, which raises FIXEDOVERFLOW.
//
// A scaled FIXED BINARY(p,q) value is stored as an integer, a, that stands
// for a divided by 2 to the power q. The tree computes with a. Lowering
// inserts the shifts and divisions that align two scales (lowerbinary.go). A
// product or quotient that can exceed a longword goes through a quadword,
// with a [Wide] node.
//
// Conditions are trees of [Cmp], [TextCmp], [DecimalCmp], and [FloatCmp]
// comparisons, joined by [And], [Or], and [Not]. A comparison can have
// statements of its own in its Before field. They run only if the comparison
// is reached.
//
// # Values that are not trees
//
// Three kinds of data use three-address code instead, in which each
// statement does one operation and names a place for the result:
//
//   - Packed decimal, for FIXED DECIMAL (lowerdecimal.go). A packed decimal
//     number stores one digit in each half byte, and the VAX instructions
//     for it work only in memory. The instructions know nothing of a decimal
//     point, so lowering first shifts the operands to a common scale. The
//     statements are [Decimal] and [Shift].
//   - Floating point (lowerfloat.go), in the F, D, G, and H formats of the
//     VAX. The statements are [Float] and [FloatMove].
//   - Strings. [Move] copies a character string and pads it with blanks. A
//     bit string of up to 32 bits is a longword value, read with [Field] and
//     stored with [Insert]. A longer one is processed by PLIGRTL
//     (lowerbits.go).
//
// A COMPLEX value is a pair of real values, and each operation on it becomes
// operations on the parts (lowercomplex.go). The conversions between
// arithmetic types are in lowerconvert.go, whose opening comment has a table
// of them.
//
// # Library calls
//
// A [Call] runs a routine of PLIGRTL or a procedure of the program. A
// [MathCall] or a [Power] runs a routine of MTHRTL. Strings and numbers are
// often passed by descriptor. A descriptor is a small VMS structure with the
// data type, the length, and the address of a value, and arrays have a
// larger form with the bounds.
//
// Stream output illustrates the pattern. PUT LIST(X, Y) becomes a call of
// PLIG$IO_BEGIN, a call of PLIG$IO_PUT for each item, and a call of
// PLIG$IO_END. A block of storage in the frame carries the state between the
// calls. GET uses PLIG$IO_GET in the same way (lowerstream.go). READ, WRITE,
// REWRITE, and DELETE each become one call (lowerrecord.go).
//
// A string whose length is known only at run time is built on the stack.
// [SaveSP] and [RestoreSP] surround the statement, so that the stack is
// returned to its old size afterward.
//
// # Files
//
// ir.go defines the types, and statics.go defines the static storage.
// check.go, clone.go, and dump.go check, copy, and print a routine. The rest
// of the package is lowering:
//
//   - Statements: lower.go, lowerstmt.go, lowercontrol.go, and lowercall.go.
//   - Arithmetic: lowerexpr.go, lowerbinary.go, lowerdecimal.go,
//     lowerfloat.go, lowercomplex.go, lowerconvert.go, lowerpower.go, and
//     lowerbuiltin.go.
//   - Strings: lowerstring.go, lowerstringfns.go, lowerbits.go, and
//     lowerpicture.go.
//   - Arrays: lowerarray.go, lowerwhole.go, and lowerarrayexpr.go. The files
//     lowerdynamic.go, lowerstar.go, lowerstrarray.go, and lowerctlarray.go
//     handle arrays whose bounds or element lengths are computed.
//   - Structures and initial values: lowerstruct.go, lowersized.go, and
//     lowerinitial.go.
//   - Conditions and input/output: lowercondition.go, lowerstream.go,
//     lowerdata.go, and lowerrecord.go.
//   - Subscript checks for /CHECK: lowercheck.go.
//
// # Maintenance
//
// Keep these rules when you change the package:
//
//   - [Check] states what a correct routine is. The compiler runs it on every
//     routine after lowering and after each optimizer pass, and a failure is
//     the fatal message COMPILERBUG. If you add a field or a node, teach
//     Check its rules.
//   - A new statement, value, or condition node needs cases in check.go,
//     clone.go, and dump.go, in internal/pli/codegen, and in the
//     effects.go and rewrite.go files of internal/pli/opt.
//   - [Options].Optimize selects forms that only /OPTIMIZE can use. The code
//     for /NOOPTIMIZE must not change as a result of work on the optimizer.
//   - Lowering can use one value node in two statements. Code that changes
//     a value in place must first copy it, with [CloneValue] or [CloneCond].
//     The optimizer separates the shared nodes before its first pass.
//
// # Testing
//
// TestGolden lowers the programs in testdata and compares each result from
// [Dump] with a .ir file. Run it with -update to rewrite the files, and read
// the differences before you accept them. TestCheckRefuses verifies that
// Check finds malformed routines. The programs of testdata/pli test the
// meaning of the code from end to end, through internal/console.
//
// docs/PLI-INTERNALS.md describes lowering by subject in sections 7 to 13.
// docs/planning/PHASE-120 - PLI first light.md has the original design.
package ir
