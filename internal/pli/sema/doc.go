// Package sema is the PL/I compiler's fourth pass, semantic analysis: it
// checks the parser's syntax tree against the language's rules and gives
// every name and expression its meaning (docs/planning/PHASE-120 - PLI
// first light.md, subtask 5, and Part A's A.2 to A.5).
//
// The parser knows only shapes: I = I + 1; is an assignment of an infix
// expression to a name. Sema knows what the names are. Its output, a
// Program, is the tree again with that knowledge in it: each name a
// Symbol with a type and a place in the frame, each expression typed, each
// constant expression already computed. Later passes read nothing else.
//
// # Names and declarations
//
// A compilation is a tree of blocks (scope.go): the file block, holding
// what is declared outside every procedure (11.1.4), around the external
// procedures, each around its internal procedures and begin blocks. Each
// block has a symbol table (Block's Symbols) and is a scope: a name means
// the declaration of the nearest block around its use that declares it
// (Block.Find, 11.2). A DECLARE applies to its whole block wherever it
// stands, and a statement may call a procedure written after it, so sema
// builds the whole tree and reads every block's declarations first
// (buildBlock, declarations), then analyzes the statements. Internal
// procedures and begin blocks are NOTIMPL (Phase 125's code), but their
// statements are analyzed, so their names resolve and their mistakes are
// reported.
//
// Some names are declared by where they stand (A.4; the 1983 manual's
// contextual declarations only): a statement's label is a label constant
// of its block, and PART(1): makes PART a label array; a procedure's name
// and its ENTRY statements' labels are entry constants of the block around
// it, EXTERNAL for an external procedure; SYSIN and SYSPRINT, used where a
// file is wanted, are file constants of the file block; a built-in's name
// (builtins.go) used undeclared before arguments is that built-in. Every
// EXTERNAL name is entered in a table for the compilation, and each later
// declaration of it must be the same kind of thing. Any other name used but
// never declared is declared in its external procedure's block, FIXED
// BINARY(31) AUTOMATIC, with a warning (11.1.1; lookup); so is a name
// declared with no attributes. A name never declared that is called, or
// given arguments, is an error: an entry must be declared (13.2).
//
// Each declared name gets an attribute set (attrs.go's Attributes): a
// struct with a field for each group of Table 7-3's attributes (the data
// type, the storage class, the scope, a file's description, ...), filled
// in from the words written, in any order and any spelling (CHAR is
// CHARACTER), by one table, attributeWords, a row per attribute. A word
// for a field already filled is a repetition (FIXED FIXED, ATTRTWICE) or a
// conflict (FIXED FLOAT, ATTRCONFLICT), reported at the second word; a
// word Table 7-3 lacks is NOTATTR, and one followed by what it doesn't take
// ATTRFORM. A factored declaration, DECLARE (A, B FIXED) BINARY;, is
// expanded into one declaration per name (expand), each name's own words
// first and the list's after (11.1.3). ENTRY's and RETURNS' descriptors
// are sets of their own. The set records what was written and nothing
// more (Symbol.Declared).
//
// Once a block's parameters are known, each set is completed
// (complete.go): first the conflicts between fields, one table,
// attrRules, a row per rule the manual states, each citing its section
// (EXTERNAL with AUTOMATIC, ATTRCONFLICT; VARYING without CHARACTER,
// ATTRNEEDS; STATIC on a parameter or a descriptor, ATTRNOTHERE); then the
// defaults, in one function whose comment is Table 8-1 (FIXED is FIXED
// BINARY(31,0), DECIMAL is FIXED DECIMAL(10,0), a string's length 1, a
// name with no data type FIXED BINARY(31) with DEFAULTED, the storage class
// and scope by 9.1 to 9.4 and 11.1.4), with the precisions' and lengths'
// ranges checked. Every later pass reads its answer from the completed set
// (Symbol.Attributes) and never applies a default itself. A set with a
// conflict isn't completed. Last, every declaration of an EXTERNAL name in
// the compilation must agree with the first in data type, dimensions, and
// extents, and in INITIAL (agreeExternals, 9.4).
//
// The subset's variables take their Type from the completed set: any
// arithmetic type, or CHARACTER(n) of a constant length (CHAR(2*5) is
// CHARACTER(10)). Any attribute written outside the subset is NOTIMPL,
// naming it, as is a length the program computes.
//
// # Arrays
//
// A declaration's bounds are completed with its set (arrays.go,
// completeBounds, 10.1.1): at most 8 dimensions, each lower bound 1 if not
// written and no greater than its upper, a constant expression folded, *
// only for a parameter or a descriptor and then in every dimension, and a
// bound the program computes only where the storage class allows one (not
// STATIC; for AUTOMATIC, not using the block's own variables), which is
// Phase 125's code. A variable with constant bounds gets its Array: the
// strides, row-major (10.1.5: the rightmost subscript fastest), and the
// virtual origin, the offset element (0, ..., 0) would have, so that an
// element is at the origin plus each subscript times its stride. Its Type
// is its elements'.
//
// A(I, J) is an Elem, its subscripts FIXED values made binary, a constant
// one checked against its bounds (SUBRANGE). A whole array, a Ref, stands
// only as an assignment's target or value and as a PUT LIST item
// (aggregate): elsewhere it is ARRAYSCALAR, since "the arithmetic
// operators ... cannot have arrays as operands" (10.1.4). An array is
// given a scalar's value in every element, or a whole array of its type
// and bounds (ARRAYASSIGN otherwise).
//
// # Structures
//
// A DECLARE statement's level numbers make each structure a tree of
// symbols (structures.go): the major structure a name of its block, each
// member a Symbol with a Member (its major structure, its parent, its own
// members, its place in bits), kept apart in Block.members, since member
// names repeat. LIKE copies a structure's members once every block's
// declarations are read; then each structure's names are completed, a
// member's set with its major structure's storage class, and laid out,
// packed: each member at the next byte, an unaligned bit string at the
// next bit, a union's members at its start. A member inherits the
// dimensions of the structures around it, so its Array has theirs first,
// with their elements' strides, then its own.
//
// A reference of several names, S.A(I).B, is found by Block.Resolve
// (refs.go): the nearest block that declares a name the names may mean,
// a complete qualification winning over a partial one, AMBIGUOUS if two
// are left. Its subscripts, wherever written, are taken in order, as many
// as the member's dimensions. A structure's type is Structure, and like a
// whole array it stands only as an assignment's target or value (to or
// from one identical to it, or given a scalar in every base member) or a
// PUT LIST item; a member of an array of structures, as a whole, is an
// unconnected array (10.2.4.2), which can only be written.
//
// # INITIAL
//
// A variable's INITIAL list is read once every declaration has been
// (initial.go): each item an InitItem, its iteration factors multiplied out
// (a constant's into Count, any other kept in Factors, computed at entry)
// and its value converted to the variable's type, or * for elements left
// as they are; the elements, a scalar's one, are given values in row-major
// order (10.1.3), a structure's base members each by its own list (10.2.1).
// A STATIC variable's items must be constants (INITSTATIC); no item may use
// a variable or function of the variable's own block but a parameter
// (INITLOCAL, 11.1.5; initialUse, through every name's lookup); a list of
// constant counts may not give more values than there are elements
// (TOOMANYINIT, INITCOUNT).
//
// # Types and the derived precision
//
// Every expression has a Type: FIXED BINARY(p,q), FIXED DECIMAL(p,q),
// FLOAT BINARY(p) or FLOAT DECIMAL(p) in one of the VAX's F, D, G, and H
// formats (FloatFormat, Table 8-3, with /G_FLOAT: Options), CHARACTER(n)
// [VARYING], or BIT(n) (a comparison's value BIT(1)). A variable's comes
// from its completed set (arithmeticType).
// VAX-11 PL/I's integer constants are FIXED DECIMAL (8.2.1), of as many
// digits as written. An operation's result type is the result-type table's
// (arith.go), the one place PL/I's rules for it live: the derived base and
// scale of 12.4.1, BINARY if either operand is, FLOAT if either is, and a
// precision by IBM's tables, since the VAX manuals don't give one. So with
// I FIXED BINARY(15), I+1 is FIXED BINARY(16): the constant 1 is
// DECIMAL(1), BINARY(5) when converted, and 1+max(5,15) is 16. A scaled
// decimal may not meet FIXED BINARY (MIXEDSCALE, 8.2.2.3). The precision
// matters to the program: PUT LIST writes a value in a width set by its
// type's precision, not its value.
//
// FIXED BINARY and FIXED DECIMAL of every scale, and FLOAT in every
// format, are computed, and converted to one another when the program runs
// (A.5): sema writes a Convert wherever a value the program computes meets
// a type of another kind, an operand of a mixed operation (toBinary for an
// unscaled decimal meeting binary, toFloat for any FIXED value meeting
// FLOAT), an assignment's value (convertTo), or a value where an integer
// is needed (integer, with NOTINT); a value of the same kind and another
// scale or format is lined up by the IR itself. Every operand of a FLOAT
// operation is made FLOAT: a constant rounded once to the operation's
// format.
//
// Exponentiation is power.go's, by IBM's special cases (PHASE-123's A.6):
// a FIXED value to a small unsigned integer constant is FIXED, written as
// its products by squaring, which the multiplication rule types exactly
// (D**3, D FIXED DECIMAL(5,2), is DEC(17,6)); anything else is a Power of
// FLOAT type, the base's own when it is FLOAT and the exponent an integer,
// else the operands' derived FLOAT type, its exponent kept an integer
// (FIXED BINARY) when it is one, for the IR's OTS$POWxJ, or made FLOAT, for
// OTS$POWxx.
//
// The arithmetic and conversion built-in functions are builtinarith.go's
// (PHASE-123's A.9), reached from a reference of a built-in's name with or
// without arguments (apply, name), each typed by its own rule in a table by
// name. Each is written as simply as the IR computes it: BINARY, DECIMAL,
// FIXED, FLOAT, TRUNC of a FIXED value, and ROUND to as many digits as its
// argument has are a Convert; ADD and MULTIPLY the operation in its derived
// type converted to the precision given; DIVIDE an Arith done at that
// precision; ABS, SIGN, MAX, MIN, MOD, FLOOR, CEIL, a FLOAT TRUNC, and a
// rounding ROUND a BuiltinCall, its arguments made the kind it is computed
// in. Constant arguments are folded. A precision argument must be an
// integer constant (CONPREC), in a declaration's ranges; a wrong count of
// arguments is BUILTINARGS, and ROUND of anything but scaled FIXED DECIMAL
// BUILTINTYPE.
//
// The mathematical built-ins, ACOS to TANH, are builtinmath.go's (A.10):
// the argument made FLOAT of its own base and converted precision, the
// result that type (ATAN and ATAND of two arguments their derived FLOAT
// type), a BuiltinCall the IR makes a call of MTHRTL. Constant arguments
// are folded with MTHRTL's own arithmetic (internal/mthrtl/mthfn), unless
// the routine would signal a condition.
//
// A controlled DO's variable may be of any arithmetic type (14.1.4). A
// FIXED BINARY(p) variable whose start, limit, and step are integers keeps
// the IR's longword loop; any other gets a test and a next value written
// in PL/I's own types (controlled, generalDo): the limit and step kept in
// their types and read through Held values, compared and added in the
// derived type, the sum converted back to the variable's.
//
// # Constants: folded, and converted when compiling
//
// Constants are consts.go's: a FIXED one a scaled integer, a FLOAT one an
// exact value until it is used, then rounded once to the format its
// context needs (8.2.3.3). An operation on two constants is computed now
// (fold): FIXED exactly, in math/big, truncated to the result's scale;
// FLOAT in the result's format by vaxfloat, as the CPU computes it. A
// value too large for its type is the FIXEDOVERFLOW or OVERFLOW condition,
// reported as an error, a division by zero likewise, and an underflow a
// warning and zero. A constant given to a FIXED BINARY target, or where an
// integer is needed (integer, with NOTINT), is converted now, its fraction
// truncated (A.1.1). An integer constant that meets a binary operand, or a
// controlled DO's start, limit, or step, is converted to FIXED BINARY here
// (toBinary), so later passes see binary arithmetic or decimal arithmetic,
// never the two mixed. A
// comparison of constants becomes a BIT(1) constant, and & or | of two
// BIT(1) values with a constant operand is settled or left to the other
// operand; any operation on string constants is folded (strfn).
//
// # Broken expressions, and one message per mistake
//
// Something wrong or not implemented is reported once, where it stands,
// and the expression becomes a broken one, whose type is Invalid. Every
// rule above passes an Invalid operand through without a word, so a
// mistake deep inside an expression gives one message, not one for each
// operation around it. A variable whose declaration was wrong is broken
// the same way. A statement holding such an expression is left out of the
// Program, which no later pass reads when an error was reported.
//
// # The frame
//
// AUTOMATIC variables live in the procedure's stack frame, below FP. Sema
// places them (layout): longwords and structures first, then words, then
// bytes and character strings, an array by its elements' kind, so each
// binary variable is aligned to its size, and each structure to a
// longword. Block.FrameSize is their total, a whole number of longwords;
// the IR's temporaries go beneath it.
//
// Dump writes a Program as text for golden tests (testdata/*.sema).
package sema
