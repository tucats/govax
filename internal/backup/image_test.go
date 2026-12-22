package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestImageRecordsAsVMS reads VMS 7.1's image save set
// (testdata/inc202's FULL.BCK) and writes its summary, volume summary,
// and file ID records again from what was read: each must be VMS's,
// byte for byte, once padded as a record is.
func TestImageRecordsAsVMS(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "inc202", "vax", "full.bck"))
	if err != nil {
		t.Fatal(err)
	}

	set, err := Read(bytes.NewReader(data), int64(len(data)), Options{})
	if err != nil {
		t.Fatal(err)
	}

	if set.Summary.VolumeCount != 1 || set.Summary.VolumeSetName != "            " {
		t.Errorf("the summary's volume set: %q, %d volumes", set.Summary.VolumeSetName, set.Summary.VolumeCount)
	}

	if len(set.Volumes) != 1 || len(set.FileIDs) != 1 {
		t.Fatalf("%d volume summaries, %d file ID records", len(set.Volumes), len(set.FileIDs))
	}

	ids := set.FileIDs[0]
	if ids.RVN != 1 || ids.First != 1 || len(ids.Sequences) != 61 || ids.Sequences[9] != 10 || ids.Sequences[24] != 1 || ids.Sequences[25] != 0 {
		t.Errorf("the file IDs: %+v", ids)
	}

	records, err := Records(data[:set.Summary.BlockSize])
	if err != nil {
		t.Fatal(err)
	}

	pad := func(b []byte) []byte { return append(b, make([]byte, (16-len(b)%16)%16)...) }

	for i, c := range []struct {
		kind RecordType
		body []byte
	}{
		{RecordSummary, EncodeSummary(set.Summary)},
		{RecordVolume, EncodeVolumeSummary(set.Volumes[0])},
		{RecordFileID, EncodeFileIDs(ids)},
	} {
		if records[i].Type != c.kind {
			t.Fatalf("record %d is type %d, not %d", i, records[i].Type, c.kind)
		}

		if got := pad(c.body); !bytes.Equal(got, records[i].Body) {
			t.Errorf("record %d (type %d):\n% x\nVMS's:\n% x", i, c.kind, got, records[i].Body)
		}
	}

	// The file records of the master file directory and the lost file:
	// no DIR_STATUS for the one, no directory attributes for the other.
	for _, f := range set.Files {
		switch f.Attributes.Name {
		case "[000000]000000.DIR;1", "[]LOST.TXT;1":
			a := f.Attributes
			a.Lost = f.Attributes.Name == "[]LOST.TXT;1"

			if got, want := pad(EncodeAttributes(a)), encodedList(a.List); !bytes.Equal(got, want) {
				t.Errorf("%s:\n% x\nVMS's:\n% x", a.Name, got, want)
			}
		}
	}
}

// encodedList is an attribute list as read, written back.
func encodedList(list []Attribute) []byte {
	a := newAttributeWriter()
	for _, at := range list {
		a.bytes(at.Type, at.Value)
	}

	return append(a.b, make([]byte, (16-len(a.b)%16)%16)...)
}

// TestFileIDsDivided writes a file ID table too large for one block in
// several records, and reads it back whole.
func TestFileIDsDivided(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	w, err := NewWriter(&out, Summary{Name: "X.BCK", BlockSize: MinBlockSize, GroupSize: 0, Buffers: 1}, false)
	if err != nil {
		t.Fatal(err)
	}

	seqs := make([]uint16, 3000)
	for i := range seqs {
		seqs[i] = uint16(i%7 + 1)
	}

	if err := w.AddFileIDs(FileIDTable{RVN: 1, First: 1, Sequences: seqs}); err != nil {
		t.Fatal(err)
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	set, err := Read(bytes.NewReader(out.Bytes()), int64(out.Len()), Options{})
	if err != nil {
		t.Fatal(err)
	}

	var got []uint16

	next := uint16(1)

	for _, t1 := range set.FileIDs {
		if t1.First != next {
			t.Fatalf("a record starts at %d, not %d", t1.First, next)
		}

		got = append(got, t1.Sequences...)
		next += uint16(len(t1.Sequences))
	}

	if len(set.FileIDs) < 2 || len(got) != len(seqs) {
		t.Fatalf("%d records, %d sequence numbers", len(set.FileIDs), len(got))
	}

	for i := range seqs {
		if got[i] != seqs[i] {
			t.Fatalf("sequence %d: %d, not %d", i, got[i], seqs[i])
		}
	}
}
