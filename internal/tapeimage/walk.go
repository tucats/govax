package tapeimage

// Kind is what an Object is.
type Kind int

// The kinds of object a Walk reports.
const (
	// KindRecord is a data record.
	KindRecord Kind = iota

	// KindTapeMark is a tape mark.
	KindTapeMark

	// KindEnd is where the walk stopped: the end of the good data. Its
	// Status says why: StatusEOM at an end-of-medium marker or the end of
	// the file, StatusInvalid at an object that isn't well-formed.
	KindEnd
)

// Object is one object in an image, as Walk reports it.
type Object struct {
	Kind Kind

	// Offset is where the object begins in the file. For KindEnd it is
	// where the good data ends.
	Offset int64

	// Gap is the bytes of erase gap skipped just before the object
	// (images from other simulators have them; VMS on simh never writes
	// them).
	Gap int64

	// Length is a record's byte count, and Flagged its error flag.
	Length  int
	Flagged bool

	// Status, for KindEnd, is why the walk stopped. Marker is true when
	// it stopped at an end-of-medium marker (FFFFFFFF) rather than at
	// the end of the file or an invalid object.
	Status Status
	Marker bool
}

// Summary is what a Walk found in an image, as simh's `ATTACH -V` sums
// one up (TAPE-FORMAT.md §10.2).
type Summary struct {
	// Records and TapeMarks count the objects; DataBytes is the records'
	// bytes, Flagged the records with the error flag, Gaps the bytes of
	// erase gap.
	Records, TapeMarks, Flagged int
	DataBytes, Gaps         int64

	// End is where the good data ends: the tape's end of data. Stop is
	// StatusEOM, or StatusInvalid when an object that isn't well-formed
	// stopped the walk early; Marker says an end-of-medium marker was
	// there.
	End    int64
	Stop   Status
	Marker bool
}

// Walk reads the image in m from BOT, object by object, calling fn (when
// it isn't nil) with each, the last being the KindEnd that stopped it,
// and returns their summary. It is the attach scan that Open runs. fn
// may stop the walk early by returning false. The error is a host
// failure reading m.
//
// # A note for a reader new to Go
//
// fn is a function passed as a value, which Walk calls back: the caller
// decides what to do with each object (list it, count it) without Walk
// knowing. "func(Object) bool" is the type of any function taking an
// Object and returning a bool, and a literal "func(o Object) bool {...}"
// written at the call is the usual way to give one.
func Walk(m Medium, fn func(Object) bool) (Summary, error) {
	t := &Tape{m: m, end: noEnd}
	sum := Summary{Stop: StatusEOM}

	for {
		before := t.pos

		obj, err := t.forward(false)
		if err != nil {
			return sum, err
		}

		o := Object{Offset: t.start, Gap: t.start - before}

		switch obj.status {
		case StatusOK:
			o.Kind, o.Length, o.Flagged = KindRecord, obj.length, obj.flagged
			sum.Records++
			sum.DataBytes += int64(obj.length)

			if obj.flagged {
				sum.Flagged++
			}

		case StatusTapeMark:
			o.Kind = KindTapeMark
			sum.TapeMarks++

		default:
			o.Kind, o.Status = KindEnd, obj.status
			o.Marker = obj.status == StatusEOM && isMarkerAt(t, t.start)
			sum.End, sum.Stop, sum.Marker = t.start, obj.status, o.Marker
		}

		sum.Gaps += o.Gap

		if fn != nil && !fn(o) {
			// The caller stopped the walk: the end is where it stopped.
			if o.Kind != KindEnd {
				sum.End = t.pos
			}

			return sum, nil
		}

		if o.Kind == KindEnd {
			return sum, nil
		}
	}
}

// isMarkerAt reports whether an end-of-medium marker is at off.
func isMarkerAt(t *Tape, off int64) bool {
	w, ok, _ := t.word(off)

	return ok && w == wordEOM
}

// Buffer is a Medium held in memory: a tape image as a byte slice, which
// grows as it is written past its end, as a file does. The tests use it,
// and so may anything that builds an image before writing it out.
type Buffer struct {
	data []byte
}

// NewBuffer is a Buffer holding b (which it takes, not copies).
func NewBuffer(b []byte) *Buffer { return &Buffer{data: b} }

// Bytes is the image as it is now (the Buffer's own slice, not a copy).
func (b *Buffer) Bytes() []byte { return b.data }

// ReadAt reads len(p) bytes at off, as io.ReaderAt says: fewer, with
// io.EOF, at the end.
func (b *Buffer) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errNegativeOffset
	}

	if off >= int64(len(b.data)) {
		return 0, errEOF
	}

	n := copy(p, b.data[off:])
	if n < len(p) {
		return n, errEOF
	}

	return n, nil
}

// WriteAt writes p at off, growing the image (with zeros between) when off
// is past its end.
func (b *Buffer) WriteAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, errNegativeOffset
	}

	if need := off + int64(len(p)); need > int64(len(b.data)) {
		grown := make([]byte, need)
		copy(grown, b.data)
		b.data = grown
	}

	return copy(b.data[off:], p), nil
}

