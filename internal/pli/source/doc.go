// Package source is the PL/I compiler's first pass: it reads a source file
// and makes it a stream of text for the passes after it, remembering where
// every character came from (docs/planning/PHASE-119 - PLI support.md,
// subtask 3; since PHASE-122's subtask 2, a file at a time).
//
// # What a source pass is for
//
// A compiler's later passes want to think about tokens and statements,
// not about files, lines, and comments. This pass stands between: it reads
// one file's lines and hands on a single sequence of characters, a Text.
// Two things happen on the way:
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
// A comment or a string the file doesn't close is reported, and ends at
// the file's end: neither runs on into another file.
//
// # Who calls it
//
// The preprocessor (internal/pli/prep) does. A compilation of several
// files joined by + on the command line is one text to PL/I, each file
// after the one before, and %INCLUDE 'file'; brings another file in where
// the statement stands (7.4.3). Only the preprocessor knows when a file is
// needed: an %INCLUDE in a branch of %IF that isn't taken must not be read
// at all. So it reads each file, through this pass and the lexer, when it
// reaches it; this package has the Opener interface the PLI command
// supplies for finding %INCLUDE files, and MaxIncludeDepth.
//
// # Positions
//
// Every character of the Text has a Pos, the line and column it came
// from, so that a later pass's message about a token can quote the line
// the programmer wrote and point at the column, whichever file it is in.
//
// # What is left for later passes
//
// The pass knows strings and comments only well enough to find where they
// end, so that a /* inside a string isn't a comment, or a % inside a
// comment isn't a preprocessor statement. Splitting the text into tokens
// is the lexer's work, and the % statements are the preprocessor's.
package source
