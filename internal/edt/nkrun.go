package edt

import (
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file runs the nokeypad commands nokeypad.go reads, against the
// buffers at the cursor cursor.go keeps: the engine under hardcopy change
// mode and, in Phase 169, the screen modes (the phase doc's Decision 1).
// Each verb is a row of nkVerbTable; the move command, an entity alone,
// is nkMove.

// nkState is the nokeypad engine's state in a session.
type nkState struct {
	// back is BACK's direction; ADV, the first, is forward.
	back bool

	// col is the cursor's column in the current buffer's current line,
	// which is the cursor's line (Decision 2).
	col int

	// vcol is V's column, kept from the first V of a run of them (vrun)
	// and forgotten after any other command (the manual's V).
	vcol int
	vrun bool

	// found is where the last string search found its string.
	found foundString

	// sel is the select range's mark in selBuf, if selOK (SEL).
	sel    pos
	selBuf *buffer.Buffer
	selOK  bool

	// ksBack is how far KS goes back going backward: the last PASTE's
	// text's length, a break one, and one more if it has a break
	// (pasteLength).
	ksBack int

	// deleted are the character, word, and line delete buffers.
	deleted [3]deletedText

	// left is where the cursor was when change mode last went back to
	// line mode, and leftOK says it did.
	left   *buffer.Buffer
	leftAt int
	leftOK bool

	// endSeen says a line mode range has reached the buffer's end since
	// then, which sends the cursor to its line's start.
	endSeen bool

	// inChange says hardcopy change mode's loop is running, and inEXT
	// that an EXT's line mode commands are (change.go).
	inChange, inEXT bool

	// text is the command line being run, which EXT's line mode
	// commands are read from; leave is how it ended the loop, and
	// extRan says an EXT ran in it.
	text   string
	leave  changeLeave
	extRan bool

	// settle, while EXT's line mode commands run, gives the cursor its
	// column after them, and settled says it has (fromLineMode).
	settle  func()
	settled bool

	// ahead is what DEFK's or HELP's key read left of its line, typed
	// ahead for the next read (readAhead), nil for nothing.
	ahead *string

	// caseMode is DLWC's or DUPC's change of the letters later moves pass
	// over, caseKeep after DMOV.
	caseMode caseChange

	// inserting says a command line on the screen ended in the insert
	// state, which I with no ^Z and R start (screenmode.go).
	inserting bool
}

// caseChange is a change of letters' case.
type caseChange int

const (
	caseKeep caseChange = iota
	caseToLower
	caseToUpper
	caseToggle
)

// The messages a motion that runs past an end gives (M01).
const (
	errPastBottom = "Advance past bottom of buffer"
	errPastTop    = "Backup past top of buffer"
)

// nkVerb is a verb's run, given the command as read.
type nkVerb func(s *session, c *nkCommand) *nkError

// nkVerbTable is the verbs the engine runs, by name; a verb that isn't
// here yet is "Invalid subcommand".
var nkVerbTable map[string]nkVerb

func init() {
	nkVerbTable = map[string]nkVerb{
		"ADV":  func(s *session, _ *nkCommand) *nkError { s.nk.back = false; return nil },
		"BACK": func(s *session, _ *nkCommand) *nkError { s.nk.back = true; return nil },
		"DLWC": func(s *session, _ *nkCommand) *nkError { s.nk.caseMode = caseToLower; return nil },
		"DUPC": func(s *session, _ *nkCommand) *nkError { s.nk.caseMode = caseToUpper; return nil },
		"DMOV": func(s *session, _ *nkCommand) *nkError { s.nk.caseMode = caseKeep; return nil },

		"D": deleteVerb, "R": replaceVerb,
		"I": insertVerb, "^": circumflexVerb, "ASC": ascVerb, "DATE": dateVerb,
		"CHGC": caseVerb(caseToggle), "CHGL": caseVerb(caseToLower), "CHGU": caseVerb(caseToUpper),
		"CLSS": clssVerb,
		"SEL":  selVerb, "DESEL": deselVerb, "TGSEL": tgselVerb, "SSEL": sselVerb,
		"CUT": cutVerb(false), "APPEND": cutVerb(true), "PASTE": pasteVerb, "KS": ksVerb,
		"S": substituteVerb, "SN": snVerb,
		"TAB": tabVerb, "TC": tcVerb, "TD": tabLevelVerb(-1), "TI": tabLevelVerb(1),
		"TADJ": tadjVerb, "FILL": fillVerb,
		"EX": exVerb, "QUIT": quitVerb, "EXT": extVerb, "BELL": bellVerb,
		"DEFK": defkVerb, "HELP": helpVerb, "XLATE": xlateVerb,
		"REF": refVerb, "TOP": topVerb, "SHL": shiftVerb(1), "SHR": shiftVerb(-1),
		"UNDC": undeleteVerb(delChar), "UNDW": undeleteVerb(delWord), "UNDL": undeleteVerb(delLine),
	}
}

// cursor is the current buffer's walker and the cursor in it.
func (s *session) cursor() (walker, pos) {
	b := s.buffers.Current()
	w := walker{s: s, b: b}

	return w, w.clamp(pos{b.Current(), s.nk.col})
}

// placeCursor puts the cursor at p in w's buffer: its line the buffer's
// current line.
func (s *session) placeCursor(w walker, p pos) {
	w.b.SetCurrent(p.line)
	s.nk.col = p.col
}

// direction is the way a command goes: the entity's own way, else its
// sign, else the command's, else ADV's or BACK's (Y01: BACK +C goes
// forward).
func (s *session) direction(way, entSign, cmdSign int) int {
	switch {
	case way != 0:
		return way
	case entSign != 0:
		return entSign
	case cmdSign != 0:
		return cmdSign
	case s.nk.back:
		return -1
	}

	return 1
}

// nkLine runs a command line's commands until the first error, which it
// returns. On a screen, the window is settled once the line is done, as
// VMS's EDT moves it (screen.go, Decision 2; testdata/edt169c's C02: BR
// 14L, the window from line 2, left it there, the cursor on row 14, where
// a window settled after BR would have gone to the buffer's top; W08's
// ADV BR 35L PAGE TOP the same). While TOP holds the window, though, each
// command's move is held to it at once (settleHeld): W07's BR 40L TOP,
// typed with line 40 held at the top, left line 41 on row 15, BR's move
// above the window having ended the hold and scrolled to the top.
func (s *session) nkLine(text string) *nkError {
	s.nk.text = text
	r := newNKReader(text, s.readBuf)

	if s.scr != nil {
		s.scr.noteCursor()
		defer s.scr.settle()
	}

	for {
		cmd, err := r.next()
		if err != nil || cmd == nil {
			return err
		}

		err = s.nkRun(cmd)

		if s.scr != nil {
			s.scr.settleHeld()
		}

		if err != nil {
			return err
		}
	}
}

// nkRun runs one command: a repeat group's commands count times, the move
// command, or a verb.
func (s *session) nkRun(c *nkCommand) *nkError {
	if c.verb == "(" {
		for range max(c.count, 1) {
			for i := range c.group {
				if err := s.nkRun(&c.group[i]); err != nil {
					return err
				}
			}
		}

		return nil
	}

	vertical := c.verb == "" && c.ent.name == "V"

	var err *nkError

	if c.verb == "" {
		err = s.nkMove(c)
	} else if run := nkVerbTable[c.verb]; run != nil {
		err = run(s, c)
	} else {
		err = &nkError{nkErrSubcommand}
	}

	if !vertical {
		s.nk.vrun = false
	}

	return err
}

// nkMove is the move command: the cursor moved by the entity, the letters
// passed over changed under DLWC or DUPC.
func (s *session) nkMove(c *nkCommand) *nkError {
	w, p := s.cursor()

	q, err := s.nkTarget(w, p, c.ent, c.sign)

	s.passOver(w, p, q)
	s.placeCursor(w, q)

	return err
}

// nkTarget is where the entity takes the cursor from p: n of it the way
// the command goes, stopping at an end with the error (Decision 4).
func (s *session) nkTarget(w walker, p pos, ent nkEntity, cmdSign int) (pos, *nkError) {
	n := ent.count
	if n < 0 {
		n = 1
	}

	if ent.isString {
		dir := s.direction(ent.way, ent.sign, cmdSign)

		q, err := s.stringTarget(w, p, ent.str, n, dir)
		if err == nil && ent.way != 0 {
			s.nk.back = ent.way < 0
		}

		return q, err
	}

	if ent.name == "V" {
		return s.verticalTarget(w, p, n, s.direction(0, ent.sign, cmdSign))
	}

	row := entityTable[ent.name]
	dir := s.direction(row.way, ent.sign, cmdSign)

	step := row.fwd
	if dir < 0 {
		step = row.back
	}

	for range n {
		q, ok := step(w, p)
		p = q

		if !ok {
			return p, pastEnd(dir)
		}
	}

	return p, nil
}

// pastEnd is the error of a motion that ran past the end it went to.
func pastEnd(dir int) *nkError {
	if dir < 0 {
		return &nkError{errPastTop}
	}

	return &nkError{errPastBottom}
}

// verticalTarget is V: n lines on at the column the run of V began at.
// In hardcopy change mode the column is the character's place in its
// line; on the screen it is the column the line shows it in, whole,
// tabs and symbols taking their width (testdata/edt169b's L02: DOWN from
// a 170-character line's 82nd character landed on T10's 1, in column 82
// of the line of tabs).
func (s *session) verticalTarget(w walker, p pos, n, dir int) (pos, *nkError) {
	if !s.nk.vrun {
		s.nk.vcol, s.nk.vrun = p.col, true

		if s.onScreen() {
			t, _ := w.text(p.line)
			s.nk.vcol = len(s.symbols(t[:min(p.col, len(t))], 0))
		}
	}

	for range n {
		var ok bool

		col := s.nk.vcol

		if s.onScreen() {
			next := p.line + 1
			if dir < 0 {
				next = p.line - 1
			}

			t, _ := w.text(next)
			col = s.atColumn(t, col)
		}

		if dir < 0 {
			p, ok = verticalBack(w, p, col)
		} else {
			p, ok = verticalFwd(w, p, col)
		}

		if !ok {
			return p, pastEnd(dir)
		}
	}

	return p, nil
}

// atColumn is the character of text that the screen shows in column col
// of the whole line (from 0), a tab or a symbol when col falls within it
// (unconfirmed), or text's end when the line is shorter.
func (s *session) atColumn(text string, col int) int {
	shown := 0

	for i := range len(text) {
		shown += len(s.symbols(text[i:i+1], shown))
		if shown > col {
			return i
		}
	}

	return len(text)
}

// passOver changes the case of the letters between p and q, the cursor's
// move, under DLWC or DUPC (C01: -L from a line's start lowered the line
// above; a move over only a terminator changes nothing).
func (s *session) passOver(w walker, p, q pos) {
	if s.nk.caseMode == caseKeep {
		return
	}

	if q.before(p) {
		p, q = q, p
	}

	w.changeCase(p, q, s.nk.caseMode)
}

// changeCase changes the case of the letters from p up to q.
func (w walker) changeCase(p, q pos, how caseChange) {
	for line := p.line; line <= q.line; line++ {
		t, ok := w.text(line)
		if !ok {
			return
		}

		from, to := 0, len(t)
		if line == p.line {
			from = min(p.col, len(t))
		}

		if line == q.line {
			to = min(q.col, len(t))
		}

		if from >= to {
			continue
		}

		b := []byte(t)
		for i := from; i < to; i++ {
			b[i] = caseOf(b[i], how)
		}

		w.b.SetText(line, string(b))
	}
}

// caseOf is c in the case how gives: the Multinational set's letters too.
func caseOf(c byte, how caseChange) byte {
	switch {
	case how == caseToLower, how == caseToggle && isCapital(c):
		return lowerMCS(c)
	case how == caseToUpper, how == caseToggle && isSmall(c):
		if isSmall(c) {
			return c - 0x20
		}
	}

	return c
}

// stringTarget is a string entity: the nth match on from p, the way dir
// goes, the cursor on the match (SET SEARCH BEGIN) or after it (END). The
// string becomes the search string, found or not; "" is the search
// string again (M07). Short of n matches, the cursor is on the last one
// found, with "String was not found". With no search string at all, the
// empty string is found at p's line's end, as S finds it (edt170b's F01:
// FNDNXT before any search; unconfirmed beyond it).
func (s *session) stringTarget(w walker, p pos, str string, n, dir int) (pos, *nkError) {
	if str == "" {
		str = s.searchString
	}

	s.searchString = str

	if str == "" {
		t, ok := w.text(p.line)
		if !ok {
			return p, &nkError{errNotFound}
		}

		return pos{p.line, len(t)}, nil
	}

	at := p

	for i := range n {
		m, ok := s.findFrom(w, at, str, dir)
		if !ok {
			if i == 0 {
				return p, &nkError{errNotFound}
			}

			return at, &nkError{errNotFound}
		}

		s.nk.found = foundString{buf: w.b, at: m, end: matchEnd(m, str)}

		at = m
		if s.set.Search.end {
			at = s.nk.found.end
		}
	}

	return at, nil
}

// foundString is where the last string search found its string, which
// CHGCSR's chart reads (strings.go).
type foundString struct {
	buf     *buffer.Buffer
	at, end pos
}

// matchEnd is where a match of str found at m ends: a CR in str is a
// line's end, so each moves the end to the next line.
func matchEnd(m pos, str string) pos {
	breaks := strings.Count(str, "\r")
	if breaks == 0 {
		return pos{m.line, m.col + len(str)}
	}

	return pos{m.line + breaks, len(str) - strings.LastIndexByte(str, '\r') - 1}
}

// findFrom finds str from p: forward, its first place starting after p
// (M07: "o" from `[f]ox` finds `f[o]x`); backward, its last place ending
// before p. A string with a CR in it (RETURN typed at FIND's prompt,
// shown ^M) matches across lines, the CR a line's end (testdata/edt172's
// P05: "Bravo^MChar" found Bravo at the end of its line, Charlie after
// it); any other string stays within a line.
func (s *session) findFrom(w walker, p pos, str string, dir int) (pos, bool) {
	if strings.Contains(str, "\r") {
		return s.findAcross(w, p, str, dir)
	}

	if dir > 0 {
		col := p.col + 1

		for line := p.line; ; line++ {
			t, ok := w.text(line)
			if !ok {
				return p, false
			}

			if col <= len(t) {
				if at := s.index(t, str, col); at >= 0 {
					return pos{line, at}, true
				}
			}

			col = 0
		}
	}

	// Under BEGIN the match starts before p; under END, where the cursor
	// is after the last match, it ends before p (unconfirmed).
	cut := p.col - 1 + len(str)
	if s.set.Search.end {
		cut = p.col - 1
	}

	for line := p.line; line >= 0; line-- {
		t, ok := w.text(line)
		if ok {
			if line == p.line {
				t = t[:max(0, min(len(t), cut))]
			}

			if at := s.lastIndex(t, str); at >= 0 {
				return pos{line, at}, true
			}
		}
	}

	return p, false
}

// findAcross is findFrom for a string with line ends in it: at each
// line, the line and the ones after it that the string reaches, joined
// by CRs, are searched for a match starting in that line.
func (s *session) findAcross(w walker, p pos, str string, dir int) (pos, bool) {
	breaks := strings.Count(str, "\r")

	// window is line's text and the next breaks lines', joined by CRs,
	// and the length of line's own text; false past the buffer's end.
	window := func(line int) (string, int, bool) {
		t, ok := w.text(line)
		if !ok {
			return "", 0, false
		}

		joined := t

		for i := 1; i <= breaks; i++ {
			next, ok := w.text(line + i)
			if !ok {
				return "", 0, false
			}

			joined += "\r" + next
		}

		return joined, len(t), true
	}

	if dir > 0 {
		col := p.col + 1

		for line := p.line; ; line++ {
			if _, ok := w.text(line); !ok {
				return p, false
			}

			if joined, own, ok := window(line); ok && col <= own {
				if at := s.index(joined, str, col); at >= 0 && at <= own {
					return pos{line, at}, true
				}
			}

			col = 0
		}
	}

	// Backward: under BEGIN the match starts before p; under END it ends
	// before p (unconfirmed, as for a string in a line).
	before := func(m pos) bool {
		q := m
		if s.set.Search.end {
			q = matchEnd(m, str)
			q.col--
		}

		return q.line < p.line || q.line == p.line && q.col < p.col
	}

	for line := p.line; line >= 0; line-- {
		joined, own, ok := window(line)
		if !ok {
			continue
		}

		for at := min(own, len(joined)-len(str)); at >= 0; at-- {
			if s.set.Search.mode.matchAt(joined, str, at) && before(pos{line, at}) {
				return pos{line, at}, true
			}
		}
	}

	return p, false
}

// fromLineMode runs line mode's commands from change mode (EXT, and a
// stay in line mode between EX and CHANGE): the cursor keeps its column
// if they leave the cursor's line current in the same buffer, and is at
// the start of the current line otherwise (edt168c's Y03).
//
// A CHANGE among them settles the cursor itself before its own commands
// run (settleCursor; E02's `EXT FIND 2;CHANGE ;2C`).
func (s *session) fromLineMode(run func()) {
	b := s.buffers.Current()
	line := b.Current()

	s.nk.endSeen, s.nk.settled = false, false
	s.nk.settle = func() {
		if nb := s.buffers.Current(); nb != b || nb.Current() != line || s.nk.endSeen {
			s.nk.col = 0
		}

		s.nk.settled = true
	}

	run()

	if !s.nk.settled {
		s.nk.settle()
	}

	s.nk.settle = nil
}

// settleCursor gives the cursor its column after line mode's commands
// so far, if EXT's are running (fromLineMode), and reports whether they
// are.
func (s *session) settleCursor() bool {
	if s.nk.settle == nil {
		return false
	}

	s.nk.settle()

	return true
}

// nkLeave notes where the cursor is as change mode goes back to line
// mode (EX, Ctrl/Z).
func (s *session) nkLeave() {
	b := s.buffers.Current()
	s.nk.left, s.nk.leftAt, s.nk.leftOK = b, b.Current(), true
	s.nk.endSeen = false
}

// nkEnter is CHANGE with no range: the cursor keeps its column if line
// mode left current the line change mode left it on, and is at the
// current line's start otherwise (Y03: EX, TYPE ., CHANGE kept it; EX,
// FIND 5, CHANGE didn't).
func (s *session) nkEnter() {
	b := s.buffers.Current()

	if !s.nk.leftOK || s.nk.left != b || s.nk.leftAt != b.Current() || s.nk.endSeen {
		s.nk.col = 0
	}

	s.nk.leftOK = false
}
