package rms

import (
	"bytes"
	"fmt"
	"io"

	"github.com/tucats/govax/internal/isam"
	"github.com/tucats/govax/internal/security"

	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	odsrms "github.com/tucats/ods2/rms"
	"github.com/tucats/ods2/volume"
)

// This file implements docs/planning/PHASE-23 - Files-11 console cmds.md
// subtask 8: TYPE, the operator-
// console command that writes one file's content to the console as text.
// Its behavioral reference is the sibling ods2 module's own cmd/ods2/
// internal/session/type.go (read-only, per this phase's own "behavioral
// spec, not code to link against" framing -- see
// docs/planning/PHASE-23 - Files-11 console cmds.md's "Why this phase looks
// different from most others"); Session.Type below follows that file's shape
// closely (the same "exactly one match required" rule, the same
// default-to-highest-version behavior) without being a literal port. The actual
// record-to-text rendering it calls into (writeRecords) lives in records.go,
// shared with subtask 10's own COPY.

// AmbiguousError reports that specText's name/type pattern matched more
// than one file on its resolved volume -- TYPE's own refusal to guess which
// one was meant, matching ods2's own cmdType, which parses its argument
// with no wildcard-expanding behavior of its own at all. Given its own type
// (matching NotMountedError/NotFoundError's own reasoning elsewhere in this
// package), the console layer can report this as a distinct VMS status
// (CLI_AMBIGUOUS, the same status internal/dcl's own verb/qualifier
// ambiguity already uses) rather than lumping it in with an ordinary
// malformed file specification.
//
// Verb names the command refusing, for the message; without one, the
// message just says wildcards aren't allowed (ReadRecordFile's case).
type AmbiguousError struct {
	Spec  string
	Count int
	Verb  string
}

func (e *AmbiguousError) Error() string {
	if e.Verb == "" {
		return fmt.Sprintf("rms: %s is ambiguous (%d files match); wildcards aren't allowed here", e.Spec, e.Count)
	}

	return fmt.Sprintf("rms: %s is ambiguous (%d files match); %s does not support wildcards", e.Spec, e.Count, e.Verb)
}

// LockedError is a file TYPE couldn't open because another opener keeps
// readers out (RMS$_FLK): Name is its full specification.
type LockedError struct {
	Name string
}

func (e *LockedError) Error() string {
	return "rms: " + e.Name + ": file currently locked by another user"
}

// typeSharing is the FAB$B_SHR TYPE opens a file with: every operation,
// so that it types a file others are reading or writing if they let it
// (unconfirmed; VMS 7.3's TYPE of a file DCL's OPEN/WRITE had open was
// RMS$_FLK, testdata/dcl50's F9).
var typeSharing = shrGet | shrPut | shrUpd | shrDel

// Type renders one file's entire content as text (see records.go's
// writeRecords for exactly how each record format is turned into readable
// lines) and returns it as a single string for the console layer to print
// -- the same "rms computes, console prints" split Session.Directory/
// Session.DefaultString already established.
//
// A specification without a wildcard names one file: an empty or omitted
// version is the highest surviving version (filespec.Parse's own ordinary
// rule, the same default DIRECTORY relies on). One with a wildcard types
// every file it matches, each under a heading, as VMS 7.1's TYPE did
// (Phase 98); a name that still matches several files without one is an
// *AmbiguousError. A pattern matching nothing at all fails with a
// *NotFoundError, the same failure Session.Delete already reports this way.
func (s *Session) Type(specText string) (string, error) {
	return s.TypeSelected(specText, FileSelection{})
}

// TypeSelected is Type of the files sel selects among those specText
// matches (TYPE's file selection qualifiers). Nothing selected is the
// *NotFoundError of nothing found (unconfirmed: the phase's probe). With
// /CONFIRM (sel.Confirm), each file is asked about before it is typed,
// and each file's text is also passed to the Confirmer's Acted as it is
// read, so that it comes before the next question.
func (s *Session) TypeSelected(specText string, sel FileSelection) (string, error) {
	return s.TypeHeaded(specText, sel, false)
}

// TypeHeaded is TypeSelected with headed set for a list's second
// element or later: its file has the heading a wildcard's files have, as
// VMS 7.1's TYPE gave B1.TXT of "SEL$W:A1.TXT;1,B1.TXT;1" (testdata/
// sel139's T06), but not T.TXT of "T.TXT,NOSUCH.TXT" (msg157's F35).
func (s *Session) TypeHeaded(specText string, sel FileSelection, headed bool) (string, error) {
	// A file on a labeled tape is read through the tape ACP (tapetype.go).
	if n, ok := s.TapeNameOf(specText); ok {
		return s.typeTape(n, sel, headed)
	}

	var buf bytes.Buffer

	// A search list types the first file found (User's Manual §11.7).
	err := s.firstSpec(specText, func(vol *volume.Volume, r resolvedSpec) error {
		matches, err := s.globChecked(vol, r.Spec)
		if err != nil {
			return err
		}

		// An empty name or type is one: "A." is the file A. alone, not
		// A.*, which Glob would make of it (as F$SEARCH has it).
		matches = emptyPartsExact(matches, r.Spec)

		if matches, err = selectFound(vol, matches, sel, specText); err != nil {
			return err
		}

		// A wildcard types every file it matches, each under a heading
		// of its name between lines of one blank, as VMS 7.1's TYPE did
		// (testdata/bat98's TYPE BAT98$DISK:[BAT98LOG]BAT98R1.LOG;*):
		//
		//	 (a blank)
		//	DUA1:[BAT98LOG]BAT98R1.LOG;1
		//	 (a blank)
		if !hasWildcard(r.Spec) && !headed {
			if len(matches) > 1 {
				return &AmbiguousError{Spec: specText, Count: len(matches), Verb: "TYPE"}
			}

			if !sel.Confirm.Confirm("TYPE " + r.shownFile(matches[0])) {
				return nil
			}

			if err := s.typeMatch(&buf, vol, r, matches[0]); err != nil {
				return err
			}

			sel.Confirm.acted(buf.String())

			return nil
		}

		for _, m := range matches {
			if !sel.Confirm.Confirm("TYPE " + r.shownFile(m)) {
				continue
			}

			start := buf.Len()

			fmt.Fprintf(&buf, " \n%s\n \n", r.shownFile(m))

			if err := s.typeMatch(&buf, vol, r, m); err != nil {
				return err
			}

			sel.Confirm.acted(buf.String()[start:])
		}

		return nil
	})
	if err != nil {
		return "", fmt.Errorf("type: %w", err)
	}

	return buf.String(), nil
}

// emptyPartsExact is matches without those whose name or type isn't
// empty where spec's is: Glob reads an empty name or type as "*", RMS as
// itself.
func emptyPartsExact(matches []filespec.Match, spec filespec.Spec) []filespec.Match {
	kept := matches[:0:0]

	for _, m := range matches {
		if (spec.Name == "" && m.Name != "") || (spec.Type == "" && m.Type != "") {
			continue
		}

		kept = append(kept, m)
	}

	return kept
}

// typeMatch writes the file m's records to buf as TYPE shows them.
func (s *Session) typeMatch(buf *bytes.Buffer, vol *volume.Volume, r resolvedSpec, m filespec.Match) error {
	// TYPE is one of the file's openers while it reads (readhold.go): a
	// file another opener keeps readers out of is RMS$_FLK.
	hold, err := s.holdToRead(r.Spec.Device, m, typeSharing, r.shownFile(m))
	if err != nil {
		return err
	}

	defer releaseRead(hold)

	if _, err := s.openChecked(vol, m, security.Read, r.shownFile(m)); err != nil {
		return err
	}

	f := hold.file

	if isIndexed(f) {
		return writeIndexedRecords(buf, f)
	}

	rd, err := odsrms.NewReader(f)
	if err != nil {
		return err
	}

	return typeRecords(buf, rd, f.Header.RecordAttributes)
}

// typeRecords writes a sequential file's records, which src reads, to w
// as TYPE shows them by the file's record attributes attr: a volume
// file's, or a tape file's (tapetype.go).
func typeRecords(w io.Writer, src recordSource, attr ondisk.RecAttr) error {
	if attr.Attributes&ondisk.AttrFortranCC != 0 {
		return writeFortranRecords(w, src)
	}

	if noCarriageControl(attr) {
		return writeUncontrolledRecords(w, src)
	}

	if attr.Attributes&ondisk.AttrPrintCC != 0 && attr.Format == ondisk.RecordFormatVFC && attr.VfcSize == 2 {
		return writePrintRecords(w, src)
	}

	return writeRecordsFrom(w, src, attr, lfLineEnding)
}

// noCarriageControl reports whether a file of record attributes attr has
// records with no carriage control: fixed or variable length, and none of
// FORTRAN, implied, or print carriage control.
func noCarriageControl(attr ondisk.RecAttr) bool {
	cc := ondisk.AttrFortranCC | ondisk.AttrImpliedCC | ondisk.AttrPrintCC

	return attr.Attributes&cc == 0 &&
		(attr.Format == ondisk.RecordFormatFixed || attr.Format == ondisk.RecordFormatVariable)
}

// writeUncontrolledRecords writes r's records to w as TYPE shows a file whose
// records have no carriage control: each after the last on the same line, as
// VMS 7.1's TYPE writes them (testdata/err113's NOCC: at the terminal ONE and
// TWO are one line, ONETWO). VMS's next line starts a line of its own, its
// line feed before it; govax's output ends lines rather than starting them,
// so the line the records leave open is ended at the end of the file.
func writeUncontrolledRecords(w io.Writer, r recordSource) error {
	open := false

	for {
		rec, err := r.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		if _, err := w.Write(rec); err != nil {
			return err
		}

		open = open || len(rec) > 0
	}

	if open {
		_, err := w.Write(lfLineEnding)

		return err
	}

	return nil
}

// writeIndexedRecords writes an indexed file's records to w as TYPE shows
// them, by the primary key, each ending in LF (Phase 88, subtask 9: the order
// is a sequential $GET's on a stream just connected, unconfirmed for TYPE).
func writeIndexedRecords(w io.Writer, f *volume.File) error {
	file, err := openIndexed(f, false)
	if err != nil {
		return err
	}

	var failed error

	err = file.Walk(0, func(e isam.Entry) bool {
		record, err := file.Record(e.RFA)
		if err == nil {
			_, err = w.Write(append(record, '\n'))
		}

		failed = err

		return err == nil
	})
	if err != nil {
		return err
	}

	return failed
}

// writeFortranRecords writes r's records to w as TYPE shows a file of FORTRAN
// carriage control (FAB$M_FTN): each record's first byte is its control, as at
// the terminal (ftncc.go), and not part of the text. A file FORTRAN wrote with
// no blank to spare loses a letter this way: VMS 7.1's TYPE shows the record
// "unit 13" as "nit 13" and "*" as an empty line (testdata/for83's part B). A
// line a "$" record leaves open at the end of the file is ended, for the
// command's next output (unconfirmed).
func writeFortranRecords(w io.Writer, r recordSource) error {
	open := false

	for {
		rec, err := r.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		var text []byte

		text, open = ftnTerminalText(rec, open)
		if _, err := w.Write(text); err != nil {
			return err
		}
	}

	if open {
		_, err := w.Write(lfLineEnding)

		return err
	}

	return nil
}

// writePrintRecords writes the records r reads of a print file (VFC with two
// bytes of fixed control, FAB$M_PRN), to w as TYPE shows them: each
// record's control, a prefix and a postfix, carried out as at the terminal
// (ftncc.go's PrintTerminalText): n line feeds before, a form feed, a
// carriage return after. A line the last record leaves open is ended.
func writePrintRecords(w io.Writer, r recordSource) error {
	open := false

	for {
		rec, err := r.Next()
		if err == io.EOF {
			break
		}

		if err != nil {
			return err
		}

		prefix, postfix := byte(1), byte(0x8D)
		if len(rec) >= 2 {
			prefix, postfix, rec = rec[0], rec[1], rec[2:]
		}

		var text []byte

		text, open = PrintTerminalText(rec, prefix, postfix, open)
		if _, err := w.Write(text); err != nil {
			return err
		}
	}

	if open {
		_, err := w.Write(lfLineEnding)

		return err
	}

	return nil
}
