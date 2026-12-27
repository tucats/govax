// Package buffer holds the text that EDT, the VMS text editor, is editing.
// It implements the buffers, their lines, the EDT line numbers, and the
// operations on them that every mode of the editor shares.
//
// Only internal/edt uses it. The package is a leaf: it knows nothing of
// files, terminals, or commands. In particular, no operation here writes a
// message.
//
// # Buffers
//
// EDT edits text in buffers, not in files. The buffer MAIN receives the lines
// of the input file, and an EXIT command writes it out. The buffer PASTE
// holds text that was cut. A command can create any number of others by
// naming them. A [Set] is all the buffers of one session, with one of them
// current.
//
// Naming a buffer creates it, but only if the command is valid. A command
// therefore uses [Set.Lookup] while it is parsed, which can return a new
// buffer that is not yet in the Set. It calls [Set.Keep] only when the whole
// command has been accepted.
//
// A [Buffer] is an ordered list of lines and an index, the current line.
// Indexes start at 0. The index after the last line is the end of the buffer,
// which EDT displays as [EOB], and is a valid place for the current line.
//
// The text of a line is the bytes of the record that it came from, in the DEC
// Multinational Character Set. It is not UTF-8, so one byte is always one
// character.
//
// # Reading the input as it is needed
//
// EDT does not read a whole file when it starts. A Buffer that has a [Source]
// calls it for another line only when an operation reaches that far. This is
// visible to the user: SHOW BUFFER displays "1*" while part of the file is
// unread. An operation must therefore not read further than it needs to.
// [Buffer.Len] has to read everything. Use [Buffer.Read] for the number of
// lines that have been read, and [Buffer.Complete] to test whether the input
// is exhausted.
//
// # Line numbers
//
// Line mode refers to lines by number, and a line keeps its number while
// others are inserted and deleted around it. The lines of a file are numbered
// 1, 2, 3, and so on, or have the sequence numbers that are stored in the
// file. A line that is inserted between two others receives a decimal number
// between theirs:
//
//   - Three lines inserted between 2 and 3 are 2.1, 2.2, and 2.3.
//   - Twelve lines inserted between 4 and 5 are 4.01 to 4.12, because twelve
//     steps of 0.1 do not fit.
//
// [Numbering] implements this rule. It uses the largest step of 1, 0.1, 0.01,
// and so on that fits. The smallest step is 0.00001. When even that does not
// fit, the lines that follow are renumbered upward as far as necessary, with
// no message. [FillNumber] is the different rule that the FILL command uses.
//
// A [Number] is an integer count of units of 0.00001, so the arithmetic is
// exact. Do not convert one to floating point, in which 0.1 has no exact
// value. [Number.Column] formats a number in the 12 columns that precede the
// text of each line in line mode.
//
// # Marks
//
// A [Mark] is a position that follows its line when lines are inserted or
// deleted above it. The screen modes of the editor use one for the line at
// the top of the window. Every operation that adds or removes lines must move
// the marks, as [Buffer.Insert] does. Release a mark with [Buffer.DropMark].
//
// # Testing and further reading
//
// The tests check each rule against numbers that EDT displayed on a real VMS
// system (testdata/edt166 and testdata/edt167). The design is in
// docs/planning/PHASE-166 - EDT plan and core.md. The documentation of
// internal/edt describes the editor as a whole.
package buffer
