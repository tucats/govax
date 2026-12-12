package edt

import (
	"strconv"
	"strings"
)

// This file is DEFINE KEY and SHOW KEY in line mode (testdata/edt167b's
// G01 and K01), and the key table: the definitions keypad mode
// (keypadmode.go) runs, the presets and those DEFINE KEY and Ctrl/K
// (defk.go) give.

// The messages of DEFINE and SHOW KEY.
const (
	errNotDefinable = "That key is not definable"
	errAS           = "'AS' required"
	errDefine       = "MACRO or KEY required"
	msgNoDefinition = "No definition"
)

// defaultKeys are the definitions a session starts with at a VT100, as
// SHOW KEY gave them on VMS (testdata/edt170's K01; the phase doc's
// Decision 2). The keypad's keys are EDT's numbers (the manual's figure
// 1-4): 0 to 9 the digits, 10 PF2, 11 PF3, 12 to 15 the arrows, 16 the
// period, 17 PF4, 18 the minus, 19 the comma, 20 PF1, 21 ENTER.
// BACKSPACE, TAB, LINEFEED, and RETURN are CONTROL H, I, J, and M. FIND's
// definition quotes its string with NULs, which SHOW KEY shows as ^@.
// SECT's count scales with the page (sectKey). The FUNCTION keys are the
// LK201's, which no VT100 key sends; they are kept for SHOW KEY.
var defaultKeys = map[string]string{
	"0": "L.", "1": "W.", "2": "EL.", "3": "C.", "4": "ADV.", "5": "BACK.",
	"6": "CUTSR.", "7": "PAGETOP.", "8": "(16L).", "9": "APPENDSR.",
	"10": "HELP.", "11": `"".`, "12": "-V.", "13": "+V.", "14": "+C.", "15": "-C.",
	"16": "SEL.", "17": "D+NL.", "18": "DEW.", "19": "D+C.", "20": "GOLD", "21": ".",

	"GOLD 0": "(^M-C).", "GOLD 1": "CHGCSR.", "GOLD 2": "D+EL.", "GOLD 3": "ASC.",
	"GOLD 4": "ER.", "GOLD 5": "BR.", "GOLD 6": "PASTE.", "GOLD 7": "EXT ?'Command: '.",
	"GOLD 8": "FILLSR.", "GOLD 9": "CUTSR=DELETE PASTE.", "GOLD 10": "HELP.",
	"GOLD 11": findDefinition, "GOLD 16": "RESET", "GOLD 17": "UNDL.", "GOLD 18": "UNDW.",
	"GOLD 19": "UNDC.", "GOLD 20": "GOLD", "GOLD 21": `(CUTSR=DELETE PASTEKS"").`,

	"CONTROL A": "TC.", "CONTROL D": "TD.", "CONTROL E": "TI.", "CONTROL H": "BL.",
	"CONTROL I": "TAB.", "CONTROL J": "DBW.", "CONTROL K": "DEFK.", "CONTROL L": "^L.",
	"CONTROL M": "^M.", "CONTROL R": "REF.", "CONTROL T": "TADJSR.", "CONTROL U": "DBL.",
	"CONTROL W": "REF.", "CONTROL Z": "EX.",

	"GOLD A": "TC.", "GOLD D": "TD.", "GOLD E": "TI.", "GOLD R": "REF.",
	"GOLD T": "TADJSR.", "GOLD U": "DBL.", "GOLD W": "REF.", "GOLD Z": "EX.",

	"DELETE": "D-C.",

	"FUNCTION 1": findDefinition, "FUNCTION 2": "PASTE.", "FUNCTION 3": "CUTSR.",
	"FUNCTION 4": "SEL.", "FUNCTION 5": "(-16L).", "FUNCTION 6": "(+16L).",
	"FUNCTION 24": "BL.", "FUNCTION 25": "DBW.", "FUNCTION 28": "HELP.", "FUNCTION 29": ".",
}

// findDefinition is FIND's (GOLD FNDNXT's): the answer to its prompt
// between NULs, a string the engine reads as one in quotes.
const findDefinition = "\x00?'Search for: '\x00."

// sectKey is SECT's key, whose count is 16 lines at a page of 24 and
// scales with the page (Phase 169's Decision 12).
const sectKey = "8"

// The most a keypad key's number and a FUNCTION key's number may be
// (the manual's SHOW KEY: keypad keys from 0 to 21, FUNCTION 1 to 99;
// K01's key 22 is "That key is not definable").
const (
	maxKeypadKey   = 21
	maxFunctionKey = 99
)

// keyName reads a key as DEFINE KEY and SHOW KEY name it: a keypad key's
// number, CONTROL and a character, DELETE, or FUNCTION and a number, any
// of them after GOLD, or GOLD and a character. It returns the key's name
// as the definitions are kept, and false if what it read is no definable
// key, the scanner after it.
//
// CONTROL takes a letter, in either case, or one of @ [ \ ] ^ _ (K02's
// CONTROL [). GOLD and a letter is kept in capitals (K01's GOLD a is GOLD
// A). GOLD and any other character is that character, but an unquoted !
// is "That key is not definable", the caret under it (K02); GOLD "!" is
// the key ! (a character in quotes is the character itself).
func keyName(sc *scanner) (string, bool) {
	sc.blanks()

	gold := ""

	if w := peekWord(sc); w == "GOLD" {
		sc.word()
		sc.blanks()

		gold = "GOLD "
	}

	switch c := sc.peek(); {
	case isDigit(c):
		n, err := strconv.Atoi(sc.digits())

		return gold + strconv.Itoa(n), err == nil && n <= maxKeypadKey
	case isLetter(c):
		start := sc.pos
		w := sc.word()

		switch {
		case w == "CONTROL":
			sc.blanks()

			ch := strings.ToUpper(string(sc.peek()))
			if ch == "" || !strings.Contains(controlLetters, ch) {
				return "", false
			}

			sc.pos++

			return gold + "CONTROL " + ch, true
		case w == "DELETE":
			return gold + "DELETE", true
		case w == "FUNCTION":
			sc.blanks()

			n, err := strconv.Atoi(sc.digits())

			return gold + "FUNCTION " + strconv.Itoa(n), err == nil && n >= 1 && n <= maxFunctionKey
		case gold != "" && len(w) == 1:
			return gold + w, true
		}

		sc.pos = start

		return "", false
	case gold != "" && (c == '"' || c == '\'') && sc.pos+2 < len(sc.text) && sc.text[sc.pos+2] == c:
		ch := sc.text[sc.pos+1]
		sc.pos += 3

		return gold + strings.ToUpper(string(ch)), true
	case gold != "" && c > ' ' && c != ';' && c != '!':
		sc.pos++

		return gold + string(c), true
	}

	return "", false
}

// controlLetters are the characters CONTROL takes: the letters and the
// other characters a control code is made from.
const controlLetters = "@ABCDEFGHIJKLMNOPQRSTUVWXYZ[\\]^_"

// peekWord is the word at the scanner, in capitals, without reading it.
func peekWord(sc *scanner) string {
	save := sc.pos
	w := sc.word()
	sc.pos = save

	return w
}

// showKey is SHOW KEY key: its definition, or "No definition"; no key,
// or one that can't be defined, is "That key is not definable" after it.
// A control character in the definition is shown as ^ and its letter
// (K01's FIND, ^@ for its NULs).
func (s *session) showKey(sc *scanner) (string, *cmdError) {
	name, ok := keyName(sc)

	sc.blanks()

	if !ok {
		return "", &cmdError{msg: errNotDefinable, pos: sc.pos}
	}

	if def, ok := s.keyDefinition(name); ok {
		return shownKeys(def), nil
	}

	return msgNoDefinition, nil
}

// keyDefinition is the definition of the key name: DEFINE KEY's, else
// the preset's. A hardcopy terminal has no keypad, and none of its
// definitions (Phase 168's Decision 8: SHOW KEY GOLD 7 after SET
// TERMINAL HCPY).
func (s *session) keyDefinition(name string) (string, bool) {
	if def, ok := s.keys[name]; ok {
		return def, true
	}

	if s.hardcopy() {
		return "", false
	}

	if name == sectKey {
		return s.sectDefinition(), true
	}

	def, ok := defaultKeys[name]

	return def, ok
}

// sectDefinition is SECT's preset: (nL)., n being 16 lines at a page of
// 24 and scaled with the terminal's page (Phase 169's Decision 12), not
// with SET LINES.
func (s *session) sectDefinition() string {
	_, rows := s.term.Size()
	if rows <= 2 {
		rows = 24
	}

	return "(" + strconv.Itoa(16*(rows-2)/22) + "L)."
}

// defineCommand is DEFINE KEY key AS "definition" and DEFINE MACRO name
// (K01). A key's definition is kept for SHOW KEY and the keypad, every
// key the manual says can't be defined included (testdata/edt170's K02:
// CONTROL C, Y, and the rest were each taken and shown). DEFINE MACRO,
// until Phase 171 gives macros, only checks its name.
func (s *session) defineCommand(sc *scanner) (bool, *cmdError) {
	sc.blanks()
	at := sc.pos

	w := sc.word()

	switch {
	case w != "" && abbreviates(w, "KEY", 1):
		return false, s.defineKey(sc)
	case w != "" && abbreviates(w, "MACRO", 1):
		sc.blanks()

		if _, err := bufferName(sc); err != nil {
			return false, err
		}

		return false, sc.expectEnd()
	}

	return false, &cmdError{msg: errDefine, pos: at}
}

// defineKey is DEFINE KEY's key, AS, and quoted definition.
func (s *session) defineKey(sc *scanner) *cmdError {
	name, ok := keyName(sc)

	sc.blanks()

	if !ok {
		return &cmdError{msg: errNotDefinable, pos: sc.pos}
	}

	if w := peekWord(sc); w != "AS" {
		return &cmdError{msg: errAS, pos: sc.pos}
	}

	sc.word()

	def, err := settingString(sc)
	if err != nil {
		return err
	}

	if err := sc.expectEnd(); err != nil {
		return err
	}

	s.setKey(name, def)

	return nil
}

// setKey keeps def as the key name's definition.
func (s *session) setKey(name, def string) {
	if s.keys == nil {
		s.keys = map[string]string{}
	}

	s.keys[name] = def
}
