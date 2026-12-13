package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is EDT's search state and SUBSTITUTE (the manual's Part III,
// and testdata/edt167b's H01, U01, U02, and U03): how a string is matched
// under SET SEARCH, SET and SHOW SEARCH, SUBSTITUTE, and SUBSTITUTE NEXT
// (NEXT).
//
// The search state belongs to the session, for the screen modes to share
// (the phase doc's Decision 4): the search string (the last string any
// command searched for), SUBSTITUTE's replacement, the matching, and
// SET SEARCH's BEGIN or END and BOUNDED or UNBOUNDED, which are kept and
// shown but change nothing in line mode, as on VMS (H01: a BOUNDED search
// goes on past a form feed).

// The reasons SET SEARCH and SUBSTITUTE are refused (H01, U01, U03).
const (
	errSetValue  = "Invalid value in SET command"
	errNullFind  = "Search string cannot be null"
	errBadString = "Invalid string"
	errDelimiter = "String delimiter must be non-alphanumeric"
)

// searchMode is SET SEARCH's matching.
type searchMode int

const (
	// searchGeneral ignores case and diacritical marks (the default).
	searchGeneral searchMode = iota

	// searchExact matches case and marks.
	searchExact

	// searchWPS: a capital in the string matches only that capital, a
	// small letter either case; marks must match.
	searchWPS

	// searchCase ignores case only (SET SEARCH CASE INSENSITIVE).
	searchCase

	// searchMarks ignores diacritical marks only (SET SEARCH DIACRITICAL
	// INSENSITIVE).
	searchMarks
)

// modeShown is SHOW SEARCH's word for each matching, VMS's spelling
// "diacriticical" kept (the phase doc's Decision 1).
var modeShown = map[searchMode]string{
	searchGeneral: "general",
	searchExact:   "exact",
	searchWPS:     "wps",
	searchCase:    "case insensitive",
	searchMarks:   "diacriticical insensitive",
}

// searchSettings are SET SEARCH's: the matching, END (the cursor after
// the string found, rather than on it: the screen modes'), and BOUNDED.
type searchSettings struct {
	mode    searchMode
	end     bool
	bounded bool
}

// shown is SHOW SEARCH's line: "general begin unbounded".
func (st searchSettings) shown() string {
	where, bound := "begin", "unbounded"
	if st.end {
		where = "end"
	}

	if st.bounded {
		bound = "bounded"
	}

	return modeShown[st.mode] + " " + where + " " + bound
}

// lowerMCS is c made small if it is a capital of the DEC Multinational
// Character Set (Appendix A): A to Z, and 192 to 221 but 208 (reserved),
// each 32 below its small letter (Œ, 215, and œ, 247, too).
func lowerMCS(c byte) byte {
	switch {
	case c >= 'A' && c <= 'Z':
		return c + 'a' - 'A'
	case c >= 0xC0 && c <= 0xDD && c != 0xD0:
		return c + 0x20
	}

	return c
}

// isCapital reports whether c is a capital letter (lowerMCS changes it).
func isCapital(c byte) bool { return lowerMCS(c) != c }

// isSmall reports whether c is a small letter that has a capital: a to z,
// and the Multinational set's from 0xE0 to 0xFD (ß, 0xDF, has none).
func isSmall(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 0xE0 && c <= 0xFD && c != 0xF0
}

// baseLetter is each code with its diacritical mark taken off: the
// Multinational letters with marks as the letter Appendix A's symbol
// names (<u"> is u, <O/> is O, <y"> is y). Æ, Œ, and ß, letters of their
// own, are kept (unconfirmed, the phase doc's Decision 4).
var baseLetter = func() (t [256]byte) {
	for i := range t {
		t[i] = byte(i)
	}

	marks := []struct {
		from, to byte
		base     byte
	}{
		{0xC0, 0xC5, 'A'}, {0xC7, 0xC7, 'C'}, {0xC8, 0xCB, 'E'}, {0xCC, 0xCF, 'I'},
		{0xD1, 0xD1, 'N'}, {0xD2, 0xD6, 'O'}, {0xD8, 0xD8, 'O'}, {0xD9, 0xDC, 'U'},
		{0xDD, 0xDD, 'Y'},
	}

	for _, m := range marks {
		for c := int(m.from); c <= int(m.to); c++ {
			t[c] = m.base
			t[c+0x20] = m.base + 'a' - 'A'
		}
	}

	return t
}()

// same reports whether the text's byte t matches the string's w.
func (m searchMode) same(t, w byte) bool {
	switch m {
	case searchExact:
		return t == w
	case searchCase:
		return lowerMCS(t) == lowerMCS(w)
	case searchMarks:
		return baseLetter[t] == baseLetter[w]
	case searchWPS:
		if isCapital(w) {
			return t == w
		}

		return lowerMCS(t) == w
	}

	return lowerMCS(baseLetter[t]) == lowerMCS(baseLetter[w])
}

// matchAt reports whether want is in text at column at.
func (m searchMode) matchAt(text, want string, at int) bool {
	if at < 0 || at+len(want) > len(text) {
		return false
	}

	for i := range len(want) {
		if !m.same(text[at+i], want[i]) {
			return false
		}
	}

	return true
}

// index is the column of want's first place in text at or after column
// from, by the session's matching, -1 for none.
func (s *session) index(text, want string, from int) int {
	for at := max(from, 0); at+len(want) <= len(text); at++ {
		if s.set.Search.mode.matchAt(text, want, at) {
			return at
		}
	}

	return -1
}

// lastIndex is the column of want's last place in text, -1 for none.
func (s *session) lastIndex(text, want string) int {
	for at := len(text) - len(want); at >= 0; at-- {
		if s.set.Search.mode.matchAt(text, want, at) {
			return at
		}
	}

	return -1
}

// holds reports whether text holds want, by the session's matching.
func (s *session) holds(text, want string) bool {
	return s.index(text, want, 0) >= 0
}

// searchWord is one of SET SEARCH's words.
type searchWord struct {
	name string
	set  func(st *searchSettings)

	// min is the fewest letters that name the word (testdata/edt172's
	// P04: G, E for END but EX for EXACT, BE, BO, U, CA, DI; W and D
	// refused).
	min int

	// insensitive says INSENSITIVE must follow (CASE, DIACRITICAL).
	insensitive bool
}

// searchWords are SET SEARCH's words, each taken by any shortening of at
// least min letters (P04; WP for WPS and DIA for DIACRITICAL, the
// shortest not refused, are unconfirmed), and CI and DI whole.
var searchWords = []searchWord{
	{name: "GENERAL", min: 1, set: func(st *searchSettings) { st.mode = searchGeneral }},
	{name: "EXACT", min: 2, set: func(st *searchSettings) { st.mode = searchExact }},
	{name: "WPS", min: 2, set: func(st *searchSettings) { st.mode = searchWPS }},
	{name: "CASE", min: 2, set: func(st *searchSettings) { st.mode = searchCase }, insensitive: true},
	{name: "CI", min: 2, set: func(st *searchSettings) { st.mode = searchCase }},
	{name: "DIACRITICAL", min: 3, set: func(st *searchSettings) { st.mode = searchMarks }, insensitive: true},
	{name: "DI", min: 2, set: func(st *searchSettings) { st.mode = searchMarks }},
	{name: "BEGIN", min: 2, set: func(st *searchSettings) { st.end = false }},
	{name: "END", min: 1, set: func(st *searchSettings) { st.end = true }},
	{name: "BOUNDED", min: 2, set: func(st *searchSettings) { st.bounded = true }},
	{name: "UNBOUNDED", min: 1, set: func(st *searchSettings) { st.bounded = false }},
}

// lookupSearchWord is the word w names: itself whole, or else the one
// word it shortens to at least that word's min letters, nil for none.
func lookupSearchWord(w string) *searchWord {
	var found *searchWord

	for i := range searchWords {
		sw := &searchWords[i]

		switch {
		case sw.name == w:
			return sw
		case len(w) >= sw.min && strings.HasPrefix(sw.name, w):
			if found != nil {
				return nil
			}

			found = sw
		}
	}

	return found
}

// setSearch is SET SEARCH's word, one to a command (H01: SET SEARCH GEN
// BOUND is "Unexpected characters" at BOUND). An unknown word, or none,
// is "Invalid value in SET command"; CASE or DIACRITICAL without
// INSENSITIVE is "Unrecognized command" where it should be.
func (s *session) setSearch(sc *scanner) *cmdError {
	sc.blanks()
	at := sc.pos

	sw := lookupSearchWord(sc.word())
	if sw == nil {
		return &cmdError{msg: errSetValue, pos: at}
	}

	if sw.insensitive {
		sc.blanks()
		at := sc.pos

		if w := sc.word(); w == "" || !strings.HasPrefix("INSENSITIVE", w) {
			return &cmdError{msg: errUnrecognized, pos: at}
		}
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	sw.set(&s.set.Search)

	return nil
}

// substitution is SUBSTITUTE's strings as given: the search string
// (none, left out) and the replacement.
type substitution struct {
	find, with string
}

// substituteStrings reads /s1/s2/: a delimiter that is no letter, digit,
// or "%" (U01), s1 up to the next, s2 up to the one after or the line's
// end (the closing delimiter may be left out). A delimiter with no second
// is "Invalid string" at the first; both strings empty is "Search string
// cannot be null" after them. s1 left out is the search string.
func (s *session) substituteStrings(sc *scanner) (substitution, *cmdError) {
	sc.blanks()
	at := sc.pos
	d := sc.peek()

	switch {
	case d == 0 || d == ';':
		return substitution{}, &cmdError{msg: errBadString, pos: at}
	case d == '%':
		// VMS's caret is after the "%" (U01).
		return substitution{}, &cmdError{msg: errDelimiter, pos: at + 1}
	case isLetter(d) || isDigit(d):
		return substitution{}, &cmdError{msg: errDelimiter, pos: at}
	}

	rest := sc.text[at+1:]

	find, after, ok := strings.Cut(rest, string(d))
	if !ok {
		return substitution{}, &cmdError{msg: errBadString, pos: at}
	}

	with, _, closed := strings.Cut(after, string(d))
	sc.pos = at + 1 + len(find) + 1 + len(with)

	if closed {
		sc.pos++
	}

	if find == "" && with == "" {
		return substitution{}, &cmdError{msg: errNullFind, pos: sc.pos}
	}

	return substitution{find: find, with: with}, nil
}

// substituteCommand is SUBSTITUTE /s1/s2/ [=buffer] [range] [/BRIEF[:n]]
// [/NOTYPE] [/QUERY], and SUBSTITUTE NEXT. With no range, the first match
// in the current line is replaced; with a range (or a buffer alone),
// every match in each of its lines, the range's first line made current.
// Each line changed is shown (/NOTYPE: none, /BRIEF: shortened), then the
// count: "1 substitution", "3 substitutions", "No substitutions" (U01).
func (s *session) substituteCommand(sc *scanner) (bool, *cmdError) {
	sc.blanks()

	if isLetter(sc.peek()) {
		at := sc.pos

		if w, ok := sc.commandWord(); ok && abbreviates(w, "NEXT", 1) {
			return s.nextCommand(sc)
		}

		return false, &cmdError{msg: errDelimiter, pos: at}
	}

	sub, err := s.substituteStrings(sc)
	if err != nil {
		return false, err
	}

	r, noRange, err := s.sourceRange(sc)
	if err != nil {
		return false, err
	}

	quals, err := qualifiers(sc, "BRIEF", "NOTYPE", "QUERY")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	var (
		brief         int
		quiet, asking bool
	)

	for _, q := range quals {
		switch q.name {
		case "BRIEF":
			brief = briefWidth(q)
		case "NOTYPE":
			quiet = true
		case "QUERY":
			asking = true
		}
	}

	// s1 left out is the search string, which a string in the range has
	// just set (U01's SUBSTITUTE//buffer/ "e.").
	if sub.find == "" {
		sub.find = s.searchString
	}

	s.searchString, s.replacement = sub.find, sub.with

	b := s.selectBuffer(r.buf)
	if !noRange {
		b.SetCurrent(r.first)
	}

	var count int

	if sub.find != "" {
		subst := substituter{s: s, b: b, sub: sub, brief: brief, quiet: quiet, first: noRange}

		var stopped bool

		if asking {
			count, stopped = subst.ask(r.existing())
		} else {
			count = subst.all(r.existing())
		}

		if stopped {
			return true, nil
		}
	}

	// A startup file's, a macro's, or a replay's SUBSTITUTE gives no count
	// (testdata/edt171b's R01 and R08; unconfirmed for the first two).
	if !s.fromSource() {
		s.write(substitutionCount(count) + "\n")
	}

	return false, nil
}

// briefWidth is /BRIEF's count of characters: 10 unless given above 0.
func briefWidth(q qualifier) int {
	if len(q.values) > 0 && q.values[0] > 0 {
		return q.values[0]
	}

	return 10
}

// substitutionCount is SUBSTITUTE's report.
func substitutionCount(n int) string {
	switch n {
	case 0:
		return "No substitutions"
	case 1:
		return "1 substitution"
	}

	return strconv.Itoa(n) + " substitutions"
}

// substituter replaces a SUBSTITUTE's matches in a buffer's lines.
type substituter struct {
	s     *session
	b     *buffer.Buffer
	sub   substitution
	brief int
	quiet bool

	// first says only the first match in a line is replaced (no range).
	first bool
}

// replaceAt replaces the match at column at of line i, returning the
// column after the replacement.
func (u substituter) replaceAt(i, at int) int {
	u.b.DeleteText(i, at, len(u.sub.find))
	u.b.InsertText(i, at, u.sub.with)

	return at + len(u.sub.with)
}

// show shows line i, unless /NOTYPE.
func (u substituter) show(i int) {
	if !u.quiet {
		u.s.showLine(u.b, i, u.brief)
	}
}

// all replaces the matches in lines, showing each line changed once, and
// counts them.
func (u substituter) all(lines []int) int {
	count := 0

	for _, i := range lines {
		changed := false
		col := 0

		for {
			l, _ := u.b.Line(i)

			at := u.s.index(l.Text, u.sub.find, col)
			if at < 0 {
				break
			}

			col = u.replaceAt(i, at)
			count++
			changed = true

			if u.first {
				break
			}
		}

		if changed {
			u.show(i)
		}
	}

	return count
}

// ask is /QUERY: for each match, its line shown when it is not the line
// last shown, the "?" asked, and the line shown again after the answer;
// Y replaces the match, N leaves it, A replaces it and every match after
// (each line changed then shown once), Q ends the asking (U02).
func (u substituter) ask(lines []int) (count int, stopped bool) {
	shown := -1

	for n, i := range lines {
		col := 0

		for {
			l, _ := u.b.Line(i)

			at := u.s.index(l.Text, u.sub.find, col)
			if at < 0 {
				break
			}

			if shown != i {
				u.s.showLine(u.b, i, u.brief)
				shown = i
			}

			ans, stop := u.s.ask()
			if stop {
				return count, true
			}

			switch ans {
			case answerYes:
				col = u.replaceAt(i, at)
				count++
			case answerNo:
				col = at + max(len(u.sub.find), 1)
			case answerQuit:
				u.s.showLine(u.b, i, u.brief)

				return count, false
			case answerAll:
				col = u.replaceAt(i, at)
				count++

				// The rest of this line, then the lines after.
				rest := u
				rest.quiet = true
				count += rest.allFrom(i, col)
				u.show(i)

				return count + u.all(lines[n+1:]), false
			}

			u.s.showLine(u.b, i, u.brief)

			if u.first {
				return count, false
			}
		}
	}

	return count, false
}

// allFrom replaces every match in line i from column col, and counts
// them.
func (u substituter) allFrom(i, col int) int {
	count := 0

	for {
		l, _ := u.b.Line(i)

		at := u.s.index(l.Text, u.sub.find, col)
		if at < 0 || u.first {
			return count
		}

		col = u.replaceAt(i, at)
		count++
	}
}

// nextCommand is SUBSTITUTE NEXT [/s1/s2/] and NEXT (S NEXT, S N, N):
// the next match of s1 from the current line, after the last match there
// if there was one, replaced by s2, the line shown and made current, and
// the place after the replacement kept for the next. Strings left out are
// the last SUBSTITUTE's. Nothing found says nothing, the current line
// [EOB]; nothing to look for does nothing (U03, testdata/edt167's M01).
// It takes no range.
func (s *session) nextCommand(sc *scanner) (bool, *cmdError) {
	sub := substitution{find: s.searchString, with: s.replacement}

	if !sc.ended() {
		given, err := s.substituteStrings(sc)
		if err != nil {
			return false, err
		}

		if given.find == "" {
			given.find = s.searchString
		}

		sub = given
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	if sub.find == "" {
		return false, nil
	}

	s.searchString, s.replacement = sub.find, sub.with

	b := s.buffers.Current()

	col := 0
	if s.after.buf == b && s.after.line == b.Current() {
		col = s.after.col + 1
	}

	for i := b.Current(); ; i++ {
		l, ok := b.Line(i)
		if !ok {
			b.SetCurrent(i)

			return false, nil
		}

		if at := s.index(l.Text, sub.find, col); at >= 0 {
			u := substituter{s: s, b: b, sub: sub}
			end := u.replaceAt(i, at)

			b.SetCurrent(i)
			s.showLine(b, i, 0)

			// The next search on this line begins after the
			// replacement (lookAfter's place is the column before).
			s.match = place{buf: b, line: i, col: end - 1}

			return false, nil
		}

		col = 0
	}
}
