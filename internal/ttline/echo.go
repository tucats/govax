package ttline

import (
	"strconv"
	"strings"
)

// The echo table: the bytes the editor sends a terminal for each thing it
// does to the screen. They are a VT100's (ANSI) controls, which every
// terminal govax drives understands. Which of them VMS's own driver sends
// for each key is the phase's probe to record (subtask 8); if it differs,
// these change, not the editor.
var echoes = struct {
	// newLine ends a row: Return's echo, and a wrap at the width (the I/O
	// User's Reference Manual: "RET echoes a carriage-return/line-feed
	// combination").
	newLine string

	// bell is a refused key's echo.
	bell string

	// left moves the cursor one column left.
	left string

	// eraseToEnd erases from the cursor to the end of the row.
	eraseToEnd string

	// up moves the cursor up a row; rightN, n columns right.
	up     string
	rightN func(n int) string

	// exit is Ctrl/Z's echo when it ends a line (confirmed on simh,
	// docs/DEVIATIONS.md, "The control keys"), followed by newLine.
	exit string
}{
	newLine:    "\r\n",
	bell:       "\a",
	left:       "\b",
	eraseToEnd: "\x1b[K",
	up:         "\x1b[A",
	rightN:     func(n int) string { return "\x1b[" + strconv.Itoa(n) + "C" },
	exit:       "*Exit*",
}

// lefts is n columns left.
func lefts(n int) string { return strings.Repeat(echoes.left, n) }

// tabStop is the driver's tab spacing: "the terminal driver assumes tab
// stops on MODULO 8 ... cursor positions" (the I/O User's Reference
// Manual, table 5.1).
const tabStop = 8
