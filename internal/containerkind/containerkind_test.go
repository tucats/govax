package containerkind

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/ods2/diskimage"
	"github.com/tucats/ods2/volume"
)

// identifyFile is Identify of the host file at path.
func identifyFile(t *testing.T, path string) (Kind, Evidence) {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}

	return Identify(f, info.Size())
}

// newDisk makes a container of blocks blocks, initialized as an ODS-2
// volume, and returns its path.
func newDisk(t *testing.T, blocks uint32) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.dsk")

	c, err := diskimage.Create(path, blocks)
	if err != nil {
		t.Fatal(err)
	}

	if err := volume.Initialize(c, volume.InitializeOptions{Label: "KIND"}); err != nil {
		_ = c.Close()

		t.Fatal(err)
	}

	if err := c.Close(); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestIdentifyTapes holds Identify to reels VMS 7.1 wrote on simh (an
// INITIALIZEd tape's labels, BACKUP's save set, a volume set's reels)
// and govax's fixtures, including a reel with no ANSI labels and one
// with a byte changed inside a record.
func TestIdentifyTapes(t *testing.T) {
	t.Parallel()

	for _, path := range []string{
		"../../testdata/tp197/vax/saveset.tap",
		"../../testdata/tp197/fixtures/notansi.tap",
		"../../testdata/ans199/vax/scratch.tap",
		"../../testdata/ans199b/vax/v01.tap",
		"../../testdata/bck201/fixtures/damaged.tap",
		"../../testdata/drv198/fixtures/long.tap",
	} {
		if kind, ev := identifyFile(t, path); kind != Tape || ev != TapeImage {
			t.Errorf("%s: %v (%d), want tape", path, kind, ev)
		}
	}
}

// TestIdentifyDisk holds Identify to a freshly initialized ODS-2
// volume, and to one whose home block's checksums are wrong, which is
// still a disk.
func TestIdentifyDisk(t *testing.T) {
	t.Parallel()

	path := newDisk(t, 400)

	if kind, ev := identifyFile(t, path); kind != Disk || ev != HomeBlock {
		t.Fatalf("an initialized volume: %v (%d), want disk", kind, ev)
	}

	// Spoil the home block's second checksum.
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := f.WriteAt([]byte{0x55, 0xAA}, blockSize+510); err != nil {
		t.Fatal(err)
	}

	_ = f.Close()

	if kind, _ := identifyFile(t, path); kind != Disk {
		t.Errorf("a damaged home block: %v, want disk", kind)
	}
}

// TestIdentifyRawCD holds Identify to a raw CD-ROM sector dump, which
// is a disk, and holds IsRawCD to a size that isn't whole sectors.
func TestIdentifyRawCD(t *testing.T) {
	t.Parallel()

	b := make([]byte, 2*rawCDSectorSize)
	copy(b, []byte{0, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0})

	if kind, ev := Identify(bytes.NewReader(b), int64(len(b))); kind != Disk || ev != RawCD {
		t.Errorf("a raw CD: %v (%d), want disk", kind, ev)
	}

	if IsRawCD(bytes.NewReader(b[:rawCDSectorSize+1]), rawCDSectorSize+1) {
		t.Error("a part sector is a raw CD")
	}
}

// TestIdentifyUnknown holds Identify to what it can't place: an empty
// file (a blank reel), a container of zeros (a disk never initialized,
// or tape marks), random-looking data, and a tape mark first.
func TestIdentifyUnknown(t *testing.T) {
	t.Parallel()

	noise := make([]byte, 8192)
	for i := range noise {
		noise[i] = byte(i*7 + i/13)
	}

	tapeMarkFirst := make([]byte, 0, 100)
	tapeMarkFirst = binary.LittleEndian.AppendUint32(tapeMarkFirst, 0)
	tapeMarkFirst = append(tapeMarkFirst, record(80)...)

	for name, b := range map[string][]byte{
		"empty":           nil,
		"zeros":           make([]byte, 400*blockSize),
		"noise":           noise,
		"tape mark first": tapeMarkFirst,
	} {
		if kind, ev := Identify(bytes.NewReader(b), int64(len(b))); kind != Unknown || ev != NoEvidence {
			t.Errorf("%s: %v (%d), want unknown", name, kind, ev)
		}
	}
}

// TestIdentifyShortTape holds Identify to a tape of one record and its
// end, fewer objects than tapeObjects, and to one whose record's
// trailing length is wrong.
func TestIdentifyShortTape(t *testing.T) {
	t.Parallel()

	one := record(80)
	if kind, _ := Identify(bytes.NewReader(one), int64(len(one))); kind != Tape {
		t.Errorf("one record: %v, want tape", kind)
	}

	bad := record(80)
	bad[len(bad)-1] = 1

	if kind, _ := Identify(bytes.NewReader(bad), int64(len(bad))); kind != Unknown {
		t.Errorf("a bad trailing length: %v, want unknown", kind)
	}
}

// TestParseClass holds ParseClass to the two classes in any case and
// refuses anything else.
func TestParseClass(t *testing.T) {
	t.Parallel()

	for s, want := range map[string]Kind{"disk": Disk, "DISK": Disk, "Tape": Tape, "tape": Tape} {
		if got, err := ParseClass(s); err != nil || got != want {
			t.Errorf("ParseClass(%q) = %v, %v; want %v", s, got, err, want)
		}
	}

	for _, s := range []string{"", "reel", "disks", " tape"} {
		if _, err := ParseClass(s); err == nil {
			t.Errorf("ParseClass(%q) is no error", s)
		}
	}
}

// record is one SIMH record of n bytes (n even), framed by its length
// words.
func record(n int) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(n))
	b = append(b, bytes.Repeat([]byte{'V'}, n)...)

	return binary.LittleEndian.AppendUint32(b, uint32(n))
}

// TestSimhFooter: the probe's simh disk images end with simh's block of
// metadata, which isn't the disk's (testdata/inc202's target.dsk: 2401
// blocks, the RX33's 2400 and the footer); a disk with none, and a reel,
// haven't one.
func TestSimhFooter(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "inc202", "vax", "target.dsk"))
	if err != nil {
		t.Fatal(err)
	}

	if !HasSimhFooter(bytes.NewReader(data), int64(len(data))) {
		t.Error("target.dsk's footer not found")
	}

	bare := data[:2400*512]
	if HasSimhFooter(bytes.NewReader(bare), int64(len(bare))) {
		t.Error("a footer found in the disk's blocks alone")
	}

	reel, err := os.ReadFile(filepath.Join("..", "..", "testdata", "inc202", "vax", "phys.tap"))
	if err != nil {
		t.Fatal(err)
	}

	if HasSimhFooter(bytes.NewReader(reel), int64(len(reel))) {
		t.Error("a footer found on a reel")
	}
}
