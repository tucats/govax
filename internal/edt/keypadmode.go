package edt

import (
	"strconv"
	"strings"
)

// This file is keypad mode on the screen (docs/planning/PHASE-170 - EDT
// keypad mode.md, Decisions 1 and 3 to 5): CHANGE at a VT100 under SET
// KEYPAD, the default, from testdata/edt170's cases.
//
//   - Each key is read, decoded to EDT's key (keypad.go), and its
//     definition (keys.go), a nokeypad command string, run by the engine
//     as a command line typed in nokeypad mode is (screenLine): EXT's
//     output, errors, and the ways out are nokeypad mode's.
//   - A character typed goes in at the cursor, SET WRAP breaking the line
//     as it goes past the wrap column (wrapTyped).
//   - GOLD shifts the next key to its GOLD form; after GOLD, digits and a
//     minus are a count, shown on the message row and put before the next
//     key's definition (keyCount). A definition with no period waits, the
//     next key's put after it. RESET ends the select range, a waiting
//     definition, and a count.
//   - The next key clears the command and message rows.
//   - A keypad key's or an arrow's work is drawn between auto-repeat off
//     and on (ESC [?8l, ESC [?8h), under SET AUTOREPEAT.

// kpState is keypad mode's state between keys.
type kpState struct {
	// gold says GOLD was pressed: the next key is its GOLD form.
	gold bool

	// counting says a count is being typed after GOLD, count its text as
	// typed ("12", "-", "-3").
	counting bool
	count    string

	// pending is a definition with no period, waiting for the next key's.
	pending string
}

// The keypad words a definition may be alone: GOLD and RESET (K01).
const (
	defGold  = "GOLD"
	defReset = "RESET"
)

// Auto-repeat off and on (the VT100's DECARM), around a keypad key's work
// (edt169's K01, edt170's every keypad key).
const (
	autoRepeatOff = "\x1b[?8l"
	autoRepeatOn  = "\x1b[?8h"
)

// keypadLoop is keypad mode's loop: a key read and done at a time, until
// a key ends the loop. text and bell are what the rows show, and whether
// to ring, as it begins.
func (s *session) keypadLoop(text screenText, bell bool) screenEnd {
	sc := s.scr
	s.kp = kpState{}
	cancelled := false

	for {
		sc.draw(text, bell)

		in := s.screenKey()

		switch in.Kind {
		case InputStopped, InputEnd:
			return screenEnded
		case InputCancelled:
			cancelled, sc.cancelled = true, true

			continue
		case InputResumed:
			continue
		}

		// After a Ctrl/C, the next key is thrown away, and EDT draws the
		// screen again and rings (Z01, as nokeypad mode: Phase 169's
		// Decision 14).
		if cancelled {
			cancelled = false
			sc.forget()
			text, bell = screenText{msg: msgIgnored}, !s.set.Quiet

			continue
		}

		k := decodeKey(in.Text)
		repeat := k.keypad && s.set.AutoRepeat

		if repeat {
			sc.write(autoRepeatOff)
		}

		var leave changeLeave

		text, bell, leave = s.keypadKey(k)

		if leave != changeStay {
			return s.screenLeave(text, leave)
		}

		if !s.set.Keypad {
			return screenSwitched
		}

		if repeat {
			// The key's work drawn, auto-repeat goes back on; the loop's
			// next draw changes nothing.
			sc.draw(text, bell)
			sc.write(autoRepeatOn)

			bell = false
		}
	}
}

// keypadKey does a key: a count's digit, GOLD, a character typed, or the
// key's definition. It gives what the rows show after it, whether to
// ring, and how it ended the loop.
func (s *session) keypadKey(k keyPress) (screenText, bool, changeLeave) {
	kp := &s.kp

	if kp.counting {
		switch {
		case k.typed && isDigit(k.char):
			kp.count += string(k.char)

			return s.countText(), false, changeStay
		case k.name == "DELETE":
			if kp.count != "" {
				kp.count = kp.count[:len(kp.count)-1]
			}

			return s.countText(), false, changeStay
		case k.name == "CONTROL U":
			// Ctrl/U cancels the count (G01) and does nothing else.
			s.kp = kpState{pending: kp.pending}

			return screenText{}, false, changeStay
		}
	}

	if kp.gold && k.typed && (isDigit(k.char) || k.char == '-' && !kp.counting) {
		if !s.set.Repeat {
			// Under SET NOREPEAT, GOLD and a digit is a bell, the digit
			// lost (G01).
			kp.gold = false

			return screenText{}, !s.set.Quiet, changeStay
		}

		kp.gold, kp.counting = false, true
		kp.count += string(k.char)

		return s.countText(), false, changeStay
	}

	name := k.name
	if kp.gold {
		name = goldName(k)
	} else if k.typed {
		// A character typed while a definition waits for more runs the
		// definition first, then goes in (testdata/edt172's P06: "+L"
		// waiting, then x, put x at the next line's start).
		if line := kp.pending; line != "" {
			kp.pending = ""

			if text, bell, leave := s.screenLine(line, ""); leave != changeStay || text.msg != "" {
				return text, bell, leave
			}
		}

		return s.typeCharacter(k.char)
	}

	kp.gold = false

	def, ok := s.keyDefinition(name)
	if !ok && name == "CONTROL X" {
		// Ctrl/X did what Ctrl/U does (D01): VMS's driver takes it as
		// Ctrl/U at a read (unconfirmed for a defined CONTROL X).
		def, ok = s.keyDefinition("CONTROL U")
	}

	if !ok {
		// A key with no definition does nothing, GOLD's form too (Z01);
		// a count before it is dropped.
		s.endCount()

		return screenText{}, false, changeStay
	}

	switch def {
	case defGold:
		kp.gold = true

		return s.countText(), false, changeStay
	case defReset:
		s.nk.selOK = false
		s.kp = kpState{}

		return screenText{}, false, changeStay
	}

	cmd := kp.pending + kp.count + def
	s.endCount()

	if !strings.HasSuffix(cmd, ".") {
		kp.pending = cmd

		return screenText{}, false, changeStay
	}

	kp.pending = ""
	line, shown := strings.TrimSuffix(cmd, "."), ""

	if hasPrompt(line) {
		// The prompts are asked before any of the line runs (K03's
		// Ctrl/F `W^M` then COMMAND: its answer read, then W run).
		var how promptEnd

		line, shown, how = s.askPrompts(line)

		switch how {
		case promptStopped:
			return screenText{}, false, changeEnded
		case promptCancelled:
			return screenText{}, false, changeStay
		case promptAborted:
			return screenText{msg: errAborted}, !s.set.Quiet, changeStay
		}
	}

	return s.screenLine(line, shown)
}

// countText is the count being typed, on the message row in reverse
// video from its first column, the cursor after it (G01).
func (s *session) countText() screenText {
	if !s.kp.counting {
		return screenText{}
	}

	return screenText{msg: s.kp.count, atMessage: true}
}

// endCount forgets the count.
func (s *session) endCount() {
	s.kp.counting, s.kp.count = false, ""
}

// typeCharacter puts a character typed in at the cursor, a count's worth
// of it (G01's GOLD 60 ., GOLD 4 ab: the count is for the first
// character), SET WRAP breaking the line as it goes past the wrap column
// (wrapTyped).
func (s *session) typeCharacter(c byte) (screenText, bool, changeLeave) {
	n := 1

	if s.kp.counting {
		v, err := strconv.Atoi(s.kp.count)
		if err != nil || v < 0 {
			v = 1
		}

		s.endCount()

		if v > maxCount {
			return screenText{msg: nkErrNumeric}, !s.set.Quiet, changeStay
		}

		n = v
	}

	sc := s.scr
	sc.noteCursor()

	for range n {
		_ = s.insertText(string([]byte{c}))
		s.wrapTyped()
	}

	sc.settle()

	return screenText{}, false, changeStay
}

// wrapTyped is SET WRAP as a character is typed in keypad mode (I02): if
// the character went in past the wrap column, the line is broken after
// the last blank before the cursor (the blank kept on the first line),
// the text after it going to a new line with the cursor. With no blank
// before the cursor, nothing breaks. Nokeypad mode breaks once, at an
// insert's end (wrapInsert).
func (s *session) wrapTyped() {
	if s.set.Wrap == noWrap {
		return
	}

	w, p := s.cursor()

	t, ok := w.text(p.line)
	if !ok {
		return
	}

	before := t[:min(p.col, len(t))]
	if len(s.symbols(before, 0)) <= s.set.Wrap {
		return
	}

	blank := strings.LastIndexByte(before, ' ')
	if blank < 0 {
		return
	}

	at := blank + 1
	w.insertSplit(pos{p.line, at}, []string{"", ""})
	s.placeCursor(w, pos{p.line + 1, p.col - at})
}
