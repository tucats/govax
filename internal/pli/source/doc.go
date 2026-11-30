// Package source is the PL/I compiler's first pass: it reads a program's
// source files and makes them one stream of text for the passes after it,
// remembering where every character came from
// (docs/planning/PHASE-119 - PLI support.md, subtask 3).
//
// # What a source pass is for
//
// A compiler's later passes want to think about tokens and statements,
// not about files, lines, and comments. This pass stands between: it reads
// the lines of the files the PLI command named (one file, or several
// joined by +, which PL/I reads as one text, each after the one before),
// and hands on a single sequence of characters, a Text. Three things
// happen on the way:
//
//   - Comments are taken out. A comment, from /* to the next */, may be
//     anywhere a blank may be, and may span lines; it can't be nested
//     (the 1983 manual's 7.4.2). Each comment becomes one blank in the
//     text, since a comment separates tokens: DECLARE/*COUNTER*/A is
//     DECLARE A.
//
//   - Line ends become newline characters, which the lexer reads as blanks:
//     PL/I is free-form, a statement may begin in any column, spill over
//     onto other lines, or share a line with others (7.4.1). Every column
//     of a line is read; VAX-11 PL/I has no margins. The exception is a
//     character-string constant, the one token that may spill over onto
//     the next line (7.2.2): there the line end is dropped, and the
//     string goes on with the next line's first column, blanks and tabs
//     included.
//
//   - %INCLUDE 'file'; brings another file's text in where the statement
//     stands (7.4.3): the file named, of default type PLI, found relative
//     to the file that includes it. Included files may include others, at
//     most four deep. A file that can't be read is fatal: the compiler
//     stops, as VAX-11 PL/I's did.
//
// # Positions
//
// Every character of the Text has a Pos, the line and column it came
// from, so that a later pass's message about a token can quote the line
// the programmer wrote and point at the column, whichever file it is in.
// Text.Lines is every line read, in the order read (an included file's
// lines after the line that included them), for the MACRO file's
// comments and, later, the listing.
//
// # What is left for later passes
//
// The pass knows strings and comments only well enough to find where they
// end, so that a /* inside a string isn't a comment, or a %INCLUDE inside
// a comment isn't obeyed. Splitting the text into tokens is the lexer's
// work. %REPLACE is left in the stream for internal/pli/prep, which obeys
// it on the lexer's tokens. The preprocessor's other % statements (%IF,
// %DECLARE, ...) and %INCLUDE of a text library's module are Phase 122's:
// for now this pass reports them as NOTIMPL and leaves their text in the
// stream, which prep drops.
package source
