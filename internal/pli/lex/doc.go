// Package lex is the PL/I compiler's second pass: it splits a file's text,
// as the source pass made it, into tokens (docs/planning/PHASE-120 - PLI
// first light.md, subtask 3). The preprocessor (internal/pli/prep) calls it
// for each file it reads, and each token names the file's Text it came
// from (Token.Source), since a compilation is several.
//
// # What a lexer is for
//
// The parser wants to think about names, numbers, strings, and operators,
// not about characters. The lexer reads the text a character at a time and
// groups the characters into tokens: DECLARE, I, FIXED, BINARY, (, 15, ),
// and ;. Each token keeps its kind, the characters it was made from, what
// it means (a name in capitals, a string's value, a bit string's bits), and
// where it came from, so a later pass's message about it can quote the
// line and point at the column.
//
// PL/I is free-form (the 1983 manual's 7.4.1): blanks, tabs, and line ends
// separate tokens and are otherwise ignored, and the source pass has
// already made each comment a blank and each line end a newline (but inside
// a string, where it is dropped). So the lexer's loop is short: skip
// blanks, look at the next character, and read the token it begins.
//
// # Keywords are identifiers
//
// PL/I reserves no words. IF, THEN, DO, and END are keywords only where the
// grammar expects them, and elsewhere names like any other (PHASE-119's
// Decision 6): IF IF = THEN THEN THEN = ELSE; is a legal statement. So the
// lexer never decides whether a name is a keyword. Every name is an Ident
// token, and the parser asks Token.Is("IF") where a keyword may stand.
//
// # The tokens
//
//   - Identifiers (7.2.3.1): a letter, $, or _, then letters, digits, $,
//     and _, at most 31 characters. Their Value is in capitals, since PL/I
//     makes no difference of case in names.
//
//   - Numbers (8.2.2.1, 8.2.3.1): digits with at most one decimal point
//     (5, 3.14, .5, 7.) are fixed decimal constants, and with E and an
//     exponent (2E10, 32E-8) floating ones. Each keeps its precision, the
//     count of digits, and scale, the count after the point, which decide
//     its type. A sign is never part of a number: -5 is the prefix operator
//     minus and the constant 5. VAX-11 PL/I has no fixed binary constants,
//     but some PL/I compilers write them 101B; the lexer reads that form as
//     a BinaryNumber so that sema can refuse it by name. A number run into
//     a name (1TO, 1ELSE) is an error: there's no telling where it ends.
//
//   - Strings (8.3.1): characters between apostrophes, two apostrophes
//     together standing for one. A B straight after the closing apostrophe,
//     alone or with 1 to 4, makes a bit string (8.4.1), each character that
//     many bits: '1011'B, '117'B3 (octal), 'EF8'B4 (hexadecimal). The lexer
//     works out the bits, so every bit string's Value is 0s and 1s.
//
//   - A replication factor (8.4.5), an unsigned integer in parentheses just
//     before a string, says how many copies of it the constant is:
//     (3)'AB' is ABABAB. It is part of the string's token (Repeat), since
//     nothing else in PL/I has the shape (integer)'string'; a parenthesized
//     integer followed by anything else is three tokens.
//
//   - Operators and punctuation (Table 7-1, 7.2.2): + - * / ** > < = ^> ^<
//     ^= >= <= ^ & | || ( ) , ; . : ->, with ! another spelling of | and !!
//     of ||. A two-character operator is read before its first character
//     alone, so ** is one token and * * two.
//
// # Errors
//
// A character that begins no token, a name too long, a bad digit in a bit
// string: each is reported, and lexing goes on, so one compilation reports
// as much as it can. A malformed number becomes a Bad token, which the
// parser takes as an operand without a word more, so it isn't reported
// twice.
package lex
