package buffer

import "errors"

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

// ErrOverlap says a range was to be moved or copied to a place inside
// itself. What VMS's EDT says then is Phase 167's probe's.
var ErrOverlap = errors.New("destination is inside the range")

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
func (b *Buffer) Insert(at int, texts []string) (int, error) {
	lines := make([]Line, len(texts))
	for i, t := range texts {
		lines[i].Text = t
	}

	return b.insertLines(at, lines)
}

// insertLines puts lines before line at, numbering them for their place,
// and reports the first one's index.
func (b *Buffer) insertLines(at int, lines []Line) (int, error) {
	at = b.Clamp(at)
	if len(lines) == 0 {
		return at, nil
	}

	nums, err := b.numbersAt(at, len(lines))
	if err != nil {
		return at, err
	}

	added := make([]Line, len(lines))
	for i, l := range lines {
		added[i] = Line{Num: nums[i], Text: l.Text}
	}

	b.lines = append(b.lines[:at], append(added, b.lines[at:]...)...)

	if b.cur >= at {
		b.cur += len(added)
	}

	return at, nil
}

// numbersAt numbers count lines going before line at, whose index is
// already in the buffer or its end.
func (b *Buffer) numbersAt(at, count int) ([]Number, error) {
	var prev Number
	if at > 0 {
		prev = b.lines[at-1].Num
	}

	if at < len(b.lines) {
		return Numbering(prev, b.lines[at].Num, true, count)
	}

	return Numbering(prev, 0, false, count)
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

	switch {
	case b.cur >= to:
		b.cur -= to - from
	case b.cur >= from:
		b.cur = from
	}

	return removed
}

// Clear empties the buffer, its input included, the current line the end.
func (b *Buffer) Clear() {
	b.lines = nil
	b.source = nil
	b.cur = 0
}

// CopyTo puts a copy of lines from up to to before line at of dst (which
// may be b), numbered for their new place, and reports the first copy's
// index in dst. A place inside the range itself is ErrOverlap.
func (b *Buffer) CopyTo(from, to int, dst *Buffer, at int) (int, error) {
	from, to = b.Clamp(from), b.Clamp(to)

	if dst == b {
		at = b.Clamp(at)
		if at > from && at < to {
			return at, ErrOverlap
		}
	}

	return dst.insertLines(at, b.Lines(from, to))
}

// MoveTo moves lines from up to to before line at of dst (which may be
// b), numbered for their new place, and reports the first one's index in
// dst. A place inside the range itself is ErrOverlap. A move that fails
// for want of line numbers moves nothing.
func (b *Buffer) MoveTo(from, to int, dst *Buffer, at int) (int, error) {
	from, to = b.Clamp(from), b.Clamp(to)
	at = dst.Clamp(at)

	if from >= to {
		return at, nil
	}

	if dst == b {
		if at > from && at < to {
			return at, ErrOverlap
		}

		if at == from || at == to {
			// The lines are where they are going.
			return from, nil
		}
	}

	// Kept to put back if the lines can't be numbered in their new place.
	lines, cur := append([]Line(nil), b.lines...), b.cur

	moved := b.Delete(from, to)

	if dst == b && at > from {
		at -= to - from
	}

	first, err := dst.insertLines(at, moved)
	if err != nil {
		b.lines, b.cur = lines, cur
	}

	return first, err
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
func (b *Buffer) Split(i, col int) error {
	if !b.ensure(i) {
		return nil
	}

	t := b.lines[i].Text
	col = column(col, len(t))

	if _, err := b.insertLines(i+1, []Line{{Text: t[col:]}}); err != nil {
		return err
	}

	b.lines[i].Text = t[:col]

	return nil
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
