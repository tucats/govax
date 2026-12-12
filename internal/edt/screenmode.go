package edt

import "strings"

// This file is nokeypad mode on the screen (docs/planning/PHASE-169 -
// EDT screen.md, subtask 5, Decisions 6, 7, 10, and 13): CHANGE at a
// VT100 under SET NOKEYPAD, from testdata/edt169's W01, M01, I01, X02,
// and E01.
//
//   - Commands are typed on the command row, each key echoed by EDT in
//     reverse video: DELETE erases the last, Ctrl/U the whole line (the
//     cursor going back to the text), and any other control key goes in
//     the line as ^x (so Ctrl/W and Ctrl/Z are no commands here). A line
//     longer than the row goes on to the message row.
//   - RETURN runs the line. Done, the command and message rows are
//     cleared; on an error, the command stays, and the message goes on
//     the message row after a bell (none under SET QUIET), both cleared
//     by the next key.
//   - The arrows act at once at an empty line (UP and DOWN are V, keeping
//     its column; RIGHT and LEFT are C); an arrow's error has no command
//     shown. In a line being typed, an arrow ends it as RETURN does,
//     without a move of its own (edt169c's C06).
//   - I with no ^Z, and R, start the insert state (screenInsert): keys go
//     into the text, the command line staying on its row until Ctrl/Z.
//   - EXT's line mode output is a message when it is one line; more is
//     shown as line mode writes it, then "Press return to continue"
//     (showOutput).
//   - EX goes back to line mode, and QUIT, EXT EXIT, and EXT QUIT end
//     EDT, each leaving the screen as VMS's EDT does (exitScreen).

// Keys the screen modes read.
const (
	keyReturn = "\r"
	keyDelete = "\x7f"
	keyCtrlU  = "\x15"
	keyCtrlZ  = "\x1a"
)

// arrowCommands are the nokeypad commands the arrow keys stand for, by
// the sequences a VT100 sends for them in either cursor key mode.
var arrowCommands = map[string]string{
	"\x1b[A": "-V", "\x1bOA": "-V",
	"\x1b[B": "+V", "\x1bOB": "+V",
	"\x1b[C": "+C", "\x1bOC": "+C",
	"\x1b[D": "-C", "\x1bOD": "-C",
}

// msgPressReturn is what EDT shows after line mode's output of more than
// a line on the screen (X02).
const msgPressReturn = "Press return to continue "

// onScreen reports whether a screen mode is running.
func (s *session) onScreen() bool { return s.scr != nil && s.scr.on }

// screenMode is nokeypad mode on the screen: CHANGE's commands run
// first, then each command line typed, until EX goes back to line mode
// (false) or a command ends the session (true).
func (s *session) screenMode(cmds string) bool {
	if s.scr == nil {
		s.scr = newScreen(s)
	}

	sc := s.scr
	sc.on = true
	s.nk.inChange = true

	defer func() {
		sc.on = false
		s.nk.inChange = false
	}()

	sc.enter(false)
	sc.center()

	var text screenText

	bell := false

	if cmds != "" {
		var leave changeLeave

		text, bell, leave = s.screenLine(cmds, "")
		if leave != changeStay {
			return s.exitScreen(text, leave)
		}
	}

	for {
		sc.draw(text, bell)

		in := s.typeScreenLine(&text)

		// The commands run in the window as the terminal is now.
		sc.resize()

		switch {
		case in.stop:
			return true
		case in.arrow != "":
			text, bell = screenText{}, false

			if err := s.nkLine(in.arrow); err != nil {
				text.msg, bell = err.msg, !s.set.Quiet
			}

			continue
		case in.line == "":
			text, bell = screenText{}, false

			continue
		}

		var leave changeLeave

		text, bell, leave = s.screenLine(in.line, shownKeys(in.line))
		if leave != changeStay {
			return s.exitScreen(text, leave)
		}
	}
}

// typedLine is what typeScreenLine read: a command line (RETURN's, or an
// arrow's in a line being typed), an arrow's command at an empty line,
// or a read that ended EDT.
type typedLine struct {
	line  string
	arrow string
	stop  bool
}

// typeScreenLine reads a command line on the command row, a key at a time
// (the file's comment). text is what the command and message rows show
// as it begins; the first key clears them.
func (s *session) typeScreenLine(text *screenText) typedLine {
	sc := s.scr

	var line []byte

	typing := false

	for {
		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return typedLine{stop: true}
		case InputCancelled, InputResumed:
			continue
		}

		key := in.Text

		if text.cmd != "" || text.msg != "" {
			*text = screenText{}
		}

		if cmd, ok := arrowCommands[key]; ok {
			if len(line) > 0 {
				return typedLine{line: string(line)}
			}

			return typedLine{arrow: cmd}
		}

		switch {
		case key == keyReturn:
			return typedLine{line: string(line)}
		case key == keyDelete:
			if len(line) > 0 {
				line = line[:len(line)-1]
			}
		case key == keyCtrlU:
			line, typing = nil, false
		case len(key) > 1 && (key[0] == 0x1B || key[0] == 0x9B || key[0] == 0x8F):
			// Another escape sequence (a keypad key's) does nothing here
			// (unconfirmed).
			continue
		default:
			line = append(line, key...)
			typing = true
		}

		*text = screenText{cmd: shownKeys(string(line)), atCommand: typing}
		sc.draw(*text, false)
	}
}

// shownKeys is a command line as the command row echoes it: a control
// character as ^ and its letter (M01's ^W and ^Z).
func shownKeys(line string) string {
	var sb strings.Builder

	for i := 0; i < len(line); i++ {
		c := line[i]

		switch {
		case c < ' ':
			sb.WriteByte('^')
			sb.WriteByte(c + '@')
		case c == 0x7F:
			sb.WriteString("^?")
		default:
			sb.WriteByte(c)
		}
	}

	return sb.String()
}

// screenKey reads a key: at a terminal that reads keys, the key; at one
// that reads lines (a command procedure, a test), each character of a
// line in turn, an escape sequence whole, then RETURN for its end.
func (s *session) screenKey() Input {
	if kr, ok := s.term.(KeyReader); ok && kr.KeyReads() && s.nk.ahead == nil {
		return kr.ReadKey()
	}

	if s.nk.ahead == nil {
		in := s.term.ReadLine("")
		if in.Kind != InputLine {
			return in
		}

		text := in.Text + keyReturn
		s.nk.ahead = &text
	}

	text := *s.nk.ahead

	n := keyLength(text)
	if rest := text[n:]; rest != "" {
		s.nk.ahead = &rest
	} else {
		s.nk.ahead = nil
	}

	return Input{Kind: InputLine, Text: text[:n]}
}

// keyLength is how many bytes of text its first key takes: an escape
// sequence (ESC [ or ESC O, its parameters, and its final character)
// whole, any other key one byte.
func keyLength(text string) int {
	if len(text) < 3 || text[0] != 0x1B || text[1] != '[' && text[1] != 'O' {
		return 1
	}

	for i := 2; i < len(text); i++ {
		if c := text[i]; c >= 0x40 && c <= 0x7E {
			return i + 1
		}
	}

	return len(text)
}

// screenLine runs a command line on the screen and gives what the
// command and message rows show after it, whether to ring, and how it
// ended the loop. shown is the line as its row echoed it.
func (s *session) screenLine(line, shown string) (screenText, bool, changeLeave) {
	sc := s.scr
	s.noteRead(line)
	s.nk.leave, s.nk.extRan, s.nk.inserting = changeStay, false, false

	err := s.nkLine(line)
	out := sc.takeOutput()

	if s.nk.leave != changeStay {
		text := screenText{cmd: shown}
		if len(out.lines) > 0 {
			text.msg = out.lines[len(out.lines)-1]
		}

		return text, false, s.nk.leave
	}

	if len(out.lines) > 1 {
		if s.showOutput(shown, out.lines) {
			return screenText{}, false, changeEnded
		}
	}

	switch {
	case err != nil && err != errStop:
		return screenText{cmd: shown, msg: err.msg}, !s.set.Quiet, changeStay
	case s.nk.inserting:
		if s.screenInsert(shown) {
			return screenText{}, false, changeEnded
		}

		return screenText{}, false, changeStay
	case len(out.lines) == 1:
		return screenText{cmd: shown, msg: out.lines[0]}, out.bell, changeStay
	}

	return screenText{}, out.bell, changeStay
}

// screenOutput is what line mode wrote during a command line on the
// screen (EXT's commands, BELL): its lines, and whether it rang.
type screenOutput struct {
	lines []string
	bell  bool
}

// takeOutput takes what was written on the screen since the last time:
// its lines without their CRs, and whether a BEL was among them.
func (sc *screen) takeOutput() screenOutput {
	text := sc.pending.String()
	sc.pending.Reset()

	var out screenOutput

	if strings.Contains(text, "\a") {
		out.bell = true
		text = strings.ReplaceAll(text, "\a", "")
	}

	text = strings.ReplaceAll(text, "\r", "")
	if text == "" {
		return out
	}

	text = strings.TrimSuffix(text, "\n")
	out.lines = strings.Split(text, "\n")

	return out
}

// showOutput shows line mode's output of more than a line (Decision 13):
// the scrolling region the whole page, the lines scrolled up from its
// foot after the command, in the command row's reverse video, then
// "Press return to continue". Any key ends it and is thrown away, and
// the window is drawn again. It reports whether the read ended EDT.
func (s *session) showOutput(cmd string, lines []string) bool {
	sc := s.scr
	sc.draw(screenText{cmd: cmd}, false)

	var out strings.Builder

	out.WriteString(sc.regionSequence(0) + at(sc.rows-1, 0) + csi("7m"))

	for _, l := range lines {
		out.WriteString("\n" + l)
	}

	out.WriteString("\n" + msgPressReturn + csi("m"))
	s.term.Write(out.String())

	sc.region, sc.rev = 0, false
	sc.forget()

	in := s.screenKey()

	return in.Kind == InputStopped || in.Kind == InputEnd
}

// exitScreen leaves the screen (E01, W01): the command and its message
// drawn, the scrolling region the whole page, the cursor on its last row
// and a line feed, scrolling the screen up a line. EX then goes back to
// line mode, whose prompt follows; a session's end writes line mode's
// leaving sequence after a CR.
func (s *session) exitScreen(text screenText, leave changeLeave) bool {
	sc := s.scr
	sc.draw(text, false)
	s.term.Write(sc.regionSequence(0) + csi("m") + at(sc.rows-1, 0) + "\n")
	sc.region, sc.rev, sc.on = 0, false, false
	s.lead = ""

	if leave == changeToLine {
		s.nkLeave()

		return false
	}

	s.leave("\r")

	return true
}

// screenInsert is the insert state of I and R on the screen (Decision 7):
// each key goes into the text at the cursor, the command line staying on
// its row. RETURN splits the line, DELETE erases the character before
// the cursor (joining the line to the one before at its start), and any
// other key, an escape sequence's characters included, is inserted.
// Ctrl/Z ends it, with SET WRAP's break (wrapInsert). It reports whether
// a read ended EDT.
func (s *session) screenInsert(cmd string) bool {
	sc := s.scr
	text := screenText{cmd: cmd}

	for {
		sc.draw(text, false)

		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return true
		case InputCancelled, InputResumed:
			continue
		}

		text = screenText{cmd: cmd}
		sc.noteCursor()

		switch key := in.Text; key {
		case keyCtrlZ:
			s.wrapInsert()
			sc.settle()

			return false
		case keyReturn:
			w, p := s.cursor()
			s.placeCursor(w, w.insertSplit(p, []string{"", ""}))
		case keyDelete:
			if err := s.nkLine("-DC"); err != nil {
				text.msg = err.msg
			}
		default:
			_ = s.insertText(key)
		}

		sc.settle()
	}
}

// wrapInsert is SET WRAP at an insert's end on the screen (edt169c's C01):
// if the cursor's column is past the wrap column, the line is broken
// after the last blank before the cursor, the cursor going with the text
// after it. Nothing wraps while the text is typed.
func (s *session) wrapInsert() {
	if s.set.Wrap == noWrap {
		return
	}

	w, p := s.cursor()

	t, ok := w.text(p.line)
	if !ok {
		return
	}

	if len(s.symbols(t[:min(p.col, len(t))], 0))+1 <= s.set.Wrap {
		return
	}

	blank := strings.LastIndexByte(t[:min(p.col, len(t))], ' ')
	if blank < 0 {
		return
	}

	at := blank + 1
	w.insertSplit(pos{p.line, at}, []string{"", ""})
	s.placeCursor(w, pos{p.line + 1, p.col - at})
}
