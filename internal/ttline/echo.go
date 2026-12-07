package ttline

import (
	"fmt"
	"strconv"
	"strings"
)

// The echo table: the bytes the editor sends a terminal for each thing it
// does to the screen. They are a VT100's (ANSI) controls, which every
// terminal govax drives understands, used as VMS's driver uses them: the
// phase's probe recorded what VMS V7.1 sent a VT100 for each key
// (testdata/tt143, and the oracle test that replays it).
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

	// eraseChar erases the character left of the cursor, the cursor
	// moving onto it: DEL's echo, the probe's "BS SPACE BS".
	eraseChar string

	// recallKey is echoed before a line DCL's recall buffer gives for
	// Ctrl/B or Up. On VMS, DCL recalls: those keys end its read, the
	// driver echoing them as it echoes any terminator but Return (the
	// probe), and DCL then writes the line recalled.
	recallKey string
}{
	newLine:    "\r\n",
	bell:       "\a",
	left:       "\b",
	eraseToEnd: "\x1b[K",
	up:         "\x1b[A",
	rightN:     func(n int) string { return "\x1b[" + strconv.Itoa(n) + "C" },
	eraseChar:  "\b \b",
	recallKey:  "\x02",
}

// leftsByCSI is how many columns left the cursor moves before the move is
// written as one CSI sequence, its count three digits, not as backspaces:
// VMS V7.1 wrote seven backspaces, and "CSI 009 D", "CSI 010 D", and "CSI
// 011 D" (testdata/tt143, and testdata/mu151's case T03). Eight, where the
// sequence's seven bytes are fewer than the backspaces, is govax's choice
// (unconfirmed: the probes saw neither form for 8).
const leftsByCSI = 8

// lefts is n columns left.
func lefts(n int) string {
	if n >= leftsByCSI {
		return fmt.Sprintf("\x1b[%03dD", n)
	}

	return strings.Repeat(echoes.left, n)
}

// Notice is the echo of a word the driver writes for a control key:
// Ctrl/Z's "Exit", Ctrl/C's and Ctrl/Y's "Interrupt", Ctrl/O's "Output
// off" and "Output on". On an ANSI terminal VMS writes it in reverse
// video, saving and restoring the cursor around it (the probe, on a
// VT100); on another, between asterisks, as "*Exit*" (seen on simh's
// console with no terminal type set, docs/DEVIATIONS.md, "The control
// keys").
func Notice(word string, ansi bool) string {
	if ansi {
		return "\x1b7\x1b[7m " + word + " \x1b[m\x1b8"
	}

	return "*" + word + "*"
}

// tabStop is the driver's tab spacing: "the terminal driver assumes tab
// stops on MODULO 8 ... cursor positions" (the I/O User's Reference
// Manual, table 5.1).
const tabStop = 8
