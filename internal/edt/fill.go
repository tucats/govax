package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is FILL and TAB ADJUST, line mode's formatting commands
// (testdata/edt167's L01, A01, and X06), and the settings they read: SET
// WRAP and SET TAB.

// noWrap is the session's wrap when SET NOWRAP is in effect, as it is
// when a session starts (L01's SHOW WRAP: "nowrap").
const noWrap = -1

// columns is how many columns text takes on a terminal, each tab taking
// it to the next tab stop (8 columns, whatever SET TAB says: SET TAB is
// only how far TAB ADJUST moves an indent).
func columns(text string) int {
	col := 0

	for i := 0; i < len(text); i++ {
		if text[i] == '\t' {
			col = (col/tabStop + 1) * tabStop
		} else {
			col++
		}
	}

	return col
}

// screenWidth is the width EDT takes the screen to be: SET SCREEN's,
// else the terminal's, else 80.
func (s *session) screenWidth() int {
	if s.screen > 0 {
		return s.screen
	}

	if w, _ := s.term.Size(); w > 0 {
		return w
	}

	return 80
}

// fillWidth is the most columns FILL puts on a line: SET WRAP's, else
// the screen's width less one (L01: 79 at 80 columns, 29 at SET SCREEN
// 30).
func (s *session) fillWidth() int {
	if s.wrap != noWrap {
		return s.wrap
	}

	return s.screenWidth() - 1
}

// fillCommand is FILL [=buffer] [range]: the range's text made into
// lines as long as the width allows (fillWidth). FILL says nothing;
// with no range it needs a select range, which line mode never has
// (L01's FILL and FILL SELECT: "No select range active"). A buffer
// named alone is the whole buffer, and FILL goes to it.
func (s *session) fillCommand(sc *scanner) (bool, *cmdError) {
	r, err := s.formatRange(sc)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	b := s.selectBuffer(r.buf)

	from, to, ok := r.span()
	if !ok {
		return false, nil
	}

	f := filler{buf: b, width: s.fillWidth()}
	b.SetCurrent(f.fill(from, to))

	return false, nil
}

// formatRange reads FILL's or TAB ADJUST's buffer and range: a buffer
// named alone is the whole buffer; neither is "No select range active",
// said alone (L01, A01), as is SELECT.
func (s *session) formatRange(sc *scanner) (lineList, *cmdError) {
	named, err := s.bufferSpec(sc)
	if err != nil {
		return lineList{}, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		if err.msg == errNoSelect {
			err = &cmdError{msg: errNoSelect, bare: true}
		}

		return lineList{}, err
	}

	if given {
		return r, nil
	}

	if named == nil {
		return lineList{}, &cmdError{msg: errNoSelect, bare: true}
	}

	return lineList{buf: b, lines: spanOf(0, b.Len())}, nil
}

// filler is one FILL's work on a buffer.
type filler struct {
	buf   *buffer.Buffer
	width int
}

// fill fills lines from through to (indices) and reports the index of
// the line after them, which FILL makes the current line (L01's TYPE .
// after FILL 1 THRU 6 is line 7).
//
// A line empty or of blanks ends a paragraph and stays as it is; each
// paragraph between is filled on its own (fillParagraph).
func (f *filler) fill(from, to int) int {
	i := from

	for i <= to {
		line, ok := f.buf.Line(i)
		if !ok {
			break
		}

		if isBlankLine(line.Text) {
			i++

			continue
		}

		end := i
		for end+1 <= to {
			next, ok := f.buf.Line(end + 1)
			if !ok || isBlankLine(next.Text) {
				break
			}

			end++
		}

		made := f.fillParagraph(i, end)
		f.buf.Replace(i, end+1, made)

		to += len(made) - (end + 1 - i)
		i += len(made)
	}

	return i
}

// isBlankLine reports whether text is empty or only blanks, which end a
// paragraph (L01's line of three blanks).
func isBlankLine(text string) bool {
	return strings.Trim(text, " ") == ""
}

// fillWord is a word of a paragraph: its text, the blanks before it
// (one between lines, those typed within one), and the index in the
// paragraph of the line it came from.
type fillWord struct {
	sep, text string
	line      int
}

// paragraphWords is a paragraph's words and its first line's indent.
// Words part at blanks only: a tab is part of the word it is in.
func paragraphWords(texts []string) (indent string, words []fillWord) {
	for k, text := range texts {
		trimmed := strings.TrimLeft(text, " ")
		if k == 0 {
			indent = text[:len(text)-len(trimmed)]
		}

		text = strings.TrimRight(trimmed, " ")

		sep := ""
		if len(words) > 0 {
			sep = " "
		}

		for text != "" {
			end := strings.IndexByte(text, ' ')
			if end < 0 {
				end = len(text)
			}

			words = append(words, fillWord{sep: sep, text: text[:end], line: k})

			rest := strings.TrimLeft(text[end:], " ")
			sep = text[end : len(text)-len(rest)]
			text = rest
		}
	}

	return indent, words
}

// fillParagraph makes the lines that fill lines first through last, a
// paragraph, and numbers them.
//
// The words go on a line while they fit in the width (a line exactly as
// wide is full and goes out at once); the first that doesn't starts the
// next line. A word wider than the width goes out on a line of its own
// as soon as it is read. The blanks after a line's last word go out
// with it, less one, as far as the width allows ("dddddddd. " from two
// blanks after a period), and the paragraph's last line ends in one
// blank where it fits. The first line keeps its indent.
//
// The numbers follow how EDT works through the paragraph: each line
// made is put after the one made before it (or the line before the
// paragraph) and before the first old line it hasn't yet removed,
// numbered by buffer.FillNumber; an old line is removed once a word
// from a line after it is read, and at the paragraph's end all are.
func (f *filler) fillParagraph(first, last int) []buffer.Line {
	old := f.buf.Lines(first, last+1)

	texts := make([]string, len(old))
	for k, l := range old {
		texts[k] = l.Text
	}

	var prev buffer.Number

	if first > 0 {
		line, _ := f.buf.Line(first - 1)
		prev = line.Num
	}

	after, hasAfter := f.buf.Line(last + 1)

	var made []buffer.Line

	// removed is how many of the old lines are gone: those before it.
	removed := 0

	emit := func(text string, reading int) {
		removed = max(removed, reading)

		next, hasNext := after.Num, hasAfter
		if removed < len(old) {
			next, hasNext = old[removed].Num, true
		}

		prev = buffer.FillNumber(prev, next, hasNext)
		made = append(made, buffer.Line{Num: prev, Text: text})
	}

	indent, words := paragraphWords(texts)

	line, have := "", false

	for _, w := range words {
		switch {
		case !have:
			line, have = w.text, true
			if len(made) == 0 {
				line = indent + line
			}

		case columns(w.text) > f.width:
			emit(f.cut(line+w.sep[1:]), w.line)
			line = w.text

		case columns(line+w.sep+w.text) <= f.width:
			line += w.sep + w.text

		default:
			emit(f.cut(line+w.sep[1:]), w.line)
			line = w.text
		}

		if columns(line) >= f.width {
			emit(line, w.line)
			have = false
		}
	}

	if have {
		emit(f.cut(line+" "), len(old))
	}

	return made
}

// cut drops blanks from the end of text until it fits the width.
func (f *filler) cut(text string) string {
	for columns(text) > f.width && strings.HasSuffix(text, " ") {
		text = text[:len(text)-1]
	}

	return text
}

// tabCommand is TAB ADJUST [-]n [=buffer] [range] (A01): each line's
// indent moved n of SET TAB's steps, not below column 0, and written as
// tabs, then blanks; an empty line gets one too. Without SET TAB it does
// nothing. ADJUST may be shortened to A ("TA A 1 7"); any other word is
// "Unrecognized command" ("TAB 1 7"). With no count it is "Numeric value
// required", with no range "No select range active".
func (s *session) tabCommand(sc *scanner) (bool, *cmdError) {
	sc.blanks()
	start := sc.pos

	if w, ok := sc.commandWord(); !ok || w == "" || !abbreviates(w, "ADJUST", 1) {
		return false, &cmdError{msg: errUnrecognized, pos: start}
	}

	n, err := signedCount(sc)
	if err != nil {
		return false, err
	}

	r, err := s.formatRange(sc)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	if s.tabSize == 0 {
		return false, nil
	}

	b := s.selectBuffer(r.buf)

	lines := r.existing()
	for _, i := range lines {
		line, _ := b.Line(i)
		b.SetText(i, adjustIndent(line.Text, n*s.tabSize))
	}

	// The current line: the range's first (unconfirmed; A01 adjusts one
	// line at a time, and TYPE . after TAB ADJUST 1 2 is line 2).
	if len(lines) > 0 {
		b.SetCurrent(lines[0])
	}

	return false, nil
}

// signedCount reads TAB ADJUST's count, a number with or without a
// sign, "Numeric value required" if there is none.
func signedCount(sc *scanner) (int, *cmdError) {
	sc.blanks()
	at := sc.pos

	sign := 1

	switch sc.peek() {
	case '-':
		sign = -1
		sc.pos++
	case '+':
		sc.pos++
	}

	n, err := strconv.Atoi(sc.digits())
	if err != nil {
		sc.pos = at

		return 0, &cmdError{msg: errNumeric, pos: at}
	}

	return sign * n, nil
}

// adjustIndent moves text's indent, its leading blanks and tabs as
// columns, by shift columns, not below 0, and writes it as tabs, then
// blanks (A01's TABBED.TXT: 12 columns are a tab and four blanks).
func adjustIndent(text string, shift int) string {
	rest := strings.TrimLeft(text, " \t")
	indent := max(0, columns(text[:len(text)-len(rest)])+shift)

	return strings.Repeat("\t", indent/tabStop) + strings.Repeat(" ", indent%tabStop) + rest
}

// errIllegal is a number out of a setting's bounds, said alone.
const errIllegal = "Numeric value illegal"

// maxWidth is the largest SET WRAP or SET TAB value (unconfirmed for
// TAB; WRAP's is the phase doc's G02).
const maxWidth = 255

// setWidth is SET WRAP n and SET TAB n (SET TAB 0 is NOTAB: A01's SHOW
// TAB after it is "notab").
func (s *session) setWidth(sc *scanner, param string) *cmdError {
	n, err := count(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	if n > maxWidth {
		return &cmdError{msg: errIllegal, bare: true}
	}

	if param == "WRAP" {
		s.wrap = n
	} else {
		s.tabSize = n
	}

	return nil
}

// wrapShown is SHOW WRAP's text: the width, or "nowrap" (L01).
func (s *session) wrapShown() string {
	if s.wrap == noWrap {
		return "nowrap"
	}

	return strconv.Itoa(s.wrap)
}

// tabShown is SHOW TAB's text (A01): "notab", or the size and the tab
// level, which only the screen modes' keys change.
func (s *session) tabShown() string {
	if s.tabSize == 0 {
		return "notab"
	}

	return "tab size " + strconv.Itoa(s.tabSize) + "; tab level 1"
}
