package edt

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is the nokeypad verbs that change text (the phase doc's
// subtasks 4 and 5): D and R, I, the circumflex, ASC, DATE, CHGC, CHGL,
// CHGU, and the undeletes, over a buffer's text as pieces: a text that
// may hold line terminators is its lines, a terminator between each two,
// so "vo", a terminator, and nothing is {"vo", ""}.

// The message ASC gives past 255 (testdata/edt168b's I01); line mode's
// errNoSelect is SR's with no select range.
const errCharCode = "Invalid character code"

// deleteRange removes the text from a up to b, a before b, and gives it
// as pieces. Across a terminator, a's line keeps its number and takes the
// rest of b's (edt168b's U01: `1 ...line oneBravo`), unless the delete
// began at a line's start: then b's line keeps its own (U01: DL of line 1
// left `2 Bravo`). To the buffer's end,
// a's line goes too if it went whole, and keeps the text before a if not:
// the last line keeps its terminator (D01: DC on an empty last line
// emptied the buffer; U01: -DC at [EOB] took the last terminator and left
// the text as it was).
func (w walker) deleteRange(a, b pos) []string {
	if !a.before(b) {
		return []string{""}
	}

	ta, _ := w.text(a.line)

	if a.line == b.line {
		w.b.SetText(a.line, ta[:a.col]+ta[b.col:])

		return []string{ta[a.col:b.col]}
	}

	pieces := []string{ta[a.col:]}

	for i := a.line + 1; i < b.line; i++ {
		t, _ := w.text(i)
		pieces = append(pieces, t)
	}

	tb, ok := w.text(b.line)
	if !ok {
		pieces = append(pieces, "")
		w.b.Delete(a.line+1, b.line)

		if a.col == 0 {
			w.b.Delete(a.line, a.line+1)
		} else {
			w.b.SetText(a.line, ta[:a.col])
		}

		return pieces
	}

	pieces = append(pieces, tb[:b.col])

	if a.col == 0 {
		w.b.SetText(b.line, tb[b.col:])
		w.b.Delete(a.line, b.line)

		return pieces
	}

	w.b.SetText(a.line, ta[:a.col]+tb[b.col:])
	w.b.Delete(a.line+1, b.line+1)

	return pieces
}

// insertSplit puts pieces into the buffer at p as text typed there: the
// line split at each terminator keeps its number for its first part, the
// lines after it numbered as INSERT numbers them (U01: UNDC of a
// terminator split `Bravo[C]harlie` into 2 and 3). It gives the place
// after the text.
func (w walker) insertSplit(p pos, pieces []string) pos {
	t, ok := w.text(p.line)
	if !ok {
		return w.insertAtEnd(pieces)
	}

	last := len(pieces) - 1
	if last == 0 {
		w.b.SetText(p.line, t[:p.col]+pieces[0]+t[p.col:])

		return pos{p.line, p.col + len(pieces[0])}
	}

	w.b.SetText(p.line, t[:p.col]+pieces[0])

	after := append([]string(nil), pieces[1:last]...)
	after = append(after, pieces[last]+t[p.col:])
	w.b.Insert(p.line+1, after)

	return pos{p.line + last, len(pieces[last])}
}

// insertLines puts pieces into the buffer at p as whole lines: those
// ending in a terminator go before p's line, numbered between it and the
// line before, the text before p joining the first of them; p's line
// keeps its number, the last, partial piece joining its start (Y04: PASTE
// into `ho| final line`, line 6, made `5.1 hoBravoDelta` and `6 Ec final
// line`; U01: UNDL of a line at Bravo's start made it 1, Bravo 2). The
// numbers are the first of count lines' numbered as a block: UNDL counts
// its whole lines, PASTE every piece (pasteVerb). It gives the place
// after the text.
func (w walker) insertLines(p pos, pieces []string, count int) pos {
	t, ok := w.text(p.line)
	if !ok {
		return w.insertAtEnd(pieces)
	}

	last := len(pieces) - 1
	if last == 0 {
		return w.insertSplit(p, pieces)
	}

	before := append([]string(nil), pieces[:last]...)
	before[0] = t[:p.col] + before[0]

	w.b.SetText(p.line, pieces[last]+t[p.col:])
	w.b.Insert(p.line, before)

	if count > len(before) {
		var prev buffer.Number
		if p.line > 0 {
			l, _ := w.b.Line(p.line - 1)
			prev = l.Num
		}

		next, _ := w.b.Line(p.line + len(before))
		for i, n := range buffer.Numbering(prev, next.Num, true, count)[:len(before)] {
			w.b.SetNumber(p.line+i, n)
		}
	}

	return pos{p.line + last, len(pieces[last])}
}

// insertAtEnd puts pieces at [EOB]: each a line, numbered after the last,
// a last piece that is empty leaving none. It gives the place after the
// text: the end of a last, partial line (Y04: `Ec[<CR>]`), or [EOB].
func (w walker) insertAtEnd(pieces []string) pos {
	lines := pieces
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	if len(lines) == 1 && lines[0] == "" && len(pieces) == 1 {
		return w.end()
	}

	at := w.b.Len()
	w.b.Insert(at, lines)

	if len(lines) < len(pieces) {
		return w.end()
	}

	return pos{at + len(lines) - 1, len(lines[len(lines)-1])}
}

// verbRange is a verb's entity as a range: from the cursor to where n of
// the entity go (the select range for SR), in order; target is where the
// cursor's move would end, and err the move's error (Decision 4).
func (s *session) verbRange(c *nkCommand) (w walker, from, to, target pos, err *nkError) {
	w, p := s.cursor()

	if c.ent.name == "SR" {
		if f, ok := s.foundAtCursor(w, p); ok && !s.nk.selOK {
			// No select range: the search string, the cursor where the
			// last search left it (edt170b's F02: SUBS's CUTSR).
			s.nk.found = foundString{}

			return w, f.at, f.end, p, nil
		}

		if !s.nk.selOK || s.nk.selBuf != w.b {
			return w, p, p, p, &nkError{errNoSelect}
		}

		mark := w.clamp(s.nk.sel)
		s.nk.selOK = false

		if mark.before(p) {
			return w, mark, p, p, nil
		}

		return w, p, mark, p, nil
	}

	target, err = s.nkTarget(w, p, c.ent, c.sign)

	if target.before(p) {
		return w, target, p, target, err
	}

	return w, p, target, target, err
}

// takeRange is verbRange for the verbs that take text out (D, R, CUT,
// and APPEND): W going forward from inside a word takes the whole word.
// CUTW from `Bra[v]o` cut `Bravo`, DW from `Cha[r]lie line` left
// `[l]ine` (edt168d's Z01, Z02; edt168c's Y04). EW starts at the cursor
// (`li[n]e three` DEW left `li[t]hree`), and so does CHGCW (edt168b's
// C01: `m[A]ynard` became `mAYNARD`).
func (s *session) takeRange(c *nkCommand) (w walker, from, to, target pos, err *nkError) {
	w, from, to, target, err = s.verbRange(c)

	if c.ent.name == "W" && to == target {
		from = wordStart(w, from)
	}

	return w, from, to, target, err
}

// wordStart is the start of the word p is inside: p itself unless p and
// the character before it are both a word's letters. From the blanks
// after a word, or a word's first letter, it is p (unconfirmed for the
// blanks: no case cut from them).
func wordStart(w walker, p pos) pos {
	if w.class(p) != wordText {
		return p
	}

	for {
		q, ok := w.prev(p)
		if !ok || w.class(q) != wordText {
			return p
		}

		p = q
	}
}

// repeats is how many times a verb's command runs: its count times its
// entity's (C01: 3CHGCC and CHGC3C do the same).
func repeats(c *nkCommand) int {
	n := 1
	if c.count >= 0 {
		n = c.count
	}

	if c.ent.count >= 0 && c.ent.name != "SR" {
		n *= c.ent.count
	}

	return n
}

// single is c with its counts taken off, for one of its repeats.
func single(c *nkCommand) *nkCommand {
	one := *c
	one.count = -1
	one.ent.count = -1

	return &one
}

// deleteVerb is D, and R in hardcopy change mode (Decision 7): the text
// from the cursor to where the entity goes deleted, the cursor at its
// start, the delete buffer of its entity filled. A count deletes one
// entity at a time, so the buffer holds the last (the manual). An entity
// that errs deletes nothing, the cursor at the end it reached (D01:
// -DW from `fox[I]t`).
func deleteVerb(s *session, c *nkCommand) *nkError {
	for range repeats(c) {
		w, from, to, target, err := s.takeRange(single(c))
		if err != nil {
			if err.msg != errNoSelect {
				s.placeCursor(w, target)
			}

			return err
		}

		text := w.deleteRange(from, to)
		s.placeCursor(w, w.clamp(from))
		s.nk.fillDeleted(c.ent.name, text, target == from && from != to)
	}

	return nil
}

// insertVerb is I: its text before the cursor, which stays on its
// character, count times (I01). I alone inserts nothing (Decision 7). On
// the screen, I's text with no ^Z goes on in the insert state, and one
// with its ^Z ends with SET WRAP's break (screenmode.go).
func insertVerb(s *session, c *nkCommand) *nkError {
	err := s.insertText(strings.Repeat(c.text, max(c.count, 1)))
	if err != nil || !s.onScreen() {
		return err
	}

	if c.open {
		s.nk.inserting = true

		return errStop
	}

	s.wrapInsert()

	return nil
}

// replaceVerb is R: D, and on the screen the insert state after it, the
// rest of the line not read (unconfirmed: I01's BR RW ended its line).
// In hardcopy change mode it is D alone (Phase 168's Decision 7).
func replaceVerb(s *session, c *nkCommand) *nkError {
	if err := deleteVerb(s, c); err != nil || !s.onScreen() {
		return err
	}

	s.nk.inserting = true

	return errStop
}

// insertText puts text, with no terminator in it, before the cursor.
func (s *session) insertText(text string) *nkError {
	if text == "" {
		return nil
	}

	w, p := s.cursor()
	s.placeCursor(w, w.insertSplit(p, []string{text}))

	return nil
}

// circumflexVerb is ^c: the control character, count times (I01's 3^A).
// ^M is a line break, as RETURN is (testdata/edt170's I01: Ctrl/M, whose
// preset is ^M., split the line; OPEN LINE's (^M-C) needs it so).
func circumflexVerb(s *session, c *nkCommand) *nkError {
	if c.code != '\r' {
		return s.insertText(strings.Repeat(string([]byte{c.code}), max(c.count, 1)))
	}

	for range max(c.count, 1) {
		w, p := s.cursor()
		s.placeCursor(w, w.insertSplit(p, []string{"", ""}))
	}

	return nil
}

// ascVerb is nASC: code n, none being NUL (I01's ASC is ^@), 256 and
// more "Invalid character code".
func ascVerb(s *session, c *nkCommand) *nkError {
	code := max(c.count, 0)
	if code > 0xFF {
		return &nkError{errCharCode}
	}

	return s.insertText(string([]byte{byte(code)}))
}

// dateVerb is DATE: a blank, the date and time as VMS's $ASCTIM gives
// them without the hundredths, and a blank, before the cursor (I01's
// ` 11-DEC-2026 21:12:13 `; Decision 10).
func dateVerb(s *session, _ *nkCommand) *nkError {
	return s.insertText(" " + asctime(s.now()) + " ")
}

// now is the session's clock.
func (s *session) now() time.Time {
	if s.opts.Now != nil {
		return s.opts.Now()
	}

	return time.Now()
}

// asctime is t as $ASCTIM gives it, to the second: dd-MMM-yyyy hh:mm:ss,
// a day below 10 with a blank before it.
func asctime(t time.Time) string {
	return fmt.Sprintf("%2d-%s-%04d %02d:%02d:%02d", t.Day(), strings.ToUpper(t.Format("Jan")),
		t.Year(), t.Hour(), t.Minute(), t.Second())
}

// caseVerb is CHGC, CHGL, or CHGU: the letters between the cursor and
// where the entity goes changed, the cursor where the entity goes (C01:
// forward after them, backward at their start). SR with no select range
// follows CHNGCASE's chart (caseChart).
func caseVerb(how caseChange) nkVerb {
	return func(s *session, c *nkCommand) *nkError {
		if c.ent.name == "SR" && !s.nk.selOK {
			return s.caseChart(c, how)
		}

		for range repeats(c) {
			w, from, to, target, err := s.verbRange(single(c))
			if err != nil {
				if err.msg != errNoSelect {
					s.placeCursor(w, target)
				}

				return err
			}

			w.changeCase(from, to, how)

			if c.ent.name == "SR" {
				target = to
			}

			s.placeCursor(w, target)
		}

		return nil
	}
}

// foundAtCursor is the string the last search found, when the cursor is
// where that search left it: on its start under SET SEARCH BEGIN, after
// its end under END (Decision 8 of docs/planning/PHASE-170 - EDT keypad
// mode.md). SR with no select range is that string: CHNGCASE's chart
// (C02) and SUBS (edt170b's F02) show it; for the other verbs that take
// SR it is unconfirmed.
func (s *session) foundAtCursor(w walker, p pos) (foundString, bool) {
	f := s.nk.found
	if f.buf != w.b || s.searchString == "" {
		return foundString{}, false
	}

	if s.set.Search.end && p == f.end || !s.set.Search.end && p == f.at {
		return f, true
	}

	return foundString{}, false
}

// caseChart is CHGCSR, CHGLSR, and CHGUSR with no select range (the
// manual's CHNGCASE chart, C02): the search string if the cursor is on it
// just after a search (SET SEARCH BEGIN, the cursor then after it) or
// after it (END, the cursor then on its first character); otherwise n
// letters, one by default, from the cursor forward (the cursor after
// them) or to its left backward (the cursor on the leftmost).
func (s *session) caseChart(c *nkCommand, how caseChange) *nkError {
	w, p := s.cursor()

	if f, ok := s.foundAtCursor(w, p); ok {
		// The cursor goes to the string's other end.
		w.changeCase(f.at, f.end, how)
		s.nk.found = foundString{}

		if s.set.Search.end {
			s.placeCursor(w, f.at)
		} else {
			s.placeCursor(w, f.end)
		}

		return nil
	}

	n := max(c.count, 1)
	dir := s.direction(0, 0, c.sign)

	q := p
	for range n {
		var ok bool

		if dir < 0 {
			q, ok = w.prev(q)
		} else {
			q, ok = w.next(q)
		}

		if !ok {
			break
		}
	}

	if dir < 0 {
		w.changeCase(q, p, how)
	} else {
		w.changeCase(p, q, how)
	}

	s.placeCursor(w, q)

	return nil
}

// The delete buffers, by the entity whose delete fills each (the
// manual's D): C the character buffer; W, BW, EW the word buffer; L, BL,
// EL, NL the line buffer.
const (
	delChar = iota
	delWord
	delLine
)

// deleteBuffer is the delete buffer an entity's delete fills, -1 for
// none.
func deleteBuffer(ent string) int {
	switch ent {
	case "C":
		return delChar
	case "W", "BW", "EW":
		return delWord
	case "L", "BL", "EL", "NL":
		return delLine
	}

	return -1
}

// deletedText is a delete buffer: the text, and whether the delete went
// backward, which says where an undelete leaves the cursor.
type deletedText struct {
	pieces []string
	back   bool
}

// fillDeleted puts a delete's text in its entity's buffer. A failed
// delete changes none (U01: -DC at the top, then UNDC, put back the DC
// before's A).
func (n *nkState) fillDeleted(ent string, pieces []string, back bool) {
	if i := deleteBuffer(ent); i >= 0 {
		n.deleted[i] = deletedText{pieces: pieces, back: back}
	}
}

// joinPieces is a's text followed by b's.
func joinPieces(a, b []string) []string {
	out := append([]string(nil), a[:len(a)-1]...)
	out = append(out, a[len(a)-1]+b[0])

	return append(out, b[1:]...)
}

// undeleteVerb is UNDC, UNDW, or UNDL: the buffer's text put back before
// the cursor count times, a terminator as a line break (U01). After a
// forward delete the cursor is on the first character put back; after a
// backward one, after the text. With nothing deleted they do nothing. A
// line buffer's text at a line's start goes back as whole lines
// (insertLines); inside a line, and the others' anywhere, as typed
// (insertSplit), the line keeping its number for its first part (edt168d's
// Z04: UNDL at `Alp[h]a line one`, line 1, made `1 AlpBravo` and `2 ha
// line one`).
func undeleteVerb(which int) nkVerb {
	return func(s *session, c *nkCommand) *nkError {
		d := s.nk.deleted[which]
		if d.pieces == nil {
			return nil
		}

		text := d.pieces
		for range max(c.count, 1) - 1 {
			text = joinPieces(text, d.pieces)
		}

		w, p := s.cursor()

		var end pos
		if which == delLine && p.col == 0 {
			end = w.insertLines(p, text, len(text)-1)
		} else {
			end = w.insertSplit(p, text)
		}

		if d.back {
			s.placeCursor(w, end)
		} else {
			s.placeCursor(w, w.clamp(p))
			s.afterPut(end)
		}

		return nil
	}
}

// clssVerb is CLSS: the search string emptied (the manual), so CHGCSR no
// longer finds the cursor on it (C02).
func clssVerb(s *session, _ *nkCommand) *nkError {
	s.searchString = ""
	s.nk.found = foundString{}

	return nil
}
