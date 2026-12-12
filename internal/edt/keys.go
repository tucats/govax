package edt

import (
	"strconv"
	"strings"
)

// This file is DEFINE KEY and SHOW KEY in line mode (testdata/edt167b's
// G01 and K01): the definitions are kept, for the keypad mode (Phase 170)
// to use, and shown.

// The messages of DEFINE and SHOW KEY.
const (
	errNotDefinable = "That key is not definable"
	errAS           = "'AS' required"
	errDefine       = "MACRO or KEY required"
	msgNoDefinition = "No definition"
)

// defaultKeys are the definitions SHOW KEY was seen to give at a
// session's start (G01) and the manual's SHOW KEY examples give; Phase
// 170 has the whole table.
var defaultKeys = map[string]string{
	"7":           "PAGETOP.",
	"GOLD 7":      "EXT ?'Command: '.",
	"16":          "SEL.",
	"GOLD 16":     "RESET",
	"21":          ".",
	"CONTROL A":   "TC.",
	"CONTROL U":   "DBL.",
	"DELETE":      "D-C.",
	"FUNCTION 24": "BL.",
}

// The most a keypad key's number and a FUNCTION key's number may be
// (the manual's SHOW KEY: keypad keys from 0 to 21, FUNCTION 1 to 99;
// K01's key 22 is "That key is not definable").
const (
	maxKeypadKey   = 21
	maxFunctionKey = 99
)

// keyName reads a key as DEFINE KEY and SHOW KEY name it: a keypad key's
// number, CONTROL and a letter, DELETE, or FUNCTION and a number, any of
// them after GOLD, or GOLD and a character. It returns the key's name as
// the definitions are kept, and false if what it read is no definable
// key, the scanner after it.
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

			if !isLetter(sc.peek()) {
				return "", false
			}

			letter := strings.ToUpper(sc.text[sc.pos : sc.pos+1])
			sc.pos++

			return gold + "CONTROL " + letter, true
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
	case gold != "" && c > ' ' && c != ';':
		sc.pos++

		return gold + string(c), true
	}

	return "", false
}

// peekWord is the word at the scanner, in capitals, without reading it.
func peekWord(sc *scanner) string {
	save := sc.pos
	w := sc.word()
	sc.pos = save

	return w
}

// showKey is SHOW KEY key: its definition, or "No definition"; no key,
// or one that can't be defined, is "That key is not definable" after it.
func (s *session) showKey(sc *scanner) (string, *cmdError) {
	name, ok := keyName(sc)

	sc.blanks()

	if !ok {
		return "", &cmdError{msg: errNotDefinable, pos: sc.pos}
	}

	if def, ok := s.keys[name]; ok {
		return s.symbols(def, 0), nil
	}

	// A hardcopy terminal has no keypad, and none of its definitions
	// (Decision 8: SHOW KEY GOLD 7 after SET TERMINAL HCPY).
	if def, ok := defaultKeys[name]; ok && !s.hardcopy() {
		return def, nil
	}

	return msgNoDefinition, nil
}

// defineCommand is DEFINE KEY key AS "definition" and DEFINE MACRO name
// (K01). A key's definition is kept for SHOW KEY and the keypad; CONTROL
// C and CONTROL Y are taken and forgotten, as they can't be redefined
// (unconfirmed: what SHOW KEY then gives for them). DEFINE MACRO, until
// Phase 171 gives macros, only checks its name.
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

	if name == "CONTROL C" || name == "CONTROL Y" {
		return nil
	}

	if s.keys == nil {
		s.keys = map[string]string{}
	}

	s.keys[name] = def

	return nil
}
