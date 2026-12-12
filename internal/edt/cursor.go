package edt

import "github.com/tucats/govax/internal/edt/buffer"

// This file is the nokeypad cursor and the entities it moves by (the
// phase doc's Decisions 2, 4, and 5, from testdata/edt168's M01 to M07
// and edt168c's Y01 and Y02).
//
// The cursor is a place in a buffer: a line, and a column in the line's
// text, the column equal to the text's length being the line's
// terminator, a place the cursor can rest on. The buffer's end, [EOB], is
// the line index Len(), column 0. Read as a stream, the buffer is each
// line's text followed by its terminator, which the entities' strings
// name as a CR (SET ENTITY PARAGRAPH's "<CR><CR>").

// pos is a place in a buffer.
type pos struct{ line, col int }

// before reports whether p comes before q.
func (p pos) before(q pos) bool {
	return p.line < q.line || p.line == q.line && p.col < q.col
}

// top is the buffer's first place.
var top = pos{}

// terminator is how a line's end reads in the stream.
const terminator = '\r'

// walker reads and moves through one buffer, under the session's
// settings.
type walker struct {
	s *session
	b *buffer.Buffer
}

// text is line i's text, and false at or past the end.
func (w walker) text(i int) (string, bool) {
	l, ok := w.b.Line(i)

	return l.Text, ok
}

// eob reports whether p is the buffer's end.
func (w walker) eob(p pos) bool {
	_, ok := w.b.Line(p.line)

	return !ok
}

// end is the buffer's end, [EOB].
func (w walker) end() pos { return pos{line: w.b.Len()} }

// isTerm reports whether p is a line's terminator.
func (w walker) isTerm(p pos) bool {
	t, ok := w.text(p.line)

	return ok && p.col >= len(t)
}

// char is the stream's byte at p: the text's, the terminator's CR, and
// false at the end.
func (w walker) char(p pos) (byte, bool) {
	t, ok := w.text(p.line)
	if !ok {
		return 0, false
	}

	if p.col >= len(t) {
		return terminator, true
	}

	return t[p.col], true
}

// next is the place after p, false at the end.
func (w walker) next(p pos) (pos, bool) {
	t, ok := w.text(p.line)
	if !ok {
		return p, false
	}

	if p.col < len(t) {
		return pos{p.line, p.col + 1}, true
	}

	return pos{line: p.line + 1}, true
}

// prev is the place before p, false at the top. Before [EOB] is the last
// line's terminator.
func (w walker) prev(p pos) (pos, bool) {
	if p.col > 0 {
		return pos{p.line, p.col - 1}, true
	}

	if p.line == 0 {
		return p, false
	}

	t, _ := w.text(p.line - 1)

	return pos{p.line - 1, len(t)}, true
}

// clamp is p made a place of the buffer: [EOB] past the end, the
// terminator past a line's text.
func (w walker) clamp(p pos) pos {
	t, ok := w.text(p.line)
	if !ok {
		return pos{line: w.b.Clamp(p.line)}
	}

	return pos{p.line, max(0, min(p.col, len(t)))}
}

// matchAt reports whether the stream at p holds want, by SET SEARCH's
// matching, a CR in want matching a terminator.
func (w walker) matchAt(p pos, want string) bool {
	m := w.s.set.Search.mode

	for i := range len(want) {
		c, ok := w.char(p)
		if !ok || !m.same(c, want[i]) {
			return false
		}

		p, _ = w.next(p)
	}

	return want != ""
}

// skip is p moved n places forward, as far as the end.
func (w walker) skip(p pos, n int) pos {
	for range n {
		q, ok := w.next(p)
		if !ok {
			break
		}

		p = q
	}

	return p
}

// A motion takes the cursor one entity from p: where it lands, and false
// if it ran into the buffer's end or top, where it stops (Decision 4).
type motion func(w walker, p pos) (pos, bool)

// entityRow is an entity's motions and the way it goes: 0 for the
// direction (ADV or BACK) and the sign, +1 or -1 for always forward or
// always back, whatever the sign (Y01 and Y02).
type entityRow struct {
	way       int
	fwd, back motion
}

// entityTable is the entities by their words. V is the session's (its
// column is kept), and a string is a search (strings.go).
var entityTable = map[string]entityRow{
	"C":     {0, charFwd, charBack},
	"L":     {0, lineFwd, lineBack},
	"NL":    {1, lineFwd, nil},
	"BL":    {-1, nil, lineBack},
	"EL":    {0, endLineFwd, endLineBack},
	"W":     {0, wordFwd, wordBack},
	"BW":    {-1, nil, wordBack},
	"EW":    {1, wordFwd, nil},
	"SEN":   {0, sentenceFwd, sentenceBack},
	"BSEN":  {-1, nil, sentenceBack},
	"ESEN":  {1, sentenceEnd, nil},
	"PAR":   {0, paragraphFwd, paragraphBack},
	"BPAR":  {-1, nil, paragraphBack},
	"EPAR":  {1, paragraphEnd, nil},
	"PAGE":  {0, pageFwd, pageBack},
	"BPAGE": {-1, nil, pageBack},
	"EPAGE": {1, pageEnd, nil},
	"BR":    {-1, nil, bufferTop},
	"ER":    {1, bufferEnd, nil},
}

// charFwd and charBack are C: through terminators, one place.
func charFwd(w walker, p pos) (pos, bool)  { return w.next(p) }
func charBack(w walker, p pos) (pos, bool) { return w.prev(p) }

// lineFwd is L and NL forward: the next line's start, [EOB] after the
// last line.
func lineFwd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	return pos{line: p.line + 1}, true
}

// lineBack is L backward and BL: the line's start, or the previous
// line's from a start.
func lineBack(_ walker, p pos) (pos, bool) {
	switch {
	case p.col > 0:
		return pos{line: p.line}, true
	case p.line == 0:
		return p, false
	}

	return pos{line: p.line - 1}, true
}

// endLineFwd is EL forward: the line's terminator, or the next line's
// from a terminator; from the last terminator, [EOB] (unconfirmed).
func endLineFwd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	if !w.isTerm(p) {
		t, _ := w.text(p.line)

		return pos{p.line, len(t)}, true
	}

	t, ok := w.text(p.line + 1)
	if !ok {
		return pos{line: p.line + 1}, true
	}

	return pos{p.line + 1, len(t)}, true
}

// endLineBack is EL backward: the previous line's terminator, from
// anywhere in the line; from the first line, the top, and an error.
func endLineBack(w walker, p pos) (pos, bool) {
	if p.line == 0 {
		return top, false
	}

	t, _ := w.text(p.line - 1)

	return pos{p.line - 1, len(t)}, true
}

// bufferTop and bufferEnd are BR and ER, which never err.
func bufferTop(walker, pos) (pos, bool)     { return top, true }
func bufferEnd(w walker, _ pos) (pos, bool) { return w.end(), true }

// Words. SET ENTITY WORD's characters end a word; a blank is passed over,
// and each of the others, a line's terminator among them, is a word of
// its own, unless SET WORD NODELIMITER makes them blanks too (M03). The
// terminator is always one of them (unconfirmed under a SET ENTITY WORD
// without a CR).
type wordClass int

const (
	wordText wordClass = iota // a word's character
	wordGap                   // passed over: a blank, or any delimiter under NODELIMITER
	wordOne                   // a word of its own
	wordEnd                   // the buffer's end
)

// class is the word class of p.
func (w walker) class(p pos) wordClass {
	c, ok := w.char(p)

	switch {
	case !ok:
		return wordEnd
	case w.isTerm(p):
		// The terminator reads as a CR, but a CR character in a line's
		// text is no terminator.
		if w.s.set.Delimiter {
			return wordOne
		}

		return wordGap
	case c == ' ':
		return wordGap
	case indexByte(w.s.set.Entities[0], c) && c != terminator:
		if w.s.set.Delimiter {
			return wordOne
		}

		return wordGap
	}

	return wordText
}

// indexByte reports whether s holds c.
func indexByte(s string, c byte) bool {
	for i := range len(s) {
		if s[i] == c {
			return true
		}
	}

	return false
}

// wordFwd is W forward and EW: past the rest of the word (or the word of
// its own) at p, then past blanks, to the next word's start (M03:
// `Yes.[<CR>]`, then `[S]econd`).
func wordFwd(w walker, p pos) (pos, bool) {
	switch w.class(p) {
	case wordEnd:
		return p, false
	case wordText:
		for w.class(p) == wordText {
			p, _ = w.next(p)
		}
	case wordOne:
		p, _ = w.next(p)
	}

	for w.class(p) == wordGap {
		p, _ = w.next(p)
	}

	return p, true
}

// wordBack is W backward and BW: back past blanks to the start of the
// word before p, or of the word p is in. A word that starts at the top,
// with nothing but its own characters from the top to p, is the error
// "Backup past top of buffer" (edt168b's D01: -DW from `fox[I]t` erred,
// DBW from `quick [f]ox` didn't).
func wordBack(w walker, p pos) (pos, bool) {
	q, ok := w.prev(p)
	if !ok {
		return p, false
	}

	crossed := false

	for w.class(q) == wordGap {
		r, ok := w.prev(q)
		if !ok {
			return top, true
		}

		q, crossed = r, true
	}

	if w.class(q) == wordOne {
		return q, true
	}

	for {
		r, ok := w.prev(q)
		if !ok || w.class(r) != wordText {
			break
		}

		q = r
	}

	if q == top && !crossed && w.class(p) == wordText {
		return top, false
	}

	return q, true
}

// Sentences. A sentence ends at one of SET ENTITY SENTENCE's characters
// followed by a blank or a terminator; the next one starts after the
// blanks after it and one terminator (M04: `here.` and an empty line land
// on the empty line's terminator, `ends.` and a line of blanks on its
// first blank).

// sentenceEndAt reports whether a sentence ends at p.
func (w walker) sentenceEndAt(p pos) bool {
	c, ok := w.char(p)
	if !ok || w.isTerm(p) || !indexByte(w.s.set.Entities[1], c) {
		return false
	}

	n, _ := w.next(p)
	d, ok := w.char(n)

	return ok && (d == ' ' || w.isTerm(n))
}

// sentenceLand is where the sentence after the end at p starts.
func (w walker) sentenceLand(p pos) pos {
	p, _ = w.next(p)

	for {
		c, ok := w.char(p)
		if !ok || c != ' ' || w.isTerm(p) {
			break
		}

		p, _ = w.next(p)
	}

	if w.isTerm(p) {
		p, _ = w.next(p)
	}

	return p
}

// sentenceFwd is SEN forward: the start after the first end at or after
// p, [EOB] if there is none (SET ENTITY SENTENCE ';' in M04).
func sentenceFwd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	for q := p; !w.eob(q); q, _ = w.next(q) {
		if w.sentenceEndAt(q) {
			return w.sentenceLand(q), true
		}
	}

	return w.end(), true
}

// sentenceEnd is ESEN: the first end after p (M04: ESEN from `fox[.]`
// goes on to `jumps[!]`), [EOB] if there is none.
func sentenceEnd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	for q, _ := w.next(p); !w.eob(q); q, _ = w.next(q) {
		if w.sentenceEndAt(q) {
			return q, true
		}
	}

	return w.end(), true
}

// sentenceBack is SEN backward and BSEN: the last sentence start before
// p. With none, the top; an error if no sentence ends at or before p
// (the rule backFallback gives).
func sentenceBack(w walker, p pos) (pos, bool) {
	bounded := false

	for q, ok := w.prev(p); ok; q, ok = w.prev(q) {
		if !w.sentenceEndAt(q) {
			continue
		}

		bounded = true

		if land := w.sentenceLand(q); land.before(p) {
			return land, true
		}
	}

	return backFallback(p, bounded || w.sentenceEndAt(p))
}

// backFallback is where a backward motion that found no start before p
// goes: the top. Going there is "Backup past top of buffer" from the top
// itself, and when p is in the buffer's first entity, no boundary at or
// before it (edt168's M05: BPAR from column 3 of the first line erred;
// from the first paragraph's terminator and from the second paragraph's
// start it went to the top with no message). Unconfirmed beyond those.
func backFallback(p pos, bounded bool) (pos, bool) {
	return top, bounded && p != top
}

// Paragraphs and pages are bounded by SET ENTITY's strings, found by SET
// SEARCH's matching in the stream: "<CR><CR>" (two terminators in a row,
// an empty line) and a form feed by default.

// boundaryFwd is the first match of want at or after p, false for none.
func (w walker) boundaryFwd(p pos, want string) (pos, bool) {
	for q := p; !w.eob(q); q, _ = w.next(q) {
		if w.matchAt(q, want) {
			return q, true
		}
	}

	return p, false
}

// landAfter is the place after a match of want at q; with wps, SET
// PARAGRAPH WPS, past the empty lines after it too (M05: `[F]ourth`).
func (w walker) landAfter(q pos, want string, wps bool) pos {
	p := w.skip(q, len(want))

	for wps && w.isTerm(p) {
		t, _ := w.text(p.line)
		if t != "" {
			break
		}

		p, _ = w.next(p)
	}

	return p
}

// boundaryBack is the last place after a match of want before p. With
// none it is the top, as backFallback says, a match at or before p, or
// at the top, bounding p.
func (w walker) boundaryBack(p pos, want string, wps, topBounds bool) (pos, bool) {
	bounded := topBounds

	for q := p; ; {
		if w.matchAt(q, want) {
			bounded = true

			if land := w.landAfter(q, want, wps); land.before(p) {
				return land, true
			}
		}

		r, ok := w.prev(q)
		if !ok {
			break
		}

		q = r
	}

	return backFallback(p, bounded)
}

// paragraphFwd is PAR forward: after the first boundary at or after p
// (M05: from `[A]` the boundary after `went home.`), [EOB] if there is
// none.
func paragraphFwd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	want := w.s.set.Entities[2]

	q, ok := w.boundaryFwd(p, want)
	if !ok {
		return w.end(), true
	}

	return w.landAfter(q, want, w.s.set.WPS), true
}

// paragraphEnd is EPAR: the first boundary at or after p, where it stays
// (M05), [EOB] if there is none.
func paragraphEnd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	if q, ok := w.boundaryFwd(p, w.s.set.Entities[2]); ok {
		return q, true
	}

	return w.end(), true
}

// paragraphBack is PAR backward and BPAR.
func paragraphBack(w walker, p pos) (pos, bool) {
	return w.boundaryBack(p, w.s.set.Entities[2], w.s.set.WPS, false)
}

// pageFwd is PAGE forward: after the next form feed (`<FF>[<CR>]`),
// [EOB] if there is none.
func pageFwd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	want := w.s.set.Entities[3]

	q, ok := w.boundaryFwd(p, want)
	if !ok {
		return w.end(), true
	}

	return w.landAfter(q, want, false), true
}

// pageEnd is EPAGE: the next form feed, where it stays (M06).
func pageEnd(w walker, p pos) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	if q, ok := w.boundaryFwd(p, w.s.set.Entities[3]); ok {
		return q, true
	}

	return w.end(), true
}

// pageBack is PAGE backward and BPAGE: the buffer's top bounds a page, so
// it is an error only from the top (M06: BPAGE from column 5 of the first
// line went to the top with no message).
func pageBack(w walker, p pos) (pos, bool) {
	return w.boundaryBack(p, w.s.set.Entities[3], false, true)
}

// verticalFwd and verticalBack are V: the line after or before p, at
// column col, or its terminator if the line is shorter (M02); [EOB]
// after the last line.
func verticalFwd(w walker, p pos, col int) (pos, bool) {
	if w.eob(p) {
		return p, false
	}

	return w.clamp(pos{p.line + 1, col}), true
}

func verticalBack(w walker, p pos, col int) (pos, bool) {
	if p.line == 0 {
		return top, false
	}

	return w.clamp(pos{p.line - 1, col}), true
}
