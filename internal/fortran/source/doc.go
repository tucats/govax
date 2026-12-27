// Package source is the first pass of the FORTRAN compiler. It reads the
// lines of a source file and assembles the statements that they contain.
//
// # The need for this pass
//
// Most programming languages treat a source file as one long stream of
// characters, in which a line break is only another blank. FORTRAN was
// designed for punched cards, one statement per card, and the columns of its
// source have meanings. Section 1.3 of the 1988 VAX FORTRAN Language
// Reference Manual divides a line into four fields:
//
//	columns  1-5    the statement label (a number that other statements
//	                use to refer to this one: GO TO 10)
//	column   6      the continuation indicator: any character but a
//	                blank or a zero makes the line a continuation of
//	                the statement on the lines before it
//	columns  7-72   the statement itself
//	columns 73-80   a sequence number, which the compiler ignores (cards
//	                were numbered so that a dropped deck could be sorted)
//
// The lexer, which splits text into words, therefore cannot decide where a
// statement starts and ends. That is a question about columns. This pass
// answers it. It hands the lexer the text of each statement as one string,
// with the label removed and the continuation lines joined.
//
// For example, consider these three lines, in which a dot stands for a blank:
//
//	C.....Sum.the.series
//	...10.TOTAL.=.TOTAL.+.X(I)*
//	.....1........WEIGHT(I)
//
// The first line is a comment, because it has a C in column 1. The other two
// are one statement with the label 10. Its text is "TOTAL = TOTAL + X(I)*
// WEIGHT(I)", because the 1 in column 6 of the third line continues the
// second. The blanks do not matter. FORTRAN ignores blanks outside character
// constants, and the lexer removes them.
//
// # Callers and results
//
// The driver, package fortran, calls [Read] or [ReadAll] and passes the
// result to package lex. This package imports only package diag, through
// which it reports problems of layout. It does not open files itself. The
// driver supplies an [Opener], which finds the text for an INCLUDE statement
// on a VMS volume, on the host, or in a text library.
//
// The result is a [Program], which has two parts:
//
//   - Every line that was read, in order, from the source and from every
//     included file. The code generator copies the lines that are marked as
//     listed into the MACRO file as comments, and the listing prints them.
//   - The statements. Each [Statement] has its label, its text, and a map
//     from each character of the text to the file, line, and column that it
//     came from. Statement.Position uses the map, so a later pass can point
//     at the exact place of a problem.
//
// # Rules of fixed form
//
//   - A comment line has a C, c, *, or ! in column 1, or contains only
//     blanks. Comment lines can come between the lines of a statement. A !
//     anywhere else in the statement field starts a comment that continues to
//     the end of the line, unless it is inside a character constant
//     ('IT”S!') or a Hollerith constant (5HHELLO!). comment.go tracks those
//     constants, across continuation lines too.
//   - A debugging line has a D in column 1. With /D_LINES it is compiled, and
//     the D is read as a blank. Without the qualifier it is a comment.
//   - A tab in the label field ends that field (section 1.3.2 of the manual).
//     After the tab, a digit from 1 to 9 is the continuation indicator, and
//     anything else starts the statement field. "10<TAB>X = 1" therefore has
//     the label 10, and "<TAB>1+ Y" continues the statement before it. The
//     tab stands for the columns up to 6 or 7, so the statement field still
//     ends at column 72.
//   - The statement field ends at column 72. Text past it is ignored without
//     a message, as the manual specifies. With /EXTEND_SOURCE the field ends
//     at column 132, there is no sequence field, and text past column 132 is
//     a fatal error.
//   - A statement can have at most 19 continuation lines by default
//     ([DefaultContinuations]). /CONTINUATIONS=n changes the limit.
//   - A line that starts with CDEC$ in columns 1 to 5, with a blank or tab in
//     column 6, is a compiler directive (chapter 10 of the manual). A
//     directive is never continued. The parallel directives, CPAR$, are
//     treated as comments, because govax does not support /PARALLEL.
//
// # Free source form
//
// Fortran 90 added a second layout, free source form (section 3.3.1 of the
// standard). A .F90 file has this form, and so does any file under
// /SOURCE_FORM=FREE. The columns have no meaning in free form:
//
//   - A statement can be anywhere on a line of up to 132 characters.
//   - A ! starts a comment anywhere outside a character constant.
//   - A ; separates statements on one line.
//   - An & at the end of a line continues the statement on the next line. If
//     the next line starts with an &, the statement resumes after it.
//   - The label is the first token of the statement.
//   - The default limit is 39 continuation lines.
//
// free.go is the reader for this form, and its comment works through the
// rules. Each file is read in its own form, so a free-form program can
// INCLUDE a fixed-form file, and the reverse. Blanks are significant in a
// free-form statement. The field Statement.Free tells the lexer to examine
// them.
//
// # Statements that this pass interprets
//
// Two kinds of statement affect how lines are read, so this pass interprets
// them itself:
//
//   - INCLUDE 'file' and INCLUDE '(module)' (section 1.4.2 of the manual)
//     change where the lines come from. The included statements replace the
//     INCLUDE statement (include.go). Files can be nested to
//     [MaxIncludeDepth].
//   - OPTIONS can carry /[NO]EXTEND_SOURCE and /[NO]F90, which affect the
//     reading of the program unit that follows (options.go). The other
//     qualifiers of OPTIONS are left to semantic analysis.
//
// # Code organization
//
//   - source.go defines the types and the limits. A [Form] has the options
//     that affect reading.
//   - read.go is the reader for fixed form, and dispatches each file to the
//     reader for its form. lines.go divides one line into its fields.
//   - free.go is the reader for free form.
//   - comment.go finds the comments and the constants.
//     [ApostropheStartsConstant] is shared with package lex, so that the two
//     passes agree about where a constant is.
//   - include.go and options.go interpret the statements described above.
//   - standard.go marks the forms that /STANDARD reports as extensions.
//
// # Maintenance rules
//
//   - Every character of a statement's text must keep its position. Code that
//     changes the text must change the map in the same way.
//   - A new option that affects reading belongs in [Form]. If an OPTIONS
//     statement can set it, options.go must also handle it.
//   - A rule about constants must be the same here and in the lexer.
//
// # Testing
//
// Most tests read a few lines from a Go slice, with an Opener that supplies
// included files from memory, and compare the statements and the message
// identifiers. TestFreeFormGolden reads the files in testdata/free instead,
// and compares a dump with a golden file. "go test ./internal/fortran/source
// -update" rewrites the golden files. Examine the differences before you
// accept them.
//
// # Further reading
//
// Section 4 of docs/FORTRAN-INTERNALS.md is a guided tour of this pass.
// docs/planning/PHASE-76 - FORTRAN front end.md has the design of fixed form,
// and PHASE-99 - Fortran 90.md in the same directory that of free form.
package source
