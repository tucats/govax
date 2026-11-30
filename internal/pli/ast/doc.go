// Package ast is the PL/I compiler's syntax tree: what the parser
// (internal/pli/parse) makes of the tokens, and what semantic analysis
// (internal/pli/sema) reads (docs/planning/PHASE-120 - PLI first light.md,
// subtask 4, and Part A's A.6).
//
// # What a syntax tree is
//
// The lexer turns characters into tokens; the parser turns tokens into a
// tree that has the program's shape. The statement
//
//	PUT SKIP LIST(I, I*I);
//
// becomes a Put node holding its options in the order written, a SKIP and a
// LIST, the LIST holding two expressions, the second an Infix node of the
// operator * and two Name nodes. Every node remembers where its first token
// came from (source.Pos), so a later pass's message can point at it.
//
// The tree says only what was written, never what it means. A Name is a
// name: whether it is a variable, a built-in function, or a label is
// semantic analysis's question. X(1) is an Apply whether X turns out to be
// an array or a function. A declaration's attributes are kept as words with
// their arguments (FIXED, BINARY(31)), and sema works out the type. This
// keeps the parser small and puts each rule in one place.
//
// # The shapes
//
// A File is the external procedures of a compilation (Blocks), with
// anything found outside them. A Block is a procedure or a begin block:
// its label, its options, and its statements in order. A block inside
// another stands among its parent's statements as a BlockStmt, where it was
// written: a begin block runs there, an internal procedure is passed over.
//
// Statements share a StmtBase: the position of their first token and
// their label (PL/I allows at most one, 7.2.1), which may carry a constant
// subscript (PART(2):, a label array's element). Every statement of the
// 1983 manual's Table 7-2 has a node of its own (PHASE-121's A.2). The I/O
// statements (Get, Put, Open, Close, and RecordIO for READ, WRITE,
// REWRITE, and DELETE) all hold Options, a keyword with what follows it, as
// written; which options a statement takes is sema's to judge. A format
// list is FormatItems, a parameter or returns descriptor a Descriptor.
//
// Expressions are Name, Number, String, BitString, Prefix, Infix, Apply
// (X(...)), Qualified (S.F), Locate (P->X), Star (an * argument), Refer (an
// extent's REFER), DataDo (a repetitive data list item), and Bad
// (text the lexer already reported). Parentheses leave no node: the tree's
// shape is the grouping. Dump prints a tree in a form for golden tests.
package ast
