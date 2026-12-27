// Package ttline implements the line editing of the VMS terminal driver as a
// state machine. Its input is the keys that are typed at a terminal, one at a
// time. Its output is the edited line and the bytes to echo.
//
// On many systems, each program or shell edits its own command line. On VMS,
// that work belongs to the terminal driver, the part of the operating system
// that controls terminals. A program asks for a line, with the $QIO system
// service, the $GET service of RMS (the VMS record and file services), or a
// run-time library routine. The driver then echoes each key, lets the user
// move the cursor, insert, erase, and recall an earlier line, and returns the
// line only when a terminator such as Return is typed. Every program
// therefore has the same editing without any code of its own.
//
// govax is the terminal driver for the terminals that it controls: the
// console, SSH and web connections, and the virtual terminals of the tests.
// The caller is internal/corevms, which reads the keys, writes the echo, and
// wakes the process that is waiting. This package knows nothing of
// goroutines, I/O, or processes. For a given line and key, the new line and
// the echo are always the same, so each key can be tested alone.
//
// # Reading a line
//
// [New] starts a read. [Params] describes it: the prompt, the size of the
// buffer of the program, the terminators, and the settings of the terminal.
// New returns an [Editor] and the first echo, which is the prompt and any
// text that the line starts with. [Editor.Key] accepts each key and returns
// its echo and whether the read has ended. [Editor.Result] then returns the
// line, its terminator, and a [Reason]:
//
//   - Terminated: a terminator was typed.
//   - Full: the line filled the buffer, which ends a read without a
//     terminator.
//   - BadEscape and PartEscape: an escape sequence was malformed, or did not
//     fit in the buffer.
//   - Interrupt: the key F6 was typed, which acts as Ctrl/C.
//
// A read can end before any key is typed, because its starting text already
// fills the buffer. The caller must test [Editor.Done] after New.
//
// Some keys act at once, even when no program is reading: Ctrl/C, Ctrl/Y,
// Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T. The caller handles those, and they do
// not reach an Editor. Ctrl/X does reach it, after the caller has discarded
// the keys that were typed ahead.
//
// # Editing keys
//
// The keys are those of tables 2-1 to 2-5 of the OpenVMS User's Manual and
// chapter 5 of the I/O User's Reference Manual:
//
//	DEL            erase the character to the left of the cursor
//	Ctrl/A, F14    switch between insert and overstrike, for this line
//	Ctrl/B, Up     recall the previous line
//	Down           recall the next line
//	Ctrl/D, Left   move the cursor left
//	Ctrl/F, Right  move the cursor right
//	Ctrl/E         move the cursor to the end of the line
//	Ctrl/H, F12    move the cursor to the start of the line
//	Ctrl/J, F13    erase the word to the left of the cursor
//	Ctrl/R         display the prompt and the line again
//	Ctrl/U, Ctrl/X erase from the start of the line to the cursor
//	Ctrl/V         insert the next key without its editing meaning
//	Return         end the line
//	Ctrl/Z, F10    end the line, usually as the end of the input
//
// Ctrl/V does not affect DEL, Ctrl/U, or Ctrl/X. Any other control key is
// ignored.
//
// An escape sequence that is not an editing key is normally dropped. It ends
// the line if Params.Escape is set, which a program requests, or if the read
// belongs to a command language interpreter such as DCL (Params.CLIRecall),
// unless Params.DropSequences is set.
//
// # Reads without line editing
//
// Line editing is on only if the terminal has it (Params.Editing) and the
// read permits it. NoEcho, NoFilter, PassAll, Key, and Verify each turn it
// off. In a plain read without line editing, only DEL, Ctrl/U, Ctrl/R, and
// Ctrl/X still edit. NoFilter makes the first three data as well.
//
// A program can also supply its own set of terminators ([Set]). That set
// replaces the default one completely, so Return is ordinary data unless the
// set contains it.
//
// # Special reads
//
//   - A key read (Params.Key) ends at the first key, whatever it is. EDT, the
//     VMS text editor, uses it when it controls the whole screen.
//   - An item-list read is the extended form of $QIO read. It can supply
//     starting text (Initial, Preloaded, and EchoFrom), additional room for
//     an escape sequence (EscapeRoom), and NoRecall.
//   - A read-verify read (Params.Verify) fills in a field of a form. A picture
//     gives the kinds of character that each position accepts, and marks the
//     positions that hold fixed punctuation, such as the hyphens of a date.
//     The driver moves over those. A character that a position does not accept
//     is not echoed, and ends the read as its terminator. verify.go implements
//     such reads and explains their modifiers.
//
// # The screen
//
// To redraw part of a line, the Editor must know where each character is on
// the screen. screen.go calculates that from the width of the terminal, the
// tabs, and the prompt. With SET TERMINAL/WRAP, a line that reaches the width
// continues on the next row. As on VMS, the cursor then cannot move back to a
// row that the line has left, so every edit is on the last row. There is one
// exception: DEL at the start of a row, with the cursor at the end of the
// line, returns to the previous row. An insertion that does not fit on the
// row sounds the bell instead.
//
// # Files
//
//   - editor.go: Params, Editor, and the action of each key.
//   - keys.go: terminator sets, and the recognition of escape sequences.
//   - echo.go: the bytes that each kind of edit sends to the screen.
//   - screen.go: the position of each character.
//   - verify.go: read-verify fields.
//
// # Maintenance rules
//
//   - Keep the bytes of an echo in the table in echo.go. When a recording
//     from VMS differs, the table usually changes and the logic does not.
//   - Keep a UTF-8 character whole. The host terminal can send characters of
//     several bytes, although VMS has only single-byte ones.
//   - Match VMS, not intuition. Many details are surprising, and the comments
//     name the recording that shows each one.
//
// # Testing and further reading
//
// The tests here type keys and compare the line and the echo. Tests elsewhere
// replay recordings of a real VMS system: TestProbe143_dcl and
// TestProbe143_qio in internal/corevms (testdata/tt143), and
// TestRead189Oracle, TestGet190Oracle, and TestGet190bOracle in
// internal/multitest. The designs are in docs/planning:
// PHASE-143 - terminal line editing.md, PHASE-189 - READ time out.md, and
// PHASE-190 - terminal GET.md.
package ttline
