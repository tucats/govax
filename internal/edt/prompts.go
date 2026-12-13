package edt

import "strings"

// This file is a definition's prompts in keypad mode (docs/planning/
// PHASE-170 - EDT keypad mode.md, Decision 6): `?'text'` in a key's
// definition asks for text on the command row and puts the answer in the
// prompt's place, before any of the definition runs. FIND's "Search for:"
// (GOLD FNDNXT, `^@?'Search for: '^@.`) and COMMAND's "Command:" (GOLD
// PAGE, `EXT ?'Command: '.`) are such prompts (edt170b's F01 and P01),
// and so are the ones DEFINE KEY gives (edt170d's E01, K03).
//
//   - The prompt's text is on the command row in reverse video, after any
//     earlier prompt's answer on that row (E01's GOLD S, "Find: line
//     Substitute: "); the answer is echoed after it, a control character
//     as ^ and its letter (RETURN's ^M), the cursor after it.
//   - DELETE erases the answer's last character; Ctrl/U cancels the key,
//     the command and message rows cleared. Ctrl/C cancels it too, and
//     the next key typed is thrown away with "Aborted by CTRL/C"
//     (testdata/edt172's P05).
//   - ENTER ends the answer. So does any other keypad key or arrow, which
//     is then not done; a key whose definition is ADV or BACK (ADVANCE
//     and BACKUP, keys 4 and 5) sets the direction first, so FIND's
//     search goes that way (F01; unconfirmed for a key DEFINE KEY made
//     ADV, which E01 couldn't show).

// promptEnd is how the answers to a definition's prompts ended.
type promptEnd int

const (
	// promptAnswered: every prompt answered, the definition to run.
	promptAnswered promptEnd = iota

	// promptCancelled: Ctrl/U (or Ctrl/C) cancelled the key.
	promptCancelled

	// promptStopped: the read ended EDT (the input's end).
	promptStopped

	// promptAborted: a Ctrl/C, then the next key, which it took
	// (testdata/edt172's P05): "Aborted by CTRL/C".
	promptAborted
)

// promptAt finds the first prompt in def: `?` and a quoted text (either
// quote). It gives the index of the `?`, the text, and the index after
// its closing quote; ok is false when there is none. A prompt with no
// closing quote takes the text to def's end.
func promptAt(def string) (start int, text string, end int, ok bool) {
	for i := 0; i+1 < len(def); i++ {
		if def[i] != '?' || def[i+1] != '\'' && def[i+1] != '"' {
			continue
		}

		q := def[i+1]

		closing := strings.IndexByte(def[i+2:], q)
		if closing < 0 {
			return i, def[i+2:], len(def), true
		}

		return i, def[i+2 : i+2+closing], i + 2 + closing + 1, true
	}

	return 0, "", 0, false
}

// hasPrompt reports whether def asks for anything.
func hasPrompt(def string) bool {
	_, _, _, ok := promptAt(def)

	return ok
}

// askPrompts asks def's prompts in turn. It gives def with each answer
// in its prompt's place, the command row's text (the prompts and their
// answers, as shown), and how the answers ended. Under promptAnswered a
// key ending the last answer with ADV or BACK has put that word before
// the line, setting the direction before the definition runs.
func (s *session) askPrompts(def string) (line, row string, how promptEnd) {
	var out strings.Builder

	rest := def
	dir := ""

	for {
		start, text, end, ok := promptAt(rest)
		if !ok {
			out.WriteString(rest)

			break
		}

		out.WriteString(rest[:start])
		row += text

		answer, ended, how := s.readAnswer(row)
		if how != promptAnswered {
			return "", row, how
		}

		out.WriteString(answer)
		row += shownKeys(answer)
		rest = rest[end:]

		if ended != "" {
			// A key other than ENTER ended the answer: its ADV or BACK
			// sets the direction. Any prompts after it are still asked
			// (unconfirmed).
			if def, ok := s.keyDefinition(ended); ok {
				switch strings.TrimSuffix(def, ".") {
				case "ADV", "BACK":
					dir = strings.TrimSuffix(def, ".") + " "
				}
			}
		}
	}

	return dir + out.String(), row, promptAnswered
}

// abortAnswer reads the key that ends an answer a Ctrl/C cut short,
// which is thrown away.
func (s *session) abortAnswer() promptEnd {
	for {
		switch in := s.screenKey(); in.Kind {
		case InputStopped, InputEnd:
			return promptStopped
		case InputResumed, InputCancelled:
			continue
		default:
			return promptAborted
		}
	}
}

// readAnswer reads a prompt's answer on the command row, row being the
// row's text before it (the prompt's own text last). It gives the
// answer, the name of the keypad key or arrow that ended it ("" for
// ENTER), and how it ended.
func (s *session) readAnswer(row string) (answer, ended string, how promptEnd) {
	sc := s.scr

	var typed []byte

	// Auto-repeat goes back on while the answer is typed (P01's
	// COMMAND), as a keypad key's work turned it off.
	repeat := s.set.AutoRepeat

	for {
		sc.draw(screenText{cmd: row + shownKeys(string(typed)), atCommand: true}, false)

		if repeat {
			sc.write(autoRepeatOn)

			repeat = false
		}

		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return "", "", promptStopped
		case InputCancelled:
			// Ctrl/C cancels the key, and the next key typed is taken
			// by it: not put in the answer or the text, but answered
			// with "Aborted by CTRL/C" (P05's SPACE after Ctrl/C at
			// "Search for:"; for a keypad key next, unconfirmed).
			return "", "", s.abortAnswer()
		case InputResumed:
			continue
		}

		k := decodeKey(in.Text)

		switch {
		case k.name == "21":
			return string(typed), "", promptAnswered
		case k.keypad:
			// Any other keypad key or arrow ends the answer and is not
			// done (F01's DOWN, E01's GOLD on DEL L).
			return string(typed), k.name, promptAnswered
		case k.name == "DELETE":
			if len(typed) > 0 {
				typed = typed[:len(typed)-1]
			}
		case k.name == "CONTROL U":
			return "", "", promptCancelled
		case len(in.Text) == 1:
			// A character, or a control key as its character (F01's
			// RETURN, E01's Ctrl/N).
			typed = append(typed, in.Text[0])
		}
	}
}
