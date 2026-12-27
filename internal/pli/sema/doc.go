// Package sema performs semantic analysis, the pass of the PL/I compiler that
// gives a meaning to every name and expression. It also checks the program
// against the rules of the language.
//
// The driver, internal/pli, calls [AnalyzeWith] with the syntax tree from
// internal/pli/parse. The result is a [Program], and internal/pli/ir lowers
// it. The listing and the debugger table use it too. Sema reports nearly all
// the errors in the meaning of a program, and a Program with errors is never
// lowered. The package knows nothing of VAX instructions, but it does choose
// the storage for each variable.
//
// # The task of semantic analysis
//
// The parser knows only shapes. To the parser, I = I + 1; is an assignment to
// a name of an expression with an operator. It accepts CAT = DOG + 1; even if
// DOG is a file. Sema answers the questions that shape cannot:
//
//   - Which declaration does the name mean?
//   - What is its type, and where is it stored?
//   - Is the operation allowed on these types, and what is the type of the
//     result?
//   - Does a value need a conversion before it is used?
//
// The output is the tree again with the answers in it. Each name is a
// [Symbol], each expression has a [Type], and each constant expression is
// already computed. Every conversion that PL/I does silently is a [Convert]
// node. The passes that follow consult only this tree.
//
// # Order of the work
//
// A PL/I declaration applies to its whole block, wherever it is written. A
// statement can use a name that is declared 100 lines below it. Sema
// therefore reads all the declarations before any statement:
//
//  1. Build the tree of blocks, and read the declarations of each block.
//  2. Copy the members that LIKE asks for.
//  3. Complete the attributes of each name with the defaults of PL/I.
//  4. Check that all declarations of an EXTERNAL name agree.
//  5. Evaluate INITIAL lists, ENVIRONMENT options, and computed bounds.
//  6. Analyze the statements.
//  7. Assign frame offsets to the AUTOMATIC variables.
//
// AnalyzeWith in sema.go shows the exact sequence. Most steps need the ones
// before them, so do not reorder it casually.
//
// # Blocks and scope
//
// A scope is the region of a program in which a name has one meaning. In
// PL/I, each procedure and begin block is a scope:
//
//	OUTER: PROCEDURE;
//	    DECLARE (X, Y) FIXED BINARY(31);
//	    INNER: PROCEDURE;
//	        DECLARE X CHARACTER(4);
//	        X = 'ABCD';                  /* the X of INNER */
//	        Y = 1;                       /* the Y of OUTER */
//	    END INNER;
//	END OUTER;
//
// [Block.Find] starts in the block that uses the name and goes outward. The
// outermost [Block], the file block, holds what is declared outside every
// procedure.
//
// Some names are declared by their position (scope.go). A label is a label
// constant of its block. The name of a procedure is an entry constant of the
// block that contains it. SYSIN and SYSPRINT are files. The name of a
// built-in function means that function, unless the program declares the
// name. Any other undeclared name becomes FIXED BINARY(31) AUTOMATIC in the
// external procedure, with the warning IMPLICIT. An undeclared name that is
// called or has arguments is an error (section 13.2).
//
// # Attributes
//
// A declaration is a set of attributes, in any order: DECLARE N STATIC FIXED
// BINARY(15). Sema handles them in two steps.
//
// First, it records what the program wrote (attrs.go). The table
// attributeWords has a row for each attribute and says which field of
// [Attributes] it fills. A second word for the same field is a repetition
// (ATTRTWICE) or a conflict (ATTRCONFLICT). Symbol.Declared holds the result.
//
// Then it completes the set (complete.go). The table attrRules lists the
// combinations that the manual forbids or requires, with the section of the
// manual for each. The defaults come from Table 8-1 of the 1983 manual: FIXED
// alone is FIXED BINARY(31), and DECIMAL alone is FIXED DECIMAL(10).
// Symbol.Attributes holds the completed set. Later code reads only that set
// and never applies a default itself.
//
// # Types
//
// [Type] describes a value. The kinds are:
//
//   - FIXED BINARY(p,q) and FIXED DECIMAL(p,q). The precision p is the
//     number of digits, and the scale q is how many are after the point.
//   - FLOAT BINARY(p) and FLOAT DECIMAL(p), stored in one of the VAX formats
//     F, D, G, and H. The precision and /G_FLOAT choose the format.
//   - COMPLEX, a pair of arithmetic values. It is a govax extension from the
//     PL/I of IBM.
//   - CHARACTER(n), with or without VARYING, BIT(n), and PICTURE, a number
//     that is stored as edited characters.
//   - POINTER, OFFSET, AREA, FILE, ENTRY, and LABEL.
//   - Structures. An array has the Type of its elements, and the Array
//     field of the Symbol has the dimensions.
//
// arith.go has the rules for the type of a result, in one table. The result
// is BINARY if either operand is, and FLOAT if either operand is. The
// precision follows the tables of IBM, because the VAX manuals do not state
// it. For example, with I FIXED BINARY(15), I + 1 is FIXED BINARY(16).
// These rules are visible to a user, because PUT LIST derives the width of a
// field from the precision.
//
// # Arrays and structures
//
// An array is stored in row-major order, with the rightmost subscript
// varying fastest (section 10.1.5). Sema computes the stride of each
// dimension and the virtual origin, which is where the element with all
// subscripts 0 would be. The address of an element is the virtual origin plus
// each subscript times its stride. Bounds can also be computed when the block
// is entered, or be * for a parameter (sized.go, bounds.go, arrays.go).
//
// A structure is a tree of Symbols, one for each member (structures.go).
// Members are packed without padding. A reference can omit the outer names,
// and [Block.Resolve] in refs.go finds the member. The message AMBIGUOUS
// reports a reference that fits two members.
//
// VAX-11 PL/I accepts a whole array only in a few places, such as an
// assignment from an array of the same shape. govax also accepts the array
// expressions of IBM, such as A = B + C * 2 and SUM(A) (arrayexpr.go). Sema
// writes such an expression for one element, and lowering puts it in a loop.
// A whole array anywhere else is the error ARRAYSCALAR.
//
// # Storage
//
// Each variable has a home (storage.go), which is a place or a way to find
// one: the frame for AUTOMATIC, a program section for STATIC and EXTERNAL,
// the address in a pointer for BASED, the current generation for CONTROLLED,
// and the storage of another variable for DEFINED.
//
// The frame grows down from FP. The layout functions order the variables so
// that each longword is aligned: the table of ON-units first, then longwords
// and structures, then words, then bytes and strings. A variable of computed
// size has only its address in the frame. Lowering adds temporaries below
// all of these.
//
// # Constants
//
// Sema computes an operation on two constants during compilation (consts.go).
// A FIXED constant is an exact scaled integer, and a FLOAT constant is exact
// until it is rounded once to its format. The result must equal what the
// program would compute, so the folding uses the packages that define those
// operations: internal/vaxfloat for floating point, internal/mthrtl/mthfn
// for the mathematical functions, internal/pli/strfn for strings, and
// internal/pli/picture for pictures. An overflow in a constant expression is
// reported as an error.
//
// # Errors
//
// One mistake must produce one message. When an expression is wrong, sema
// reports it and replaces it with a broken expression of the type Invalid.
// Every rule accepts an Invalid operand silently and returns an Invalid
// result. A few legal forms are not supported and have the message NOTIMPL.
// testdata/notimpl.pli lists examples of them.
//
// # Files
//
//   - Program structure: sema.go, scope.go, tree.go, statements.go, and
//     control.go for DO, SELECT, GOTO, and labels.
//   - Declarations: decl.go, attrs.go, complete.go, arrays.go, structures.go,
//     sized.go, and initial.go.
//   - Storage: storage.go, pointers.go, areas.go, defined.go, and refer.go.
//   - Expressions: refs.go, expr.go, types.go, arith.go, consts.go,
//     convert.go, power.go, complex.go, and arrayexpr.go.
//   - Built-in functions: builtins.go, builtinarith.go, builtinmath.go,
//     stringfns.go, strings.go, bounds.go, overlay.go, storagefns.go,
//     complexfns.go, filebuiltins.go, ibmints.go, and ibmstrings.go.
//   - Procedures: entries.go, args.go, and functions.go.
//   - Conditions: conditions.go.
//   - Input and output: files.go, environment.go, stream.go, format.go,
//     datadirected.go, and record.go.
//   - Output for tests: dump.go.
//
// # Common changes
//
//   - To add an attribute, add a row to attributeWords and a field to
//     Attributes, then add its rules to attrRules.
//   - To add a built-in function, add its name to the list in builtins.go,
//     and write the code that types it in the file for its kind. Then lower
//     it in internal/pli/ir.
//   - To add a message, follow the instructions in internal/pli/diag, and add
//     a statement that causes it to a program in testdata, such as
//     errors.pli.
//   - To add an expression node, add cases to dump.go and to the lowering
//     functions in internal/pli/ir.
//
// # Testing
//
// TestGolden analyzes each program of testdata and compares the result of
// [Dump], and the messages, with a .sema file. Run it with -update to rewrite
// the files. TestPrecisionRules and TestArithResult check the result types.
// TestAttributeSets and TestEveryAttributeWord check the attributes.
// TestReplaceKeywords compares the attribute table with the keywords of the
// preprocessor.
//
// Sections 5 to 13 of docs/PLI-INTERNALS.md discuss each subject with
// examples.
package sema
