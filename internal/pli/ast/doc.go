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
// anything found outside them. A Block is a procedure: its label, its
// options, and its statements in order. Phase 125 will add nested blocks
// without reshaping it.
//
// Statements share a StmtBase: the position of their first token, their
// label (PL/I allows at most one, 7.2.1), and any condition prefixes. The
// subset's statements have nodes of their own (Assign, Declare, If, Do, Put,
// Return, Stop, Null); every other statement PL/I has is a Pending node
// naming its keyword, which sema reports as not implemented yet. A Pending
// statement that opens a group (BEGIN, SELECT, an internal PROCEDURE, an ON
// unit ending in BEGIN) holds the statements up to its END, so its END
// can't be taken for another's.
//
// Expressions are Name, Number, String, BitString, Prefix, Infix, Apply
// (X(...)), Qualified (S.F), Locate (P->X), Star (an * argument), and Bad
// (text the lexer already reported). Parentheses leave no node: the tree's
// shape is the grouping. Dump prints a tree in a form for golden tests.
package ast
