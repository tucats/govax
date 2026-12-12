package edt

import "strings"

// This file is EDIT/EDT/RECOVER (docs/planning/PHASE-171 - EDT startup
// macros journal help.md, Decision 7): a lost session's journal
// (journal.go) replayed, so that its work is done again, then the session
// going on at the terminal, journaling into the same file. What
// testdata/edt171b's R01 to R08 showed:
//
//   - The journal is opened first. One that isn't there is EDT's OPENIN
//     (R03: "%EDT-F-OPENIN, error opening ...J01.JOU; as input" and RMS's
//     reason), and EDT ends.
//   - The startup file runs again (R07: its INSERT made again), unless
//     /NOCOMMAND; its records come after it.
//   - In line mode each record is written as it is read, as SET VERIFY
//     writes a startup file's lines, and done as a startup file's commands
//     are done: no current line after INSERT (R01), no SUBSTITUTE count
//     (R01, R08). The insert state's lines and its "^Z" are written as
//     read. There is no empty line at the end (as SET VERIFY writes one).
//   - A record that would end the session (QUIT/SAVE, which kept the
//     journal: R05) is written, then the empty line QUIT writes, and not
//     done: the session goes on.
//   - Then the start is shown (the current line) and the "*" prompt.
//   - On the screen (R06) the keys are read from the journal, the screen
//     drawn as they are done. When they are all read, EDT leaves the
//     screen and enters it again, drawn whole, and goes on there, reading
//     the terminal; no start is shown when the screen gives back to line
//     mode.
//   - The session journals into the same file, its records after the
//     ones replayed (R02); EXIT or QUIT deletes it. With /NOJOURNAL or
//     /READ_ONLY the journal is read and nothing written (R03).
//   - Nothing ties a journal to its input (R04, R08): its commands are done
//     on whatever text the input has now.

// Recoverer is a Journaler that can open a journal to replay it.
type Recoverer interface {
	Journaler

	// OpenJournal reads the journal named as CreateJournal names it, its
	// highest version, giving back its records and, if write, the journal
	// open to add records at its end. A journal it can't read is an
	// *OpenError (OPENIN), which ends EDT.
	OpenJournal(spec, input string, write bool) ([]string, Journal, error)
}

// replay is a journal's records being replayed: line mode takes a record
// whole, the screen key by key (keys is what is left of the record the
// screen is reading).
type replay struct {
	records []string
	next    int
	keys    string
}

// more reports whether anything is left to replay.
func (r *replay) more() bool { return r.keys != "" || r.next < len(r.records) }

// line is the next record whole, or the rest of one the screen was
// reading; false when there is none.
func (r *replay) line() (string, bool) {
	if r.keys != "" {
		text := r.keys
		r.keys = ""

		return text, true
	}

	if r.next >= len(r.records) {
		return "", false
	}

	r.next++

	return r.records[r.next-1], true
}

// key is the next key: the records are one stream of keys, an escape
// sequence cut between two records joined again, an empty record passed
// over. False when there are none left.
func (r *replay) key() (string, bool) {
	for r.keys == "" {
		if r.next >= len(r.records) {
			return "", false
		}

		r.keys = r.records[r.next]
		r.next++
	}

	for !escapeComplete(r.keys) && r.next < len(r.records) {
		r.keys += r.records[r.next]
		r.next++
	}

	n := keyLength(r.keys)
	if !escapeComplete(r.keys) {
		n = len(r.keys)
	}

	key := r.keys[:n]
	r.keys = r.keys[n:]

	return key, true
}

// escapeComplete reports whether text's first key is whole: an escape
// sequence (ESC [ or ESC O, its parameters, and its final character) has
// its final character. Any other key is one byte, whole.
func escapeComplete(text string) bool {
	if text == "" || text[0] != 0x1B {
		return true
	}

	if len(text) < 2 {
		return false
	}

	if text[1] != '[' && text[1] != 'O' {
		return true
	}

	for i := 2; i < len(text); i++ {
		if c := text[i]; c >= 0x40 && c <= 0x7E {
			return true
		}
	}

	return false
}

// openRecovery opens the journal to replay, as /RECOVER asks. A journal
// that can't be read ends EDT, its message shown, with its status; ok is
// false then.
func (s *session) openRecovery() (status uint32, ok bool) {
	r, isR := s.files.(Recoverer)
	if !isR || s.input == nil {
		return 0, true
	}

	write := !s.opts.Journal.Negated && !s.opts.ReadOnly

	records, journal, err := r.OpenJournal(s.opts.Journal.Spec, s.input.Name, write)
	if err != nil {
		if oe, isOE := err.(*OpenError); isOE {
			s.write(oe.Text + "\n")

			return oe.Status, false
		}

		s.write(err.Error() + "\n")

		return StatusEditorAborted, false
	}

	s.journal = journal
	s.replay = &replay{records: records}

	return 0, true
}

// replayJournal does the journal's records (the file's comment), after
// the startup file. It reports whether the session ended meanwhile: the
// screen, gone on at the terminal, ended it.
func (s *session) replayJournal() bool {
	for s.replay != nil && s.replay.more() {
		in := s.read("")
		if in.Kind != InputLine {
			continue
		}

		if endsSession(in.Text) {
			// Written (as read), then QUIT's empty line; not done (R05).
			s.write("\n")

			continue
		}

		if s.commandLine(in.Text) {
			return true
		}
	}

	return false
}

// endReplay ends the replay, its records all read: the terminal is read
// from here on. On the screen, EDT leaves it and enters it again, drawn
// whole (R06).
func (s *session) endReplay() {
	if s.replay == nil {
		return
	}

	s.replayScreened = s.onScreen()
	s.replay = nil

	if !s.onScreen() {
		return
	}

	sc := s.scr
	sc.draw(screenText{}, false)

	if s.set.Keypad {
		sc.write("\x1b>")
	}

	sc.write(sc.regionSequence(0) + csi("m") + at(sc.rows-1, 0) + "\n")
	sc.enter(s.set.Keypad)
	sc.draw(screenText{}, false)
}

// readReplay is a line read while the journal is replayed: its next
// record, written as read; "^Z" is the insert state's Ctrl/Z, the
// input's end. ok is false when no record is left, and the replay has
// ended.
func (s *session) readReplay() (Input, bool) {
	text, ok := s.replay.line()
	if !ok {
		s.endReplay()

		return Input{}, false
	}

	s.write(text + "\n")
	s.noteRead(text)

	if text == journalCtrlZ {
		return Input{Kind: InputEnd}, true
	}

	return Input{Kind: InputLine, Text: text}, true
}

// replayKey is a key read while the journal is replayed; ok is false
// when no key is left, and the replay has ended.
func (s *session) replayKey() (Input, bool) {
	key, ok := s.replay.key()
	if !ok {
		s.endReplay()

		return Input{}, false
	}

	return Input{Kind: InputLine, Text: key}, true
}

// endsSession reports whether a line-mode record is EXIT or QUIT, which
// would end the session.
func endsSession(text string) bool {
	sc := &scanner{text: text}
	sc.blanks()

	w := strings.ToUpper(sc.word())

	return abbreviates(w, "EXIT", 2) || abbreviates(w, "QUIT", 4)
}
