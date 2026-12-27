// Package lex divides the text of a PL/I source file into tokens. It is the
// lexer of the compiler.
//
// [Lex] is the entry point. The preprocessor (internal/pli/prep) calls it for
// each file that it reads, with the text from internal/pli/source. The
// preprocessor also calls it for the text that replaces a name. The parser
// (internal/pli/parse) receives the tokens after preprocessing. The package
// knows the form of each token, but nothing about statements.
//
// # Tokens
//
// The parser needs to work with names, numbers, and operators, and not with
// single characters. The lexer groups the characters. The text
//
//	DECLARE I FIXED BINARY(15);
//
// becomes the tokens DECLARE, I, FIXED, BINARY, (, 15, ), and ;.
//
// A [Token] records its kind, its characters, its value (a name in capital
// letters, or the contents of a string), and its place in the source. Later
// passes use the place to quote the line in a message. The last token is
// always EOF, so the parser never runs past the end.
//
// Blanks, tabs, and line ends separate tokens and are otherwise ignored
// (section 7.4.1 of the 1983 manual). The source pass has already replaced
// each comment with a blank.
//
// # Keywords
//
// PL/I has no reserved words. IF, THEN, and DO are keywords only where the
// grammar expects them. This is a legal statement:
//
//	IF IF = THEN THEN THEN = ELSE;
//
// The lexer therefore does not recognize keywords. Every name is an Ident
// token, and the parser calls Token.Is("IF") where a keyword can appear. Do
// not add a keyword table here.
//
// # Kinds of tokens
//
//   - An identifier has a letter, $, or _, followed by letters, digits, $,
//     and _ (section 7.2.3.1). The limit is 31 characters. The value is in
//     capital letters, because PL/I ignores the case of names.
//   - A number has digits and an optional decimal point. With E and an
//     exponent, as in 2E10, it is a floating constant. The token records the
//     precision (the count of digits) and the scale (the count after the
//     point), because they decide the type of the constant. A sign is a
//     separate operator. A name must not follow a number directly, so 1TO is
//     an error.
//   - A string is enclosed in apostrophes, and two apostrophes together stand
//     for one (section 8.3.1).
//   - A bit string has a B after the closing apostrophe (section 8.4.1). B1
//     to B4 give the number of bits for each character: '117'B3 is octal, and
//     'EF8'B4 is hexadecimal. The value of the token is always the bits, as
//     the characters 0 and 1.
//   - An operator or punctuation mark is found in the operators table
//     (Table 7-1). The table has the longest operators first, so that ** is
//     one token. The character ! is another form of |.
//
// An unsigned integer in parentheses before a string is a replication factor
// (section 8.4.5): (3)'AB' is ABABAB. The factor becomes part of the string
// token, because no other construct in PL/I has this form.
//
// Some tokens come from the PL/I of IBM and are govax extensions:
//
//   - 27I is an imaginary constant, for COMPLEX arithmetic.
//   - '4142'X is a character string written in hexadecimal.
//   - '1F'XN is an integer written in hexadecimal.
//
// VAX-11 PL/I has no binary integer constants. The lexer reads 101B as a
// BinaryNumber so that sema can report it by name.
//
// The character % is the token Percent. It begins a preprocessor statement.
//
// # Origins
//
// The preprocessor can replace one token with others. A new token keeps the
// place of the name that it replaced, so that a message quotes the line that
// the programmer wrote. Its [Origin] records which replacement made it.
// Origins form a chain when the result of one replacement is replaced again.
// The listing prints the chain for /SHOW=TRACE.
//
// # Errors
//
// The lexer reports an error and continues, so that one compilation finds as
// many as possible. A malformed number becomes a Bad token. The parser accepts
// it silently as an operand, so the mistake is reported once.
//
// # Files and testing
//
// token.go defines the tokens, lex.go reads them, and dump.go prints them for
// tests. lex_test.go has a test for each kind of token. TestGolden compares
// the tokens of each program in testdata with a file. When you add an
// operator, add it to the operators table in order of length, and to
// TestOperators.
package lex
