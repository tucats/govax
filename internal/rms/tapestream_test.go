package rms

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/ods2/ondisk"
)

// A tape file's records (tapestream.go).

// blockList is a tapeBlocks over a list of blocks: Read gives them in
// turn, then ENDOFFILE, and Write keeps what is written.
type blockList struct {
	blocks  [][]byte
	next    int
	written [][]byte
}

func (b *blockList) Read(size int) (TapeResult, error) {
	if b.next >= len(b.blocks) {
		return TapeResult{}, ErrACPEndOfFile
	}

	data := b.blocks[b.next]
	b.next++

	return TapeResult{Outcome: TapeOK, Count: len(data), Data: data}, nil
}

func (b *blockList) Write(data []byte) (TapeResult, error) {
	b.written = append(b.written, bytes.Clone(data))

	return TapeResult{Outcome: TapeOK, Count: len(data)}, nil
}

// fatOf is a $FATDEF area of format, attributes rat, and record size.
func fatOf(format ondisk.RecordFormat, rat byte, size int) (fat [32]byte) {
	fat[0], fat[1] = byte(format), rat
	binary.LittleEndian.PutUint16(fat[2:], uint16(size))

	return fat
}

// streamRecords are every record of a stream reading blocks.
func streamRecords(t *testing.T, s *TapeStream) [][]byte {
	t.Helper()

	var records [][]byte

	for {
		rec, err := s.Get()
		if errors.Is(err, ErrACPEndOfFile) {
			return records
		}

		if err != nil {
			t.Fatal(err)
		}

		records = append(records, bytes.Clone(rec))
	}
}

// writeStream writes records through a stream for fat and gives the
// blocks written.
func writeStream(t *testing.T, fat [32]byte, blockSize int, records [][]byte) [][]byte {
	t.Helper()

	out := &blockList{}

	s, err := newTapeStream(out, fat, blockSize)
	if err != nil {
		t.Fatal(err)
	}

	for _, r := range records {
		if err := s.Put(r); err != nil {
			t.Fatalf("put %q: %v", r, err)
		}
	}

	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}

	return out.written
}

// TestTapeStreamAsVMS: each file of testdata/tp197's files.tap, read
// by its HDR3's record attributes, gives the records VMS's COPY wrote
// (TP197T.TXT's lines, its LF taken off; the binary records whole), and
// those records written back make VMS's blocks byte for byte: D records
// with their counts, the block padded with circumflexes; fixed records
// packed, the last block short; undefined pieces packed.
func TestTapeStreamAsVMS(t *testing.T) {
	t.Parallel()

	dir := filepath.Join("..", "..", "testdata", "tp197")
	files := filesOnReel(t, reelRecords(t, filepath.Join(dir, "vax", "files.tap")))

	text, err := os.ReadFile(filepath.Join(dir, "TP197T.TXT"))
	if err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")

	binary512, err := os.ReadFile(filepath.Join(dir, "tp197b.bin"))
	if err != nil {
		t.Fatal(err)
	}

	for _, f := range files {
		name := f.h1.FileID
		fat := f.h3.Attributes

		s, err := newTapeStream(&blockList{blocks: f.blocks}, fat, 2048)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		records := streamRecords(t, s)

		switch strings.TrimSpace(name) {
		case "TP197T.TXT", "TP197V.TXT", "TP197_A_LONGER_NA":
			if len(records) != len(lines) {
				t.Fatalf("%s: %d records, want %d", name, len(records), len(lines))
			}

			for i, l := range lines {
				if string(records[i]) != l {
					t.Errorf("%s record %d: %q, want %q", name, i, records[i], l)
				}
			}
		case "TP197B.BIN":
			// A block read back is one record; written from the disk
			// file's four 512-byte blocks, it is VMS's one block.
			if len(records) != 1 || !bytes.Equal(records[0], binary512) {
				t.Errorf("%s: %d records", name, len(records))
			}

			var pieces [][]byte
			for i := 0; i < len(binary512); i += 512 {
				pieces = append(pieces, binary512[i:i+512])
			}

			if got := writeStream(t, fat, 2048, pieces); len(got) != 1 || !bytes.Equal(got[0], f.blocks[0]) {
				t.Errorf("%s: the disk's pieces written are %d blocks", name, len(got))
			}
		case "TPVAL.EXE":
			if len(records) != 6 {
				t.Errorf("%s: %d records, want 6", name, len(records))
			}
		case "TPVAL.OBJ":
			if len(records) != 24 {
				t.Errorf("%s: %d records, want 24", name, len(records))
			}
		}

		got := writeStream(t, fat, 2048, records)
		if len(got) != len(f.blocks) {
			t.Fatalf("%s: %d blocks, VMS %d", name, len(got), len(f.blocks))
		}

		for i := range got {
			if !bytes.Equal(got[i], f.blocks[i]) {
				t.Errorf("%s block %d:\n%q\nwant\n%q", name, i, got[i], f.blocks[i])
			}
		}
	}
}

// TestTapeStreamBlocks: a D record that doesn't fit what is left of a
// block starts the next block, the first padded; a record a block
// can't hold is RSZ, as a fixed record of the wrong size is; a fixed
// record size larger than a block is refused; the stream formats'
// terminators are added and taken off; padding after fixed records is
// skipped; a bad count is RER.
func TestTapeStreamBlocks(t *testing.T) {
	t.Parallel()

	variable := fatOf(ondisk.RecordFormatVariable, 2, 0)

	t.Run("spill", func(t *testing.T) {
		got := writeStream(t, variable, 20, [][]byte{[]byte("ABCDEFGHIJ"), []byte("KLMNOP")})
		want := []string{"0014ABCDEFGHIJ^^^^^^", "0010KLMNOP^^^^^^^^^^"}

		if len(got) != len(want) {
			t.Fatalf("%q", got)
		}

		for i := range want {
			if string(got[i]) != want[i] {
				t.Errorf("block %d: %q, want %q", i, got[i], want[i])
			}
		}

		s, _ := newTapeStream(&blockList{blocks: got}, variable, 20)
		if recs := streamRecords(t, s); len(recs) != 2 || string(recs[1]) != "KLMNOP" {
			t.Errorf("read back: %q", recs)
		}
	})

	t.Run("sizes", func(t *testing.T) {
		s, _ := newTapeStream(&blockList{}, variable, 20)
		if s.MaxRecord() != 16 {
			t.Errorf("MaxRecord %d, want 16", s.MaxRecord())
		}

		if err := s.Put(make([]byte, 17)); !errors.Is(err, ErrTapeRecordSize) {
			t.Errorf("17 bytes in 20: %v", err)
		}

		big, _ := newTapeStream(&blockList{}, variable, 20000)
		if big.MaxRecord() != 9995 {
			t.Errorf("MaxRecord %d, want 9995", big.MaxRecord())
		}

		fixed, _ := newTapeStream(&blockList{}, fatOf(ondisk.RecordFormatFixed, 0, 8), 20)
		if err := fixed.Put(make([]byte, 7)); !errors.Is(err, ErrTapeRecordSize) {
			t.Errorf("7 bytes for 8: %v", err)
		}

		if _, err := newTapeStream(&blockList{}, fatOf(ondisk.RecordFormatFixed, 0, 21), 20); !errors.Is(err, ErrTapeRecordSize) {
			t.Errorf("21 in 20: %v", err)
		}

		lf, _ := newTapeStream(&blockList{}, fatOf(ondisk.RecordFormatStreamCRLF, 2, 0), 20)
		if lf.MaxRecord() != 14 {
			t.Errorf("Stream MaxRecord %d, want 14", lf.MaxRecord())
		}
	})

	// Fixed records: a block a record doesn't fit is padded, the last
	// block left short (testdata/rms200's rms.tap: FIX.DAT).
	t.Run("fixed", func(t *testing.T) {
		fat := fatOf(ondisk.RecordFormatFixed, 0, 8)

		got := writeStream(t, fat, 20, [][]byte{[]byte("AAAAAAAA"), []byte("BBBBBBBB"), []byte("CCCCCCCC")})
		if len(got) != 2 || string(got[0]) != "AAAAAAAABBBBBBBB^^^^" || string(got[1]) != "CCCCCCCC" {
			t.Errorf("%q", got)
		}

		s, _ := newTapeStream(&blockList{blocks: [][]byte{[]byte("AAAAAAAABBBBBBBB^^^^")}}, fat, 20)
		if recs := streamRecords(t, s); len(recs) != 2 || string(recs[1]) != "BBBBBBBB" {
			t.Errorf("read back: %q", recs)
		}
	})

	// Undefined records are packed, whole records to a block, each block
	// filled out by what the buffer held, zeros at first (testdata/
	// rms200's scratch.tap: U.BIN; rms.tap: UDF.DAT), and a block read
	// back is one record.
	t.Run("undefined", func(t *testing.T) {
		fat := fatOf(ondisk.RecordFormatUndefined, 0, 0)

		got := writeStream(t, fat, 8, [][]byte{[]byte("AAAAAA"), []byte("BBB")})
		if len(got) != 2 || string(got[0]) != "AAAAAA\x00\x00" || string(got[1]) != "BBBAAA\x00\x00" {
			t.Errorf("%q", got)
		}

		s, _ := newTapeStream(&blockList{blocks: got}, fat, 8)
		if recs := streamRecords(t, s); len(recs) != 2 || len(recs[1]) != 8 {
			t.Errorf("read back: %q", recs)
		}
	})

	t.Run("terminators", func(t *testing.T) {
		for _, c := range []struct {
			format ondisk.RecordFormat
			want   string
		}{
			{ondisk.RecordFormatStreamLF, "0007AB\n^^^^^"},
			{ondisk.RecordFormatStreamCR, "0007AB\r^^^^^"},
			{ondisk.RecordFormatStreamCRLF, "0008AB\r\n^^^^"},
			{ondisk.RecordFormatVFC, "0006AB^^^^^^"},
		} {
			fat := fatOf(c.format, 2, 0)

			got := writeStream(t, fat, 12, [][]byte{[]byte("AB")})
			if len(got) != 1 || string(got[0]) != c.want {
				t.Errorf("format %d: %q, want %q", c.format, got, c.want)

				continue
			}

			s, _ := newTapeStream(&blockList{blocks: got}, fat, 12)
			if recs := streamRecords(t, s); len(recs) != 1 || string(recs[0]) != "AB" {
				t.Errorf("format %d read back: %q", c.format, recs)
			}
		}
	})

	t.Run("bad counts", func(t *testing.T) {
		for _, block := range []string{"00X4AB", "0003ABC", "0099AB"} {
			s, _ := newTapeStream(&blockList{blocks: [][]byte{[]byte(block)}}, variable, 2048)
			if _, err := s.Get(); !errors.Is(err, ErrTapeBadRecord) {
				t.Errorf("%q: %v", block, err)
			}
		}
	})
}

// TestTapeStreamOnTape: records written through a TapeFile's stream on
// a labeled volume read back through a new access's stream, the file's
// blocks D records padded to the mount's block size.
func TestTapeStreamOnTape(t *testing.T) {
	t.Parallel()

	today := ansilabel.Date{Year: 2026, Day: 354}
	mt, _, _ := labeledUnit(t, "STREAM", today, TapeMount{BlockSize: 512})

	a := &ACPAttributes{RecordAttributes: fatOf(ondisk.RecordFormatVariable, 2, 0)}
	c := TapeCreate{Name: "S.TXT;1", Attributes: a, RecordAttributes: true, Today: today}

	file, _, err := mt.TapeACPCreate("MUA0:", c, true)
	if err != nil {
		t.Fatal(err)
	}

	s, err := file.Stream()
	if err != nil {
		t.Fatal(err)
	}

	want := make([]string, 40)
	for i := range want {
		want[i] = strings.Repeat(string(rune('A'+i%26)), i*3)
		if err := s.Put([]byte(want[i])); err != nil {
			t.Fatal(err)
		}
	}

	if err := s.Flush(); err != nil {
		t.Fatal(err)
	}

	if err := file.Deaccess(); err != nil {
		t.Fatal(err)
	}

	info, err := mt.TapeACPLookup("MUA0:", TapeLookup{Name: "S.TXT;0", Rewind: true})
	if err != nil {
		t.Fatal(err)
	}

	file, err = mt.TapeACPAccess("MUA0:", info, TapeAccess{Today: today})
	if err != nil {
		t.Fatal(err)
	}

	s, err = file.Stream()
	if err != nil {
		t.Fatal(err)
	}

	if s.BlockSize() != 512 {
		t.Errorf("block size %d", s.BlockSize())
	}

	got := streamRecords(t, s)
	if len(got) != len(want) {
		t.Fatalf("%d records, want %d", len(got), len(want))
	}

	for i := range want {
		if string(got[i]) != want[i] {
			t.Errorf("record %d: %q", i, got[i])
		}
	}

	if err := file.Deaccess(); err != nil {
		t.Fatal(err)
	}
}
