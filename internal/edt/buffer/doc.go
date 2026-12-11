// Package buffer is EDT's buffer model (docs/planning/PHASE-166 - EDT plan
// and core.md, subtask 3): the text buffers every mode of the editor
// works on, their lines and line numbers, and the operations line mode,
// nokeypad mode, and keypad mode share.
//
// # Line numbers
//
// Each line has an EDT line number (Number). The input's lines are 1, 2,
// 3, ..., or the file's own sequence numbers, and a line put between two
// others gets a number between theirs: three lines inserted between 2 and
// 3 are 2.1, 2.2, 2.3; twelve between 4 and 5 are 4.01 to 4.12 (Numbering
// has the rule). Numbers are exact decimals, never floating point. Line
// mode shows a line's number in twelve columns before its text
// (Number.Column).
//
// # Buffers
//
// A Buffer holds its lines in order and its current line, an index; the
// index one past the last line is the buffer's end, EDT's [EOB]. MAIN is
// filled from the input file a line at a time, as EDT reads its input only
// as far as a command needs (Source), so SHOW BUFFER can say "1*" lines
// before the file is read. A Set is a session's buffers: MAIN and PASTE,
// and any other a command names.
//
// The package is a leaf, knowing nothing of files or terminals.
package buffer
