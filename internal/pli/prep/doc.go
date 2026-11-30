// Package prep is the PL/I compiler's preprocessor pass (the 1983 manual's
// chapter 20; docs/planning/PHASE-122 - PLI preprocessor.md): it works on
// tokens, between the lexer and the parser, and obeys the % statements.
//
// # It drives the reading
//
// The preprocessor reads the compilation's files itself (input.go), each
// through the source pass and the lexer, and only when it reaches it: the
// files the PLI command named one after another, as one text, and a file
// an %INCLUDE statement names where it obeys the statement (include.go).
// An %INCLUDE it never reaches (one in a branch of %IF not taken, or
// after a fatal message) is never read, and its file needn't exist. As it hands out each file's tokens it records the lines they
// came from, so Output.Lines is every line read, in the order read, an
// included file's after the line its %INCLUDE ends on: the MACRO file's
// comments are written from it. Each token names the Text it came from
// (lex.Token.Source), one per file.
//
// # %REPLACE
//
// The 1983 manual's 20.2.3.19:
//
//	%REPLACE identifier BY constant-value;
//
// From the statement on, to the end of the compilation (across procedures
// and %INCLUDE files, which are one stream of tokens here), every identifier token
// spelled as the identifier is replaced by the constant's token: a number,
// a floating-point constant, a string, or a bit string. So
//
//	%REPLACE TABLE_SIZE BY 100;
//	DECLARE TABLE(TABLE_SIZE) FIXED;
//
// declares TABLE(100), and since 100 is a constant, it may stand wherever
// a constant must (a STATIC array's bounds, a CHARACTER length). A later
// %REPLACE of the same name replaces it from there on. The statement
// itself is taken out of the token stream; the parser never sees it. A
// %REPLACE name can't also be a preprocessor variable (PREPREPLACE).
//
// Choices the manual leaves open (PHASE-121's A.7; unconfirmed, there being
// no VAX-11 PL/I to ask):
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
//   - A token put in place of a name keeps the name's place (Source, Start,
//     End, Pos), so that a message about it quotes the line the programmer
//     wrote, and has an Origin (lex.Origin) saying it was %REPLACE's, which
//     name it replaced, and where the %REPLACE stands. Origins chain, for
//     the replacements to come whose values are rescanned: each names the
//     origin of the use it replaced.
//
// # Variables, expressions, and assignment
//
// %DECLARE (%DCL) declares preprocessor variables (20.2.3.5; declare.go),
// FIXED (FIXED DECIMAL(10,0), initially 0, the default), CHARACTER
// (CHARACTER(255) VARYING, initially empty), or BIT (BIT(31), initially
// zeros), factored as the program's declarations are: %DECLARE (A, B)
// CHARACTER, C BIT;. A variable declared outside procedures is known in all
// the text after its declaration. %target = expression; assigns one,
// converting the value to its type and cutting a string that won't fit
// (PREPTRUNC, a warning). A statement is told by its shape first: a name
// then = is an assignment, whatever the name.
//
// An expression is "any valid PL/I expression" (20.2.3.1), read by the
// parser's own grammar (parse.Expression) and computed by eval.go in
// FIXED DECIMAL(10,0) arithmetic, a fraction truncated (7/2 is 3), with the
// run-time conditions as messages: FIXEDOVERFLOW, ZERODIVIDE, CONVERSION.
// Conversions between the three types are Appendix A's (value.go): a FIXED
// value as CHARACTER is 13 characters, right-justified. A %REPLACE name
// stands for its constant. The built-in functions are Table 20-2's
// (builtins.go), DATE() and TIME() the compilation's (Options.Compiled).
//
// # %IF, %DO, %GOTO, and labels
//
// control.go obeys the control statements (20.2.3.2, 7, 8, 11, 12). %IF
// test %THEN action [%ELSE action] converts its test to a bit string, true
// if any bit is 1; an action is the null statement %;, one unlabeled
// preprocessor statement, or a %DO group, which may hold program text.
// Within the %IF statement THEN's % and the action's may be left out
// (%THEN DO;); the %ELSE stands among program text after the THEN action,
// and keeps its %, a bare ELSE being the program's. An %ELSE belongs to the
// nearest %IF without one; when a THEN action is a group, the %ELSE comes
// after its %END, which the group remembers (group.elses). %DO; ... %END;
// is a group, never a loop (PREPDOLOOP for loop control). %GOTO label;
// goes only forward, to a preprocessor label outside any group it would
// enter (PREPGOTO); the groups whose %END it passes close.
//
// Text control doesn't reach is passed over by a passer, which follows only
// the statements' structure (groups, an %IF's actions and %ELSE, labels):
// its program text isn't handed on, its statements aren't obeyed, its
// %INCLUDEs aren't read. Its lines are still read, and recorded.
//
// # Replacement
//
// replace.go replaces names of the program text (20.2.3.3, 20.2.3.4; never
// in strings, and never in preprocessor statements, where a variable is
// read as a variable, active or not). A %REPLACE name becomes its constant.
// An active variable's name becomes its value, lexed as program text by the
// source pass's and the lexer's own rules into tokens that take the name's
// place, never pasted to the tokens beside them: a CHARACTER value's
// characters (apostrophes in it make a string constant), a FIXED value's
// conversion to CHARACTER (blanks, a sign, digits), a BIT value a
// bit-string constant. A value with an unclosed string or comment, a %, or
// text the lexer refuses is PREPVALUE and stands for nothing.
//
// %DECLARE activates a variable with RESCAN; %ACTIVATE (activate.go) does
// so with RESCAN or NORESCAN, declaring a name that is no variable FIXED
// (PREPIMPLICIT), and %DEACTIVATE stops it. A RESCAN value's active names
// are replaced in turn, each by its own rule (a NORESCAN name's value put
// in unscanned); a NORESCAN value is put in as it is, its %REPLACE names
// too. A %REPLACE constant is never rescanned. Each token made has an
// Origin naming the variable, where it was declared, and the origin of the
// name it replaced, a chain back to the name the programmer wrote. Past 50
// replacements deep (a value holding its own name) the expansion stops
// where it is, PREPDEPTH.
//
// # Preprocessor procedures
//
// procedure.go reads a definition (20.2.2, 20.2.3.18):
//
//	%label: PROCEDURE [(parameter, ...)] [STATEMENT] RETURNS(type);
//	   statements, none needing its %
//	[%]END;
//
// storing its body's tokens, read through the END that ends no group
// inside it, and running nothing; statements a body can't hold
// (%INCLUDE, %REPLACE, the listing controls) are PREPINPROC there, and a
// definition inside one is PREPNEST. Text passed over skips a definition
// whole. A procedure is active, with RESCAN, once defined, and %ACTIVATE
// and %DEACTIVATE take its name.
//
// A call runs the body with the preprocessor's own machinery, reading the
// body's tokens instead of the files (tokenInput), in a scope of its own:
// its parameters, each its argument converted to the type the body's
// DECLARE gives it (CHARACTER if none does), and its locals, and nothing
// declared outside it (20.2.3.18). RETURN (expression); ends the call,
// its value converted to RETURNS's type; reaching the END is PREPNORETURN.
// From a preprocessor expression a procedure is a function reference, its
// arguments expressions. From program text (invoke.go) an active
// procedure's name and arguments are replaced by its value, lexed as a
// variable's is: each argument is the text between its delimiters, scanned
// for replacement first; a STATEMENT procedure takes keyword arguments,
// NAME(text), through a semicolon, which is dropped. Calls may recurse, 200
// deep, and procedures run 1,000,000 statements in a compilation; past
// either, PREPDEPTH or PREPSTEPS, and the calls in progress end.
//
// # Messages of the user's, and the listing's record
//
// diagnostics.go obeys the statements that speak to the programmer (20.2.3.6,
// 9, 10, 14 to 17, 21 to 23). %INFORM, %WARN, %ERROR, and %FATAL give the
// user's own message, %PLIG-s-USERDIAG, text, the text an expression's
// value cut to 64 characters, of the statement's severity; ERROR(), WARN(),
// and INFORM() count them, and after a %FATAL's the compilation ends:
// nothing more is read. LINE() is the line the text has been read to, and
// VARIANT() the PLI command's /VARIANT. %DICTIONARY is NOCDD: govax has no
// Common Data Dictionary.
//
// The listing is a later phase's, but only this pass knows what it needs
// (listing.go). The listing controls, %[NO]LIST_x, %PAGE, %TITLE, and
// %SBTTL, are recorded where they are obeyed (Output.Controls), and each
// line read gets Table 3-2's marks (Output.Marks): | a comment only, * text
// passed over, P a procedure's definition, I an included line. The input
// notes how each line's tokens were read, used, passed over, or defined, as
// it hands them out.
//
// A word after % that begins no preprocessor statement is PREPSTMT. %; is
// the null statement; a % before anything else is left for the parser.
package prep
