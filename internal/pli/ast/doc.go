// Package ast defines the syntax tree of the PL/I compiler. The parser
// (internal/pli/parse) builds the tree from tokens, and semantic analysis
// (internal/pli/sema) reads it. The listing (internal/pli/listing) also walks
// it, to find the nesting level of each line.
//
// # Syntax trees
//
// A syntax tree records the structure of a program. Tokens are a flat
// sequence, and the tree shows which parts belong together. For the statement
//
//	X = A + B * 2;
//
// the parser builds this tree:
//
//	Assign
//	  target:  Name X
//	  value:   Infix +
//	             Name A
//	             Infix *
//	               Name B
//	               Number 2
//
// The multiplication is below the addition, because * has the higher
// precedence. The tree needs no node for parentheses, because its shape
// already expresses the grouping. File.Parenthesized lists the expressions
// that were written in parentheses, because an argument in parentheses is
// deliberately passed as a copy.
//
// The tree states what was written, and not what it means. X(1) is an [Apply]
// whether X is an array or a function, and a declaration is a list of words
// such as FIXED and BINARY(31). Sema decides the meaning. This division keeps
// the parser small and puts each rule of the language in one place.
//
// Each node records the position of its first token (source.Pos), so that a
// message can point to the right line and column.
//
// # Nodes
//
// A [File] is a whole compilation. Procedures holds the external procedures,
// and Outside holds the statements that are not in any procedure, such as a
// DECLARE. A [Block] is a procedure or a begin block, with its label,
// options, and statements. A block inside another appears as a [BlockStmt] in
// the statements of the outer block.
//
// Each statement is a node of the interface [Stmt] and embeds [StmtBase],
// which holds the position and the label. The label can have a constant
// subscript, as in PART(2):, which is an element of a label array. The
// statements for input and output (Get, Put, Open, Close, and RecordIO) hold
// a list of [Option] values as they were written, and sema decides which
// options are valid. RecordIO stands for READ, WRITE, REWRITE, and DELETE.
//
// Expressions are nodes of the interface [Expr]:
//
//   - Name, Number, String, and BitString are the simple operands.
//   - Prefix and Infix are operations.
//   - Apply is a name with arguments or subscripts, X(1).
//   - Qualified is a member of a structure, S.F.
//   - Locate is a pointer reference, P->X.
//   - Star is an * argument, and Omitted is an argument that a call left
//     empty.
//   - Refer is the REFER option of an extent.
//   - DataDo is a list item with a DO of its own, as in
//     PUT LIST((A(I) DO I = 1 TO 5)).
//
// Two nodes mark text that has an error, already reported: [Bad] for a
// statement and [BadExpr] for an expression. The parser never creates an
// [Analyzed] node. Sema uses it to put an expression that it has already
// analyzed into a new tree.
//
// # New nodes
//
// To add a node, define it in ast.go and add a case to [Dump] in dump.go.
// Then add it to the parser, to sema, and, if it contains statements, to
// levels.go in internal/pli/listing. Those packages use type switches, and
// the Go compiler does not warn about a missing case.
//
// # Testing
//
// Dump prints a tree as indented text. The golden tests of internal/pli/parse
// compare that text, so they test both packages.
package ast
