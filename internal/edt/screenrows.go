package edt

// This file lays a line out as the screen shows it (docs/planning/
// PHASE-169 - EDT screen.md, Decision 5, from testdata/edt169b's L01 and
// L02): its rows of cells, where each of its characters and its
// terminator fall, and the select range's reverse video.
//
//   - A truncated line (SET TRUNCATE, the default) is one row. Laid out
//     from column 0, a tab to the next 8-column stop and each other
//     character as its symbol (`<ESC>`, Appendix A's), it is shifted left
//     by SHL's columns; if more remains than the screen's width, the row
//     shows width - 1 columns and the diamond. A symbol or tab that the
//     view's left edge cuts shows as blanks (L01's `    end` at SHL 24),
//     and so, by govax's choice, does one the diamond cuts.
//   - A wrapped line (SET NOTRUNCATE) is as many rows as it needs: the
//     first holds width columns, and each after it begins with the
//     diamond and a blank, then width - 2 more. A tab goes to the next
//     8-column stop of its own row, the diamond and blank counted (L02's
//     `◆ T10   end`), and no further than the row's end. A symbol may
//     break across rows (unconfirmed). SHL doesn't shift a wrapped line
//     (unconfirmed).
//   - A character is at the column of its first cell. The terminator is
//     after the last; past the last column, it is on the last column.
//     Under a shift, a character left of the view is in column 0.
//   - A form feed shows as SET TEXT PAGE's text (`<FF>` by default).

// cell is one column of the screen: the byte that draws it, whether that
// byte is from the VT100's special graphics set (the diamond, "`" there),
// and whether it is in reverse video.
type cell struct {
	ch  byte
	gfx bool
	rev bool
}

// blankCell is an empty column.
var blankCell = cell{ch: ' '}

// diamondCell is the diamond that marks a line's cut or wrapped part.
var diamondCell = cell{ch: '`', gfx: true}

// plain reports whether c is an empty column with no rendition, which an
// erase leaves.
func (c cell) plain() bool { return c == blankCell }

// blankCells is a row of n empty columns.
func blankCells(n int) []cell {
	row := make([]cell, n)
	for i := range row {
		row[i] = blankCell
	}

	return row
}

// rowCol is a place on a line's rows: a row of the line, from 0, and a
// column, from 0.
type rowCol struct{ row, col int }

// lineLayout is a line as the screen shows it: its rows, each width
// cells, and where each of its bytes is (at[i]), the terminator last
// (at[len(text)]).
type lineLayout struct {
	rows [][]cell
	at   []rowCol
}

// span is a part of a line's bytes, from up to, not including, to: the
// select range's part of a line.
type span struct{ from, to int }

// has reports whether byte i is in the span.
func (p span) has(i int) bool { return i >= p.from && i < p.to }

// glyph is how the screen shows byte c, which isn't a tab: itself if it
// is printable ASCII, or a Multinational graphic under SET TERMINAL
// EIGHTBIT; SET TEXT PAGE's text for a form feed; otherwise its symbol.
func (s *session) glyph(c byte) string {
	switch {
	case c >= ' ' && c < 0x7F:
		return string([]byte{c})
	case c == '\f':
		return s.symbols(s.set.TextPage, 0)
	case s.set.Terminal.EightBit && isMCSGraphic(c):
		return string([]byte{c})
	}

	return mcsSymbols[c]
}

// layoutLine lays out text at a screen width columns wide, sel being the
// select range's part of it and shift SHL's columns.
func (s *session) layoutLine(text string, width, shift int, sel span) lineLayout {
	if s.set.Truncate {
		return s.truncatedLine(text, width, shift, sel)
	}

	return s.wrappedLine(text, width, sel)
}

// truncatedLine is SET TRUNCATE's layout: one row.
func (s *session) truncatedLine(text string, width, shift int, sel span) lineLayout {
	// The line laid out whole from column 0, and where each byte's cells
	// begin and end.
	var full []cell

	start := make([]int, len(text)+1)
	end := make([]int, len(text))

	for i := 0; i < len(text); i++ {
		start[i] = len(full)
		rev := sel.has(i)

		if text[i] == '\t' {
			for n := tabStop - len(full)%tabStop; n > 0; n-- {
				full = append(full, cell{ch: ' ', rev: rev})
			}
		} else {
			for _, b := range []byte(s.glyph(text[i])) {
				full = append(full, cell{ch: b, rev: rev})
			}
		}

		end[i] = len(full)
	}

	start[len(text)] = len(full)

	// The view: columns shift to cut, then the diamond if the line goes
	// on past the screen.
	cut := shift + width
	cutAway := len(full)-shift > width

	if cutAway {
		cut = shift + width - 1
	}

	row := blankCells(width)
	diamondRev := false

	for i := 0; i < len(text); i++ {
		whole := start[i] >= shift && end[i] <= cut

		for c := max(start[i], shift); c < min(end[i], cut); c++ {
			if whole {
				row[c-shift] = full[c]
			} else {
				row[c-shift] = cell{ch: ' ', rev: full[c].rev}
			}
		}

		if sel.has(i) && end[i] > cut {
			diamondRev = true
		}
	}

	if cutAway {
		d := diamondCell
		d.rev = diamondRev
		row[width-1] = d
	}

	at := make([]rowCol, len(text)+1)
	for i, c := range start {
		at[i] = rowCol{0, max(0, min(c-shift, width-1))}
	}

	return lineLayout{rows: [][]cell{row}, at: at}
}

// wrappedLine is SET NOTRUNCATE's layout: as many rows as the line needs.
func (s *session) wrappedLine(text string, width int, sel span) lineLayout {
	// A wrapped row begins with the diamond and a blank, or less of that
	// at a screen too narrow for it, so that a column is left for text.
	lead := min(2, width-1)

	rows := [][]cell{blankCells(width)}
	col := 0

	newRow := func() {
		row := blankCells(width)
		if lead > 0 {
			row[0] = diamondCell
		}

		rows = append(rows, row)
		col = lead
	}

	put := func(c cell) {
		if col >= width {
			newRow()
		}

		rows[len(rows)-1][col] = c
		col++
	}

	at := make([]rowCol, len(text)+1)

	for i := 0; i < len(text); i++ {
		if col >= width {
			newRow()
		}

		at[i] = rowCol{len(rows) - 1, col}
		rev := sel.has(i)

		if text[i] == '\t' {
			stop := min(width, (col/tabStop+1)*tabStop)
			for col < stop {
				put(cell{ch: ' ', rev: rev})
			}

			continue
		}

		for _, b := range []byte(s.glyph(text[i])) {
			put(cell{ch: b, rev: rev})
		}
	}

	at[len(text)] = rowCol{len(rows) - 1, min(col, width-1)}

	return lineLayout{rows: rows, at: at}
}

// endLayout is the buffer's end as the screen shows it: SET TEXT END's
// text ("[EOB]"), cut at the width, never shifted (L01) or reversed.
func (s *session) endLayout(width int) lineLayout {
	row := blankCells(width)

	for i, b := range []byte(s.symbols(s.set.TextEnd, 0)) {
		if i >= width {
			break
		}

		row[i] = cell{ch: b}
	}

	return lineLayout{rows: [][]cell{row}, at: []rowCol{{0, 0}}}
}
