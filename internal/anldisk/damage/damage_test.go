package damage

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// sample is a built sample volume's bytes, built once for every test.
var sample = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "damage")
	if err != nil {
		return nil, err
	}

	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "sample.dsk")
	if err := BuildSample(path, "SAMPLE"); err != nil {
		return nil, err
	}

	return os.ReadFile(path)
})

// openSample opens a fresh copy of the sample volume.
func openSample(t *testing.T) *Volume {
	t.Helper()

	data, err := sample()
	if err != nil {
		t.Fatalf("BuildSample: %v", err)
	}

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	v, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	t.Cleanup(func() { _ = v.Close() })

	return v
}

// number looks up spec's file number.
func number(t *testing.T, v *Volume, spec string) uint32 {
	t.Helper()

	n, err := v.Number(spec)
	if err != nil {
		t.Fatalf("Number(%s): %v", spec, err)
	}

	return n
}

// header reads file n's header, which must decode.
func header(t *testing.T, v *Volume, n uint32) ondisk.FileHeader {
	t.Helper()

	h, _, err := v.Header(n)
	if err != nil {
		t.Fatalf("Header(%d): %v", n, err)
	}

	return h
}

func TestSampleShape(t *testing.T) {
	t.Parallel()

	v := openSample(t)

	for _, spec := range []string{SampleSmall1, SampleSmall2, SampleNotes, SampleMany, SampleDeep,
		SampleDirB, SampleDirC, SampleDirD, SampleOne, SampleTwo, "[C]C01.TXT;1", "[C]C40.TXT;1"} {
		fid, err := v.Lookup(spec)
		if err != nil {
			t.Errorf("Lookup(%s): %v", spec, err)

			continue
		}

		h := header(t, v, fid.Number())
		if h.Fid != fid {
			t.Errorf("%s: entry names %v, header is %v", spec, fid, h.Fid)
		}
	}

	if _, err := v.Lookup("[000000]HOLES.DIR;1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("HOLES.DIR is still there: %v", err)
	}

	many := header(t, v, number(t, v, SampleMany))
	if many.ExtensionFid.IsZero() {
		t.Errorf("MANY.DAT has no extension header")
	}

	extents, err := v.Map(many.Fid.Number())
	if err != nil || len(extents) < 80 {
		t.Errorf("MANY.DAT's map: %d extents, %v; want many", len(extents), err)
	}

	d, err := v.readDirectory(number(t, v, SampleDirC))
	if err != nil || len(d.blocks) != 2 {
		t.Errorf("[C] has %d blocks in use, %v; want 2", len(d.blocks), err)
	}
}

func TestBadChecksum(t *testing.T) {
	t.Parallel()

	v := openSample(t)
	n := number(t, v, SampleNotes)

	if err := v.BadChecksum(n); err != nil {
		t.Fatal(err)
	}

	if _, _, err := v.Header(n); err == nil {
		t.Errorf("the header still decodes")
	}
}

func TestHeaderEdits(t *testing.T) {
	t.Parallel()

	v := openSample(t)
	n := number(t, v, SampleNotes)
	future := vmstime.VMSTime(1) << 60

	steps := []struct {
		name  string
		edit  func() error
		check func(h ondisk.FileHeader, raw []byte) bool
	}{
		{"area offsets", func() error { return v.SetAreaOffsets(n, 40, 30, 100, 100) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.MapOffset == 30 && h.IdentOffset == 40 }},
		{"area offsets back", func() error { return v.SetAreaOffsets(n, 40, 100, 255, 255) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.MapOffset == 100 }},
		{"sequence", func() error { return v.SetSequence(n, 77) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.Fid.Seq == 77 }},
		{"back link", func() error { return v.SetBacklink(n, ondisk.Fid{Num: 4, Seq: 4}) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.Backlink.Number() == 4 }},
		{"end of file", func() error { return v.SetEndOfFile(n, 70000, 12) },
			func(h ondisk.FileHeader, _ []byte) bool {
				return h.RecordAttributes.EndOfFileBlock == 70000 && h.RecordAttributes.FirstFreeByte == 12
			}},
		{"high block", func() error { return v.SetHighBlock(n, 99) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.RecordAttributes.HighestBlock == 99 }},
		{"characteristics", func() error { return v.SetCharacteristics(n, ondisk.FchMarkDel, 0) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.FileCharacteristics&ondisk.FchMarkDel != 0 }},
		{"segment", func() error { return v.SetSegment(n, 3) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.SegmentNumber == 3 }},
		{"extension", func() error { return v.SetExtension(n, ondisk.Fid{Num: 300, Seq: 1}) },
			func(h ondisk.FileHeader, _ []byte) bool { return h.ExtensionFid.Number() == 300 }},
		{"creation date", func() error { return v.SetDate(n, Created, future) },
			func(h ondisk.FileHeader, _ []byte) bool {
				id, err := (&h).Ident()

				return err == nil && id.CreationDate == future
			}},
	}

	for _, step := range steps {
		if err := step.edit(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}

		h, raw, err := v.Header(n)
		if err != nil {
			t.Fatalf("%s: the header doesn't decode: %v", step.name, err)
		}

		if !step.check(h, raw) {
			t.Errorf("%s: not changed: %+v", step.name, h)
		}
	}
}

func TestFreeHeader(t *testing.T) {
	t.Parallel()

	v := openSample(t)
	n := number(t, v, SampleOne)

	if err := v.FreeHeader(n); err != nil {
		t.Fatal(err)
	}

	if h := header(t, v, n); h.Fid.Number() != 0 {
		t.Errorf("file number %d, want 0", h.Fid.Number())
	}

	if in, _ := v.IndexBit(n); !in {
		t.Errorf("the index file bitmap bit was cleared")
	}
}

func TestIndexBit(t *testing.T) {
	t.Parallel()

	v := openSample(t)
	n := number(t, v, SampleTwo)

	for _, want := range []bool{false, true} {
		if err := v.SetIndexBit(n, want); err != nil {
			t.Fatal(err)
		}

		if got, err := v.IndexBit(n); err != nil || got != want {
			t.Errorf("IndexBit = %v, %v; want %v", got, err, want)
		}
	}
}

func TestBitmapAndMoveExtent(t *testing.T) {
	t.Parallel()

	v := openSample(t)
	notes := number(t, v, SampleNotes)
	deep := number(t, v, SampleDeep)

	before, _ := v.Map(notes)
	target, _ := v.Map(deep)

	if err := v.MoveExtent(notes, target[0].StartLBN); err != nil {
		t.Fatal(err)
	}

	after, _ := v.Map(notes)
	if after[0].StartLBN != target[0].StartLBN || after[0].Count != before[0].Count {
		t.Errorf("moved extent %+v, want %d blocks at %d", after[0], before[0].Count, target[0].StartLBN)
	}

	lbn := before[0].StartLBN
	for _, want := range []bool{false, true} {
		if err := v.SetBitmap(lbn, 1, want); err != nil {
			t.Fatal(err)
		}

		if got, err := v.Allocated(lbn); err != nil || got != want {
			t.Errorf("Allocated(%d) = %v, %v; want %v", lbn, got, err, want)
		}
	}
}

func TestEntries(t *testing.T) {
	t.Parallel()

	v := openSample(t)

	if err := v.RemoveEntry(SampleSmall1); err != nil {
		t.Fatal(err)
	}

	if _, err := v.Lookup(SampleSmall1); !errors.Is(err, ErrNotFound) {
		t.Errorf("SMALL.TXT;1 is still entered: %v", err)
	}

	if _, err := v.Lookup(SampleSmall2); err != nil {
		t.Errorf("SMALL.TXT;2 went too: %v", err)
	}

	bogus := ondisk.Fid{Num: 500, Seq: 9}
	if err := v.SetEntryFid(SampleNotes, bogus); err != nil {
		t.Fatal(err)
	}

	if fid, _ := v.Lookup(SampleNotes); fid != bogus {
		t.Errorf("NOTES.TXT names %v, want %v", fid, bogus)
	}
}

func TestFirstRecordSize(t *testing.T) {
	t.Parallel()

	v := openSample(t)
	dir := number(t, v, SampleDirD)

	if err := v.SetFirstRecordSize(dir, 1, 3); err != nil {
		t.Fatal(err)
	}

	extents, _ := v.Map(dir)
	raw, _ := v.ReadLBN(extents[0].StartLBN)

	if got := binary.LittleEndian.Uint16(raw); got != 3 {
		t.Errorf("record size %d, want 3", got)
	}
}
