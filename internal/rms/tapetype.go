package rms

import (
	"bytes"
	"fmt"

	"github.com/tucats/ods2/ondisk"
)

// typeTape is TYPE of the files n names on a labeled tape (Phase 200):
// each file's records read through the tape ACP and shown as a disk
// file's are by its record attributes (typeRecords). A wildcard types
// every file it matches, each under a heading of its name, as on a disk
// (VMS 7.1, testdata/rms200's C04), as does the version "*". The file
// selection qualifiers but /CONFIRM don't
// apply to a tape file (unconfirmed).
func (s *Session) typeTape(n TapeName, sel FileSelection, headed bool) (string, error) {
	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return "", fmt.Errorf("type: %w", err)
	}

	listed := n.Search() || headed

	var buf bytes.Buffer

	for _, e := range files {
		shown := n.Spec(e.Name, e.Version)

		if !sel.Confirm.Confirm("TYPE " + shown) {
			continue
		}

		start := buf.Len()

		if listed {
			fmt.Fprintf(&buf, " \n%s\n \n", shown)
		}

		if err := s.typeTapeFile(&buf, n.Device, e); err != nil {
			return buf.String(), fmt.Errorf("type: %w", err)
		}

		sel.Confirm.acted(buf.String()[start:])
	}

	return buf.String(), nil
}

// typeTapeFile writes the records of e, on device's tape, to buf as
// TYPE shows them.
func (s *Session) typeTapeFile(buf *bytes.Buffer, device string, e TapeEntry) error {
	records, err := s.ReadTapeFile(device, e)
	if err != nil {
		return err
	}

	attr, err := ondisk.DecodeRecAttr(e.Attributes.RecordAttributes[:])
	if err != nil {
		return err
	}

	return typeRecords(buf, &recordList{records: records}, attr)
}
