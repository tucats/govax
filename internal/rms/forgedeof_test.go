package rms

import (
	"testing"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// TestSaveForgedEndOfFile holds BACKUP's read of a file to SECURITY.md's
// S2-3: a file whose record attributes claim an end of file, and a highest
// block, far past its allocation (as its owner can make them with
// IO$_MODIFY, or a restore of a forged save set leave them) is read for the
// blocks its map holds, not a buffer of the claimed size.
func TestSaveForgedEndOfFile(t *testing.T) {
	t.Parallel()

	s := newRestoreSession(t, 4000, 1)
	set := readSaveSet(t, "b69.bck")

	const name = "[B69]VFC.TXT;1"

	target, _ := s.Locate(underR1(name), false)
	if _, err := s.RestoreFile(target, savedFile(t, set, name), RestoreOptions{}); err != nil {
		t.Fatalf("RestoreFile: %v", err)
	}

	var mapped uint32

	err := s.SaveSearch(underR1(name), func(f *SaveFile) error {
		file, err := f.vol.OpenFID(f.fid)
		if err != nil {
			return err
		}

		mapped = mappedBlocks(file)

		return volume.UpdateHeader(file, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
			h.RecordAttributes.EndOfFileBlock = 0xFFFFFF00
			h.RecordAttributes.HighestBlock = 0xFFFFFF00
		})
	})
	if err != nil {
		t.Fatal(err)
	}

	if mapped == 0 {
		t.Fatal("the restored file has no blocks")
	}

	err = s.SaveSearch(underR1(name), func(f *SaveFile) error {
		data, _, err := f.Read(false)
		if err != nil {
			return err
		}

		if got := uint32(len(data) / ondisk.BlockSize); got != mapped {
			t.Errorf("read %d blocks of a file of %d", got, mapped)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
