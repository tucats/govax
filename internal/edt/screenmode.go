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

// screenEnd is how a screen mode's loop ended: EDT ended, back to line
// mode, or SET KEYPAD or NOKEYPAD changed, for the other mode's loop.
type screenEnd int

const (
	screenEnded screenEnd = iota
	screenToLine
	screenSwitched
)

// screenMode is change mode on the screen, keypad mode under SET KEYPAD
// (keypadmode.go) and nokeypad mode under SET NOKEYPAD: CHANGE's commands
// run first, then the mode's loop, until it goes back to line mode
// (false) or ends the session (true). A command that changes SET KEYPAD
// goes to the other mode's loop, the keypad's mode set and the screen
// drawn again (testdata/edt170's P01).
func (s *session) screenMode(cmds string) bool {
	if s.scr == nil {
		s.scr = newScreen(s)
	}

	sc := s.scr
	sc.on, sc.cancelled = true, false
	s.nk.inChange = true

	defer func() {
		sc.on = false
		s.nk.inChange = false
	}()

	sc.enter(s.set.Keypad)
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
		keypad := s.set.Keypad

		var end screenEnd
		if keypad {
			end = s.keypadLoop(text, bell)
		} else {
			end = s.nokeypadLoop(text, bell)
		}

		switch end {
		case screenEnded:
			return true
		case screenToLine:
			return false
		}

		// The keypad's mode for the other loop, and the screen drawn again
		// whole, the rows below the window clear.
		if s.set.Keypad {
			sc.write("\x1b=")
		} else {
			sc.write("\x1b>")
		}

		sc.forget()

		text, bell = screenText{}, false
	}
}

// screenLeave leaves the screen as a command ended the loop (exitScreen),
// and gives the loop's end.
func (s *session) screenLeave(text screenText, leave changeLeave) screenEnd {
	if s.exitScreen(text, leave) {
		return screenEnded
	}

	return screenToLine
}

// nokeypadLoop is nokeypad mode's loop: each command line typed and run,
// until one ends the loop. text and bell are what the rows show, and
// whether to ring, as it begins.
func (s *session) nokeypadLoop(text screenText, bell bool) screenEnd {
	sc := s.scr

	for {
		sc.draw(text, bell)

		in := s.typeScreenLine(&text)

		// The commands run in the window as the terminal is now.
		sc.resize()

		switch {
		case in.stop:
			return screenEnded
		case in.arrow != "":
			text, bell = screenText{}, false

			if err := s.nkLine(in.arrow); err != nil {
				text.msg, bell = err.msg, !s.set.Quiet
			}

			continue
		case in.cancel != "":
			// After a Ctrl/C EDT draws the whole screen again over the
			// driver's Cancel and rings (Decision 14).
			sc.forget()

			text, bell = screenText{msg: in.cancel}, !s.set.Quiet
			if in.cancel == errAborted {
				// "Aborted by CTRL/C" is cleared at once.
				sc.draw(text, bell)
				text, bell = screenText{}, false
			}

			continue
		case in.line == "":
			text, bell = screenText{}, false

			continue
		}

		var leave changeLeave

		text, bell, leave = s.screenLine(in.line, shownKeys(in.line))
		if leave != changeStay {
			return s.screenLeave(text, leave)
		}

		if s.set.Keypad {
			return screenSwitched
		}
	}
}

// typedLine is what typeScreenLine read: a command line (RETURN's, or an
// arrow's in a line being typed), an arrow's command at an empty line,
// the message for a line a Ctrl/C cancelled, or a read that ended EDT.
type typedLine struct {
	line   string
	arrow  string
	cancel string
	stop   bool
}

// msgIgnored is what EDT says after a Ctrl/C that cancelled nothing.
const msgIgnored = "CTRL/C ignored"

// typeScreenLine reads a command line on the command row, a key at a time
// (the file's comment). text is what the command and message rows show
// as it begins; the first key clears them.
func (s *session) typeScreenLine(text *screenText) typedLine {
	sc := s.scr

	var line []byte

	typing, cancelled := false, false

	for {
		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return typedLine{stop: true}
		case InputCancelled:
			// The driver has echoed Cancel; EDT notes it and reads on
			// (edt169c's C05).
			cancelled, sc.cancelled = true, true

			continue
		case InputResumed:
			// Ctrl/Y and CONTINUE: EDT draws nothing again, DCL's lines
			// staying on the screen until REF (E01).
			continue
		}

		key := in.Text

		// After a Ctrl/C at an empty line, the next key is thrown away.
		if cancelled && len(line) == 0 {
			return typedLine{cancel: msgIgnored}
		}

		if text.cmd != "" || text.msg != "" {
			*text = screenText{}
		}

		// A line a Ctrl/C was typed in isn't run at its end.
		ended := typedLine{line: string(line)}
		if cancelled {
			ended = typedLine{cancel: errAborted}
		}

		if cmd, ok := arrowCommands[key]; ok {
			if len(line) > 0 {
				return ended
			}

			return typedLine{arrow: cmd}
		}

		switch {
		case key == keyReturn:
			return ended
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
// line in turn, an escape sequence whole, then RETURN for its end. Each
// key is journaled as it is read (journal.go).
func (s *session) screenKey() Input {
	if s.replay != nil {
		if in, ok := s.replayKey(); ok {
			return in
		}
	}

	in := s.nextScreenKey()
	s.journalKey(in)

	return in
}

// nextScreenKey is screenKey's read.
func (s *session) nextScreenKey() Input {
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
	sc.errRow = ""

	err := s.nkLine(line)
	out := sc.takeOutput()

	if s.nk.leave != changeStay {
		text := screenText{cmd: shown}
		if len(out.lines) > 0 {
			text.msg, text.plain = plainLine(out.lines[len(out.lines)-1])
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
		if sc.errRow != "" {
			shown, sc.errRow = sc.errRow, ""
		}

		return screenText{cmd: shown, msg: err.msg}, !s.set.Quiet, changeStay
	case s.nk.inserting:
		text, bell, ended := s.screenInsert(shown)
		if ended {
			return screenText{}, false, changeEnded
		}

		return text, bell, changeStay
	case len(out.lines) == 1:
		text := screenText{cmd: shown}
		text.msg, text.plain = plainLine(out.lines[0])

		return text, out.bell, changeStay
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

// plainOutput is what TYPE writes on the screen before its lines: the
// rendition normal, where EXT's output is otherwise in the command row's
// reverse video (X02).
const plainOutput = "\x1b[m"

// plainLine is a line of output as a message: its text, and whether it
// is in normal video (TYPE's).
func plainLine(line string) (string, bool) {
	if !strings.Contains(line, plainOutput) {
		return line, false
	}

	return strings.ReplaceAll(line, plainOutput, ""), true
}

// showOutput shows line mode's output of more than a line (Decision 13):
// the scrolling region the whole page, the lines scrolled up from its
// foot after the command, in the command row's reverse video, then
// "Press return to continue". Any key ends it and is thrown away, and
// the window is drawn again. It reports whether the read ended EDT.
func (s *session) showOutput(cmd string, lines []string) bool {
	sc := s.scr
	sc.drawCommand(screenText{cmd: cmd})

	var out strings.Builder

	// The first line on the message row, each line's end scrolling the
	// whole page up a row, the command with it (X02's bytes).
	out.WriteString(sc.regionSequence(0) + at(sc.rows-1, 0) + csi("7m"))

	rev := true

	for i, l := range lines {
		if i > 0 {
			out.WriteString("\n")
		}

		if strings.Contains(l, plainOutput) {
			rev = false
		}

		out.WriteString(l)
	}

	out.WriteString("\n")

	if !rev {
		out.WriteString(csi("7m"))
	}

	out.WriteString(msgPressReturn)
	sc.write(out.String())

	// The next draw clears the page and draws it all.
	sc.rev = true
	sc.forget()

	// Any key ends it, and is thrown away (C04).
	in := s.screenKey()

	return in.Kind == InputStopped || in.Kind == InputEnd
}

// verifyLine writes a line SET VERIFY shows as a macro runs on the screen
// (testdata/edt171's M10): on the command row from its first column, in
// the row's reverse video, a CR after it, as VMS writes it. It isn't
// line mode's output, so no "Press return to continue" follows it; the
// next drawing of the screen clears it.
func (sc *screen) verifyLine(text string) {
	row := sc.rows - 2

	var out strings.Builder

	out.WriteString(at(row, 0))
	sc.rendition(&out, true)
	out.WriteString(text + "\r")
	sc.write(out.String())

	if sc.shown == nil || len(sc.shown) != sc.rows {
		return
	}

	// The row now holds the text over what was there.
	for i := range min(len(text), sc.cols) {
		sc.shown[row][i] = cell{ch: text[i], rev: true}
	}
}

// exitScreen leaves the screen (E01, W01): the command and its message
// drawn, the scrolling region the whole page, the cursor on its last row
// and a line feed, scrolling the screen up a line. EX then goes back to
// line mode, whose prompt follows; a session's end writes line mode's
// leaving sequence after a CR.
func (s *session) exitScreen(text screenText, leave changeLeave) bool {
	sc := s.scr
	sc.draw(text, false)

	if s.set.Keypad {
		// The keypad back to its numeric mode (edt170's Ctrl/Z).
		sc.write("\x1b>")
	}

	sc.write(sc.regionSequence(0) + csi("m") + at(sc.rows-1, 0) + "\n")
	sc.region, sc.rev, sc.on = 0, false, false
	s.lead = ""

	if leave == changeToLine {
		s.nkLeave()

		return false
	}

	lead := leadCR
	if sc.cancelled {
		lead = leadCancelled
	}

	s.leave(lead)

	return true
}

// screenInsert is the insert state of I and R on the screen (Decision 7):
// each key goes into the text at the cursor, the command line staying on
// its row. RETURN splits the line, DELETE erases the character before
// the cursor (joining the line to the one before at its start), and any
// other key, an escape sequence's characters included, is inserted.
// Ctrl/Z ends it, with SET WRAP's break (wrapInsert). It gives what the
// command and message rows show after it, whether to ring, and whether
// a read ended EDT. A Ctrl/C doesn't stop it: keys go on into the text,
// and at its end EDT draws the screen again, rings, and says "CTRL/C
// ignored" (edt169c's C05).
func (s *session) screenInsert(cmd string) (screenText, bool, bool) {
	sc := s.scr
	text := screenText{cmd: cmd}
	cancelled := false

	for {
		sc.draw(text, false)

		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return screenText{}, false, true
		case InputCancelled:
			cancelled, sc.cancelled = true, true

			continue
		case InputResumed:
			continue
		}

		text = screenText{cmd: cmd}
		sc.noteCursor()

		switch key := in.Text; key {
		case keyCtrlZ:
			s.wrapInsert()
			sc.settle()

			if cancelled {
				sc.forget()

				return screenText{msg: msgIgnored}, !s.set.Quiet, false
			}

			return screenText{}, false, false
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
