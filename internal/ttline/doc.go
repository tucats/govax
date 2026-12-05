// Package ttline is the VMS terminal driver's line editing, as plain Go:
// a state machine from the keys typed at a terminal to an edited line and
// the bytes to echo (docs/planning/PHASE-143 - terminal line editing.md,
// subtask 2, and its Decisions 2 to 6 and 17).
//
// On VMS the editing of a line belongs to the terminal driver, not to the
// program that reads it. When a program (DCL, or an image doing a $QIO
// read, an RMS $GET, or LIB$GET_INPUT) reads a line from a terminal, the
// driver echoes each key as it is typed, lets the user move the cursor,
// insert, overstrike, erase, and recall the last line, and hands the
// program the finished line only when a terminator (usually RETURN) is
// typed. So every program gets the same editing for free.
//
// govax is the terminal driver for the terminals it drives itself (a
// network connection, or a test's virtual line), and this package is the
// editing part of that driver. It knows nothing of terminals, goroutines,
// or I/O: its caller (corevms's Terminal) gives it one key at a time and
// writes the echo it returns to the line. That keeps it testable key by
// key: for a line and a key, the line after and the echo are fixed.
//
// # A line's life
//
// New starts a line with the read's parameters (Params): the prompt, the
// most characters the program's buffer takes, the terminators, whether to
// echo, whether line editing is on, and so on. It returns the first echo,
// the prompt and any starting text. Key takes each key; it returns what
// to echo and whether the line has ended. Once it has, Result is the
// line, the terminator that ended it (if any), and why it ended.
//
// The keys that act at once whether or not a line is being read (Ctrl/C,
// Ctrl/Y, Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T when DCL has enabled it) are
// the caller's: they never reach an Editor. If one does, it is an ordinary
// control key here. Ctrl/X reaches it after the caller has emptied the
// type-ahead, and erases as Ctrl/U does.
//
// # The keys
//
// With line editing on (SET TERMINAL/LINE_EDITING, and a read with
// neither IO$M_NOECHO nor IO$M_NOFILTR), the keys are those of the
// OpenVMS User's Manual's tables 2-1 to 2-5 and the I/O User's Reference
// Manual's table 5.1:
//
//	DEL            erase the character left of the cursor
//	Ctrl/A, F14    switch between insert and overstrike, for this line
//	Ctrl/B, Up     recall the previous line
//	Down           recall the next line
//	Ctrl/D, Left   cursor left
//	Ctrl/F, Right  cursor right
//	Ctrl/E         cursor to the end of the line
//	Ctrl/H, F12    cursor to the start of the line
//	Ctrl/J, F13    erase the word left of the cursor
//	Ctrl/R         show the prompt and the line again
//	Ctrl/U         erase from the start of the line to the cursor
//	Ctrl/V         the next key loses its editing meaning
//	Ctrl/X         as Ctrl/U (the caller empties the type-ahead)
//	Return, Ctrl/Z end the line; so does an escape sequence that is not
//	               one of the keys above
//
// Every other control key is ignored, unless the read gave its own
// terminator mask that names it. F6 is Ctrl/C and F10 Ctrl/Z.
//
// With line editing off, only DEL (erase the last character), Ctrl/U
// (cancel the line), Ctrl/R, and Ctrl/X edit; every other key is data or,
// if it is in the read's terminator set, ends the line. IO$M_NOFILTR makes
// DEL, Ctrl/U, and Ctrl/R data as well.
//
// # The screen
//
// The Editor keeps track of where on the screen each character of the
// line is, so that it can move the cursor with backspaces and redraw the
// rest of a line after an insert or a delete. With SET TERMINAL/WRAP, a
// line that reaches the terminal's width continues on the next row, and,
// as on VMS, the cursor can never move back to a row the line has left:
// every edit happens on the line's last row. An insert that would push the
// row past the width is refused with a bell.
//
// The bytes each edit echoes are in one table (echo.go), so that a probe
// of a real VMS terminal's echo can be matched by changing the table, not
// the logic.
package ttline
