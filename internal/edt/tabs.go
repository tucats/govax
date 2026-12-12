package edt

// This file is the nokeypad verbs of the phase doc's subtask 7: TAB, TC,
// TD, TI, TADJ, and FILL (testdata/edt168b's T01 and F01).

// errAlign is TC's message for a cursor not on a tab stop of SET TAB's
// size (T01).
const errAlign = "Could not align tabs with cursor"

// tabVerb is TAB (T01). Under SET NOTAB it puts a tab character before
// the cursor, which stays on its character. Under SET TAB, at a line's
// start it puts in the tab level times the size of indent, as tabs, then
// blanks (level 6 of size 4: three tabs; level 1: four blanks), and
// elsewhere a tab (the manual). A count repeats it, so only the first of
// `2TAB` at a line's start is an indent (unconfirmed).
func tabVerb(s *session, c *nkCommand) *nkError {
	for range max(c.count, 1) {
		_, p := s.cursor()

		text := "\t"
		if s.set.Tab > 0 && p.col == 0 {
			text = adjustIndent("", s.set.TabLevel*s.set.Tab)
		}

		if err := s.insertText(text); err != nil {
			return err
		}
	}

	return nil
}

// tcVerb is TC: the tab level from the cursor's column, tabs taking it
// to the next 8-column stop, which must be a multiple of SET TAB's size
// (T01: column 24 at size 4 is level 6). Under NOTAB, TC, TD, and TI do
// nothing and say nothing.
func tcVerb(s *session, _ *nkCommand) *nkError {
	if s.set.Tab == 0 {
		return nil
	}

	w, p := s.cursor()
	t, _ := w.text(p.line)

	col := columns(t[:min(p.col, len(t))])
	if col%s.set.Tab != 0 {
		return &nkError{errAlign}
	}

	s.set.TabLevel = col / s.set.Tab

	return nil
}

// tabLevelVerb is TD (by -1) or TI (by 1): the tab level moved by its
// count, not below 0 (T01's 9TD from 9).
func tabLevelVerb(by int) nkVerb {
	return func(s *session, c *nkCommand) *nkError {
		if s.set.Tab > 0 {
			s.set.TabLevel = max(0, s.set.TabLevel+by*max(c.count, 1))
		}

		return nil
	}
}

// entityLines is the lines a verb's range touches: from's line through
// to's, less to's if the range ends at its start (F01: FILLL from a
// line's start filled that line alone), and never [EOB]. ok is false if
// there is no such line.
func entityLines(w walker, from, to pos) (first, last int, ok bool) {
	last = to.line
	if to.col == 0 && last > from.line {
		last--
	}

	if _, there := w.text(last); !there {
		last--
	}

	return from.line, last, from.line <= last
}

// tadjVerb is TADJ: the whole lines the entity touches shifted by the
// count times SET TAB's size, left for a minus, not past column 0, the
// indent written as tabs, then blanks; the cursor goes to the start of
// the line after them, as FILL's does (T01: TADJ-L from [EOB] shifted the
// last line and stayed at [EOB]). The minus is the shift's, not the entity's way:
// `-TADJ3L` at [EOB] is "Advance past bottom of buffer". Under NOTAB
// only the cursor moves.
func tadjVerb(s *session, c *nkCommand) *nkError {
	one := *c
	one.sign, one.count = 0, -1

	w, from, to, target, err := s.verbRange(&one)
	if err != nil {
		if err.msg != errNoSelect {
			s.placeCursor(w, target)
		}

		return err
	}

	first, last, ok := entityLines(w, from, to)
	if !ok {
		s.placeCursor(w, w.clamp(target))

		return nil
	}

	if s.set.Tab > 0 {
		shift := max(c.count, 1) * s.set.Tab
		if c.sign < 0 {
			shift = -shift
		}

		for i := first; i <= last; i++ {
			t, _ := w.text(i)
			w.b.SetText(i, adjustIndent(t, shift))
		}
	}

	s.placeCursor(w, pos{last + 1, 0})

	return nil
}

// fillVerb is FILL: the whole lines any entity touches (W and C too)
// filled as line mode's FILL fills them, at SET WRAP or the screen's
// width less one, and the cursor at the start of the line after them
// (F01). The new lines' numbers are FILL's (buffer.FillNumber).
func fillVerb(s *session, c *nkCommand) *nkError {
	one := *c
	if c.count >= 0 {
		one.ent.count = max(c.ent.count, 1) * c.count
	}

	w, from, to, target, err := s.verbRange(&one)
	if err != nil {
		if err.msg != errNoSelect {
			s.placeCursor(w, target)
		}

		return err
	}

	first, last, ok := entityLines(w, from, to)
	if !ok {
		return nil
	}

	f := filler{buf: w.b, width: s.fillWidth()}
	s.placeCursor(w, pos{f.fill(first, last), 0})

	return nil
}
