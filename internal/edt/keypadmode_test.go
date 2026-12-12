package edt

import "testing"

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

	var term *keyTerm

	term = newKeyTerm(80, 24,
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
