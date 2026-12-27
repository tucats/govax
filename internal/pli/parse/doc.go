// Package parse is the parser of the PL/I compiler. It reads the tokens of a
// program and builds a syntax tree, which internal/pli/ast defines.
//
// The driver, internal/pli, calls [Parse] with the tokens from the
// preprocessor and passes the tree to internal/pli/sema. Parse always returns
// a tree, even for a program with errors. The preprocessor calls [Expression]
// to read the expressions in % statements, so that both parts of the language
// use the same grammar. The parser knows the form of the language only. It
// does not know which names are declared, or what they mean.
//
// # Recursive descent
//
// The parser has a function for each construct of the language, and each
// function calls others for the parts. The function for a DO statement calls
// expression for its start, limit, and step, and then group for the
// statements up to the END. The nesting of the program becomes the nesting of
// the calls. This method is called recursive descent.
//
// A function decides what to do from the next token (peek) and sometimes from
// a few more (ahead). It consumes tokens with next, accept, and expect.
//
// # Recognition of statements
//
// PL/I has no reserved words, so the first word does not always identify a
// statement: IF = 1; assigns to a variable named IF. The parser decides by
// the shape of the statement, in this order:
//
//  1. An identifier followed by a colon is a label, as in LOOP: or PART(2):. A
//     statement can have one label (section 7.2.1 of the 1983 manual).
//  2. If a reference comes first, and = or a comma follows it outside all
//     parentheses, the statement is an assignment (assignmentAhead). There is
//     one exception: in IF (A) = B THEN, the word THEN after an operand shows
//     that the statement is an IF.
//  3. Otherwise the first word names the statement, and the function unlabeled
//     selects the function that parses it.
//
// This legal statement demonstrates the rules:
//
//	IF IF = THEN THEN THEN = ELSE; ELSE ELSE = IF;
//
// The parser reads it as follows:
//
//   - The first IF is followed by a name, and not by =, so this is an IF
//     statement. Its test is the comparison IF = THEN. The second THEN cannot
//     continue the expression, so it is the keyword.
//   - THEN = ELSE; is an assignment, because = follows the first name.
//   - The next ELSE is followed by a name, so it is the keyword. ELSE = IF; is
//     an assignment.
//
// The same rules make DO WHILE = 1 TO 5; a loop with a variable named WHILE.
//
// # Expressions
//
// Table 12-2 of the manual gives the operators seven levels of priority. The
// function binary(level) parses operands of the next higher priority, joined
// by the operators of its own level:
//
//   - A + B * C is A + (B * C), because * has the higher priority.
//   - A - B - C is (A - B) - C, because equal operators group from the left.
//   - -A**2 is -(A**2), because ** and the prefix operators group from the
//     right (the function unary).
//
// In an expression, = is a comparison. The = of an assignment was already
// found before the parser started on the expression.
//
// # Groups
//
// DO, SELECT, PROCEDURE, and BEGIN each own the statements up to their END
// (the function group). If the END has a name, it must be the label of the
// group that it closes (section 14.3). VAX-11 PL/I does not let one END close
// several groups. A group that has no END is reported at its first line.
//
// # Error recovery
//
// A parser that stopped at the first error would make a programmer compile
// once for each mistake. After an error, the parser therefore skips to the
// next semicolon and continues. The mechanism is a panic of the type bailout,
// which the function recovering catches. The failed statement becomes an
// ast.Bad. If it started a group, the group is still parsed, so that its END
// is not matched with another group.
//
// Each statement reports at most one error of this kind. A statement with a
// token that the lexer already reported adds no message at all.
//
// # Forms of other compilers
//
// Some forms belong to the PL/I of IBM and not to VAX-11 PL/I. The parser
// treats them in one of two ways:
//
//   - It accepts the forms that govax supports as extensions. Examples are GET
//     and PUT DATA, compound assignment such as X += 1, SELECT(e), OTHER, and
//     ITERATE.
//   - It reads the others to their end and reports LEFTOUT, which tells the
//     programmer that the form is not part of the language. They are condition
//     prefixes, the SNAP option and SYSTEM in an ON statement, and the
//     DIMENSION and PRECISION attributes.
//
// # Files
//
//   - parse.go: access to the tokens, labels, groups, the recognition of
//     assignments, and error recovery.
//   - stmt.go: the statements.
//   - expr.go: expressions and references.
//   - decl.go: DECLARE and its attributes.
//   - io.go: the statements for input and output.
//
// # New statements
//
// To add a statement, define its node in internal/pli/ast, add a case to
// unlabeled in stmt.go, and write the function that parses it. Add an example
// to a program in testdata. Put each new error message in
// testdata/errors.pli, because TestEveryMessageKnown parses that file.
//
// # Testing
//
// TestGolden compares the tree and the messages of each program in testdata
// with a file. Run it with -update to rewrite the files. TestPrecedence tests
// the grouping of operators, and TestCleanSources verifies that correct
// programs produce no messages.
package parse
