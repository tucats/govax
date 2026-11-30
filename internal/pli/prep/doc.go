// Package prep is the PL/I compiler's preprocessor pass: it runs on the
// lexer's tokens, before the parser, and obeys the % statements the source
// pass left in the text.
//
// So far it obeys one, %REPLACE (the 1983 manual's 20.2.3.19):
//
//	%REPLACE identifier BY constant-value;
//
// From the statement on, to the end of the compilation (across procedures
// and %INCLUDE files, which are one text by now), every identifier token
// spelled as the identifier is replaced by the constant's token: a number,
// a floating-point constant, a string, or a bit string. So
//
//	%REPLACE TABLE_SIZE BY 100;
//	DECLARE TABLE(TABLE_SIZE) FIXED;
//
// declares TABLE(100), and since 100 is a constant, it may stand wherever
// a constant must (a STATIC array's bounds, a CHARACTER length). A later
// %REPLACE of the same name replaces it from there on. The statement
// itself is taken out of the token stream; the parser never sees it.
//
// Choices the manual leaves open (PHASE-121's A.7; unconfirmed):
//
//   - The value may have a sign, %REPLACE LOW BY -5; since in PL/I a sign
//     is an operator, its two tokens are put in parentheses, (-5), so that
//     LOW ** 2 is 25 as the programmer meant, not -(5 ** 2).
//   - The identifier may not be a keyword: a statement or attribute word
//     of the 1983 manual's Tables 7-2 and 7-3, or an option word of a
//     statement (THEN, TO, BY, FILE, ...) (REPLKEYWORD), the list in
//     keywords. A name both replaced and declared needs no check of its
//     own: the declaration's name is replaced too, and the parser then
//     finds a constant where the name should be.
//   - A token put in place of a name keeps the name's position (Pos, Start,
//     End), so that a message about it quotes the line the programmer
//     wrote, and records where its %REPLACE stands (lex.Token.From).
//
// Every other % statement (%IF, %DECLARE, %INCLUDE of a library module,
// ...) is Phase 122's. The source pass has reported it as not implemented
// yet; this pass drops its tokens, through its semicolon, so that the
// parser doesn't report it again. Phase 122 grows this package into the
// whole preprocessor (PHASE-119's Decision 5).
package prep
