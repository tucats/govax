// Package ir is the PL/I compiler's intermediate representation, and
// lowering, the fifth pass, which turns semantic analysis's typed tree into
// it (docs/planning/PHASE-120 - PLI first light.md, subtask 6, and Part
// A's A.6; Decision 8 of PHASE-119 gives PL/I an IR of its own rather than
// FORTRAN's).
//
// # Why another representation
//
// After sema the program still reads like PL/I: a DO statement holds its
// group, an IF its actions, PUT a list of items. The code generator wants
// every step written down: where each value is, which instructions run one
// after another, where control goes next. Lowering is where PL/I's rules
// become explicit code, so that the code generator only chooses
// instructions:
//
//   - a controlled DO becomes its start, limit, and step evaluated once,
//     a test before each pass, and the step added after it (14.1.4, by the
//     expansion Part A's A.4 gives; see controlled);
//   - an IF becomes a branch around its actions;
//   - & and | in a test become conditions the code generator evaluates
//     only as far as it must (12.3);
//   - INITIAL becomes assignments at the routine's start, run at each
//     activation (11.1.5), element by element in row-major order: a run of
//     elements known when compiling a loop over them, a run whose count the
//     program computes a loop counting the element number in a slot
//     (lowerinitial.go);
//   - PUT becomes calls of GOVAX$PLIRTL's PLIG$PUT_BEGIN, PLIG$PUT_ITEM,
//     and PLIG$PUT_END, a descriptor per item;
//   - STOP becomes a call of PLIG$STOP, and RETURN and the procedure's END
//     a return with SS$_NORMAL (5.2).
//
// # Routines, frames, and data
//
// A Routine is one block of the program. PL/I's AUTOMATIC variables live
// in the block's stack frame, so that each activation has its own (a
// recursive procedure, Phase 125, needs nothing more): a Slot is a place
// below FP, the variables where sema put them, then the temporaries
// lowering adds beneath them. A temporary serves one statement and is then
// given back for a later statement to use again; a controlled DO's held
// values stay taken until the loop ends. Constant data (strings, packed
// decimal constants, descriptors, PUT's control blocks) is a Datum, in the
// $PDATA psect, each one there once however many statements use it.
//
// The Routine has a Parent field from the start, nil for an external
// procedure, so that nested blocks (Phase 125) are another Routine with a
// static link rather than a new shape.
//
// # Basic blocks and trees
//
// A Routine's code is a list of basic blocks (Block): statements that run
// one after another, ended by a terminator saying where control goes (a
// Jump, a Branch on a condition, a Return, or NoReturn after STOP).
// Nothing jumps into a block's middle. The statements are few: Assign
// (store a binary value), Move (copy a character string, padding it with
// blanks), Insert (store a bit field), Call (a GOVAX$PLIRTL routine),
// Decimal and Shift (packed decimal arithmetic and moves, below), and Line
// (a PL/I statement's code starts here, for the code generator's source
// comments).
//
// Values are trees, not three-address code, because the VAX's
// instructions take any operand straight from memory: I = J*K + L is
// MULL3 and ADDL3 with one register between them, and a tree shows the
// code generator which operands are leaves it can name in place. Each
// value has a Width, a byte, word, or longword. Every FIXED BINARY
// operation is done in longwords, a byte or word variable converted as it
// is loaded (Convert, CVTBL, CVTWL) and a result converted back to its
// target's width as it is stored (CVTLB, CVTLW, which trap if it doesn't
// fit: A.1.1's FIXEDOVERFLOW). That is exactly right because every derived
// precision is at most 31 (A.3.6).
//
// A scaled FIXED BINARY(p,q) value is the integer a of a·2⁻ᵠ; the tree holds
// a, and its scale is sema's type's (lowerbinary.go). Where scales differ, a
// value is moved: to a larger scale by Ash (ASHL, which traps when a
// significant bit is lost), to a smaller one by a division by a power of two
// (DIVL, truncating toward zero as A.1.1 requires; a shift right would round
// a negative value down). A product whose scale the 31-digit cap made
// smaller, and a scaled quotient, go through a quadword: Wide (WideMul,
// WideDiv), EMUL and EDIV, so no bit is lost before the result's scale is
// reached. The file's comment works A+B, A*B, and A/B through.
//
// A place (Mem) is a slot or datum and an offset; an array element whose
// subscripts aren't all constants has an Index too, a longword counting
// elements from the array's virtual origin, and a Scale, the element's
// size (lowerarray.go's elemMem). A(I, 3) of A(2:4, 0:9) FIXED BINARY(15)
// is A's slot at -40 + 6 bytes, indexed by I*10 elements of 2 bytes: the
// constant subscript's share folded into the offset, the other's left to
// the code generator, which can use the VAX's indexed mode for it. A whole
// array assigned or written is a loop over its elements, in storage order
// (eachElement, a Control slot counting them), or, from another array of
// its type and bounds, one Move of its storage.
//
// A structure member's place is its major structure's slot at the
// member's offset (varMem). A member of an array of structures has its
// structure's stride, which needn't be a whole number of its own elements,
// so its index counts bytes, a Scale of 1. A whole structure, or an array
// of them, is copied as one Move; given a scalar or written by PUT LIST it
// is walked a scalar at a time (lowerstruct.go's eachScalar): a loop per
// dimension, its index a count of bytes, then each member at its offset.
//
// A bit string's place may start inside a byte (lowerbits.go): Mem.Bit is
// its first bit's distance from the byte, a member's bit or a packed
// array's element's subscripts times strides in bits. A string of 32 bits
// or fewer is a longword value, read by Field (EXTZV), stored by Insert
// (INSV), and worked on by BitAnd, BitOr, BitXor, and BitOrder; a longer
// one goes to GOVAX$PLIRTL's PLIG$BIT_ routines by class UBS descriptors.
//
// Conditions are trees too: a longword comparison (Cmp), a character one
// (TextCmp, the shorter string padded with blanks, 12.2.2), a packed
// decimal one (DecimalCmp), a floating one (FloatCmp), and And, Or, and Not
// of them.
//
// # FIXED DECIMAL
//
// Packed decimal values aren't register values: the VAX's packed
// instructions take each operand as a length in digits and an address, and
// write their results to memory. So a FIXED DECIMAL expression isn't a tree
// but three-address code (lowerdecimal.go): Decimal statements (ADDP6,
// SUBP6, MULP, DIVP) and Shift statements (ASHP, MOVP) over Packed
// operands, each result in a packed temporary ($Pn) of its derived
// precision, or in the assignment's target itself when it has the
// result's scale. The instructions see only integers, so lowering lines
// the operands' scales up first, shifting one left by the digits its
// scale lacks; the file's comment works A+B and A/B through. A
// comparison's statements belong to its DecimalCmp (Before), so that an &
// or | still tests only as far as it must.
//
// # FLOAT
//
// FLOAT values are three-address code too (lowerfloat.go), since the VAX's
// floating instructions take their operands from memory as readily as from
// registers and an H value would take four registers: Float statements
// (ADDx3, SUBx3, MULx3, DIVx3, MNEGx) and FloatMove statements (MOVx, and
// CVTxy between formats) over Floating operands, a place and a format, each
// result in a floating temporary ($Fn) or the assignment's target. An
// operation is done in its derived type's format, a shorter operand
// converted first; sema has made each constant operand the operation's
// type, and it is a datum of that format (FloatDatum). A comparison is a
// FloatCmp with its conversions as its own statements. A procedure with
// OPTIONS(UNDERFLOW) is a Routine with Underflow set.
//
// A FLOAT power, sema's Power, is a Power statement (lowerpower.go): a call
// of MTHRTL's OTS$POWxJ (an integer exponent, a longword) or OTS$POWxx (a
// FLOAT one, the base's format), the arguments by value and the result
// from R0 and up; the VAX has no instruction for it. A FIXED power is
// already multiplications.
//
// A built-in function sema left as a BuiltinCall (ABS, SIGN, MAX, MIN,
// MOD, FLOOR, CEIL, a FLOAT TRUNC, ROUND) is computed into a temporary of
// its type by a few statements, one or two of them a When: a test with the
// statements it runs inside one statement, so a built-in can be an operand
// of a condition, whose Before statements take no branch of their own
// (lowerbuiltin.go, whose comment has each one's code). FLOAT's FLOOR,
// CEIL, TRUNC, and MOD call MTHRTL's MTH$xINT and MTH$xMOD, a MathCall
// statement, the arguments by reference; ROUND is a Shift with Round set.
// The mathematical built-ins (ACOS to TANH) are each one MathCall of the
// MTH$ routine of their name and format (MTH$DSQRT, MTH$ALOG for F's LOG,
// MTH$GATAN2 for ATAN(y,x)), the result straight into the target when it
// has no index.
//
// # Conversions
//
// Sema's Convert, a value of one arithmetic kind made another, becomes
// instructions by the pair of kinds (lowerconvert.go, whose comment has
// the table and why each is exact until its one truncation or rounding):
// LongToPacked and PackedToLong (CVTLP, CVTPL) with exact packed
// multiplications and divisions by powers of 2 and 5 for the scales,
// LongToFloat and FloatToLong (CVTLx, CVTxL) with exact multiplications by
// powers of 2, and between packed decimal and floating point a Call of
// GOVAX$PLIRTL's PLIG$CVT_PF or PLIG$CVT_FP with the two descriptors. A
// longword a conversion makes is left in a temporary, so a comparison
// reading one (Cmp) has the statements that make it as its own, Before. A
// controlled DO of any other than a FIXED BINARY(p) variable keeps its
// limit and step in temporaries of their own types, the places of sema's
// Held values (generalDo).
//
// # PUT LIST's descriptors
//
// Each LIST item goes to PLIG$PUT_ITEM by a VAX calling standard
// descriptor (A.7): class S of text for a CHARACTER value, class SD for a
// FIXED one, whose digits are the precision that sets how wide the item is
// in the line (A.5.2), its data a byte, word, or longword, or packed
// decimal with its scale (DSC$B_SCALE, -q). A scaled binary one has its
// scale too, -q as a power of two (DSC$V_FL_BINSCALE in DSC$B_AFLAGS:
// Descriptor.BinaryScale), and GOVAX$PLIRTL converts it to decimal (A.5,
// A.11). A FLOAT one is class SD of its format's data type (F, D, G, H),
// its digits its decimal precision (A.3.1.2). A constant's descriptor is
// complete in $PDATA.
// A variable is in the frame, so its descriptor is built in the frame for
// each use: a prototype copied whole from $PDATA, then the address stored
// in it. A binary expression is computed into a temporary first, which is
// then described the same way, a decimal one into a packed temporary, a
// floating one into a floating temporary.
//
// # Checking
//
// Check verifies a routine: every block ended, every jump into the
// layout, every slot in the frame and none overlapping, every place one of
// the routine's with room for what is stored, every operand of its
// operation's width. The compiler checks each routine it lowers, and a
// failure is a fatal COMPILERBUG, never wrong code.
//
// Dump writes a Program as text for golden tests (testdata/*.ir).
package ir
