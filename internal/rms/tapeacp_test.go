package rms

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/vmsdef"
)

// The tape ACP (tapeacp.go).

// reelRecords are the records of the .tap file at path, a tape mark as
// nil, to the end of the file (past the end of the data, after a write
// over older records, those records too).
func reelRecords(t *testing.T, path string) [][]byte {
	t.Helper()

	image, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var records [][]byte

	for len(image) >= 4 {
		n := binary.LittleEndian.Uint32(image)
		if n == 0 {
			records = append(records, nil)
			image = image[4:]

			continue
		}

		if n == 0xFFFFFFFF {
			break
		}

		// What a write leaves past the end of the data, as simh does, is
		// old bytes, which may not hold whole records.
		n &= 0x00FFFFFF
		if int(8+n+n&1) > len(image) {
			break
		}

		records = append(records, image[4:4+n])
		image = image[8+n+n&1:]
	}

	return records
}

// tapeFileOnReel is a file as testdata/tp197's files.tap holds it.
type tapeFileOnReel struct {
	h1     *ansilabel.Header1
	h3     *ansilabel.Header3
	h4     *ansilabel.Header4
	blocks [][]byte
}

// filesOnReel are the files of the reel whose records are records.
func filesOnReel(t *testing.T, records [][]byte) []tapeFileOnReel {
	t.Helper()

	var (
		files []tapeFileOnReel
		f     *tapeFileOnReel
		marks int
	)

	for _, r := range records {
		if r == nil {
			marks++

			continue
		}

		l, err := ansilabel.Parse(r)

		switch v := l.(type) {
		case *ansilabel.Header1:
			if v.Kind == ansilabel.KindHeader || v.Kind == "" {
				files = append(files, tapeFileOnReel{h1: v})
				f, marks = &files[len(files)-1], 0
			}
		case *ansilabel.Header3:
			if f != nil && marks == 0 {
				f.h3 = v
			}
		case *ansilabel.Header4:
			if f != nil && marks == 0 {
				f.h4 = v
			}
		default:
			if err != nil && f != nil && marks == 1 {
				f.blocks = append(f.blocks, r)
			}
		}
	}

	return files
}

// labeledUnit is a table with a blank reel in MUA0:, initialized as
// label on today, and mounted as a labeled volume with m's sizes.
func labeledUnit(t *testing.T, label string, today ansilabel.Date, m TapeMount) (*MountTable, *TapeUnit, string) {
	t.Helper()

	path := blankReel(t)
	mt, u := loadedUnit(t, path, false, 0)

	if err := mt.InitializeTape("MUA0:", TapeInitOptions{Label: label, Today: today}); err != nil {
		t.Fatal(err)
	}

	labels, err := mt.ReadTapeLabels("MUA0:")
	if err != nil {
		t.Fatal(err)
	}

	m.Volume, m.Writable, m.Owner = *labels.Volume, true, Ownership{Kind: MountSystem}
	if m.BlockSize == 0 {
		m.BlockSize = 2048
	}

	if err := mt.MountTapeLabeled("MUA0:", m); err != nil {
		t.Fatal(err)
	}

	return mt, u, path
}

// TestTapeACPWritesAsVMS: the files COPY wrote on testdata/tp197's
// files.tap, created again through the ACP with their names, record
// attributes, expiration dates, and blocks, on a volume INITIALIZE
// wrote the same day, make the same reel byte for byte: the first file
// in place of INITIALIZE's empty one, each at the end of the volume, its
// labels and trailers as VMS's.
func TestTapeACPWritesAsVMS(t *testing.T) {
	t.Parallel()

	vms := filepath.Join("..", "..", "testdata", "tp197", "vax", "files.tap")
	files := filesOnReel(t, reelRecords(t, vms))
	if len(files) != 6 {
		t.Fatalf("files.tap has %d files, want 6", len(files))
	}

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, path := labeledUnit(t, "FILES1", today, TapeMount{})

	for _, f := range files {
		name := f.h1.FileID
		if f.h4 != nil {
			name = ansilabel.JoinName(f.h1.FileID, f.h4.NameRest)
		}

		a := &ACPAttributes{}
		copy(a.RecordAttributes[:], f.h3.Attributes[:])

		if !f.h1.Expires.IsZero() {
			a.Expires = vmsdef.Time(f.h1.Expires.Time(time.Local))
		}

		c := TapeCreate{Name: name + ";1", Attributes: a, RecordAttributes: true, Expiration: true, Today: today}

		file, info, err := mt.TapeACPCreate("MUA0:", c, true)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}

		if info.ID.Num != uint16(f.h1.Sequence) || info.Spec != ansilabel.SpecOf(name, 1) {
			t.Errorf("create %s: %+v", name, info)
		}

		for _, b := range f.blocks {
			if r, err := file.Write(b); err != nil || r.Outcome != TapeOK {
				t.Fatalf("write %s: %+v %v", name, r, err)
			}
		}

		if err := file.Deaccess(); err != nil {
			t.Fatalf("deaccess %s: %v", name, err)
		}
	}

	got, want := reelRecords(t, path), reelRecords(t, vms)
	if len(got) != len(want) {
		t.Fatalf("%d records, VMS %d", len(got), len(want))
	}

	for i := range want {
		if !bytes.Equal(got[i], want[i]) || (got[i] == nil) != (want[i] == nil) {
			t.Errorf("record %d:\n%q\nwant\n%q", i, got[i], want[i])
		}
	}
}

// TestTapeACPReads: a lookup finds a file by name, version, wildcard,
// or ID, from the current position, wrapping round, or from the
// beginning, and a wildcard lookup that goes on finds the file after the
// current one; the file's blocks read back, then ENDOFFILE; its
// attributes are its HDR3's, FAT$M_NOSPAN added; a name that isn't there
// is NOSUCHFILE, one without a version BADFILEVER, and one with a
// wildcard but not Wild BADFILENAME; one file is accessed at a time.
func TestTapeACPReads(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, _ := labeledUnit(t, "READ01", today, TapeMount{})

	var fat [32]byte
	fat[0], fat[1] = fatVariable, fatCR
	fat[2] = 80

	for _, name := range []string{"ONE.DAT", "TWO.DAT", "THREE.TXT"} {
		c := TapeCreate{Name: name + ";1", Attributes: &ACPAttributes{RecordAttributes: fat}, RecordAttributes: true, Today: today}

		f, _, err := mt.TapeACPCreate("MUA0:", c, true)
		if err != nil {
			t.Fatal(err)
		}

		for i := range 2 {
			if _, err := f.Write(bytes.Repeat([]byte{name[0] + byte(i)}, 100)); err != nil {
				t.Fatal(err)
			}
		}

		if err := f.Deaccess(); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []struct {
		look TapeLookup
		want string
	}{
		{TapeLookup{Name: "TWO.DAT;1", Rewind: true}, "TWO.DAT;1"},
		{TapeLookup{Name: "ONE.DAT;1"}, "ONE.DAT;1"}, // wraps round
		{TapeLookup{Name: "*.TXT;*", Wild: true}, "THREE.TXT;1"},
		{TapeLookup{ByID: true, ID: FileID{Num: 2}, FindFID: true}, "TWO.DAT;1"},
		{TapeLookup{Name: "T*.*;*", Wild: true, Context: 1}, "THREE.TXT;1"},
		{TapeLookup{Name: "TWO.DAT;0", Rewind: true}, "TWO.DAT;1"},
	} {
		info, err := mt.TapeACPLookup("MUA0:", c.look)
		if err != nil || info.Spec != c.want {
			t.Errorf("lookup %+v: %+v, %v; want %s", c.look, info, err, c.want)
		}
	}

	for name, want := range map[string]error{
		"ONE.DAT;2":  ErrACPNoSuchFile,
		"ONE.DAT;-1": ErrACPNoSuchFile,
		"ONE.DAT":    ErrACPBadVersion,
		"O*.DAT;1":   ErrTapeBadName,
	} {
		if _, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: name, Rewind: true}); !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", name, err, want)
		}
	}

	// From the last file, a wildcard lookup that goes on finds no more.
	if _, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "THREE.TXT;1", Rewind: true}); err != nil {
		t.Fatal(err)
	}

	if _, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "*.*;*", Wild: true, Context: 1}); !errors.Is(err, ErrTapeNoMoreFiles) {
		t.Errorf("past the last file: %v", err)
	}

	info, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "TWO.DAT;1", Rewind: true})
	if err != nil {
		t.Fatal(err)
	}

	f, err := mt.TapeACPAccess("MUA0:", info, TapeAccess{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "ONE.DAT;1"}); !errors.Is(err, ErrACPAccessConflict) {
		t.Errorf("a lookup with a file accessed: %v", err)
	}

	if a := f.Attributes(); a.Name != "TWO.DAT;1" || a.RecordAttributes[0] != fatVariable || a.RecordAttributes[1] != fatCR|fatNoSpan ||
		a.RecordAttributes[2] != 80 || a.BlockSize != 2048 {
		t.Errorf("attributes %+v", a)
	}

	for i := range 2 {
		r, err := f.Read(MaxTapeRead)
		if err != nil || len(r.Data) != 100 || r.Data[0] != 'T'+byte(i) {
			t.Errorf("block %d: %+v %v", i, r, err)
		}
	}

	if _, err := f.Read(MaxTapeRead); !errors.Is(err, ErrACPEndOfFile) {
		t.Errorf("past the end: %v", err)
	}

	if _, err := f.Write([]byte("0123456789ABCDEF")); !errors.Is(err, ErrACPReadOnly) {
		t.Errorf("a write of a file read: %v", err)
	}

	if err := f.Deaccess(); err != nil {
		t.Fatal(err)
	}

	// The current position is past TWO.DAT: THREE.TXT is next.
	if info, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "*.*;*", Wild: true}); err != nil || info.Spec != "THREE.TXT;1" {
		t.Errorf("the next file: %+v, %v", info, err)
	}
}

// TestTapeACPCreates: a create at the beginning of the tape (REWIND)
// writes over every file, and one at the current position over the
// files from there, whether they have expired or not; a name without a
// version is BADFILEVER; a file created without access is closed at
// once; a write access after a file's end adds blocks to it; /NOHDR3
// leaves out HDR3 and HDR4.
func TestTapeACPCreates(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, path := labeledUnit(t, "MAKE01", today, TapeMount{NoHDR3: true})

	create := func(name string, c TapeCreate, blocks int) error {
		c.Name, c.Today = name+";1", today

		f, _, err := mt.TapeACPCreate("MUA0:", c, blocks >= 0)
		if err != nil || blocks < 0 {
			return err
		}

		for range blocks {
			if _, err := f.Write(bytes.Repeat([]byte(name[:1]), 512)); err != nil {
				return err
			}
		}

		return f.Deaccess()
	}

	later := &ACPAttributes{Expires: vmsdef.Time(time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local))}

	for _, c := range []struct {
		name   string
		create TapeCreate
		blocks int
	}{
		{"A.DAT", TapeCreate{}, 1},
		{"B.DAT", TapeCreate{Attributes: later}, 2},
		{"C.DAT", TapeCreate{}, -1}, // created, not accessed: empty
	} {
		if err := create(c.name, c.create, c.blocks); err != nil {
			t.Fatalf("create %s: %v", c.name, err)
		}
	}

	names := func() []string {
		var list []string

		u := mt.TapeUnit("MUA0:")
		_, _, err := scanFiles(u, 1, func(e tapeEntry) bool {
			list = append(list, infoOf(e, 1).Spec)

			return false
		})
		if err != nil {
			t.Fatal(err)
		}

		return list
	}

	if got := names(); len(got) != 3 || got[0] != "A.DAT;1" || got[2] != "C.DAT;1" {
		t.Fatalf("files %q", got)
	}

	for _, r := range reelRecords(t, path) {
		if id := ansilabel.Identify(r); id == "HDR3" || id == "HDR4" {
			t.Fatalf("a mount /NOHDR3 wrote %s", id)
		}
	}

	if _, _, err := mt.TapeACPCreate("MUA0:", TapeCreate{Name: "F.DAT", Today: today}, false); !errors.Is(err, ErrACPBadVersion) {
		t.Errorf("a create without a version: %v", err)
	}

	// B.DAT hasn't expired, but a create there, at the current position,
	// writes over it and C.DAT, as VMS 7.1 wrote over C.DAT
	// (testdata/ans199's A09).
	if _, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "B.DAT;1", Rewind: true}); err != nil {
		t.Fatal(err)
	}

	if err := create("D.DAT", TapeCreate{CurrentPosition: true}, 1); err != nil {
		t.Errorf("a create over B.DAT: %v", err)
	}

	if got := names(); len(got) != 2 || got[1] != "D.DAT;1" {
		t.Fatalf("after the create over B.DAT: %q", got)
	}

	// A write access after A.DAT's end adds to it.
	info, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "A.DAT;1", Rewind: true})
	if err != nil {
		t.Fatal(err)
	}

	f, err := mt.TapeACPAccess("MUA0:", info, TapeAccess{Write: true, Today: today})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.Write(bytes.Repeat([]byte("Z"), 512)); err != nil {
		t.Fatal(err)
	}

	if _, err := f.Read(MaxTapeRead); !errors.Is(err, ErrTapeFileWriting) {
		t.Errorf("a read of a file being written: %v", err)
	}

	if err := f.Deaccess(); err != nil {
		t.Fatal(err)
	}

	if got := names(); len(got) != 1 || got[0] != "A.DAT;1" {
		t.Fatalf("after the append: %q", got)
	}

	var eof1 *ansilabel.Header1

	for _, r := range reelRecords(t, path) {
		if l, err := ansilabel.Parse(r); err == nil {
			if h, ok := l.(*ansilabel.Header1); ok && h.Kind == ansilabel.KindEOF && eof1 == nil {
				eof1 = h
			}
		}
	}

	if eof1 == nil || eof1.BlockCount != 2 {
		t.Errorf("A.DAT's EOF1: %+v", eof1)
	}

	// A create at the beginning writes over everything.
	if err := create("E.DAT", TapeCreate{Rewind: true}, 1); err != nil {
		t.Fatal(err)
	}

	if got := names(); len(got) != 1 || got[0] != "E.DAT;1" {
		t.Errorf("after REWIND: %q", got)
	}
}
