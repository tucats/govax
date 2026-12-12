package edt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/edt/buffer"
	"github.com/tucats/govax/internal/vtscreen"
)

// The screen manager's tests (docs/planning/PHASE-169 - EDT screen.md,
// subtask 4). The expected rows and windows are worked by hand from the
// probe's run (testdata/edt169's captures, as the phase doc reads them),
// never copied from govax. Every draw is also checked against the frame
// painted afresh on a screen of its own (checkDrawn), at 80 × 24, 132 ×
// 50, and 100 × 30.

// vtTerminal is a Terminal whose output goes to a vtscreen of its size.
type vtTerminal struct {
	vt            *vtscreen.Screen
	width, height int
	out           strings.Builder
}

func newVTTerminal(width, height int) *vtTerminal {
	return &vtTerminal{vt: vtscreen.New(width, height), width: width, height: height}
}

func (v *vtTerminal) ReadLine(string) Input { return Input{Kind: InputStopped} }
func (v *vtTerminal) Interactive() bool     { return true }
func (v *vtTerminal) Size() (int, int)      { return v.width, v.height }

func (v *vtTerminal) Write(text string) {
	v.out.WriteString(text)
	_, _ = v.vt.Write([]byte(text))
}

// The probe's files (testdata/edt169's README).
var (
	shortLines = []string{"Alpha line one", "Bravo", "Charlie line three is the longest", "Delta", "", "Echo final line"}

	// ruler is the probe's ruler, its tenth columns lettered.
	ruler = func() string {
		var sb strings.Builder
		for i := range 25 {
			sb.WriteString("123456789" + string(rune('A'+i)))
		}

		return sb.String()
	}()

	tabLine  = "T0\tT1\tT2\tT3\tT4\tT5\tT6\tT7\tT8\tT9\tT10\tend"
	codeLine = "Esc\x1bff\fe8\xfcdel\x7fend"

	longFile = []string{
		"Short line one", ruler[:79], ruler[:80], ruler[:81], ruler[:100], ruler[:170],
		tabLine, codeLine, ruler[:250], ruler[:158], ruler[:159], "", "Last short line",
	}
)

// numLines is NUM.TXT: 60 lines, each seventh short.
func numLines() []string {
	var lines []string

	for i := 1; i <= 60; i++ {
		if i%7 == 0 {
			lines = append(lines, fmt.Sprintf("Line %02d", i))
		} else {
			lines = append(lines, fmt.Sprintf("Line %02d of NUM.TXT, a numbered line", i))
		}
	}

	return lines
}

// screenSession is a session over lines at a terminal width by height,
// with its screen manager in the window, as CHANGE leaves it, the cursor
// at the first line.
func screenSession(t *testing.T, lines []string, width, height int) (*session, *screen, *vtTerminal) {
	t.Helper()

	term := newVTTerminal(width, height)
	s := &session{term: term, buffers: buffer.NewSet(), set: defaultSettings(width, height), startScreen: width}

	main := s.buffers.Current()
	for i, text := range lines {
		main.Append(buffer.Line{Num: buffer.Whole(i + 1), Text: text})
	}

	sc := newScreen(s)
	sc.view(main)
	sc.center()
	sc.enter(false)
	term.out.Reset()

	s.scr = sc

	return s, sc, term
}

// run runs a nokeypad command line on s, the window settled after each
// command, and draws the screen, checking it.
func run(t *testing.T, s *session, sc *screen, term *vtTerminal, cmds string) {
	t.Helper()

	if err := s.nkLine(cmds); err != nil {
		t.Fatalf("%s: %s", cmds, err.msg)
	}

	drawn(t, sc, term, screenText{})
}

// drawn draws the screen and checks it (checkDrawn).
func drawn(t *testing.T, sc *screen, term *vtTerminal, text screenText) {
	t.Helper()

	sc.draw(text, false)
	checkDrawn(t, sc, term, text)
}

// checkDrawn checks that the terminal's screen is the frame, painted
// afresh on a screen of its own: each row's characters and reverse
// video, and the cursor.
func checkDrawn(t *testing.T, sc *screen, term *vtTerminal, text screenText) {
	t.Helper()

	rows, cursor := sc.frame(text)
	want := paint(sc.cols, len(rows), rows, cursor)

	if c, r := term.vt.Size(); c != sc.cols || r != sc.rows {
		t.Fatalf("terminal %d x %d, screen %d x %d", c, r, sc.cols, sc.rows)
	}

	for r := 1; r <= sc.rows; r++ {
		if got, w := term.vt.Row(r), want.Row(r); got != w {
			t.Errorf("row %d:\n got %q\nwant %q", r, strings.TrimRight(got, " "), strings.TrimRight(w, " "))
		}

		for c := 1; c <= sc.cols; c++ {
			if got, w := term.vt.Cell(r, c).Attr, want.Cell(r, c).Attr; got != w {
				t.Errorf("row %d column %d: rendition %v, want %v", r, c, got, w)

				break
			}
		}
	}

	if gr, gc := term.vt.Cursor(); gr != cursor.row+1 || gc != cursor.col+1 {
		t.Errorf("cursor %d,%d, want %d,%d", gr, gc, cursor.row+1, cursor.col+1)
	}

	if top, bottom := term.vt.Margins(); sc.region != 0 && (top != 1 || bottom != sc.region) {
		t.Errorf("region %d-%d, want 1-%d", top, bottom, sc.region)
	}
}

// paint is rows painted on a fresh screen, one cell at a time.
func paint(cols, height int, rows [][]cell, cursor rowCol) *vtscreen.Screen {
	vt := vtscreen.New(cols, height)

	var out strings.Builder

	out.WriteString("\x1b)0")

	for r, row := range rows {
		for c, x := range row {
			out.WriteString(at(r, c))

			if x.rev {
				out.WriteString("\x1b[7m")
			} else {
				out.WriteString("\x1b[m")
			}

			if x.gfx {
				out.WriteString("\x0e" + string([]byte{x.ch}) + "\x0f")
			} else {
				out.WriteByte(x.ch)
			}
		}
	}

	out.WriteString(at(cursor.row, cursor.col))
	_, _ = vt.Write([]byte(out.String()))

	return vt
}

// rowText is a frame row as text: the diamond as ◆, trailing blanks off.
func rowText(row []cell) string {
	var sb strings.Builder

	for _, c := range row {
		switch {
		case c.gfx:
			sb.WriteRune('◆')
		case c.ch >= 0x80:
			sb.WriteRune(rune(c.ch))
		default:
			sb.WriteByte(c.ch)
		}
	}

	return strings.TrimRight(sb.String(), " ")
}

// windowText is the window's rows as text, from its top, the cursor's
// row and column after them, from 1.
func windowText(sc *screen) []string {
	rows, cursor := sc.frame(screenText{})

	var out []string

	for r := range sc.lines() {
		out = append(out, rowText(rows[r]))
	}

	return append(out, fmt.Sprintf("cursor %d,%d", cursor.row+1, cursor.col+1))
}

// TestTruncatedLines is L01's first screen: the diamond at 81 characters
// and more, 80 shown whole, the tab line's diamond after T9, the codes'
// symbols, and the cursor clamped at the last column.
func TestTruncatedLines(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, longFile, 80, 24)
	drawn(t, sc, term, screenText{})

	got := windowText(sc)
	want := []string{
		"Short line one", ruler[:79], ruler[:80], ruler[:79] + "◆", ruler[:79] + "◆", ruler[:79] + "◆",
		"T0      T1      T2      T3      T4      T5      T6      T7      T8      T9     ◆",
		"Esc<ESC>ff<FF>e8<u\">del<DEL>end", ruler[:79] + "◆", ruler[:79] + "◆", ruler[:79] + "◆",
		"", "Last short line", "[EOB]",
	}

	for i, w := range want {
		if got[i] != w {
			t.Errorf("row %d %q, want %q", i+1, got[i], w)
		}
	}

	// The cursor: on the 81-character line's 80th and 81st characters
	// and its terminator, all on the last column; on the tab after T0 at
	// its first column; on <ESC> at its first.
	for _, c := range []struct {
		cmds     string
		row, col int
	}{
		{"BR 3L 79C", 4, 80}, {"C", 4, 80}, {"C", 4, 80}, {"BR 6L 2C", 7, 3}, {"BR 7L 3C", 8, 4}, {"C", 8, 9},
	} {
		run(t, s, sc, term, c.cmds)

		if r, col := term.vt.Cursor(); r != c.row || col != c.col {
			t.Errorf("%s: cursor %d,%d, want %d,%d", c.cmds, r, col, c.row, c.col)
		}
	}

	// SET TERMINAL EIGHTBIT shows 252 as itself.
	s.set.Terminal.EightBit = true
	drawn(t, sc, term, screenText{})

	if got := windowText(sc)[7]; got != "Esc<ESC>ff<FF>e8üdel<DEL>end" {
		t.Errorf("under EIGHTBIT %q", got)
	}
}

// TestShiftedLines is L01's SHL and SHR: the view 24 columns on, a
// symbol the edge cuts blank, [EOB] not shifted, and SHR stopping at 0.
func TestShiftedLines(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, longFile, 80, 24)
	drawn(t, sc, term, screenText{})

	sc.shiftBy(8)
	sc.shiftBy(16)
	drawn(t, sc, term, screenText{})

	got := windowText(sc)
	want := map[int]string{
		0:  "",
		1:  ruler[24:79],
		5:  ruler[24:103] + "◆",
		6:  "T3      T4      T5      T6      T7      T8      T9      T10     end",
		7:  "    end",
		13: "[EOB]",
	}

	for i, w := range want {
		if got[i] != w {
			t.Errorf("row %d %q, want %q", i+1, got[i], w)
		}
	}

	if got[len(got)-1] != "cursor 1,1" {
		t.Errorf("%s, want the cursor left of the view in column 1", got[len(got)-1])
	}

	sc.shiftBy(-8)
	run(t, s, sc, term, "4L EL")

	if r, c := term.vt.Cursor(); r != 5 || c != 80 {
		t.Errorf("EL at SHL 16: cursor %d,%d, want 5,80", r, c)
	}

	sc.shiftBy(-40)

	if sc.shift != 0 {
		t.Errorf("shift %d after 5SHR, want 0", sc.shift)
	}

	drawn(t, sc, term, screenText{})
}

// TestWrappedLines is L02's SET NOTRUNCATE: 81 characters on two rows,
// the second "◆ 1"; 158 on two, 159 on three; the tab line's second row
// with its tab at its own row's stop; the cursor on a wrapped part.
func TestWrappedLines(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, longFile, 80, 24)
	s.set.Truncate = false
	sc.center()
	drawn(t, sc, term, screenText{})

	got := windowText(sc)
	want := []string{
		"Short line one", ruler[:79], ruler[:80], ruler[:80], "◆ 1", ruler[:80], "◆ " + ruler[80:100],
		ruler[:80], "◆ " + ruler[80:158], "◆ " + ruler[158:170],
		"T0      T1      T2      T3      T4      T5      T6      T7      T8      T9",
		"◆ T10   end", "Esc<ESC>ff<FF>e8<u\">del<DEL>end",
		ruler[:80], "◆ " + ruler[80:158], "◆ " + ruler[158:236], "◆ " + ruler[236:250],
		ruler[:80], "◆ " + ruler[80:158], ruler[:80], "◆ " + ruler[80:158], "◆ " + ruler[158:159],
	}

	for i, w := range want {
		if got[i] != w {
			t.Errorf("row %d %q, want %q", i+1, got[i], w)
		}
	}

	// The cursor on the 81st character of line 4 is on its second row,
	// after the diamond and blank; the 158-character line's terminator
	// on its second row's last column.
	run(t, s, sc, term, "3L 80C")

	if r, c := term.vt.Cursor(); r != 5 || c != 3 {
		t.Errorf("cursor %d,%d, want 5,3", r, c)
	}

	if n := sc.rowsOf(9); n != 2 {
		t.Errorf("158 characters take %d rows, want 2", n)
	}

	lay := s.layoutLine(ruler[:158], 80, 0, span{})
	if at := lay.at[158]; at != (rowCol{1, 79}) {
		t.Errorf("the terminator of 158 at %v, want row 1, column 79", at)
	}
}

// TestSelectedText is R01: the characters from the mark to the cursor in
// reverse video, never a terminator, an empty line, or [EOB]; and past
// the last column, through the diamond.
func TestSelectedText(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, shortLines, 80, 24)
	run(t, s, sc, term, "SEL 2L EL")

	rows, _ := sc.frame(screenText{})

	runs := func(row []cell) string {
		var sb strings.Builder

		for c := 0; c < len(row); c++ {
			if !row[c].rev {
				continue
			}

			start := c
			for c < len(row) && row[c].rev {
				c++
			}

			fmt.Fprintf(&sb, "%d-%d ", start+1, c)
		}

		return strings.TrimSpace(sb.String())
	}

	for r, want := range []string{"1-14", "1-5", "1-33", "", ""} {
		if got := runs(rows[r]); got != want {
			t.Errorf("row %d reversed %q, want %q", r+1, got, want)
		}
	}

	run(t, s, sc, term, "-2C")

	if got := runs(sc.mustFrame()[2]); got != "1-31" {
		t.Errorf("after -2C row 3 reversed %q, want 1-31", got)
	}

	// Past the last column (LONG.TXT's 100-character line from column
	// 70): the diamond reversed too.
	s, sc, term = screenSession(t, longFile, 80, 24)
	run(t, s, sc, term, "4L 70C SEL 20C")

	if got := runs(sc.mustFrame()[4]); got != "71-80" {
		t.Errorf("past the edge reversed %q, want 71-80", got)
	}
}

// mustFrame is the frame's rows.
func (sc *screen) mustFrame() [][]cell {
	rows, _ := sc.frame(screenText{})

	return rows
}

// TestWindowRules is W02, W04, W06, and W07 on NUM.TXT at 7:14: where
// CHANGE puts the cursor, scrolling at SET CURSOR's lines, the limits,
// SET CURSOR's other lines, and TOP with its hold.
func TestWindowRules(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, numLines(), 80, 24)

	// checkTop checks the window's top line and the cursor's row, both
	// from 1.
	checkTop := func(what string, top, row int) {
		t.Helper()

		cur, _ := sc.cursorAt()
		if got := sc.topRow().line + 1; got != top {
			t.Errorf("%s: top line %d, want %d", what, got, top)
		}

		if got := sc.dist(sc.topRow(), cur, 100) + 1; got != row {
			t.Errorf("%s: cursor on row %d, want %d", what, got, row)
		}
	}

	change := func(line int) {
		s.buffers.Current().SetCurrent(line - 1)
		s.nk.col = 0
		sc.center()
		drawn(t, sc, term, screenText{})
	}

	change(30)
	checkTop("CHANGE at 30", 23, 8)

	change(12)
	checkTop("CHANGE at 12", 5, 8)

	change(58)
	checkTop("CHANGE at 58", 40, 19)

	change(1)
	checkTop("CHANGE at 1", 1, 1)

	for i, want := range []struct{ top, row int }{{1, 15}, {2, 15}} {
		run(t, s, sc, term, map[int]string{0: "14L", 1: "L"}[i])
		checkTop("down", want.top, want.row)
	}

	run(t, s, sc, term, "20L")
	checkTop("20L", 22, 15)

	run(t, s, sc, term, "-10L")
	checkTop("-10L", 19, 8)

	run(t, s, sc, term, "ER")
	checkTop("ER", 40, 22)

	run(t, s, sc, term, "BR")
	checkTop("BR", 1, 1)

	// SET CURSOR 1:20 stops the cursor on rows 2 and 21; 0:21 on 1 and 22.
	s.set.CursorTop, s.set.CursorBottom = 1, 20
	run(t, s, sc, term, "25L")
	checkTop("25L at 1:20", 6, 21)

	run(t, s, sc, term, "-10L")
	checkTop("-10L at 1:20", 6, 11)

	run(t, s, sc, term, "-10L")
	checkTop("-10L again at 1:20", 5, 2)

	s.set.CursorTop, s.set.CursorBottom = 0, 21
	run(t, s, sc, term, "30L")
	checkTop("30L at 0:21", 15, 22)

	// TOP (the verb is subtask 5's): the line to the top when the
	// window stays full.
	top := func(cmds string) {
		run(t, s, sc, term, cmds)
		sc.topLine()
		drawn(t, sc, term, screenText{})
	}

	s.set.CursorTop, s.set.CursorBottom = 7, 14
	top("BR 10L")
	checkTop("10L TOP", 11, 1)

	// The hold: moves within the window don't scroll it up.
	run(t, s, sc, term, "L")
	checkTop("L after TOP", 11, 2)

	run(t, s, sc, term, "5L")
	checkTop("5L after TOP", 11, 7)

	run(t, s, sc, term, "-3L")
	checkTop("-3L after TOP", 11, 4)

	// Past the bottom row it scrolls as usual, and the hold is over.
	run(t, s, sc, term, "13L")
	checkTop("13L after TOP", 13, 15)

	run(t, s, sc, term, "-L")
	checkTop("-L after the hold", 13, 14)

	// Line 40 goes to the top, with [EOB] on row 22; line 41 doesn't
	// move, the window as the move left it (W07's BR 40L TOP).
	top("BR 39L")
	checkTop("TOP at 40", 40, 1)

	top("BR 40L")
	checkTop("TOP at 41 does nothing", 27, 15)

	top("BR 45L 5C")
	checkTop("TOP at 46 does nothing", 32, 15)

	top("ER")
	checkTop("TOP at [EOB] does nothing", 40, 22)

	// Under SET LINES 5 (SET CURSOR pulled in to 4:4): TOP takes line 57
	// and not 58; back at 22 lines, [EOB] is on the window's last row.
	s.set.Lines, s.set.CursorTop, s.set.CursorBottom = 5, 4, 4
	sc.settle()
	drawn(t, sc, term, screenText{})
	checkTop("SET LINES 5", 57, 5)

	top("BR 3L")
	checkTop("TOP at 4 under 5 lines", 4, 1)

	top("BR 56L")
	checkTop("TOP at 57 under 5 lines", 57, 1)

	top("BR 57L")
	checkTop("TOP at 58 under 5 lines does nothing", 54, 5)

	s.set.Lines = 22
	sc.settle()
	drawn(t, sc, term, screenText{})
	checkTop("SET LINES 22", 40, 19)
}

// TestWindowLines is W06's SET LINES: the window and region shrink, the
// rows below are cleared, and a larger window again keeps [EOB] on its
// last row.
func TestWindowLines(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, numLines(), 80, 24)
	run(t, s, sc, term, "30L")

	s.set.Lines, s.set.CursorTop, s.set.CursorBottom = 10, 7, 9
	sc.settle()
	drawn(t, sc, term, screenText{})

	if r := sc.region; r != 10 {
		t.Errorf("region %d, want 10", r)
	}

	for r := 11; r <= 22; r++ {
		if got := strings.TrimSpace(term.vt.Row(r)); got != "" {
			t.Errorf("row %d %q below the window", r, got)
		}
	}

	run(t, s, sc, term, "ER")

	s.set.Lines = 22
	sc.settle()
	drawn(t, sc, term, screenText{})

	if got := sc.topRow().line + 1; got != 40 {
		t.Errorf("top line %d at 22 lines, want 40", got)
	}

	s.set.Lines = 1
	run(t, s, sc, term, "BR 5L")

	if sc.region != 0 {
		t.Errorf("region %d for one line, want none", sc.region)
	}
}

// TestInsertedLines is C02 at 7:14: lines put in below SET CURSOR's top
// row keep the cursor's row, the rows above going up; on it or above,
// the window stays and the rows below go down.
func TestInsertedLines(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, numLines(), 80, 24)
	b := s.buffers.Current()

	check := func(what string, top, row int) {
		t.Helper()

		sc.settle()
		drawn(t, sc, term, screenText{})

		cur, _ := sc.cursorAt()
		if got := sc.dist(sc.topRow(), cur, 100) + 1; got != row || sc.topRow().line+1 != top {
			t.Errorf("%s: cursor on row %d, top line %d; want %d, %d", what, got, sc.topRow().line+1, row, top)
		}
	}

	// The cursor on row 15 (line 21, the window from line 7): two lines
	// put in before it keep it on row 15.
	run(t, s, sc, term, "20L")
	sc.noteCursor()
	b.Insert(b.Current(), []string{"one", "two"})
	check("below the top row", 9, 15)

	// On row 4: a line split there leaves the window, the cursor going to
	// row 5.
	run(t, s, sc, term, "BR 3L")
	sc.noteCursor()
	b.Split(b.Current(), 1)
	b.SetCurrent(b.Current() + 1)
	s.nk.col = 0
	check("above the top row", 1, 5)

	// Lines taken out at row 5 are filled from below.
	sc.noteCursor()
	b.Delete(b.Current(), b.Current()+5)
	check("deleted", 1, 5)

	// Near the end, [EOB] rises and the window goes up with it.
	run(t, s, sc, term, "ER -3L")
	sc.noteCursor()
	b.Delete(b.Current(), b.Current()+3)
	check("deleted at the end", 35, 22)
}

// TestScreenSizes draws at 132 × 50 and 100 × 30, each with its scaled
// SET CURSOR (16:32 and 9:18): the window the page less two, the region
// its rows, scrolling at its lines, the limits, a message and a long
// command, and a redraw after REF.
func TestScreenSizes(t *testing.T) {
	t.Parallel()

	for _, size := range []struct{ cols, rows, top, bottom int }{{80, 24, 7, 14}, {132, 50, 16, 32}, {100, 30, 9, 18}} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			t.Parallel()

			var lines []string
			for i := 1; i <= 120; i++ {
				lines = append(lines, fmt.Sprintf("Line %03d %s", i, ruler[:i%150]))
			}

			s, sc, term := screenSession(t, lines, size.cols, size.rows)

			if s.set.CursorTop != size.top || s.set.CursorBottom != size.bottom {
				t.Errorf("SET CURSOR %d:%d, want %d:%d", s.set.CursorTop, s.set.CursorBottom, size.top, size.bottom)
			}

			drawn(t, sc, term, screenText{})

			if sc.region != size.rows-2 {
				t.Errorf("region %d, want %d", sc.region, size.rows-2)
			}

			for _, cmds := range []string{"L", "5L", "40L", "-L", "-3L", "-30L", "ER", "-2L", "BR", "60L SEL 3L"} {
				run(t, s, sc, term, cmds)

				cur, _ := sc.cursorAt()
				d := sc.dist(sc.topRow(), cur, 1000)

				if d < 0 || d >= sc.lines() {
					t.Errorf("%s: the cursor's row %d isn't in the window", cmds, d+1)
				}
			}

			drawn(t, sc, term, screenText{cmd: "EXT TYPE 1", msg: "String was not found"})
			drawn(t, sc, term, screenText{cmd: strings.Repeat("L", size.cols+5), atCommand: true})
			drawn(t, sc, term, screenText{})

			s.set.Truncate = false
			sc.settle()
			drawn(t, sc, term, screenText{})

			sc.forget()
			drawn(t, sc, term, screenText{})
		})
	}
}

// TestScreenWidth is L03's SET SCREEN in a screen mode: 132 switches the
// VT100 to 132 columns, 100 cuts lines at 100 on it, 40 goes back to 80
// columns with lines cut at 40; at a terminal 100 wide, no DECCOLM.
func TestScreenWidth(t *testing.T) {
	t.Parallel()

	s, sc, term := screenSession(t, longFile, 80, 24)
	drawn(t, sc, term, screenText{})

	for _, c := range []struct {
		width, cols int
		row         string
	}{
		{132, 132, ruler[:131] + "◆"}, {100, 132, ruler[:99] + "◆"}, {40, 80, ruler[:39] + "◆"}, {80, 80, ruler[:79] + "◆"},
	} {
		s.set.Screen = c.width
		sc.resize()
		drawn(t, sc, term, screenText{})

		if cols, _ := term.vt.Size(); cols != c.cols {
			t.Errorf("SET SCREEN %d: %d columns, want %d", c.width, cols, c.cols)
		}

		if got := windowText(sc)[5]; got != c.row {
			t.Errorf("SET SCREEN %d: the 170-character line %q, want %q", c.width, got, c.row)
		}
	}

	s, sc, term = screenSession(t, longFile, 100, 30)
	term.out.Reset()
	sc.enter(false)

	if strings.Contains(term.out.String(), "?3") {
		t.Errorf("DECCOLM at a terminal 100 wide: %q", term.out.String())
	}

	s.set.Screen = 132
	sc.resize()
	drawn(t, sc, term, screenText{})

	if sc.width != 100 {
		t.Errorf("width %d at a terminal 100 wide, want 100", sc.width)
	}
}

// TestEnterSequence is W01's bytes going in (Decision 9): the modes, 80
// columns, the region, the numeric keypad, and the screen cleared; then
// the short file's window, [EOB] after it, the cursor home.
func TestEnterSequence(t *testing.T) {
	t.Parallel()

	_, sc, term := screenSession(t, shortLines, 80, 24)
	sc.enter(false)

	want := "\x1b\\\x1b<\x1b[?6l\x1b[m\x1b)0\x1b[4l\x1b[H\x1b[H\x1b[?3l\x1b[;22r\x1b[H\x1b>\x1b[J"
	if got := term.out.String(); got != want {
		t.Errorf("going in %q, want %q", got, want)
	}

	drawn(t, sc, term, screenText{})

	if got := strings.Join(windowText(sc)[:8], "|"); got != strings.Join(shortLines, "|")+"|[EOB]|" {
		t.Errorf("window %q", got)
	}

	if !strings.Contains(term.vt.Picture(), "cursor 1,1, keypad numeric, cursor keys normal, scrolling region 1-22") {
		t.Errorf("picture:\n%s", term.vt.Picture())
	}
}
