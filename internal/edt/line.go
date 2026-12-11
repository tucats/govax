package edt

import (
	"errors"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is line mode's commands (the manual's Part III) as Phase 166
// has them: the parser's frame, the range specifier as testdata/edt166
// uses it, TYPE and the implied TYPE, INSERT, EXIT, QUIT, and SET and
// SHOW SUMMARY. Phase 167 completes the rest.
//
// A line holds one command or several, each after a ";" (TYPE 1; TYPE 3).
// A command is a word, which may be shortened (T, TY, TYP are TYPE), then
// what the command takes; a line that starts with a range (4, 2 THRU 3,
// %WHOLE, =PASTE, "string") is the implied TYPE, and an empty line shows
// the next line. A command EDT can't take is a caret under where it went
// wrong, counting the "*" prompt as column 1, and the reason:
//
//	*TYPE 2 3
//	        ^
//	Unexpected characters after end of command

// The reasons a command is refused (A.5's C01).
const (
	errUnrecognized = "Unrecognized command"
	errOption       = "Unrecognized command option"
	errUnexpected   = "Unexpected characters after end of command"
	errNotFound     = "String was not found"
	errParameter    = "Invalid parameter for SET or SHOW"

	// errNoRoom is INSERT's when no line numbers are left between two
	// lines (govax's text, unconfirmed).
	errNoRoom = "No room for the lines inserted"
)

// cmdError is a command EDT can't take: its reason, and the index in the
// line the caret goes under. A string not found has no caret: EDT says so
// and shows the current line.
type cmdError struct {
	msg string
	pos int
}

// scanner is a command line being read.
type scanner struct {
	text string
	pos  int
}

func (sc *scanner) blanks() {
	for sc.pos < len(sc.text) && (sc.text[sc.pos] == ' ' || sc.text[sc.pos] == '\t') {
		sc.pos++
	}
}

// peek is the next character, 0 at the line's end.
func (sc *scanner) peek() byte {
	if sc.pos >= len(sc.text) {
		return 0
	}

	return sc.text[sc.pos]
}

// at reports whether the next characters, after blanks, end the command:
// the line's end or a ";".
func (sc *scanner) ended() bool {
	sc.blanks()

	return sc.pos >= len(sc.text) || sc.text[sc.pos] == ';'
}

// expectEnd is an error unless the command ends here.
func (sc *scanner) expectEnd() *cmdError {
	if sc.ended() {
		return nil
	}

	return &cmdError{msg: errUnexpected, pos: sc.pos}
}

// word reads the letters at the scanner, in capitals.
func (sc *scanner) word() string {
	start := sc.pos
	for sc.pos < len(sc.text) && isLetter(sc.text[sc.pos]) {
		sc.pos++
	}

	return strings.ToUpper(sc.text[start:sc.pos])
}

// digits reads the digits at the scanner.
func (sc *scanner) digits() string {
	start := sc.pos
	for sc.pos < len(sc.text) && isDigit(sc.text[sc.pos]) {
		sc.pos++
	}

	return sc.text[start:sc.pos]
}

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// abbreviates reports whether word is name or a shortening of it at least
// least letters long.
func abbreviates(word, name string, least int) bool {
	return len(word) >= least && strings.HasPrefix(name, word)
}

// lineCommand is one of line mode's commands: its name, the fewest
// letters that name it (A.5, A.6: T is TYPE, EX is EXIT, QUIT is only
// QUIT; the rest unconfirmed), and what it does, given the line after
// its name. It reports whether it ended the session.
type lineCommand struct {
	name  string
	least int
	run   func(s *session, sc *scanner) (bool, *cmdError)
}

// lineCommands are the commands Phase 166 knows.
var lineCommands = []lineCommand{
	{"EXIT", 2, (*session).exitCommand},
	{"INSERT", 1, (*session).insertCommand},
	{"QUIT", 4, (*session).quitCommand},
	{"SET", 3, (*session).setCommand},
	{"SHOW", 2, (*session).showCommand},
	{"TYPE", 1, (*session).typeCommand},
}

// commandLine does a line's commands, reporting whether one ended the
// session.
func (s *session) commandLine(text string) bool {
	sc := &scanner{text: text}

	sc.blanks()

	if sc.pos >= len(text) {
		s.nextLine()

		return false
	}

	for {
		done, err := s.command(sc)
		if err != nil {
			s.refuse(err)

			return false
		}

		if done {
			return true
		}

		sc.blanks()
		if sc.pos >= len(text) {
			return false
		}

		sc.pos++ // the ";"
		if sc.ended() && sc.pos >= len(text) {
			return false
		}
	}
}

// refuse says why a command can't be taken.
func (s *session) refuse(err *cmdError) {
	if err.msg == errNotFound {
		s.write(errNotFound + "\n")

		b := s.buffers.Current()
		s.showLine(b, b.Current(), 0)

		return
	}

	s.write(strings.Repeat(" ", err.pos+1) + "^\n" + err.msg + "\n")
}

// command does the command at the scanner.
func (s *session) command(sc *scanner) (bool, *cmdError) {
	sc.blanks()
	start := sc.pos
	c := sc.peek()

	switch {
	case c == 0 || c == ';':
		return false, nil

	case isLetter(c):
		word := sc.word()

		for _, cmd := range lineCommands {
			if abbreviates(word, cmd.name, cmd.least) {
				return cmd.run(s, sc)
			}
		}

		return false, &cmdError{msg: errUnrecognized, pos: start}

	case startsRange(c):
		return s.typeCommand(sc)
	}

	return false, &cmdError{msg: errUnexpected, pos: start}
}

// startsRange reports whether c begins a range or a buffer specifier, as
// a line of the implied TYPE begins.
func startsRange(c byte) bool {
	return isDigit(c) || strings.IndexByte(`.+-"'%=`, c) >= 0
}

// nextLine is an empty line: the next line shown, and made current
// (A.5's T02).
func (s *session) nextLine() {
	b := s.buffers.Current()
	if !b.AtEnd() {
		b.SetCurrent(b.Current() + 1)
	}

	s.showLine(b, b.Current(), 0)
}

// lineRange is a range of lines, from and to by index, to at most the
// buffer's end (shown as [EOB]); to before from is no lines.
type lineRange struct {
	from, to int
}

// bufferSpec reads a buffer specifier (=name), giving the buffer it names
// (made if need be), or nil for none.
func (s *session) bufferSpec(sc *scanner) (*buffer.Buffer, *cmdError) {
	sc.blanks()
	if sc.peek() != '=' {
		return nil, nil
	}

	sc.pos++
	start := sc.pos

	for sc.pos < len(sc.text) && (isLetter(sc.text[sc.pos]) || isDigit(sc.text[sc.pos]) ||
		sc.text[sc.pos] == '$' || sc.text[sc.pos] == '_') {
		sc.pos++
	}

	if sc.pos == start {
		return nil, &cmdError{msg: errUnexpected, pos: start}
	}

	return s.buffers.Find(sc.text[start:sc.pos]), nil
}

// rangeSpec reads a range of b's lines (the manual's range specifier, as
// far as Phase 166 has it), reporting false when there is none.
func (s *session) rangeSpec(sc *scanner, b *buffer.Buffer) (lineRange, bool, *cmdError) {
	if sc.ended() || sc.peek() == '/' {
		return lineRange{}, false, nil
	}

	// A word range may follow a "%", as the implied TYPE's must.
	save := sc.pos
	if sc.peek() == '%' {
		sc.pos++
	}

	if isLetter(sc.peek()) {
		cur := b.Current()

		switch sc.word() {
		case "WHOLE":
			return lineRange{0, b.Len()}, true, nil
		case "REST":
			return lineRange{cur, b.Len()}, true, nil
		case "BEFORE":
			return lineRange{0, cur - 1}, true, nil
		}
	}

	sc.pos = save
	if sc.peek() == '%' {
		sc.pos++
	}

	from, err := s.single(sc, b, false)
	if err != nil {
		return lineRange{}, false, err
	}

	sc.blanks()

	switch {
	case sc.peek() == ':':
		sc.pos++
	case isLetter(sc.peek()):
		save := sc.pos
		if !abbreviates(sc.word(), "THRU", 4) {
			sc.pos = save

			return lineRange{from, from}, true, nil
		}
	default:
		return lineRange{from, from}, true, nil
	}

	// TYPE 2 THRU is TYPE 2 (A.5's C01).
	if sc.ended() || sc.peek() == '/' {
		return lineRange{from, from}, true, nil
	}

	to, err := s.single(sc, b, true)
	if err != nil {
		return lineRange{}, false, err
	}

	// A range backwards is its first line (TYPE 5 THRU 2).
	return lineRange{from, max(to, from)}, true, nil
}

// single reads one line of a range: a line number, ".", +n, -n, BEGIN,
// END, or a string. A number is the first line numbered at or after it,
// or as a range's end (asEnd) the last numbered at or before it (TYPE 2.5
// is line 3; TYPE 2 THRU 99 ends at the last line, not [EOB]).
func (s *session) single(sc *scanner, b *buffer.Buffer, asEnd bool) (int, *cmdError) {
	sc.blanks()
	start := sc.pos
	cur := b.Current()
	c := sc.peek()

	switch {
	case isDigit(c) || c == '.' && sc.pos+1 < len(sc.text) && isDigit(sc.text[sc.pos+1]):
		text := sc.digits()
		if sc.peek() == '.' {
			sc.pos++
			text += "." + sc.digits()
		}

		n, ok := buffer.ParseNumber(text)
		if !ok {
			return 0, &cmdError{msg: errUnexpected, pos: start}
		}

		i := b.AtOrAfter(n)
		if l, found := b.Line(i); asEnd && (!found || l.Num != n) {
			i--
		}

		return i, nil

	case c == '.':
		sc.pos++

		return cur, nil

	case c == '"' || c == '\'':
		return s.searchSpec(sc, b, false)

	case c == '+' || c == '-':
		sc.pos++

		if q := sc.peek(); q == '"' || q == '\'' {
			return s.searchSpec(sc, b, c == '-')
		}

		n, err := strconv.Atoi(sc.digits())
		if err != nil {
			return 0, &cmdError{msg: errUnexpected, pos: sc.pos}
		}

		if c == '-' {
			return max(cur-n, 0), nil
		}

		return min(cur+n, b.Len()), nil

	case isLetter(c):
		switch sc.word() {
		case "BEGIN":
			return 0, nil
		case "END":
			return b.Len(), nil
		}
	}

	return 0, &cmdError{msg: errUnexpected, pos: start}
}

// searchSpec reads a quoted string and finds the line holding it: on or
// after the current line, or (back) before it. A string with no closing
// quote is the rest of the line (A.5's C01). The search is SET SEARCH
// GENERAL's, case ignored (Phase 167 has the rest of SET SEARCH, and
// where in the line the last string was found).
func (s *session) searchSpec(sc *scanner, b *buffer.Buffer, back bool) (int, *cmdError) {
	quote := sc.text[sc.pos]
	sc.pos++

	end := strings.IndexByte(sc.text[sc.pos:], quote)
	if end < 0 {
		end = len(sc.text) - sc.pos
	}

	want := strings.ToLower(sc.text[sc.pos : sc.pos+end])
	sc.pos = min(sc.pos+end+1, len(sc.text))

	holds := func(i int) bool {
		l, _ := b.Line(i)

		return strings.Contains(strings.ToLower(l.Text), want)
	}

	if back {
		for i := b.Current() - 1; i >= 0; i-- {
			if holds(i) {
				return i, nil
			}
		}
	} else {
		for i := b.Current(); i < b.Len(); i++ {
			if holds(i) {
				return i, nil
			}
		}
	}

	return 0, &cmdError{msg: errNotFound}
}

// qualifier is one of a command's qualifiers, as given: its name, where
// it was, and its values (/BRIEF:4, /SEQUENCE:100:10).
type qualifier struct {
	name   string
	values []int
}

// qualifiers reads a command's qualifiers, each named by any shortening
// of one of names that names no other (unconfirmed: VMS's EDT's shortest
// forms are Phase 167's probe's).
func qualifiers(sc *scanner, names ...string) ([]qualifier, *cmdError) {
	var quals []qualifier

	for {
		sc.blanks()
		if sc.peek() != '/' {
			return quals, nil
		}

		sc.pos++
		start := sc.pos
		word := sc.word()

		var matched []string

		for _, n := range names {
			if word != "" && strings.HasPrefix(n, word) {
				matched = append(matched, n)
			}
		}

		if len(matched) != 1 {
			return nil, &cmdError{msg: errOption, pos: start}
		}

		q := qualifier{name: matched[0]}

		for sc.peek() == ':' {
			sc.pos++
			at := sc.pos

			n, err := strconv.Atoi(sc.digits())
			if err != nil {
				return nil, &cmdError{msg: errUnexpected, pos: at}
			}

			q.values = append(q.values, n)
		}

		quals = append(quals, q)
	}
}

// typeCommand is TYPE, and the implied TYPE: the range's lines shown, the
// current line made its first unless /STAY; with no range the current
// line, with a buffer and no range the whole buffer. /BRIEF[:n] shows n
// characters of each line's text, 10 unless given (A.5's T01).
func (s *session) typeCommand(sc *scanner) (bool, *cmdError) {
	named, err := s.bufferSpec(sc)
	if err != nil {
		return false, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		return false, err
	}

	switch {
	case given:
	case named != nil:
		r = lineRange{0, b.Len()}
	default:
		r = lineRange{b.Current(), b.Current()}
	}

	quals, err := qualifiers(sc, "BRIEF", "STAY")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	brief, stay := 0, false

	for _, q := range quals {
		switch q.name {
		case "BRIEF":
			brief = 10
			if len(q.values) > 0 {
				brief = q.values[0]
			}
		case "STAY":
			stay = true
		}
	}

	if !stay {
		s.buffers.Select(b.Name())

		if r.from <= r.to {
			b.SetCurrent(r.from)
		}
	}

	for i := r.from; i <= r.to; i++ {
		s.showLine(b, i, brief)

		if i >= b.Len() {
			break
		}
	}

	return false, nil
}

// insertPrompt is the insert state's prompt, after its CR: the blanks of
// a line number's twelve columns, so that the text typed starts where a
// line's text is shown.
var insertPrompt = strings.Repeat(" ", buffer.NumberColumns)

// insertCommand is INSERT: lines put above the range's first line (the
// current line with no range), which becomes the current line. "INSERT
// ;text" puts one; INSERT alone reads lines in the insert state until
// Ctrl/Z, a Ctrl/C's line an empty one (A.6's B10). The lines are numbered
// together when the insert state ends (twelve between 4 and 5 are 4.01 to
// 4.12), and the current line is shown.
func (s *session) insertCommand(sc *scanner) (bool, *cmdError) {
	named, err := s.bufferSpec(sc)
	if err != nil {
		return false, err
	}

	b := s.buffers.Current()
	if named != nil {
		b = named
	}

	r, given, err := s.rangeSpec(sc, b)
	if err != nil {
		return false, err
	}

	if !given {
		r = lineRange{b.Current(), b.Current()}
	}

	var texts []string

	sc.blanks()

	oneLine := sc.peek() == ';'
	if oneLine {
		texts = []string{sc.text[sc.pos+1:]}
		sc.pos = len(sc.text)
	} else if err := sc.expectEnd(); err != nil {
		return false, err
	}

	s.buffers.Select(b.Name())
	b.SetCurrent(r.from)

	if !oneLine {
		var stopped bool

		texts, stopped = s.insertState()
		if stopped {
			return true, nil
		}
	}

	if _, err := b.Insert(b.Current(), texts); errors.Is(err, buffer.ErrNoRoom) {
		s.write(errNoRoom + "\n")
	}

	s.showLine(b, b.Current(), 0)

	return false, nil
}

// insertState reads the lines of INSERT's insert state, until Ctrl/Z or
// the input's end; stopped says EDT was ended meanwhile.
func (s *session) insertState() (texts []string, stopped bool) {
	for {
		in := s.read(insertPrompt)

		switch in.Kind {
		case InputLine:
			texts = append(texts, in.Text)
		case InputCancelled, InputResumed:
			texts = append(texts, "")
		case InputEnd:
			return texts, false
		case InputStopped:
			return nil, true
		}
	}
}

// exitCommand is EXIT [file] [/SEQUENCE[:initial[:increment]]] [/SAVE],
// its qualifiers after its file (A.5's Q05).
func (s *session) exitCommand(sc *scanner) (bool, *cmdError) {
	spec := fileSpec(sc)

	quals, err := qualifiers(sc, "SAVE", "SEQUENCE")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	var seq Sequence

	for _, q := range quals {
		if q.name != "SEQUENCE" {
			continue
		}

		seq.Given = true

		if len(q.values) > 0 {
			seq.Initial, seq.HasInitial = q.values[0], true
		}

		if len(q.values) > 1 {
			seq.Increment, seq.HasIncrement = q.values[1], true
		}
	}

	if !s.exit(spec, seq) {
		return false, nil
	}

	s.leave("")

	return true, nil
}

// fileSpec reads a file specification: the characters up to a blank, a
// "/", or a ";" that isn't a version's, or a quoted host path whole.
func fileSpec(sc *scanner) string {
	sc.blanks()
	start := sc.pos

	if sc.peek() == '"' {
		end := strings.IndexByte(sc.text[sc.pos+1:], '"')
		if end < 0 {
			sc.pos = len(sc.text)
		} else {
			sc.pos += end + 2
		}

		return sc.text[start:sc.pos]
	}

	for sc.pos < len(sc.text) {
		c := sc.text[sc.pos]
		if c == ' ' || c == '\t' || c == '/' {
			break
		}

		if c == ';' && (sc.pos+1 >= len(sc.text) || !isDigit(sc.text[sc.pos+1])) {
			break
		}

		sc.pos++
	}

	return sc.text[start:sc.pos]
}

// quitCommand is QUIT [/SAVE]: EDT ends, writing nothing (A.5's E01).
func (s *session) quitCommand(sc *scanner) (bool, *cmdError) {
	if _, err := qualifiers(sc, "SAVE"); err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	s.leave("\n")

	return true, nil
}

// setParameter reads SET's or SHOW's parameter: SUMMARY or NOSUMMARY
// (Phase 167 has the rest), "" with an error for any other.
func setParameter(sc *scanner, show bool) (string, *cmdError) {
	sc.blanks()
	start := sc.pos
	word := sc.word()

	switch {
	case abbreviates(word, "SUMMARY", 2):
		return "SUMMARY", nil
	case !show && abbreviates(word, "NOSUMMARY", 4):
		return "NOSUMMARY", nil
	}

	return "", &cmdError{msg: errParameter, pos: start}
}

// setCommand is SET [NO]SUMMARY.
func (s *session) setCommand(sc *scanner) (bool, *cmdError) {
	param, err := setParameter(sc, false)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	s.summary = param == "SUMMARY"

	return false, nil
}

// showCommand is SHOW SUMMARY (A.5's X03).
func (s *session) showCommand(sc *scanner) (bool, *cmdError) {
	if _, err := setParameter(sc, true); err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	if s.summary {
		s.write("summary\n")
	} else {
		s.write("nosummary\n")
	}

	return false, nil
}
