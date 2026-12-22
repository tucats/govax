package rms

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
)

// BACKUP's save sets on tape (tapesaveset.go).

// saveSetBlocks are the data records of each file on the reel at path,
// joined, in order.
func saveSetBlocks(t *testing.T, path string) [][]byte {
	t.Helper()

	var sets [][]byte

	for _, f := range filesOnReel(t, reelRecords(t, path)) {
		sets = append(sets, bytes.Join(f.blocks, nil))
	}

	return sets
}

// TestWriteTapeSaveSetAsVMS: the two save sets VMS 7.1's BACKUP wrote on
// testdata/tp197's saveset.tap (B01 with /REWIND/LABEL=SAVE01, B02 after
// it, on 20-DEC-2026), written again from their blocks, make the same
// reel byte for byte: VOL1 alone, the first save set the volume's first
// file, the second after it, sequence 2.
func TestWriteTapeSaveSetAsVMS(t *testing.T) {
	t.Parallel()

	vms := filepath.Join("..", "..", "testdata", "tp197", "vax", "saveset.tap")
	sets := saveSetBlocks(t, vms)

	if len(sets) != 2 {
		t.Fatalf("saveset.tap has %d save sets, want 2", len(sets))
	}

	path := blankReel(t)
	mt, _ := loadedUnit(t, path, false, 0)
	today := ansilabel.Date{Year: 2026, Day: 354}

	writes := []TapeSaveSetWrite{
		{Name: "TP197.BCK", Rewind: true, Volume: ansilabel.Volume1{ID: "SAVE01", Version: ansilabel.StandardVersion}},
		{Name: "TP197B.BCK", FileSet: "SAVE01"},
	}

	for i, w := range writes {
		w.Blocks, w.BlockSize, w.Today = sets[i], 8192, today

		h1, err := mt.WriteTapeSaveSet("MUA0:", w)
		if err != nil {
			t.Fatalf("%s: %v", w.Name, err)
		}

		if h1.Sequence != i+1 || h1.FileSet != "SAVE01" {
			t.Errorf("%s: HDR1 %+v", w.Name, h1)
		}
	}

	got, want := reelRecords(t, path), reelRecords(t, vms)
	if len(got) != len(want) {
		t.Fatalf("%d records, want %d", len(got), len(want))
	}

	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Errorf("record %d is\n%q\nwant\n%q", i, got[i], want[i])
		}
	}

	v, err := mt.ScanTapeSaveSets("MUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if v.Labels.Volume.ID != "SAVE01" || len(v.Files) != 2 ||
		v.Files[1].Header.FileID != "TP197B.BCK" || v.Files[1].Record.BlockLength != 8192 {
		t.Errorf("scan %+v", v)
	}
}

// TestWriteTapeSaveSetRefusals: an empty drive, a write-locked reel,
// blocks that aren't whole, and an append to a reel with no labels are
// refused, and a protected volume gets VOL2.
func TestWriteTapeSaveSetRefusals(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 355}
	w := TapeSaveSetWrite{Name: "A.BCK", Blocks: make([]byte, 1024), BlockSize: 512, Today: today}

	mt, _ := loadedUnit(t, blankReel(t), true, 0)
	if _, err := mt.WriteTapeSaveSet("MUA0:", w); !errors.Is(err, ErrTapeWriteLocked) {
		t.Errorf("write-locked: %v", err)
	}

	if _, err := mt.WriteTapeSaveSet("MUA1:", w); !errors.Is(err, ErrTapeNotLoaded) {
		t.Errorf("empty drive: %v", err)
	}

	mt, _ = loadedUnit(t, blankReel(t), false, 0)

	odd := w
	odd.Blocks = make([]byte, 700)

	if _, err := mt.WriteTapeSaveSet("MUA0:", odd); !errors.Is(err, ErrSaveSetBlocks) {
		t.Errorf("part of a block: %v", err)
	}

	if _, err := mt.WriteTapeSaveSet("MUA0:", w); err == nil {
		t.Error("an append to a blank reel succeeded")
	}

	prot := w
	prot.Rewind = true
	prot.Volume = ansilabel.Volume1{ID: "PROT01", Version: ansilabel.ProtectedVersion,
		Implementation: ansilabel.Implementation, Accessibility: ansilabel.ProtectedAccessibility}
	prot.Protection = &ansilabel.Volume2{}

	if _, err := mt.WriteTapeSaveSet("MUA0:", prot); err != nil {
		t.Fatal(err)
	}

	v, err := mt.ScanTapeSaveSets("MUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if v.Labels.Protection == nil || len(v.Files) != 1 || v.Files[0].Header.FileSet != "PROT01" {
		t.Errorf("protected volume %+v", v)
	}
}

// TestReadTapeSaveSets: the save sets on tp197's saveset.tap, which VMS
// 7.1 wrote, read back by name as BACKUP reads them (testdata/bck201's
// R01 and R03): from the volume's first file with /REWIND; from where the
// tape is without it, forward only, so a save set already passed isn't
// found and the one after it is; every one at once; and a blank reel
// isn't ANSI.
func TestReadTapeSaveSets(t *testing.T) {
	t.Parallel()

	vms := filepath.Join("..", "..", "testdata", "tp197", "vax", "saveset.tap")
	sets := saveSetBlocks(t, vms)
	data, err := os.ReadFile(vms)
	if err != nil {
		t.Fatal(err)
	}

	reel := filepath.Join(t.TempDir(), "saveset.tap")
	if err := os.WriteFile(reel, data, 0o600); err != nil {
		t.Fatal(err)
	}

	mt, _ := loadedUnit(t, reel, true, 0)

	named := func(name string) func(string) bool { return func(s string) bool { return s == name } }
	everything := func(string) bool { return true }

	steps := []struct {
		rewind bool
		want   func(string) bool
		all    bool
		got    []int // the indexes in sets of the save sets read
	}{
		{true, named("TP197.BCK"), false, []int{0}},
		{false, named("TP197.BCK"), false, nil},
		{true, named("TP197.BCK"), false, []int{0}},
		{false, named("TP197B.BCK"), false, []int{1}},
		{true, everything, true, []int{0, 1}},
		{true, named("NOSUCH.BCK"), false, nil},
	}

	for i, s := range steps {
		read, err := mt.ReadTapeSaveSets("MUA0:", s.rewind, s.want, s.all)
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}

		if len(read) != len(s.got) {
			t.Fatalf("step %d: %d save sets, want %d", i, len(read), len(s.got))
		}

		for j, k := range s.got {
			if !bytes.Equal(read[j].Blocks, sets[k]) || read[j].Header.FileSet != "SAVE01" {
				t.Errorf("step %d: save set %d isn't %d (%s)", i, j, k, read[j].Header.FileID)
			}
		}
	}

	blank, _ := loadedUnit(t, blankReel(t), false, 0)
	if _, err := blank.ReadTapeSaveSets("MUA0:", true, everything, true); !errors.Is(err, ErrTapeNotANSI) {
		t.Errorf("a blank reel: %v, want ErrTapeNotANSI", err)
	}
}

// TestTapeSaveSetAcrossReels: VMS 7.1's MV.BCK across two reels of a
// million bytes (testdata/bck201's mv1.tap and mv2.tap, M01 on
// 21-DEC-2026), written again a block at a time from their blocks, makes
// the same two reels byte for byte: the end of tape reached by block 122
// of the first, which BACKUP followed with one more; EOV1 and EOV2 there;
// the second volume's HDR1 section 2 of the same file set. Each reel
// then reads back: the first's section going on, the second's read as
// its next, and the second alone read as a section that doesn't.
func TestTapeSaveSetAcrossReels(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "bck201", "vax")
	sections := [][]byte{saveSetBlocks(t, filepath.Join(dir, "mv1.tap"))[0], saveSetBlocks(t, filepath.Join(dir, "mv2.tap"))[0]}

	const size = 8192

	reels := []string{blankReel(t), filepath.Join(t.TempDir(), "mv2.tap")}
	if err := os.WriteFile(reels[1], nil, 0o600); err != nil {
		t.Fatal(err)
	}

	mt, _ := loadedUnit(t, reels[0], false, 1000000)

	sw, err := mt.BeginTapeSaveSet("MUA0:", TapeSaveSetWrite{
		Name: "MV.BCK", Rewind: true, BlockSize: size,
		Volume: ansilabel.Volume1{ID: "MV0001", Version: ansilabel.StandardVersion},
		Today:  ansilabel.Date{Year: 2026, Day: 355},
	})
	if err != nil {
		t.Fatal(err)
	}

	first := sections[0]
	for b := 0; b < len(first)/size; b++ {
		if _, err := sw.Write(first[b*size : (b+1)*size]); err != nil {
			t.Fatal(err)
		}

		if want := b+1 >= 122; sw.AtEnd() != want {
			t.Fatalf("after block %d AtEnd = %t, want %t", b+1, sw.AtEnd(), want)
		}
	}

	if err := sw.EndVolume(); err != nil {
		t.Fatal(err)
	}

	if err := mt.Detach("MUA0:"); err != nil {
		t.Fatal(err)
	}

	if _, err := mt.Attach("MUA0:", AttachOptions{Path: reels[1], Tape: true, Capacity: 1000000}); err != nil {
		t.Fatal(err)
	}

	if err := sw.BeginVolume(ansilabel.Volume1{ID: "MV0002", Version: ansilabel.StandardVersion}, nil); err != nil {
		t.Fatal(err)
	}

	if _, err := sw.Write(sections[1]); err != nil {
		t.Fatal(err)
	}

	h1, err := sw.Close()
	if err != nil {
		t.Fatal(err)
	}

	if h1.Section != 2 || h1.FileSet != "MV0001" {
		t.Errorf("the last HDR1: section %d, file set %q", h1.Section, h1.FileSet)
	}

	// The second reel reads as the first's next section, then alone.
	whole, err := mt.ReadTapeSaveSetSection("MUA0:", ansilabel.Header1{FileID: "MV.BCK", FileSet: "MV0001", Section: 1})
	if err != nil || whole.Continues || !bytes.Equal(whole.Blocks, sections[1]) {
		t.Errorf("the next section: continues %t, %d bytes, %v", whole.Continues, len(whole.Blocks), err)
	}

	if _, err := mt.ReadTapeSaveSetSection("MUA0:", ansilabel.Header1{FileID: "MV.BCK", FileSet: "MV0001", Section: 2}); !errors.Is(err, ErrTapeWrongSection) {
		t.Errorf("section 3 asked for: %v, want ErrTapeWrongSection", err)
	}

	alone, err := mt.ReadTapeSaveSets("MUA0:", true, func(string) bool { return true }, true)
	if err != nil || len(alone) != 1 || alone[0].Continues || alone[0].Header.Section != 2 {
		t.Errorf("the second reel alone: %+v, %v", alone, err)
	}

	if err := mt.Detach("MUA0:"); err != nil {
		t.Fatal(err)
	}

	for i, name := range []string{"mv1.tap", "mv2.tap"} {
		want, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}

		got, err := os.ReadFile(reels[i])
		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Equal(got, want) {
			t.Errorf("%s: %d bytes written, VMS's %d", name, len(got), len(want))
		}
	}

	// The first reel reads as a section that goes on.
	if _, err := mt.Attach("MUA0:", AttachOptions{Path: reels[0], Tape: true}); err != nil {
		t.Fatal(err)
	}

	read, err := mt.ReadTapeSaveSets("MUA0:", true, func(string) bool { return true }, true)
	if err != nil || len(read) != 1 || !read[0].Continues || !bytes.Equal(read[0].Blocks, first) {
		t.Errorf("the first reel: %d sets, %v", len(read), err)
	}
}
