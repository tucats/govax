package rms

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/tucats/ods2/ondisk"
)

// TestCreateRecordFileExtendsOnce holds a new volume file's creation
// (createVolumeRecordsAllocated) to docs/PERFORMANCE.md's R5: the file is
// given its blocks in one extension, not one at a time as each block is
// written, so making it writes about one block of the container per
// block of the file, not three (a data block, a bitmap block, the header). It keeps the blocks
// its records use, no more, and an allocation asked for (LIBRARY's)
// still holds; the records read back as written.
func TestCreateRecordFileExtendsOnce(t *testing.T) {
	cases := []struct {
		name    string
		kind    RecordKind
		records [][]byte
		alloc   uint32
	}{
		{name: "TEXT.TXT", kind: TextRecords, records: textRecords(600, 80)},
		{name: "SHORT.TXT", kind: TextRecords, records: textRecords(1, 5)},
		{name: "EMPTY.TXT", kind: TextRecords},
		{name: "IMAGE.EXE", kind: ImageBlocks, records: blockRecords(40)},
		{name: "ALLOC.TXT", kind: TextRecords, records: textRecords(3, 10), alloc: 20},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, vol := newDirectoryTestSession(t)
			spec := "DUA0:[000000]" + tc.name

			writesBefore, _ := s.Mounts.BlocksWritten("DUA0")

			if _, err := s.createVolumeRecordsAllocated(spec, newRecordAttributes(tc.kind, tc.records), tc.records, tc.alloc, ExplicitProfile{}); err != nil {
				t.Fatalf("create: %v", err)
			}

			writesAfter, _ := s.Mounts.BlocksWritten("DUA0")

			root, err := vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
			if err != nil {
				t.Fatal(err)
			}

			entry, err := root.Lookup(tc.name, 0)
			if err != nil {
				t.Fatalf("lookup: %v", err)
			}

			f, err := vol.OpenFID(entry.Fid)
			if err != nil {
				t.Fatal(err)
			}

			used := f.UsedBlocks()
			if want := max(used, tc.alloc); f.Blocks() != want {
				t.Errorf("allocated %d blocks, want %d (used %d, alloc %d)", f.Blocks(), want, used, tc.alloc)
			}

			// A block at a time cost three writes a block (the data, a
			// bitmap block, the header); at once, one, with a few for the
			// header, the directory, and the bitmaps.
			if writes := writesAfter - writesBefore; writes > uint64(used)+20 {
				t.Errorf("%d blocks written for a file of %d: extended a block at a time?", writes, used)
			}

			got, _, err := s.ReadRecordFile(FileLocation{Name: spec}, tc.kind)
			if err != nil {
				t.Fatalf("read back: %v", err)
			}

			if !sameRecords(got, tc.records) {
				t.Errorf("read back %d records, want the %d written", len(got), len(tc.records))
			}
		})
	}
}

// textRecords returns n lines of width characters each.
func textRecords(n, width int) [][]byte {
	records := make([][]byte, n)
	for i := range records {
		records[i] = bytes.Repeat([]byte{byte('A' + i%26)}, width)
		copy(records[i], fmt.Sprintf("%05d ", i))
	}

	return records
}

// blockRecords returns n 512-byte blocks, as an image's.
func blockRecords(n int) [][]byte {
	records := make([][]byte, n)
	for i := range records {
		records[i] = bytes.Repeat([]byte{byte(i)}, ondisk.BlockSize)
	}

	return records
}

// sameRecords reports whether two record lists hold the same records.
func sameRecords(a, b [][]byte) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if !bytes.Equal(a[i], b[i]) {
			return false
		}
	}

	return true
}
