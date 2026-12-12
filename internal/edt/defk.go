package edt

import "strings"

// This file is DEFK on the screen, Ctrl/K's definition of a key
// (docs/planning/PHASE-170 - EDT keypad mode.md, Decision 10; testdata/
// edt170's K03 and K04).
//
//   - "Press the key you wish to define" on the command row in reverse
//     video, the cursor after it. A key read: a keypad key, an arrow, a
//     control key, DELETE, or GOLD (a key whose definition is GOLD) and
//     any of those or a character. A character alone, or GOLD and a digit
//     (a count's start), is "That key is not definable", the prompt left
//     on its row; Ctrl/U cancels.
//   - "Now enter the definition terminated by ENTER" in its place, the
//     definition typed echoed on the message row in reverse video, the
//     cursor going there with the first key typed. A character goes in as
//     itself, a control key as its character (shown ^ and its letter:
//     Ctrl/Z's ^Z, RETURN's ^M); DELETE erases the last character; a
//     keypad key or arrow puts in its definition without its period
//     (WORD's W, then DEL L's D+NL, making WD+NL); RESET (GOLD SELECT)
//     empties the definition so far. ENTER ends it and the key has it;
//     Ctrl/U cancels.
//   - After either, the command and message rows are cleared.
//
// In hardcopy change mode DEFK reads its key as Phase 168 had it
// (defkVerb).

// msgEnterDefinition is DEFK's second request.
const msgEnterDefinition = "Now enter the definition terminated by ENTER"

// defkEnd is how one of DEFK's reads on the screen ended.
type defkEnd int

const (
	defkDone defkEnd = iota
	defkCancelled
	defkNotDefinable
	defkStopped
)

// defkScreen is DEFK on the screen. A key that can't be defined is its
// error, the request left on the command row (errRow).
func (s *session) defkScreen() *nkError {
	name, how := s.readKeyToDefine()

	switch how {
	case defkNotDefinable:
		s.scr.errRow = msgPressKey

		return &nkError{errNotDefinable}
	case defkCancelled, defkStopped:
		return nil
	}

	def, how := s.readDefinition()
	if how == defkDone {
		s.setKey(name, def)
	}

	return nil
}

// isGold reports whether a key's definition is GOLD (PF1's, or a key
// DEFINE KEY made GOLD: edt170d's E01).
func (s *session) isGold(name string) bool {
	def, ok := s.keyDefinition(name)

	return ok && def == defGold
}

// readKeyToDefine reads the key DEFK defines, by EDT's name for it.
func (s *session) readKeyToDefine() (string, defkEnd) {
	sc := s.scr
	gold := false

	sc.draw(screenText{cmd: msgPressKey, atCommand: true}, false)

	for {
		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return "", defkStopped
		case InputCancelled:
			return "", defkCancelled
		case InputResumed:
			continue
		}

		k := decodeKey(in.Text)

		switch {
		case k.name == "CONTROL U":
			return "", defkCancelled
		case !gold && s.isGold(k.name):
			// GOLD shifts the key after it (GOLD GOLD is still GOLD).
			gold = true

			continue
		case gold && k.typed && isDigit(k.char):
			// GOLD and a digit begins a count, so it is no key (K03's
			// GOLD 5); GOLD minus is the key GOLD - (unconfirmed why).
			return "", defkNotDefinable
		case gold:
			return goldName(k), defkDone
		case k.typed || k.name == "":
			// A character alone (K03's x), or a sequence that is no key.
			return "", defkNotDefinable
		}

		return k.name, defkDone
	}
}

// readDefinition reads DEFK's definition, to ENTER.
func (s *session) readDefinition() (string, defkEnd) {
	sc := s.scr

	var def strings.Builder

	typing, gold := false, false

	for {
		sc.draw(screenText{cmd: msgEnterDefinition, msg: shownKeys(def.String()), atCommand: !typing, atMessage: typing}, false)

		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return "", defkStopped
		case InputCancelled:
			return "", defkCancelled
		case InputResumed:
			continue
		}

		typing = true
		k := decodeKey(in.Text)

		switch {
		case k.name == "21" && !gold:
			return def.String(), defkDone
		case k.name == "CONTROL U":
			return "", defkCancelled
		case k.name == "DELETE" && !gold:
			text := def.String()
			def.Reset()

			if text != "" {
				def.WriteString(text[:len(text)-1])
			}
		case k.keypad:
			name := k.name
			if gold {
				name = goldName(k)
			}

			gold = false

			d, ok := s.keyDefinition(name)

			switch {
			case !ok:
			case d == defGold:
				gold = true
			case d == defReset:
				def.Reset()
			default:
				def.WriteString(strings.TrimSuffix(d, "."))
			}
		case len(in.Text) == 1:
			gold = false

			def.WriteByte(in.Text[0])
		}
	}
}
