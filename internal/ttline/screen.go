package ttline

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// The screen model. The Editor works out, from the column where the line
// begins and the terminal's width, the row and column each character of
// the line is shown at, so that it can move the cursor and redraw what
// follows an edit. Rows are counted from the line's first row (0).
//
// One rule keeps this simple. With WRAP, when a character fills the last
// column the line moves on to the next row at once, and the cursor can
// never go back to a row the line has left (the I/O User's Reference
// Manual, 5.1.1.1: "You cannot move the cursor to a previous line after a
// line wrap"). So the cursor is always on the line's last row, and an edit
// only ever redraws the end of that row. An insert that would push that
// row past the width is refused (replace), as VMS refuses one.

// pos is a place on the screen: a row of the line, and a column.
type pos struct{ row, col int }

// wraps reports whether the line continues on the next row at the width.
func (e *Editor) wraps() bool { return e.p.Wrap && e.p.Width > 0 }

// charWidth is how many columns character c (one byte, or one UTF-8
// character) takes when it starts at column col: a tab to the next stop
// (not past the width), a control character none, anything else one.
func (e *Editor) charWidth(col int, c []byte) int {
	switch {
	case c[0] == keyTab:
		w := tabStop - col%tabStop
		if e.wraps() && col+w > e.p.Width {
			w = e.p.Width - col
		}

		return w
	case len(c) == 1 && isControl(c[0]):
		return 0
	}

	return 1
}

// layout is where each byte of line starts on the screen, the bytes of a
// UTF-8 character all where it starts, and, at index len(line), where the
// cursor is after the last one.
func (e *Editor) layout(line []byte) []pos {
	ps := make([]pos, len(line)+1)
	p := pos{0, e.startCol}

	for i := 0; i < len(line); {
		n := runeLength(line[i:])
		for k := range n {
			ps[i+k] = p
		}

		w := e.charWidth(p.col, line[i:i+n])
		p.col += w

		if w > 0 && e.wraps() && p.col >= e.p.Width {
			p = pos{p.row + 1, 0}
		}

		i += n
	}

	ps[len(line)] = p

	return ps
}

// render is the echo that shows line[k:j] from the place ps (line's
// layout) gives index k: each character as it is, a tab as spaces
// (unless MECHTAB, and spaces anyway with spaces: VMS rewrites the rest of
// a line with its tabs as spaces), and a new line wherever the line
// wraps.
func (e *Editor) render(line []byte, ps []pos, k, j int, spaces bool) []byte {
	var out []byte

	for i := k; i < j; {
		n := runeLength(line[i:])
		c := line[i : i+n]
		w := e.charWidth(ps[i].col, c)

		if c[0] == keyTab && (!e.p.MechTab || spaces) {
			out = append(out, strings.Repeat(" ", w)...)
		} else {
			out = append(out, c...)
		}

		if w > 0 && e.wraps() && ps[i].col+w >= e.p.Width {
			out = append(out, echoes.newLine...)
		}

		i += n
	}

	return out
}

// rowStart is the index of the first character on the line's last row
// (the cursor's), given the line's layout: len(line) when the line has
// just wrapped onto an empty row.
func (e *Editor) rowStart(ps []pos) int {
	last := len(ps) - 1

	i := last
	for i > 0 && ps[i-1].row == ps[last].row {
		i--
	}

	return i
}

// replace puts ins in place of line[start:end], and echoes the change:
// the cursor (at e.cursor) moves to start, the rest of the line is
// written from there, and the row is erased after it whenever something
// followed the change or the line got shorter (VMS erases after every
// rewritten tail, the probe). The screen's cursor is then at the line's
// end; the caller sets e.cursor and calls placeCursor. start must be on
// the cursor's row.
//
// An edit that would push the characters after it onto a new row is
// refused: replace reports false and changes nothing.
func (e *Editor) replace(start, end int, ins []byte) bool {
	old := e.layout(e.line)
	line := slices.Concat(e.line[:start], ins, e.line[end:])
	ps := e.layout(line)

	oldEnd, newEnd := old[len(e.line)], ps[len(line)]
	if end < len(e.line) && newEnd.row > oldEnd.row {
		return false
	}

	if !e.p.NoEcho {
		tail := end < len(e.line)

		e.out = append(e.out, e.motion(old, e.cursor, start)...)
		e.out = append(e.out, e.render(line, ps, start, len(line), tail)...)

		if tail || newEnd.row == oldEnd.row && newEnd.col < oldEnd.col {
			e.write(echoes.eraseToEnd)
		}
	}

	e.line = line

	return true
}

// placeCursor moves the screen's cursor from the end of the line, where
// replace leaves it, back to e.cursor.
func (e *Editor) placeCursor() {
	ps := e.layout(e.line)
	if end := ps[len(e.line)]; end.row == ps[e.cursor].row {
		e.write(lefts(end.col - ps[e.cursor].col))
	}
}

// columnAfter is the column the cursor is at after text is written from
// column col: a carriage return goes to the left margin, a backspace one
// left, a line feed and an escape sequence nowhere, a tab to the next
// stop, any other character one right (to the next row's start at the
// width, with WRAP).
func (e *Editor) columnAfter(col int, text []byte) int {
	var esc scanner

	for i := 0; i < len(text); {
		b := text[i]

		switch {
		case esc.active():
			if esc.add(b) != escMore {
				esc.reset()
			}

			i++

			continue
		case b == keyEscape || b == keyCSI:
			esc.start(b)
			i++

			continue
		case b == '\r':
			col = 0
		case b == keyCtrlH:
			col = max(col-1, 0)
		}

		n := runeLength(text[i:])

		if w := e.charWidth(col, text[i:i+n]); w > 0 {
			col += w
			if e.wraps() && col >= e.p.Width {
				col = 0
			}
		}

		i += n
	}

	return col
}

// runeLength is the length of the character at the start of b: a whole
// UTF-8 character, or one byte of anything else.
func runeLength(b []byte) int {
	_, n := utf8.DecodeRune(b)

	return max(n, 1)
}

// lastRuneLength is the length of the character at the end of b.
func lastRuneLength(b []byte) int {
	_, n := utf8.DecodeLastRune(b)

	return max(n, 1)
}
