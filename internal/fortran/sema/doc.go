// Package sema is the fourth pass of the FORTRAN compiler, semantic analysis.
// It reads the syntax tree of package ast, determines what the program means,
// and reports what is wrong with it.
//
// The driver, package fortran, calls [Analyze] with the ast.File from the
// parser. The result is a [Program]. It has a [Unit] for each program unit,
// with a table of the names in the unit and a tree of statements in which
// every expression has a type. Package ir reads that result. This package
// knows nothing of instructions or registers, but it does assign storage,
// because the FORTRAN language defines how variables share it.
//
// # Questions that this pass answers
//
// The parser recorded the form of each statement, not its meaning. In
//
//	    SUBROUTINE SUMUP(T, N, S)
//	    INTEGER N, T(10)
//	    S = 0
//	    DO 100 K = 1, N
//	100 S = S + T(K)
//	    END
//
// the syntax tree does not contain the following facts:
//
//   - S is REAL. No declaration states it. The first letter of the name
//     determines it (section 2.2.2.2 of the 1988 language manual).
//   - T(K) is an element of an array and not a call of a function T. Only the
//     INTEGER statement shows this.
//   - S + T(K) adds a REAL and an INTEGER, so T(K) must be converted first.
//   - The 0 must become 0.0 before it is stored in S.
//   - The statement with the label 100 is the last statement of the DO loop.
//
// This pass also checks rules that a grammar cannot express. A label must be
// defined only once, the terminal statement of a loop must follow the loop, a
// jump must not enter an IF block, and declarations must precede executable
// statements.
//
// # Order of the work
//
// Analyze first collects the names of all the units in the file, so that a
// unit can be checked as it calls one that is defined later. It then analyzes
// one unit at a time, with an analyzer for each. An analyzer walks the
// statements of its unit twice:
//
//  1. The first walk reads the declarations. Every statement can then use
//     every declaration.
//  2. The second walk reads the executable statements and their expressions.
//
// The internal procedures of a unit are analyzed with it, each with an
// analyzer of its own that can see the names of the host. After all the
// units, Analyze checks one unit against another. It compares the arguments
// of calls with the dummy arguments of routines in the same file, and the
// layouts of common blocks.
//
// # Names: symbols, scopes, and classes
//
// The table of names is called a symbol table. Each name that a unit uses has
// a [Symbol], which records its type, its dimensions, its place in storage,
// and its position among the dummy arguments.
//
// A scope is the region of a program in which a name has one meaning.
// scope.go implements a scope as a table of names with an optional host, in
// which a name is looked up if the scope itself does not have it. A program
// unit has no host. The host of an internal procedure is the unit that
// contains it, and the host of a module procedure is the module. The
// definition of a statement function is a small scope whose host is its unit.
//
// The type of a name comes from its declaration. If there is none, it comes
// from the first letter: INTEGER for I to N and REAL for the others, unless
// an IMPLICIT statement changes this (implicit.go). IMPLICIT NONE makes an
// undeclared name an error.
//
// The [Class] of a name states what the name is. FORTRAN has no declaration
// for most classes, so the use of the name decides. REAL F declares only a
// type. F becomes a variable if the unit uses F alone, and an external
// function if it uses F(X) and F has no dimensions. A name that is used both
// ways is an error (BADUSE).
//
// The first walk also checks the order of statements, which figure 1-1 of the
// manual defines (order.go). A declaration after an executable statement is
// reported as LATEDECL, and other errors of order as ORDER. The same walk
// identifies the definitions of statement functions. F(X) = ... is such a
// definition if it precedes the first executable statement and F is not an
// array.
//
// # Types and kinds
//
// A [Type] is a base type and a size, such as INTEGER*2 or COMPLEX*16. Table
// 2-1 of the manual lists them. A Fortran 90 kind number is a size in bytes,
// so REAL(KIND=8) is the same Type as REAL*8 (kinds.go). The kind of a
// complex type is the size of one part, so COMPLEX(8) is COMPLEX*16.
// INTEGER(1) is the only additional type. The table of intrinsic functions
// has no entries for it, so a generic function of bytes is computed in
// INTEGER*2 and converted back.
//
// The attributes of a Fortran 90 declaration, as in REAL, DIMENSION(10), SAVE
// :: X = 0, have the same effect as the older statements. The table in
// attrtable.go states which attributes can be combined.
//
// # Typed expressions
//
// The second walk converts each expression to a typed tree ([Expr]). An
// operation on two different types is done in the type of higher rank, and
// the other operand is converted first (section 2.3.1.2 of the manual).
// LOGICAL has the lowest rank, then INTEGER, then REAL. The conversion is a
// node of its own, so no later pass has to determine where one is needed:
//
//	Y = (I/J)*X     is   Y = (*:R (REAL (/:I I J)) X)
//
// The division is an INTEGER division, which truncates, and only its result
// is converted. An assignment converts its value to the type of its target in
// the same way.
//
// An operation on constants is computed here. This is called constant
// folding. Package internal/vaxfloat computes the REAL values and rounds
// exactly as the VAX floating-point instructions do, so a folded expression
// has the value that the program would have computed. 1.0/3 becomes the
// constant 0.33333334, whose F_floating bits are ^XAAAB3FAA. The values of
// PARAMETER names, array bounds, and CHARACTER lengths must be constant
// expressions, which constant.go evaluates in every type.
//
// An array expression has a shape, which is the number of elements in each
// dimension (shape.go). Two arrays can be combined only if their shapes
// conform. The extent of a dimension can be known only when the program runs.
// The shape then records which array or section supplies it. overlap.go
// determines whether an array assignment reads elements that it has already
// changed, as A(2:N) = A(1:N-1) would if the loop ran upward. It selects a
// safe direction for the loop, or a temporary array.
//
// # Structured statements
//
// The parser supplies a flat list of statements. This pass converts it to
// structured statements: an [If] contains the statements of each arm, and a
// [Do] contains its body. Later passes never have to match blocks.
//
// The analyzer keeps a stack of the constructs that are open at the current
// statement (stmt.go). IF THEN adds one, and END IF removes it. A DO adds a
// loop. The statement with the label of the loop removes it, together with
// any other loops that end at the same statement, because nested loops can
// share a terminal statement (section 5.3.1.2 of the manual). The stack also
// detects constructs that overlap instead of nesting, which are reported as
// DONEST.
//
// Every statement records the constructs that are open around it. When all
// the labels of a unit are known, each jump is checked against that record
// (labels.go, jumps.go). A jump must not enter an IF block from outside, or
// go from one block of a construct to another. A jump into a DO loop from
// outside produces no message, because VAX FORTRAN permits one from the
// extended range of the loop (section 5.3.1.4). The extended range is code
// that the loop jumped out to and that jumps back in.
//
// # Storage
//
// FORTRAN variables are static by default. They have fixed addresses, not
// places on the stack. When the declarations have been read, each name
// receives its place, in this order:
//
//  1. The names in COMMON statements are placed in their blocks, one after
//     another without gaps (common.go).
//  2. EQUIVALENCE statements join names into groups that share storage. A
//     group that contains a name in a common block is placed in that block
//     (equivalence.go).
//  3. Every other variable is placed in the static storage of the unit, which
//     is the program section $LOCAL. The order is that of first appearance,
//     and each variable is aligned for its type (storage.go).
//
// A dummy argument has no storage of its own. It is the storage of the
// caller, reached through the argument list. An AUTOMATIC variable is on the
// stack, in an area that each entry point of the routine reserves. The same
// is true of the local variables of a RECURSIVE routine.
//
// A STRUCTURE declaration creates no storage. It defines a [Structure], the
// layout that records of that form have (structure.go). A Fortran 90 derived
// type uses the same representation. A record as a whole is not a value in an
// expression. Only an assignment, an argument, and an I/O list can use one.
//
// A DATA statement generates no code. Each value becomes an [Initial], which
// is a place and its bytes in VAX format (data.go). The code generator writes
// these into the MACRO file.
//
// # Modules
//
// A Fortran 90 module contains declarations and procedures that other units
// use. When a module has been analyzed without errors, this pass writes its
// text: Fortran source that declares what its users can reach, with comment
// lines that start with !GOVAX$ for facts that Fortran cannot express
// (modwrite.go). A USE statement reads that text (modread.go). For a module
// in another file the text comes from a file with the type .F90$MOD, which a
// [ModuleFinder] locates.
//
// # Errors
//
// A mistake is reported once. The following conventions prevent a series of
// messages from one mistake:
//
//   - An expression with an error has the type Invalid. An operation on an
//     Invalid operand is also Invalid, with no other message.
//   - A name whose declaration had an error is marked, and its uses produce
//     no messages.
//   - A statement that the parser rejected keeps its place in the blocks and
//     its label. The END IF of an incorrect IF THEN is therefore still
//     matched, and a jump to the statement is still valid.
//
// A few forms are not supported, and each is reported as NOTIMPL where
// analysis reaches it (notimpl.go). The DICTIONARY statement is one of them.
// Its declarations cannot be read, so most messages about the names of the
// unit would be wrong. A unit that contains one receives only messages about
// its structure and the NOTIMPL messages.
//
// # Code organization
//
// The package is large, and its files are named for their subjects.
// program.go defines the results, and is the best place to start. analyze.go
// has Analyze and the walk over a unit. The other files form these groups:
//
//   - Types and declarations: types.go, kinds.go, implicit.go, decl.go,
//     attrtable.go, attributes.go, access.go.
//   - Constants: constant.go, constfuncs.go, constarray.go, parameter.go,
//     fold.go, typeless.go, data.go.
//   - Storage: storage.go, common.go, equivalence.go, align.go, structure.go,
//     record.go.
//   - Expressions: expr.go, operators.go, generic.go, intrinsics.go (the
//     table of intrinsic functions), intrinsicref.go, arguments.go.
//   - Arrays: arrays.go, shape.go, sections.go, elements.go, overlap.go,
//     transform.go, where.go, forall.go, fusion.go, allocate.go.
//   - Pointers: pointer.go, pointercomp.go, pointerresult.go, null.go.
//   - Statements: stmt.go, exec.go, labels.go, jumps.go, constructs.go,
//     selectcase.go, entry.go, altreturn.go.
//   - Input and output: io.go, fileio.go, keylist.go, derivedio.go. Package
//     format checks the text of a FORMAT.
//   - Procedures: interface.go, internal.go, module.go, use.go, pure.go,
//     elemental.go, stmtfunc.go.
//   - Reports: standard.go (/STANDARD), warnings.go (/WARNINGS), crossref.go,
//     checks.go (/CHECK), dump.go.
//
// # Maintenance rules
//
//   - A reference to an array and a substring can have the same syntax. Code
//     that examines a parenthesized list must first call substringForm
//     (sections.go), so that older programs are read as before.
//   - No later pass reports errors in a program, so every rule of the
//     language must be checked here or in an earlier pass.
//   - A construct that the compiler does not support must be reported as
//     NOTIMPL, never ignored.
//   - The storage layout is visible to other programs, through COMMON and
//     through records in files. Do not change it to improve the generated
//     code.
//
// # Adding a feature
//
// To add an intrinsic function, add its entries to the table in
// intrinsics.go, with the types of the arguments and of the result. If the
// function can appear in a constant expression, add it to constfuncs.go also.
// Then lower it in package ir.
//
// To add a statement, write a function that produces its node in program.go,
// call it from the walk in exec.go or stmt.go, and add the type to handled in
// notimpl.go. Add cases to dump.go, so that the golden tests can display it.
//
// # Testing
//
// TestGolden analyzes each program in testdata and compares its dump and
// messages with a .sema file. "go test ./internal/fortran/sema -update"
// rewrites those files. Most other tests compile a few lines and compare the
// identifiers of the messages. For the subroutine above, [Dump] writes
//
//	== SUBROUTINE SUMUP
//	  SUMUP                   program unit
//	  T         INTEGER       array(1:10)      argument 1
//	  N         INTEGER       variable         argument 2
//	  S         REAL          variable         argument 3
//	  K         INTEGER       variable         $LOCAL+0
//	  $LOCAL is 4 bytes
//	3           S = 0.0
//	4           DO 100 K = 1, N, 1
//	5     100     S = (+:R S (REAL T[K]))
//	6           END
//
// The symbols come first, with their storage. The statements are indented by
// the blocks that contain them, and expressions are written with the operator
// and its type first.
//
// # Further reading
//
// Sections 7 and 8 of docs/FORTRAN-INTERNALS.md are a guided tour of this
// pass, and section 31 describes modules. The phase documents in
// docs/planning have the reasons for the details: PHASE-78 - FORTRAN
// expressions and types.md, PHASE-79 - FORTRAN control flow and
// subprograms.md, PHASE-82 - FORTRAN DEC extensions.md, and PHASE-99 -
// Fortran 90.md to PHASE-112 - Fortran 95.md.
package sema
