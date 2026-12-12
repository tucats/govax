package edt

import (
	"strings"
	"unicode/utf8"

	"github.com/tucats/govax/internal/help"
)

// This file is the keypad's HELP: the HELP key (PF2) and nokeypad HELP
// on the screen (docs/planning/PHASE-170 - EDT keypad mode.md, Decision
// 9; testdata/edt170d's H01), and nokeypad HELP in hardcopy change mode
// (testdata/edt168c's Y06, edt168d's Z06). The diagram and the keys'
// pages come from the help library that SET HELP names
// (docs/planning/PHASE-171 - EDT startup macros journal help.md,
// Decision 10): its topic KEYPAD VT100 holds the VT100 diagram, drawn
// with +, -, and |, and a subtopic for each key; KEYPAD VT52 holds the
// diagram hardcopy change mode shows. The names of the keys' subtopics
// (PF1, KP7, MINUS, CTRL-A, ...) are govax's own.
//
//   - HELP clears the screen, makes the scrolling region the whole page,
//     and draws the diagram: the arrows' boxes at the top left, the
//     keypad's at the right, each box with its key's function and, in
//     reverse video, its GOLD function, drawn in the VT100's line
//     drawing set; the control keys listed down the left; and two lines
//     in bold saying what to do. The cursor waits at the foot.
//   - A key then shows its page: each part's title on its row in reverse
//     video, the first on row 2, then its text; then three lines saying
//     how to go on, the cursor after the last. A character shows its GOLD
//     form's page (GOLD A's for A, which the page for CTRL/A describes).
//     A digit or a minus sign is "That key is not definable", and a key
//     with no page "No help available for that key", each on row 1 with
//     the three lines after it (testdata/edt171c's H07).
//   - RETURN draws the diagram again, the space bar leaves HELP, the
//     screen drawn again as it was.
//   - With a library that has no diagram (SET HELP SYS$HELP:HELPLIB,
//     H07), HELP writes "No help available for that key" on row 1 over
//     the text, and every key's page is that message.
//
// The diagram's layout and the pages' titles and layout are VMS's (H01).
// The control keys' list and the pages' text are govax's own words, in
// the library's sources (internal/bootdata/files/edthelp/keypad.hlp).
//
// In hardcopy change mode HELP writes the VT52 diagram as it is, and each
// page as VMS's hardcopy pages are laid out: the title as "FUNCTION
// (KEY)", a row of dashes under the function, the text, and the same
// three lines.

// The keypad HELP's messages (H07, Y06).
const msgNoKeyHelp = "No help available for that key"

// keypadHelpTopic is the library's topic that holds the keypad's help.
const keypadHelpTopic = "KEYPAD"

// helpTopicNames are the keys' subtopics, by EDT's key name.
var helpTopicNames = map[string]string{
	"20": "PF1", "10": "PF2", "11": "PF3", "17": "PF4",
	"7": "KP7", "8": "KP8", "9": "KP9", "18": "MINUS",
	"4": "KP4", "5": "KP5", "6": "KP6", "19": "COMMA",
	"1": "KP1", "2": "KP2", "3": "KP3", "21": "ENTER",
	"0": "KP0", "16": "PERIOD",
	"12": "UP", "13": "DOWN", "14": "RIGHT", "15": "LEFT",
	"DELETE":    "DELETE",
	"CONTROL H": "BACKSPACE", "CONTROL I": "TAB", "CONTROL J": "LINEFEED", "CONTROL M": "RETURN",
}

// goldLetters are the letters whose GOLD form does what the control key
// of the letter does (EDT's preset definitions): their pages are the
// control key's, the title naming GOLD and the letter.
const goldLetters = "ADERTUWZ"

// keyHelp is the keypad's help as a library holds it: the diagram's
// rows (nil if the library has none) and the topic of the keys' pages.
type keyHelp struct {
	diagram []string
	keys    *help.Topic
}

// keypadHelpOf reads the keypad's help from SET HELP's library: the
// diagram from KEYPAD's subtopic diagramKind, the keys' pages from KEYPAD
// VT100's subtopics.
func (s *session) keypadHelpOf(diagramKind string) keyHelp {
	lib, err := s.helpLibrary()
	if err != nil {
		return keyHelp{}
	}

	var top *help.Topic

	for _, name := range lib.Names() {
		if strings.EqualFold(name, keypadHelpTopic) {
			top = lib.Module(name)
		}
	}

	if top == nil {
		return keyHelp{}
	}

	var kh keyHelp

	for _, t := range top.Subtopics {
		if strings.EqualFold(t.Key, diagramKind) {
			kh.diagram = diagramRows(t.Text)
		}

		if strings.EqualFold(t.Key, "VT100") {
			kh.keys = t
		}
	}

	return kh
}

// diagramRows is the diagram in a topic's text: the lines from the first
// one that draws a box's edge ("+-") to the next empty line.
func diagramRows(text []string) []string {
	for i, line := range text {
		if !strings.Contains(line, "+-") {
			continue
		}

		end := i
		for end < len(text) && strings.TrimSpace(text[end]) != "" {
			end++
		}

		return text[i:end]
	}

	return nil
}

// boxRows is the diagram's rows with its +, -, and | drawn as boxes: a
// - or a | is a line, a + the corner or junction its neighbours call for.
func boxRows(rows []string) []string {
	grid := make([][]rune, len(rows))
	for i, r := range rows {
		grid[i] = []rune(r)
	}

	at := func(r, c int) rune {
		if r < 0 || r >= len(grid) || c < 0 || c >= len(grid[r]) {
			return ' '
		}

		return grid[r][c]
	}

	vertical := func(c rune) bool { return c == '|' || c == '+' }
	horizontal := func(c rune) bool { return c == '-' || c == '+' }

	out := make([]string, len(rows))

	for r, row := range grid {
		var b strings.Builder

		for c, ch := range row {
			switch ch {
			case '|':
				ch = '│'
			case '-':
				ch = '─'
			case '+':
				ch = junction(vertical(at(r-1, c)), vertical(at(r+1, c)), horizontal(at(r, c-1)), horizontal(at(r, c+1)))
			}

			b.WriteRune(ch)
		}

		out[r] = b.String()
	}

	return out
}

// junction is the box character that joins lines going up, down, left,
// and right as given.
func junction(up, down, left, right bool) rune {
	switch {
	case up && down && left && right:
		return '┼'
	case down && left && right:
		return '┬'
	case up && left && right:
		return '┴'
	case up && down && right:
		return '├'
	case up && down && left:
		return '┤'
	case down && right:
		return '┌'
	case down && left:
		return '┐'
	case up && right:
		return '└'
	case up && left:
		return '┘'
	}

	return '+'
}

// diagramSpan is a run of a diagram row's columns (from 1) in a
// rendition: reverse video (a GOLD function, and the GOLD key's box) or
// bold (the two lines at the foot).
type diagramSpan struct {
	row, from, to int
	bold          bool
}

// diagramSpans are the diagram's renditions, VMS's (H01).
var diagramSpans = []diagramSpan{
	{2, 45, 52, false}, {3, 45, 52, false}, {4, 45, 52, false},
	{4, 63, 70, false}, {4, 72, 79, false},
	{8, 45, 52, false}, {8, 54, 61, false}, {8, 63, 70, false}, {8, 72, 79, false},
	{12, 45, 52, false}, {12, 54, 61, false}, {12, 63, 70, false}, {12, 72, 79, false},
	{16, 45, 52, false}, {16, 54, 61, false}, {16, 63, 70, false},
	{19, 72, 79, false},
	{20, 1, 33, true}, {20, 45, 61, false}, {20, 63, 70, false},
	{21, 1, 28, true},
}

// lineDrawing is the VT100's special graphics character for each box
// character the diagram uses (the VT100 User Guide's table of the set).
var lineDrawing = map[rune]byte{
	'┌': 'l', '┐': 'k', '└': 'm', '┘': 'j', '─': 'q', '│': 'x',
	'┬': 'w', '┴': 'v', '├': 't', '┤': 'u', '┼': 'n',
}

// The lines at a page's foot (H01).
var helpFooter = []string{
	"To return to the keypad diagram, press the return key",
	"To exit from HELP, press the spacebar",
	"For help on any other keypad key, press the key",
}

// helpPage is a part of a key's page: its title and its text.
type helpPage struct {
	title string
	text  []string
}

// page is the page for the key named name: its parts, and whether the
// library has one. A character's page is its GOLD form's.
func (kh keyHelp) page(name string) ([]helpPage, bool) {
	topic, gold := helpTopicNames[name], ""

	if topic == "" {
		for _, prefix := range []string{"CONTROL ", "GOLD "} {
			letter, ok := strings.CutPrefix(name, prefix)
			if !ok || len(letter) != 1 || letter[0] < 'A' || letter[0] > 'Z' {
				continue
			}

			if prefix == "GOLD " {
				if !strings.Contains(goldLetters, letter) {
					return nil, false
				}

				gold = letter
			}

			topic = "CTRL-" + letter
		}
	}

	if topic == "" || kh.keys == nil {
		return nil, false
	}

	for _, t := range kh.keys.Subtopics {
		if strings.EqualFold(t.Key, topic) {
			pages := pageParts(t.Text)
			if gold != "" {
				for i := range pages {
					pages[i].title = strings.ReplaceAll(pages[i].title, "(CTRL/"+gold+")", "(GOLD "+gold+")")
				}
			}

			return pages, len(pages) > 0
		}
	}

	return nil, false
}

// pageParts splits a key's text into its parts: a title is a line with no
// small letters (FNDNXT - (PF3)), its text the lines after it, less the
// empty lines at either end.
func pageParts(text []string) []helpPage {
	var pages []helpPage

	for _, line := range text {
		if strings.TrimSpace(line) != "" && strings.ToUpper(line) == line {
			pages = append(pages, helpPage{title: strings.TrimSpace(line)})

			continue
		}

		if len(pages) == 0 {
			continue
		}

		p := &pages[len(pages)-1]
		if len(p.text) > 0 || strings.TrimSpace(line) != "" {
			p.text = append(p.text, line)
		}
	}

	for i := range pages {
		t := pages[i].text
		for len(t) > 0 && strings.TrimSpace(t[len(t)-1]) == "" {
			t = t[:len(t)-1]
		}

		pages[i].text = t
	}

	return pages
}

// helpKeyName is the name of the key HELP was given: a character is its
// GOLD form (GOLD A for A).
func helpKeyName(text string) string {
	k := decodeKey(text)
	if k.typed {
		return goldName(k)
	}

	return k.name
}

// notDefinable reports whether a key HELP was given is a GOLD form no key
// definition can have: GOLD and a digit, or a minus sign, which begin a
// count (the manual's DEFINE KEY; Y06's 3).
func notDefinable(name string) bool {
	c, ok := strings.CutPrefix(name, "GOLD ")

	return ok && len(c) == 1 && (isDigit(c[0]) || c[0] == '-')
}

// keypadHelp is HELP on the screen: the diagram, then a key at a time
// until the space bar (the file's comment).
func (s *session) keypadHelp() {
	sc := s.scr
	kh := s.keypadHelpOf("VT100")

	diagram := func() {
		if kh.diagram == nil {
			sc.write(sc.helpNoDiagram())

			return
		}

		sc.write(sc.helpDiagram(boxRows(kh.diagram)))
	}

	diagram()

	for {
		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd, InputCancelled:
			sc.leaveHelp()

			return
		case InputResumed:
			continue
		}

		switch in.Text {
		case " ":
			sc.leaveHelp()

			return
		case keyReturn:
			diagram()

			continue
		}

		name := helpKeyName(in.Text)

		pages, ok := kh.page(name)

		switch {
		case ok:
			sc.write(sc.helpScreen(pages))
		case notDefinable(name):
			sc.write(sc.helpNote(errNotDefinable))
		default:
			sc.write(sc.helpNote(msgNoKeyHelp))
		}
	}
}

// leaveHelp notes that HELP is over: the screen drawn again as it was,
// but its scrolling region left the whole page until a scroll needs the
// window's (H01: VMS's pictures after the space bar have no region;
// unconfirmed when VMS sets it again).
func (sc *screen) leaveHelp() {
	sc.forget()
	sc.region, sc.lazyRegion = 0, true
}

// helpClear is the start of every help screen: the rendition normal, the
// region the whole page, the screen cleared.
func (sc *screen) helpClear() string {
	sc.region = 0

	return csi("m") + sc.regionSequence(0) + csi("H") + csi("J")
}

// helpNoDiagram is HELP's bytes when the library has no diagram: the
// region the whole page, and the message on row 1 over the text, the
// cursor on row 2 (H07).
func (sc *screen) helpNoDiagram() string {
	sc.region = 0

	return sc.regionSequence(0) + at(0, 0) + msgNoKeyHelp + at(1, 0)
}

// helpNote is a page that is a message: the message on row 1, then an
// empty row and the lines at the foot, the cursor after the last (H07).
func (sc *screen) helpNote(msg string) string {
	var out strings.Builder

	out.WriteString(sc.helpClear())
	out.WriteString(at(0, 0) + msg)

	for i, t := range helpFooter {
		out.WriteString(at(2+i, 0) + t)
	}

	out.WriteString(at(1+len(helpFooter), len(helpFooter[len(helpFooter)-1])))

	return out.String()
}

// helpDiagram is the diagram's bytes, rows drawn in box characters, the
// cursor left at the foot.
func (sc *screen) helpDiagram(rows []string) string {
	var out strings.Builder

	out.WriteString(sc.helpClear())

	for i, row := range rows {
		out.WriteString(at(i, 0))

		graphics, rendition := false, ""
		col := 0

		for _, r := range row {
			col++

			want := ""

			for _, sp := range diagramSpans {
				if sp.row == i+1 && col >= sp.from && col <= sp.to {
					want = "7"
					if sp.bold {
						want = "1"
					}
				}
			}

			if want != rendition {
				if want == "" {
					out.WriteString(csi("m"))
				} else {
					out.WriteString(csi(want + "m"))
				}

				rendition = want
			}

			ch, box := lineDrawing[r]
			if box != graphics {
				// SO shifts to G1, which the screen's setup made the line
				// drawing set (ESC ) 0); SI shifts back to ASCII.
				if box {
					out.WriteString("\x0e")
				} else {
					out.WriteString("\x0f")
				}

				graphics = box
			}

			if box {
				out.WriteByte(ch)
			} else {
				out.WriteRune(r)
			}
		}

		if graphics {
			out.WriteString("\x0f")
		}

		if rendition != "" {
			out.WriteString(csi("m"))
		}
	}

	out.WriteString(at(sc.rows-1, 0))

	return out.String()
}

// helpScreen is a page's bytes: each part's title in reverse video on
// its row (the first on row 2), a blank row, its text, two blank rows
// between parts and before the foot's lines, the cursor after the last.
func (sc *screen) helpScreen(pages []helpPage) string {
	var out strings.Builder

	out.WriteString(sc.helpClear())

	row := 1

	line := func(text string) {
		if row < sc.rows {
			if utf8.RuneCountInString(text) > sc.cols {
				text = text[:sc.cols]
			}

			out.WriteString(at(row, 0) + text)
		}

		row++
	}

	for i, p := range pages {
		if i > 0 {
			row += 2
		}

		if row < sc.rows {
			out.WriteString(at(row, 0) + csi("7m") + p.title + csi("m"))
		}

		row += 2

		for _, t := range p.text {
			line(t)
		}
	}

	row += 2

	for _, t := range helpFooter {
		line(t)
	}

	last := min(row-1, sc.rows-1)
	out.WriteString(at(last, len(helpFooter[len(helpFooter)-1])))

	return out.String()
}

// The sequences that start each part of hardcopy HELP (Y06, Z06): the
// VT52's cursor home and erase to the screen's end before the diagram,
// and shift in, the bell, and cursor home before a page. VMS's EDT wrote
// them at any terminal.
const (
	hardcopyClear = "\x1bH\x1bJ"
	hardcopyReset = "\x0f\x1bG\x1bH"
)

// hardcopyHelp is HELP in hardcopy change mode (Y06, Z06): the VT52
// diagram as the library holds it, then a key at a time, each key's page
// laid out as hardcopyPage lays it out, until the space bar. RETURN
// writes the diagram again. With no diagram in the library, the message
// that there is no help stands in its place (unconfirmed: no probe set
// another library in hardcopy change mode).
func (s *session) hardcopyHelp() {
	kh := s.keypadHelpOf("VT52")

	diagram := func() string {
		text := msgNoKeyHelp
		if kh.diagram != nil {
			text = strings.Join(kh.diagram, "\n")
		}

		// The diagram's last line ends with a return and no line feed,
		// which the next part begins with.
		return "\n" + hardcopyClear + text + "\n\r"
	}

	s.write(diagram())

	// open says the last part ended with its bare return.
	open := true

	for {
		key, ok := s.readKey("")
		if !ok {
			return
		}

		lead := ""
		if open {
			lead = "\n"
		}

		switch key {
		case " ":
			s.write(lead + hardcopyReset + "\x0f\x1bG" + "\n")

			return
		case keyReturn:
			s.write(lead + hardcopyReset + diagram())
			open = true

			continue
		}

		name := helpKeyName(key)

		var page string

		if pages, found := kh.page(name); found {
			page = hardcopyPage(pages)
		} else {
			msg := msgNoKeyHelp
			if notDefinable(name) {
				msg = errNotDefinable
			}

			page = msg + "\n\n" + strings.Join(helpFooter, "\n") + "\n"
		}

		s.write(lead + hardcopyReset + page)
		open = false
	}
}

// hardcopyPage is a key's page as hardcopy HELP writes it (Z06): after
// an empty line, each part's title as "FUNCTION  (KEY)", dashes under the
// function, and the text, two empty lines between parts and before the
// lines at the foot.
func hardcopyPage(pages []helpPage) string {
	var out strings.Builder

	out.WriteString("\n")

	for i, p := range pages {
		if i > 0 {
			out.WriteString("\n\n")
		}

		fn, key, found := strings.Cut(p.title, " - (")

		title := fn
		if found {
			title += "  (" + key
		}

		out.WriteString(title + "\n" + strings.Repeat("-", len(fn)) + "\n")

		for _, t := range p.text {
			out.WriteString(t + "\n")
		}
	}

	out.WriteString("\n\n" + strings.Join(helpFooter, "\n") + "\n")

	return out.String()
}
