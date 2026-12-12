package edt

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/help"
)

// This file is line mode's HELP (docs/planning/PHASE-171 - EDT startup
// macros journal help.md, Decisions 8 and 9; testdata/edt171c's H01 to
// H05). HELP reads the help library that SET HELP names, EDTHELP.HLB
// unless it names another, through internal/help, the same lookup DCL's
// HELP uses: a topic, then subtopics, each word an abbreviation or a
// wildcard pattern. What it shows is laid out as VMS's EDT laid it out:
//
//   - each heading of the path to the topic, after an empty line, from
//     column 1 (no indentation at any level);
//   - an empty line, the topic's text as the library holds it, and an
//     empty line;
//   - if the topic has subtopics, an empty line, "Additional information
//     available:", an empty line, their names in columns 11 wide, and an
//     empty line.
//
// A topic that isn't there is "Sorry, no documentation on" and the words,
// after the headings of the topics found, then an empty line and the
// subtopics of the last topic found, or the library's topics. HELP alone
// is the library's HELP topic and its list of topics. HELP never prompts
// for a topic, as DCL's does. A ";" ends HELP's words, and the rest of
// the line is the next command (H04's HELP JOURNAL;TYPE 1).
//
// On the screen, from keypad mode's COMMAND or nokeypad's EXT, the lines
// go through the screen's output, with "Press return to continue" (H06).

// HelpReader is a FileSystem that can read a help library: HELP's, and
// the keypad's HELP key's. OpenHelp opens the library named name (SET
// HELP's, as SHOW HELP shows it); standard says it is EDT's own library,
// SYS$HELP:EDTHELP.HLB, for which a reader may use a copy of its own
// when the file can't be read.
type HelpReader interface {
	OpenHelp(name string, standard bool) (help.Library, error)
}

// errNoHelpReader is a session's whose FileSystem reads no help.
var errNoHelpReader = errors.New("no help library")

// The lines of HELP's layout (H01, H04).
const (
	helpListTitle = "Additional information available:"
	helpSorry     = "Sorry, no documentation on "
)

// helpLibrary opens SET HELP's library.
func (s *session) helpLibrary() (help.Library, error) {
	r, ok := s.files.(HelpReader)
	if !ok {
		return nil, errNoHelpReader
	}

	return r.OpenHelp(s.set.Help, s.helpStandard)
}

// helpCommand is HELP [topic ...]: the topic's text shown as the file's
// comment says, or, if the library can't be opened, "Help file could not
// be opened" and its name.
func (s *session) helpCommand(sc *scanner) (bool, *cmdError) {
	// The words run to a ";" or the line's end; the rest of the line is
	// the next command.
	end := strings.IndexByte(sc.text[sc.pos:], ';')
	if end < 0 {
		end = len(sc.text)
	} else {
		end += sc.pos
	}

	words := help.Split(sc.text[sc.pos:end])
	sc.pos = end

	lib, err := s.helpLibrary()
	if err != nil {
		s.helpMessage()

		return false, nil
	}

	displays, err := help.Lookup(lib, words, help.Options{Instructions: true})
	if err != nil {
		// A word the library can't look up (a comma in the first word)
		// finds nothing (unconfirmed for EDT).
		displays = []help.Display{{Kind: help.ShowSorry, Sorry: strings.ToUpper(strings.Join(words, " "))}}
	}

	// On the screen, HELP's lines are in normal video, as TYPE's are,
	// not the command row's reverse (testdata/edt171c's H06: ESC [m).
	if s.onScreen() {
		s.write(plainOutput)
	}

	s.write(helpText(displays, s.screenWidth()))

	return false, nil
}

// helpText is the lines HELP shows for displays, each ending in "\n", for
// a screen width columns wide.
func helpText(displays []help.Display, width int) string {
	var out strings.Builder

	line := func(text string) {
		out.WriteString(text)
		out.WriteByte('\n')
	}

	for _, d := range displays {
		for _, h := range d.Headings {
			line("")
			line(h)
		}

		switch d.Kind {
		case help.ShowSorry:
			line(helpSorry + d.Sorry)
		default:
			line("")

			for _, t := range trimHelpText(d.Text) {
				line(t)
			}
		}

		line("")

		if d.Listed {
			line("")
			line(helpListTitle)
			line("")

			for _, row := range help.Columns(d.List, width) {
				line(row)
			}

			line("")
		}
	}

	return out.String()
}

// trimHelpText is a topic's text less the empty lines at its start: a
// help file's text begins on the line after its key, or after an empty
// line there (govax's own help files have one), and HELP's layout puts
// one empty line before it either way.
func trimHelpText(text []string) []string {
	for len(text) > 0 && strings.TrimSpace(text[0]) == "" {
		text = text[1:]
	}

	return text
}

// helpMessage is what HELP says when its library can't be opened: that
// it is missing, and its name.
func (s *session) helpMessage() {
	s.write(msgHelpMissing + "\n" + msgFileName + s.set.Help + "\n")
}
