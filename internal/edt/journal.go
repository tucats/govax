package edt

// This file is EDT's journal (docs/planning/PHASE-171 - EDT startup macros
// journal help.md, Decision 6): a record of everything typed in a
// session, so that EDIT/EDT/RECOVER can do it all again after the session
// was lost (a hang-up, Ctrl/Y and another command, STOP).
//
// The journal is VMS's own form, as testdata/edt171b's J05 and R06 showed
// it: a sequential file of variable-length records (RFM=VAR, RAT=CR,
// MRS=255) holding what EDT read, as typed:
//
//   - A line read at the "*" prompt, in the insert state, or as an answer
//     to /QUERY is one record, its text. RETURN alone is an empty record,
//     and a read Ctrl/C cancelled or Ctrl/Y interrupted is one too, as
//     EDT takes it as an empty line. The Ctrl/Z that ends the insert
//     state is the two characters "^Z"; one at the "*" prompt is not
//     written (three of them left only what came before).
//   - On the screen, the keys are written as their bytes, an escape
//     sequence raw (ESC [ B for DOWN). VMS's EDT gathers them into records
//     of 20 bytes and holds back what doesn't fill one, so that the last
//     keys before a loss weren't in its journal (R06's UP). govax writes
//     each key read as a record of its own as it is read, so nothing is
//     lost; its records' lengths are govax's (unconfirmed by nature). A
//     reader of the journal joins them back into one stream of keys.
//   - Nothing a startup file or a macro gives is written: they are read
//     again when the journal is replayed (R07).
//
// The journal is made when the session starts, after the input is read
// and before the startup file runs (C17's missing /COMMAND file left one
// behind): the input's name with the type .JOU, in the default directory
// whatever the input's (J03), or what /JOURNAL=file names, what it leaves
// out taken from that; a new version each time (J04). EXIT and QUIT
// delete the session's own version; EXIT/SAVE, QUIT/SAVE, three Ctrl/Z,
// a missing /COMMAND file, and a session lost keep it (J02, C17).
// /NOJOURNAL and /READ_ONLY make none; /NOOUTPUT does (J04).

// Journaler is a FileSystem that keeps journals. A FileSystem that isn't
// one writes none, as with /NOJOURNAL.
type Journaler interface {
	// CreateJournal makes a session's journal, empty: spec, /JOURNAL's
	// file ("" for none), what it leaves out taken from the input's name,
	// input, with the type .JOU in the default directory. A journal that
	// can't be made is an *OpenError, which ends EDT.
	CreateJournal(spec, input string) (Journal, error)
}

// Journal is a journal open to write, as the Journaler made it.
type Journal interface {
	// Append writes record at the journal's end, where a reader sees it
	// at once: the session may be lost before its next write.
	Append(record []byte) error

	// Close closes the journal, keeping it.
	Close() error

	// Delete closes the journal and deletes it: the version this session
	// made, not older ones.
	Delete() error
}

// journalCtrlZ is the record for the Ctrl/Z that ends the insert state.
const journalCtrlZ = "^Z"

// openJournal makes the session's journal, unless /NOJOURNAL or
// /READ_ONLY says not to, or the FileSystem keeps none. A journal that
// can't be made ends EDT, its message shown, with its status; ok is false
// then.
func (s *session) openJournal() (status uint32, ok bool) {
	j, isJ := s.files.(Journaler)
	if !isJ || s.input == nil || s.opts.Journal.Negated || s.opts.ReadOnly {
		return 0, true
	}

	journal, err := j.CreateJournal(s.opts.Journal.Spec, s.input.Name)
	if err != nil {
		if oe, isOE := err.(*OpenError); isOE {
			s.write(oe.Text + "\n")

			return oe.Status, false
		}

		s.write(err.Error() + "\n")

		return StatusEditorAborted, false
	}

	s.journal = journal

	return 0, true
}

// closeJournal ends the session's journal as it ends: deleted if EXIT or
// QUIT without /SAVE ended it, kept otherwise.
func (s *session) closeJournal() {
	if s.journal == nil {
		return
	}

	if s.dropJournal {
		_ = s.journal.Delete()
	} else {
		_ = s.journal.Close()
	}

	s.journal = nil
}

// journalRecord writes one record to the journal, if there is one. A
// write that fails is not said: the session goes on (unconfirmed).
func (s *session) journalRecord(text string) {
	if s.journal == nil {
		return
	}

	_ = s.journal.Append([]byte(text))
}

// journalLine writes a line EDT read from the terminal, as EDT takes it:
// its text, or an empty line for a read Ctrl/C cancelled or Ctrl/Y
// interrupted. The input's end is the caller's to write (journalEnd), as
// only the insert state's is.
func (s *session) journalLine(in Input) {
	switch in.Kind {
	case InputLine:
		s.journalRecord(in.Text)
	case InputCancelled, InputResumed:
		s.journalRecord("")
	}
}

// journalEnd writes the Ctrl/Z that ended the insert state, when it was
// typed rather than a startup file's or a macro's end, or a replayed
// journal's "^Z".
func (s *session) journalEnd() {
	if !s.fromSource() {
		s.journalRecord(journalCtrlZ)
	}
}

// journalKey writes a key read on the screen, its bytes.
func (s *session) journalKey(in Input) {
	if in.Kind == InputLine && s.src == nil {
		s.journalRecord(in.Text)
	}
}

// hasQualifier reports whether quals has the qualifier name.
func hasQualifier(quals []qualifier, name string) bool {
	for _, q := range quals {
		if q.name == name {
			return true
		}
	}

	return false
}
