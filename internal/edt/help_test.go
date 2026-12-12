package edt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/help"
)

// testHelpLines are a small help library, in the shape of EDTHELP.HLB's
// topics, for HELP's layout.
var testHelpLines = []string{
	"1 HELP",
	"",
	"How to use HELP.",
	"1 JOURNAL",
	"",
	"About the journal.",
	"Its second line.",
	"1 DEFINE",
	"Defines things.",
	"2 KEY",
	"About keys.",
	"3 VT100",
	"The VT100 keys.",
	"3 VT52",
	"The VT52 keys.",
	"2 MACRO",
	"About macros.",
	"1 SET",
	"Sets things.",
	"2 WRAP",
	"About wrap.",
	"1 SHOW",
	"Shows things.",
	"2 WRAP",
	"Shows wrap.",
}

// helpFiles is listFiles with testHelpLines as its help library.
func helpFiles() *fakeFiles {
	f := listFiles()
	f.help = help.NewMemoryLibrary(testHelpLines)

	return f
}

// helpShown is what HELP writes: the read's CR, then its lines.
func helpShown(lines ...string) string {
	return "\r" + strings.Join(lines, "\n") + "\n"
}

// TestHelpLayout is line mode's HELP laid out as testdata/edt171c's H01
// to H04 lay out EDTHELP.HLB's topics: the headings each after an empty
// line, from column 1; an empty line, the text, an empty line; the
// subtopics after "Additional information available:" in columns; and
// "Sorry, no documentation on" for words that name nothing.
func TestHelpLayout(t *testing.T) {
	t.Parallel()

	list := "DEFINE     HELP       JOURNAL    SET        SHOW"

	runTranscriptFiles(t, helpFiles(), shownList(1), []step{
		// H01: HELP alone is the HELP topic and the library's topics.
		typed("HELP", helpShown("", "HELP", "", "How to use HELP.", "", "",
			"Additional information available:", "", list, "")),
		// H02: a topic, its text less the empty line after its key.
		typed("HELP JOURNAL", helpShown("", "JOURNAL", "", "About the journal.", "Its second line.", "")),
		// H02: a subtopic's path, each heading from column 1.
		typed("HELP DEFINE KEY VT100", helpShown("", "DEFINE", "", "KEY", "", "VT100", "", "The VT100 keys.", "")),
		// H03: a topic with subtopics.
		typed("HELP DEFINE", helpShown("", "DEFINE", "", "Defines things.", "", "",
			"Additional information available:", "", "KEY        MACRO", "")),
		// H04: abbreviations and case, and several topics matched.
		typed("help jou", helpShown("", "JOURNAL", "", "About the journal.", "Its second line.", "")),
		typed("HELP S WR", helpShown("", "SET", "", "WRAP", "", "About wrap.", "",
			"", "SHOW", "", "WRAP", "", "Shows wrap.", "")),
		// H04: topics that aren't there.
		typed("HELP ZZZ", helpShown("Sorry, no documentation on ZZZ", "", "",
			"Additional information available:", "", list, "")),
		typed("HELP DEFINE ZZZ", helpShown("", "DEFINE", "Sorry, no documentation on DEFINE ZZZ", "", "",
			"Additional information available:", "", "KEY        MACRO", "")),
		typed("HELP JOURNAL ZZZ", helpShown("", "JOURNAL", "Sorry, no documentation on JOURNAL ZZZ", "")),
		// H04: a ";" ends HELP's words, and the rest of the line runs.
		typed("HELP JOURNAL;TYPE 2", helpShown("", "JOURNAL", "", "About the journal.", "Its second line.", "")+
			listShown(2)),
	})
}

// TestHelpNoLibrary is HELP when SET HELP's library can't be opened:
// "Help file could not be opened" and its name, as SET HELP says.
func TestHelpNoLibrary(t *testing.T) {
	t.Parallel()

	f := listFiles()
	f.noHelp = true

	runTranscriptFiles(t, f, shownList(1), []step{
		typed("HELP JOURNAL", said(msgHelpMissing+"\n"+msgFileName+defaultHelp)),
	})
}

// TestHelpLibrary is EDTHELP.HLB's built-in copy: its 25 topics, which
// testdata/edt171c's LIBRARY/LIST showed VMS's library has, and HELP
// alone listing them as H01 does.
func TestHelpLibrary(t *testing.T) {
	t.Parallel()

	lib, err := edtHelpLibrary()
	if err != nil {
		t.Fatal(err)
	}

	want := "CHANGE CLEAR COPY DEFINE DELETE EXIT FILL FIND HELP INCLUDE INSERT JOURNAL KEYPAD " +
		"MOVE PRINT QUIT RANGE REPLACE RESEQUENCE SET SHOW SUBSTITUTE TAB TYPE WRITE"
	if got := strings.Join(lib.Names(), " "); got != want {
		t.Errorf("topics %s, want %s", got, want)
	}

	displays, err := help.Lookup(lib, nil, help.Options{Instructions: true})
	if err != nil {
		t.Fatal(err)
	}

	text := helpText(displays, 80)

	for _, row := range []string{
		"CHANGE     CLEAR      COPY       DEFINE     DELETE     EXIT       FILL",
		"FIND       HELP       INCLUDE    INSERT     JOURNAL    KEYPAD     MOVE",
		"PRINT      QUIT       RANGE      REPLACE    RESEQUENCE SET        SHOW",
		"SUBSTITUTE TAB        TYPE       WRITE",
	} {
		if !strings.Contains(text, "\n"+row+"\n") {
			t.Errorf("HELP's list has no row %q:\n%s", row, text)
		}
	}
}

// TestHelpLibraryKeys is every key the keypad's HELP names a page for:
// each has its page in EDTHELP.HLB's KEYPAD VT100, its parts titled, and
// the VT100 and VT52 diagrams are there.
func TestHelpLibraryKeys(t *testing.T) {
	t.Parallel()

	kh := testKeyHelp()

	if len(kh.diagram) != len(diagramRowsWant) {
		t.Fatalf("the VT100 diagram has %d rows, want %d", len(kh.diagram), len(diagramRowsWant))
	}

	if vt52 := testKeyHelpOf("VT52"); len(vt52.diagram) == 0 {
		t.Error("no VT52 diagram")
	}

	names := []string{"DELETE", "CONTROL H", "CONTROL I", "CONTROL J", "CONTROL M"}
	for name := range helpTopicNames {
		names = append(names, name)
	}

	for _, c := range "ADEKLRTUWZ" {
		names = append(names, "CONTROL "+string(c))
	}

	for _, c := range goldLetters {
		names = append(names, "GOLD "+string(c))
	}

	for _, name := range names {
		pages, ok := kh.page(name)
		if !ok {
			t.Errorf("%s: no page", name)

			continue
		}

		for _, p := range pages {
			if p.title == "" || len(p.text) == 0 {
				t.Errorf("%s: part %q has no text", name, p.title)
			}
		}
	}
}

// diagramRowsWant is the VT100 diagram's rows as Phase 170 drew them
// (edt170d's H01), the control keys' list (columns 1 to 43) aside: the
// library's diagram, drawn in box characters, must match them.
var diagramRowsWant = []string{
	"┌────────┬────────┬────────┬────────┐      ┌────────┬────────┬────────┬────────┐",
	"│   ^    │  DOWN  │        │        │      │        │        │ FNDNXT │ DEL L  │",
	"│   │    │   │    │ <────  │  ────> │      │  GOLD  │  HELP  │        │        │",
	"│   │    │   │    │  LEFT  │  RIGHT │      │        │        │  FIND  │ UND L  │",
	"│   UP   │   v    │        │        │      ├────────┼────────┼────────┼────────┤",
	"└────────┴────────┴────────┴────────┘      │  PAGE  │  SECT  │ APPEND │ DEL W  │",
	"                                           │        │        │        │        │",
	"                                           │ COMMAND│  FILL  │ REPLACE│ UND W  │",
	"                                           ├────────┼────────┼────────┼────────┤",
	"                                           │ ADVANCE│ BACKUP │  CUT   │ DEL C  │",
	"                                           │        │        │        │        │",
	"                                           │ BOTTOM │  TOP   │ PASTE  │ UND C  │",
	"                                           ├────────┼────────┼────────┼────────┤",
	"                                           │  WORD  │  EOL   │  CHAR  │        │",
	"                                           │        │        │        │ ENTER  │",
	"                                           │CHNGCASE│ DEL EOL│ SPECINS│        │",
	"                                           ├────────┴────────┼────────┤        │",
	"                                           │      LINE       │ SELECT │        │",
	"                                           │                 │        │  SUBS  │",
	"                                           │    OPEN LINE    │ RESET  │        │",
	"                                           └─────────────────┴────────┴────────┘",
}

// TestBoxRows is the VT100 diagram drawn in box characters: the keypad's
// boxes and the arrows' as Phase 170 drew them.
func TestBoxRows(t *testing.T) {
	t.Parallel()

	rows := boxRows(testKeyHelp().diagram)

	for i, want := range diagramRowsWant {
		got := []rune(rows[i])
		w := []rune(want)

		// Rows 7 to 21's first 43 columns are the control keys' list.
		from := 0
		if i >= 6 {
			from = 43
		}

		if len(got) != len(w) || string(got[from:]) != string(w[from:]) {
			t.Errorf("row %d:\n got %s\nwant %s", i+1, rows[i], want)
		}
	}
}

// TestKeypadHelpNoDiagram is the HELP key with a library that has no
// keypad topics (testdata/edt171c's H07, SET HELP SYS$HELP:HELPLIB): "No
// help available for that key" on row 1 over the text, then any key's
// page that message, and the space bar the text again.
func TestKeypadHelpNoDiagram(t *testing.T) {
	t.Parallel()

	const kpHelp, kp4 = "\x1bOQ", "\x1bOt"

	term := newKeyTerm(80, 24, "CHANGE\r")
	term.items = append(term.items,
		kpHelp,
		expect(t, term, "the message", 2, 1, map[int]string{1: msgNoKeyHelp, 2: shortLines[1]}),
		kp4,
		expect(t, term, "a key's page", 5, 48, map[int]string{1: msgNoKeyHelp, 2: "", 3: helpFooter[0], 5: helpFooter[2]}),
		" ",
		expect(t, term, "the screen again", 1, 1, map[int]string{1: shortLines[0]}),
		"\x1a", "QUIT\r",
	)

	in := &InputFile{Name: "DISK$USER:[TEST]TEST.TXT;1", Lines: shortLines}
	files := &fakeFiles{in: in, help: help.NewMemoryLibrary(testHelpLines)}

	Run(term, Options{Input: "TEST.TXT", Files: files})
}

// TestHelpFromCommand is HELP from keypad mode's COMMAND (testdata/
// edt171c's H06): its lines go through the screen's output, scrolled up
// from the foot, "Press return to continue" after them, and any key draws
// the text again.
func TestHelpFromCommand(t *testing.T) {
	t.Parallel()

	const (
		kpGold  = "\x1bOP"
		kp7     = "\x1bOw"
		kpEnter = "\x1bOM"
	)

	term := newKeyTerm(80, 24, "CHANGE\r")
	term.items = append(term.items,
		kpGold, kp7, "HELP JOURNAL", kpEnter,
		func() {
			pic := term.vt.Picture()
			// The command scrolls off the top: EDTHELP.HLB's JOURNAL is
			// longer than VMS's, whose H06 left it on row 4.
			for _, want := range []string{"|JOURNAL ", "|EDT records what you type"} {
				if !strings.Contains(pic, want) {
					t.Errorf("no %q in\n%s", want, pic)
				}
			}

			if got := strings.TrimRight(term.vt.Row(24), " "); got != strings.TrimRight(msgPressReturn, " ") {
				t.Errorf("row 24 %q, want %q", got, msgPressReturn)
			}
		},
		"\r",
		expect(t, term, "the text again", 1, 1, map[int]string{1: shortLines[0]}),
		"\x1a", "QUIT\r",
	)

	screenRun(t, shortLines, term)
}
