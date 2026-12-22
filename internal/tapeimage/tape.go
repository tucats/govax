package tapeimage

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
)

// Medium is what a Tape reads and writes: the bytes of a .tap file.
//
// # A note for a reader new to Go
//
// An interface in Go is a list of methods; any type that has those
// methods "satisfies" it automatically, without saying so. Medium is
// built by *embedding* two interfaces from the standard library's io
// package, which is the same as listing their methods here:
//
//	ReadAt(p []byte, off int64) (n int, err error)
//	WriteAt(p []byte, off int64) (n int, err error)
//
// Both take an absolute byte offset rather than moving a file pointer, so
// a Tape keeps its own position and never depends on where the file
// "is". An *os.File satisfies Medium, and so does this package's Buffer,
// a file held in memory that the tests use. Because a Tape asks only for
// these two methods, it doesn't care which one it has.
type Medium interface {
	io.ReaderAt
	io.WriterAt
}

// Status is how a tape operation went, in this package's own terms; the
// tape driver turns it into a VMS status. Host failures (a file that
// can't be read) aren't a Status: they come back as a Go error beside it.
type Status int

// The statuses. They are simh's (TAPE-FORMAT.md §7), less those for
// conditions govax never sets up (runaway gaps, which need a recording
// density; an unattached unit, which is the driver's).
//
// # A note for a reader new to Go
//
// "iota" numbers the constants of a block 0, 1, 2, ... in order, so each
// gets a distinct value without our writing the numbers. The type is
// given once, on the first, and the rest repeat it.
const (
	// StatusOK: the operation did what it was asked.
	StatusOK Status = iota

	// StatusDataError: a record was read whose length word carries the
	// error flag. Its data is delivered and the position moves past it,
	// but the read reports the error, as a drive reports a parity error.
	StatusDataError

	// StatusTapeMark: a tape mark was met. A read or space forward ends
	// past it; one in reverse ends before it.
	StatusTapeMark

	// StatusBOT: an operation in reverse reached the beginning of the
	// tape.
	StatusBOT

	// StatusEOM: an operation forward reached the end of medium: the end
	// of the good data (the attach scan's end), an end-of-medium marker,
	// or the end of the file. For a write, the reel's physical end
	// (PhysicalEnd): the write wasn't made.
	StatusEOM

	// StatusInvalid: what's at the position isn't a well-formed object:
	// a length word with bits 30:24 set, a record whose trailing length
	// doesn't match its leading one or that runs past the end of the
	// file, a reserved marker.
	StatusInvalid

	// StatusWriteLocked: a write on a tape opened write-locked (a reel
	// without its write ring).
	StatusWriteLocked

	// StatusLEOT: a space over files, asked to watch for the logical end
	// of the tape, met two tape marks in a row and stopped between them.
	StatusLEOT
)

// statusNames are the statuses' names, for String.
var statusNames = [...]string{
	StatusOK:          "OK",
	StatusDataError:   "data error",
	StatusTapeMark:    "tape mark",
	StatusBOT:         "beginning of tape",
	StatusEOM:         "end of medium",
	StatusInvalid:     "invalid record",
	StatusWriteLocked: "write locked",
	StatusLEOT:        "logical end of tape",
}

// String names s.
//
// # A note for a reader new to Go
//
// A type with a method "String() string" satisfies the standard library's
// fmt.Stringer interface, and fmt's printing verbs (%v, %s) call it, so a
// Status prints as "tape mark" rather than as a bare number.
func (s Status) String() string {
	if s >= 0 && int(s) < len(statusNames) {
		return statusNames[s]
	}

	return "unknown status"
}

// ErrRecordSize is WriteRecord's error for a record larger than the
// format holds (MaxRecord bytes).
//
// # A note for a reader new to Go
//
// errors.New makes an error value once, when the package loads; callers
// compare against it with errors.Is. Such a package-level error is called
// a "sentinel".
var ErrRecordSize = errors.New("tapeimage: record larger than 16,777,215 bytes")

// errEOF and errNegativeOffset are Buffer's errors: io.EOF itself, as
// io.ReaderAt promises at the end of the data, and a negative offset,
// which no file has.
var (
	errEOF            = io.EOF
	errNegativeOffset = errors.New("tapeimage: negative offset")
)

// Options are a Tape's settings that live outside the file
// (TAPE-FORMAT.md §8): nothing in a .tap says how long the tape is or
// whether it may be written.
type Options struct {
	// Capacity is the tape's length in bytes of file position, metadata
	// included: at or past it, the drive is at EOT. Writes there still
	// succeed (the software is warned, by EOT, and ends the volume). 0
	// means no EOT ever.
	Capacity int64

	// WriteLocked refuses every write (StatusWriteLocked), as a reel
	// mounted without its write ring is refused.
	WriteLocked bool
}

// Tape is a tape image open in a drive: the file, the position in it, and
// the end of its good data.
type Tape struct {
	m Medium

	// pos is the position: the byte offset of the next object. 0 is BOT.
	pos int64

	// end is where the good data ends (the package doc's "end of data"):
	// a read forward at or past it reports end of medium. Open sets it by
	// scanning; writes that end beyond it move it.
	end int64

	// start is where the last object read or spaced over began, after
	// any gap skipped before it (Walk's Object.Offset).
	start int64

	capacity int64
	locked   bool

	// notUpdated says the last operation failed without moving the
	// position, because it couldn't work out where the object there ended
	// (TAPE-FORMAT.md §7.5). The next operation, if it is a space of one
	// record in reverse, is then skipped: the tape is already at the
	// start of the record that failed, which is where a drive's "read,
	// error, backspace, retry" expects to be.
	notUpdated bool
}

// Open opens the image in m as a tape in a drive. It scans the image from
// BOT (the attach scan, Walk) to find where its good data ends, and
// returns what the scan found beside the tape, which is at BOT. The error
// is a host failure reading m.
func Open(m Medium, opts Options) (*Tape, Summary, error) {
	sum, err := Walk(m, nil)
	if err != nil {
		return nil, Summary{}, err
	}

	t := &Tape{m: m, end: sum.End, capacity: opts.Capacity, locked: opts.WriteLocked}

	return t, sum, nil
}

// Position is the tape's position: a byte offset in the file, 0 at BOT.
func (t *Tape) Position() int64 { return t.pos }

// End is where the tape's good data ends: the attach scan's end, moved by
// writes that end beyond it.
func (t *Tape) End() int64 { return t.end }

// AtBOT reports whether the tape is at the beginning of the tape. In the
// SIMH format that is any position before the first whole word, in
// practice 0.
func (t *Tape) AtBOT() bool { return t.pos < wordSize }

// EOT reports whether the tape is at or past its end-of-tape warning:
// its position at or past its capacity, when it has one.
func (t *Tape) EOT() bool { return t.capacity > 0 && t.pos >= t.capacity }

// PhysicalEnd is where the reel runs out, as a real reel runs out a
// short way past its end-of-tape marker: a tenth of the capacity past
// it, and at least a mebibyte, room for software warned by EOT to end
// the volume. 0 means no end, for a tape with no capacity. Without it, a
// program that wrote on past EOT would grow the host's file without
// limit (docs/SECURITY.md, S3-2). simh's reels have no physical end;
// where govax's lies is its own choice.
func (t *Tape) PhysicalEnd() int64 {
	if t.capacity <= 0 {
		return 0
	}

	return t.capacity + max(t.capacity/10, physicalMargin)
}

// physicalMargin is the least room past EOT that PhysicalEnd allows.
const physicalMargin = 1 << 20

// Capacity is the tape's capacity (Options.Capacity): 0 for none.
func (t *Tape) Capacity() int64 { return t.capacity }

// WriteLocked reports whether the tape refuses writes.
func (t *Tape) WriteLocked() bool { return t.locked }

// PositionNotUpdated reports whether the last operation failed without
// moving the position (the field notUpdated).
func (t *Tape) PositionNotUpdated() bool { return t.notUpdated }

// Rewind moves the tape to BOT. It always succeeds.
func (t *Tape) Rewind() {
	t.pos = 0
	t.notUpdated = false
}

// word reads the 32-bit word at off. ok is false when fewer than 4 bytes
// are there: the end of the file, which the format reads as end of medium.
// err is a host failure other than the end of the file.
func (t *Tape) word(off int64) (w uint32, ok bool, err error) {
	if off < 0 {
		return 0, false, nil
	}

	var b [wordSize]byte

	n, err := t.m.ReadAt(b[:], off)
	if n < wordSize {
		// io.EOF is how ReadAt says "the file ended first", which isn't a
		// failure here. errors.Is also matches an error that wraps EOF.
		if err == nil || errors.Is(err, io.EOF) {
			return 0, false, nil
		}

		return 0, false, err
	}

	return binary.LittleEndian.Uint32(b[:]), true, nil
}

// object is what one step forward or backward found: the status, and for
// a record its byte count, its error flag, and (if asked for) its data.
type object struct {
	status  Status
	length  int
	flagged bool
	data    []byte
}

// forward reads the object at the position, moving past it, as a read or
// a space forward does (TAPE-FORMAT.md §7.1). With wantData it reads a
// record's data; a space only checks the record's two lengths agree.
//
// A record with the error flag is StatusDataError when its data is
// wanted (a read) and StatusOK when it isn't (a space: only reads report
// the flag).
func (t *Tape) forward(wantData bool) (object, error) {
	t.notUpdated = false
	origin := t.pos

	// At or past the end of the good data, the read is end of medium and
	// nothing moves.
	if t.pos >= t.end {
		t.start = t.pos
		t.notUpdated = true

		return object{status: StatusEOM}, nil
	}

	p := t.pos

	for {
		w, ok, err := t.word(p)
		if err != nil {
			t.notUpdated = true

			return object{}, err
		}

		switch {
		case !ok || w == wordEOM:
			// The end of the file, or an end-of-medium marker: end of
			// medium. The position moves only past any gap skipped on
			// the way (TAPE-FORMAT.md §5); meeting it at once also sets
			// the end of data here.
			t.pos, t.start = p, p
			if p == origin {
				t.end = p
				t.notUpdated = true
			}

			return object{status: StatusEOM}, nil

		case w == wordGap:
			p += wordSize

			continue

		case w == wordHalfGapForward:
			p += wordSize / 2

			continue

		case w == wordTapeMark:
			t.start = p
			t.pos = p + wordSize

			return object{status: StatusTapeMark}, nil

		case !isLength(w):
			// A reserved marker, a length with bits 30:24 set, or the
			// error flag on a length of 0: not an object. The position
			// stays at it.
			return t.invalid(p), nil
		}

		// A record: find its trailing length, which must equal the
		// leading one bit for bit, before reading anything else. That
		// check also proves the data is all in the file, so the
		// allocation below is never larger than the file.
		n := int(w & lengthBits)
		trailer := p + wordSize + padded(n)

		tw, ok, err := t.word(trailer)
		if err != nil {
			t.notUpdated = true

			return object{}, err
		}

		if !ok || tw != w {
			return t.invalid(p), nil
		}

		obj := object{status: StatusOK, length: n, flagged: w&errorFlag != 0}

		if wantData {
			obj.data = make([]byte, n)
			if _, err := t.m.ReadAt(obj.data, p+wordSize); err != nil && !errors.Is(err, io.EOF) {
				t.notUpdated = true

				return object{}, err
			}

			if obj.flagged {
				obj.status = StatusDataError
			}
		}

		t.start = p
		t.pos = trailer + wordSize

		return obj, nil
	}
}

// invalid is the outcome of an object at p that isn't well-formed: the
// position is left at it, not updated, and the status is StatusInvalid.
func (t *Tape) invalid(p int64) object {
	t.pos, t.start = p, p
	t.notUpdated = true

	return object{status: StatusInvalid}
}

// reverse reads the object before the position, moving back over it, as
// a read or a space in reverse does (TAPE-FORMAT.md §7.2). A record's
// trailing length is taken as its length; its leading one isn't checked.
// The data, when wanted, is delivered in the order it is in the file
// (forward order): a driver that emulates reading backward reverses it.
func (t *Tape) reverse(wantData bool) (object, error) {
	t.notUpdated = false
	p := t.pos

	for {
		if p < wordSize {
			t.pos, t.start = 0, 0

			return object{status: StatusBOT}, nil
		}

		w, ok, err := t.word(p - wordSize)
		if err != nil {
			t.notUpdated = true

			return object{}, err
		}

		switch {
		case !ok:
			// The file is shorter than the position: something cut it
			// while the tape was open.
			return t.invalid(p), nil

		case w == wordGap:
			p -= wordSize

			continue

		case isReverseHalfGap(w):
			p -= wordSize / 2

			continue

		case w == wordTapeMark:
			t.pos = p - wordSize
			t.start = t.pos

			return object{status: StatusTapeMark}, nil

		case !isLength(w):
			return t.invalid(p), nil
		}

		n := int(w & lengthBits)

		begin := p - recordSize(n)
		if begin < 0 {
			return t.invalid(p), nil
		}

		obj := object{status: StatusOK, length: n, flagged: w&errorFlag != 0}

		if wantData {
			obj.data = make([]byte, n)
			if _, err := t.m.ReadAt(obj.data, begin+wordSize); err != nil && !errors.Is(err, io.EOF) {
				t.notUpdated = true

				return object{}, err
			}

			if obj.flagged {
				obj.status = StatusDataError
			}
		}

		t.pos, t.start = begin, begin

		return obj, nil
	}
}

// ReadForward reads the next record. It returns the record's data with
// StatusOK, or with StatusDataError if the record carries the error flag;
// otherwise no data, and the status says what was there instead
// (StatusTapeMark, StatusEOM, StatusInvalid). err is a host failure.
func (t *Tape) ReadForward() ([]byte, Status, error) {
	obj, err := t.forward(true)

	return obj.data, obj.status, err
}

// ReadReverse reads the record before the position, moving back to its
// start, as ReadForward reads forward; at BOT the status is StatusBOT.
// The data is in forward order.
func (t *Tape) ReadReverse() ([]byte, Status, error) {
	obj, err := t.reverse(true)

	return obj.data, obj.status, err
}

// SpaceRecord moves over one object without reading its data: forward if
// forward is true, else in reverse. It returns StatusOK and the record's
// length for a record (whether or not it carries the error flag: only
// reads report that), or what stopped it: a tape mark (passed, in either
// direction), BOT, end of medium, an invalid record.
//
// A space in reverse right after an operation that failed without moving
// the position (PositionNotUpdated) is skipped and reports StatusOK with
// length 0: the tape is already at the start of the record that failed.
func (t *Tape) SpaceRecord(forward bool) (length int, st Status, err error) {
	if !forward && t.notUpdated {
		t.notUpdated = false

		return 0, StatusOK, nil
	}

	var obj object
	if forward {
		obj, err = t.forward(false)
	} else {
		obj, err = t.reverse(false)
	}

	return obj.length, obj.status, err
}

// SpaceRecords spaces over n records, forward when n is positive and in
// reverse when it is negative. It stops early at anything but a record:
// a tape mark (passed), BOT, end of medium, an invalid record, whose
// status it returns with the number of records it passed. Otherwise the
// status is StatusOK and the count is n's size.
func (t *Tape) SpaceRecords(n int) (count int, st Status, err error) {
	forward := n > 0
	if n < 0 {
		n = -n
	}

	for count < n {
		if _, st, err = t.SpaceRecord(forward); err != nil || st != StatusOK {
			return count, st, err
		}

		count++
	}

	return count, StatusOK, nil
}

// SpaceFiles spaces over n files, forward when n is positive and in
// reverse when it is negative: over records up to and past a tape mark, n
// times (TAPE-FORMAT.md §7.4). Forward, it ends past the n-th tape mark,
// or at end of medium; in reverse, before the n-th tape mark, or at BOT.
// The count is the files spaced over.
//
// With leot (forward only), two tape marks in a row (no records between
// them) are the logical end of the tape: the space backs up over the
// second and stops between them with StatusLEOT, not counting that file.
// The mark just behind the position when the space begins counts as the
// first of a pair.
func (t *Tape) SpaceFiles(n int, leot bool) (count int, st Status, err error) {
	if n < 0 {
		return t.spaceFilesReverse(-n)
	}

	// afterMark says the last object passed was a tape mark, so another
	// one now makes a pair.
	afterMark := false

	if leot && t.pos >= wordSize {
		w, ok, err := t.word(t.pos - wordSize)
		if err != nil {
			return 0, StatusOK, err
		}

		afterMark = ok && w == wordTapeMark
	}

	for count < n {
		_, st, err := t.SpaceRecord(true)
		if err != nil {
			return count, st, err
		}

		switch st {
		case StatusOK:
			afterMark = false

		case StatusTapeMark:
			if leot && afterMark {
				// Back over the second mark, to between the two.
				t.pos -= wordSize
				t.start = t.pos

				return count, StatusLEOT, nil
			}

			afterMark = true
			count++

		default:
			return count, st, nil
		}
	}

	return count, StatusOK, nil
}

// BetweenTapeMarks reports whether the tape is positioned between two
// tape marks: the object just behind the position is a tape mark, and so
// is the next one ahead. That is where a space over files watching for
// the logical end of the tape stops (StatusLEOT), and a space that
// starts there goes nowhere. Nothing moves; err is a host failure.
func (t *Tape) BetweenTapeMarks() (bool, error) {
	if t.pos < wordSize {
		return false, nil
	}

	w, ok, err := t.word(t.pos - wordSize)
	if err != nil || !ok || w != wordTapeMark {
		return false, err
	}

	// Look ahead by stepping over the next object, then put everything
	// back as it was: forward changes only these three fields (and the
	// end of data, when it meets the end of medium at once, which a
	// peek mustn't change either).
	pos, start, notUpdated, end := t.pos, t.start, t.notUpdated, t.end

	obj, err := t.forward(false)

	t.pos, t.start, t.notUpdated, t.end = pos, start, notUpdated, end

	return err == nil && obj.status == StatusTapeMark, err
}

// spaceFilesReverse is SpaceFiles in reverse: over records back to and
// before a tape mark, n times, stopping at BOT.
func (t *Tape) spaceFilesReverse(n int) (count int, st Status, err error) {
	for count < n {
		_, st, err := t.SpaceRecord(false)
		if err != nil {
			return count, st, err
		}

		switch st {
		case StatusOK:
		case StatusTapeMark:
			count++
		default:
			return count, st, nil
		}
	}

	return count, StatusOK, nil
}

// write puts b at the position and moves past it, moving the end of data
// with it when it ends beyond.
func (t *Tape) write(b []byte) (Status, error) {
	t.notUpdated = false

	if t.locked {
		t.notUpdated = true

		return StatusWriteLocked, nil
	}

	// A write that would end past the physical end of the reel isn't
	// made: the tape has run out (StatusEOM).
	if end := t.PhysicalEnd(); end > 0 && t.pos+int64(len(b)) > end {
		t.notUpdated = true

		return StatusEOM, nil
	}

	if _, err := t.m.WriteAt(b, t.pos); err != nil {
		t.notUpdated = true

		return StatusOK, err
	}

	t.start = t.pos
	t.pos += int64(len(b))
	t.end = max(t.end, t.pos)

	return StatusOK, nil
}

// WriteRecord writes data as one record at the position, with the error
// flag if flagged (a way to make a bad record for a test). Whatever was
// in the file after it stays there (the package doc). A record of no
// bytes writes nothing and succeeds, as simh does. A record larger than
// MaxRecord is ErrRecordSize.
func (t *Tape) WriteRecord(data []byte, flagged bool) (Status, error) {
	if len(data) > MaxRecord {
		return StatusInvalid, ErrRecordSize
	}

	if len(data) == 0 {
		if t.locked {
			return StatusWriteLocked, nil
		}

		return StatusOK, nil
	}

	return t.write(encodeRecord(data, flagged))
}

// WriteTapeMark writes a tape mark at the position.
func (t *Tape) WriteTapeMark() (Status, error) {
	var b [wordSize]byte // a tape mark is a word of zeros

	return t.write(b[:])
}

// WriteEOM writes an end-of-medium marker at the position, erasing the
// rest of the tape as far as any reader can tell, and leaves the position
// before it, so that the next read forward reports end of medium
// (TAPE-FORMAT.md §7.3). The end of data is set to the position. The file
// keeps its length. (simh's TQ does this, then rewinds, for TMSCP's
// erase; that rewind is the driver's.)
func (t *Tape) WriteEOM() (Status, error) {
	var b [wordSize]byte

	binary.LittleEndian.PutUint32(b[:], wordEOM)

	at := t.pos
	if st, err := t.write(b[:]); err != nil || st != StatusOK {
		return st, err
	}

	t.pos, t.start = at, at
	t.end = at
	t.notUpdated = true

	return StatusOK, nil
}

// noEnd is an end of data no position reaches: Walk's tape reads until the
// image itself stops it.
const noEnd = math.MaxInt64
