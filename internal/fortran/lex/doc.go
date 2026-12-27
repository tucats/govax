// Package lex is the second pass of the FORTRAN compiler, its lexer. It
// decides what kind of statement each statement is and splits it into tokens.
//
// A token is one word of a program, such as a name, a number, or an operator.
// Working with tokens lets the parser consider the grammar without examining
// characters. The driver, package fortran, calls [Lex] with the statements
// that package source assembled, and passes the result to package parse. This
// package knows nothing of the meaning of names.
//
// # The difficulty of FORTRAN
//
// In most languages the lexer knows nothing of grammar. It reads characters,
// and hands the parser a token whenever a word ends. That works because
// blanks separate words and because keywords are reserved. The word "while"
// is always the keyword and never a variable.
//
// FORTRAN has neither rule. Blanks mean nothing outside character constants,
// so GO TO, GOTO, and G O T O are the same. Keywords are ordinary names
// everywhere else, so a program can have variables named DO, IF, and END.
// Section 5.3.1 of the 1988 language manual has the classic example:
//
//	DO 10 I = 1,5      a DO loop that ends at label 10
//	DO 10 I = 1.5      DO10I = 1.5, an assignment to the variable DO10I
//
// The two statements differ in one character, the comma. It comes after the
// part on which a conventional lexer would already have decided. This lexer
// therefore examines the whole statement first, in three steps: squeeze,
// classify, and tokenize.
//
// # Squeezing
//
// The first step (squeeze.go) removes every blank outside character and
// Hollerith constants, and converts letters to uppercase. "DO 10 I = 1, 5"
// becomes "DO10I=1,5". Each character retains the position that it came from,
// so a message can still point at the right column.
//
// # Classification
//
// The second step (classify, in lex.go) looks at the whole statement and
// decides its [Kind]. It uses the text at parenthesis level 0, which is the
// text outside every parenthesis and every constant. The rules are the
// following:
//
//   - If the text starts with IF( or ELSEIF(, the parenthesis that closes the
//     condition is found. If = follows it, the statement is an assignment to
//     an element of an array named IF, as in IF(X) = 3. Otherwise the text
//     that follows identifies the statement. THEN alone makes it a block IF.
//     Digits make it an arithmetic IF, as in IF (X) 10,20,30. Anything else
//     makes it a logical IF, and the statement that it controls is classified
//     in turn.
//   - If there is an = at level 0, the statement is an assignment. The
//     exception is a statement that starts with DO and has a comma at level 0
//     after the =, which is a DO loop. This test separates the two DO
//     statements above. CALLX = 1 is also an assignment, to CALLX.
//   - Any other statement starts with a keyword, and the longest keyword that
//     matches is the right one. ENDIF must be found before END, and ELSEIF
//     before ELSE.
//
// The table kinds, in kinds.go, lists every statement of VAX FORTRAN and of
// Fortran 90 and 95, with its keyword. TestKindTable checks that no keyword
// hides a longer one.
//
// Two statements need more than their text. INTEGER FUNCTION F(10) and
// INTEGER FUNCTIONF(10) are the same after squeezing, and the second declares
// an array named FUNCTIONF. A FUNCTION statement can only start a procedure,
// so the text is read as one only where a procedure can start: at the start
// of a program unit, and after CONTAINS or INTERFACE. The lexer tracks those
// places as it reads.
//
// The PARAMETER statement without parentheses (appendix A.4 of the manual) is
// the other. PARAMETER PI=3.14 becomes PARAMETERPI=3.14, which looks like an
// assignment to a variable. Before the first executable statement of a unit,
// where an assignment cannot occur, the lexer reads it as a PARAMETER
// statement (oldParameter). This rule is unconfirmed on VMS. An OPTIONS
// statement can also contain an =, as in OPTIONS /CHECK=ALL, and is never an
// assignment.
//
// # Tokenizing
//
// The third step (tokenize.go) splits the text after the keyword into tokens.
// A name continues as far as its letters and digits do. That is safe only
// because the keyword has already been removed. In DO10I=1,5 the tokenizer
// sees 10I=1,5.
//
// Numbers have an ambiguity of their own. In X.EQ.1.AND.Y the period after 1
// starts the operator .AND., but in 1.5 it is a decimal point. A period after
// digits is therefore a decimal point only if it does not start an operator.
// The kind of the statement helps here too. DO 10 E1 = 1, 5 becomes
// DO10E1=1,5, in which 10E1 looks like the real constant 100.0. The tokenizer
// knows that a DO statement starts with a label, so it accepts only the
// digits. REAL*8 D1 is solved in the same way.
//
// # An example
//
// The statement
//
//	10    IF (I .GT. 0) PRINT *, 'I = ', I
//
// becomes IF(I.GT.0)PRINT*,'I = ',I after squeezing. The blanks inside the
// character constant remain. What follows the condition is not =, THEN, or a
// label, so the statement is a logical IF. [Dump] displays the result as
//
//	10 logical IF: ( I .GT. 0 ) / PRINT: * , 'I = ' , I
//
// The tokens of the condition come first. The PRINT statement that the IF
// controls is a statement of its own.
//
// # Lexical items of Fortran 90
//
// Fortran 90 adds the following items. Most are read with or without /F90,
// because VAX FORTRAN gives them no other meaning:
//
//   - Operators of two characters, each one token: :: => (/ /) == /= <= >=,
//     and also < and > alone. The parser reads == as .EQ., /= as .NE., and so
//     on. The = inside such an operator is never the = of an assignment.
//   - Kind parameters, which follow a number or a logical constant after an
//     underscore (1.5_8, 2_K, .TRUE._1) or precede a character constant
//     (K_'TEXT'). They are in the KindParam field of the [Token].
//   - Binary, octal, and hexadecimal constants with the letter first: B'101',
//     O'17', and Z'1F'. VAX FORTRAN writes the letter last, as in '17'O and
//     '1F'X.
//   - Defined operators, which are dotted words that are not operators of
//     FORTRAN, such as .CROSS. After a name or a closing parenthesis, A.B.C
//     can also be a reference to a field of a DEC record. There the periods
//     and the name remain separate tokens, and the parser decides.
//
// Two characters need care, because VAX FORTRAN gives them another meaning. A
// quotation mark starts a character constant only under /F90. Without it, "17
// is an octal INTEGER constant (appendix A.5 of the manual). Inside
// parentheses, an apostrophe after a name separates a unit from a record
// number, as in READ (1'10). [source.ApostropheStartsConstant] tells that
// form from K_'TEXT' and Z'1F'. The source pass uses the same function, so
// the two passes agree about where constants are.
//
// # Blanks in free form
//
// Blanks are significant in free source form. They are still removed before
// classification, so END DO and ENDDO are classified alike, but their
// positions are remembered. The tokenizer then applies section 3.3.1 of the
// Fortran 90 standard (checkBlanks). A blank inside a name, a constant, or an
// operator is reported as BLANKINNAME. Two words that are written together,
// such as CALLSUB, are reported as NEEDBLANK. keywordBlanks checks the
// keyword of the statement. It permits the blank in GO TO, END DO, SELECT
// CASE, and the other compounds that the standard lists. It requires the
// blank in MODULE PROCEDURE, and reports G O T O.
//
// # Statements of Fortran 90 and 95
//
// Most of these statements start with a keyword that no VAX FORTRAN statement
// uses, so the table finds them, and no older program is classified
// differently. The others have tests of their own in f90stmt.go and
// f95stmt.go:
//
//   - A name and a colon at the start are a construct name, as in OUTER: DO I
//     = 1, N. The rest of the statement is classified alone. The name is in
//     the Construct field of the [Statement].
//   - A :: at level 0 makes the statement a declaration, regardless of what
//     else it contains. INTEGER, PARAMETER :: N = 10 is therefore not an
//     assignment.
//   - A => at level 0 with no comma before it is a pointer assignment, as in
//     P => T. The statement USE M, A => B has the comma.
//   - WHERE (mask) and FORALL (header) are recognized in the same way as IF.
//     An = after the parenthesis makes the statement an assignment to an
//     array of that name. Nothing after the parenthesis makes it the start of
//     a construct. Anything else is the assignment that the statement
//     controls.
//   - TYPE has three readings. TYPE alone or with :: starts the definition of
//     a derived type. TYPE (name) followed by a name or :: declares
//     variables. TYPE name alone is a definition under /F90, and the VAX
//     FORTRAN output statement without it. Any other form is the output
//     statement.
//   - END followed by PROGRAM, SUBROUTINE, FUNCTION, MODULE, or BLOCK DATA is
//     a named END. The parser compares the name with the unit.
//   - MODULE PROCEDURE is a statement only inside an interface block, so the
//     lexer counts the blocks that are open. Elsewhere MODULE starts a
//     module.
//   - RECURSIVE, PURE, and ELEMENTAL are prefixes of a FUNCTION or SUBROUTINE
//     statement, in any order, before or after the type. An unknown word
//     before a prefix is reported, and the statement is still read as a
//     header. The parser therefore does not lose the nesting of the units
//     because of one word.
//
// # Messages
//
// The lexer reports only what it can see:
//
//   - NOQUOTE, HOLLEND: a character constant that is never closed, and a
//     Hollerith constant with too few characters.
//   - BADCHAR: a character that FORTRAN does not use.
//   - UNRECSTMT: a statement that it cannot classify.
//   - BADKIND: a kind parameter that is neither digits nor a name.
//   - NOTCONSTRUCT: a construct name on a statement that starts no construct.
//   - DUPPREFIX, UNRECPREFIX: a repeated prefix, and an unknown one.
//   - BLANKINNAME, NEEDBLANK: the errors in blanks that are described above.
//
// # Adding a statement
//
// To add a statement, follow these steps:
//
//   - Add its Kind and its entry in the table in kinds.go. If the keyword is
//     not enough to recognize it, add a test to classify, and check that no
//     VAX FORTRAN statement could match the test.
//   - If the keyword is two words, add it to the tables in f90stmt.go that
//     keywordBlanks reads.
//   - Add a parser to the table in package parse. TestEveryKindParses in that
//     package fails until the table has one.
//
// # Testing
//
// The tests compare the dump of single statements and the messages that they
// produce. The most important cases are the ambiguous ones, so add a case for
// each program that is classified incorrectly. TestNoF90Unchanged, in package
// fortran, guards the older language. It compiles the fixed-form programs in
// testdata without /F90 and compares the digest of each output with a
// recorded baseline.
//
// # Further reading
//
// Section 5 of docs/FORTRAN-INTERNALS.md is a guided tour of this pass. In
// docs/planning, PHASE-75 - FORTRAN first light.md has the original design,
// PHASE-99 - Fortran 90.md the additions of Fortran 90, and PHASE-112 -
// Fortran 95.md those of Fortran 95.
package lex
