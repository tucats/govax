// Package vtscreen is a model of a VT100's screen: it takes the bytes a
// host sends a terminal and keeps the grid of characters, the cursor, and
// the modes a real VT100 would have after receiving them
// (docs/planning/PHASE-165 - terminal scripts.md, subtask 3 and Decision 7).
//
// govax uses it to script and check full-screen programs (EDIT/EDT, in a
// later phase). A full-screen program seldom sends its text as lines: it
// moves the cursor, writes a few characters, erases to the end of a line,
// and moves on. To know what is on row 24, a script has to apply all of
// that the way the terminal does, which is what a Screen does.
//
// It is a leaf package: it imports nothing of govax.
//
// # The specification
//
// The behavior follows DEC's VT100 User Guide (EK-VT100-UG), chapter 3,
// "Programmer Information": the control characters of table 3-10, the
// ANSI-mode escape and control sequences, the modes set and reset by SM
// and RM, the character sets of SCS and table 3-9, the VT52-mode
// sequences, and the reports a VT100 sends back. A copy is in the VMS
// documents folder (VT100_User_Guide_EK-VT100-UG-003_vt100net.txt). The
// model is of a VT100 with the advanced video option (AVO), so bold,
// underline, blink, and reverse can be combined, and 132 columns are
// allowed. Where the guide leaves a point open, the choice made is
// recorded in the phase doc's progress log as unconfirmed.
//
// # How bytes are read
//
// The host's bytes come through Write, in pieces of any size. A small
// state machine (parse.go) sorts them:
//
//   - a printable character is put on the screen at the cursor, through
//     the character set in use (charset.go);
//   - a control character (0x00 to 0x1F, and DEL) acts at once, even in
//     the middle of an escape sequence, as the guide says; ESC starts a new
//     sequence, abandoning one in progress, and CAN or SUB abandons it;
//   - an escape sequence (ESC, intermediates, a final character) or a
//     control sequence (ESC [, parameters, a final character) is
//     collected and then carried out (screen.go).
//
// # Coordinates
//
// The guide numbers lines and columns from 1, with the home position at
// line 1, column 1, and so does this package's API (Cursor, Row, Cell).
// Inside, rows and columns are counted from 0, as Go's slices are.
//
// # Replies
//
// Some sequences ask the terminal about itself: DA and DECID (what are
// you?), DSR (status, and the cursor position report), and DECREQTPARM.
// A Screen answers as a VT100 with AVO would, and keeps its answers until
// TakeReplies collects them: the script engine types them at the line, as
// the terminal's own keys.
//
// # Keys
//
// The other direction is the keyboard (keys.go). KeyCode gives the bytes
// a VT100 sends for a named key (RETURN, UP, PF1, KP7, CTRL/Z, FIND, ...)
// in a given set of modes, and a Screen's Key uses the modes the host has
// set on it, so a script's KEY DOWN sends ESC [ B or ESC O B as the
// program on the other end expects. The codes are the guide's tables 3-4
// to 3-8; the LK201's keys send a VT220's ESC [ n ~.
//
// A name becomes bytes through the keys table: each entry has a kind
// saying which modes matter (a cursor key looks at DECCKM, a keypad key at
// DECKPAM, every key at VT52 mode) and the code's parts, which keyDef's
// code puts together for the modes given. CTRL/x isn't in the table:
// ctrlCode works it out from the character. To add a key, add its entry
// (and a kind, if no kind sends its codes), a case in keys_test.go for
// each mode it depends on, and its name in SCRIPTING.md's list (its
// section 9).
//
// # Adding an escape sequence
//
// parse.go collects a sequence and dispatches it: escDispatch for ESC
// and a final character (with intermediates, as for SCS and DECALN),
// csiDispatch for a control sequence. Add a case there that calls a
// method in screen.go carrying it out on the grid, the cursor, or the
// modes. Test it in screen_test.go with a screen worked out by hand from
// the guide, never one copied from a run, and log a point the guide
// leaves open as unconfirmed. If the sequence moves the cursor or
// erases, add it to termscript's movesCursor too, so a capture breaks
// its line before it.
package vtscreen
