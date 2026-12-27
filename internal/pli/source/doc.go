// Package source is the first pass of the PL/I compiler. It converts the
// lines of a source file into one text, without comments, and records where
// each character came from.
//
// The preprocessor (internal/pli/prep) calls [Read] for each file and passes
// the [Text] to the lexer (internal/pli/lex). Every other pass uses the
// position types of this package in its messages. The package imports only
// internal/pli/diag. It does not open files. The caller supplies an [Opener],
// which finds the files and modules that %INCLUDE names, on a host directory
// or a VMS volume.
//
// # Conversion of lines to text
//
// The later passes work with tokens and statements. This pass hides the
// lines and comments from them:
//
//   - A comment starts with /* and ends at the next */. It can appear wherever
//     a blank can, and it can continue over several lines, but it cannot
//     contain another comment (section 7.4.2 of the 1983 manual). Each comment
//     becomes one blank, because a comment separates tokens.
//     DECLARE/*COUNTER*/A means DECLARE A.
//   - The end of a line becomes a newline character, which the lexer treats as
//     a blank. PL/I is free-form: a statement can begin in any column and
//     continue on other lines (section 7.4.1). VAX-11 PL/I has no margins, so
//     every column is read.
//   - Inside a string constant, the end of the line is dropped. The string
//     continues with the first column of the next line, including any blanks
//     and tabs there (section 7.2.2).
//
// The pass recognizes strings and comments only to find where they end. A /*
// in a string does not start a comment, and an apostrophe in a comment does
// not start a string. If a file ends inside a comment or string, the pass
// reports UNCLOSEDCOMMENT or UNCLOSEDSTRING and ends it there. It never
// continues into another file.
//
// # Positions
//
// Each character of a Text has a [Pos], which names the [Line] and the column.
// The Line names its [File]. With that, any pass can quote the line that the
// programmer wrote and point to the column, even in an %INCLUDE file. The
// method Pos.Diag converts a position for internal/pli/diag. Keep the slices
// Text.Chars and Text.Pos the same length when you change read.go.
//
// # Files read on demand
//
// A command can name several files, joined by +, and an %INCLUDE statement
// adds others. This package reads one file for each call. Only the
// preprocessor knows whether a file is needed, because an %INCLUDE in a
// branch of %IF that is not selected must not be read. [MaxIncludeDepth]
// limits the nesting of %INCLUDE files.
//
// # Testing
//
// source_test.go has the tests: TestLinesAndPositions for the positions,
// TestComments and TestStrings for the conversion, and TestUnclosed for the
// errors.
package source
