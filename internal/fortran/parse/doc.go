// Package parse is the third pass of the FORTRAN compiler, its parser. It
// reads the tokens of each statement and builds the syntax tree of package
// ast.
//
// The driver, package fortran, calls [Parse] with the statements from package
// lex. The result is one ast.File, which goes to package sema. The parser
// checks grammar only. It does not know the type of a name, or whether a
// label exists.
//
// # A function for each statement
//
// A parser has to decide what each statement is and then read its parts. The
// lexer has already done the first task, which is the difficult one in
// FORTRAN. The parser therefore looks up the kind of the statement in a table
// (parsers, in parse.go) and calls the function for that kind. The function
// reads the tokens in the order that the grammar specifies. For DO s [,] v =
// e1, e2 [, e3] it does the following:
//
//	s.Target = p.labelRef()   // s
//	p.accept(",")             // [,]
//	s.Var = p.name(...)       // v
//	p.expect("=")             // =
//	s.Start = p.expr()        // e1
//	p.expect(",")
//	s.Limit = p.expr()        // e2
//	if p.accept(",") {        // [, e3]
//		s.Step = p.expr()
//	}
//	p.end()                   // and nothing more
//
// This style is called recursive descent. Each part of the grammar is a
// function, which calls the functions for the parts inside it. Most
// production compilers are written in this way, because each function
// resembles the rule that it implements. An error message can also state
// exactly what was expected, because the function knows. For example,
// p.expect("=") reports "expected '=', but found ','".
//
// # Expressions and precedence
//
// The parser must build a tree in which * binds more tightly than +. The
// usual method is one function for each level of precedence. FORTRAN has nine
// levels, from .EQV. (the loosest) to ** (the tightest), so expr.go uses a
// shorter method, precedence climbing.
//
// One function, binary(minPrec), reads an operand. It then reads each
// operator that binds at least as tightly as minPrec, with a recursive call
// for the right operand that has a higher minimum. For A + B*C the call with
// the lowest minimum reads A and +. The recursive call then reads B*C,
// because * binds more tightly, and returns it as the right operand. The
// table of operators and their levels is the grammar of expressions, in one
// place.
//
// Some rules of FORTRAN need care:
//
//   - ** groups from right to left, so 2**3**2 is 2**9.
//   - VAX FORTRAN permits a sign after another operator. The sign applies to
//     the rest of the term, so A**-B*C is A**(-(B*C)).
//   - The defined operators of Fortran 90 have levels of their own. A unary
//     one binds most tightly of all, and a binary one least.
//   - Parentheses remain in the tree as ast.Paren, because they have a
//     meaning beyond grouping. CALL S((X)) passes a copy of X, which S can
//     change without changing X.
//
// # Ambiguous syntax
//
// The parser records a form that it cannot interpret in a neutral way, and
// semantic analysis decides later:
//
//   - A name with a parenthesized list, A(I), is an ast.Apply. It can be an
//     array element or a function reference.
//   - An item of such a list can be a subscript triplet of Fortran 90, which
//     has the form [l]:[u][:s]. C(1:3) is therefore an Apply with one
//     triplet. It is a substring if C is a CHARACTER variable, and an array
//     section if C is an array. A second list, as in C(I)(1:3), is always a
//     substring.
//
// One ambiguity must be settled here, because it changes the shape of the
// tree. Under /F90, A.B.C can be the defined operator .B. between A and C, or
// a field of a DEC record. The parser remembers the names that RECORD
// statements declare in the unit and in its hosts (recordScope, in units.go).
// After the name of a record, .B is a field. Otherwise .B. is the operator.
//
// # Control lists
//
// The I/O statements share one grammar, the control list of section 7.1.1 of
// the language manual. It is a list of specifiers in parentheses, each of the
// form keyword=value. The unit, if it is first, and the format or namelist
// after it can omit their keywords. A record number can follow the unit after
// an apostrophe. The function controlList, in io.go, reads the list of every
// statement. A table states which keywords each statement accepts and what
// follows each one. The unit, format, namelist, and record are moved into
// fields of their own in the node, so later passes do not depend on how they
// were written.
//
// # Program units and nesting
//
// The parser also divides the file into program units. A PROGRAM, FUNCTION,
// SUBROUTINE, BLOCK DATA, or MODULE statement starts a unit. Any other
// statement starts a main program if no unit is open. END ends a unit.
// OPTIONS statements and directives between units belong to the unit that
// follows.
//
// Two stacks track what is open. A stack is needed because each of these
// constructs can contain others:
//
//   - unitStack (units.go) has the units. The internal procedures of a unit
//     follow its CONTAINS statement, and the procedures of a module follow
//     the CONTAINS statement of the module. A module procedure can have
//     internal procedures of its own. An interface block contains interface
//     bodies, which are also units. The definition of a derived type collects
//     its components in the same way.
//   - blockStack (blocks.go) has the DEC structure declarations. STRUCTURE
//     contains fields, nested structures, and unions. A UNION contains MAPs,
//     and a MAP contains fields. Each statement goes into the innermost
//     declaration, so INTEGER*2 YEAR inside a structure is a field and never
//     a variable.
//
// The parser does not match an IF with its END IF, or a DO with its terminal
// statement. The statements of a unit are a flat list. Semantic analysis
// builds those blocks, because it also checks the jumps into and out of them.
//
// # Errors
//
// A statement that does not follow its grammar is reported once. The message
// SYNTAX states what was expected and what was found, and EXTRATEXT reports
// text after a complete statement. The parsing function then panics with a
// private value, and the function statement (parse.go) recovers. It puts an
// ast.BadStmt in the tree, with the label of the statement, and the parser
// continues with the next statement. A single compilation therefore reports
// the errors in every statement. This recovery is simple because a statement
// never extends past its own tokens.
//
// A parsing function must report a message before it panics with bailout. The
// helpers expect, name, and end do both.
//
// Errors of nesting are reported where the units are assembled:
//
//   - NOEND: a unit without an END statement.
//   - EMPTYCONTAINS, NESTEDCONTAINS, AFTERCONTAINS: a CONTAINS statement with
//     no procedures, one in an internal procedure, and a statement that
//     cannot follow CONTAINS.
//   - ENTRYINTERNAL: an ENTRY statement in an internal procedure.
//   - INTERFACESTMT, BADINBODY, NOINTERFACE, NOINTERFACEEND: a statement that
//     an interface block or an interface body cannot contain, and an
//     interface block with only one of its two ends.
//   - ENDKIND, ENDNAME, ENDNONAME, ENDNOKIND: an END statement that does not
//     match its unit (checkEnd, in f90.go).
//
// # Code organization
//
// The files follow the chapters of the language manual:
//
//   - parse.go has Parse, the table of parsers, the cursor over the tokens,
//     and the recovery from errors.
//   - expr.go has expressions.
//   - decl.go has the headers of units and the declarations of types and
//     shapes. spec.go has the other specification statements, the directives,
//     and FORMAT.
//   - stmt.go has assignment and control. io.go has input and output.
//   - f90.go, f95.go, derived.go, and modules.go have the statements of
//     Fortran 90 and 95.
//   - units.go and blocks.go have the nesting described above.
//
// The comment of each parsing function gives the form of the statement as the
// language manual writes it. Uppercase words are written as they stand.
// Lowercase letters represent something: name, e for an expression, s for a
// label. Brackets enclose an optional part, and ... means that the item
// before it can be repeated. The form
//
//	SUBROUTINE name [([p[,p]...])]
//
// is therefore the word SUBROUTINE and a name, optionally followed by a list
// in parentheses. The list can be empty, or can have one or more dummy
// arguments separated by commas. A section number after a form refers to the
// 1988 VAX FORTRAN Language Reference Manual.
//
// # Adding a statement
//
// Add the kind to package lex and the node to package ast. Then write the
// parsing function, with the form of the statement in its comment, and enter
// it in the table parsers. TestEveryKindParses fails if a kind has no parser.
// Set the position of the node to the token that a message should point at.
//
// # Testing
//
// TestGolden parses each program in testdata and compares its dump and
// messages with an .ast file. "go test ./internal/fortran/parse -update"
// rewrites those files. TestExpressions and TestStatements compare the dump
// of single statements, and TestErrors the messages for incorrect ones. For
// the program
//
//	   PROGRAM SQUARES
//	   INTEGER I
//	   DO 10 I = 1, 5
//	      PRINT *, I, I*I
//	10 CONTINUE
//	   END
//
// the dump is
//
//	== main program SQUARES
//	1           PROGRAM SQUARES
//	2           INTEGER I
//	3           DO 10 I = 1, 5
//	4           PRINT * I (* I I)
//	5     10    CONTINUE
//	6           END
//
// # Further reading
//
// Section 6 of docs/FORTRAN-INTERNALS.md is a guided tour of this pass. In
// docs/planning, PHASE-76 - FORTRAN front end.md covers the VAX FORTRAN
// grammar, PHASE-99 - Fortran 90.md the Fortran 90 grammar, and PHASE-103 -
// Fortran 90 procedures and interfaces.md the nesting of units.
package parse
