package edt

import (
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/edt/buffer"
)

// This file is SET and SHOW (the phase doc's Decision 5, from
// testdata/edt167b's G01, G02, and Z02): every setting EDT keeps, in one
// Settings value, and the table of the words SET and SHOW take.

// Settings is everything SET sets and SHOW shows. Each is kept as VMS
// shows it, whether or not line mode uses it, for the screen modes
// (Phases 168 to 170) and the startup files (Phase 171) to read.
type Settings struct {
	AutoRepeat bool
	Case       caseFlag
	Command    string // SET COMMAND's file

	// CursorTop and CursorBottom are SET CURSOR's lines, from 0.
	CursorTop, CursorBottom int

	// Entities are SET ENTITY's strings: WORD, SENTENCE, PARAGRAPH, PAGE.
	Entities [4]string

	FNF    bool
	Help   string // SET HELP's library, as SHOW HELP names it
	Keypad bool

	// Lines is SET LINES: how many lines the screen modes use.
	Lines int

	Mode    string // "Line" or "Change": SET MODE's
	Numbers bool

	// WPS is SET PARAGRAPH WPS.
	WPS bool

	// Prompts are SET PROMPT's strings, by the prompt's name.
	Prompts map[string]string

	Quiet  bool
	Repeat bool

	// Screen is SET SCREEN's width, the terminal's at first.
	Screen int

	Search  searchSettings
	Summary bool

	// Tab is SET TAB's size, 0 for NOTAB (fill.go's TAB ADJUST).
	Tab int

	// TabLevel is the tab level change mode's TAB indents to, in Tab's
	// steps: TC, TD, and TI set it, and SHOW TAB shows it. It starts at
	// 1 (edt168b's T01: TAB at a line's start under SET TAB 4 before any
	// TC put in four blanks).
	TabLevel int

	Terminal terminalSettings

	// TextEnd and TextPage are SET TEXT's: what shows the buffer's end,
	// and a page break in the screen modes.
	TextEnd, TextPage string

	Truncate bool
	Verify   bool

	// Delimiter is SET WORD DELIMITER (NODELIMITER, false).
	Delimiter bool

	// Wrap is SET WRAP's width, noWrap for NOWRAP (fill.go).
	Wrap int
}

// caseFlag is SET CASE's: which letters TYPE marks with a quote.
type caseFlag int

const (
	caseNone caseFlag = iota
	caseUpper
	caseLower
)

// terminalSettings is SET TERMINAL's: the kind ("VT100", "VT52", or
// "Hardcopy") and its three flags.
type terminalSettings struct {
	Kind                   string
	Scroll, EightBit, Edit bool
}

// The entities, in Settings.Entities' order.
var entityNames = []string{"WORD", "SENTENCE", "PARAGRAPH", "PAGE"}

// The prompts SET PROMPT and SHOW PROMPT name, each a whole word: the
// manual says they cannot be abbreviated.
var promptNames = []string{"LINE", "INSERT", "INSERTN", "QUERY", "KEYPAD", "NOKEYPAD", "HCCHANGE"}

// defaultHelp is EDT's own help library, named so when the file can't be
// found (a FileSystem with no HelpLocator, or a system without it); a
// HelpReader may then open a copy of its own.
const defaultHelp = "SYS$HELP:EDTHELP.HLB"

// defaultSettings is the settings at a session's start, at a terminal of
// width columns and height lines (G01's SHOW at 80 by 24).
func defaultSettings(width, height int) Settings {
	lines := max(1, height-2)

	return Settings{
		AutoRepeat:   true,
		CursorTop:    lines / 3,
		CursorBottom: 2 * lines / 3,
		Entities:     [4]string{" \t\n\v\f\r", ".!?", "\r\r", "\f"},
		FNF:          true,
		Help:         defaultHelp,
		Keypad:       true,
		Lines:        lines,
		Mode:         "Line",
		Numbers:      true,
		Prompts: map[string]string{
			"LINE":     "\r\n*",
			"INSERT":   "\r\n" + strings.Repeat(" ", buffer.NumberColumns),
			"INSERTN":  "\r\n",
			"QUERY":    "\r\n?",
			"KEYPAD":   "",
			"NOKEYPAD": "",
			"HCCHANGE": "\r\nC*",
		},
		Repeat:    true,
		Screen:    width,
		Summary:   true,
		TabLevel:  1,
		Terminal:  terminalSettings{Kind: "VT100", Scroll: true},
		TextEnd:   "[EOB]",
		TextPage:  "\f",
		Truncate:  true,
		Delimiter: true,
		Wrap:      noWrap,
	}
}

// The messages of SET's values.
const (
	errIllegal     = "Numeric value illegal"
	errColon       = "':' required"
	errEntity      = "Entity must be WORD, SENTENCE, PARAGRAPH or PAGE"
	msgHelpMissing = "Help file could not be opened"
)

// The bounds of SET's numbers (G02): SCREEN and WRAP to 255, as TAB
// (unconfirmed for TAB).
const maxWidth = 255

// setWord is a word SET or SHOW takes: its name, the fewest letters that
// name it (Z02), and what SET and SHOW do with it; nil for the command
// that doesn't take it. set reads the rest of the command and changes the
// settings; show reads the rest and returns the text to show, as it is
// shown (a string setting's control characters as symbols), a line break
// after it.
type setWord struct {
	name  string
	least int
	set   func(s *session, sc *scanner) *cmdError
	show  func(s *session, sc *scanner) (string, *cmdError)
}

// flagWords are the settings that are on or off, with SHOW's two texts.
var flagWords = []struct {
	name    string
	least   int
	noLeast int
	flag    func(*Settings) *bool
	on, off string
}{
	{"AUTOREPEAT", 2, 3, func(t *Settings) *bool { return &t.AutoRepeat }, "autorepeat", "noautorepeat"},
	{"FNF", 3, 3, func(t *Settings) *bool { return &t.FNF }, "fnf", "nofnf"},
	{"KEYPAD", 4, 3, func(t *Settings) *bool { return &t.Keypad }, "keypad", "nokeypad"},
	{"NUMBERS", 2, 3, func(t *Settings) *bool { return &t.Numbers }, "numbers", "nonumbers"},
	{"QUIET", 1, 3, func(t *Settings) *bool { return &t.Quiet }, "quiet", "noquiet"},
	{"REPEAT", 2, 3, func(t *Settings) *bool { return &t.Repeat }, "repeat", "norepeat"},
	{"SUMMARY", 2, 3, func(t *Settings) *bool { return &t.Summary }, "summary", "nosummary"},
	{"TRUNCATE", 2, 4, func(t *Settings) *bool { return &t.Truncate }, "truncate", "notruncate"},
	{"VERIFY", 1, 3, func(t *Settings) *bool { return &t.Verify }, "verify", "noverify"},
}

// setWords is the table of SET's and SHOW's words, built once from the
// words below and flagWords. The order matters only where one word's
// shortest form is another's start: VERSION (VE) comes before VERIFY (V),
// whose flag word is added after it.
var setWords = func() []setWord {
	words := []setWord{
		{"BUFFER", 2, nil, func(s *session, _ *scanner) (string, *cmdError) {
			return strings.TrimSuffix(s.buffersShown(), "\n"), nil
		}},
		{"CASE", 2, (*session).setCase, func(s *session, _ *scanner) (string, *cmdError) {
			return [...]string{"None", "Upper", "Lower"}[s.set.Case], nil
		}},
		{"COMMAND", 3, (*session).setCommandFile, func(s *session, _ *scanner) (string, *cmdError) {
			return s.commandShown(), nil
		}},
		{"CURSOR", 1, (*session).setCursor, func(s *session, _ *scanner) (string, *cmdError) {
			return strconv.Itoa(s.set.CursorTop) + ":" + strconv.Itoa(s.set.CursorBottom), nil
		}},
		{"ENTITY", 2, (*session).setEntity, (*session).showEntity},
		{"FILES", 2, nil, (*session).showFiles},
		{"HELP", 1, (*session).setHelp, func(s *session, _ *scanner) (string, *cmdError) {
			return "Help file name: " + s.set.Help, nil
		}},
		{"KEY", 1, nil, (*session).showKey},
		{"LINES", 1, (*session).setLines, func(s *session, _ *scanner) (string, *cmdError) {
			return strconv.Itoa(s.set.Lines), nil
		}},
		{"MODE", 1, (*session).setMode, func(s *session, _ *scanner) (string, *cmdError) {
			return s.set.Mode, nil
		}},
		{"PARAGRAPH", 2, (*session).setParagraph, func(s *session, _ *scanner) (string, *cmdError) {
			if s.set.WPS {
				return "wps ", nil
			}

			return "nowps ", nil
		}},
		{"PROMPT", 1, (*session).setPrompt, (*session).showPrompt},
		{"SCREEN", 2, (*session).setScreen, func(s *session, _ *scanner) (string, *cmdError) {
			return strconv.Itoa(s.set.Screen), nil
		}},
		{"SEARCH", 2, (*session).setSearch, func(s *session, _ *scanner) (string, *cmdError) {
			return s.set.Search.shown(), nil
		}},
		{"TAB", 2, func(s *session, sc *scanner) *cmdError {
			return s.setNumber(sc, &s.set.Tab, 0, maxWidth)
		}, func(s *session, _ *scanner) (string, *cmdError) {
			return s.tabShown(), nil
		}},
		{"NOTAB", 4, func(s *session, sc *scanner) *cmdError {
			s.set.Tab = 0

			return sc.expectEnd()
		}, nil},
		{"TERMINAL", 2, (*session).setTerminal, func(s *session, _ *scanner) (string, *cmdError) {
			return s.set.Terminal.shown(), nil
		}},
		{"TEXT", 3, (*session).setText, (*session).showText},
		{"VERSION", 2, nil, func(s *session, _ *scanner) (string, *cmdError) {
			return s.versionShown(), nil
		}},
		{"WORD", 2, (*session).setWordDelimiter, func(s *session, _ *scanner) (string, *cmdError) {
			if s.set.Delimiter {
				return "delimiter ", nil
			}

			return "nodelimiter ", nil
		}},
		{"WRAP", 1, func(s *session, sc *scanner) *cmdError {
			return s.setNumber(sc, &s.set.Wrap, 0, maxWidth)
		}, func(s *session, _ *scanner) (string, *cmdError) {
			return s.wrapShown(), nil
		}},
		{"NOWRAP", 3, func(s *session, sc *scanner) *cmdError {
			s.set.Wrap = noWrap

			return sc.expectEnd()
		}, nil},
	}

	for _, f := range flagWords {
		words = append(words,
			setWord{f.name, f.least, func(s *session, sc *scanner) *cmdError {
				*f.flag(&s.set) = true

				return sc.expectEnd()
			}, func(s *session, _ *scanner) (string, *cmdError) {
				if *f.flag(&s.set) {
					return f.on, nil
				}

				return f.off, nil
			}},
			setWord{"NO" + f.name, f.noLeast, func(s *session, sc *scanner) *cmdError {
				*f.flag(&s.set) = false

				return sc.expectEnd()
			}, nil})
	}

	return words
}()

// lookupSetWord reads SET's or SHOW's word: the first in the table it
// names that the command takes. Any other, or none, is "Invalid parameter
// for SET or SHOW" at the word.
func lookupSetWord(sc *scanner, show bool) (setWord, *cmdError) {
	sc.blanks()
	at := sc.pos
	word := sc.word()

	for _, w := range setWords {
		if (show && w.show == nil) || (!show && w.set == nil) {
			continue
		}

		if word != "" && abbreviates(word, w.name, w.least) {
			return w, nil
		}
	}

	return setWord{}, &cmdError{msg: errParameter, pos: at}
}

// setCommand is SET: a word and its value; each says nothing when taken.
func (s *session) setCommand(sc *scanner) (bool, *cmdError) {
	w, err := lookupSetWord(sc, false)
	if err != nil {
		return false, err
	}

	return false, w.set(s, sc)
}

// showCommand is SHOW: a word, and its text shown.
func (s *session) showCommand(sc *scanner) (bool, *cmdError) {
	w, err := lookupSetWord(sc, true)
	if err != nil {
		return false, err
	}

	text, err := w.show(s, sc)
	if err != nil {
		return false, err
	}

	if err := sc.expectEnd(); err != nil {
		return false, err
	}

	s.write(text + "\n")

	return false, nil
}

// setNumber reads a number from least to most into *into, "Numeric value
// required" without one and "Numeric value illegal", said alone, out of
// bounds (G02's SET SCREEN 0, SET WRAP 256).
func (s *session) setNumber(sc *scanner, into *int, least, most int) *cmdError {
	n, err := count(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	if n < least || n > most {
		return &cmdError{msg: errIllegal, bare: true}
	}

	*into = n

	return nil
}

// choice reads one of words (each named by its fewest letters, least) and
// reports its index; any other is "Invalid value in SET command" at it.
// A word may have digits after its letters (SET TERMINAL VT100).
func choice(sc *scanner, words []string, least []int) (int, *cmdError) {
	sc.blanks()
	at := sc.pos
	word := sc.word()

	for sc.pos < len(sc.text) && isDigit(sc.text[sc.pos]) {
		word += sc.text[sc.pos : sc.pos+1]
		sc.pos++
	}

	for i, w := range words {
		if word != "" && abbreviates(word, w, least[i]) {
			return i, nil
		}
	}

	return 0, &cmdError{msg: errSetValue, pos: at}
}

// setCase is SET CASE UPPER, LOWER, or NONE.
func (s *session) setCase(sc *scanner) *cmdError {
	i, err := choice(sc, []string{"NONE", "UPPER", "LOWER"}, []int{1, 1, 1})
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.set.Case = caseFlag(i)

	return nil
}

// setCommandFile is SET COMMAND file. In a startup file it is a transfer
// to that file (startup.go's commandTransfer; testdata/edt171's C08); at
// the prompt it keeps the name for SHOW COMMAND and reads nothing (G02,
// C08). With no file it is "Invalid string", said alone (C09).
func (s *session) setCommandFile(sc *scanner) *cmdError {
	spec := fileSpec(sc)
	if spec == "" {
		return &cmdError{msg: errBadString, bare: true}
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	if s.inStartup() {
		s.commandTransfer(spec)

		return nil
	}

	s.set.Command = spec

	return nil
}

// setCursor is SET CURSOR top:bottom: lines from 0 to SET LINES less one,
// the top above the bottom; out of bounds "Numeric value illegal", said
// alone; no colon "':' required" (G02).
func (s *session) setCursor(sc *scanner) *cmdError {
	top, err := count(sc)
	if err != nil {
		return err
	}

	sc.blanks()

	if sc.peek() != ':' {
		return &cmdError{msg: errColon, pos: sc.pos}
	}

	sc.pos++

	bottom, err := count(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	if top >= bottom || bottom > s.set.Lines-1 {
		return &cmdError{msg: errIllegal, bare: true}
	}

	s.set.CursorTop, s.set.CursorBottom = top, bottom

	return nil
}

// maxLines is the most SET LINES takes: the terminal's page less two (22
// at 24 lines, G02).
func (s *session) maxLines() int {
	_, height := s.term.Size()
	if height <= 2 {
		return 22
	}

	return height - 2
}

// setLines is SET LINES n, 1 to maxLines; it pulls SET CURSOR's lines in
// to fit (G02: 0:21 became 0:9 at 10 lines, and stayed at 22).
func (s *session) setLines(sc *scanner) *cmdError {
	if err := s.setNumber(sc, &s.set.Lines, 1, s.maxLines()); err != nil {
		return err
	}

	// SET CURSOR is pulled in, never pushed out (testdata/edt169's W06):
	// its bottom to the window's last line, its top to the bottom, so
	// 7:14 is 7:9 at 10 lines and 7:7 at 8, and stays 7:7 at 22. The top
	// equal to the bottom holds the cursor on that row.
	s.set.CursorBottom = min(s.set.CursorBottom, s.set.Lines-1)
	s.set.CursorTop = min(s.set.CursorTop, s.set.CursorBottom)

	return nil
}

// setEntity is SET ENTITY name "string".
func (s *session) setEntity(sc *scanner) *cmdError {
	i, err := entity(sc)
	if err != nil {
		return err
	}

	text, err := settingString(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.set.Entities[i] = text

	return nil
}

// showEntity is SHOW ENTITY name.
func (s *session) showEntity(sc *scanner) (string, *cmdError) {
	i, err := entity(sc)
	if err != nil {
		return "", err
	}

	return s.symbols(s.set.Entities[i], 0), nil
}

// entity reads an entity's name: WORD, SENTENCE, PARAGRAPH, or PAGE
// (unconfirmed: how far each may be shortened). Any other, or none, is
// "Entity must be WORD, SENTENCE, PARAGRAPH or PAGE" (G01).
func entity(sc *scanner) (int, *cmdError) {
	sc.blanks()
	at := sc.pos
	word := sc.word()

	for i, least := range []int{1, 1, 3, 3} {
		if word != "" && abbreviates(word, entityNames[i], least) {
			return i, nil
		}
	}

	return 0, &cmdError{msg: errEntity, pos: at}
}

// settingString reads a quoted string, either quote, the quote doubled
// standing for itself (G02's ".!?""'" is .!?"'); without one "Quoted
// string required".
func settingString(sc *scanner) (string, *cmdError) {
	sc.blanks()

	if q := sc.peek(); q != '"' && q != '\'' {
		return "", &cmdError{msg: errQuoted, pos: sc.pos}
	}

	quote := sc.text[sc.pos]
	sc.pos++

	var out strings.Builder

	for sc.pos < len(sc.text) {
		c := sc.text[sc.pos]
		sc.pos++

		if c != quote {
			out.WriteByte(c)

			continue
		}

		if sc.peek() != quote {
			break
		}

		out.WriteByte(quote)
		sc.pos++
	}

	return out.String(), nil
}

// showFiles is SHOW FILES: the input file and the output file, as the
// command named them (G01).
func (s *session) showFiles(*scanner) (string, *cmdError) {
	out := s.opts.Input

	switch {
	case s.opts.ReadOnly || s.opts.Output.Negated:
		// /NOOUTPUT or /READ_ONLY: EXIT writes no file unless it names
		// one (testdata/edt166b's B03).
		out = "**Readonly**"
	case s.opts.Output.Given && s.opts.Output.Spec != "":
		out = s.opts.Output.Spec
	}

	return "Input  File: " + s.opts.Input + "\nOutput File: " + out, nil
}

// HelpLocator is a FileSystem that can find a help library: SET HELP's,
// which HELP and the keypad's HELP read (help.go). Locate gives the library's full name, or
// an IncludeError whose Name is the name it looked for.
type HelpLocator interface {
	Locate(spec, def string) (string, error)
}

// helpDefault is SET HELP's default file name.
const helpDefault = "SYS$HELP:.HLB"

// setHelp is SET HELP file: the library must exist; if it doesn't, "Help
// file could not be opened" and its name, the library kept (G02). SET
// HELP with no file goes back to EDT's own library (testdata/edt171c's
// H05: SET HELP after SET HELP SYS$HELP:HELPLIB, and SHOW HELP showed
// EDTHELP.HLB again).
func (s *session) setHelp(sc *scanner) *cmdError {
	spec := fileSpec(sc)

	if err := sc.expectEnd(); err != nil {
		return err
	}

	if spec == "" {
		s.findHelp()

		return nil
	}

	name, err := s.locateHelp(spec)
	if err != nil {
		s.write(msgHelpMissing + "\n" + msgFileName + name + "\n")

		return nil
	}

	s.set.Help = name
	s.helpStandard = s.isDefaultHelp(name)

	return nil
}

// isDefaultHelp reports whether name, a library SET HELP found, is EDT's
// own library: SYS$HELP:EDTHELP.HLB's full name.
func (s *session) isDefaultHelp(name string) bool {
	def, err := s.locateHelp(defaultHelp)

	return err == nil && strings.EqualFold(def, name)
}

// locateHelp finds a help library, giving its full name; when it can't,
// the name it looked for and an error.
func (s *session) locateHelp(spec string) (string, error) {
	loc, ok := s.files.(HelpLocator)
	if !ok {
		return spec, &IncludeError{Missing: true, Name: spec}
	}

	name, err := loc.Locate(spec, helpDefault)
	if err != nil {
		if e, ok := err.(*IncludeError); ok {
			return e.Name, err
		}

		return spec, err
	}

	return name, nil
}

// setMode is SET MODE CHANGE or LINE, kept for SHOW (line mode stays in
// line mode: G02; the screen modes are Phases 168 and 169).
func (s *session) setMode(sc *scanner) *cmdError {
	i, err := choice(sc, []string{"CHANGE", "LINE"}, []int{1, 1})
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.set.Mode = [...]string{"Change", "Line"}[i]

	return nil
}

// setParagraph is SET PARAGRAPH WPS or NOWPS.
func (s *session) setParagraph(sc *scanner) *cmdError {
	i, err := choice(sc, []string{"WPS", "NOWPS"}, []int{1, 3})
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.set.WPS = i == 0

	return nil
}

// setWordDelimiter is SET WORD DELIMITER or NODELIMITER.
func (s *session) setWordDelimiter(sc *scanner) *cmdError {
	i, err := choice(sc, []string{"DELIMITER", "NODELIMITER"}, []int{1, 3})
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.set.Delimiter = i == 0

	return nil
}

// promptName reads a prompt's name; none, or another word, is msg:
// "Invalid parameter for SET or SHOW" for SHOW (G01's SHOW PROMPT),
// "Invalid value in SET command" for SET (testdata/edt172's P01).
func promptName(sc *scanner, msg string) (string, *cmdError) {
	sc.blanks()
	at := sc.pos
	word := sc.word()

	for _, p := range promptNames {
		if word == p {
			return p, nil
		}
	}

	return "", &cmdError{msg: msg, pos: at}
}

// setPrompt is SET PROMPT name "string", which the manual (EDT-197) gives
// for EDT's testing: the prompt read with in line mode (LINE), the insert
// state (INSERT, or INSERTN under SET NONUMBERS), /QUERY (QUERY), and
// hardcopy change mode (HCCHANGE), each written by prompt. KEYPAD's and
// NOKEYPAD's are kept and shown, not used: the manual warns that a prompt
// moving the cursor confuses the screen, and their defaults are empty
// (govax's choice, DEVIATIONS.md).
func (s *session) setPrompt(sc *scanner) *cmdError {
	name, err := promptName(sc, errSetValue)
	if err != nil {
		return err
	}

	text, err := settingString(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	// The manual: a string without CR LF at its start gets the pair
	// there, as SHOW PROMPT then shows (P01: "<CR><LF>" before the
	// string).
	if !strings.HasPrefix(text, "\r\n") {
		text = "\r\n" + text
	}

	s.set.Prompts[name] = text

	return nil
}

// prompt is the prompt named name as a read writes it, after the read's
// lead. Each default begins with CR LF (G01's SHOW PROMPT), and the
// manual says a string given without the pair gets it at its beginning:
// line mode's lead (output.go), a CR, stands for the pair, so the prompt
// is the string after it (P01's prompts, and SHOW PROMPT's "<CR><LF>"
// before a string SET PROMPT gave).
func (s *session) prompt(name string) string {
	return strings.TrimPrefix(s.set.Prompts[name], "\r\n")
}

// showPrompt is SHOW PROMPT name.
func (s *session) showPrompt(sc *scanner) (string, *cmdError) {
	name, err := promptName(sc, errParameter)
	if err != nil {
		return "", err
	}

	return s.symbols(s.set.Prompts[name], 0), nil
}

// setScreen is SET SCREEN n, 1 to 255 (G02). At a terminal it sets the
// VT100's width, 80 columns up to 80 and 132 above, the cursor at the
// top: ESC [H and ESC [?3l or ESC [?3h, then a line's end. Under SET
// TERMINAL HCPY it writes nothing (testdata/edt168c's Y07, from change
// mode's EXT; unconfirmed in line mode).
func (s *session) setScreen(sc *scanner) *cmdError {
	if err := s.setNumber(sc, &s.set.Screen, 1, maxWidth); err != nil {
		return err
	}

	// On the screen, the screen sets the width as it draws (resize).
	if s.term.Interactive() && !s.hardcopy() && !s.onScreen() {
		s.write(screenWidthSequence(s.set.Screen) + "\n")
	}

	return nil
}

// screenWidthSequence is what sets a VT100's columns for a screen of
// width columns: 80 up to 80, else 132.
func screenWidthSequence(width int) string {
	if width > 80 {
		return "\x1b[H\x1b[?3h"
	}

	return "\x1b[H\x1b[?3l"
}

// The words of SET TERMINAL.
var terminalWords = []string{"VT100", "VT52", "HCPY", "SCROLL", "NOSCROLL", "EIGHTBIT", "NOEIGHTBIT", "EDIT", "NOEDIT"}

// setTerminal is SET TERMINAL and one of its words: the kind, or a flag
// on or off (G02). Each word is taken whole: VMS refused every
// shortening testdata/edt172's P04 tried (V, VT1, VT5, H, SC, NOS, EI,
// NOEI, ED, NOED), so how short any may be is unknown.
func (s *session) setTerminal(sc *scanner) *cmdError {
	i, err := choice(sc, terminalWords, []int{5, 4, 4, 6, 8, 8, 10, 4, 6})
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	t := &s.set.Terminal

	switch terminalWords[i] {
	case "VT100":
		t.Kind = "VT100"
	case "VT52":
		t.Kind = "VT52"
	case "HCPY":
		t.Kind = "Hardcopy"
	case "SCROLL", "NOSCROLL":
		t.Scroll = !strings.HasPrefix(terminalWords[i], "NO")
	case "EIGHTBIT", "NOEIGHTBIT":
		t.EightBit = !strings.HasPrefix(terminalWords[i], "NO")
	default:
		t.Edit = !strings.HasPrefix(terminalWords[i], "NO")
	}

	return nil
}

// shown is SHOW TERMINAL's text: "VT100, scroll, noeightbit, noedit".
func (t terminalSettings) shown() string {
	flag := func(on bool, name string) string {
		if on {
			return name
		}

		return "no" + name
	}

	return t.Kind + ", " + flag(t.Scroll, "scroll") + ", " + flag(t.EightBit, "eightbit") + ", " + flag(t.Edit, "edit")
}

// textName reads SET TEXT's or SHOW TEXT's END or PAGE (unconfirmed: how
// far each may be shortened), reporting whether it is END.
func textName(sc *scanner) (bool, *cmdError) {
	i, err := choice(sc, []string{"END", "PAGE"}, []int{1, 1})
	if err != nil {
		return false, &cmdError{msg: errParameter, pos: err.pos}
	}

	return i == 0, nil
}

// setText is SET TEXT END or PAGE "string" (G02: TYPE END shows the new
// end; no string "Quoted string required").
func (s *session) setText(sc *scanner) *cmdError {
	end, err := textName(sc)
	if err != nil {
		return err
	}

	text, err := settingString(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	if end {
		s.set.TextEnd = text
	} else {
		s.set.TextPage = text
	}

	return nil
}

// showText is SHOW TEXT END or PAGE.
func (s *session) showText(sc *scanner) (string, *cmdError) {
	end, err := textName(sc)
	if err != nil {
		return "", err
	}

	if end {
		return s.symbols(s.set.TextEnd, 0), nil
	}

	return s.symbols(s.set.TextPage, 0), nil
}

// versionShown is SHOW VERSION's text: govax's own (Phase 166's
// Decision 13).
func (s *session) versionShown() string {
	v := s.opts.Version
	if v == "" {
		v = "1"
	}

	return "V" + v + " EDIT/EDT, EMULATED BY GOVAX"
}

// wrapShown is SHOW WRAP's text: the width, or "nowrap" (L01).
func (s *session) wrapShown() string {
	if s.set.Wrap == noWrap {
		return "nowrap"
	}

	return strconv.Itoa(s.set.Wrap)
}

// tabShown is SHOW TAB's text (A01): "notab", or the size and the tab
// level, which only the screen modes' keys change.
func (s *session) tabShown() string {
	if s.set.Tab == 0 {
		return "notab"
	}

	return "tab size " + strconv.Itoa(s.set.Tab) + "; tab level " + strconv.Itoa(s.set.TabLevel)
}

// findHelp makes SET HELP's library EDT's own, SYS$HELP:EDTHELP.HLB, by
// its full name if it is there: at a session's start, and for SET HELP
// with no file.
func (s *session) findHelp() {
	s.set.Help, s.helpStandard = defaultHelp, true

	if name, err := s.locateHelp(defaultHelp); err == nil {
		s.set.Help = name
	}
}
