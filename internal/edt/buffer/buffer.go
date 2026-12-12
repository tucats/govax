package buffer

import "sort"

// Line is one line of a buffer: its EDT line number and its text, the
// bytes of a record in the DEC Multinational Character Set.
type Line struct {
	Num  Number
	Text string
}

// Source gives a buffer the lines of its input one at a time, in order,
// reporting false at the input's end. EDT reads its input as it goes
// (A.6's SHOW BUFFER: "1*" before the file is read, "6" after), so a
// buffer calls its Source only when an operation reaches a line not yet
// read. The file layer numbers the lines it gives (1, 2, 3, or a file's
// sequence numbers).
type Source func() (Line, bool)

// Buffer is one of EDT's text buffers: its lines, in order of their
// numbers, and its current line.
//
// A line is named by its index, 0 for the first. The index Len() is the
// end of the buffer, EDT's [EOB], which is where the current line is in an
// empty buffer or after moving past the last line. Every operation that
// takes an index reads the input as far as it needs to; an index past
// the end is taken as the end.
type Buffer struct {
	name   string
	lines  []Line
	cur    int
	source Source
	marks  []*Mark

	// grown is how many lines have been put in less those taken out,
	// since the buffer was made, not counting those read from its input.
	grown int
}

// Grown is how many lines have been put in the buffer less those taken
// out since it was made, not counting lines read from its input: the
// screen compares it before and after a command to see whether lines
// were inserted.
func (b *Buffer) Grown() int { return b.grown }

// A Mark is a place in a buffer that keeps to its line as lines are put
// in and taken out: the screen's window keeps its top line with one
// (internal/edt's screen.go). Line is the line's index, Len() for the
// end. Lines put in before the marked line move it down; lines put in
// at it go above it, the mark staying on the first of them; when the
// marked line is taken out, the mark goes to the line after those taken.
type Mark struct {
	Line int
}

// NewMark is a mark at line i, which the buffer keeps until DropMark.
func (b *Buffer) NewMark(i int) *Mark {
	m := &Mark{Line: b.Clamp(i)}
	b.marks = append(b.marks, m)

	return m
}

// DropMark stops the buffer keeping m.
func (b *Buffer) DropMark(m *Mark) {
	for i, k := range b.marks {
		if k == m {
			b.marks = append(b.marks[:i], b.marks[i+1:]...)

			return
		}
	}
}

// moveMarks keeps the marks to their lines when the lines from up to,
// not including, to are replaced by n others (an insert when from equals
// to, a delete when n is 0).
func (b *Buffer) moveMarks(from, to, n int) {
	b.grown += n - (to - from)

	for _, m := range b.marks {
		switch {
		case m.Line >= to && (to > from || m.Line > from):
			m.Line += n - (to - from)
		case m.Line >= from && m.Line < to:
			m.Line = from
		}
	}
}

// New is an empty buffer named name, as Set names it.
func New(name string) *Buffer { return &Buffer{name: name} }

// Name is the buffer's name, in capitals (MAIN, PASTE).
func (b *Buffer) Name() string { return b.name }

// SetSource gives the buffer an input to read its lines from as they are
// needed, after the lines it has.
func (b *Buffer) SetSource(src Source) { b.source = src }

// Complete reports whether every line of the buffer's input has been
// read (SHOW BUFFER's count lacks its "*").
func (b *Buffer) Complete() bool { return b.source == nil }

// Read is how many lines the buffer holds now, without reading more of
// its input: SHOW BUFFER's count.
func (b *Buffer) Read() int { return len(b.lines) }

// readOne reads one more line of the input, reporting false at its end.
func (b *Buffer) readOne() bool {
	if b.source == nil {
		return false
	}

	l, ok := b.source()
	if !ok {
		b.source = nil

		return false
	}

	b.lines = append(b.lines, l)

	return true
}

// ensure reads the input until the buffer holds line i, or the input
// ends, and reports whether it holds line i.
func (b *Buffer) ensure(i int) bool {
	for i >= len(b.lines) {
		if !b.readOne() {
			return false
		}
	}

	return i >= 0
}

// readAll reads the rest of the input.
func (b *Buffer) readAll() {
	for b.readOne() {
	}
}

// Clamp is i as an index of the buffer: 0 for a negative i, the end for
// an i past it, reading the input to know where the end is.
func (b *Buffer) Clamp(i int) int {
	if i < 0 {
		return 0
	}

	if !b.ensure(i) {
		return len(b.lines)
	}

	return i
}

// Len is how many lines the buffer has, its input read to the end.
func (b *Buffer) Len() int {
	b.readAll()

	return len(b.lines)
}

// Line is line i, reporting false at or past the end.
func (b *Buffer) Line(i int) (Line, bool) {
	if !b.ensure(i) {
		return Line{}, false
	}

	return b.lines[i], true
}

// Lines is a copy of lines from up to, not including, to.
func (b *Buffer) Lines(from, to int) []Line {
	from, to = b.Clamp(from), b.Clamp(to)
	if from >= to {
		return nil
	}

	return append([]Line(nil), b.lines[from:to]...)
}

// AtOrAfter is the index of the first line numbered n or more, the end if
// there is none: TYPE 2.5 is line 3, TYPE 0 line 1 (A.5).
func (b *Buffer) AtOrAfter(n Number) int {
	for i := 0; b.ensure(i); i++ {
		if b.lines[i].Num >= n {
			return i
		}
	}

	return len(b.lines)
}

// After is the index of the first line numbered above n, the end if
// there is none. A range's end, 2 THRU n, is the line before it: EDT
// reads on to the line after the last numbered n or less, as SHOW
// BUFFER's count of lines read shows (testdata/edt167's N01 and P01).
func (b *Buffer) After(n Number) int {
	for i := 0; b.ensure(i); i++ {
		if b.lines[i].Num > n {
			return i
		}
	}

	return len(b.lines)
}

// Current is the current line's index; the end ([EOB]) is Len().
func (b *Buffer) Current() int { return b.cur }

// AtEnd reports whether the current line is the end of the buffer.
func (b *Buffer) AtEnd() bool { return !b.ensure(b.cur) }

// SetCurrent makes line i the current line, the end if i is past it.
func (b *Buffer) SetCurrent(i int) { b.cur = b.Clamp(i) }

// Insert puts lines of texts before line at (at the end, after the last
// line), numbered as INSERT numbers them, and reports the first one's
// index. The current line stays the line it was (A.5: the line inserted
// before).
func (b *Buffer) Insert(at int, texts []string) int {
	at = b.Clamp(at)
	if len(texts) == 0 {
		return at
	}

	added := make([]Line, len(texts))
	for i, num := range b.numbersAt(at, len(texts)) {
		added[i] = Line{Num: num, Text: texts[i]}
	}

	b.lines = append(b.lines[:at], append(added, b.lines[at:]...)...)
	b.moveMarks(at, at, len(added))

	if b.cur >= at {
		b.cur += len(added)
	}

	b.numberUp(at + len(added))

	return at
}

// numbersAt numbers count lines going before line at, whose index is
// already in the buffer or its end.
func (b *Buffer) numbersAt(at, count int) []Number {
	var prev Number
	if at > 0 {
		prev = b.lines[at-1].Num
	}

	if at < len(b.lines) {
		return Numbering(prev, b.lines[at].Num, true, count)
	}

	return Numbering(prev, 0, false, count)
}

// numberUp gives line i, and the lines after it as far as needed, the
// number after the line before's where theirs isn't above it: where no
// numbers were left for lines put between two others, EDT numbers the
// lines after them up by 0.00001 (testdata/edt167's N01: three lines put
// before 4.00112, after 4.00111, are 4.00112 to 4.00114, and 4.00112 and
// 4.00113 become 4.00115 and 4.00116). It reads the input only as far as
// a line it moves needs.
func (b *Buffer) numberUp(i int) {
	for ; i > 0 && b.ensure(i); i++ {
		want := b.lines[i-1].Num + Smallest
		if b.lines[i].Num >= want {
			return
		}

		b.lines[i].Num = want
	}
}

// Append adds lines at the end of the buffer with the numbers they have,
// as the file layer and RESEQUENCE give them; it reads the rest of the
// input first.
func (b *Buffer) Append(lines ...Line) {
	b.readAll()
	b.lines = append(b.lines, lines...)
}

// Delete removes lines from up to, not including, to, and returns them.
// The current line stays where it was, or, if it was removed, becomes the
// line after those removed.
func (b *Buffer) Delete(from, to int) []Line {
	from, to = b.Clamp(from), b.Clamp(to)
	if from >= to {
		return nil
	}

	removed := append([]Line(nil), b.lines[from:to]...)
	b.lines = append(b.lines[:from], b.lines[to:]...)
	b.moveMarks(from, to, 0)

	switch {
	case b.cur >= to:
		b.cur -= to - from
	case b.cur >= from:
		b.cur = from
	}

	return removed
}

// DeleteLines removes the lines indices names, in any order (a range's
// lines need not be a span: ALL's, AND's), and returns them in the
// buffer's order. The current line stays where it was, or, if it was
// removed, becomes the line after it.
func (b *Buffer) DeleteLines(indices []int) []Line {
	sorted := append([]int(nil), indices...)
	sort.Sort(sort.Reverse(sort.IntSlice(sorted)))

	var removed []Line

	last := -1

	for _, i := range sorted {
		if i == last || !b.ensure(i) {
			continue
		}

		last = i
		removed = append(b.Delete(i, i+1), removed...)
	}

	return removed
}

// Replace puts lines, with the numbers they have, in place of lines from
// up to, not including, to (FILL's paragraph), and numbers the lines after
// them up where theirs aren't above the last one's. The current line
// becomes the line after those put in when it was among those replaced.
func (b *Buffer) Replace(from, to int, lines []Line) {
	from, to = b.Clamp(from), b.Clamp(to)
	to = max(from, to)

	rest := append(append([]Line(nil), lines...), b.lines[to:]...)
	b.lines = append(b.lines[:from], rest...)
	b.moveMarks(from, to, len(lines))

	switch {
	case b.cur >= to:
		b.cur += len(lines) - (to - from)
	case b.cur >= from:
		b.cur = from + len(lines)
	}

	b.numberUp(from + len(lines))
}

// Clear empties the buffer, its input included, the current line the end.
func (b *Buffer) Clear() {
	b.grown -= len(b.lines)
	b.lines = nil
	b.source = nil
	b.cur = 0

	for _, m := range b.marks {
		m.Line = 0
	}
}

// SetNumber gives line i the number n: RESEQUENCE's, which may make
// numbers equal or out of order (testdata/edt167c's X04).
func (b *Buffer) SetNumber(i int, n Number) {
	if b.ensure(i) {
		b.lines[i].Num = n
	}
}

// SetText replaces line i's text, keeping its number.
func (b *Buffer) SetText(i int, text string) {
	if b.ensure(i) {
		b.lines[i].Text = text
	}
}

// column is col within a text of n bytes.
func column(col, n int) int { return max(0, min(col, n)) }

// InsertText puts s into line i's text before column col (0 for the
// first character; a col past the text's end appends).
func (b *Buffer) InsertText(i, col int, s string) {
	if !b.ensure(i) {
		return
	}

	t := b.lines[i].Text
	col = column(col, len(t))
	b.lines[i].Text = t[:col] + s + t[col:]
}

// DeleteText removes up to n characters of line i's text from column col
// and returns them.
func (b *Buffer) DeleteText(i, col, n int) string {
	if !b.ensure(i) {
		return ""
	}

	t := b.lines[i].Text
	col = column(col, len(t))
	end := column(col+n, len(t))
	b.lines[i].Text = t[:col] + t[end:]

	return t[col:end]
}

// Split breaks line i before column col: the line keeps its number and
// the text before col, and a new line after it, numbered as INSERT would
// number it, takes the rest. The current line, if it was i, stays i.
// Which part keeps the number is unconfirmed (Phase 168's probe).
func (b *Buffer) Split(i, col int) {
	if !b.ensure(i) {
		return
	}

	t := b.lines[i].Text
	col = column(col, len(t))

	b.Insert(i+1, []string{t[col:]})
	b.lines[i].Text = t[:col]
}

// Join appends line i+1's text to line i's and removes line i+1; line i
// keeps its number. A current line that was i+1 becomes i.
func (b *Buffer) Join(i int) {
	if !b.ensure(i + 1) {
		return
	}

	b.lines[i].Text += b.lines[i+1].Text

	cur := b.cur
	b.Delete(i+1, i+2)

	if cur == i+1 {
		b.cur = i
	}
}
