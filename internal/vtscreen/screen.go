package vtscreen

import (
	"strings"
)

// Attr is a character's graphic rendition, as SGR sets it. A VT100 with
// the advanced video option can show any combination.
type Attr uint8

// The renditions SGR selects (the VT100 User Guide, chapter 3, "SGR -
// Select Graphic Rendition"): 1, 4, 5, and 7.
const (
	Bold Attr = 1 << iota
	Underline
	Blink
	Reverse
)

// LineSize is a line's size, as DECDWL, DECDHL, and DECSWL set it.
type LineSize uint8

const (
	SingleWidth        LineSize = iota // the default, DECSWL (ESC # 5)
	DoubleWidth                        // DECDWL (ESC # 6)
	DoubleHeightTop                    // DECDHL's top half (ESC # 3)
	DoubleHeightBottom                 // DECDHL's bottom half (ESC # 4)
)

// A Cell is one character position: the character shown there and its
// rendition. A blank cell holds a space.
type Cell struct {
	Rune rune
	Attr Attr
}

// blank is an erased cell. The VT100 erases to spaces with no rendition
// (X3.64's erasure mode, ERM, is permanently set).
var blank = Cell{Rune: ' '}

// Modes are the screen's modes that SM, RM, and the keypad sequences set
// (the guide's "Modes", and table 3-1). Each field is true when the mode
// is set.
type Modes struct {
	ANSI              bool // DECANM: ANSI mode; false is VT52 mode
	CursorKeys        bool // DECCKM: the cursor keys send application codes
	KeypadApplication bool // DECKPAM: the keypad sends application codes; false is DECKPNM
	Columns132        bool // DECCOLM: 132 columns
	SmoothScroll      bool // DECSCLM: smooth scrolling (noted only)
	ReverseScreen     bool // DECSCNM: dark characters on a light screen
	Origin            bool // DECOM: lines counted from the top margin
	Autowrap          bool // DECAWM: a character past the right margin goes to the next line
	AutoRepeat        bool // DECARM: keys repeat (noted only)
	Interlace         bool // DECINLM: interlaced video (noted only)
	NewLine           bool // LNM: LF also returns the carriage, RETURN sends CR LF
}

// powerUpModes are the modes after power-up and RIS. Those saved in
// SET-UP (ANSI, columns, scrolling, screen, wraparound, auto repeat,
// interlace, new line) are a VMS user's usual choices; the guide leaves
// them to the operator.
var powerUpModes = Modes{
	ANSI:       true,
	Autowrap:   true,
	AutoRepeat: true,
}

// cursorState is what DECSC saves and DECRC restores: "the cursor
// position, graphic rendition, and character set".
type cursorState struct {
	row, col int        // 0-based, absolute
	attr     Attr       // the rendition given to characters written
	g        [2]Charset // the sets designated as G0 and G1
	shift    int        // 0 when G0 is in use (SI), 1 for G1 (SO)
}

// A Screen is a VT100's screen and the state behind it. Its zero value is
// not usable; make one with New. A Screen is not safe for use by several
// goroutines at once.
type Screen struct {
	cols, rows  int // the screen's size now
	initialCols int // the size New gave, which RIS goes back to

	grid [][]Cell   // grid[row][col]; each row has cols cells
	size []LineSize // each row's line size

	cur         cursorState
	pendingWrap bool         // a character was written in the last column (autowrap)
	saved       *cursorState // DECSC's, nil before the first

	top, bottom int    // the scrolling region, 0-based and inclusive
	tabs        []bool // tabs[col] says a tab stop is set there

	modes   Modes
	leds    [4]bool // DECLL's L1 to L4
	bells   int     // BELs received
	replies []byte  // answers not yet collected (TakeReplies)

	p parser // the state of a sequence being read (parse.go)
}

// New returns a screen of columns by rows in the VT100's power-up state:
// blank, the cursor home, the scrolling region the whole screen, a tab
// stop every eight columns, and the modes of powerUpModes. A VT100 has 24
// rows and 80 or 132 columns; tests may use any size of at least 2 by 2.
func New(columns, rows int) *Screen {
	columns = max(columns, 2)
	rows = max(rows, 2)

	s := &Screen{initialCols: columns, rows: rows}
	s.reset()

	return s
}

// reset puts the screen in its power-up state (New, RIS, DECTST).
func (s *Screen) reset() {
	s.modes = powerUpModes
	s.modes.Columns132 = s.initialCols == 132
	s.setColumns(s.initialCols)

	s.cur = cursorState{}
	s.saved = nil
	s.leds = [4]bool{}

	s.tabs = make([]bool, max(s.initialCols, 132))
	for c := 8; c < len(s.tabs); c += 8 {
		s.tabs[c] = true
	}
}

// setColumns makes the screen columns wide and clears it: the margins
// are the whole screen again and the cursor goes home.
func (s *Screen) setColumns(columns int) {
	s.cols = columns
	s.grid = make([][]Cell, s.rows)
	s.size = make([]LineSize, s.rows)

	for r := range s.grid {
		s.grid[r] = blankRow(columns)
	}

	if len(s.tabs) < columns {
		s.tabs = append(s.tabs, make([]bool, columns-len(s.tabs))...)
	}

	s.top, s.bottom = 0, s.rows-1
	s.cur.row, s.cur.col = 0, 0
	s.pendingWrap = false
}

// Resize makes the screen columns by rows, as a terminal emulator's
// window does when it is made larger or smaller (a VT100 can't be: a
// script's SET SIZE). What fits stays where it is, the rest is lost, and
// new cells are blank. The scrolling region becomes the whole screen,
// the cursor and DECSC's saved cursor are kept inside it (the cursor
// within its line's width, if the line is doubled), and RIS goes back to
// this size. DECCOLM's mode says whether the width is 132.
func (s *Screen) Resize(columns, rows int) {
	columns = max(columns, 2)
	rows = max(rows, 2)

	grid := make([][]Cell, rows)
	size := make([]LineSize, rows)

	for r := range grid {
		grid[r] = blankRow(columns)

		if r < s.rows {
			copy(grid[r], s.grid[r])
			size[r] = s.size[r]
		}
	}

	s.grid, s.size = grid, size
	s.cols, s.rows, s.initialCols = columns, rows, columns
	s.modes.Columns132 = columns == 132

	if len(s.tabs) < columns {
		s.tabs = append(s.tabs, make([]bool, columns-len(s.tabs))...)
	}

	s.top, s.bottom = 0, rows-1
	s.cur.row = min(s.cur.row, rows-1)
	s.cur.col = min(s.cur.col, columns-1)
	s.fitColumn() // a doubled line holds half the new width
	s.pendingWrap = false

	if s.saved != nil {
		s.saved.row = min(s.saved.row, rows-1)
		s.saved.col = min(s.saved.col, columns-1)
	}
}

// blankRow is a row of n blank cells.
func blankRow(n int) []Cell {
	row := make([]Cell, n)
	for i := range row {
		row[i] = blank
	}

	return row
}

// Write takes bytes the host sent. It always takes all of p and never
// fails; it is an io.Writer so output can be copied to it.
func (s *Screen) Write(p []byte) (int, error) {
	for _, b := range p {
		s.put(b)
	}

	return len(p), nil
}

// TakeReplies returns the answers the screen has made to the host's
// questions (DA, DSR, and the rest) since the last call, and forgets them.
func (s *Screen) TakeReplies() []byte {
	r := s.replies
	s.replies = nil

	return r
}

// reply keeps an answer for TakeReplies.
func (s *Screen) reply(text string) { s.replies = append(s.replies, text...) }

// Size is the screen's size now: columns (80 or 132 on a VT100, as
// DECCOLM sets it) and rows.
func (s *Screen) Size() (columns, rows int) { return s.cols, s.rows }

// Cursor is the cursor's position: its line and column, counted from 1
// at the screen's top left whatever the origin mode.
func (s *Screen) Cursor() (row, col int) { return s.cur.row + 1, s.cur.col + 1 }

// Modes are the screen's modes now.
func (s *Screen) Modes() Modes { return s.modes }

// Margins are the scrolling region's top and bottom lines, counted from 1.
func (s *Screen) Margins() (top, bottom int) { return s.top + 1, s.bottom + 1 }

// LEDs are the programmable LEDs L1 to L4, as DECLL has set them.
func (s *Screen) LEDs() [4]bool { return s.leds }

// Bells is the number of BEL characters received.
func (s *Screen) Bells() int { return s.bells }

// LineSize is the size of line row (counted from 1).
func (s *Screen) LineSize(row int) LineSize {
	if row < 1 || row > s.rows {
		return SingleWidth
	}

	return s.size[row-1]
}

// Cell is the cell at line row, column col (counted from 1). A position
// off the screen, or past a double-width line's half, is a blank.
func (s *Screen) Cell(row, col int) Cell {
	if row < 1 || row > s.rows || col < 1 || col > s.width(row-1) {
		return blank
	}

	return s.grid[row-1][col-1]
}

// Row is the text of line row (counted from 1), with its trailing blanks:
// as many characters as the line holds (half the columns for a
// double-width or double-height line).
func (s *Screen) Row(row int) string {
	if row < 1 || row > s.rows {
		return ""
	}

	var sb strings.Builder

	for _, c := range s.grid[row-1][:s.width(row-1)] {
		sb.WriteRune(c.Rune)
	}

	return sb.String()
}

// Text is the whole screen's text: each line without its trailing blanks,
// the lines joined by newlines.
func (s *Screen) Text() string {
	lines := make([]string, s.rows)
	for r := range lines {
		lines[r] = strings.TrimRight(s.Row(r+1), " ")
	}

	return strings.Join(lines, "\n")
}

// Contains reports whether text is on the screen, within one line.
func (s *Screen) Contains(text string) bool {
	for r := 1; r <= s.rows; r++ {
		if strings.Contains(s.Row(r), text) {
			return true
		}
	}

	return false
}

// width is how many characters row (0-based) holds: half the columns
// for a double-width or double-height line.
func (s *Screen) width(row int) int {
	if s.size[row] != SingleWidth {
		return s.cols / 2
	}

	return s.cols
}

// --- Writing characters ---

// print puts a character at the cursor with the current rendition, and
// moves the cursor on. In the last column of a line the cursor stays,
// with a wrap pending when autowrap is set: the next character goes to
// the start of the next line (scrolling if need be), as the guide's
// WRAPAROUND says of the 81st character. With autowrap reset, each
// character past the last replaces the one there.
func (s *Screen) print(r rune) {
	if s.pendingWrap && s.modes.Autowrap {
		s.cur.col = 0
		s.index()
	}

	s.pendingWrap = false

	w := s.width(s.cur.row)
	s.cur.col = min(s.cur.col, w-1)
	s.grid[s.cur.row][s.cur.col] = Cell{Rune: r, Attr: s.cur.attr}

	if s.cur.col == w-1 {
		s.pendingWrap = s.modes.Autowrap
	} else {
		s.cur.col++
	}
}

// --- Moving the cursor ---

// moved notes that the cursor moved by other means than writing: a wrap
// pending no longer is.
func (s *Screen) moved() { s.pendingWrap = false }

// fitColumn keeps the cursor within its line after a move up or down:
// on a double-width or double-height line, a cursor past the line's right
// margin goes to the margin, as DECDWL moves it.
func (s *Screen) fitColumn() { s.cur.col = min(s.cur.col, s.width(s.cur.row)-1) }

// index moves the cursor down a line, scrolling the region up when the
// cursor is on its bottom margin (IND, and LF). Below the region, on the
// last line, it stays where it is.
func (s *Screen) index() {
	s.moved()

	switch {
	case s.cur.row == s.bottom:
		s.scrollUp()
	case s.cur.row < s.rows-1:
		s.cur.row++
	}

	s.fitColumn()
}

// reverseIndex moves the cursor up a line, scrolling the region down when
// the cursor is on its top margin (RI).
func (s *Screen) reverseIndex() {
	s.moved()

	switch {
	case s.cur.row == s.top:
		s.scrollDown()
	case s.cur.row > 0:
		s.cur.row--
	}

	s.fitColumn()
}

// lineFeed is LF (and VT and FF): an index, and with new line mode a
// carriage return as well.
func (s *Screen) lineFeed() {
	s.index()

	if s.modes.NewLine {
		s.cur.col = 0
	}
}

// carriageReturn is CR: the cursor to the start of its line.
func (s *Screen) carriageReturn() {
	s.moved()
	s.cur.col = 0
}

// backspace is BS: the cursor one left, unless it is at the left margin.
func (s *Screen) backspace() {
	s.moved()
	s.cur.col = max(min(s.cur.col, s.width(s.cur.row)-1)-1, 0)
}

// tab is HT: the cursor to the next tab stop, or to the right margin if
// there is none.
func (s *Screen) tab() {
	s.moved()

	w := s.width(s.cur.row)
	for c := s.cur.col + 1; c < w; c++ {
		if s.tabs[c] {
			s.cur.col = c

			return
		}
	}

	s.cur.col = w - 1
}

// up is CUU: n lines up, stopping at the top margin, or at the top line
// for a cursor already above the region.
func (s *Screen) up(n int) {
	s.moved()

	limit := s.top
	if s.cur.row < s.top {
		limit = 0
	}

	s.cur.row = max(s.cur.row-n, limit)
	s.fitColumn()
}

// down is CUD: n lines down, stopping at the bottom margin, or at the
// last line for a cursor already below the region.
func (s *Screen) down(n int) {
	s.moved()

	limit := s.bottom
	if s.cur.row > s.bottom {
		limit = s.rows - 1
	}

	s.cur.row = min(s.cur.row+n, limit)
	s.fitColumn()
}

// forward is CUF: n columns right, stopping at the right margin.
func (s *Screen) forward(n int) {
	s.moved()
	s.cur.col = min(s.cur.col+n, s.width(s.cur.row)-1)
}

// backward is CUB: n columns left, stopping at the left margin.
func (s *Screen) backward(n int) {
	s.moved()
	s.cur.col = max(min(s.cur.col, s.width(s.cur.row)-1)-n, 0)
}

// position is CUP and HVP: line and column counted from 1, relative to
// the top margin in origin mode, where the cursor can't leave the
// region.
func (s *Screen) position(line, col int) {
	s.moved()

	row := line - 1
	if s.modes.Origin {
		row = min(max(row+s.top, s.top), s.bottom)
	} else {
		row = min(max(row, 0), s.rows-1)
	}

	s.cur.row = row
	s.cur.col = min(max(col-1, 0), s.width(row)-1)
}

// home puts the cursor at line 1, column 1, as origin mode counts them.
func (s *Screen) home() { s.position(1, 1) }

// --- Scrolling and erasing ---

// scrollUp moves the region's lines up one, the top one lost and a blank
// line at the bottom.
func (s *Screen) scrollUp() {
	copy(s.grid[s.top:s.bottom], s.grid[s.top+1:s.bottom+1])
	copy(s.size[s.top:s.bottom], s.size[s.top+1:s.bottom+1])
	s.grid[s.bottom] = blankRow(s.cols)
	s.size[s.bottom] = SingleWidth
}

// scrollDown moves the region's lines down one, the bottom one lost and
// a blank line at the top.
func (s *Screen) scrollDown() {
	copy(s.grid[s.top+1:s.bottom+1], s.grid[s.top:s.bottom])
	copy(s.size[s.top+1:s.bottom+1], s.size[s.top:s.bottom])
	s.grid[s.top] = blankRow(s.cols)
	s.size[s.top] = SingleWidth
}

// eraseCells blanks row's cells from column from to column to, both
// 0-based and inclusive.
func (s *Screen) eraseCells(row, from, to int) {
	for c := max(from, 0); c <= min(to, s.cols-1); c++ {
		s.grid[row][c] = blank
	}
}

// eraseLine blanks a whole line and makes it single width, as ED does
// with "any complete line erased".
func (s *Screen) eraseLine(row int) {
	s.grid[row] = blankRow(s.cols)
	s.size[row] = SingleWidth
}

// eraseInDisplay is ED: 0 from the cursor to the end of the screen, 1
// from the start of the screen to the cursor, 2 the whole screen; the
// cursor doesn't move.
func (s *Screen) eraseInDisplay(mode int) {
	switch mode {
	case 0:
		s.eraseCells(s.cur.row, s.cur.col, s.cols-1)

		for r := s.cur.row + 1; r < s.rows; r++ {
			s.eraseLine(r)
		}
	case 1:
		for r := range s.cur.row {
			s.eraseLine(r)
		}

		s.eraseCells(s.cur.row, 0, s.cur.col)
	case 2:
		for r := range s.rows {
			s.eraseLine(r)
		}
	}
}

// eraseInLine is EL: 0 from the cursor to the end of the line, 1 from
// the start of the line to the cursor, 2 the whole line.
func (s *Screen) eraseInLine(mode int) {
	switch mode {
	case 0:
		s.eraseCells(s.cur.row, s.cur.col, s.cols-1)
	case 1:
		s.eraseCells(s.cur.row, 0, s.cur.col)
	case 2:
		s.eraseCells(s.cur.row, 0, s.cols-1)
	}
}

// setMargins is DECSTBM: the scrolling region from line top to line
// bottom (counted from 1; 0 for the defaults, the whole screen). The top
// must be above the bottom, or the sequence is ignored. The cursor goes
// home.
func (s *Screen) setMargins(top, bottom int) {
	if top == 0 {
		top = 1
	}

	if bottom == 0 || bottom > s.rows {
		bottom = s.rows
	}

	if top >= bottom {
		return
	}

	s.top, s.bottom = top-1, bottom-1
	s.home()
}

// setLineSize makes the cursor's line size. A line made double width or
// double height loses the characters past its new width, and the cursor
// stays over its character unless that is past the right margin.
func (s *Screen) setLineSize(size LineSize) {
	row := s.cur.row
	s.size[row] = size

	if size != SingleWidth {
		s.eraseCells(row, s.cols/2, s.cols-1)
	}

	s.cur.col = min(s.cur.col, s.width(row)-1)
	s.moved()
}

// alignment is DECALN: the whole screen filled with "E".
func (s *Screen) alignment() {
	for r := range s.rows {
		for c := range s.cols {
			s.grid[r][c] = Cell{Rune: 'E'}
		}
	}
}

// --- Saving the cursor ---

// saveCursor is DECSC.
func (s *Screen) saveCursor() {
	saved := s.cur
	s.saved = &saved
}

// restoreCursor is DECRC. With nothing saved, the cursor goes home with
// the power-up rendition and character sets.
func (s *Screen) restoreCursor() {
	s.moved()

	if s.saved == nil {
		s.cur = cursorState{}

		return
	}

	s.cur = *s.saved
	s.cur.row = min(s.cur.row, s.rows-1)
	s.cur.col = min(s.cur.col, s.width(s.cur.row)-1)
}
