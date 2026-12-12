package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is the screen manager (docs/planning/PHASE-169 - EDT
// screen.md, Decisions 1 to 5, 9, and 12): what nokeypad and keypad mode
// show on a VT100 at any size, and the bytes that draw it.
//
// The screen is the terminal's page of rows. The window, SET LINES rows
// from the top, shows the buffer; the next to last row is the command
// row, and the last the message row, both in reverse video where
// written. Rows between the window and the command row (SET LINES less
// than the page less two) are blank.
//
// The window is a run of the buffer's screen rows: a line is one row
// when truncated and as many as it wraps to under SET NOTRUNCATE, and
// the buffer's end ([EOB]) is a row too. The window's top is kept as a
// buffer mark and a row of its line, so that it keeps to its line as
// lines are put in and taken out. After each command (and each key the
// insert state takes), settle moves it:
//
//   - lines put in keep the cursor's row, the rows above going up, when
//     the cursor was below SET CURSOR's top row; otherwise the window
//     stays and the rows below are pushed down (edt169c's C02);
//   - the cursor's row below SET CURSOR's bottom row moves the window
//     down until it is on it, and above the top row up until it is on it
//     (except, after TOP, while it is in the window);
//   - then the limits: the window starts no higher than the buffer's
//     first row, and [EOB] is no higher than its last row.
//
// Drawing (draw) compares what the screen should show (frame) with what
// it shows (shown), and rewrites the rows that differ, from their first
// difference. When SET TERMINAL SCROLL is on and the window's rows have
// moved by less than its height, the scrolling region (the window's rows)
// is scrolled first: LF at its foot, or ESC M at its top. Only the
// screens are VMS's, not the bytes between going in and going out
// (Decision 9).

// rowRef is one of a buffer's screen rows: a line (Len() for [EOB]) and
// a row of it, from 0.
type rowRef struct{ line, part int }

// before reports whether r comes before q.
func (r rowRef) before(q rowRef) bool {
	return r.line < q.line || r.line == q.line && r.part < q.part
}

// screen is what the screen modes show at a VT100 and how to draw it.
type screen struct {
	s *session

	// on says a screen mode is running (screenmode.go), and pending is
	// what line mode has written since the last command line, shown as
	// its message or its output.
	on      bool
	pending strings.Builder

	// cancelled says a Ctrl/C was read since the screen began: leaving
	// EDT then begins with CR LF, not CR (edt169b's M01, edt169c's C05),
	// as line mode's output does after a read a Ctrl/C cancelled.
	cancelled bool

	// cols and rows are the terminal's size: its columns (80 or 132 under
	// DECCOLM, otherwise its own) and its page. width is the text's: SET
	// SCREEN's, at most cols.
	cols, rows, width int

	// shown is what each row of the terminal shows, nil where it isn't
	// known; region the scrolling region's last row (from 1), 0 for the
	// whole page; rev that the terminal writes in reverse video now.
	shown  [][]cell
	region int
	rev    bool

	// lazyRegion says the scrolling region stays as it is (the whole
	// page) until a scroll needs the window's: after HELP (keypadhelp.go).
	lazyRegion bool

	// The window: the buffer it shows, its top (a mark on the top row's
	// line, and which row of it), TOP's hold, and SHL's shift.
	buf   *buffer.Buffer
	top   *buffer.Mark
	part  int
	hold  bool
	shift int

	// What noteCursor saw before a command: the cursor's row in the
	// window, and the buffer's growth.
	noted  bool
	row0   int
	grown0 int

	// errRow is the command row a verb leaves with its error, in place of
	// the command line's: DEFK's request with "That key is not
	// definable" (defk.go).
	errRow string

	// putEnd is where text a command put in ended, when the command left
	// the cursor before it (UND's, afterPut): settle's rule for lines put
	// in reads the window from there.
	putEnd   pos
	putEnded bool
}

// newScreen is the screen for s, measured from its settings and its
// terminal, with nothing known of what the terminal shows.
func newScreen(s *session) *screen {
	sc := &screen{s: s}
	sc.measure()

	return sc
}

// measure takes the screen's size from the terminal and SET SCREEN
// (Decision 12): at a terminal 80 or 132 columns wide, DECCOLM's 80 for a
// width up to 80 and 132 above; at any other, its own width. The text's
// width is SET SCREEN's, at most the columns. It reports whether the
// columns changed.
func (sc *screen) measure() bool {
	tw, th := sc.s.term.Size()
	if tw <= 0 {
		tw = 80
	}

	if th <= 2 {
		th = 24
	}

	cols := tw
	if decColumns(tw) {
		cols = 80
		if sc.s.set.Screen > 80 {
			cols = wideScreen
		}
	}

	changed := cols != sc.cols || th != sc.rows
	sc.cols, sc.rows = cols, th
	sc.width = max(1, min(sc.s.set.Screen, cols))

	return changed
}

// decColumns reports whether a terminal width columns wide switches
// between 80 and 132 by DECCOLM.
func decColumns(width int) bool { return width == 80 || width == wideScreen }

// lines is the window's height: SET LINES, at most the page less two.
func (sc *screen) lines() int { return max(1, min(sc.s.set.Lines, sc.rows-2)) }

// The window's rows.

// layout is line i of the window's buffer laid out, or [EOB]'s row.
func (sc *screen) layout(i int, sel span) lineLayout {
	l, ok := sc.buf.Line(i)
	if !ok {
		return sc.s.endLayout(sc.width)
	}

	shift := sc.shift
	if !sc.s.set.Truncate {
		shift = 0
	}

	return sc.s.layoutLine(l.Text, sc.width, shift, sel)
}

// rowsOf is how many rows line i takes: one when truncated, and for
// [EOB].
func (sc *screen) rowsOf(i int) int {
	if sc.s.set.Truncate {
		return 1
	}

	return len(sc.layout(i, span{}).rows)
}

// isEnd reports whether line i is the buffer's end.
func (sc *screen) isEnd(i int) bool {
	_, ok := sc.buf.Line(i)

	return !ok
}

// next is the row after r, false at [EOB].
func (sc *screen) next(r rowRef) (rowRef, bool) {
	if sc.isEnd(r.line) {
		return r, false
	}

	if r.part+1 < sc.rowsOf(r.line) {
		return rowRef{r.line, r.part + 1}, true
	}

	return rowRef{line: r.line + 1}, true
}

// prev is the row before r, false at the buffer's first.
func (sc *screen) prev(r rowRef) (rowRef, bool) {
	if r.part > 0 {
		return rowRef{r.line, r.part - 1}, true
	}

	if r.line == 0 {
		return r, false
	}

	return rowRef{r.line - 1, sc.rowsOf(r.line-1) - 1}, true
}

// down is r moved n rows on, and how far it went before [EOB] stopped
// it.
func (sc *screen) down(r rowRef, n int) (rowRef, int) {
	moved := 0

	for ; moved < n; moved++ {
		q, ok := sc.next(r)
		if !ok {
			break
		}

		r = q
	}

	return r, moved
}

// up is r moved n rows back, as far as the buffer's first.
func (sc *screen) up(r rowRef, n int) rowRef {
	for range n {
		q, ok := sc.prev(r)
		if !ok {
			break
		}

		r = q
	}

	return r
}

// dist is how many rows on from a b is, negative for a row before it,
// counted no further than limit rows either way (limit + 1 beyond).
func (sc *screen) dist(a, b rowRef, limit int) int {
	if sc.s.set.Truncate {
		return max(-limit-1, min(limit+1, b.line-a.line))
	}

	sign := 1
	if b.before(a) {
		a, b, sign = b, a, -1
	}

	n := 0

	for a != b && n <= limit {
		q, ok := sc.next(a)
		if !ok {
			break
		}

		a = q
		n++
	}

	return sign * n
}

// topRow is the window's top row.
func (sc *screen) topRow() rowRef {
	line := sc.top.Line
	if sc.isEnd(line) {
		return rowRef{line: line}
	}

	return rowRef{line, min(sc.part, sc.rowsOf(line)-1)}
}

// setTop makes r the window's top row.
func (sc *screen) setTop(r rowRef) {
	sc.top.Line, sc.part = r.line, r.part
}

// cursorAt is the cursor's row and its column on the screen.
func (sc *screen) cursorAt() (rowRef, int) {
	w, p := sc.s.cursor()
	if w.b != sc.buf {
		return rowRef{}, 0
	}

	return sc.refAt(p)
}

// refAt is p's row and its column on the screen, p in the window's
// buffer.
func (sc *screen) refAt(p pos) (rowRef, int) {
	lay := sc.layout(p.line, span{})
	at := lay.at[min(p.col, len(lay.at)-1)]

	return rowRef{p.line, at.row}, at.col
}

// afterPut notes that text put in ended at end, the cursor left before
// it: the window settles as if the cursor were at end, then the cursor
// goes back (edt170b's G01: UND L after GOLD 3 DEL L, VMS's window up a
// row, the line put in above the cursor's row). Off the screen it does
// nothing.
func (s *session) afterPut(end pos) {
	if s.onScreen() {
		s.scr.putEnd, s.scr.putEnded = end, true
	}
}

// The window's rules.

// view makes b the buffer the window shows, its top at its first line,
// TOP's hold and SHL's shift forgotten.
func (sc *screen) view(b *buffer.Buffer) {
	if sc.top != nil {
		sc.buf.DropMark(sc.top)
	}

	sc.buf, sc.top, sc.part = b, b.NewMark(0), 0
	sc.hold = false
}

// center places the window as CHANGE does (Decision 2): the cursor on
// SET CURSOR's top row, then the limits. A buffer not the window's is
// the window's from now.
func (sc *screen) center() {
	if b := sc.s.buffers.Current(); b != sc.buf {
		sc.view(b)
	}

	cur, _ := sc.cursorAt()
	first, _ := sc.bounds()
	sc.setTop(sc.limit(sc.up(cur, first)))
	sc.hold = false
}

// noteCursor notes the cursor's row in the window and the buffer's
// growth, before a command (or a key the insert state takes), for
// settle's rule for lines put in.
func (sc *screen) noteCursor() {
	cur, _ := sc.cursorAt()
	sc.row0 = sc.dist(sc.topRow(), cur, sc.lines())
	sc.grown0 = sc.buf.Grown()
	sc.noted = true
}

// settle moves the window after a command (the file's comment). A
// change of buffer places it as CHANGE does.
func (sc *screen) settle() {
	if sc.s.buffers.Current() != sc.buf {
		sc.noted, sc.putEnded = false, false
		sc.center()

		return
	}

	top := sc.topRow()
	cur, _ := sc.cursorAt()

	from := cur
	if sc.putEnded {
		// Clamped, as a later command on the line may have changed the
		// text since.
		w, _ := sc.s.cursor()
		from, _ = sc.refAt(w.clamp(sc.putEnd))
	}

	if first, _ := sc.bounds(); sc.noted && sc.buf.Grown() > sc.grown0 && sc.row0 > first {
		top = sc.up(from, sc.row0)
	}

	sc.noted, sc.putEnded = false, false
	sc.scroll(top, cur)
}

// settleHeld applies the scrolling rule after a command while TOP holds
// the window: a move within it keeps it, and one past its bottom row or
// above it scrolls it and ends the hold (Decision 4). Without the hold the
// window waits for the line's end (settle).
func (sc *screen) settleHeld() {
	if !sc.hold || sc.s.buffers.Current() != sc.buf {
		return
	}

	cur, _ := sc.cursorAt()
	sc.scroll(sc.topRow(), cur)
}

// scroll applies the scrolling rule and its limits to a window whose top
// is top, the cursor on cur, and makes the result the window. TOP's hold
// ends when the window moves.
func (sc *screen) scroll(top, cur rowRef) {
	first, last := sc.bounds()
	was := sc.topRow()
	d := sc.dist(top, cur, sc.lines())

	switch {
	case d > last:
		top = sc.up(cur, last)
	case d < 0, d < first && !sc.hold:
		top = sc.up(cur, first)
	}

	top = sc.limit(top)

	if top != was {
		sc.hold = false
	}

	sc.setTop(top)
}

// bounds are SET CURSOR's top and bottom rows (from 0), pulled in as SET
// LINES pulls them when the window is fewer rows than SET LINES: a
// terminal whose page shrank under EDT (govax's choice; VMS's EDT reads
// the page once).
func (sc *screen) bounds() (top, bottom int) {
	bottom = min(sc.s.set.CursorBottom, sc.lines()-1)

	return min(sc.s.set.CursorTop, bottom), bottom
}

// limit is top moved up, if need be, so that [EOB] is no higher than the
// window's last row.
func (sc *screen) limit(top rowRef) rowRef {
	n := sc.lines() - 1

	end, moved := sc.down(top, n)
	if moved < n {
		top = sc.up(end, n)
	}

	return top
}

// topLine is TOP (Decision 4): the cursor's line at the window's top
// when the window stays full, its rows held there; otherwise nothing.
func (sc *screen) topLine() {
	cur, _ := sc.cursorAt()
	first := rowRef{line: cur.line}
	n := sc.lines() - 1

	if _, moved := sc.down(first, n); moved == n {
		sc.setTop(first)
		sc.hold = true
	}
}

// shiftBy is SHL (columns positive) and SHR (negative): the view shifted,
// never right of column 0 (L01's 5SHR from 16).
func (sc *screen) shiftBy(columns int) {
	sc.shift = max(0, sc.shift+columns)
}

// The frame.

// screenText is what goes on the command and message rows: the command
// being typed, or that ran, and a message.
type screenText struct {
	cmd, msg string

	// atCommand puts the cursor after the command, as while it is typed,
	// and atMessage after the message, as while a count is (keypad
	// mode's GOLD digits).
	atCommand bool
	atMessage bool

	// plain shows the message in normal video: a line TYPE wrote (X02's
	// EXT TYPE 5), where a message is otherwise in reverse.
	plain bool
}

// frame is what the screen should show: each row's cells, and the
// cursor's row and column.
func (sc *screen) frame(text screenText) ([][]cell, rowCol) {
	rows := make([][]cell, sc.rows)
	for r := range rows {
		rows[r] = blankCells(sc.cols)
	}

	sel := sc.selection()
	curRef, curCol := sc.cursorAt()
	cursor := rowCol{0, curCol}

	r := sc.topRow()
	lay, layLine := lineLayout{}, -1

	for row := 0; row < sc.lines(); row++ {
		if r.line != layLine {
			lay, layLine = sc.layout(r.line, sel.of(sc, r.line)), r.line
		}

		if r.part < len(lay.rows) {
			copy(rows[row], lay.rows[r.part])
		}

		if r == curRef {
			cursor.row = row
		}

		q, ok := sc.next(r)
		if !ok {
			break
		}

		r = q
	}

	if sc.rows >= 3 {
		cmdRow, msgRow := sc.rows-2, sc.rows-1
		end := sc.putText(rows, cmdRow, text.cmd, true)

		switch {
		case text.msg != "":
			rows[msgRow] = blankCells(sc.cols)
			msgEnd := sc.putText(rows, msgRow, text.msg, !text.plain)

			if text.atMessage {
				cursor = msgEnd
			}
		case text.atMessage:
			// An empty message row being typed on (DEFK's definition
			// emptied by RESET: K03).
			cursor = rowCol{msgRow, 0}
		}

		if text.atCommand {
			cursor = end
		}
	}

	return rows, cursor
}

// putText writes text from the start of row, in reverse video if rev is
// set, going on to the rows below it when it is longer than a row, and
// reports where it ends (the last column, at the screen's foot).
func (sc *screen) putText(rows [][]cell, row int, text string, rev bool) rowCol {
	col := 0

	for i := 0; i < len(text); i++ {
		if col == sc.cols {
			if row+1 >= len(rows) {
				break
			}

			row, col = row+1, 0
		}

		rows[row][col] = cell{ch: text[i], rev: rev}
		col++
	}

	return rowCol{row, min(col, sc.cols-1)}
}

// selected is the select range in the window's buffer, from up to, not
// including, to, none when ok is false.
type selected struct {
	from, to pos
	ok       bool
}

// selection is the select range shown: from its mark to the cursor,
// whichever way, in the window's buffer.
func (sc *screen) selection() selected {
	nk := &sc.s.nk
	if !nk.selOK || nk.selBuf != sc.buf {
		return selected{}
	}

	w, p := sc.s.cursor()
	if w.b != sc.buf {
		return selected{}
	}

	m := w.clamp(nk.sel)
	if p.before(m) {
		return selected{from: p, to: m, ok: true}
	}

	return selected{from: m, to: p, ok: true}
}

// of is the range's part of line i: its characters only, never a
// terminator.
func (r selected) of(sc *screen, i int) span {
	if !r.ok || i < r.from.line || i > r.to.line {
		return span{}
	}

	l, ok := sc.buf.Line(i)
	if !ok {
		return span{}
	}

	p := span{0, len(l.Text)}
	if i == r.from.line {
		p.from = r.from.col
	}

	if i == r.to.line {
		p.to = min(p.to, r.to.col)
	}

	return p
}

// Drawing.

// csi is a control sequence: ESC [ and its text.
func csi(text string) string { return "\x1b[" + text }

// at is the cursor address of row and col, from 0: ESC [row;colH, the
// column left out when it is the first.
func at(row, col int) string {
	if col == 0 {
		return csi(strconv.Itoa(row+1) + "H")
	}

	return csi(strconv.Itoa(row+1) + ";" + strconv.Itoa(col+1) + "H")
}

// wantRegion is the scrolling region the window wants: its rows under
// SET TERMINAL SCROLL, none under NOSCROLL or for a window of one row (a
// VT100 has no region of one row).
func (sc *screen) wantRegion() int {
	if sc.s.set.Terminal.Scroll && sc.lines() > 1 {
		return sc.lines()
	}

	return 0
}

// regionSequence sets the scrolling region to the rows 1 to last, the
// whole page for 0. It homes the cursor.
func (sc *screen) regionSequence(last int) string {
	if last == 0 {
		last = sc.rows
	}

	return csi(";" + strconv.Itoa(last) + "r")
}

// enter writes what VMS's EDT writes going into a screen mode (Decision
// 9): the VT100's modes set, its columns, the scrolling region, the
// keypad's mode (application for keypad mode), and the screen cleared.
func (sc *screen) enter(keypad bool) {
	sc.measure()

	var out strings.Builder

	out.WriteString("\x1b\\\x1b<" + csi("?6l") + csi("m") + "\x1b)0" + csi("4l") + csi("H"))

	tw, _ := sc.s.term.Size()
	if decColumns(tw) {
		out.WriteString(columnsSequence(sc.cols))
	}

	sc.region, sc.lazyRegion = sc.wantRegion(), false
	out.WriteString(sc.regionSequence(sc.region) + csi("H"))

	if keypad {
		out.WriteString("\x1b=")
	} else {
		out.WriteString("\x1b>")
	}

	out.WriteString(csi("J"))
	sc.write(out.String())

	sc.rev = false
	sc.blank()
}

// columnsSequence is DECCOLM for cols columns, the cursor home first.
func columnsSequence(cols int) string {
	if cols > 80 {
		return csi("H") + csi("?3h")
	}

	return csi("H") + csi("?3l")
}

// resize takes a new SET SCREEN width (Decision 12), or a terminal whose
// size changed under EDT. At a terminal that switches columns by DECCOLM,
// when they change, the region is made the whole page and DECCOLM sent,
// which clears the screen (L03); the next draw draws it all. A page of
// another length is a window of another height, the scrolling rule
// applied to it at once.
func (sc *screen) resize() {
	if !sc.measure() {
		return
	}

	if sc.buf != nil {
		cur, _ := sc.cursorAt()
		sc.scroll(sc.topRow(), cur)
	}

	tw, _ := sc.s.term.Size()
	if !decColumns(tw) {
		sc.forget()

		return
	}

	sc.write(sc.regionSequence(0) + columnsSequence(sc.cols))
	sc.region = 0
	sc.blank()
}

// write writes text to the terminal unformatted, if the terminal can
// (RawWriter): the screen moves the cursor itself.
func (sc *screen) write(text string) {
	if rw, ok := sc.s.term.(RawWriter); ok {
		rw.WriteRaw(text)

		return
	}

	sc.s.term.Write(text)
}

// blank notes that the terminal shows nothing.
func (sc *screen) blank() {
	sc.shown = make([][]cell, sc.rows)
	for r := range sc.shown {
		sc.shown[r] = blankCells(sc.cols)
	}
}

// forget notes that what the terminal shows isn't known, its scrolling
// region either, so the next draw clears it and draws it all (REF).
func (sc *screen) forget() {
	sc.shown = nil
	sc.region, sc.lazyRegion = -1, false
}

// draw makes the terminal show text and the window, with a bell first
// if bell is set.
func (sc *screen) draw(text screenText, bell bool) {
	sc.drawFrame(text, bell, false)
}

// drawCommand draws the command and message rows as draw does, and
// leaves the window as it stands: what EDT shows before line mode's
// output of more than a line, the window drawn again only after it
// (testdata/edt171's M07, whose macro's insert VMS didn't show before
// EXT's output).
func (sc *screen) drawCommand(text screenText) {
	sc.drawFrame(text, false, true)
}

// drawFrame is draw, the window's rows kept as shown when keepWindow is
// set.
func (sc *screen) drawFrame(text screenText, bell, keepWindow bool) {
	sc.resize()

	want, cursor := sc.frame(text)

	if keepWindow && sc.shown != nil && len(sc.shown) == sc.rows {
		for r := range sc.rows - 2 {
			want[r] = sc.shown[r]
		}
	}

	var out strings.Builder

	if bell {
		out.WriteByte('\a')
	}

	if sc.shown == nil || len(sc.shown) != sc.rows || len(sc.shown[0]) != sc.cols {
		out.WriteString(csi("m") + csi("H") + csi("J"))
		sc.rev = false
		sc.blank()
	}

	if r := sc.wantRegion(); r != sc.region && !sc.lazyRegion {
		out.WriteString(sc.regionSequence(r))
		sc.region = r
	}

	sc.scrollRegion(&out, want)

	for r := range want {
		sc.drawRow(&out, r, want[r])
	}

	sc.rendition(&out, false)
	out.WriteString(at(cursor.row, cursor.col))
	sc.write(out.String())
}

// rendition sets the terminal's rendition to reverse video or none.
func (sc *screen) rendition(out *strings.Builder, rev bool) {
	if rev == sc.rev {
		return
	}

	if rev {
		out.WriteString(csi("7m"))
	} else {
		out.WriteString(csi("m"))
	}

	sc.rev = rev
}

// drawRow rewrites row r where it differs from want: from the first
// column that differs to want's last that isn't blank, then an erase to
// the row's end if what was there went further.
func (sc *screen) drawRow(out *strings.Builder, r int, want []cell) {
	have := sc.shown[r]

	first, last := -1, -1

	for c := range want {
		if want[c] != have[c] {
			if first < 0 {
				first = c
			}

			last = c
		}
	}

	if first < 0 {
		return
	}

	end := -1

	for c := len(want) - 1; c >= 0; c-- {
		if !want[c].plain() {
			end = c

			break
		}
	}

	out.WriteString(at(r, first))

	for c := first; c <= end; c++ {
		sc.rendition(out, want[c].rev)

		if want[c].gfx {
			out.WriteString("\x0e" + string([]byte{want[c].ch}) + "\x0f")
		} else {
			out.WriteByte(want[c].ch)
		}
	}

	if last > end && end < len(want)-1 {
		sc.rendition(out, false)
		out.WriteString(csi("K"))
	}

	sc.shown[r] = append([]cell(nil), want...)
}

// scrollRegion scrolls the window's region, when there is one, by the
// number of rows that leaves the most of want's rows already shown: LF at
// its foot moves its rows up, ESC M at its top moves them down. The rows
// scrolled in are blank, and drawRow fills them.
func (sc *screen) scrollRegion(out *strings.Builder, want [][]cell) {
	n := sc.region
	if sc.lazyRegion {
		n = sc.wantRegion()
	}

	if n < 2 {
		return
	}

	// matches is how many of want's rows that aren't blank are shown
	// after a scroll of k rows up (k negative: down).
	matches := func(k int) int {
		count := 0

		for i := range n {
			j := i + k
			if j < 0 || j >= n || rowPlain(want[i]) {
				continue
			}

			if sameRow(want[i], sc.shown[j]) {
				count++
			}
		}

		return count
	}

	best, bestCount := 0, matches(0)

	for k := 1; k < n; k++ {
		for _, kk := range []int{k, -k} {
			if c := matches(kk); c > bestCount+1 {
				best, bestCount = kk, c
			}
		}
	}

	if best == 0 {
		return
	}

	if sc.lazyRegion {
		// The scroll needs the window's region now.
		out.WriteString(sc.regionSequence(n))
		sc.region, sc.lazyRegion = n, false
	}

	sc.rendition(out, false)

	// The window's rows after the scroll, then the rows below it.
	var rows [][]cell

	if best > 0 {
		out.WriteString(at(n-1, 0) + strings.Repeat("\n", best))
		rows = append(append(rows, sc.shown[best:n]...), blankRows(best, sc.cols)...)
	} else {
		out.WriteString(at(0, 0) + strings.Repeat("\x1bM", -best))
		rows = append(blankRows(-best, sc.cols), sc.shown[:n+best]...)
	}

	sc.shown = append(rows, sc.shown[n:]...)
}

// blankRows is n blank rows of cols cells.
func blankRows(n, cols int) [][]cell {
	rows := make([][]cell, n)
	for i := range rows {
		rows[i] = blankCells(cols)
	}

	return rows
}

// rowPlain reports whether a row is all blank.
func rowPlain(row []cell) bool {
	for _, c := range row {
		if !c.plain() {
			return false
		}
	}

	return true
}

// sameRow reports whether two rows show the same.
func sameRow(a, b []cell) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}
