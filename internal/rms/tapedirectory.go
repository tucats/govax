package rms

import (
	"errors"
	"fmt"

	"github.com/tucats/ods2/ondisk"
)

// DIRECTORY of a labeled tape (Phase 200), as VMS 7.1 listed one
// (testdata/rms200's C02, testdata/tp197's F01): a heading "Directory
// MUA0:[]", the files in the order a search of the tape finds them
// (TapeFiles), each file's facts from its labels.

// listTape lists the files text, n on a labeled tape, names: by
// DIRECTORY's defaults "*.*;*" for the parts it leaves out. Nothing
// found lists nothing, which the caller reports (DIRECT-W-NOFILES).
func (s *Session) listTape(l *directoryListing, text string, n TapeName) error {
	if n.Name == "" {
		n.Name = "*"
	}

	if n.Type == "" && !ExplicitNullType(text) {
		n.Type = "*"
	}

	if n.Version == "" && !n.HasVersion {
		n.Version = "*"
	}

	files, err := s.TapeFiles(n)

	var notFound *NotFoundError
	if errors.As(err, &notFound) {
		return nil
	}

	if err != nil {
		return err
	}

	owner := uint32(s.Identity().UIC)
	if m, ok := s.Mounts.TapeMounted(n.Device); ok && m.VolumeOwner != 0 {
		owner = m.VolumeOwner
	}

	entries := make([]dirEntry, len(files))

	for i, e := range files {
		a := tapeEntryAttributes(e, owner)

		entries[i] = dirEntry{
			name:       fmt.Sprintf("%s%c%d", e.Name, directoryVersionDelim, e.Version),
			fid:        a.FID,
			readable:   func() bool { return true },
			attributes: func() (FileAttributes, error) { return a, nil },
		}
	}

	return l.listEntries(n.Shown+"[]", entries)
}

// tapeEntryAttributes are a tape file's facts as DIRECTORY and the
// lexical functions show them: its record attributes from HDR3 (or
// HDR2), its size its EOF1's block count, used and allocated, its file
// ID (sequence, section, relative volume), its dates the labels', no
// revision date, a version limit of 0, all access, and owner as its
// owner.
func tapeEntryAttributes(e TapeEntry, owner uint32) FileAttributes {
	fat, _ := ondisk.DecodeRecAttr(e.Attributes.RecordAttributes[:])
	raw := e.Attributes.RecordAttributes

	blocks := uint32(max(e.Blocks, 0))

	return FileAttributes{
		Name:             e.Spec,
		FID:              fmt.Sprintf("(%d,%d,%d)", e.ID.Num, e.ID.Seq, e.ID.Rvn),
		Organization:     raw[0] >> 4,
		Format:           raw[0] & 0x0F,
		RecordAttributes: raw[1],
		RecordSize:       fat.MaxRecordSize,
		LongestRecord:    fat.RecordSize,
		Allocated:        blocks,
		EndBlock:         blocks + 1,
		BucketSize:       fat.BucketSize,
		FixedControl:     fat.VfcSize,
		Extend:           fat.DefaultExtend,
		Owner:            owner,
		Created:          e.Attributes.Created,
		Expires:          e.Attributes.Expires,
		Tape:             true,
	}
}
