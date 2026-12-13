package edt

import (
	"strings"
	"testing"
)

// Keypad mode's definitions (docs/planning/PHASE-170 - EDT keypad
// mode.md, Decisions 3 and 4) where testdata/edt170's cases don't reach:
// GOLD inside a longer definition, typed text while a definition waits,
// RESET forgetting a waiting definition, and a count cancelled or
// negative. The keys are the VT100's in application keypad mode.
const (
	kpGold   = "\x1bOP" // PF1, key 20
	kpWord   = "\x1bOq" // 1, W
	kpChar   = "\x1bOs" // 3, C
	kpSelect = "\x1bOn" // period, key 16: GOLD's is RESET
)

func TestKeypadDefinitions(t *testing.T) {
	t.Parallel()

	term := newKeyTerm(80, 24,
		`DEFINE KEY CONTROL B AS "W GOLD."`+"\r",
		`DEFINE KEY CONTROL F AS "+D"`+"\r",
		`DEFINE KEY CONTROL G AS "+C"`+"\r",
		"CHANGE\r")
	term.items = append(term.items,
		// GOLD inside a longer definition is no command: W runs, then
		// "Invalid subcommand" (testdata/edt172's P06).
		"\x02",
		expect(t, term, "GOLD in a definition", 1, 7, map[int]string{24: "Invalid subcommand"}),
		// +D waits; WORD then makes it +DW, which from inside a word
		// takes the whole word (Phase 168's Z01).
		"\x06",
		expect(t, term, "+D waiting", 1, 7, map[int]string{1: "Alpha line one", 24: ""}),
		kpWord,
		expect(t, term, "+DW", 1, 7, map[int]string{1: "Alpha one"}),
		// +C waits; a character typed runs it, then goes in
		// (testdata/edt172's P06).
		"\x07", "x",
		expect(t, term, "typed while waiting", 1, 9, map[int]string{1: "Alpha oxne"}),
		// RESET forgets a waiting definition: CHAR is then a move.
		"\x06", kpGold, kpSelect, kpChar,
		expect(t, term, "RESET", 1, 10, map[int]string{1: "Alpha oxne"}),
		// GOLD 3 then Ctrl/U: the count cancelled, row 24 cleared.
		kpGold, "3",
		expect(t, term, "a count", 24, 2, map[int]string{24: "3"}, "row 24, columns 1"),
		keyCtrlU,
		expect(t, term, "the count cancelled", 1, 10, map[int]string{1: "Alpha oxne", 24: ""}),
		kpChar,
		expect(t, term, "CHAR after", 1, 11, nil),
		// GOLD - CHAR goes back one, the direction kept.
		kpGold, "-", kpChar,
		expect(t, term, "GOLD - CHAR", 1, 10, nil),
		kpChar,
		expect(t, term, "CHAR again", 1, 11, nil),
		"\x1a", "QUIT\r",
	)

	screenRun(t, shortLines, term)
}

// TestDEFK is Ctrl/K's dialogue (defk.go; edt170c's K03): its two
// requests, the definition echoed on row 24, a keypad key's definition
// put in without its period, RESET emptying it, Ctrl/U cancelling, a
// key that can't be defined, and the key then used.
func TestDEFK(t *testing.T) {
	t.Parallel()

	const (
		ctrlK   = "\x0b"
		ctrlP   = "\x10"
		kpEnter = "\x1bOM"
		kpDelL  = "\x1bOS" // PF4, D+NL
	)

	term := newKeyTerm(80, 24, "CHANGE\r")
	term.items = append(term.items,
		ctrlK,
		expect(t, term, "the first request", 23, 33, map[int]string{23: msgPressKey}, "row 23, columns 1-32"),
		ctrlP,
		expect(t, term, "the second request", 23, 45, map[int]string{23: msgEnterDefinition}, "row 23, columns 1-44"),
		kpWord, kpDelL,
		expect(t, term, "keypad keys", 24, 6, map[int]string{24: "WD+NL"}, "row 24, columns 1-5"),
		kpGold, kpSelect,
		expect(t, term, "RESET", 24, 1, map[int]string{24: ""}),
		"2C.",
		expect(t, term, "typed", 24, 4, map[int]string{24: "2C."}),
		kpEnter,
		expect(t, term, "defined", 1, 1, map[int]string{23: "", 24: ""}),
		ctrlP,
		expect(t, term, "used", 1, 3, nil),
		// Ctrl/U cancels the definition: Ctrl/P is still 2C.
		ctrlK, ctrlP, "C.", keyCtrlU,
		expect(t, term, "cancelled", 1, 3, map[int]string{23: "", 24: ""}),
		ctrlP,
		expect(t, term, "still 2C", 1, 5, nil),
		// A character alone can't be defined: the request stays on row
		// 23, the cursor back in the text.
		ctrlK, "x",
		expect(t, term, "not definable", 1, 5, map[int]string{23: msgPressKey, 24: errNotDefinable}),
		ctrlK, kpGold, "5",
		expect(t, term, "GOLD 5", 1, 5, map[int]string{23: msgPressKey, 24: errNotDefinable}),
		"\x1a", "SHOW KEY CONTROL P\r", "QUIT\r",
	)

	screenRun(t, shortLines, term)

	if !strings.Contains(term.vt.Picture(), "2C.") {
		t.Errorf("SHOW KEY CONTROL P: no 2C. in\n%s", term.vt.Picture())
	}
}

// TestHelpPageTitles is the HELP pages' titles (keypadhelp.go): a keypad
// key's function and label, then its GOLD function's; ENTER's alone; a
// control key's and its GOLD letter's (edt170d's H01).
func TestHelpPageTitles(t *testing.T) {
	t.Parallel()

	kh := testKeyHelp()

	for _, c := range []struct {
		name   string
		titles []string
	}{
		{"7", []string{"PAGE - (7)", "COMMAND - (GOLD 7)"}},
		{"20", []string{"GOLD - (PF1)"}},
		{"21", []string{"ENTER", "SUBS - (GOLD ENTER)"}},
		{"16", []string{"SELECT - (.)", "RESET - (GOLD .)"}},
		{"12", []string{"UP-ARROW"}},
		{"DELETE", []string{"DELETE"}},
		{"CONTROL A", []string{"TAB COMPUTE - (CTRL/A)"}},
		{"GOLD A", []string{"TAB COMPUTE - (GOLD A)"}},
		{"CONTROL K", []string{"DEFINE KEY - (CTRL/K)"}},
		{"CONTROL H", []string{"BACKSPACE"}},
		{"GOLD K", nil},
		{"GOLD X", nil},
	} {
		pages, ok := kh.page(c.name)
		if ok != (c.titles != nil) {
			t.Errorf("%s: a page %v, want %v", c.name, ok, c.titles != nil)

			continue
		}

		var titles []string
		for _, p := range pages {
			titles = append(titles, p.title)
		}

		if strings.Join(titles, "|") != strings.Join(c.titles, "|") {
			t.Errorf("%s: %q, want %q", c.name, titles, c.titles)
		}
	}
}

// TestKeypadHelp is HELP's keys (edt170d's H01): PF2 draws the diagram,
// a key its page, RETURN the diagram again, a character its GOLD form's
// page, and the space bar the screen as it was.
func TestKeypadHelp(t *testing.T) {
	t.Parallel()

	const (
		kpHelp = "\x1bOQ" // PF2
		kp7    = "\x1bOw"
	)

	diagram := boxRows(testKeyHelp().diagram)

	term := newKeyTerm(80, 24, "CHANGE\r")
	term.items = append(term.items,
		kpHelp,
		expect(t, term, "the diagram", 24, 1, map[int]string{
			1:  diagram[0],
			20: diagram[19],
		}, "row 2, columns 45-52"),
		kp7,
		expect(t, term, "PAGE's page", 17, 48, map[int]string{2: "PAGE - (7)", 9: "COMMAND - (GOLD 7)", 17: helpFooter[2]},
			"row 2, columns 1-10"),
		"\r",
		expect(t, term, "the diagram again", 24, 1, map[int]string{1: diagram[0]}),
		"a",
		expect(t, term, "GOLD A's page", 10, 48, map[int]string{2: "TAB COMPUTE - (GOLD A)"}),
		" ",
		expect(t, term, "the screen again", 1, 1, map[int]string{1: "Alpha line one", 7: "[EOB]"}),
		"\x1a", "QUIT\r",
	)

	screenRun(t, shortLines, term)
}

// testKeyHelp is the keypad's help as EDTHELP.HLB's built-in copy holds
// it.
func testKeyHelp() keyHelp { return testKeyHelpOf("VT100") }

// testKeyHelpOf is testKeyHelp with the diagram of kind (VT100, VT52).
func testKeyHelpOf(kind string) keyHelp {
	s := &session{files: &fakeFiles{}}

	return s.keypadHelpOf(kind)
}
