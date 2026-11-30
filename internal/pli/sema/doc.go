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
// A procedure is a block, and a block has a symbol table (Block's
// Symbols). A DECLARE applies to its whole block wherever it stands
// (11.2), so sema reads every DECLARE and every statement label first
// (declarations), then the statements. A name used but never declared is
// declared where it is first used, as FIXED BINARY(31) AUTOMATIC, with a
// warning (11.1.1; lookup); so is a name declared with no attributes.
//
// A declaration's attributes are completed by the rules of Table 8-1:
// FIXED alone or BINARY alone means FIXED BINARY, a missing precision is
// 31, CHARACTER alone is CHARACTER(1), and AUTOMATIC is the default. A
// factored declaration, DECLARE (A, B) FIXED;, gives each name inside the
// parentheses the attributes outside them too (declItem). Two attributes
// that contradict each other, or one given twice, are errors; any attribute
// outside the subset is NOTIMPL, naming it.
//
// # Types and the derived precision
//
// Every expression has a Type: FIXED BINARY(p), FIXED DECIMAL(p),
// CHARACTER(n), or BIT(1). VAX-11 PL/I's integer constants are FIXED
// DECIMAL (8.2.1), of as many digits as written; the variables are FIXED
// BINARY. An operation's result type is its operands' derived type
// (12.4.1): BINARY if either operand is. Its precision follows IBM's ANSI
// rules (A.3.3), since the VAX manuals don't give one: for + and -,
// 1+max(p1,p2); for *, 1+p1+p2; for /, 31; never more than 31. A decimal
// operand counts as the binary precision it converts to, 1+⌈3.32·p⌉
// (BinaryFromDecimal). So with I FIXED BINARY(15), I+1 is FIXED
// BINARY(16): the constant 1 is DECIMAL(1), BINARY(5) when converted, and
// 1+max(5,15) is 16. The precision matters to the program: PUT LIST writes
// a value in a width set by its type's precision, not its value.
//
// # Constants: folded, and converted when compiling
//
// An operation on two constants is computed now, exactly, in math/big
// (fold), with the result's precision by the same rules; a value too large
// for it is the FIXEDOVERFLOW condition, reported as an error. A decimal
// constant that meets a binary operand, an assignment to a binary target,
// or a controlled DO's start, limit, or step, is converted to FIXED
// BINARY here (toBinary), so later passes see only binary arithmetic: a
// decimal value reaches run time only as a PUT LIST item, which PUT writes
// as decimal. A comparison of constants becomes a BIT(1) constant, and &
// or | with a constant operand is settled or left to the other operand.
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
// places them (layout): longwords first, then words, then bytes and
// character strings, so each binary variable is aligned to its size with
// no padding. Block.FrameSize is their total, a whole number of longwords;
// the IR's temporaries go beneath it.
//
// Dump writes a Program as text for golden tests (testdata/*.sema).
package sema
