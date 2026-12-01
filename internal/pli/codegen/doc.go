// Package codegen is the PL/I compiler's last pass: it turns the IR's
// routines into the MACRO-32 file that MACRO assembles and LINK makes an
// image of (docs/planning/PHASE-120 - PLI first light.md, subtask 7, and
// Part A's A.6). By the time a program gets here, lowering has made every
// rule of PL/I explicit; what is left is choosing VAX instructions and
// laying them out so a person can read the file.
//
// # The file's shape
//
// After the driver's header (.TITLE, .IDENT, and comments saying what made
// the file), Generate writes:
//
//   - $DSCDEF, the system macro that defines DSC$K_DTYPE_L and the other
//     descriptor codes, if any routine has a descriptor;
//   - for each routine, its storage map: a comment table of the frame's
//     slots, then each slot's symbol defined as its displacement from FP
//     (SQUARES.I = -4), so the code says MOVL #1,SQUARES.I(FP) and someone
//     debugging can EXAMINE SQUARES.I;
//   - its constant data in the $PDATA psect, longword items first so they
//     are aligned: PUT's control blocks, descriptors (a prototype's address
//     0, filled in at each use), floating constants as hexadecimal
//     longwords with the value in a comment (float.go's writeFloat),
//     .PACKED decimal constants with as many digits as their precision,
//     .ASCII strings (macgen.ASCII);
//   - its code in $CODE: the source lines up to the PROCEDURE statement,
//     .ENTRY with the entry mask, the frame made by SUBL2, then each basic
//     block, each PL/I statement's source lines as comments before its
//     code (sourceLines: a statement over several lines shown whole, a line
//     never twice);
//   - the lines after the last END, and .END naming the main procedure,
//     where RUN starts the image.
//
// # Names
//
// Every symbol a routine owns is its name, a period, and the thing's name
// (macgen.Names): SQUARES.I, SQUARES.$K1 for a datum, SQUARES.$3 for a
// label. A PL/I name may itself start with a dollar sign, so a variable's
// that does gets another ($T1 is SQUARES.$$T1), and no name of the
// compiler's starts with two.
//
// # Values and registers
//
// A value is a tree (ir.Value). The VAX takes an operand straight from
// memory, so a constant or a variable needs no register: I = J*K + 5 is
// MULL3 SQUARES.J(FP),SQUARES.K(FP),R0 then ADDL3 R0,#5,SQUARES.I(FP).
// Registers hold only what an operation computes, and the code generator
// takes R0 to R5 for that, lowest first.
//
// Which operand to compute first is Sethi and Ullman's rule (need): an
// operation whose operands each need registers computes the needier one
// first, since its value is then held, one register, while the other is
// computed. A tree needing more registers than there are (a balanced one
// of 128 leaves) has parts computed into spill slots, $Xn, added below the
// frame (fit). An operation's operands give their registers back before
// its result takes one, so the result usually lands in one of them:
// CVTWL SQUARES.J(FP),R0 then ADDL2 #1,R0. When the result's place is the
// operand the instruction changes, the two-operand form is used:
// I = I + 1 is ADDL2 #1,SQUARES.I(FP).
//
// Arithmetic is in longwords (Part A's A.3.6). A FIXED BINARY(15) variable
// is converted as it is read (CVTWL) and the result converted back as it is
// stored (CVTLW), which traps if it doesn't fit: FIXEDOVERFLOW, reported by
// VMS's catch-all until Phase 127 gives PL/I its conditions. The entry
// mask's IV bit makes integer overflow trap, and DV decimal overflow.
//
// A scaled FIXED BINARY value is moved to a larger scale by ASHL #k and to a
// smaller one by DIVL3 #2^k (truncating toward zero). The IR's Wide
// operations use a quadword slot in the frame, $Q, made at the first and
// shared by the whole routine, since it is live only from an EMUL to the
// EDIV after it (expr.go's wideOp): a capped product is EMUL into $Q, then
// EDIV #2^k back into a longword; a scaled quotient is EMUL #1 (the
// dividend sign-extended), ASHQ #s, then EDIV by the divisor. EDIV traps
// (IV) when the quotient doesn't fit.
//
// FLOAT is float.go's: each Float, FloatMove, and FloatCmp one floating
// instruction on memory operands, which changes no register. A procedure
// with OPTIONS(UNDERFLOW) sets the PSW's FU bit after its .ENTRY, BISPSW
// #^X40, since CALLS clears it: a floating underflow then traps.
//
// A Power is power.go's: the exponent and the base pushed by value (PUSHL,
// MOVQ x,-(SP), or MOVO x,-(SP)), CALLS with the count of longwords, then
// MOVL, MOVQ, or MOVO from R0 into the result, bits copied rather than a
// floating move. An H power's routine changes R2 and R3 too, so they join
// the entry mask.
//
// A MathCall is power.go's too: each argument's address pushed (PUSHAB),
// CALLS, and the result moved from R0 or R0:R1; an H routine is given the
// result's address as a hidden first argument instead. A When is
// routine.go's: its condition's test going past its Then statements, to
// its Else statements if it has any, by labels of the routine's own
// numbering. A Shift with Round is ASHP with the round operand #5.
//
// # Array elements
//
// An element whose subscripts aren't all constants is a place with an
// index (place): the index, counted in elements, is computed into a
// register, and the operand is indexed mode, which adds the register times
// the operand's size: MOVW #5,ARRAYS.A-2(FP)[R0] for a FIXED BINARY(15)
// element, the displacement the array's virtual origin. An element of
// another size than the operand's (a CHARACTER(3) element read by MOVC3,
// whose operand is a byte) has its index made bytes first, MULL2 #3,R0;
// its address is MOVAB, or MOVAW, MOVAL, or MOVAQ for an element of 2, 4,
// or 8 bytes, which scale the index themselves. The index's register is
// held while the instruction runs, so an indexed Load counts as needing a
// register, and a value stored into an element has one fewer to use.
//
// # Strings and calls
//
// A string moved whole and no longer than 16 bytes, such as a descriptor's
// prototype copied into the frame, goes by MOVQ, MOVL, MOVW, and MOVB,
// which change no register; a longer one is MOVC3 (in pieces of 65,535
// bytes, its length being a word, for a whole array's copy), and one of
// another length MOVC5, which fills with blanks or cuts. Comparisons are CMPC3 or
// CMPC5 with a blank fill, then an unsigned branch, since characters
// compare as unsigned bytes. The character instructions change R0 to R5
// (or R0 to R3), and the entry mask saves those from R2 up, as the calling
// standard requires of a procedure. A call of GOVAX$PLIRTL pushes its
// arguments last first, an address by PUSHAB, and is CALLS with G^, since
// the routine is in another image.
//
// # Branches
//
// A Branch's condition is turned into jumping code (jumpIf): a comparison,
// then a branch to where control goes when the condition has the sense
// wanted. & and | are tested only as far as they must be (12.3). Nothing
// is written to go on to the next block in the layout, and only a block
// something goes to has a label.
//
// A conditional branch reaches only 127 bytes either way, and MACRO doesn't
// lengthen one that doesn't reach, so every conditional branch here goes
// round a BRW, which reaches anywhere: BLEQ SQUARES.$4, BRW SQUARES.$3,
// SQUARES.$4:. That is correct at any distance. Phase 131's /OPTIMIZE will
// hand a routine's code, a macgen.Code list, to macgen's branch pass, which
// makes it one branch where one reaches; the list is checked here already
// (a label defined twice, a branch to none), and a fault is a panic the
// driver reports as COMPILERBUG, never a wrong file.
package codegen
