// Package parse is the PL/I compiler's third pass: it reads the lexer's
// tokens into a syntax tree (internal/pli/ast; docs/planning/PHASE-120 -
// PLI first light.md, subtask 4, and Part A's A.1 and A.6).
//
// # Recursive descent
//
// The parser is a function per construct, each calling the others for the
// parts it holds: do parses a DO statement by calling expression for its
// start, limit, and step, and group for the statements up to its END;
// expression calls binary, binary calls unary, unary calls primary, and
// primary, for a parenthesized expression, calls expression again. The
// program's nesting becomes the calls' nesting. Each function looks at the
// next token (peek), sometimes a few further (ahead), to decide what comes
// next, and takes tokens as it uses them (next, accept, expect).
//
// # Telling statements apart: keywords are names
//
// PL/I reserves no words (PHASE-119's Decision 6), so the parser can't
// decide what a statement is by its first word alone: IF = 1; assigns to a
// variable named IF. It decides by shape (item and unlabeled):
//
//  1. Condition prefixes, (SIZE):, and a label, LOOP:, come first: an
//     identifier followed by a colon. A statement has at most one label
//     (7.2.1), so a second is reported.
//  2. If the statement starts with a reference (a name, perhaps with
//     arguments, periods, and pointers) followed by = or a comma at
//     parenthesis level 0, it is an assignment (assignmentAhead).
//  3. Otherwise the first identifier names the statement: DECLARE, IF, DO,
//     and so on. A keyword PL/I has and the compiler doesn't compile yet is
//     an ast.Pending; any other word begins no statement.
//
// The statement IF IF = THEN THEN THEN = ELSE; ELSE ELSE = IF; shows the
// rule at work:
//
//   - IF IF = ...: the first IF is followed by IF, not by = or a comma, so
//     this is an IF statement. Its test is the expression IF = THEN: an
//     operand, the comparison =, an operand. The next token, THEN, can't
//     continue an expression (an identifier never follows an operand), so
//     the expression ends there, and THEN is the keyword.
//   - THEN = ELSE; is the THEN action: THEN followed by =, an assignment.
//   - ELSE ELSE = IF;: after the action, ELSE is the ELSE clause unless an
//     assignment starts there (ELSE = ...), which would be the next
//     statement. Here ELSE is followed by ELSE, so it is the clause, and the
//     second ELSE, followed by =, begins its action, an assignment.
//
// The same rule keeps DO WHILE = 1 TO 5; a controlled DO of a variable
// named WHILE (the = after the reference), and ends a DO specification's
// expressions at TO, BY, WHILE, and UNTIL.
//
// # Expressions: precedence climbing
//
// Table 12-2 gives the operators seven priorities. binary(level) parses
// operands of the next tighter level joined by its own operators, left to
// right, so A - B - C is (A - B) - C and A + B * C is A + (B * C); level 1,
// ** and the prefix operators, groups from right to left (unary), so
// -A**2 is -(A**2). = in an expression is a comparison: an assignment's =
// was found before its expression was parsed.
//
// # Groups and their ENDs
//
// A DO statement, a procedure, and the statements the parser keeps as
// pending groups (BEGIN, SELECT, an internal procedure) own the statements
// up to their END (group). VAX-11 PL/I has no multiple closure (14.3): an
// END's name, if it has one, must be the label of the group it ends, so a
// mismatch is reported rather than closing several groups. A group still
// open at the end of the program is reported at its start.
//
// # Errors
//
// A statement that doesn't parse is reported once, where the parser found
// the problem, and becomes an ast.Bad; the parser skips to its semicolon
// and goes on (recovering). If the bad statement began a group (DO, say),
// its group is still parsed, so that its END isn't taken for another's.
// A statement holding a token the lexer couldn't read gets no message of
// the parser's: the lexer has said what is wrong.
package parse
