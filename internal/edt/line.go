package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is line mode's commands (the manual's Part III): the parser's
// frame, TYPE and the implied TYPE, INSERT, EXIT, QUIT, and SET and SHOW
// SUMMARY; ranges.go is the range specifier. The other commands are in files
// of their own.
//
// A line holds one command or several, each after a ";" (TYPE 1; TYPE 3).
// A command is a word, which may be shortened (T, TY, TYP are TYPE), then
// what the command takes; a line that starts with a range (4, 2 THRU 3,
// %WHOLE, =PASTE, "string") is the implied TYPE, and an empty line shows
// the next line, as does an empty command before a ";" (TYPE 5;;TYPE 6
// shows 5, 6, and 6; testdata/edt167's Z01). A command EDT can't take is
// a caret under where it went wrong, counting the "*" prompt as column 1,
// and the reason:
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
	errBufferName   = "Invalid buffer name"

	// errNotHere is a qualifier EDT knows given to a command that doesn't
	// take it (testdata/edt167's F01: FIND /STAY), said with no caret.
	errNotHere = "Invalid option for that command"
)

// cmdError is a command EDT can't take: its reason, and the index in the
// line the caret goes under. Some have no caret (current): EDT says why,
// and shows the current line (a string not found, SELECT's "No select
// range active"). Some (bare) are the reason alone (FIND's string not
// found, a qualifier the command doesn't take).
type cmdError struct {
	msg     string
	pos     int
	current bool
	bare    bool
}

// errAborted is what EDT says when a Ctrl/C stops a command that shows
// lines (testdata/edt167's N01).
const errAborted = "Aborted by CTRL/C"

// Interrupter is a Terminal that can say a Ctrl/C was typed while EDT was
// busy rather than reading: a long TYPE stops at it. A Terminal that isn't
// one is never interrupted.
type Interrupter interface {
	// Interrupted reports whether a Ctrl/C was typed since EDT last read
	// a line or asked, and forgets it.
	Interrupted() bool
}

// interrupted reports whether a Ctrl/C was typed meanwhile (Interrupter).
func (s *session) interrupted() bool {
	i, ok := s.term.(Interrupter)

	return ok && i.Interrupted()
}

// abort says a Ctrl/C stopped the command: after the driver's Cancel echo,
// CR LF, then the message.
func (s *session) abort() {
	s.lead = leadCancelled
	s.write(errAborted + "\n")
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

// ended reports whether the next characters, after blanks, end the
// command: the line's end, a ";", or a "!", which begins a comment to the
// line's end (the manual's 1.6; testdata/edt171's C13: FIND =MEMO, then
// blanks and "!Moves to the macro buffer.").
func (sc *scanner) ended() bool {
	sc.blanks()

	return sc.pos >= len(sc.text) || sc.text[sc.pos] == ';' || sc.text[sc.pos] == '!'
}

// commentNext reports whether the next character, after blanks, begins a
// comment.
func (sc *scanner) commentNext() bool {
	sc.blanks()

	return sc.peek() == '!'
}

// expectEnd is an error unless the command ends here.
func (sc *scanner) expectEnd() *cmdError {
	if sc.ended() {
		return nil
	}

	return &cmdError{msg: errUnexpected, pos: sc.pos}
}

// commandWord reads a command's word: its letters, in capitals, and
// false if a digit or "_" runs on from them (T3 and TYPE3 are no
// commands; testdata/edt167's Z01).
func (sc *scanner) commandWord() (string, bool) {
	w := sc.word()
	c := sc.peek()

	return w, !isDigit(c) && c != '_'
}

// word reads the letters at the scanner, in capitals. They are made
// capitals in the line too, as VMS's EDT makes them where it reads a
// word: a command a startup file gives is shown so above an error's caret
// (testdata/edt171's C10, "REPLACE 2;LINE 2 replaced by INS.EDT").
func (sc *scanner) word() string {
	start := sc.pos
	for sc.pos < len(sc.text) && isLetter(sc.text[sc.pos]) {
		sc.pos++
	}

	w := strings.ToUpper(sc.text[start:sc.pos])
	sc.text = sc.text[:start] + w + sc.text[sc.pos:]

	return w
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
// letters that name it (testdata/edt167's Z01: C is CHANGE, CO COPY, CL
// CLEAR, D DELETE, DEF DEFINE, F and FIN FIND, FIL FILL, I and IN INSERT,
// INC INCLUDE, R and RE REPLACE, RES RESEQUENCE, S SUBSTITUTE, SE SET, T
// TYPE, TA TAB, WR WRITE, QUIT only QUIT), and what it does, given the
// line after its name. It reports whether it ended the session. A command
// whose run is nil isn't done yet: EDT says "Unrecognized command", as for
// a word that is no command.
type lineCommand struct {
	name  string
	least int
	run   func(s *session, sc *scanner) (bool, *cmdError)
}

// lineCommands are line mode's commands. No two share a shortening: a word
// names the one command it abbreviates.
var lineCommands = []lineCommand{
	{"CHANGE", 1, (*session).changeCommand},
	{"CLEAR", 2, (*session).clearCommand},
	{"COPY", 2, (*session).copyCommand},
	{"DEFINE", 3, (*session).defineCommand},
	{"DELETE", 1, (*session).deleteCommand},
	{"EXIT", 2, (*session).exitCommand},
	{"FILL", 3, (*session).fillCommand},
	{"FIND", 1, (*session).findCommand},
	{"HELP", 1, (*session).helpCommand},
	{"INCLUDE", 3, (*session).includeCommand},
	{"INSERT", 1, (*session).insertCommand},
	{"MOVE", 1, (*session).moveCommand},
	{"NEXT", 1, (*session).nextCommand},
	{"PRINT", 1, (*session).printCommand},
	{"QUIT", 4, (*session).quitCommand},
	{"REPLACE", 1, (*session).replaceCommand},
	{"RESEQUENCE", 3, (*session).resequenceCommand},
	{"SET", 2, (*session).setCommand},
	{"SHOW", 2, (*session).showCommand},
	{"SUBSTITUTE", 1, (*session).substituteCommand},
	{"TAB", 2, (*session).tabCommand},
	{"TYPE", 1, (*session).typeCommand},
	{"WRITE", 2, (*session).writeCommand},
}

// commandLine does a line's commands, reporting whether one ended the
// session.
func (s *session) commandLine(text string) bool { return s.commandLineAt(text, 0) }

// commandLineAt is commandLine for the commands in text from start on:
// EXT's, whose errors' carets count the text before them.
func (s *session) commandLineAt(text string, start int) bool {
	sc := &scanner{text: text, pos: start}

	sc.blanks()

	if sc.pos >= len(text) {
		s.lookAfter()
		s.nextLine()

		return false
	}

	// A line that is a comment does nothing (C07: "! a comment line" in a
	// startup file moved to no other line).
	if sc.commentNext() {
		return false
	}

	for {
		done, err := s.command(sc)
		if err != nil {
			s.refuse(err, sc.text)

			return false
		}

		if done {
			return true
		}

		// A macro stopped too deep stops the rest of the line too.
		if s.macroStop() || sc.commentNext() || sc.pos >= len(sc.text) {
			return false
		}

		sc.pos++ // the ";"

		// A ";" at the line's end ends it (TYPE 7; shows 7 once).
		sc.blanks()
		if sc.pos >= len(sc.text) {
			return false
		}
	}
}

// refuse says why a command can't be taken; text is the command's line,
// which a caret is shown under. In a startup file or a macro, where no one
// typed it, the line goes first, after a blank where the prompt would be
// (testdata/edt171's C09 and M04: " FROBNICATE", then the caret), unless
// SET VERIFY has written it already (M06: the caret under the line
// verified).
func (s *session) refuse(err *cmdError, text string) {
	// Run by change mode's EXT, a message said without a caret comes
	// after a BEL (testdata/edt168b's S01: EXT TYPE SELECT).
	bell := ""
	if s.nk.inEXT {
		bell = "\a"
	}

	if err.bare {
		s.write(bell + err.msg + "\n")

		return
	}

	if err.current {
		s.write(bell + err.msg + "\n")

		b := s.buffers.Current()
		s.showLine(b, b.Current(), 0)

		return
	}

	// A replay wrote the line as it read it (recover.go).
	if s.src != nil && !s.set.Verify {
		s.write(" " + text + "\n")
	}

	s.write(strings.Repeat(" ", err.pos+1) + "^\n" + err.msg + "\n")
}

// command does the command at the scanner.
func (s *session) command(sc *scanner) (bool, *cmdError) {
	s.lookAfter()
	sc.blanks()
	start := sc.pos
	c := sc.peek()

	switch {
	case c == 0:
		return false, nil

	case c == ';':
		// An empty command before a ";" is Return alone.
		s.nextLine()

		return false, nil

	case c == '!':
		// A comment after a ";" (TYPE 1; !why) is no command.
		return false, nil

	case isLetter(c):
		// A macro's name in full, in any case, before the commands
		// (macro.go): one named TYPE is run by TYPE, not by T.
		if name, ok := s.macroAt(sc); ok {
			if err := sc.expectEnd(); err != nil {
				return false, err
			}

			return s.runMacro(name), nil
		}

		word, ok := sc.commandWord()

		for _, cmd := range lineCommands {
			if ok && cmd.run != nil && abbreviates(word, cmd.name, cmd.least) {
				done, err := cmd.run(s, sc)
				if err == errNotDone {
					err = &cmdError{msg: errUnrecognized, pos: start}
				}

				return done, err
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

// bufferSpec reads a buffer specifier, =name or BUFFER name, giving the
// buffer it names, or nil for none. A buffer not yet made is a new one
// from Lookup, which the command keeps once it has been read whole
// (session.keep), so that a command refused makes none (testdata/edt167's
// B01).
func (s *session) bufferSpec(sc *scanner) (*buffer.Buffer, *cmdError) {
	sc.blanks()
	save := sc.pos

	switch {
	case sc.peek() == '=':
		sc.pos++

	case isLetter(sc.peek()):
		// BUFFER is a whole word (unconfirmed: whether it may be
		// shortened).
		if w, ok := sc.commandWord(); !ok || w != "BUFFER" {
			sc.pos = save

			return nil, nil
		}

		sc.blanks()

	default:
		return nil, nil
	}

	name, err := bufferName(sc)
	if err != nil {
		return nil, err
	}

	return s.buffers.Lookup(name), nil
}

// bufferName reads a buffer's name: a letter, then letters, digits, and
// "_" (B01: =9Z, =_Z, and = alone are "Invalid buffer name", the caret
// where the name should start; =A$B ends the name at the "$"). EDT took a
// name of 42 characters; how long one may be is unconfirmed, and govax
// takes any.
func bufferName(sc *scanner) (string, *cmdError) {
	start := sc.pos
	if !isLetter(sc.peek()) {
		return "", &cmdError{msg: errBufferName, pos: start}
	}

	for sc.pos < len(sc.text) {
		c := sc.text[sc.pos]
		if !isLetter(c) && !isDigit(c) && c != '_' {
			break
		}

		sc.pos++
	}

	return strings.ToUpper(sc.text[start:sc.pos]), nil
}

// qualifier is one of a command's qualifiers, as given: its name, and its
// values (/BRIEF:4, /SEQUENCE:100:10), each as a whole number and as
// typed (RESEQUENCE /SEQUENCE:0.5:0.25 takes fractions; testdata/edt167c's
// X04).
type qualifier struct {
	name   string
	values []int
	texts  []string
}

// qualifierLeast is the fewest letters that name each of line mode's
// qualifiers, the same for every command (testdata/edt167's Z02: /B, /D,
// /Q, /ST, /SEQ, /NOT; /S and /N name none). /SA for SAVE is unconfirmed.
var qualifierLeast = map[string]int{
	"BRIEF":     1,
	"DUPLICATE": 1,
	"NOTYPE":    3,
	"QUERY":     1,
	"SAVE":      2,
	"SEQUENCE":  3,
	"STAY":      2,
}

// qualifiers reads a command's qualifiers, each one of names, named by its
// shortening of at least qualifierLeast's letters. One that names a
// qualifier of another command is "Invalid option for that command"
// (F01's FIND /STAY; unconfirmed for the other commands and qualifiers).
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
			if abbreviates(word, n, max(qualifierLeast[n], 1)) {
				matched = append(matched, n)
			}
		}

		if len(matched) != 1 {
			if len(matched) == 0 && knownQualifier(word) {
				return nil, &cmdError{msg: errNotHere, bare: true}
			}

			return nil, &cmdError{msg: errOption, pos: start}
		}

		q := qualifier{name: matched[0]}

		for sc.peek() == ':' {
			sc.pos++
			at := sc.pos

			whole := sc.digits()
			text := whole

			if sc.peek() == '.' {
				sc.pos++
				text += "." + sc.digits()
			}

			if text == "" || text == "." {
				return nil, &cmdError{msg: errUnexpected, pos: at}
			}

			n, _ := strconv.Atoi(whole)
			q.values = append(q.values, n)
			q.texts = append(q.texts, text)
		}

		quals = append(quals, q)
	}
}

// knownQualifier reports whether word names one of line mode's
// qualifiers.
func knownQualifier(word string) bool {
	n := 0

	for name, least := range qualifierLeast {
		if abbreviates(word, name, least) {
			n++
		}
	}

	return n == 1
}

// typeCommand is TYPE, and the implied TYPE: the range's lines shown, the
// current line made its first unless /STAY; with no range the current
// line, with a buffer and no range the whole buffer. A range of no lines
// (ALL finding none) shows [EOB]. /BRIEF[:n] shows n characters of each
// line's text, 10 unless given or 0 (A.5's T01, testdata/edt167's Z02).
// A Ctrl/C stops it (N01).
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
		b = r.buf
	case named != nil:
		r = lineList{buf: b, lines: spanOf(0, b.Len())}
	default:
		r = lineList{buf: b, lines: []int{b.Current()}, first: b.Current()}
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
			if len(q.values) > 0 && q.values[0] > 0 {
				brief = q.values[0]
			}
		case "STAY":
			stay = true
		}
	}

	b = s.buffers.Keep(b)

	if !stay {
		s.selectBuffer(b)
		b.SetCurrent(r.first)
	}

	// On the screen, TYPE's lines are in normal video, not the command
	// row's reverse (testdata/edt169b's X02: EXT TYPE's ESC [m).
	if s.onScreen() {
		s.write(plainOutput)
	}

	if len(r.lines) == 0 {
		s.showLine(b, b.Len(), 0)
	}

	for _, i := range r.lines {
		s.showLine(b, i, brief)

		if s.interrupted() {
			s.abort()

			break
		}
	}

	return false, nil
}

// selectBuffer makes b the current buffer, made if it was new
// (bufferSpec), the one it replaces kept for LAST (ranges.go's lastLine).
func (s *session) selectBuffer(b *buffer.Buffer) *buffer.Buffer {
	if cur := s.buffers.Current(); cur.Name() != b.Name() {
		s.previous = cur.Name()
	}

	return s.buffers.Select(b)
}

// insertPrompt is the insert state's prompt, after its CR: by default the
// blanks of a line number's twelve columns, so that the text typed starts
// where a line's text is shown, and none with SET NONUMBERS
// (testdata/edt167b's G02): SET PROMPT's INSERT and INSERTN.
func (s *session) insertPrompt() string {
	if !s.set.Numbers {
		return s.prompt("INSERTN")
	}

	return s.prompt("INSERT")
}

// insertCommand is INSERT: lines put above the range's first line (the
// current line with no range), which becomes the current line. "INSERT
// ;text" puts one; INSERT alone reads lines in the insert state until
// Ctrl/Z, a Ctrl/C's line an empty one (A.6's B10). The lines are numbered
// together when the insert state ends (twelve between 4 and 5 are 4.01 to
// 4.12), and the current line is shown.
func (s *session) insertCommand(sc *scanner) (bool, *cmdError) {
	if _, err := qualifiers(sc); err != nil {
		return false, err
	}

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

	if given {
		b = r.buf
	} else {
		r = lineList{buf: b, first: b.Current()}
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

	b = s.selectBuffer(b)
	b.SetCurrent(r.first)

	if !oneLine {
		var stopped bool

		texts, stopped = s.insertState()
		if stopped {
			return true, nil
		}
	}

	b.Insert(b.Current(), texts)

	s.showCurrent(b, b.Current())

	return false, nil
}

// insertState reads the lines of INSERT's insert state, until Ctrl/Z or
// the input's end; stopped says EDT was ended meanwhile.
func (s *session) insertState() (texts []string, stopped bool) {
	for {
		in := s.read(s.insertPrompt())

		switch in.Kind {
		case InputLine:
			texts = append(texts, in.Text)
		case InputCancelled, InputResumed:
			texts = append(texts, "")
		case InputEnd:
			s.journalEnd()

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

	if !s.exit(spec, sequenceOf(quals)) {
		return false, nil
	}

	s.dropJournal = !hasQualifier(quals, "SAVE")
	s.leave("")

	return true, nil
}

// fileSpec reads a file specification: the characters up to a blank, a
// "/", or a ";" that isn't a version's (a version is digits or "*":
// testdata/edt167c's X05, INCLUDE S*.TXT;*), or a quoted host path whole.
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

		if c == ';' && (sc.pos+1 >= len(sc.text) || !isDigit(sc.text[sc.pos+1]) && sc.text[sc.pos+1] != '*') {
			break
		}

		sc.pos++
	}

	return sc.text[start:sc.pos]
}

// quitCommand is QUIT [/SAVE]: EDT ends, writing nothing (A.5's E01).
func (s *session) quitCommand(sc *scanner) (bool, *cmdError) {
	quals, err := qualifiers(sc, "SAVE")
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	s.dropJournal = !hasQualifier(quals, "SAVE")

	s.leave("\n")

	return true, nil
}

// errNotDone is what a command not yet done returns once it has read
// what it can check: command says "Unrecognized command" at its word, as
// for a word that is no command.
var errNotDone = &cmdError{msg: errUnrecognized}
