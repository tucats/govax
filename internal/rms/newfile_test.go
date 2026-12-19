package rms

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// newFileTestSession is a session on a scratch volume, DUA0:, big enough
// for files of several hundred blocks, with another session on the same
// mount table for a second process.
func newFileTestSession(t *testing.T) (s, other *Session, vol *volume.Volume) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "new.dsk")

	c, err := diskimage.Create(path, 4000)
	if err != nil {
		t.Fatal(err)
	}

	if err := volume.Initialize(c, volume.InitializeOptions{Label: "NEWFILE"}); err != nil {
		t.Fatal(err)
	}

	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	mounts := NewMountTable()
	if err := mounts.Mount("DUA0", path, true); err != nil {
		t.Fatal(err)
	}

	vol, _ = mounts.Lookup("DUA0")

	s = NewSession(mounts)
	other = NewSession(mounts)

	for _, x := range []*Session{s, other} {
		if err := x.SetDefault("DUA0:[000000]"); err != nil {
			t.Fatal(err)
		}
	}

	return s, other, vol
}

// highestFID is the file ID of name's highest version in vol's master
// file directory, read afresh.
func highestFID(t *testing.T, vol *volume.Volume, name string) (FileID, uint16) {
	t.Helper()

	dir, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		t.Fatal(err)
	}

	e, err := dir.Lookup(name, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}

	return fileIDFrom(e.Fid), e.Version
}

// manyRecords is n numbered records of size bytes each.
func manyRecords(n, size int) [][]byte {
	records := make([][]byte, n)
	for i := range records {
		rec := bytes.Repeat([]byte{'.'}, size)
		copy(rec, fmt.Sprintf("record %d", i))
		records[i] = rec
	}

	return records
}

// lockedFromOthers reports what another process finds of the file with ID
// fid, named name, while its creator writes it: "" if every way in is
// refused (an RMS open to read, sharing everything; an IO$_ACCESS to
// read; LBR$OPEN's hold to read and to update), or the first way that
// wasn't.
func lockedFromOthers(other *Session, fid FileID, name string) string {
	if c := other.Mounts.claimOpen("DUA0", fid, facGet, shrGet|shrPut|shrUpd|shrDel, 0); c != nil {
		c.release()

		return "an RMS open to read"
	}

	if a, err := other.Mounts.ACPAccessWith("DUA0", fid, ACPAccessMode{}); !errors.Is(err, ErrACPAccessConflict) {
		if a != nil {
			_ = a.Deaccess()
		}

		return fmt.Sprintf("an IO$_ACCESS to read (%v)", err)
	}

	for _, update := range []bool{false, true} {
		if h, err := other.HoldFile(FileLocation{Name: name}, update); !errors.Is(err, ErrACPAccessConflict) {
			if h != nil {
				_ = h.Deaccess()
			}

			return fmt.Sprintf("HoldFile(update %v) (%v)", update, err)
		}
	}

	return ""
}

// checkReleased checks that the file with ID fid, named name, is free
// once written: no access left, and another process's RMS open and hold
// let in.
func checkReleased(t *testing.T, other *Session, vol *volume.Volume, fid FileID, name string) {
	t.Helper()

	if vol.Accessed(fid.toOds2()) {
		t.Errorf("%s is still accessed after it was written", name)
	}

	c := other.Mounts.claimOpen("DUA0", fid, facGet, shrGet, 0)
	if c == nil {
		t.Errorf("%s: an RMS open is refused after it was written", name)
	}

	c.release()

	h, err := other.HoldFile(FileLocation{Name: name}, true)
	if err != nil {
		t.Errorf("%s: HoldFile after it was written: %v", name, err)

		return
	}

	_ = h.Deaccess()
}

// TestNewRecordFileHeldWhileWritten: a record file CreateRecordFile writes
// in steps that yield is its creator's from the first yield point to the
// last: another process's RMS open, IO$_ACCESS, and LBR$OPEN hold are
// refused meanwhile, and let in once it's written, which reads back
// whole.
func TestNewRecordFileHeldWhileWritten(t *testing.T) {
	t.Parallel()

	s, other, vol := newFileTestSession(t)

	// A version 1 there already, so the new file is the name's highest.
	if _, err := s.CreateRecordFile(FileLocation{Name: "BIG.TXT"}, TextRecords, [][]byte{[]byte("old")}); err != nil {
		t.Fatal(err)
	}

	records := manyRecords(3*yieldBlocks+5, 80)
	points := 0

	defer s.Yielding(func() bool {
		points++

		fid, version := highestFID(t, vol, "BIG.TXT")
		if version != 2 {
			t.Errorf("yield point %d: the highest version is %d, want the new 2", points, version)
		}

		if way := lockedFromOthers(other, fid, "BIG.TXT;2"); way != "" {
			t.Errorf("yield point %d: %s let in to a file being written", points, way)
		}

		return true
	})()

	made, err := s.CreateRecordFile(FileLocation{Name: "BIG.TXT"}, TextRecords, records)
	if err != nil {
		t.Fatal(err)
	}

	if points != 3 {
		t.Errorf("%d yield points, want 3", points)
	}

	fid, _ := highestFID(t, vol, "BIG.TXT")
	checkReleased(t, other, vol, fid, made.Name)

	got, _, err := other.ReadRecordFile(made, TextRecords)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(records) || !bytes.Equal(got[len(got)-1], records[len(records)-1]) {
		t.Errorf("read back %d records, want %d", len(got), len(records))
	}
}

// TestCopiedFileHeldWhileWritten: COPY's output, written a block at a
// time with yield points, is its creator's in the same way.
func TestCopiedFileHeldWhileWritten(t *testing.T) {
	t.Parallel()

	s, other, vol := newFileTestSession(t)

	// About 2.5 records a block: a source of some 200 blocks.
	records := manyRecords(500, 200)
	if _, err := s.CreateRecordFile(FileLocation{Name: "SRC.DAT"}, TextRecords, records); err != nil {
		t.Fatal(err)
	}

	points := 0

	defer s.Yielding(func() bool {
		points++

		fid, _ := highestFID(t, vol, "DST.DAT")
		if way := lockedFromOthers(other, fid, "DST.DAT"); way != "" {
			t.Errorf("yield point %d: %s let in to a file being copied", points, way)
		}

		return true
	})()

	if _, err := s.Copy("SRC.DAT", false, "DST.DAT", false, CopyOptions{}); err != nil {
		t.Fatal(err)
	}

	if points == 0 {
		t.Fatal("the copy reached no yield point")
	}

	fid, _ := highestFID(t, vol, "DST.DAT")
	checkReleased(t, other, vol, fid, "DST.DAT;1")

	got, _, err := other.ReadRecordFile(FileLocation{Name: "DST.DAT"}, TextRecords)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != len(records) {
		t.Errorf("read back %d records, want %d", len(got), len(records))
	}
}

// errUnwound is the panic TestNewFileReleasedOnUnwind's yield point
// raises, as a process deleted while its command yields unwinds it.
var errUnwound = errors.New("unwound")

// TestNewFileReleasedOnUnwind: a command unwound at a yield point (its
// process deleted) lets its new file go as it unwinds, so the half-written
// file isn't left locked.
func TestNewFileReleasedOnUnwind(t *testing.T) {
	t.Parallel()

	s, other, vol := newFileTestSession(t)

	restore := s.Yielding(func() bool { panic(errUnwound) })

	func() {
		defer func() {
			if r := recover(); r != errUnwound {
				t.Fatalf("recovered %v, want the unwinding", r)
			}
		}()

		_, _ = s.CreateRecordFile(FileLocation{Name: "CUT.TXT"}, TextRecords, manyRecords(2*yieldBlocks, 20))
	}()

	restore()

	fid, _ := highestFID(t, vol, "CUT.TXT")
	checkReleased(t, other, vol, fid, "CUT.TXT;1")
}
