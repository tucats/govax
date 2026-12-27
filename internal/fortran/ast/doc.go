// Package ast defines the syntax tree of the FORTRAN compiler: the Go types
// that package parse builds from the tokens of each statement, and that
// package sema reads.
//
// The package contains only data types, the functions that classify them, and
// a printer. It has no knowledge of what a program means.
//
// # Background: syntax trees
//
// The lexer hands the parser a flat list of tokens for each statement:
//
//	DO 10 I = 1, N-1      DO: 10 I = 1 , N - 1
//
// The parser recognizes the grammar of the statement and builds a tree that
// identifies each piece. For this statement the root is a [DoStmt], and its
// fields are the pieces:
//
//	DoStmt
//	    Target   label 10
//	    Var      name I
//	    Start    constant 1
//	    Limit    Binary -
//	                 name N
//	                 constant 1
//
// Later passes walk the tree and never look at the tokens. The nesting of the
// tree also settles the order of operations. In A + B*C the multiplication is
// a child of the addition, so no later pass needs to know about precedence.
//
// The tree is only syntax. It records what the program contains, not what it
// means. A [Name] has no type. A(I) is an [Apply], which can be an element of
// an array A or a call of a function A, and only the declarations can
// distinguish the two. The declarations belong to semantic analysis, so the
// parser does not try.
//
// # Files, units, and statements
//
// A [File] is a list of program units. A [Unit] is a main program, a
// function, a subroutine, a BLOCK DATA subprogram, or a Fortran 90 module. A
// unit has these parts:
//
//   - Prologue is the OPTIONS statement and the directives that precede the
//     unit.
//   - Header is the first statement, such as a SubroutineStmt. It is nil for
//     a main program without a PROGRAM statement.
//   - Body is the list of statements after the header. The END statement is
//     last.
//   - Contains is the list of internal or module procedures after a CONTAINS
//     statement. Each one is a unit. They are not in the list of the file,
//     because their names are not global.
//
// The list of statements is flat. The statements of an IF block and the body
// of a DO loop are simply the statements between the first and the last, in
// source order. Semantic analysis matches each IF with its END IF and each DO
// with its terminal statement. The rules for blocks and labels are therefore
// in one place, and the parser remains one function for each kind of
// statement.
//
// A few nodes contain other statements, because the statements inside them
// have a different meaning from the same statements outside:
//
//   - StructureStmt, UnionStmt, and MapStmt contain the fields of a DEC
//     structure.
//   - TypeDefStmt contains the components of a derived type.
//   - InterfaceBlock contains the interface bodies, which are units without
//     executable statements.
//   - IfStmt, WhereStmt, and ForallStmt contain the one statement that they
//     control, if they have the one-line form.
//
// # Common parts of the nodes
//
// Every statement node embeds [StmtBase]. It has the label (0 for none), the
// position for messages, and the source statement, which identifies the
// source lines. Every expression node embeds [ExprBase], which has the
// position. The interfaces [Stmt] and [Expr] are the types of the tree. The
// passes use Go type switches to distinguish the nodes, so a node has no
// methods for the passes.
//
// Two nodes represent statements without a tree of their own. The parser
// produces a [BadStmt] after it has reported a syntax error. The node keeps
// the label of the statement, so that a jump to it is not reported a second
// time as a jump to an undefined label. A [PendingStmt] represents a
// statement in a form that the parser recognizes but has no node for. The
// parser produces none at present, because every statement has a node, and
// semantic analysis reports the statements that are not supported.
//
// # The dump
//
// [Dump] writes a file with one line for each statement. The golden tests of
// the parser compare this form. Each line has the line number and the label,
// followed by the statement. Expressions are written with the operator first,
// so that the shape of the tree is visible:
//
//	== main program SQUARES
//	1           PROGRAM SQUARES
//	2           INTEGER I
//	3           DO 10 I = 1, 5
//	4           PRINT * I (* I I)
//	5     10    CONTINUE
//	6           END
//
// X = -A + B*C is written as X = (+ (- A) (* B C)), and A(I+1) as A((+ I 1)).
// An expression in parentheses remains in the tree, as [Paren], and is
// written (paren X). The parentheses matter to later passes. A variable in
// parentheses that is passed as an argument is a copy of the variable, and
// parentheses fix the order of operations.
//
// # Code organization
//
// ast.go has files, units, types, and expressions. stmt.go has the statement
// nodes. dump.go has the printer.
//
// # Adding a node
//
// To add a statement, follow these steps:
//
//   - Add the type to stmt.go. Embed StmtBase, and quote the form of the
//     statement from the language manual in the comment.
//   - Add a case to the printer in dump.go. Package parse has the golden
//     tests that display it.
//   - Mark the kind as executable or not in the table of package lex.
//     [Executable] reads the kind, and semantic analysis uses it to find
//     where the declarations of a unit end.
//   - Add the parser function in package parse and the analysis in package
//     sema.
//
// A new expression node requires a case in [DumpExpr] and in each type switch
// on Expr in package sema.
//
// # Further reading
//
// Section 6 of docs/FORTRAN-INTERNALS.md follows a program from tokens to a
// tree. docs/planning/PHASE-75 - FORTRAN first light.md has the design.
package ast
