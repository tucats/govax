package rms

import (
	"bytes"
	"errors"
	"testing"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// holdOpen opens name on s as DCL's OPEN would with access a, standing in
// for another process's open of the file (the same process is another
// opener: readhold.go). The test closes it at its end.
func holdOpen(t *testing.T, s *Session, name string, a DCLAccess) *DCLFile {
	t.Helper()

	f, err := s.OpenDCLFile(FileLocation{Name: name}, a)
	if err != nil {
		t.Fatalf("OPEN %s: %v", name, err)
	}

	// A new file's writer writes a record, as testdata/shr155's holder
	// did; OPEN/READ/WRITE, at the file's first record, can't PUT.
	if a.Write && !a.Read {
		if sts := f.Put([]byte("a record the holder wrote")); sts&1 == 0 {
			t.Fatalf("writing %s: %%X%08X", name, sts)
		}
	}

	t.Cleanup(func() { _ = f.Close() })

	return f
}

// lockedErrName is the file a *LockedError names, or "" for another error.
func lockedErrName(err error) string {
	var locked *LockedError
	if errors.As(err, &locked) {
		return locked.Name
	}

	return ""
}

// TestReadersAndHolders: a whole-file reader is refused a file whose
// opener keeps it out, and reads one whose opener shares it, by the
// reader's sharing: ShareReaders refuses any writer, ShareAll only one
// that shares nothing (testdata/shr155's W1 to W3, U1, R1). A refusal is
// a *LockedError naming the file found, with its version, and comes with
// its location.
func TestReadersAndHolders(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		hold     DCLAccess
		readers  bool // ShareReaders gets in
		everyone bool // ShareAll gets in
	}{
		{"OPEN/WRITE", DCLAccess{Write: true}, false, false},
		{"OPEN/WRITE/SHARE=READ", DCLAccess{Write: true, ShareRead: true}, false, true},
		{"OPEN/WRITE/SHARE=WRITE", DCLAccess{Write: true, ShareRead: true, ShareWrite: true}, false, true},
		{"OPEN/READ/WRITE", DCLAccess{Read: true, Write: true}, false, false},
		{"OPEN/READ", DCLAccess{Read: true}, true, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, other, _ := newFileTestSession(t)

			if _, err := s.CreateRecordFile(FileLocation{Name: "HELD.TXT"}, TextRecords, [][]byte{[]byte("there before")}); err != nil {
				t.Fatal(err)
			}

			holdOpen(t, s, "HELD.TXT", tc.hold)

			want := "DUA0:[000000]HELD.TXT;1"
			if tc.hold.Write && !tc.hold.Read {
				want = "DUA0:[000000]HELD.TXT;2" // OPEN/WRITE makes a new version
			}

			_, found, err := other.ReadRecordFile(FileLocation{Name: "HELD.TXT"}, TextRecords)
			if got := lockedErrName(err); tc.readers != (err == nil) || !tc.readers && (got != want || found.Name != want) {
				t.Errorf("ShareReaders: %v (found %q), want locked %v naming %s", err, found.Name, !tc.readers, want)
			}

			if _, _, err := other.ReadRecordFileWith(FileLocation{Name: "HELD.TXT"}, TextRecords, ShareAll); tc.everyone != (err == nil) {
				t.Errorf("ShareAll: %v, want locked %v", err, !tc.everyone)
			}

			if _, found, err := other.ReadRawFile(FileLocation{Name: "HELD.TXT"}); tc.readers != (err == nil) || !tc.readers && found.Name != want {
				t.Errorf("ReadRawFile: %v (found %q), want locked %v", err, found.Name, !tc.readers)
			}

			if _, _, err := other.ReadProcedure(FileLocation{Name: "HELD.TXT"}); tc.readers != (err == nil) {
				t.Errorf("ReadProcedure: %v, want locked %v", err, !tc.readers)
			}
		})
	}
}

// TestReaderHoldsWhileReading: a reader is one of the file's openers until
// it has read the file, and lets it go after: an update hold taken at its
// yield point is refused, and one taken after is not.
func TestReaderHoldsWhileReading(t *testing.T) {
	t.Parallel()

	s, other, _ := newFileTestSession(t)

	if _, err := s.CreateRecordFile(FileLocation{Name: "LONG.TXT"}, TextRecords, manyRecords(2*yieldBlocks, 20)); err != nil {
		t.Fatal(err)
	}

	points := 0

	restore := s.Yielding(func() bool {
		points++

		if h, err := other.HoldFile(FileLocation{Name: "LONG.TXT"}, true); !errors.Is(err, ErrACPAccessConflict) {
			if h != nil {
				_ = h.Deaccess()
			}

			t.Errorf("yield point %d: an update hold on a file being read: %v", points, err)
		}

		return true
	})

	if _, _, err := s.ReadRecordFile(FileLocation{Name: "LONG.TXT"}, TextRecords); err != nil {
		t.Fatal(err)
	}

	restore()

	if points == 0 {
		t.Fatal("the read reached no yield point")
	}

	h, err := other.HoldFile(FileLocation{Name: "LONG.TXT"}, true)
	if err != nil {
		t.Fatalf("an update hold after the read: %v", err)
	}

	_ = h.Deaccess()
}

// TestCopyInputLocked: COPY's input another opener keeps it from is an
// *InputOpenError over RMS$_FLK naming the file found, and no output is
// made; a reader's open lets COPY in.
func TestCopyInputLocked(t *testing.T) {
	t.Parallel()

	s, other, vol := newFileTestSession(t)

	holdOpen(t, s, "NEWW.TXT", DCLAccess{Write: true})

	var input *InputOpenError

	_, err := other.Copy("NEWW.TXT", false, "X1.TXT", false, CopyOptions{})
	if !errors.As(err, &input) || input.Status != rmsFileLocked || input.Spec != "DUA0:[000000]NEWW.TXT;1" {
		t.Fatalf("COPY: %v, want an InputOpenError over RMS$_FLK naming NEWW.TXT;1", err)
	}

	if _, err := lookupMFD(vol, "X1.TXT"); err == nil {
		t.Error("the refused COPY made its output")
	}

	if _, err := s.CreateRecordFile(FileLocation{Name: "RD.TXT"}, TextRecords, [][]byte{[]byte("read")}); err != nil {
		t.Fatal(err)
	}

	holdOpen(t, s, "RD.TXT", DCLAccess{Read: true})

	if _, err := other.Copy("RD.TXT", false, "X2.TXT", false, CopyOptions{}); err != nil {
		t.Errorf("COPY of a file another reader has open: %v", err)
	}
}

// lookupMFD looks name's highest version up in vol's master file
// directory.
func lookupMFD(vol *volume.Volume, name string) (uint16, error) {
	dir, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		return 0, err
	}

	e, err := dir.Lookup(name, 0)
	if err != nil {
		return 0, err
	}

	return e.Version, nil
}

// TestDeleteHeldFile: DELETE and PURGE of a version a writer has open are
// refused, the file left and named in the NotDeletedError's Locked; one a
// reader has open is deleted at once, gone from its directory (VMS 7.1:
// testdata/shr155's W1, U1, R1).
func TestDeleteHeldFile(t *testing.T) {
	t.Parallel()

	s, other, vol := newFileTestSession(t)

	holdOpen(t, s, "NEWW.TXT", DCLAccess{Write: true})

	var notDeleted *NotDeletedError

	_, err := other.Delete("NEWW.TXT;1")
	if !errors.As(err, &notDeleted) || !notDeleted.Locked["DUA0:[000000]NEWW.TXT;1"] {
		t.Fatalf("DELETE of a file being written: %v, want it refused as locked", err)
	}

	if _, err := lookupMFD(vol, "NEWW.TXT"); err != nil {
		t.Errorf("the refused DELETE removed the file: %v", err)
	}

	for _, name := range []string{"UPD.TXT", "RD.TXT"} {
		for range 2 {
			if _, err := s.CreateRecordFile(FileLocation{Name: name}, TextRecords, [][]byte{[]byte(name)}); err != nil {
				t.Fatal(err)
			}
		}
	}

	holdOpen(t, s, "UPD.TXT;1", DCLAccess{Read: true, Write: true})
	holdOpen(t, s, "RD.TXT;1", DCLAccess{Read: true})

	_, err = other.Purge("UPD.TXT", 1)
	if !errors.As(err, &notDeleted) || !notDeleted.Locked["DUA0:[000000]UPD.TXT;1"] {
		t.Errorf("PURGE of a version open to update: %v, want it refused as locked", err)
	}

	purged, err := other.Purge("RD.TXT", 1)
	if err != nil || len(purged) != 1 {
		t.Fatalf("PURGE of a version open to read: %v, %v", purged, err)
	}

	dir, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := dir.Lookup("RD.TXT", 1); err == nil {
		t.Error("RD.TXT;1, purged while read, is still in its directory")
	}
}

// TestUpdateHoldRead: a holder reads the file it holds through its hold,
// which keeps out every other reader, its own process's too.
func TestUpdateHoldRead(t *testing.T) {
	t.Parallel()

	s, _, _ := newFileTestSession(t)

	if _, err := s.CreateRecordFile(FileLocation{Name: "LIB.TXT"}, TextRecords, [][]byte{[]byte("the library")}); err != nil {
		t.Fatal(err)
	}

	hold, _, found, err := s.HoldForUpdate(FileLocation{Name: "LIB.TXT"})
	if err != nil {
		t.Fatal(err)
	}

	defer hold.Release()

	if _, _, err := s.ReadRawFile(found); lockedErrName(err) != found.Name {
		t.Errorf("a read of a file its own process holds: %v, want it locked", err)
	}

	data, ok, err := hold.Read()
	if err != nil || !ok || !bytes.Contains(data, []byte("the library")) {
		t.Errorf("Read through the hold: %q, %v, %v", data, ok, err)
	}
}
