package rms

import (
	"bytes"
	"errors"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
)

// IO$_ACPCONTROL's tape functions (tapecontrol.go).

// TestTapeACPSpace: a file written can't be read until a space or a
// rewind gives it its trailers; spaces move through its blocks both
// ways, stopping at its edges with ErrACPEndOfFile; REWINDFIL brings
// the tape to its first block; and IO$_DEACCESS afterwards writes no
// trailers again.
func TestTapeACPSpace(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, path := labeledUnit(t, "SPACE1", today, TapeMount{})

	f, _, err := mt.TapeACPCreate("MUA0:", TapeCreate{Name: "A.DAT;1", Today: today}, true)
	if err != nil {
		t.Fatal(err)
	}

	for i := range 3 {
		if _, err := f.Write(bytes.Repeat([]byte{'a' + byte(i)}, 100)); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := f.Read(2048); !errors.Is(err, ErrTapeFileWriting) {
		t.Errorf("a read of the file written: %v", err)
	}

	space := func(n, want int, wantErr error) {
		t.Helper()

		got, err := mt.TapeACPSpace("MUA0:", f, n)
		if got != want || !errors.Is(err, wantErr) {
			t.Errorf("space %d = %d, %v; want %d, %v", n, got, err, want, wantErr)
		}
	}

	read := func(want byte) {
		t.Helper()

		r, err := f.Read(2048)

		switch {
		case want == 0 && !errors.Is(err, ErrACPEndOfFile):
			t.Errorf("read: %v, want the end of the file", err)
		case want != 0 && (err != nil || len(r.Data) != 100 || r.Data[0] != want):
			t.Errorf("read: %v, % x..., want %c", err, r.Data[:min(len(r.Data), 2)], want)
		}
	}

	space(0, 0, nil) // the trailers written
	read(0)
	space(-2, -2, nil)
	read('b')
	read('c')
	read(0)
	space(-5, -3, ErrTapeBeginningOfFile)
	read('a')
	space(10, 2, ErrACPEndOfFile)
	read(0)

	if err := mt.TapeACPRewindFile("MUA0:", f); err != nil {
		t.Fatal(err)
	}

	read('a')

	if err := mt.TapeACPRewindVolume("MUA0:"); !errors.Is(err, ErrTapeFileAccessed) {
		t.Errorf("REWINDVOL with a file accessed: %v", err)
	}

	if err := mt.TapeACPPositionEnd("MUA0:"); !errors.Is(err, ErrTapeFileAccessed) {
		t.Errorf("POSEND with a file accessed: %v", err)
	}

	if err := f.Deaccess(); err != nil {
		t.Fatal(err)
	}

	files := filesOnReel(t, reelRecords(t, path))
	if len(files) != 1 || len(files[0].blocks) != 3 {
		t.Fatalf("the reel's files: %+v", files)
	}

	var eof1 []*ansilabel.Header1

	for _, r := range reelRecords(t, path) {
		if l, err := ansilabel.Parse(r); err == nil {
			if h, ok := l.(*ansilabel.Header1); ok && h.Kind == ansilabel.KindEOF {
				eof1 = append(eof1, h)
			}
		}
	}

	if len(eof1) != 1 || eof1[0].BlockCount != 3 {
		t.Errorf("EOF1: %+v", eof1)
	}
}

// TestTapeACPSpaceThenWrite: a write after a space back writes from
// there, what followed lost, and IO$_DEACCESS gives the file its
// trailers with the blocks before the position.
func TestTapeACPSpaceThenWrite(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, path := labeledUnit(t, "SPACE2", today, TapeMount{})

	f, _, err := mt.TapeACPCreate("MUA0:", TapeCreate{Name: "A.DAT;1", Today: today}, true)
	if err != nil {
		t.Fatal(err)
	}

	for i := range 3 {
		if _, err := f.Write(bytes.Repeat([]byte{'a' + byte(i)}, 100)); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := mt.TapeACPSpace("MUA0:", f, -2); err != nil {
		t.Fatal(err)
	}

	if _, err := f.Write(bytes.Repeat([]byte{'z'}, 100)); err != nil {
		t.Fatal(err)
	}

	if err := f.Deaccess(); err != nil {
		t.Fatal(err)
	}

	files := filesOnReel(t, reelRecords(t, path))
	if len(files) != 1 || len(files[0].blocks) != 2 || files[0].blocks[1][0] != 'z' {
		t.Fatalf("the reel's files: %+v", files)
	}
}

// TestTapeACPPositions: REWINDVOL and POSEND move the current position,
// which a create at FIB$V_CURPOS uses: after POSEND on a volume
// INITIALIZE wrote, in place of its empty file; after POSEND on one with
// files, after the last; REWINDFIL with no file accessed goes to the
// current file's header labels.
func TestTapeACPPositions(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, _ := labeledUnit(t, "POSN01", today, TapeMount{})

	create := func(name string) TapeFileInfo {
		t.Helper()

		if err := mt.TapeACPPositionEnd("MUA0:"); err != nil {
			t.Fatal(err)
		}

		_, info, err := mt.TapeACPCreate("MUA0:", TapeCreate{Name: name + ";1", CurrentPosition: true, Today: today}, false)
		if err != nil {
			t.Fatal(err)
		}

		return info
	}

	if a := create("A.DAT"); a.Index != 1 || a.ID.Num != 1 {
		t.Errorf("A.DAT: %+v", a)
	}

	if b := create("B.DAT"); b.Index != 2 || b.ID.Num != 2 {
		t.Errorf("B.DAT: %+v", b)
	}

	if err := mt.TapeACPRewindVolume("MUA0:"); err != nil {
		t.Fatal(err)
	}

	if err := mt.TapeACPRewindFile("MUA0:", nil); err != nil {
		t.Fatal(err)
	}

	info, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "*.*;*", Wild: true})
	if err != nil || info.Spec != "A.DAT;1" {
		t.Errorf("the first file after REWINDVOL: %+v, %v", info, err)
	}

	if err := mt.TapeACPClearException("MUA0:"); err != nil {
		t.Errorf("CLSEREXCP: %v", err)
	}
}
