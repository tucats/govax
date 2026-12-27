// Package prep is the preprocessor of the PL/I compiler. It reads the source
// files, obeys the % statements in them, and returns the tokens of the
// program that remains.
//
// The driver, internal/pli, calls [Process]. The [Output] holds the tokens
// for internal/pli/parse, and a record of the lines for the listing and for
// the comments of the MACRO file. The package uses internal/pli/source and
// internal/pli/lex to read each file. It knows nothing of the meaning of the
// program itself.
//
// Chapter 20 of the 1983 manual defines the preprocessor.
//
// # Purpose of a preprocessor
//
// A preprocessor runs during compilation and changes the program before the
// compiler sees it. The one of PL/I is a small programming language, with
// variables, IF statements, and procedures. Its statements begin with %:
//
//	%REPLACE TABLE_SIZE BY 100;
//	%DECLARE DEBUGGING FIXED;
//	%DEBUGGING = 1;
//
//	DECLARE TABLE(TABLE_SIZE) FIXED;
//	%IF DEBUGGING = 1 %THEN %DO;
//	    PUT LIST('TABLE IS READY');
//	%END;
//
// The parser receives DECLARE TABLE(100) FIXED; and the PUT statement. It
// never sees a % statement.
//
// The preprocessor works on tokens, and not on characters. A replacement
// cannot join two names into one, or change the inside of a string.
//
// # Reading of files
//
// The preprocessor reads each file when it reaches it (input.go). The files
// of the command, joined by +, form one text. %INCLUDE inserts another file at
// the place of the statement (include.go). An %INCLUDE in a branch that is not
// selected is never read, and the file does not need to exist.
//
// Output.Lines has every line in the order that it was read. Each token
// names the text that it came from, so a message can quote the right file.
//
// # %REPLACE
//
// %REPLACE name BY constant; replaces every later use of the name with the
// constant, to the end of the compilation (section 20.2.3.19). Because the
// result is a constant, it can appear where PL/I requires one, such as the
// bounds of a STATIC array. The manual leaves some details open. govax makes
// these choices, which no real compiler has confirmed:
//
//   - A negative value is placed in parentheses. After %REPLACE LOW BY -5;,
//     LOW ** 2 is 25, and not -25.
//   - The name must not be a keyword of PL/I (REPLKEYWORD). The table keywords
//     in prep.go lists them, and TestReplaceKeywords in internal/pli/sema
//     compares it with the attributes that sema knows.
//   - A name cannot be both a %REPLACE name and a preprocessor variable
//     (PREPREPLACE).
//
// # Variables and expressions
//
// %DECLARE declares variables of three types (declare.go): FIXED, which is a
// decimal integer of 10 digits, CHARACTER, up to 255 characters, and BIT, 31
// bits. %name = expression; assigns a value, which is converted to the type of
// the variable. A string that is too long is truncated with the warning
// PREPTRUNC.
//
// An expression has the syntax of a PL/I expression, and parse.Expression
// reads it. eval.go computes it with integer arithmetic, so 7/2 is 3. The
// conversions are in value.go, and the built-in functions of Table 20-2 are
// in builtins.go.
//
// # Control statements
//
// The function obey in control.go dispatches the statements:
//
//   - %IF test %THEN action %ELSE action. An action is one % statement or a
//     %DO group, which can hold program text. The word ELSE without a % belongs
//     to the program.
//   - %DO; ... %END; is a group, and never a loop (PREPDOLOOP).
//   - %GOTO label; goes forward only, and cannot enter a group (PREPGOTO).
//
// Text that is not selected is read by the passer type. The passer follows
// only the structure of groups and %IF statements, to find where the text
// ends. It obeys nothing and returns no tokens.
//
// # Replacement of names
//
// An active variable is replaced wherever its name appears in the program
// (replace.go). Its value is converted to characters and divided into tokens
// by the source pass and the lexer. A value that cannot be divided, such as one
// with an unclosed string, is an error (PREPVALUE).
//
// %DECLARE activates a variable. %ACTIVATE and %DEACTIVATE change that
// (activate.go). With the option RESCAN, which is the default, names in the
// replacement are replaced in turn. With NORESCAN, the value is inserted as
// it is. A name whose value contains the same name would never end, so the
// expansion stops at 50 levels (PREPDEPTH).
//
// A token from a replacement keeps the place of the original name. Its
// lex.Origin records which variable or %REPLACE made it, and the listing
// prints that chain.
//
// # Preprocessor procedures
//
// A procedure computes text (procedure.go):
//
//	%TWICE: PROCEDURE(X) RETURNS(CHARACTER);
//	    DECLARE X CHARACTER;
//	    RETURN('(2*(' || X || '))');
//	%END;
//
//	Y = TWICE(A + B);           /* becomes Y = (2*(A + B)); */
//
// The definition stores the tokens of the body and runs nothing. A call runs
// the body with the same functions that obey the % statements of a file, but
// with the stored tokens as the input. The procedure has its own scope and
// cannot use outside variables. A call from program text (invoke.go) receives
// the text of each argument. A procedure with the option STATEMENT also
// accepts keyword arguments, NAME(text), up to a semicolon.
//
// A mistake in a procedure can cause endless recursion or an endless loop.
// The constants maxCalls and maxSteps in procedure.go stop the calls at a
// depth of 200 (PREPDEPTH) and all procedures at 1,000,000 statements
// (PREPSTEPS).
//
// # Messages from the program
//
// %INFORM, %WARN, %ERROR, and %FATAL report a message that the programmer
// wrote, with the identifier USERDIAG (diagnostics.go). After %FATAL, nothing
// more is read. The built-in function VARIANT returns the value of the
// /VARIANT qualifier. %DICTIONARY reports NOCDD, because govax has no Common
// Data Dictionary.
//
// # Record for the listing
//
// Only this pass knows which lines were skipped and which came from an
// %INCLUDE file. listing.go records that for each line, as a [Mark]. It also
// records the statements that control the listing, such as %PAGE and %TITLE,
// in Output.Controls. internal/pli/listing prints them.
//
// # New statements
//
// To add a % statement, add a case to obey. If a procedure cannot contain it,
// add it to refusedInProcedure, which causes the message PREPINPROC. If it
// contains other statements, the passer must follow its structure. A word
// after % that names no statement is PREPSTMT.
//
// # Testing
//
// Each part has its own tests: include_test.go, eval_test.go, control_test.go,
// replace_test.go, procedure_test.go, and diagnostics_test.go. TestGolden
// compares the resulting tokens of the programs in testdata with files.
// TestIncludeReadWhenReached verifies that skipped files are not read.
//
// Section 6 of docs/PLI-INTERNALS.md is a longer description, and
// docs/planning/PHASE-122 - PLI preprocessor.md has the design.
package prep
