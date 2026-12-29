package logindialog

import "strings"

// The username's line editing. VMS's terminal driver edits a line for the
// program reading it, and at a login it edited as it does at a terminal
// that can't erase what it has shown (a hardcopy terminal, a printer with
// a keyboard), though the terminal was a VT100 (web180's D02, web180b's
// B05, tty211's U03 to U07). The line has a cursor, and the keys that
// move it and change the line are the driver's usual ones; what differs
// is the echo:
//
//   - DEL at the line's end can't erase what is printed, so it prints the
//     character it erases, after a backslash that opens the erasure:
//     typing ABC and DEL twice shows "ABC\CB".
//   - The next key that prints anything else closes the erasure with a
//     backslash first: then X shows "ABC\CB\X", and the line is AX.
//   - Ctrl/D and Ctrl/F move the cursor a character left and right: a
//     backspace, and the character passed over.
//   - Ctrl/H moves it to the line's start: a carriage return and the
//     prompt.
//   - A character typed before the line's end replaces the one at the
//     cursor, or, after Ctrl/A, is put in before it: then the rest of
//     the line follows it, and backspaces bring the cursor back.
//   - A line feed drops the word before the cursor, with a backspace
//     for each of its characters, which stay on the screen.
//   - Ctrl/U and Ctrl/X drop what is before the cursor, and Ctrl/R drops
//     nothing: each shows the prompt and the line on a new row, with
//     backspaces to the cursor.
//   - A tab is a character of the line, shown as blanks to the next
//     column that is a multiple of 8.
//   - An escape sequence is taken whole. The left and right arrows are
//     Ctrl/D and Ctrl/F, and any other does nothing.
//
// govax's terminal driver (internal/ttline) edits only as a video
// terminal does, so the dialog has its own editor (Decision 8).
//
// Unconfirmed, as the probes typed none of them: DEL, a line feed, and a
// tab before the line's end, Ctrl/E, Ctrl/H at the line's start, and the
// arrow keys.

// Keys the dialog knows by name.
const (
	keyCtrlA = 0x01
	keyCtrlC = 0x03
	keyCtrlD = 0x04
	keyCtrlE = 0x05
	keyCtrlF = 0x06
	keyCtrlH = 0x08
	keyTab   = '\t'
	keyLF    = '\n'
	keyCtrlR = 0x12
	keyCtrlU = 0x15
	keyCtrlX = 0x18
	keyCtrlY = 0x19
	keyCtrlZ = 0x1A
	keyESC   = 0x1B
	keyCR    = '\r'
	keyDEL   = 0x7F
)

// maxLine is the most characters the username's line takes; keys past
// it are dropped (Decision 8, unconfirmed: VMS echoed 70 whole).
const maxLine = 255

// tabStop is the distance between a terminal's tab stops.
const tabStop = 8

// escapeState says how much of an escape sequence has been typed.
type escapeState int

const (
	// noEscape: no sequence is open.
	noEscape escapeState = iota

	// escapeStart: ESC was typed, and the next key says which kind of
	// sequence this is.
	escapeStart

	// escapeCSI: ESC [ was typed: parameters follow, to a final
	// character from "@" to "~".
	escapeCSI

	// escapeSS3: ESC O was typed: one character follows.
	escapeSS3

	// escapeIntermediate: ESC and an intermediate character (blank to
	// "/") were typed: more follow, to a final character from "0" to
	// "~".
	escapeIntermediate
)

// hardcopy is a line being typed and edited as on a hardcopy terminal.
type hardcopy struct {
	// prompt is the line's prompt, which Ctrl/U and Ctrl/R write again.
	prompt string

	// line is the text typed so far.
	line []byte

	// at is the cursor: the index in line of the character that the
	// next one typed goes before, or replaces. len(line) is the line's
	// end.
	at int

	// insert says a character typed before the line's end is put in
	// before the cursor: Ctrl/A turns it on and off. Otherwise the
	// character replaces the one at the cursor.
	insert bool

	// erasing says an erasure is open: the last thing echoed was a
	// character DEL erased.
	erasing bool

	// escape is the escape sequence being typed, if one is.
	escape escapeState
}

// close is the echo that closes an open erasure, before the next key
// that echoes anything else: a backslash, or nothing.
func (h *hardcopy) close() string {
	if !h.erasing {
		return ""
	}

	h.erasing = false

	return `\`
}

// column is the screen's column, from 0, of the line's character at
// index i: the prompt's width and the characters before it, each tab as
// wide as the blanks that show it.
func (h *hardcopy) column(i int) int {
	col := len(strings.TrimLeft(h.prompt, "\r"))

	for _, c := range h.line[:i] {
		col += width(c, col)
	}

	return col
}

// width is how many columns the character c takes at column col: a tab
// reaches the next tab stop, and anything else takes one.
func width(c byte, col int) int {
	if c == keyTab {
		return tabStop - col%tabStop
	}

	return 1
}

// show is the line's characters from index from to its end as the
// terminal is sent them, each tab as blanks, and how many columns they
// take.
func (h *hardcopy) show(from int) (text string, columns int) {
	var b strings.Builder

	col := h.column(from)
	start := col

	for _, c := range h.line[from:] {
		w := width(c, col)

		if c == keyTab {
			b.WriteString(strings.Repeat(" ", w))
		} else {
			b.WriteByte(c)
		}

		col += w
	}

	return b.String(), col - start
}

// rest is the echo that shows the line from the cursor to its end and
// brings the cursor back: the characters, and a backspace for each
// column.
func (h *hardcopy) rest() string {
	text, columns := h.show(h.at)

	return text + strings.Repeat("\b", columns)
}

// shown is the prompt and the line, with the cursor brought back to its
// place: what Ctrl/R writes on a new row, and what follows a message
// that broke into the line.
func (h *hardcopy) shown() string {
	before, _ := h.show(0)
	_, after := h.show(h.at)

	return h.prompt + before + strings.Repeat("\b", after)
}

// char takes a character of the line, a printable one or a tab, and
// returns its echo. At the line's end it is added; before it, it
// replaces the character at the cursor, or with insert is put in before
// it, and the rest of the line is then written again.
func (h *hardcopy) char(c byte) string {
	// moved says the characters after the cursor are no longer where
	// the screen shows them, and are written again: after a character
	// put in before them, or a tab replaced or replacing.
	moved := true

	switch {
	case h.at < len(h.line) && !h.insert:
		moved = c == keyTab || h.line[h.at] == keyTab
		h.line[h.at] = c

	case len(h.line) >= maxLine:
		return ""

	default:
		h.line = append(h.line, 0)
		copy(h.line[h.at+1:], h.line[h.at:])
		h.line[h.at] = c
	}

	echo := string(c)
	if c == keyTab {
		echo = strings.Repeat(" ", width(c, h.column(h.at)))
	}

	h.at++

	if h.at == len(h.line) || !moved {
		return h.close() + echo
	}

	return h.close() + echo + h.rest()
}

// erase takes DEL: the character before the cursor goes. At the line's
// end it is echoed, after a backslash if it opens the erasure; before
// it, the echo is a backspace and the rest of the line. At the start of
// the line DEL does nothing (testdata/tty211's U07).
func (h *hardcopy) erase() string {
	if h.at == 0 {
		return ""
	}

	c := h.line[h.at-1]
	h.remove(h.at-1, h.at)

	if h.at < len(h.line) {
		return h.close() + "\b" + h.rest()
	}

	open := ""
	if !h.erasing {
		open, h.erasing = `\`, true
	}

	return open + string(c)
}

// remove takes the characters from index from up to index to out of the
// line, and leaves the cursor at from.
func (h *hardcopy) remove(from, to int) {
	h.line = append(h.line[:from], h.line[to:]...)
	h.at = from
}

// left takes Ctrl/D or the left arrow: the cursor moves a character
// left, with a backspace for each of its columns.
func (h *hardcopy) left() string {
	if h.at == 0 {
		return ""
	}

	h.at--

	return h.close() + strings.Repeat("\b", width(h.line[h.at], h.column(h.at)))
}

// right takes Ctrl/F or the right arrow: the cursor moves a character
// right, and the character passed over is written again.
func (h *hardcopy) right() string {
	if h.at == len(h.line) {
		return ""
	}

	text, _ := h.show(h.at)
	_, after := h.show(h.at + 1)
	h.at++

	return h.close() + text[:len(text)-after]
}

// home takes Ctrl/H: the cursor moves to the line's start, with a
// carriage return and the prompt.
func (h *hardcopy) home() string {
	if h.at == 0 {
		return ""
	}

	h.at = 0

	return h.close() + h.prompt
}

// toEnd takes Ctrl/E: the cursor moves to the line's end, and the
// characters passed over are written again.
func (h *hardcopy) toEnd() string {
	if h.at == len(h.line) {
		return ""
	}

	text, _ := h.show(h.at)
	h.at = len(h.line)

	return h.close() + text
}

// word takes a line feed: the word before the cursor goes, and the
// characters that end words just before the cursor with it. The echo is
// a backspace for each column, and then the rest of the line, if the
// cursor wasn't at its end.
func (h *hardcopy) word() string {
	from := h.at

	for from > 0 && endsWord(h.line[from-1]) {
		from--
	}

	for from > 0 && !endsWord(h.line[from-1]) {
		from--
	}

	if from == h.at {
		return ""
	}

	columns := h.column(h.at) - h.column(from)
	h.remove(from, h.at)

	echo := h.close() + strings.Repeat("\b", columns)
	if h.at < len(h.line) {
		echo += h.rest()
	}

	return echo
}

// endsWord reports whether c ends a word for a line feed, by the
// terminal driver's rule: a control character, a blank, or one of the
// punctuation marks that the driver lists.
func endsWord(c byte) bool {
	return c <= ' ' || c == keyDEL || strings.IndexByte(`,-.!"#$&'()+@[\]^{|}~/:;=?`, c) >= 0
}

// cancel takes Ctrl/U or Ctrl/X: what is before the cursor is dropped,
// and the prompt and the rest of the line are written on a new row.
func (h *hardcopy) cancel() string {
	out := h.close() + "\r\n"

	h.remove(0, h.at)

	return out + h.shown()
}

// retype takes Ctrl/R: the prompt and the line on a new row.
func (h *hardcopy) retype() string {
	return h.close() + "\r\n" + h.shown()
}

// end takes Return: the line is done, and the echo starts a new row.
func (h *hardcopy) end() string {
	return h.close() + "\r\n"
}

// escaped takes a key while an escape sequence is open, or ESC, which
// opens one. taken is false for a key that is no part of a sequence.
// The sequence's last key gives its echo: the left and right arrows
// move the cursor, and any other sequence does nothing (VMS 7.1 took
// ESC and the letter after it, and the line kept what it had:
// testdata/tty211's U06). A second ESC starts the sequence again.
func (h *hardcopy) escaped(c byte) (echo string, taken bool) {
	// A control key is no part of a sequence: it ends an open one, and
	// is then the key that it always is, so that Return after an ESC
	// typed by mistake still ends the line (unconfirmed).
	if c < ' ' && c != keyESC {
		h.escape = noEscape

		return "", false
	}

	switch h.escape {
	case noEscape:
		if c != keyESC {
			return "", false
		}

		h.escape = escapeStart

	case escapeStart:
		switch {
		case c == keyESC:
			// Still at the start.
		case c == '[':
			h.escape = escapeCSI
		case c == 'O':
			h.escape = escapeSS3
		case c >= ' ' && c <= '/':
			h.escape = escapeIntermediate
		default:
			h.escape = noEscape
		}

	case escapeCSI:
		if c >= '@' && c <= '~' {
			h.escape = noEscape

			return h.arrow(c), true
		}

	case escapeSS3:
		h.escape = noEscape

		return h.arrow(c), true

	case escapeIntermediate:
		if c >= '0' && c <= '~' {
			h.escape = noEscape
		}
	}

	return "", true
}

// arrow is the echo of the arrow key whose sequence ends with final:
// "D" is the left arrow and "C" the right. The others do nothing.
func (h *hardcopy) arrow(final byte) string {
	switch final {
	case 'D':
		return h.left()
	case 'C':
		return h.right()
	}

	return ""
}
