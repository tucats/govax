package edt

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is line mode's range specifier (the manual's Part III, and
// testdata/edt167's R01, R02, and X03, which show the forms the manual
// leaves out). A range names lines of a buffer:
//
//	.  4  2.5  BEGIN  END            one line (a number: the first line
//	"text"  -"text"                  numbered at or after it); a string
//	+3  -2  +  -                     searched for, forwards or back; lines
//	                                 on or back from the current one
//	"Lunch"-1  BEGIN+2  25 -5        any of those, plus or minus lines
//	2 THRU 5  2:5                    from one line to another
//	2 FOR 3  2 # 3                   so many lines from one
//	WHOLE  REST  BEFORE              the buffer; from the current line
//	                                 on; the lines before it
//	r ALL "text"  ALL "text"         r's lines holding text (r WHOLE if
//	                                 left out)
//	r1 AND r2  1,3,6                 the lines of each, in the order given
//	LAST                             the line current before the last
//	                                 change of buffer
//
// A range is a list of lines, not always a span (ALL's, AND's), each line
// by its index in the buffer; the index Len() is the buffer's end, which
// TYPE shows as [EOB] (the phase doc's Decision 2). A word may follow a
// "%" (%WHOLE), as it must in the implied TYPE.
//
// The words are whole words: THR and THROUGH aren't THRU (R02).

// The reasons a range can't be taken (R01, R02).
const (
	errQuoted   = "Quoted string required"
	errNumeric  = "Numeric value required"
	errNoSelect = "No select range active"

	// errOriginal is ORIGINAL's, a range of EDTs before V3.
	errOriginal = "ORIGINAL line numbers no longer an EDT feature\nNo such line"
)

// lineList is a range: the buffer its lines are in, their indices in the
// order the range names them, and the line the current line becomes
// (its first: for ALL, the first of the lines searched, not the first
// found).
type lineList struct {
	buf   *buffer.Buffer
	lines []int
	first int

	// missing says the range was a single line number that names no line
	// (TYPE 2.5 with no line 2.5), or BEFORE at the first line. TYPE
	// shows the line after it (the first line); the other commands take
	// no lines (R01's COPY 9, edt172's P03).
	missing bool
}

// existing is the range's lines less the buffer's end: the lines a
// command other than TYPE acts on.
func (r lineList) existing() []int {
	if r.missing {
		return nil
	}

	out := make([]int, 0, len(r.lines))

	for _, i := range r.lines {
		if _, ok := r.buf.Line(i); ok {
			out = append(out, i)
		}
	}

	return out
}

// span is the range's lines from the first named to the last, for a
// command that takes a span (FILL, RESEQUENCE), and false for none.
func (r lineList) span() (from, to int, ok bool) {
	lines := r.existing()
	if len(lines) == 0 {
		return 0, 0, false
	}

	from, to = lines[0], lines[0]
	for _, i := range lines {
		from, to = min(from, i), max(to, i)
	}

	return from, to, true
}

// spanOf is the lines from up to to, to included (Len() for the end).
func spanOf(from, to int) []int {
	lines := make([]int, 0, to-from+1)
	for i := from; i <= to; i++ {
		lines = append(lines, i)
	}

	return lines
}

// rangeSpec reads a range of b's lines, reporting false when there is
// none: the command ends, or a qualifier or a word no range has (COPY's
// TO) comes next.
func (s *session) rangeSpec(sc *scanner, b *buffer.Buffer) (lineList, bool, *cmdError) {
	r, ok, err := s.rangeList(sc, b)

	// A range reaching the buffer's end costs change mode its column
	// (edt168b: EXT TYPE WHOLE left the cursor at its line's start, EXT
	// TYPE 1 THRU 2 on its column).
	// Line, not Len, asks, so as to read no more of the input than the
	// range did.
	if ok && err == nil && len(r.lines) > 0 {
		if _, there := r.buf.Line(slices.Max(r.lines)); !there {
			s.nk.endSeen = true
		}
	}

	return r, ok, err
}

// rangeList is rangeSpec's range, read.
func (s *session) rangeList(sc *scanner, b *buffer.Buffer) (lineList, bool, *cmdError) {
	if sc.ended() || sc.peek() == '/' {
		return lineList{}, false, nil
	}

	save := sc.pos

	r, given, err := s.rangeItem(sc, b)
	if err != nil || !given {
		sc.pos = save

		return lineList{}, false, err
	}

	// LAST is a range of its own (X03: LAST THRU 7 is refused).
	if r.buf != b {
		return r, true, nil
	}

	for {
		sc.blanks()
		save := sc.pos

		switch {
		case sc.peek() == ',':
			sc.pos++
		case isLetter(sc.peek()) && sc.word() == "AND":
		default:
			sc.pos = save

			return r, true, nil
		}

		sc.blanks()
		at := sc.pos

		more, given, err := s.rangeItem(sc, b)
		if err != nil {
			return lineList{}, false, err
		}

		if !given {
			return lineList{}, false, &cmdError{msg: errUnexpected, pos: at}
		}

		r.lines = append(r.lines, more.lines...)
		r.missing = false
	}
}

// rangeItem reads one range of a list (the parts AND and commas join).
func (s *session) rangeItem(sc *scanner, b *buffer.Buffer) (lineList, bool, *cmdError) {
	sc.blanks()

	save := sc.pos
	if sc.peek() == '%' {
		sc.pos++
	}

	cur := b.Current()
	r := lineList{buf: b}

	if isLetter(sc.peek()) {
		at := sc.pos

		switch sc.word() {
		case "WHOLE":
			r.lines, r.first = spanOf(0, b.Len()), 0

			return s.allClause(sc, r)

		case "REST":
			r.lines, r.first = spanOf(cur, b.Len()), cur

			return s.allClause(sc, r)

		case "BEFORE":
			// At the first line, TYPE BEFORE shows that line (R02's
			// %BEFORE), but it is no lines for the other commands:
			// DELETE BEFORE there is "No lines deleted" (testdata/edt172's
			// P03), as for a number naming no line.
			last := max(cur-1, 0)
			r.lines, r.first = spanOf(0, last), 0
			r.missing = cur == 0

			return s.allClause(sc, r)

		case "ALL":
			sc.pos = at
			r.lines, r.first = spanOf(0, b.Len()), 0

			return s.allClause(sc, r)

		case "LAST":
			return s.lastLine(), true, nil

		case "SELECT":
			return s.selectRange(b)

		case "ORIGINAL":
			sc.blanks()
			sc.digits()

			return lineList{}, false, &cmdError{msg: errOriginal, current: true}

		case "BEGIN", "END":
			sc.pos = at
		default:
			// Not a range's word: COPY's TO, or what TYPE refuses.
			sc.pos = save

			return lineList{}, false, nil
		}
	}

	if !startsLine(sc) {
		sc.pos = save

		return lineList{}, false, nil
	}

	first, number, err := s.line(sc, b, cur, false)
	if err != nil {
		return lineList{}, false, err
	}

	r.first = first

	sc.blanks()
	save = sc.pos

	var word string
	if sc.peek() == ':' {
		sc.pos++
		word = "THRU"
	} else if isLetter(sc.peek()) {
		word = sc.word()
	}

	switch word {
	case "THRU":
		// TYPE 2 THRU is TYPE 2 (testdata/edt166's C01).
		if sc.ended() || sc.peek() == '/' {
			r.lines = []int{first}

			return r, true, nil
		}

		last, _, err := s.line(sc, b, first, true)
		if err != nil {
			// A string not found leaves the current line at the
			// range's first (R02's TYPE 3 THRU "zzz").
			if err.msg == errNotFound {
				b.SetCurrent(first)
			}

			return lineList{}, false, err
		}

		// A range backwards is its first line for TYPE (TYPE 5 THRU 2),
		// and no lines for the others (testdata/edt167's M01: MOVE 2
		// THRU 4 TO 3 with neither 2 nor 3, the 4 the line before 4.1).
		r.lines = spanOf(first, max(last, first))
		r.missing = last < first

	case "FOR":
		n, err := count(sc)
		if err != nil {
			return lineList{}, false, err
		}

		// FOR 0 is one line; a count past the end stops at it (R01).
		r.lines = spanOf(first, b.Clamp(first+max(n, 1)-1))

	default:
		sc.pos = save

		if sc.peek() == '#' {
			sc.pos++

			n, err := count(sc)
			if err != nil {
				return lineList{}, false, err
			}

			r.lines = spanOf(first, b.Clamp(first+max(n, 1)-1))

			break
		}

		r.lines = []int{first}
		r.missing = number
	}

	return s.allClause(sc, r)
}

// count reads FOR's or #'s count of lines.
func count(sc *scanner) (int, *cmdError) {
	sc.blanks()
	at := sc.pos

	n, err := strconv.Atoi(sc.digits())
	if err != nil {
		return 0, &cmdError{msg: errNumeric, pos: at}
	}

	return n, nil
}

// allClause reads an ALL "text" after a range, if there is one, keeping
// of r's lines those that hold the text (none: the range is empty, which
// TYPE shows as [EOB]).
func (s *session) allClause(sc *scanner, r lineList) (lineList, bool, *cmdError) {
	sc.blanks()
	save := sc.pos

	if !isLetter(sc.peek()) || sc.word() != "ALL" {
		sc.pos = save

		return r, true, nil
	}

	sc.blanks()

	if q := sc.peek(); q != '"' && q != '\'' {
		return lineList{}, false, &cmdError{msg: errQuoted, pos: sc.pos}
	}

	want := quoted(sc)
	s.searchString = want
	kept := r.lines[:0:0]

	for _, i := range r.lines {
		if l, ok := r.buf.Line(i); ok && s.holds(l.Text, want) {
			kept = append(kept, i)
		}
	}

	r.lines, r.missing = kept, false

	return r, true, nil
}

// lastLine is LAST: the line current in the buffer that was current
// before the last change of buffer, or with none since the session
// began, the current line (X03).
func (s *session) lastLine() lineList {
	b := s.buffers.Current()
	if s.previous != "" {
		if p := s.buffers.Get(s.previous); p != nil {
			b = p
		}
	}

	return lineList{buf: b, lines: []int{b.Current()}, first: b.Current()}
}

// startsLine reports whether the scanner is at one line of a range: a
// number, ".", a string, "+" or "-", or BEGIN or END.
func startsLine(sc *scanner) bool {
	c := sc.peek()
	if isDigit(c) || strings.IndexByte(`."'+-`, c) >= 0 {
		return true
	}

	save := sc.pos
	w := sc.word()
	sc.pos = save

	return w == "BEGIN" || w == "END"
}

// line reads one line of a range and the lines it is moved by ("Lunch"-1,
// BEGIN+2): its index, and whether it was a line number alone. from is
// where a string's search starts (the current line, or for a range's end
// its first line); a number as a range's end (asEnd) is the last line
// numbered at or before it, so that 2 THRU 99 ends at the last line, not
// [EOB].
func (s *session) line(sc *scanner, b *buffer.Buffer, from int, asEnd bool) (int, bool, *cmdError) {
	sc.blanks()
	start := sc.pos
	cur := b.Current()
	c := sc.peek()

	var (
		i      int
		number bool
	)

	switch {
	case isDigit(c) || c == '.' && sc.pos+1 < len(sc.text) && isDigit(sc.text[sc.pos+1]):
		text := sc.digits()
		if sc.peek() == '.' {
			sc.pos++
			text += "." + sc.digits()
		}

		// A number runs into the word after it (R02's 2THRU3).
		if isLetter(sc.peek()) {
			return 0, false, &cmdError{msg: errUnexpected, pos: sc.pos}
		}

		n, ok := buffer.ParseNumber(text)
		if !ok {
			return 0, false, &cmdError{msg: errUnexpected, pos: start}
		}

		if asEnd {
			// The last line numbered n or less; before the buffer's
			// first line, the range runs backwards (D01's DELETE 1 THRU
			// 3 with 6 the first line).
			if i = b.After(n) - 1; i < 0 {
				return -1, false, nil
			}

			break
		}

		i = b.AtOrAfter(n)

		l, found := b.Line(i)
		number = !found || l.Num != n

	case c == '.':
		sc.pos++
		i = cur

	case c == '"' || c == '\'':
		var err *cmdError
		if i, err = s.search(b, quoted(sc), from, false); err != nil {
			return 0, false, err
		}

	case c == '+' || c == '-':
		sc.pos++

		if q := sc.peek(); q == '"' || q == '\'' {
			var err *cmdError
			if i, err = s.search(b, quoted(sc), from, c == '-'); err != nil {
				return 0, false, err
			}

			break
		}

		i = cur + offset(sc, c)

	default:
		switch sc.word() {
		case "BEGIN":
			i = 0
		case "END":
			i = b.Len()
		default:
			return 0, false, &cmdError{msg: errUnexpected, pos: start}
		}
	}

	// Lines more or fewer: "Calendar"+1, END-1, 25 -5 (the manual).
	for {
		sc.blanks()
		save := sc.pos
		c := sc.peek()

		if c != '+' && c != '-' {
			break
		}

		sc.pos++
		if q := sc.peek(); q == '"' || q == '\'' {
			sc.pos = save

			break
		}

		i += offset(sc, c)
		number = false
	}

	// Clamp reads the input only as far as line i, so that SHOW BUFFER's
	// count of MAIN's lines read is VMS's (testdata/edt167's B01).
	return b.Clamp(i), number && !asEnd, nil
}

// offset reads the count after a "+" or "-" (sign), one if there is none
// (TYPE + is TYPE +1, R02), as lines forward or back.
func offset(sc *scanner, sign byte) int {
	n := 1
	if d := sc.digits(); d != "" {
		n, _ = strconv.Atoi(d)
	}

	if sign == '-' {
		return -n
	}

	return n
}

// quoted reads a quoted string, either quote; one with no closing quote
// is the rest of the line (testdata/edt166's C01).
func quoted(sc *scanner) string {
	quote := sc.text[sc.pos]
	sc.pos++

	end := strings.IndexByte(sc.text[sc.pos:], quote)
	if end < 0 {
		end = len(sc.text) - sc.pos
	}

	text := sc.text[sc.pos : sc.pos+end]
	sc.pos = min(sc.pos+end+1, len(sc.text))

	return text
}

// place is where a string search found its string: the buffer, the
// line's index, and the column in it.
type place struct {
	buf  *buffer.Buffer
	line int
	col  int
}

// lookAfter begins a command's look at the search state: the match FIND
// last kept becomes the one this command's searches begin after, and is
// forgotten unless the command is a FIND that keeps another (findCommand).
// So FIND "Lunch" twice finds the second line holding it, the first
// search ending on the first line (testdata/edt167's F01), while a search
// after any other command begins at the current line's start
// (unconfirmed: which commands besides FIND leave the place after the
// match; subtask 5 has the rest of the search state).
func (s *session) lookAfter() {
	s.after, s.match, s.found = s.match, place{}, place{}
}

// search finds the line of b holding want: on or after line from, or
// (back) before it, noting where it was found (session.found). A search
// forwards from the line FIND last found a string in begins after that
// match (lookAfter).
func (s *session) search(b *buffer.Buffer, want string, from int, back bool) (int, *cmdError) {
	// The string becomes the search string, which SUBSTITUTE and NEXT
	// take when theirs is left out (testdata/edt167b's U01).
	s.searchString = want

	if back {
		for i := b.Clamp(from) - 1; i >= 0; i-- {
			l, _ := b.Line(i)
			if col := s.lastIndex(l.Text, want); col >= 0 {
				s.found = place{buf: b, line: i, col: col}

				return i, nil
			}
		}

		return 0, &cmdError{msg: errNotFound, current: true}
	}

	col := 0
	if s.after.buf == b && s.after.line == from {
		col = s.after.col + 1
	}

	for i := from; ; i++ {
		l, ok := b.Line(i)
		if !ok {
			break
		}

		if col <= len(l.Text) {
			if at := s.index(l.Text, want, col); at >= 0 {
				s.found = place{buf: b, line: i, col: at}

				return i, nil
			}
		}

		col = 0
	}

	return 0, &cmdError{msg: errNotFound, current: true}
}

// selectRange is the range SELECT: the lines change mode's select range
// touches in b, from its first line to its last, the current line
// becoming the first (edt168b's S01: from the top to the start of line
// 3, EXT TYPE SELECT typed lines 1 and 2). A range ending at a line's
// start leaves that line out (unconfirmed beyond S01). With none, "No
// select range active" (Phase 167's R01). The range stays active
// (unconfirmed).
func (s *session) selectRange(b *buffer.Buffer) (lineList, bool, *cmdError) {
	if !s.nk.selOK || s.nk.selBuf != b {
		return lineList{}, false, &cmdError{msg: errNoSelect, current: true}
	}

	w, p := s.cursor()
	from, to := w.clamp(s.nk.sel), p

	if to.before(from) {
		from, to = to, from
	}

	last := to.line
	if to.col == 0 && last > from.line {
		last--
	}

	return lineList{buf: b, lines: spanOf(from.line, last), first: from.line}, true, nil
}
