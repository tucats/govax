package rms

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
)

// ANSI tape volumes (tapevolume.go).

// blankReel is the path of a new, empty .tap file.
func blankReel(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "blank.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestInitializeTapeAsVMS: INITIALIZE of a blank reel writes VMS 7.1's
// labels byte for byte (testdata/tp197's first.tap: INITIALIZE MUA0:
// FIRST1 on 20-DEC-2026), and leaves the tape rewound.
func TestInitializeTapeAsVMS(t *testing.T) {
	t.Parallel()

	path := blankReel(t)
	mt, u := loadedUnit(t, path, false, 0)

	err := mt.InitializeTape("MUA0:", TapeInitOptions{Label: "FIRST1", Today: ansilabel.Date{Year: 2026, Day: 354}})
	if err != nil {
		t.Fatal(err)
	}

	if !u.State().BOT || u.Position() != 0 {
		t.Errorf("not rewound: %+v at %d", u.State(), u.Position())
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	want, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tp197", "vax", "first.tap"))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, want) {
		t.Errorf("INITIALIZE wrote\n%q\nwant\n%q", got, want)
	}

	labels, err := mt.ReadTapeLabels("MUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if !labels.Labeled() || labels.Volume.ID != "FIRST1" || labels.Protection != nil ||
		labels.First == nil || labels.First.Sequence != 0 || labels.First.Expires != (ansilabel.Date{Year: 2026, Day: 354}) {
		t.Errorf("labels %+v", labels)
	}
}

// TestInitializeTapeProtected: /PROTECTION writes VOL2 and VOL1's
// implementation identifier; /INTERCHANGE leaves VOL2 out; /ERASE erases
// what was on the reel first; the accessibility and owner identifier go
// in VOL1.
func TestInitializeTapeProtected(t *testing.T) {
	t.Parallel()

	path := blankReel(t)
	mt, _ := loadedUnit(t, path, false, 0)

	o := TapeInitOptions{
		Label: "PROT01", Accessibility: 'X', Owner: "SOMEONE",
		Protected: true, OwnerUIC: 0x00100004, Protection: 0xEE00,
		Today: ansilabel.Date{Year: 2026, Day: 1},
	}
	if err := mt.InitializeTape("MUA0:", o); err != nil {
		t.Fatal(err)
	}

	labels, err := mt.ReadTapeLabels("MUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if labels.Volume.Accessibility != 'X' || labels.Volume.Owner != "SOMEONE" ||
		labels.Volume.Implementation != ansilabel.Implementation || labels.Protection == nil ||
		labels.Protection.Owner != 0x00100004 || labels.Protection.Protection != 0xEE00 || labels.First == nil {
		t.Errorf("labels %+v %+v %+v", labels.Volume, labels.Protection, labels.First)
	}

	o.Interchange, o.Erase = true, true
	if err := mt.InitializeTape("MUA0:", o); err != nil {
		t.Fatal(err)
	}

	labels, err = mt.ReadTapeLabels("MUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if labels.Protection != nil || labels.Volume.Implementation != "" || labels.First == nil {
		t.Errorf("interchange: %+v %+v", labels.Volume, labels.Protection)
	}
}

// TestReadTapeLabels: a blank reel, an unlabeled one, an empty drive, and
// a write-locked reel's INITIALIZE.
func TestReadTapeLabels(t *testing.T) {
	t.Parallel()

	mt, _ := loadedUnit(t, blankReel(t), false, 0)

	labels, err := mt.ReadTapeLabels("MUA0:")
	if err != nil || !labels.Blank || labels.Labeled() {
		t.Errorf("blank: %+v, %v", labels, err)
	}

	mt2, _ := loadedUnit(t, makeReel(t, []tapeObject{{Size: 80}, {Mark: true}, {Mark: true}}), true, 0)

	labels, err = mt2.ReadTapeLabels("MUA0:")
	if err != nil || labels.Blank || labels.Labeled() {
		t.Errorf("unlabeled: %+v, %v", labels, err)
	}

	if err := mt2.InitializeTape("MUA0:", TapeInitOptions{Label: "X"}); !errors.Is(err, ErrTapeWriteLocked) {
		t.Errorf("write-locked: %v", err)
	}

	empty := NewMountTable()
	if _, err := empty.ReadTapeLabels("MUA1:"); !errors.Is(err, ErrTapeNotLoaded) {
		t.Errorf("empty drive: %v", err)
	}

	if err := empty.InitializeTape("MUA1:", TapeInitOptions{Label: "X"}); !errors.Is(err, ErrTapeNotLoaded) {
		t.Errorf("empty drive's INITIALIZE: %v", err)
	}
}
