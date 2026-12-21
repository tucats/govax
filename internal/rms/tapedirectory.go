package rms

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/ansilabel"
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

	files, err := s.TapeFilesWaiting(n)

	var notFound *NotFoundError
	if errors.As(err, &notFound) {
		return nil
	}

	if err != nil {
		return err
	}

	owner := s.tapeVolumeOwner(n.Device)

	entries := make([]dirEntry, len(files))

	for i, e := range files {
		a := tapeEntryAttributes(e, owner)

		entries[i] = dirEntry{
			name:       fmt.Sprintf("%s%c%d", ansilabel.ShownName(e.Name), directoryVersionDelim, e.Version),
			fid:        a.FID,
			readable:   func() bool { return true },
			attributes: func() (FileAttributes, error) { return a, nil },
		}
	}

	return l.listEntries(n.Shown+"[]", entries)
}

// tapeFileAttributes are the facts F$FILE_ATTRIBUTES gives of n, a file
// on a labeled tape, which it looks up (TapeFiles): its labels' as
// DIRECTORY shows them, but no blocks allocated or used, the end of
// file block 1, as the file's FAB and XABFHC give them once open, its
// block size, and the directory ID (4,4,0), as VMS 7.1 gave them
// (testdata/rms200's C08).
func (s *Session) tapeFileAttributes(n TapeName) (FileAttributes, error) {
	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return FileAttributes{}, err
	}

	e := files[0]

	// F$FILE_ATTRIBUTES opens the file and closes it, which leaves the
	// tape after it: VMS 7.1's COPY MUA2:*.* after it had looked at
	// TP197T.TXT copied the files after it first (testdata/rms200's F01).
	var f *TapeFile

	err = s.commandVolume(func() (err error) {
		f, err = s.Mounts.TapeACPAccess(n.Device, e.TapeFileInfo, TapeAccess{Today: s.Mounts.tapeToday()})

		return err
	})
	if err != nil {
		return FileAttributes{}, err
	}

	if err := s.commandVolume(f.Deaccess); err != nil {
		return FileAttributes{}, err
	}

	a := tapeEntryAttributes(e, s.tapeVolumeOwner(n.Device))
	a.Name = n.Spec(e.Name, e.Version)
	a.Device = n.Device
	a.DID = "(4,4,0)"
	a.Allocated, a.EndBlock, a.FirstFreeByte = 0, 1, 0
	a.BlockSize = e.Attributes.BlockSize

	return a, nil
}

// tapeVolumeOwner is the owner the files on the labeled tape on device
// are shown with: the volume's owner, else the process's UIC.
func (s *Session) tapeVolumeOwner(device string) uint32 {
	if m, ok := s.Mounts.TapeMounted(device); ok && m.VolumeOwner != 0 {
		return m.VolumeOwner
	}

	return uint32(s.Identity().UIC)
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
