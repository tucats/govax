package edt

import "github.com/tucats/govax/internal/edt/buffer"

// This file is hardcopy change mode (the phase doc's subtask 8, from
// testdata/edt168's E01 to E03, X01, Y06, and Y07): line mode's CHANGE,
// the C* loop over the nokeypad engine, and the verbs that leave it or
// reach past the engine: EX, QUIT, EXT, BELL, DEFK, HELP, and those that
// only change a screen.
//
// The frame is line mode's (output.go): after a line read, a CR, then
// the cursor's line (cursorShown) and a line's end, and the prompt C*
// after its CR. A message goes before the line: BEL, its text, a line's
// end. EXT's line mode output goes first, then an empty line.

// changePrompt is change mode's prompt at a hardcopy terminal, after its
// CR (SHOW PROMPT HCCHANGE's "<CR><LF>C*": the LF ends the line before).
const changePrompt = "C*"

// msgPressKey is DEFK's request (X01); a key it can't define is SHOW
// KEY's errNotDefinable.
const msgPressKey = "Press the key you wish to define"

// changeLeave is how a change mode command line ended the loop.
type changeLeave int

const (
	// changeStay goes on reading commands.
	changeStay changeLeave = iota

	// changeToLine goes back to line mode (EX, Ctrl/Z).
	changeToLine

	// changeEnded ended the session (QUIT, or EXT's EXIT or QUIT).
	changeEnded
)

// errStop is what a verb that ends change mode returns: the line's
// commands stop, and no message is shown.
var errStop = &nkError{}

// hardcopy reports whether the terminal is a hardcopy one (SET TERMINAL
// HCPY, or one EDT started at that isn't a VT100 or a VT52), where
// CHANGE is hardcopy change mode. The screen modes are Phase 169's.
func (s *session) hardcopy() bool { return s.set.Terminal.Kind == hardcopyKind }

// hardcopyKind is SHOW TERMINAL's name for a hardcopy terminal.
const hardcopyKind = "Hardcopy"

// changeCommand is CHANGE [=buffer] [range] [;commands] (E01).
//   - A qualifier is "Unrecognized command option".
//   - With no range, the cursor is where change mode left it (Decision
//     2); a range puts it at its first line's start, a string just after
//     the match (`CHANGE "line"` gave `line[ ]three`), and a buffer named
//     alone at its first line. A string not found is line mode's "String
//     was not found", and EDT stays in line mode.
//   - The commands after a ";" are nokeypad commands, run after the move;
//     their error is shown, and change mode goes on.
//   - Run by EXT, in change mode already, it moves and runs its commands
//     there (E02's `EXT FIND 2;CHANGE ;2C`).
//
// At a VT100 CHANGE is the screen (screenmode.go): keypad mode under SET
// KEYPAD, the default (keypadmode.go), nokeypad mode under SET NOKEYPAD.
// At a VT52 change mode isn't govax's, and CHANGE is "Unrecognized
// command".
func (s *session) changeCommand(sc *scanner) (bool, *cmdError) {
	// A startup file can't enter change mode: EDT says so and the file
	// goes on (testdata/edt171's C11; SET MODE CHANGE does it instead). A
	// macro can't either (unconfirmed). A journal's replay can (R06).
	if s.src != nil {
		s.write(msgChangeNotHere + "\n")

		return false, nil
	}

	if _, err := qualifiers(sc); err != nil {
		return false, err
	}

	screen := !s.hardcopy()
	if screen && !s.nk.inChange && s.set.Terminal.Kind != "VT100" {
		return false, errNotDone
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
		if err.msg == errNotFound {
			err = &cmdError{msg: errNotFound, bare: true}
		}

		return false, err
	}

	sc.blanks()

	cmds := ""
	if sc.peek() == ';' {
		cmds = sc.text[sc.pos+1:]
		sc.pos = len(sc.text)
	} else if err := sc.expectEnd(); err != nil {
		return false, err
	}

	switch {
	case given:
		s.changeTo(r.buf, r.first, named != nil)
	case named != nil:
		s.changeTo(named, 0, true)
	case !s.settleCursor():
		s.nkEnter()
	}

	if s.nk.inChange {
		return false, s.changeEXT(cmds)
	}

	if screen {
		return s.screenMode(cmds), nil
	}

	return s.changeMode(cmds), nil
}

// changeTo puts the cursor at line i of b, b made current: at the line's
// start, or after the string a search found there.
func (s *session) changeTo(b *buffer.Buffer, i int, named bool) {
	if named {
		s.previous = s.buffers.Current().Name()
	}

	b = s.selectBuffer(b)
	b.SetCurrent(i)

	s.nk.col = 0
	if f := s.found; f.buf == b && f.line == b.Current() {
		s.nk.col = f.col + len(s.searchString)
	}

	s.nk.leftOK, s.nk.settled = false, true
}

// changeEXT runs CHANGE's commands for EXT, in change mode already: an
// error is said as change mode says it, before EXT's empty line
// (unconfirmed).
func (s *session) changeEXT(cmds string) *cmdError {
	if err := s.nkLine(cmds); err != nil && err != errStop {
		s.write("\a" + err.msg + "\n")
	}

	return nil
}

// changeMode is hardcopy change mode's loop: cmds run first, then each
// line read at C* is run, and the cursor's line shown after it, until EX
// or Ctrl/Z goes back to line mode or a command ends the session, which
// it reports. In a command procedure the input's end ends the session,
// as in line mode.
func (s *session) changeMode(cmds string) bool {
	s.nk.inChange = true
	defer func() { s.nk.inChange = false }()

	text := cmds

	for {
		switch s.changeLine(text) {
		case changeToLine:
			s.nkLeave()

			return false
		case changeEnded:
			return true
		}

		in := s.readAhead(changePrompt)

		switch in.Kind {
		case InputStopped:
			return true

		case InputEnd:
			if !s.term.Interactive() {
				return true
			}

			s.nkLeave()

			return false

		case InputCancelled, InputResumed:
			in.Text = ""
		}

		text = in.Text
	}
}

// changeLine runs a command line's nokeypad commands and shows the
// cursor's line after them, its error before it.
func (s *session) changeLine(text string) changeLeave {
	s.nk.leave, s.nk.extRan = changeStay, false

	err := s.nkLine(text)

	if s.nk.leave != changeStay {
		return s.nk.leave
	}

	switch {
	case err != nil:
		s.write("\a" + err.msg + "\n")
	case s.nk.extRan:
		// The empty line, with no CR before it if EXT wrote nothing
		// (E02's EXT FIND 4).
		s.lead = ""
		s.write("\n")
	}

	w, p := s.cursor()
	s.write(s.cursorShown(w, p) + "\n")

	if s.cancelled {
		s.cancelled = false
		s.write("CTRL/C ignored\n")
	}

	return changeStay
}

// readAhead reads a line after prompt, or takes what DEFK or HELP left of
// a line they read keys from, as the terminal would have kept it typed
// ahead: shown after the prompt, as the driver echoes it (X01's `C*ELP`).
func (s *session) readAhead(prompt string) Input {
	if s.nk.ahead == nil {
		return s.read(prompt)
	}

	text := *s.nk.ahead
	s.nk.ahead = nil

	lead := s.lead
	if lead == "" {
		lead = leadCR
	}

	s.lead = ""
	s.term.Write(lead + prompt + text + "\n")
	s.noteRead(text)

	if s.term.Interactive() {
		s.lead = leadCR
	}

	return Input{Kind: InputLine, Text: text}
}

// exVerb is EX: back to line mode, where the cursor's line is the current
// line, nothing shown (E01).
func exVerb(s *session, _ *nkCommand) *nkError {
	s.nk.leave = changeToLine

	return errStop
}

// quitVerb is the nokeypad QUIT: EDT ends at once, the rest of the line
// ignored, no file written (X02's QUIT/SAVE). At a VT100 it writes the
// keypad's numeric mode (`<ESC>>`, no CR before it) and a CR; at a
// hardcopy terminal, the CR (E03's LA36). VMS's DCL wrote its NUL and
// `$ ` after that CR; whether the CR is EDT's or DCL's isn't seen, and
// govax's DCL writes none at a line's start. The journal is deleted, as
// line mode's QUIT deletes it, /SAVE or not (testdata/edt168's runs left
// none).
func quitVerb(s *session, _ *nkCommand) *nkError {
	if s.term.Interactive() && !s.onScreen() {
		s.lead = ""

		if s.startKind != hardcopyKind {
			s.term.Write("\x1b>")
		}

		s.term.Write("\r")
	}

	s.nk.leave = changeEnded
	s.dropJournal = true

	return errStop
}

// extVerb is EXT: the rest of the line run as line mode's commands, the
// caret of an error counting the `EXT ` before them (M03's SHOW ENTITY);
// then an empty line before the cursor's line. A message line mode says
// with the current line comes after a BEL here (S01's EXT TYPE SELECT,
// unconfirmed for the others). EXIT or QUIT there ends the session.
func extVerb(s *session, c *nkCommand) *nkError {
	ended := false

	s.nk.extRan, s.nk.inEXT = true, true
	s.fromLineMode(func() { ended = s.commandLineAt(s.nk.text, c.at) })
	s.nk.inEXT = false

	if ended {
		s.nk.leave = changeEnded

		return errStop
	}

	return nil
}

// bellVerb is BELL: a BEL on a line of its own before the cursor's line
// (X01); on the screen, the bell alone (M01).
func bellVerb(s *session, _ *nkCommand) *nkError {
	if s.onScreen() {
		s.scr.pending.WriteString("\a")

		return nil
	}

	s.write("\a\n")

	return nil
}

// REF, TOP, SHL, and SHR only change a screen: at a hardcopy terminal the
// line is shown again (X01).

// refVerb is REF: the screen cleared and drawn again (screen.go).
func refVerb(s *session, _ *nkCommand) *nkError {
	if s.onScreen() {
		s.scr.forget()
	}

	return nil
}

// topVerb is TOP: the cursor's line at the window's top (screen.go's
// topLine).
func topVerb(s *session, _ *nkCommand) *nkError {
	if s.onScreen() {
		s.scr.topLine()
	}

	return nil
}

// shiftVerb is SHL (way 1) and SHR (-1): the view shifted eight columns
// a count (L01).
func shiftVerb(way int) nkVerb {
	return func(s *session, c *nkCommand) *nkError {
		if s.onScreen() {
			s.scr.shiftBy(way * tabStop * max(c.count, 1))
		}

		return nil
	}
}

// xlateVerb is XLATE, which passes its text to a calling program: EDT
// run from DCL has none, and it is "Invalid subcommand" with or without
// text (X01, Y06; Decision 13).
func xlateVerb(*session, *nkCommand) *nkError { return &nkError{nkErrSubcommand} }

// readKey reads one key for DEFK and HELP in hardcopy change mode (on
// the screen they are defk.go's and keypadhelp.go's): at a terminal that reads
// keys (KeyReader), the key; otherwise a line is read and its characters
// are the keys, Return the line's end, as VMS takes keys typed ahead
// (X01: DEFK took HELP's H, and ELP ran as commands), what follows the
// key left typed ahead (readAhead). ok is false if the read gave no key.
func (s *session) readKey(prompt string) (key string, ok bool) {
	if s.replay != nil {
		if in, more := s.replayKey(); more {
			return in.Text, true
		}
	}

	if kr, isKR := s.term.(KeyReader); isKR && kr.KeyReads() && s.nk.ahead == nil {
		s.term.Write(prompt)

		in := kr.ReadKey()
		s.journalKey(in)

		if in.Kind == InputCancelled {
			s.lead = leadCancelled
			s.cancelled = true
		}

		return in.Text, in.Kind == InputLine
	}

	var text string

	if s.nk.ahead != nil {
		text, s.nk.ahead = *s.nk.ahead, nil
	} else {
		in := s.read(prompt)
		if in.Kind != InputLine {
			return "", false
		}

		text = in.Text
	}

	if text == "" {
		return "\r", true
	}

	rest := text[1:]
	if rest != "" {
		s.nk.ahead = &rest
	}

	return text[:1], true
}

// defkVerb is DEFK: "Press the key you wish to define", then a key read.
// On the screen it is Ctrl/K's dialogue (defk.go). In hardcopy change
// mode every key a line read gives is "That key is not definable" (X01's
// H; unconfirmed for Return and the control keys).
func defkVerb(s *session, _ *nkCommand) *nkError {
	if s.onScreen() {
		return s.defkScreen()
	}

	s.write(msgPressKey + "\n")

	if _, ok := s.readKey(""); !ok {
		return nil
	}

	s.write("\n")

	return &nkError{errNotDefinable}
}

// helpVerb is HELP: the keypad's help, read key by key until the space
// bar (Decision 12; edt168c's Y06): Return shows the keypad's diagram, any
// other key its page. On the screen it is the diagram and its pages
// (keypadhelp.go); in hardcopy change mode, until Phase 171 gives it
// EDT's help library, each is line mode HELP's message.
func helpVerb(s *session, _ *nkCommand) *nkError {
	if s.onScreen() {
		s.keypadHelp()

		return nil
	}

	for {
		s.write("\n")
		s.helpMessage()

		key, ok := s.readKey("")
		if !ok || key == " " {
			return nil
		}
	}
}
