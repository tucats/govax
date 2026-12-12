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
		"CHANGE\r")
	term.items = append(term.items,
		// GOLD inside a longer definition is no command: W runs, then
		// "Invalid subcommand" (unconfirmed: K02 showed it taken).
		"\x02",
		expect(t, term, "GOLD in a definition", 1, 7, map[int]string{24: "Invalid subcommand"}),
		// +D waits; a character typed goes in, the definition still
		// waiting (unconfirmed); WORD then makes it +DW, which from
		// inside a word takes the whole word (Phase 168's Z01).
		"\x06",
		expect(t, term, "+D waiting", 1, 7, map[int]string{1: "Alpha line one", 24: ""}),
		"x",
		expect(t, term, "typed while waiting", 1, 8, map[int]string{1: "Alpha xline one"}),
		kpWord,
		expect(t, term, "+DW", 1, 7, map[int]string{1: "Alpha one"}),
		// RESET forgets a waiting definition: CHAR is then a move.
		"\x06", kpGold, kpSelect, kpChar,
		expect(t, term, "RESET", 1, 8, map[int]string{1: "Alpha one"}),
		// GOLD 3 then Ctrl/U: the count cancelled, row 24 cleared.
		kpGold, "3",
		expect(t, term, "a count", 24, 2, map[int]string{24: "3"}, "row 24, columns 1"),
		keyCtrlU,
		expect(t, term, "the count cancelled", 1, 8, map[int]string{1: "Alpha one", 24: ""}),
		kpChar,
		expect(t, term, "CHAR after", 1, 9, nil),
		// GOLD - CHAR goes back one, the direction kept.
		kpGold, "-", kpChar,
		expect(t, term, "GOLD - CHAR", 1, 8, nil),
		kpChar,
		expect(t, term, "CHAR again", 1, 9, nil),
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
