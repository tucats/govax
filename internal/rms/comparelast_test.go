package rms

import (
	"slices"
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/ods2/ondisk"
)

// TestCompareWholeLastBlock: a compare reads a file's last block whole,
// the bytes past its end of file included, as VMS 7.1's BACKUP did
// (testdata/bck196's C03: VERIFYERR for block 40 of a file whose bytes
// after its end of file differed from the save set's; docs/planning/
// PHASE-196 - save sets from elsewhere.md, Decision 11).
func TestCompareWholeLastBlock(t *testing.T) {
	t.Parallel()

	s := newRestoreSession(t, 4000, 1)
	set := readSaveSet(t, "b69.bck")

	// A file of more than one block whose end of file falls inside its
	// last block, so that block has bytes past it.
	var file *backup.File

	for _, f := range set.Files {
		ra, err := ondisk.DecodeRecAttr(f.RecordAttributes[:])
		if err == nil && !f.Directory() && !f.HeaderOnly() && ra.EndOfFileBlock > 2 && ra.FirstFreeByte > 0 && ra.FirstFreeByte < ondisk.BlockSize-8 {
			file = f

			break
		}
	}

	if file == nil {
		t.Fatal("b69.bck has no file of several blocks ending inside its last block")
	}

	target, err := s.Locate(underR1(file.Name), false)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.RestoreFile(target, file, RestoreOptions{}); err != nil {
		t.Fatalf("RestoreFile(%s): %v", file.Name, err)
	}

	compare := func() []uint32 {
		t.Helper()

		r, err := s.CompareFile(target, file)
		if err != nil {
			t.Fatalf("CompareFile(%s): %v", file.Name, err)
		}

		return r.Differences
	}

	if got := compare(); len(got) != 0 {
		t.Fatalf("the file as restored differs from the save set in blocks %v", got)
	}

	ra, _ := ondisk.DecodeRecAttr(file.RecordAttributes[:])
	last := ra.EndOfFileBlock

	// Change only the bytes after the end of file, in the last block.
	err = s.SaveSearch(target.Name, func(f *SaveFile) error {
		vf, err := f.vol.OpenFID(f.fid)
		if err != nil {
			return err
		}

		bm, err := vf.Device.Bitmap()
		if err != nil {
			return err
		}

		ib, err := vf.Device.IndexBitmap()
		if err != nil {
			return err
		}

		if err := vf.OpenForWrite(bm, ib); err != nil {
			return err
		}

		block := make([]byte, ondisk.BlockSize)
		if err := vf.ReadBlock(last, block); err != nil {
			return err
		}

		for i := int(ra.FirstFreeByte); i < len(block); i++ {
			block[i] ^= 0xA5
		}

		if err := vf.WriteBlock(last, block); err != nil {
			return err
		}

		if err := vf.Close(); err != nil {
			return err
		}

		if err := bm.Flush(); err != nil {
			return err
		}

		return ib.Flush()
	})
	if err != nil {
		t.Fatal(err)
	}

	if got := compare(); !slices.Equal(got, []uint32{last}) {
		t.Errorf("after changing the bytes past the end of file: blocks %v differ, want [%d]", got, last)
	}
}
