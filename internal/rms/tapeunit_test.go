package rms

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/tapeimage"
)

// The tape unit (tapeunit.go).

// tapeObject is one object for makeReel: a record of Size bytes
// (flagged if Flag), or a tape mark when Mark.
type tapeObject struct {
	Size       int
	Flag, Mark bool
}

// pattern is a record of n bytes whose bytes count up from seed, so a
// test can tell one record from another.
func pattern(n int, seed byte) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = seed + byte(i)
	}

	return b
}

// makeReel writes objs to a new .tap file and returns its path; record i
// is pattern(Size, i).
func makeReel(t *testing.T, objs []tapeObject) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "reel.tap")

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	tape, _, err := tapeimage.Open(f, tapeimage.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for i, o := range objs {
		if o.Mark {
			_, err = tape.WriteTapeMark()
		} else {
			_, err = tape.WriteRecord(pattern(o.Size, byte(i)), o.Flag)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	return path
}

// loadedUnit attaches the reel at path to MUA0: (write-locked if locked,
// with capacity bytes) and returns its unit, acknowledged.
func loadedUnit(t *testing.T, path string, locked bool, capacity int64) (*MountTable, *TapeUnit) {
	t.Helper()

	mt := NewMountTable()

	t.Cleanup(func() { _ = mt.DetachAll() })

	if _, err := mt.Attach("MUA0:", AttachOptions{Path: path, Tape: true, WriteLocked: locked, Capacity: capacity}); err != nil {
		t.Fatal(err)
	}

	u := mt.TapeUnit("_MUA0:")
	if r := u.PackAck(); r.Outcome != TapeOK {
		t.Fatalf("PackAck = %v", r.Outcome)
	}

	return mt, u
}

// expect checks one result's outcome and count.
func expect(t *testing.T, what string, r TapeResult, err error, outcome TapeOutcome, count int) {
	t.Helper()

	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}

	if r.Outcome != outcome || r.Count != count {
		t.Errorf("%s = %v, %d; want %v, %d", what, r.Outcome, r.Count, outcome, count)
	}
}

// TestTapeUnit_validity: an empty drive refuses everything with
// TapeNoReel; a loaded one, until PackAck, with TapeNotValid; the unit is
// the same whichever way its drive is named; an unload takes the reel
// out, and leaves the density as it was.
func TestTapeUnit_validity(t *testing.T) {
	t.Parallel()

	mt := NewMountTable()
	u := mt.TapeUnit("MUA0:")

	if mt.TapeUnit("_mua0") != u {
		t.Error("TapeUnit gave two units for one drive")
	}

	if r := u.PackAck(); r.Outcome != TapeNoReel {
		t.Errorf("PackAck of an empty drive = %v, want no reel", r.Outcome)
	}

	r, err := u.Read(false, 2048)
	expect(t, "Read of an empty drive", r, err, TapeNoReel, 0)

	path := makeReel(t, nil)
	if _, err := mt.Attach("MUA0", AttachOptions{Path: path, Tape: true}); err != nil {
		t.Fatal(err)
	}

	if s := u.State(); !s.Loaded || s.Valid || s.Used || s.Density != TapeDensitySensed || s.BOT {
		t.Errorf("a loaded, unacknowledged drive's state = %+v", s)
	}

	r, err = u.Write(pattern(20, 0))
	expect(t, "Write before PackAck", r, err, TapeNotValid, 0)

	u.PackAck()

	if s := u.State(); !s.Valid || !s.Used || !s.Acknowledged || !s.BOT || s.Density != TapeDensitySensed {
		t.Errorf("after PackAck: %+v", s)
	}

	// The first record written at BOT sets the density; a sense sets it
	// back, and a set sets it again.
	r, err = u.Write(pattern(20, 0))
	expect(t, "Write after PackAck", r, err, TapeOK, 20)

	if s := u.State(); s.Density != TapeDensitySet {
		t.Errorf("the density after the first write at BOT = %d, want %d", s.Density, TapeDensitySet)
	}

	u.Sensed()
	u.Rewind()

	if r, _ := u.Read(false, 2048); r.Outcome != TapeOK || u.State().Density != TapeDensitySensed {
		t.Errorf("a second read at BOT: %v, density %d; want the density unchanged", r.Outcome, u.State().Density)
	}

	u.SetCharacteristics()

	if s := u.State(); s.Density != TapeDensitySet {
		t.Errorf("the density after a set = %d", s.Density)
	}

	// An AVAILABLE ends the volume's validity, not its acknowledgment.
	u.Available()

	if s := u.State(); s.Valid || !s.Acknowledged || !s.BOT {
		t.Errorf("after Available: %+v", s)
	}

	u.PackAck()

	r, err = u.Unload()
	expect(t, "Unload", r, err, TapeOK, 0)

	if _, ok := mt.AttachmentOf("MUA0"); ok {
		t.Error("the reel is still attached after the unload")
	}

	if s := u.State(); s.Loaded || s.Valid || s.Acknowledged || !s.Used || s.Density != TapeDensitySet {
		t.Errorf("after the unload: %+v", s)
	}
}

// TestTapeUnit_readWrite writes records and tape marks, then reads them
// back forward and in reverse: tape marks, BOT, an overrun, and the end
// of the data, which loses the position until a rewind, though reads and
// writes go on.
func TestTapeUnit_readWrite(t *testing.T) {
	t.Parallel()

	_, u := loadedUnit(t, makeReel(t, nil), false, 0)

	rec1, rec2 := pattern(100, 1), pattern(81, 2)

	r, err := u.Write(rec1)
	expect(t, "Write 1", r, err, TapeOK, 100)
	r, err = u.Write(rec2)
	expect(t, "Write 2", r, err, TapeOK, 81)
	r, err = u.WriteTapeMark()
	expect(t, "WriteTapeMark", r, err, TapeOK, 0)

	if !u.Rewind().Outcome.ok() || !u.State().BOT {
		t.Fatal("Rewind didn't reach BOT")
	}

	r, err = u.Read(false, 2048)
	expect(t, "Read 1", r, err, TapeOK, 100)

	if !bytes.Equal(r.Data, rec1) {
		t.Error("Read 1's data differs from what was written")
	}

	r, err = u.Read(false, 50)
	expect(t, "Read 2 into 50 bytes", r, err, TapeOverrun, 81)

	if !bytes.Equal(r.Data, rec2) {
		t.Error("an overrun's data isn't the whole record")
	}

	r, err = u.Read(false, 2048)
	expect(t, "Read of the tape mark", r, err, TapeMark, 0)

	if !u.State().EOF {
		t.Error("EOF isn't set after reading a tape mark")
	}

	r, err = u.Read(true, 2048)
	expect(t, "Read reverse of the tape mark", r, err, TapeMark, 0)
	r, err = u.Read(true, 2048)
	expect(t, "Read reverse 2", r, err, TapeOK, 81)

	if u.State().EOF {
		t.Error("EOF is still set after reading a record")
	}

	r, err = u.Read(true, 2048)
	expect(t, "Read reverse 1", r, err, TapeOK, 100)

	if u.State().BOT {
		t.Error("BOT is reported before an operation has met it")
	}

	r, err = u.Read(true, 2048)
	expect(t, "Read reverse at BOT", r, err, TapeBOT, 0)

	if !u.State().BOT {
		t.Error("BOT isn't set at the beginning of the tape")
	}

	// Past the tape mark is the end of the data: a data error, and the
	// position lost, which only a rewind ends.
	if r, _ := u.SkipFiles(1); r.Outcome != TapeOK || r.Count != 1 {
		t.Fatalf("SkipFiles(1) = %v, %d", r.Outcome, r.Count)
	}

	r, err = u.Read(false, 2048)
	expect(t, "Read at the end of the data", r, err, TapeDataError, 0)

	if s := u.State(); !s.Lost || s.BOT {
		t.Errorf("after the end of the data: %+v, want LOST", s)
	}

	r, err = u.Read(false, 2048)
	expect(t, "Read again with the position lost", r, err, TapeDataError, 0)
	r, err = u.Read(true, 2048)
	expect(t, "Read reverse with the position lost", r, err, TapeMark, 0)

	if !u.State().Lost {
		t.Error("a read found the position again")
	}

	u.Rewind()

	if u.State().Lost {
		t.Error("Rewind didn't find the position again")
	}
}

// TestTapeUnit_badRecords: noise blocks (under 14 bytes) are read as
// records and counted by skips; a record recorded with an error is a
// data error with its data, the position lost; one over 65,536 bytes is
// a format error, the position lost and the tape left before it.
func TestTapeUnit_badRecords(t *testing.T) {
	t.Parallel()

	path := makeReel(t, []tapeObject{
		{Size: 1}, {Size: 13}, {Size: 14}, {Mark: true},
		{Size: 80, Flag: true}, {Mark: true},
		{Size: MaxTapeRead + 1},
	})

	_, u := loadedUnit(t, path, true, 0)

	for i, size := range []int{1, 13, 14} {
		r, err := u.Read(false, 2048)
		expect(t, "Read of a noise block", r, err, TapeOK, size)

		if r.Data[0] != byte(i) {
			t.Errorf("the record read is record %d, want %d", r.Data[0], i)
		}
	}

	u.Rewind()

	r, err := u.SkipRecords(5)
	expect(t, "SkipRecords(5) over the noise", r, err, TapeMark, 4)

	r, err = u.Read(false, 2048)
	expect(t, "Read of the flagged record", r, err, TapeDataError, 80)

	if len(r.Data) != 80 || !u.State().Lost {
		t.Errorf("the flagged record: %d bytes, LOST %v; want 80, LOST", len(r.Data), u.State().Lost)
	}

	u.Rewind()

	if r, _ := u.SkipFiles(2); r.Count != 2 {
		t.Fatalf("SkipFiles(2) = %d", r.Count)
	}

	at := u.Position()

	r, err = u.Read(false, 65535)
	expect(t, "Read of a record over 65,536 bytes", r, err, TapeFormatError, MaxTapeRead+1)

	if !u.State().Lost || u.Position() != at {
		t.Errorf("after the long record: LOST %v, position %d; want LOST, %d", u.State().Lost, u.Position(), at)
	}
}

// TestTapeUnit_skips: SKIPRECORD's counts (a tape mark one more, in
// either direction), and the logical end of the volume, two tape marks,
// which stops SKIPFILE but not SKIPRECORD.
func TestTapeUnit_skips(t *testing.T) {
	t.Parallel()

	path := makeReel(t, []tapeObject{
		{Size: 20}, {Size: 20}, {Size: 20}, {Mark: true},
		{Size: 30}, {Mark: true},
		{Mark: true},
	})

	_, u := loadedUnit(t, path, false, 0)

	r, err := u.SkipRecords(2)
	expect(t, "SkipRecords(2)", r, err, TapeOK, 2)
	r, err = u.SkipRecords(5)
	expect(t, "SkipRecords(5) to the tape mark", r, err, TapeMark, 2)
	r, err = u.SkipRecords(-5)
	expect(t, "SkipRecords(-5) back over the mark", r, err, TapeMark, 1)
	r, err = u.SkipRecords(-5)
	expect(t, "SkipRecords(-5) to BOT", r, err, TapeBOT, 3)

	r, err = u.SkipFiles(5)
	expect(t, "SkipFiles(5) to the logical end", r, err, TapeEndOfVolume, 2)
	r, err = u.SkipFiles(1)
	expect(t, "SkipFiles(1) between the marks", r, err, TapeEndOfVolume, 0)
	r, err = u.SkipRecords(1)
	expect(t, "SkipRecords(1) between the marks", r, err, TapeMark, 1)

	if u.State().EOF != true {
		t.Error("SkipRecords over the second mark left EOF clear")
	}

	r, err = u.SkipFiles(-1)
	expect(t, "SkipFiles(-1)", r, err, TapeOK, 1)

	if u.State().EOF {
		t.Error("SkipFiles set EOF")
	}

	r, err = u.SkipFiles(-5)
	expect(t, "SkipFiles(-5) to BOT", r, err, TapeBOT, 2)
}

// TestTapeUnit_eraseAndLock: Erase leaves an end-of-medium marker at the
// position and rewinds; a write-locked reel refuses writes, tape marks,
// and erases.
func TestTapeUnit_eraseAndLock(t *testing.T) {
	t.Parallel()

	path := makeReel(t, []tapeObject{{Size: 20}, {Size: 20}, {Mark: true}})

	_, u := loadedUnit(t, path, false, 0)

	if _, err := u.SkipRecords(1); err != nil {
		t.Fatalf("SkipRecords: %v", err)
	}

	r, err := u.Erase()
	expect(t, "Erase", r, err, TapeOK, 0)

	if u.Position() != 0 || u.State().BOT {
		t.Errorf("after Erase: position %d, BOT %v; want 0, BOT not reported", u.Position(), u.State().BOT)
	}

	r, err = u.SkipRecords(3)
	expect(t, "SkipRecords(3) after the erase", r, err, TapeDataError, 1)

	_, locked := loadedUnit(t, makeReel(t, []tapeObject{{Size: 20}}), true, 0)

	if !locked.State().WriteLocked {
		t.Error("a write-locked reel's state isn't WriteLocked")
	}

	r, err = locked.Write(pattern(20, 0))
	expect(t, "Write of a locked reel", r, err, TapeWriteLocked, 0)
	r, err = locked.WriteTapeMark()
	expect(t, "WriteTapeMark of a locked reel", r, err, TapeWriteLocked, 0)
	r, err = locked.Erase()
	expect(t, "Erase of a locked reel", r, err, TapeWriteLocked, 0)
}

// TestTapeUnit_eot: with a capacity, EOT is set once the position
// reaches it; writes go on past it, and so does a forward SKIPRECORD,
// as VMS 7.1's did (testdata/drv198's E02).
func TestTapeUnit_eot(t *testing.T) {
	t.Parallel()

	_, u := loadedUnit(t, makeReel(t, nil), false, 300)

	for i := range 4 {
		r, err := u.Write(pattern(100, byte(i)))
		expect(t, "Write", r, err, TapeOK, 100)
	}

	if !u.State().EOT {
		t.Errorf("EOT isn't set at %d, past a capacity of 300", u.Position())
	}

	if _, err := u.WriteTapeMark(); err != nil {
		t.Fatalf("WriteTapeMark: %v", err)
	}

	u.Rewind()

	r, err := u.SkipRecords(10)
	expect(t, "SkipRecords(10) past EOT", r, err, TapeMark, 5)

	if s := u.State(); !s.EOT || !s.EOF {
		t.Errorf("after the skip past EOT: %+v, want EOT and EOF", s)
	}
}

// TestTapeUnit_physicalEnd: a write that would pass the reel's physical
// end, past EOT, isn't made, TapeEOT with no count, and the position
// stays (docs/SECURITY.md, S3-1).
func TestTapeUnit_physicalEnd(t *testing.T) {
	t.Parallel()

	_, u := loadedUnit(t, makeReel(t, nil), false, 300)

	block := pattern(60_000, 1)
	for range 17 { // 17 × 60,008 bytes reach a mebibyte past 300
		r, err := u.Write(block)
		expect(t, "Write", r, err, TapeOK, len(block))
	}

	at := u.Position()

	r, err := u.Write(block)
	expect(t, "Write past the physical end", r, err, TapeEOT, 0)

	if u.Position() != at || !u.State().EOT {
		t.Errorf("after the refused write: position %d (was %d), %+v", u.Position(), at, u.State())
	}
}

// ok reports whether o is TapeOK.
func (o TapeOutcome) ok() bool { return o == TapeOK }
