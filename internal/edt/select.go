package edt

import "github.com/tucats/govax/internal/edt/buffer"

// This file is the nokeypad verbs of the phase doc's subtask 6: the
// select range (SEL, DESEL, TGSEL, SSEL), CUT, APPEND, and PASTE with
// their buffers, KS, and S and SN (testdata/edt168b's S01, B01, B02, and
// edt168c's Y04 and Y05).

// The messages these verbs give (S01, B01).
const (
	errSelectActive = "Select range is already active"
	errPasteCurrent = "Attempt to PASTE current buffer"
	errCutCurrent   = "Attempt to CUT or APPEND to current buffer"
)

// selVerb is SEL: the cursor marked as the select range's one end, the
// cursor being the other. A second SEL is an error (S01).
func selVerb(s *session, _ *nkCommand) *nkError {
	if s.nk.selOK {
		return &nkError{errSelectActive}
	}

	w, p := s.cursor()
	s.nk.sel, s.nk.selBuf, s.nk.selOK = p, w.b, true

	return nil
}

// deselVerb is DESEL: the range ended, if there is one; none says
// nothing (S01).
func deselVerb(s *session, _ *nkCommand) *nkError {
	s.nk.selOK = false

	return nil
}

// tgselVerb is TGSEL: DESEL if a range is active, SEL if not.
func tgselVerb(s *session, c *nkCommand) *nkError {
	if s.nk.selOK {
		return deselVerb(s, c)
	}

	return selVerb(s, c)
}

// sselVerb is SSEL"str": a search, and the string found selected.
// Forward, the cursor ends after the string, the mark at its start;
// backward, the cursor at its start and the mark at its end (S01's
// -SSEL, after which DSR from [EOB] deleted from the string's end).
// `SSEL""` is the search string; not found, the cursor and any range
// stay as they were. A range already active is replaced (unconfirmed).
func sselVerb(s *session, c *nkCommand) *nkError {
	w, p := s.cursor()

	if _, err := s.stringTarget(w, p, c.text, 1, s.direction(0, 0, c.sign)); err != nil {
		return err
	}

	f := s.nk.found
	at, mark := f.end, f.at

	if s.direction(0, 0, c.sign) < 0 {
		at, mark = f.at, f.end
	}

	s.nk.sel, s.nk.selBuf, s.nk.selOK = mark, w.b, true
	s.placeCursor(w, at)

	return nil
}

// cutVerb is CUT or APPEND (add true): the entity's text from the cursor
// moved into a buffer, PASTE unless named, the cursor where the text
// began. A buffer named is made even when the command fails (B02: SUBS's
// CUTSR=DELETE, refused for want of a range, left a buffer DELETE). A
// count is the entity's (CUT2W); a count before the verb multiplies it
// (unconfirmed).
func cutVerb(add bool) nkVerb {
	return func(s *session, c *nkCommand) *nkError {
		target := s.namedBuffer(c.buf)
		if target == s.buffers.Current() {
			return &nkError{errCutCurrent}
		}

		one := *c
		if c.count >= 0 {
			one.ent.count = max(c.ent.count, 1) * c.count
		}

		w, from, to, at, err := s.takeRange(&one)
		if err != nil {
			if err.msg != errNoSelect {
				s.placeCursor(w, at)
			}

			return err
		}

		pieces := w.deleteRange(from, to)
		s.placeCursor(w, w.clamp(from))

		if add {
			appendLines(target, pieces)
		} else {
			cutLines(target, pieces)
		}

		return nil
	}
}

// namedBuffer is the buffer a command names, made if new, or PASTE.
func (s *session) namedBuffer(name string) *buffer.Buffer {
	if name == "" {
		name = buffer.Paste
	}

	return s.buffers.Find(name)
}

// cutLines makes pieces b's lines, one line each: the text cut and a
// terminator after it, so a cut line is that line and an empty one
// (B01). They are numbered as INSERT numbers lines before b's old first
// line, and the old lines then dropped: CUT after CUT gives 1, 2; then
// 0.1, 0.2; then 0.01, 0.02 (B01, Y04; Decision 6).
func cutLines(b *buffer.Buffer, pieces []string) {
	b.Insert(0, pieces)
	b.Delete(len(pieces), b.Len())
}

// appendLines adds pieces after b's lines, numbered after its last; the
// old last line, the partial line the added terminator ends, joins the
// first piece, whose number it takes (Y04: `0.01 Bravo` and APPENDL of
// `Delta` gave `1.01 BravoDelta`, `2.01`; B01's PASTE buffer).
func appendLines(b *buffer.Buffer, pieces []string) {
	n := b.Len()
	if n == 0 {
		b.Insert(0, pieces)

		return
	}

	last, _ := b.Line(n - 1)
	lines := append([]string{last.Text + pieces[0]}, pieces[1:]...)

	b.Insert(n, lines)
	b.Delete(n-1, n)
}

// pasteVerb is PASTE: a buffer's text, PASTE's unless named, put before
// the cursor count times, the cursor after it (B01, Y05). Its lines are
// the text's pieces, the last one's terminator, which CUT added, taken
// off. Whole lines go before the cursor's line, numbered between it and
// the line before as one block, the partial last line counted (Y05's
// 2PASTE of a line gave 0.1 and 0.2 before 1; B01's PASTE between 0 and
// 2.1 then 1 and 2.1 gave 1 and 1.1). PASTE of the current buffer is an
// error, and of a buffer not there makes it and pastes nothing.
func pasteVerb(s *session, c *nkCommand) *nkError {
	from := s.namedBuffer(c.buf)
	if from == s.buffers.Current() {
		return &nkError{errPasteCurrent}
	}

	n := from.Len()
	if n == 0 {
		return nil
	}

	pieces := make([]string, n)
	for i := range n {
		l, _ := from.Line(i)
		pieces[i] = l.Text
	}

	s.nk.ksBack = pasteLength(pieces)

	text := pieces
	for range max(c.count, 1) - 1 {
		text = joinPieces(text, pieces)
	}

	w, p := s.cursor()
	s.placeCursor(w, w.insertLines(p, text, len(text)))

	return nil
}

// pasteLength is how far KS goes back after a backward PASTE of pieces:
// a character each and a break each, and one more if there is a break
// (Decision 14). BACK PASTEKS went back two for `ha` (Y05), four for `vo`
// and a break (edt168b, edt168d's Z03), and 22 for two lines of 19
// characters (Z03), onto the terminator before the text. Whether the one
// more is for any break or for ending in one is unconfirmed.
func pasteLength(pieces []string) int {
	n := len(pieces) - 1
	for _, p := range pieces {
		n += len(p)
	}

	if len(pieces) > 1 {
		n++
	}

	return n
}

// ksVerb is KS (Decision 14). Forward, it moves back one character: onto
// the last character a PASTE just put in (Y05's PASTEKS, `Alph[a]`), or
// one back anywhere else (`BR L KS` reached the first line's
// terminator). Backward, it moves back as far as the last PASTE's text
// reaches (pasteLength): right after a PASTE with no break, onto its
// first character (`Alp[h]a`), with one, onto the character before;
// elsewhere just as far (Y05's BACK KS went two
// back, the last PASTE's `ha`). With no PASTE before, it moves back one
// (unconfirmed).
func ksVerb(s *session, c *nkCommand) *nkError {
	n := 1
	if s.direction(0, 0, c.sign) < 0 && s.nk.ksBack > 0 {
		n = s.nk.ksBack
	}

	w, p := s.cursor()

	for range n {
		q, ok := w.prev(p)
		if !ok {
			break
		}

		p = q
	}

	s.placeCursor(w, p)

	return nil
}

// substituteVerb is S/s1/s2/: s1 replaced by s2 at its next place from
// the cursor, count times (B02).
//   - s1 left out (S//x/) is the search string; s2 left out deletes; S
//     alone is the search string, deleted. Both become the search and
//     substitute strings SN and line mode share.
//   - Forward, the cursor ends after each replacement; backward (-S), at
//     its start. Short of count, "String was not found", the cursor after
//     the last one made.
func substituteVerb(s *session, c *nkCommand) *nkError {
	find := c.s1
	if find == "" {
		find = s.searchString
	}

	with := c.s2
	s.searchString, s.replacement = find, with

	return s.substituteRun(find, with, max(c.count, 1), s.direction(0, 0, c.sign))
}

// snVerb is SN: S again with the search and substitute strings, in the
// command's direction, count times (B02).
func snVerb(s *session, c *nkCommand) *nkError {
	return s.substituteRun(s.searchString, s.replacement, max(c.count, 1), s.direction(0, 0, c.sign))
}

// substituteRun makes n substitutions of with for find the way dir goes.
// With no search string at all (after CLSS), the empty string is found
// at the cursor's line's end (B02's S//new/ appended `new` there;
// unconfirmed beyond it).
func (s *session) substituteRun(find, with string, n, dir int) *nkError {
	s.nk.found = foundString{}

	for range n {
		w, p := s.cursor()

		var (
			m  pos
			ok bool
		)

		if find == "" {
			t, there := w.text(p.line)
			m, ok = pos{p.line, len(t)}, there
		} else {
			m, ok = s.findFrom(w, p, find, dir)
		}

		if !ok {
			return &nkError{errNotFound}
		}

		t, _ := w.text(m.line)
		w.b.SetText(m.line, t[:m.col]+with+t[m.col+len(find):])

		if dir < 0 {
			s.placeCursor(w, m)
		} else {
			s.placeCursor(w, pos{m.line, m.col + len(with)})
		}
	}

	return nil
}
