package backup

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"testing"
)

// reelBlocks is the save set blocks of a simh tape image, every record
// of size bytes (labels are 80), in order.
func reelBlocks(t *testing.T, path string, size int) []byte {
	t.Helper()

	reel, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("no reel: %v", err)
	}

	var blocks []byte

	for at := 0; at+4 <= len(reel); {
		n := int(binary.LittleEndian.Uint32(reel[at:]))
		at += 4

		if n == 0 || n == 0xFFFFFFFF {
			continue
		}

		n &= 0xFFFFFF
		if at+n > len(reel) {
			break
		}

		if n == size {
			blocks = append(blocks, reel[at:at+n]...)
		}

		at += n + n&1 + 4
	}

	return blocks
}

// fakeReels is a VolumeOutput whose volumes end after so many blocks
// each, keeping each volume's bytes.
type fakeReels struct {
	blockSize int
	ends      []int // the blocks each volume holds before its end
	volumes   []bytes.Buffer
}

func (f *fakeReels) Write(b []byte) (int, error) {
	if len(f.volumes) == 0 {
		f.volumes = make([]bytes.Buffer, 1)
	}

	return f.volumes[len(f.volumes)-1].Write(b)
}

func (f *fakeReels) AtEnd() bool {
	n := len(f.volumes) - 1

	return n < len(f.ends) && f.volumes[n].Len() >= f.ends[n]*f.blockSize
}

func (f *fakeReels) NextVolume() error {
	f.volumes = append(f.volumes, bytes.Buffer{})

	return nil
}

// TestVolumesAcrossReels reads VMS 7.1's save set across two reels
// (testdata/bck201's mv1.tap and mv2.tap) as one save set, then writes
// it again with volume 1 ending where VMS's reel did, after block 122
// reached the end of tape, and wants VMS's blocks back on each volume:
// volume 1's last short group ended early by its redundancy block,
// volume 2 begun by a block of the summary alone, its groups begun
// anew, and no redundancy block after its short last group.
func TestVolumesAcrossReels(t *testing.T) {
	const size = 8192

	mv1 := reelBlocks(t, "../../testdata/bck201/vax/mv1.tap", size)
	mv2 := reelBlocks(t, "../../testdata/bck201/vax/mv2.tap", size)

	if len(mv1)/size != 123 || len(mv2)/size != 83 {
		t.Fatalf("reels of %d and %d blocks, want 123 and 83", len(mv1)/size, len(mv2)/size)
	}

	s, err := ReadVolumes([][]byte{mv1, mv2}, Options{CheckCRC: true})
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, f := range s.Files {
		names = append(names, f.Name)

		if m := f.Missing(); len(m) > 0 {
			t.Errorf("%s misses %v", f.Name, m)
		}
	}

	if want := []string{"[BCK201]BIG1.DAT;1", "[BCK201]BIG2.DAT;1"}; !slices.Equal(names, want) {
		t.Fatalf("files %v, want %v", names, want)
	}

	if s.Volume != 1 || s.Blocks != 206 || len(s.Recovered) != 0 || len(s.Lost) != 0 {
		t.Errorf("volume %d, %d blocks, recovered %v, lost %v", s.Volume, s.Blocks, s.Recovered, s.Lost)
	}

	reels := &fakeReels{blockSize: size, ends: []int{122}}

	w, err := NewWriter(reels, s.Summary, false)
	if err != nil {
		t.Fatal(err)
	}

	w.Volumes = reels

	var saved []string

	w.Saved = func(name string) { saved = append(saved, name) }

	for i, f := range s.Files {
		if i > 0 {
			if err := w.EndBlock(); err != nil {
				t.Fatal(err)
			}
		}

		if err := w.Add(f.Attributes, f.Flags, f.Data()); err != nil {
			t.Fatal(err)
		}

		// BIG1 is reported saved as the volume ends, before BIG2's last
		// block is made.
		if i == 0 && len(reels.volumes) > 1 {
			t.Errorf("volume 2 begun before BIG2")
		}
	}

	if !slices.Equal(saved, names[:1]) {
		t.Errorf("saved %v before the end, want %v", saved, names[:1])
	}

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	if len(reels.volumes) != 2 {
		t.Fatalf("%d volumes, want 2", len(reels.volumes))
	}

	// VMS split BIG1.DAT's data at VBN 922 in block 68, two records in
	// one block, where govax writes one: the file's extents on the simh
	// disk, presumably, which a save set doesn't record (the phase doc's
	// follow-ups). Block 68 holds the same blocks, and 77 is its group's
	// redundancy block; every other block is VMS's byte for byte.
	split := map[int]bool{68: true, 77: true}

	for i, want := range [][]byte{mv1, mv2} {
		got := reels.volumes[i].Bytes()
		if len(got) != len(want) {
			t.Errorf("volume %d: %d blocks, want %d", i+1, len(got)/size, len(want)/size)

			continue
		}

		for b := 0; b < len(want)/size; b++ {
			g, w := got[b*size:(b+1)*size], want[b*size:(b+1)*size]

			switch {
			case i == 0 && split[b+1]:
				if b+1 == 68 && !slices.Equal(vbnBlocks(t, g), vbnBlocks(t, w)) {
					t.Errorf("volume 1 block 68 holds other blocks than VMS's")
				}
			case !bytes.Equal(g, w):
				at := 0
				for at < size && g[at] == w[at] {
					at++
				}

				t.Errorf("volume %d block %d differs from byte %d", i+1, b+1, at)
			}
		}
	}

	// Volume 2 alone: its summary, the volume's number, no file.
	alone, err := ReadVolumes([][]byte{mv2}, Options{CheckCRC: true})
	if err != nil {
		t.Fatal(err)
	}

	if alone.Volume != 2 || len(alone.Files) != 0 || alone.Summary.Name != "MV.BCK" {
		t.Errorf("volume 2 alone: volume %d, %d files, summary %q", alone.Volume, len(alone.Files), alone.Summary.Name)
	}
}

// vbnBlocks is the virtual blocks a block's data records hold: the
// first record's address, then every record's bytes, joined in order.
func vbnBlocks(t *testing.T, block []byte) []byte {
	t.Helper()

	records, err := Records(block)
	if err != nil {
		t.Fatal(err)
	}

	var out []byte

	for _, r := range records {
		if r.Type == RecordVBN {
			if out == nil {
				out = binary.LittleEndian.AppendUint32(out, r.Address)
			}

			out = append(out, r.Body...)
		}
	}

	return out
}
