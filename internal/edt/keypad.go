package edt

import "strings"

// This file decodes what a VT100 sends for a key into EDT's name for the
// key (docs/planning/PHASE-170 - EDT keypad mode.md, Decision 2), the
// name DEFINE KEY and SHOW KEY use: a keypad key's number, CONTROL and a
// letter, or DELETE. Keypad mode (keypadmode.go) looks the name up in the
// key table (keys.go) and runs its definition.

// keyPress is a key as keypad mode reads it.
type keyPress struct {
	// name is EDT's name for the key ("7", "CONTROL A", "DELETE"), "" for
	// a character typed or a sequence that is no key of EDT's.
	name string

	// char is the character typed, and typed says there is one: a
	// printing character (or TAB's, when CONTROL I has no definition)
	// that goes into the text in place of a definition.
	char  byte
	typed bool

	// keypad says the key is on the keypad or an arrow: one that sends
	// an escape sequence, which ends a prompt's answer and is drawn
	// between auto-repeat's bytes.
	keypad bool
}

// The keypad's keys, by the final character of the sequence a VT100
// sends for each in application keypad mode (ESC O and the character;
// the VT100 User Guide's table of keypad codes), as EDT numbers them:
// PF1 is 20 (GOLD), PF2 10, PF3 11, PF4 17; the digits 0 to 9; the
// minus 18, the comma 19, the period 16, ENTER 21.
var keypadKeys = map[byte]string{
	'P': "20", 'Q': "10", 'R': "11", 'S': "17",
	'p': "0", 'q': "1", 'r': "2", 's': "3", 't': "4",
	'u': "5", 'v': "6", 'w': "7", 'x': "8", 'y': "9",
	'm': "18", 'l': "19", 'n': "16", 'M': "21",
}

// arrowKeys are the arrows, by the final character of their sequences
// (ESC [ or ESC O, as the cursor key mode has it): UP 12, DOWN 13, RIGHT
// 14, LEFT 15.
var arrowKeys = map[byte]string{'A': "12", 'B': "13", 'C': "14", 'D': "15"}

// decodeKey is the key text, a key as screenKey reads it (an escape
// sequence whole, any other key one byte), stands for.
func decodeKey(text string) keyPress {
	if text == "" {
		return keyPress{}
	}

	if len(text) == 3 && text[0] == 0x1B && (text[1] == 'O' || text[1] == '[') {
		final := text[2]

		if name, ok := arrowKeys[final]; ok {
			return keyPress{name: name, keypad: true}
		}

		if name, ok := keypadKeys[final]; ok && text[1] == 'O' {
			return keyPress{name: name, keypad: true}
		}
	}

	if len(text) > 1 {
		// Another sequence: an LK201's key, or one EDT doesn't know.
		return keyPress{keypad: text[0] == 0x1B}
	}

	switch c := text[0]; {
	case c == 0x7F:
		return keyPress{name: "DELETE"}
	case c < ' ':
		// BACKSPACE, TAB, LINEFEED, and RETURN are CONTROL H, I, J, and
		// M; ESC alone is CONTROL [.
		return keyPress{name: "CONTROL " + string(c+'@')}
	default:
		return keyPress{char: c, typed: true}
	}
}

// goldName is the name of the key k's GOLD form: GOLD and its name, or
// GOLD and a typed character, a letter in capitals (K01's GOLD a is GOLD
// A).
func goldName(k keyPress) string {
	if k.typed {
		return "GOLD " + strings.ToUpper(string(k.char))
	}

	if k.name == "" {
		return ""
	}

	return "GOLD " + k.name
}
