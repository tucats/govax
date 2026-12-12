package edt

import (
	"strings"
	"unicode/utf8"
)

// This file is HELP on the screen, the keypad's help (docs/planning/
// PHASE-170 - EDT keypad mode.md, Decision 9; testdata/edt170d's H01).
//
//   - HELP clears the screen, makes the scrolling region the whole page,
//     and draws the keypad diagram: the arrows' boxes at the top left,
//     the keypad's at the right, each box with its key's function and,
//     in reverse video, its GOLD function, drawn in the VT100's line
//     drawing set; the control keys listed down the left; and two lines
//     in bold saying what to do. The cursor waits at the foot.
//   - A key then shows its page: its function and the key in parentheses
//     on row 2 in reverse video, then what it does; for a keypad key,
//     its GOLD function's title and text after it; then three lines
//     saying how to go on, the cursor after the last. A character shows
//     its GOLD form's page (GOLD A's for A). A key with no page does
//     nothing (unconfirmed).
//   - RETURN draws the diagram again, the space bar leaves HELP, the
//     screen drawn again as it was.
//
// The diagram and the pages' titles and layout are VMS's (H01). The
// control keys' list and the pages' text are govax's own words, written
// from the EDT Reference Manual's descriptions (Phase 166's Decision
// 11), not VMS's help text; Phase 171's help library may take them over.
// In hardcopy change mode HELP stays line mode's message (helpVerb).

// keypadDiagram is the diagram's rows, VMS's layout (H01's picture 2),
// the control keys' list (columns 1 to 43 of rows 7 to 18) in govax's
// words. Box characters are drawn in the line drawing set.
var keypadDiagram = []string{
	"┌────────┬────────┬────────┬────────┐      ┌────────┬────────┬────────┬────────┐",
	"│   ^    │  DOWN  │        │        │      │        │        │ FNDNXT │ DEL L  │",
	"│   │    │   │    │ <────  │  ────> │      │  GOLD  │  HELP  │        │        │",
	"│   │    │   │    │  LEFT  │  RIGHT │      │        │        │  FIND  │ UND L  │",
	"│   UP   │   v    │        │        │      ├────────┼────────┼────────┼────────┤",
	"└────────┴────────┴────────┴────────┘      │  PAGE  │  SECT  │ APPEND │ DEL W  │",
	"DELETE      Erase the character before     │        │        │        │        │",
	"LINEFEED    Erase back to a word's start   │ COMMAND│  FILL  │ REPLACE│ UND W  │",
	"BACKSPACE   Go to the line's start         ├────────┼────────┼────────┼────────┤",
	"CTRL/A      Set the tab level here         │ ADVANCE│ BACKUP │  CUT   │ DEL C  │",
	"CTRL/D      One tab level less             │        │        │        │        │",
	"CTRL/E      One tab level more             │ BOTTOM │  TOP   │ PASTE  │ UND C  │",
	"CTRL/K      Give a key a definition        ├────────┼────────┼────────┼────────┤",
	"CTRL/R      Draw the screen again          │  WORD  │  EOL   │  CHAR  │        │",
	"CTRL/T      Indent the select range        │        │        │        │ ENTER  │",
	"CTRL/U      Erase back to the line's start │CHNGCASE│ DEL EOL│ SPECINS│        │",
	"CTRL/W      Draw the screen again          ├────────┴────────┼────────┤        │",
	"CTRL/Z      Go to line mode                │      LINE       │ SELECT │        │",
	"                                           │                 │        │  SUBS  │",
	"Press a key for help on that key.          │    OPEN LINE    │ RESET  │        │",
	"To exit, press the spacebar.               └─────────────────┴────────┴────────┘",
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

// helpPage is a key's page: its title and its text.
type helpPage struct {
	title string
	text  []string
}

// keypadPage is a keypad key's: its function and its label, and its GOLD
// function's.
type keypadPage struct {
	fn, label string
	text      []string
	goldFn    string
	goldText  []string
}

// keypadPages are the keypad keys' pages, by EDT's key name. The
// functions are the diagram's; ENTER's title is the key alone (H01).
var keypadPages = map[string]keypadPage{
	"20": {fn: "GOLD", label: "PF1", text: []string{
		"Makes the next key do its second function, the one shown in reverse",
		"video in the diagram. GOLD followed by digits on the main keyboard is a",
		"count for the next key; DELETE and CTRL/U edit or cancel the count.",
		"GOLD with a main keyboard key gives the functions listed for GOLD A,",
		"GOLD D, and so on: press the character's key to see them.",
	}},
	"10": {fn: "HELP", label: "PF2", text: []string{
		"Shows the keypad diagram and lets you ask about any key.",
	}},
	"11": {fn: "FNDNXT", label: "PF3", text: []string{
		"Looks for the search string again, in the present direction.",
	}, goldFn: "FIND", goldText: []string{
		"Asks for a string to look for. End it with ENTER to search in the",
		"present direction, or with ADVANCE or BACKUP to search that way. An",
		"empty answer looks for the last string again.",
	}},
	"17": {fn: "DEL L", label: "PF4", text: []string{
		"Erases from the cursor to the start of the next line, line end and",
		"all, and keeps what it erased for UND L.",
	}, goldFn: "UND L", goldText: []string{
		"Puts back what DEL L last erased, at the cursor.",
	}},
	"7": {fn: "PAGE", label: "7", text: []string{
		"Moves to the next page break (a form feed, unless SET ENTITY PAGE",
		"names another string) in the present direction.",
	}, goldFn: "COMMAND", goldText: []string{
		"Asks for a line mode command and runs it without leaving the",
		"screen. End the command with ENTER.",
	}},
	"8": {fn: "SECT", label: "8", text: []string{
		"Moves a screenful of lines (16 at 24 rows) in the present direction.",
	}, goldFn: "FILL", goldText: []string{
		"Refills the lines of the select range to the wrap column.",
	}},
	"9": {fn: "APPEND", label: "9", text: []string{
		"Takes the select range out of the text and adds it to the end of",
		"the PASTE buffer.",
	}, goldFn: "REPLACE", goldText: []string{
		"Erases the select range and puts the PASTE buffer in its place.",
	}},
	"18": {fn: "DEL W", label: "-", text: []string{
		"Erases from the cursor to the start of the next word, and keeps what",
		"it erased for UND W.",
	}, goldFn: "UND W", goldText: []string{
		"Puts back what DEL W or LINEFEED last erased, at the cursor.",
	}},
	"4": {fn: "ADVANCE", label: "4", text: []string{
		"Makes the direction forward, toward the end of the buffer.",
	}, goldFn: "BOTTOM", goldText: []string{
		"Moves to the end of the buffer.",
	}},
	"5": {fn: "BACKUP", label: "5", text: []string{
		"Makes the direction backward, toward the start of the buffer.",
	}, goldFn: "TOP", goldText: []string{
		"Moves to the start of the buffer.",
	}},
	"6": {fn: "CUT", label: "6", text: []string{
		"Takes the select range out of the text and puts it in the PASTE",
		"buffer in place of what was there.",
	}, goldFn: "PASTE", goldText: []string{
		"Puts the PASTE buffer's text in at the cursor.",
	}},
	"19": {fn: "DEL C", label: ",", text: []string{
		"Erases the character at the cursor, and keeps it for UND C.",
	}, goldFn: "UND C", goldText: []string{
		"Puts back the character DEL C or DELETE last erased, at the cursor.",
	}},
	"1": {fn: "WORD", label: "1", text: []string{
		"Moves to the next word's start in the present direction.",
	}, goldFn: "CHNGCASE", goldText: []string{
		"Changes capitals to small letters and small letters to capitals: in",
		"the select range, in the search string when the cursor is on it, or",
		"else in the character at the cursor.",
	}},
	"2": {fn: "EOL", label: "2", text: []string{
		"Moves to the end of the line, in the present direction.",
	}, goldFn: "DEL EOL", goldText: []string{
		"Erases from the cursor to the end of the line, and keeps what it",
		"erased for UND L.",
	}},
	"3": {fn: "CHAR", label: "3", text: []string{
		"Moves one character in the present direction.",
	}, goldFn: "SPECINS", goldText: []string{
		"Puts in the character whose code is the count typed after GOLD:",
		"GOLD, the code's digits, GOLD, then SPECINS.",
	}},
	"21": {fn: "ENTER", text: []string{
		"Ends what a prompt asks for: a string for FIND, a command for",
		"COMMAND, a definition for CTRL/K.",
	}, goldFn: "SUBS", goldText: []string{
		"Replaces the search string at the cursor with the PASTE buffer and",
		"looks for the next one. A count makes that many replacements.",
	}},
	"0": {fn: "LINE", label: "0", text: []string{
		"Moves to the next line's start in the present direction.",
	}, goldFn: "OPEN LINE", goldText: []string{
		"Breaks the line at the cursor, the cursor staying where it is.",
	}},
	"16": {fn: "SELECT", label: ".", text: []string{
		"Marks the cursor's place as one end of a select range; the cursor",
		"is the other. CUT, APPEND, and other keys then act on the range.",
	}, goldFn: "RESET", goldText: []string{
		"Ends the select range, a count, and a definition waiting for the",
		"next key, and makes the direction forward.",
	}},
}

// otherPages are the other keys' pages: the arrows, DELETE, the linked
// keys, and the control keys with a function, by EDT's key name; a GOLD
// letter's page is its control key's, its title naming GOLD and the
// letter (H01's GOLD A).
var otherPages = map[string]helpPage{
	"12": {title: "UP-ARROW", text: []string{"Moves to the line above, the cursor kept in its column where it can be."}},
	"13": {title: "DOWN-ARROW", text: []string{"Moves to the line below, the cursor kept in its column where it can be."}},
	"14": {title: "RIGHT-ARROW", text: []string{"Moves one character to the right."}},
	"15": {title: "LEFT-ARROW", text: []string{"Moves one character to the left."}},
	"DELETE": {title: "DELETE", text: []string{
		"Erases the character before the cursor, and keeps it for UND C.",
	}},
	"CONTROL H": {title: "BACKSPACE", text: []string{
		"Moves to the start of the line, or to the previous line's start when",
		"the cursor is there already. CTRL/H is the same key.",
	}},
	"CONTROL I": {title: "TAB", text: []string{
		"Puts in a tab, or at a line's start the indentation of the tab level",
		"when SET TAB is on. CTRL/I is the same key.",
	}},
	"CONTROL J": {title: "LINEFEED", text: []string{
		"Erases back to the start of the word before the cursor, and keeps",
		"what it erased for UND W. CTRL/J is the same key.",
	}},
	"CONTROL M": {title: "RETURN", text: []string{
		"Breaks the line at the cursor, the cursor going to the new line.",
		"CTRL/M is the same key.",
	}},
}

// controlPages are the control keys' pages, by letter: their function
// (VMS's TAB COMPUTE for CTRL/A, H01; the others the manual's names,
// unconfirmed) and text. CTRL/A, D, E, R, T, U, W, and Z have GOLD
// letters that do the same.
var controlPages = map[byte]keypadPage{
	'A': {fn: "TAB COMPUTE", text: []string{
		"Sets the tab level from the cursor's column, which must be a multiple",
		"of SET TAB's width.",
	}},
	'D': {fn: "TAB DECREASE", text: []string{"Makes the tab level one less."}},
	'E': {fn: "TAB INCREASE", text: []string{"Makes the tab level one more."}},
	'K': {fn: "DEFINE KEY", text: []string{
		"Asks for a key, then for its definition, ended by ENTER. A keypad",
		"key pressed then puts its own definition in.",
	}},
	'L': {fn: "FORM FEED", text: []string{"Puts in a form feed, a page break."}},
	'R': {fn: "REFRESH", text: []string{"Draws the screen again."}},
	'T': {fn: "TAB ADJUST", text: []string{
		"Moves the lines of the select range by tab levels: a level each, or",
		"the count typed after GOLD, a minus sign taking levels away.",
	}},
	'U': {fn: "DELETE TO LINE START", text: []string{
		"Erases from the cursor back to the line's start, and keeps what it",
		"erased for UND L.",
	}},
	'W': {fn: "REFRESH", text: []string{"Draws the screen again."}},
	'Z': {fn: "EXIT", text: []string{"Leaves the screen for line mode's prompt."}},
}

// helpPageOf is the page for the key named name, with any GOLD section
// after it, and whether there is one.
func helpPageOf(name string) ([]helpPage, bool) {
	if p, ok := keypadPages[name]; ok {
		title := p.fn
		if p.label != "" {
			title += " - (" + p.label + ")"
		}

		pages := []helpPage{{title: title, text: p.text}}

		if p.goldFn != "" {
			label := p.label
			if label == "" {
				label = p.fn
			}

			pages = append(pages, helpPage{title: p.goldFn + " - (GOLD " + label + ")", text: p.goldText})
		}

		return pages, true
	}

	if p, ok := otherPages[name]; ok {
		return []helpPage{p}, true
	}

	for _, prefix := range []string{"CONTROL ", "GOLD "} {
		letter, ok := strings.CutPrefix(name, prefix)
		if !ok || len(letter) != 1 {
			continue
		}

		p, ok := controlPages[letter[0]]
		if !ok || prefix == "GOLD " && !strings.Contains("ADERTUWZ", letter) {
			continue
		}

		label := "CTRL/" + letter
		if prefix == "GOLD " {
			label = "GOLD " + letter
		}

		return []helpPage{{title: p.fn + " - (" + label + ")", text: p.text}}, true
	}

	return nil, false
}

// keypadHelp is HELP on the screen: the diagram, then a key at a time
// until the space bar (the file's comment).
func (s *session) keypadHelp() {
	sc := s.scr

	sc.write(sc.helpDiagram())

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
			sc.write(sc.helpDiagram())

			continue
		}

		k := decodeKey(in.Text)

		name := k.name
		if k.typed {
			name = goldName(k)
		}

		if pages, ok := helpPageOf(name); ok {
			sc.write(sc.helpScreen(pages))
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

// helpDiagram is the diagram's bytes, the cursor left at the foot.
func (sc *screen) helpDiagram() string {
	var out strings.Builder

	out.WriteString(sc.helpClear())

	for i, row := range keypadDiagram {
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
