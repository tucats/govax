package backup

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A save set's reader is fuzzed: BACKUP reads save sets a user has
// given them, and a reader that panics on a damaged one would end the
// command (in a multiuser system) or govax (docs/SECURITY.md, finding
// S1-7). Each must give an error, never panic. `go test` runs the seeds,
// real files and their damaged copies; `go test -fuzz FuzzRead
// ./internal/backup` fuzzes.

// fuzzSeeds adds each file's bytes to f, with damaged copies: cut short
// at a few lengths, and with a byte changed here and there.
func fuzzSeeds(f *testing.F, paths ...string) {
	f.Helper()

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			f.Fatal(err)
		}

		f.Add(data)

		for _, n := range []int{1, 2, 7, 64, len(data) / 3, len(data) / 2, len(data) - 1} {
			if n > 0 && n < len(data) {
				f.Add(data[:n])
			}
		}

		for i := 0; i < len(data); i += max(97, len(data)/64) {
			damaged := bytes.Clone(data)
			damaged[i] ^= 0xA5
			f.Add(damaged)
		}
	}
}

// FuzzRead: a whole save set read, with and without /CRC.
func FuzzRead(f *testing.F) {
	fuzzSeeds(f, "../../testdata/backup69/vax/pi.bck")

	f.Fuzz(func(t *testing.T, data []byte) {
		for _, crc := range []bool{false, true} {
			s, err := Read(bytes.NewReader(data), int64(len(data)), Options{CheckCRC: crc})
			if err != nil {
				continue
			}

			// What a restore and BACKUP/COMPARE ask of each file.
			for _, f := range s.Files {
				_ = f.Data()
				_ = f.Missing()
			}
		}
	})
}

// FuzzRecords: one block's records.
func FuzzRecords(f *testing.F) {
	fuzzSeeds(f, "../../testdata/backup69/vax/pi.bck")

	f.Fuzz(func(t *testing.T, data []byte) {
		_ = ParseHeader(data)
		_, _ = Records(data)
	})
}

// TestForgedFileSize: a file whose header claims 2 TB of data reads as
// at most maxFileBlocks blocks, not a request for the memory to hold
// them (docs/SECURITY.md, finding S1-7).
func TestForgedFileSize(t *testing.T) {
	t.Parallel()

	f := &File{}
	f.RecordAttributes[fatEndBlock] = 0xFF // the end-of-file block's high word, ^XFFFF
	f.RecordAttributes[fatEndBlock+1] = 0xFF
	f.runs = []run{{vbn: 1, data: make([]byte, VBNSize)}}

	if f.Used() < 0xFFFE0000 {
		t.Fatalf("the forged header gives %d blocks", f.Used())
	}

	if got := len(f.Data()) / VBNSize; got != maxFileBlocks {
		t.Errorf("Data gave %d blocks, want %d", got, maxFileBlocks)
	}

	if missing := f.Missing(); len(missing) != 1 || missing[0] != (Range{First: 2, Last: maxFileBlocks}) {
		t.Errorf("Missing gave %v", missing)
	}
}

// TestEachBlock: EachBlock gives Data's blocks, every file of every save set
// in testdata/backup69 (b69cut's truncated and b69crcd's damaged ones among
// them), and for the forged file of TestForgedFileSize the block the save
// set has and zeros after it, without Data's buffer.
func TestEachBlock(t *testing.T) {
	t.Parallel()

	names, err := filepath.Glob(filepath.Join(vaxDir, "*.bck"))
	if err != nil || len(names) == 0 {
		t.Fatalf("no save sets: %v", err)
	}

	for _, name := range names {
		s := readSet(t, strings.TrimSuffix(filepath.Base(name), ".bck"), Options{})

		for _, f := range s.Files {
			var got []byte

			err := f.EachBlock(func(vbn uint32, block []byte) error {
				if want := uint32(len(got)/VBNSize) + 1; vbn != want {
					t.Fatalf("%s %s: block %d, want %d", name, f.Name, vbn, want)
				}

				got = append(got, block...)

				return nil
			})
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.Equal(got, f.Data()) || uint32(len(got)/VBNSize) != f.Blocks() {
				t.Errorf("%s %s: EachBlock gave %d bytes unlike Data's %d", name, f.Name, len(got), len(f.Data()))
			}
		}
	}

	f := &File{}
	f.RecordAttributes[fatEndBlock] = 0xFF
	f.RecordAttributes[fatEndBlock+1] = 0xFF
	f.runs = []run{{vbn: 1, data: bytes.Repeat([]byte{7}, VBNSize)}}

	blocks := uint32(0)

	err = f.EachBlock(func(vbn uint32, block []byte) error {
		blocks++

		want := byte(0)
		if vbn == 1 {
			want = 7
		}

		if block[0] != want || block[VBNSize-1] != want {
			t.Fatalf("block %d starts %d", vbn, block[0])
		}

		return nil
	})

	if err != nil || blocks != maxFileBlocks {
		t.Errorf("%d blocks, %v", blocks, err)
	}
}
