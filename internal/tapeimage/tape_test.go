package tapeimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"go/parser"
	"go/token"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The tests' images are built from these: a word, a record as the file
// holds it, the markers.

// putWord is a word as little-endian bytes.
func putWord(w uint32) []byte {
	var b [wordSize]byte

	binary.LittleEndian.PutUint32(b[:], w)

	return b[:]
}

// rec is a record of data as it is in the file (pad byte 0).
func rec(data []byte) []byte { return encodeRecord(data, false) }

// cat joins its arguments.
func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// fill is n bytes of c.
func fill(n int, c byte) []byte { return bytes.Repeat([]byte{c}, n) }

var (
	tm  = putWord(wordTapeMark)
	eom = putWord(wordEOM)
	gap = putWord(wordGap)
)

// open opens image, failing the test on a host error.
func open(t *testing.T, image []byte, opts Options) (*Tape, Summary, *Buffer) {
	t.Helper()

	buf := NewBuffer(image)

	tp, sum, err := Open(buf, opts)
	if err != nil {
		t.Fatal(err)
	}

	return tp, sum, buf
}

// step is what one read is expected to give.
type step struct {
	data string // the record's data, for StatusOK and StatusDataError
	st   Status
	pos  int64 // the position after it
}

// expectReads reads forward (or in reverse) once per step, checking each.
func expectReads(t *testing.T, tp *Tape, forward bool, steps []step) {
	t.Helper()

	for i, want := range steps {
		var (
			data []byte
			st   Status
			err  error
		)

		if forward {
			data, st, err = tp.ReadForward()
		} else {
			data, st, err = tp.ReadReverse()
		}

		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}

		if st != want.st || string(data) != want.data || tp.Position() != want.pos {
			t.Fatalf("step %d: got %v %q at %d, want %v %q at %d", i, st, data, tp.Position(), want.st, want.data, want.pos)
		}
	}
}

// TestLeaf holds the package to plain Go: it imports nothing of govax's,
// so that `govax tape` and the tests can use it alone (the package doc).
func TestLeaf(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, "github.com/tucats/govax/") {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}

// TestDumpTwoRecords is TAPE-FORMAT.md §4.1: an 80-byte record, the
// 3-byte record "ABC", and two tape marks, written by the writer and
// compared with the dump byte for byte, then read forward and back.
func TestDumpTwoRecords(t *testing.T) {
	t.Parallel()

	eighty := fill(80, 'x')

	want := cat(putWord(80), eighty, putWord(80), putWord(3), []byte("ABC\x00"), putWord(3), tm, tm)
	if len(want) != 0x6C {
		t.Fatalf("the dump is %d bytes, §4.1 says 0x6C", len(want))
	}

	tp, _, buf := open(t, nil, Options{})

	for _, op := range []func() (Status, error){
		func() (Status, error) { return tp.WriteRecord(eighty, false) },
		func() (Status, error) { return tp.WriteRecord([]byte("ABC"), false) },
		tp.WriteTapeMark,
		tp.WriteTapeMark,
	} {
		if st, err := op(); err != nil || st != StatusOK {
			t.Fatalf("write: %v %v", st, err)
		}
	}

	if !bytes.Equal(buf.Bytes(), want) {
		t.Fatalf("written:\n% x\nwant:\n% x", buf.Bytes(), want)
	}

	tp, sum, _ := open(t, want, Options{})
	if sum.Records != 2 || sum.TapeMarks != 2 || sum.DataBytes != 83 || sum.End != 0x6C || sum.Stop != StatusEOM || sum.Marker {
		t.Fatalf("summary %+v", sum)
	}

	expectReads(t, tp, true, []step{
		{string(eighty), StatusOK, 0x58},
		{"ABC", StatusOK, 0x64},
		{"", StatusTapeMark, 0x68},
		{"", StatusTapeMark, 0x6C},
		{"", StatusEOM, 0x6C},
	})
	expectReads(t, tp, false, []step{
		{"", StatusTapeMark, 0x68},
		{"", StatusTapeMark, 0x64},
		{"ABC", StatusOK, 0x58},
		{string(eighty), StatusOK, 0},
		{"", StatusBOT, 0},
	})
}

// TestFlaggedRecord is §4.2: 512 bytes with the error flag, whose read is
// a data error with the data delivered and the position moved, and whose
// space is no error at all.
func TestFlaggedRecord(t *testing.T) {
	t.Parallel()

	data := fill(512, 7)
	image := cat([]byte{0x00, 0x02, 0x00, 0x80}, data, []byte{0x00, 0x02, 0x00, 0x80})

	w, _, buf := open(t, nil, Options{})

	if st, err := w.WriteRecord(data, true); err != nil || st != StatusOK || !bytes.Equal(buf.Bytes(), image) {
		t.Fatalf("written % x... (%v %v)", buf.Bytes()[:8], st, err)
	}

	r, sum, _ := open(t, image, Options{})
	if sum.Flagged != 1 || sum.Records != 1 {
		t.Fatalf("summary %+v", sum)
	}

	expectReads(t, r, true, []step{{string(data), StatusDataError, int64(len(image))}})

	r.Rewind()

	if n, st, err := r.SpaceRecord(true); err != nil || st != StatusOK || n != 512 {
		t.Fatalf("space: %d %v %v", n, st, err)
	}

	expectReads(t, r, false, []step{{string(data), StatusDataError, 0}})
}

// TestEOMMarkerAndGarbage is §4.3: a record, an end-of-medium marker, and
// stale bytes after it, which no read reaches. The scan's end is before
// the marker, and a read there doesn't move.
func TestEOMMarkerAndGarbage(t *testing.T) {
	t.Parallel()

	image := cat(rec(fill(8, 1)), eom, []byte{0x19, 0, 0, 0, 0xde, 0xad})

	tp, sum, _ := open(t, image, Options{})
	if sum.End != 16 || !sum.Marker || sum.Stop != StatusEOM || sum.Records != 1 {
		t.Fatalf("summary %+v", sum)
	}

	expectReads(t, tp, true, []step{
		{string(fill(8, 1)), StatusOK, 16},
		{"", StatusEOM, 16},
		{"", StatusEOM, 16},
	})

	if !tp.PositionNotUpdated() {
		t.Error("end of medium at once should leave the position not updated")
	}
}

// TestSelfTestLayout is §4.4's shape: file 1's records, a tape mark, a
// run of gap words, file 2's records, a tape mark, a final tape mark, an
// end-of-medium marker, and a lone garbage word. The scan reads cleanly
// to the marker, counting the gap.
func TestSelfTestLayout(t *testing.T) {
	t.Parallel()

	image := cat(rec([]byte("one")), rec([]byte("two!")), tm, gap, gap, gap,
		rec([]byte("three")), tm, tm, eom, putWord(0x19))

	var kinds []Kind

	sum, err := Walk(NewBuffer(image), func(o Object) bool {
		kinds = append(kinds, o.Kind)

		return true
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []Kind{KindRecord, KindRecord, KindTapeMark, KindRecord, KindTapeMark, KindTapeMark, KindEnd}
	if len(kinds) != len(want) {
		t.Fatalf("kinds %v, want %v", kinds, want)
	}

	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds %v, want %v", kinds, want)
		}
	}

	if sum.Gaps != 12 || sum.Records != 3 || sum.TapeMarks != 3 || !sum.Marker || sum.End != int64(len(image)-8) {
		t.Fatalf("summary %+v", sum)
	}
}

// TestEmptyAndTapeMarkOnly: an empty file is a blank tape (end of medium
// at once); a file of one tape mark reads as a tape mark, then end.
func TestEmptyAndTapeMarkOnly(t *testing.T) {
	t.Parallel()

	tp, sum, _ := open(t, nil, Options{})
	if sum.End != 0 || sum.Stop != StatusEOM {
		t.Fatalf("empty: %+v", sum)
	}

	expectReads(t, tp, true, []step{{"", StatusEOM, 0}})
	expectReads(t, tp, false, []step{{"", StatusBOT, 0}})

	tp, _, _ = open(t, cat(tm), Options{})
	expectReads(t, tp, true, []step{{"", StatusTapeMark, 4}, {"", StatusEOM, 4}})
	expectReads(t, tp, false, []step{{"", StatusTapeMark, 0}, {"", StatusBOT, 0}})
}

// TestOddRecords: records of 1, 3, 79, and 81 bytes are padded with a zero
// byte, which isn't counted, and read the same forward and backward.
func TestOddRecords(t *testing.T) {
	t.Parallel()

	tp, _, buf := open(t, nil, Options{})

	sizes := []int{1, 3, 79, 81}
	for i, n := range sizes {
		if _, err := tp.WriteRecord(fill(n, byte('a'+i)), false); err != nil {
			t.Fatal(err)
		}
	}

	var off int64

	for i, n := range sizes {
		if buf.Bytes()[off+4+int64(n)] != 0 {
			t.Errorf("record %d's pad byte isn't 0", i)
		}

		off += recordSize(n)
	}

	if int64(len(buf.Bytes())) != off {
		t.Fatalf("image is %d bytes, want %d", len(buf.Bytes()), off)
	}

	tp.Rewind()

	var steps []step

	pos := int64(0)
	for i, n := range sizes {
		pos += recordSize(n)
		steps = append(steps, step{string(fill(n, byte('a'+i))), StatusOK, pos})
	}

	expectReads(t, tp, true, steps)

	for i := len(sizes) - 1; i >= 0; i-- {
		pos -= recordSize(sizes[i])
		expectReads(t, tp, false, []step{{string(fill(sizes[i], byte('a'+i))), StatusOK, pos}})
	}
}

// TestLargeRecords: a record of 65,535 bytes and one of 65,536 are both
// the format's to hold (the driver above refuses the second, as simh's
// TQ does, TAPE-FORMAT.md §9); a record past MaxRecord isn't written.
func TestLargeRecords(t *testing.T) {
	t.Parallel()

	tp, _, _ := open(t, nil, Options{})

	for _, n := range []int{65535, 65536} {
		if st, err := tp.WriteRecord(fill(n, 0x5A), false); err != nil || st != StatusOK {
			t.Fatalf("%d: %v %v", n, st, err)
		}
	}

	tp.Rewind()

	for _, n := range []int{65535, 65536} {
		data, st, err := tp.ReadForward()
		if err != nil || st != StatusOK || len(data) != n {
			t.Fatalf("%d: %d bytes, %v %v", n, len(data), st, err)
		}
	}

	if st, err := tp.WriteRecord(make([]byte, MaxRecord+1), false); !errors.Is(err, ErrRecordSize) || st != StatusInvalid {
		t.Fatalf("oversized: %v %v", st, err)
	}
}

// TestInvalidRecords: a trailing length that doesn't match, a record that
// runs past the end of the file, a length with bits 30:24 set, and a
// reserved marker all stop the scan where they are and read as invalid,
// the position not updated; a partial word at the end is end of medium.
func TestInvalidRecords(t *testing.T) {
	t.Parallel()

	good := rec([]byte("good"))
	mismatch := cat(putWord(4), []byte("bad!"), putWord(5))
	short := cat(putWord(100), fill(10, 1))
	reserved := cat(putWord(0x01000004), []byte("xxxx"), putWord(0x01000004))
	marker := putWord(0xFF000001)

	for name, tail := range map[string][]byte{
		"mismatch": mismatch, "short": short, "reserved bits": reserved, "reserved marker": marker,
	} {
		image := cat(good, tail)

		tp, sum, _ := open(t, image, Options{})
		if sum.Stop != StatusInvalid || sum.End != int64(len(good)) || sum.Records != 1 {
			t.Errorf("%s: summary %+v", name, sum)

			continue
		}

		// The scan's end makes the bad object end of medium to a reader.
		expectReads(t, tp, true, []step{{"good", StatusOK, 12}, {"", StatusEOM, 12}})

		// Read with no end of data (a Walk's tape), it is invalid.
		raw := &Tape{m: NewBuffer(image), end: noEnd, pos: int64(len(good))}
		if _, st, _ := raw.ReadForward(); st != StatusInvalid || raw.Position() != int64(len(good)) || !raw.PositionNotUpdated() {
			t.Errorf("%s: %v at %d", name, st, raw.Position())
		}
	}

	// A partial word at the end is end of medium, not an error.
	_, sum, _ := open(t, cat(good, []byte{1, 2}), Options{})
	if sum.Stop != StatusEOM || sum.End != int64(len(good)) {
		t.Errorf("partial word: %+v", sum)
	}
}

// TestGapsForwardAndReverse: gap words before a record are skipped both
// ways, the position change including them; a gap at BOT read in reverse
// reaches BOT at 0; a gap before the end of the file is end of medium
// with the position moved past the gap (TAPE-FORMAT.md §5).
func TestGapsForwardAndReverse(t *testing.T) {
	t.Parallel()

	image := cat(gap, gap, rec([]byte("data")), gap, tm)

	tp, sum, _ := open(t, image, Options{})
	if sum.Gaps != 12 || sum.Records != 1 || sum.TapeMarks != 1 {
		t.Fatalf("summary %+v", sum)
	}

	expectReads(t, tp, true, []step{{"data", StatusOK, 20}, {"", StatusTapeMark, 28}})
	expectReads(t, tp, false, []step{{"", StatusTapeMark, 24}, {"data", StatusOK, 8}, {"", StatusBOT, 0}})

	raw := &Tape{m: NewBuffer(cat(rec([]byte("ab")), gap, gap)), end: noEnd}
	expectReads(t, raw, true, []step{{"ab", StatusOK, 10}, {"", StatusEOM, 18}})
}

// TestHalfGapForward is §6.3's forward case: a gap, and a record of 5
// bytes written over its start, which ends halfway through a gap word.
// Forward, the reader sees FFFEFFFF there and steps 2; in reverse it sees
// FFFF00xx (the record's trailing length's high bytes and FF FF) and steps
// 2 the other way.
func TestHalfGapForward(t *testing.T) {
	t.Parallel()

	buf := NewBuffer(cat(rec([]byte("head")), gap, gap, gap, gap, gap, tm))

	tp := &Tape{m: buf, end: noEnd, pos: 12}
	if _, err := tp.WriteRecord([]byte("fives"), false); err != nil {
		t.Fatal(err)
	}

	if got := binary.LittleEndian.Uint32(buf.Bytes()[26:]); got != wordHalfGapForward {
		t.Fatalf("the word at 26 is %08X, want FFFEFFFF", got)
	}

	tp, _, _ = open(t, buf.Bytes(), Options{})
	expectReads(t, tp, true, []step{
		{"head", StatusOK, 12},
		{"fives", StatusOK, 26},
		{"", StatusTapeMark, 36},
	})
	expectReads(t, tp, false, []step{
		{"", StatusTapeMark, 32},
		{"fives", StatusOK, 12},
		{"head", StatusOK, 0},
	})
}

// TestHalfGapOddSize is §6.3's odd-sized gap: a gap of 6 bytes, written as
// a half-gap word and then a whole gap word 2 bytes back, between a tape
// mark and a record. Forward reads the half-gap and resyncs; reverse sees
// FFFF0000 (the tape mark's high bytes and FF FF) and does.
func TestHalfGapOddSize(t *testing.T) {
	t.Parallel()

	image := cat(tm, putWord(wordHalfGapForward), fill(2, 0), rec([]byte("rec!")))
	copy(image[6:], gap) // the whole gap word, 2 bytes back: the gap is 4..9

	tp, sum, _ := open(t, image, Options{})
	if sum.Gaps != 6 {
		t.Fatalf("summary %+v", sum)
	}

	expectReads(t, tp, true, []step{{"", StatusTapeMark, 4}, {"rec!", StatusOK, 22}})
	expectReads(t, tp, false, []step{{"rec!", StatusOK, 10}, {"", StatusTapeMark, 0}})
}

// TestWriteInTheMiddle: a record rewritten at BOT leaves the old bytes
// after it (the package doc's tail); one of the same size leaves the rest
// of the tape readable. The end of data doesn't move back.
func TestWriteInTheMiddle(t *testing.T) {
	t.Parallel()

	image := cat(rec([]byte("VOL1-label")), tm, rec([]byte("file")), tm, tm)
	size := int64(len(image))

	tp, _, buf := open(t, append([]byte(nil), image...), Options{})

	if _, err := tp.WriteRecord([]byte("VOLX-label"), false); err != nil {
		t.Fatal(err)
	}

	if int64(len(buf.Bytes())) != size || tp.End() != size {
		t.Fatalf("size %d, end %d, want both %d", len(buf.Bytes()), tp.End(), size)
	}

	expectReads(t, tp, true, []step{{"", StatusTapeMark, 22}, {"file", StatusOK, 34}})

	// A shorter record at BOT leaves stale bytes that don't read as an
	// object: the old record's data, "abel", is no length word.
	tp.Rewind()

	if _, err := tp.WriteRecord([]byte("ab"), false); err != nil {
		t.Fatal(err)
	}

	if _, st, _ := tp.ReadForward(); st != StatusInvalid || tp.Position() != 10 {
		t.Fatalf("after a short rewrite: %v at %d", st, tp.Position())
	}
}

// TestWriteEOM: an end-of-medium marker written after a record leaves the
// position before it, the next read end of medium, the file its length;
// writing goes on over the marker.
func TestWriteEOM(t *testing.T) {
	t.Parallel()

	image := cat(rec([]byte("keep")), rec([]byte("gone")), tm, tm)

	tp, _, buf := open(t, append([]byte(nil), image...), Options{})
	expectReads(t, tp, true, []step{{"keep", StatusOK, 12}})

	if st, err := tp.WriteEOM(); err != nil || st != StatusOK || tp.Position() != 12 || tp.End() != 12 {
		t.Fatalf("WriteEOM: %v %v at %d, end %d", st, err, tp.Position(), tp.End())
	}

	if len(buf.Bytes()) != len(image) {
		t.Fatal("WriteEOM changed the file's length")
	}

	expectReads(t, tp, true, []step{{"", StatusEOM, 12}})

	// Reopened, the scan stops at the marker.
	_, sum, _ := open(t, buf.Bytes(), Options{})
	if sum.End != 12 || !sum.Marker {
		t.Fatalf("summary %+v", sum)
	}

	if _, err := tp.WriteTapeMark(); err != nil || tp.End() != 16 {
		t.Fatalf("tape mark over the marker: end %d, %v", tp.End(), err)
	}
}

// TestWriteLockedAndEmptyRecord: a write-locked tape refuses every write,
// its position not updated; a record of no bytes writes nothing.
func TestWriteLockedAndEmptyRecord(t *testing.T) {
	t.Parallel()

	tp, _, buf := open(t, nil, Options{WriteLocked: true})

	for _, op := range []func() (Status, error){
		func() (Status, error) { return tp.WriteRecord([]byte("x"), false) },
		tp.WriteTapeMark, tp.WriteEOM,
	} {
		if st, err := op(); err != nil || st != StatusWriteLocked {
			t.Fatalf("locked write: %v %v", st, err)
		}
	}

	if len(buf.Bytes()) != 0 || !tp.WriteLocked() {
		t.Fatal("a locked tape was written")
	}

	tp, _, buf = open(t, nil, Options{})
	if st, err := tp.WriteRecord(nil, false); err != nil || st != StatusOK || len(buf.Bytes()) != 0 {
		t.Fatalf("empty record: %v %v, %d bytes", st, err, len(buf.Bytes()))
	}
}

// TestCapacityAndEOT: at or past the capacity the tape is at EOT, and
// writes there still succeed; with no capacity, never.
func TestCapacityAndEOT(t *testing.T) {
	t.Parallel()

	tp, _, _ := open(t, nil, Options{Capacity: 40})

	for i := 0; i < 3; i++ {
		if tp.EOT() {
			t.Fatalf("EOT at %d, before the capacity", tp.Position())
		}

		if st, err := tp.WriteRecord(fill(10, 1), false); err != nil || st != StatusOK {
			t.Fatal(st, err)
		}
	}

	if tp.Position() != 54 || !tp.EOT() || tp.Capacity() != 40 {
		t.Fatalf("at %d: EOT %v", tp.Position(), tp.EOT())
	}

	tp.Rewind()

	if tp.EOT() || !tp.AtBOT() {
		t.Fatal("a rewound tape is at EOT, or not at BOT")
	}

	unlimited, _, _ := open(t, fill(0, 0), Options{})
	if _, err := unlimited.WriteRecord(fill(1000, 1), false); err != nil || unlimited.EOT() {
		t.Fatal("a tape with no capacity reached EOT")
	}
}

// TestSpacing: records and files, forward and back, with their counts and
// stops; the logical end of tape (two tape marks) with leot, the mark just
// behind the start counting as the first of a pair.
func TestSpacing(t *testing.T) {
	t.Parallel()

	// file 1: two records; file 2: one; then the logical end.
	image := cat(rec([]byte("a1")), rec([]byte("a2")), tm, rec([]byte("b1")), tm, tm, rec([]byte("stale")))

	tp, _, _ := open(t, image, Options{})

	if n, st, _ := tp.SpaceRecords(5); n != 2 || st != StatusTapeMark || tp.Position() != 24 {
		t.Fatalf("records forward: %d %v at %d", n, st, tp.Position())
	}

	if n, st, _ := tp.SpaceRecords(-1); n != 0 || st != StatusTapeMark || tp.Position() != 20 {
		t.Fatalf("one back over the mark: %d %v at %d", n, st, tp.Position())
	}

	if n, st, _ := tp.SpaceRecords(-5); n != 2 || st != StatusBOT || tp.Position() != 0 {
		t.Fatalf("records back to BOT: %d %v at %d", n, st, tp.Position())
	}

	if n, st, _ := tp.SpaceFiles(2, false); n != 2 || st != StatusOK || tp.Position() != 38 {
		t.Fatalf("two files: %d %v at %d", n, st, tp.Position())
	}

	// With leot, from BOT, the third file is the logical end: stop
	// between the marks, two files counted.
	tp.Rewind()

	if n, st, _ := tp.SpaceFiles(5, true); n != 2 || st != StatusLEOT || tp.Position() != 38 {
		t.Fatalf("leot: %d %v at %d", n, st, tp.Position())
	}

	// Between the marks, another leot space stops at once.
	if n, st, _ := tp.SpaceFiles(1, true); n != 0 || st != StatusLEOT || tp.Position() != 38 {
		t.Fatalf("leot again: %d %v at %d", n, st, tp.Position())
	}

	// Without leot it goes on past the second mark, into the stale
	// record, and to the end.
	if n, st, _ := tp.SpaceFiles(3, false); n != 1 || st != StatusEOM {
		t.Fatalf("past the logical end: %d %v at %d", n, st, tp.Position())
	}

	if n, st, _ := tp.SpaceFiles(-2, false); n != 2 || st != StatusOK || tp.Position() != 34 {
		t.Fatalf("files back: %d %v at %d", n, st, tp.Position())
	}

	if n, st, _ := tp.SpaceFiles(-9, false); n != 1 || st != StatusBOT || tp.Position() != 0 {
		t.Fatalf("files back to BOT: %d %v at %d", n, st, tp.Position())
	}
}

// TestPositionNotUpdatedRetry: after a read fails on a bad record, the
// position is at its start, and the backspace a driver's retry issues is
// skipped, so the retry reads the same record again.
func TestPositionNotUpdatedRetry(t *testing.T) {
	t.Parallel()

	image := cat(rec([]byte("one")), putWord(4), []byte("bad!"), putWord(9))

	tp := &Tape{m: NewBuffer(image), end: noEnd}
	expectReads(t, tp, true, []step{{"one", StatusOK, 12}, {"", StatusInvalid, 12}})

	if n, st, _ := tp.SpaceRecord(false); n != 0 || st != StatusOK || tp.Position() != 12 || tp.PositionNotUpdated() {
		t.Fatalf("the retry's backspace: %d %v at %d", n, st, tp.Position())
	}

	// The next backspace is a real one.
	if n, st, _ := tp.SpaceRecord(false); n != 3 || st != StatusOK || tp.Position() != 0 {
		t.Fatalf("a real backspace: %d %v at %d", n, st, tp.Position())
	}
}

// TestRoundTrip writes random sequences of records (of every size parity,
// some flagged) and tape marks, then checks that the walk, reading forward,
// and reading in reverse all give back what was written.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	rng := rand.New(rand.NewSource(197))

	type written struct {
		mark    bool
		data    []byte
		flagged bool
	}

	for trial := 0; trial < 50; trial++ {
		tp, _, buf := open(t, nil, Options{})

		var objs []written

		for i := rng.Intn(40); i >= 0; i-- {
			if rng.Intn(5) == 0 {
				objs = append(objs, written{mark: true})

				if _, err := tp.WriteTapeMark(); err != nil {
					t.Fatal(err)
				}

				continue
			}

			data := make([]byte, 1+rng.Intn(300))
			rng.Read(data)
			w := written{data: data, flagged: rng.Intn(10) == 0}
			objs = append(objs, w)

			if _, err := tp.WriteRecord(data, w.flagged); err != nil {
				t.Fatal(err)
			}
		}

		end := tp.Position()

		tp, sum, _ := open(t, buf.Bytes(), Options{})
		if sum.End != end || sum.Stop != StatusEOM || sum.Records+sum.TapeMarks != len(objs) {
			t.Fatalf("trial %d: summary %+v, %d objects, end %d", trial, sum, len(objs), end)
		}

		check := func(o written, data []byte, st Status) {
			t.Helper()

			switch {
			case o.mark && st != StatusTapeMark:
				t.Fatalf("trial %d: %v for a tape mark", trial, st)
			case !o.mark && o.flagged && st != StatusDataError:
				t.Fatalf("trial %d: %v for a flagged record", trial, st)
			case !o.mark && !o.flagged && st != StatusOK:
				t.Fatalf("trial %d: %v for a record", trial, st)
			case !o.mark && !bytes.Equal(data, o.data):
				t.Fatalf("trial %d: a record's data differs", trial)
			}
		}

		for _, o := range objs {
			data, st, err := tp.ReadForward()
			if err != nil {
				t.Fatal(err)
			}

			check(o, data, st)
		}

		for i := len(objs) - 1; i >= 0; i-- {
			data, st, err := tp.ReadReverse()
			if err != nil {
				t.Fatal(err)
			}

			check(objs[i], data, st)
		}

		if !tp.AtBOT() {
			t.Fatalf("trial %d: not at BOT after reading back", trial)
		}
	}
}

// TestStatusNames: every status has a name.
func TestStatusNames(t *testing.T) {
	t.Parallel()

	for s := StatusOK; s <= StatusLEOT; s++ {
		if s.String() == "" || s.String() == "unknown status" {
			t.Errorf("status %d has no name", s)
		}
	}

	if Status(99).String() != "unknown status" {
		t.Error("an unknown status has a name")
	}
}

// FuzzTape opens any bytes as an image and runs any sequence of operations
// on it: nothing may panic, the position never goes below 0 or past the
// image's end, and a record read is as long as the file says.
func FuzzTape(f *testing.F) {
	f.Add(cat(rec([]byte("abc")), tm, tm), []byte{0, 1, 2, 3})
	f.Add(cat(gap, putWord(wordHalfGapForward), rec([]byte("x")), eom, putWord(7)), []byte{0, 0, 1, 1, 4, 5})
	f.Add(cat(putWord(0x00FFFFFF), fill(8, 0)), []byte{0, 6, 7})
	f.Add([]byte{}, []byte{8, 9})

	f.Fuzz(func(t *testing.T, image, ops []byte) {
		buf := NewBuffer(append([]byte(nil), image...))

		tp, sum, err := Open(buf, Options{Capacity: 64})
		if err != nil {
			t.Fatal(err)
		}

		if sum.End < 0 || sum.End > int64(len(image)) {
			t.Fatalf("end %d outside an image of %d bytes", sum.End, len(image))
		}

		for _, op := range ops {
			switch op % 10 {
			case 0:
				_, _, err = tp.ReadForward()
			case 1:
				_, _, err = tp.ReadReverse()
			case 2:
				_, _, err = tp.SpaceRecord(true)
			case 3:
				_, _, err = tp.SpaceRecord(false)
			case 4:
				_, _, err = tp.SpaceFiles(2, true)
			case 5:
				_, _, err = tp.SpaceFiles(-2, false)
			case 6:
				_, err = tp.WriteRecord(fill(int(op%7)+1, op), op&1 == 1)
			case 7:
				_, err = tp.WriteTapeMark()
			case 8:
				_, err = tp.WriteEOM()
			case 9:
				tp.Rewind()
			}

			if err != nil {
				t.Fatal(err)
			}

			if p := tp.Position(); p < 0 || p > int64(len(buf.Bytes())) {
				t.Fatalf("position %d outside an image of %d bytes", p, len(buf.Bytes()))
			}
		}
	})
}

// TestHostFile: an *os.File is a Medium. A tape written through one and
// reopened reads back, and the file holds exactly the image.
func TestHostFile(t *testing.T) {
	t.Parallel()

	name := t.TempDir() + "/reel.tap"

	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	tp, _, err := Open(f, Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, op := range []func() (Status, error){
		func() (Status, error) { return tp.WriteRecord([]byte("HDR1"), false) },
		tp.WriteTapeMark, tp.WriteTapeMark,
	} {
		if _, err := op(); err != nil {
			t.Fatal(err)
		}
	}

	got, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}

	if want := cat(rec([]byte("HDR1")), tm, tm); !bytes.Equal(got, want) {
		t.Fatalf("file % x, want % x", got, want)
	}

	tp, sum, err := Open(f, Options{})
	if err != nil || sum.Records != 1 || sum.TapeMarks != 2 {
		t.Fatalf("reopened: %+v %v", sum, err)
	}

	expectReads(t, tp, true, []step{{"HDR1", StatusOK, 12}})
}

// TestPhysicalEnd: writes go on past EOT until the reel's physical end,
// a tenth of the capacity past it and at least a mebibyte; a write that
// would pass it isn't made (StatusEOM, the position and the file as
// they were), so a program writing on past EOT can't grow the file
// without limit. A tape with no capacity has no end (docs/SECURITY.md,
// S3-2).
func TestPhysicalEnd(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		capacity, end int64
	}{
		{100_000, 100_000 + physicalMargin},
		{20_000_000, 22_000_000},
		{0, 0},
	} {
		tp, _, buf := open(t, nil, Options{Capacity: c.capacity})
		if got := tp.PhysicalEnd(); got != c.end {
			t.Errorf("capacity %d: physical end %d, want %d", c.capacity, got, c.end)
		}

		if c.end == 0 {
			continue
		}

		record := fill(65_000, 'x')

		writes := 0
		for {
			st, err := tp.WriteRecord(record, false)
			if err != nil {
				t.Fatal(err)
			}

			if st == StatusEOM {
				break
			}

			if writes++; writes > int(c.end/int64(len(record)))+2 {
				t.Fatalf("capacity %d: %d writes, none refused", c.capacity, writes)
			}
		}

		at := tp.Position()
		if at > c.end || at+int64(len(record))+8 <= c.end || !tp.EOT() {
			t.Errorf("capacity %d: refused at %d, physical end %d", c.capacity, at, c.end)
		}

		if size := int64(len(buf.Bytes())); size != at {
			t.Errorf("capacity %d: the file is %d bytes after the refused write, want %d", c.capacity, size, at)
		}

		if st, _ := tp.WriteTapeMark(); st != StatusOK {
			t.Errorf("capacity %d: a tape mark that fits is %v", c.capacity, st)
		}
	}
}
