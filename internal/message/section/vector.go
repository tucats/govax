package section

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// VectorHeader is the 16 bytes that start a vectored image section of
// message sections (MESSAGE-FORMAT.md, section 4.1). The Message utility
// writes them in every object module, and the linker keeps one copy.
//
// The first longword, 2, marks the vector as one of messages. The last two
// bytes are the VAX instruction JSB (R5), which VMS's own $GETMSG uses to
// find the list that follows. govax reads the list and never runs the
// instruction.
var VectorHeader = [16]byte{
	2, 0, 0, 0,
	0, 0, 0, 0,
	6, 0, 0, 0,
	0x01, 0x01, 0x16, 0x65,
}

// vectorMessages is the first longword of a vector of message sections.
const vectorMessages = 2

// MaxSections is the greatest number of sections that the reader takes from
// one vector. It is the limit that VAX/VMS Internals and Data Structures
// gives for an image (section 30.2.1.1).
const MaxSections = 41

// ErrNotMessages is the refusal of a vector that is not one of message
// sections. It wraps ErrFormat.
var ErrNotMessages = fmt.Errorf("%w: not a vector of message sections", ErrFormat)

// ReadVector reads the list at the start of a vectored image section. b is
// the image section's bytes. The result is the offset in b of each section
// that the vector lists, in the vector's order, which is the order in which
// $GETMSG searches them.
//
// After the 16 bytes of the header, the vector has a longword for each
// section and then a longword of 0. Each longword is self-relative: it holds
// the distance from its own address to its section.
//
// ReadVector checks that each section starts within b and has room for a
// section's first 8 bytes. It takes MaxSections sections at most and
// ignores any after them.
func ReadVector(b []byte) ([]int, error) {
	if len(b) < len(VectorHeader)+4 {
		return nil, fmt.Errorf("%w: a vector of %d bytes", ErrFormat, len(b))
	}

	if binary.LittleEndian.Uint32(b) != vectorMessages {
		return nil, ErrNotMessages
	}

	var offsets []int

	for at := len(VectorHeader); ; at += 4 {
		if at+4 > len(b) {
			return nil, fmt.Errorf("%w: the vector's list has no end", ErrFormat)
		}

		// The longword is signed: a section may in principle lie before
		// the longword that names it.
		distance := int64(int32(binary.LittleEndian.Uint32(b[at:])))
		if distance == 0 {
			return offsets, nil
		}

		if len(offsets) == MaxSections {
			return offsets, nil
		}

		target := int64(at) + distance
		if target < 0 || target+8 > int64(len(b)) {
			return nil, fmt.Errorf("%w: the vector names a section at %d of %d bytes", ErrFormat, target, len(b))
		}

		offsets = append(offsets, int(target))
	}
}

// Entry is one section of a vector: exactly one of its fields is set.
type Entry struct {
	Messages *Section
	Pointer  *Pointer
}

// Read reads every section that a vectored image section lists. b is the
// image section's bytes.
//
// A section that fails the reader's checks is left out, and the others are
// still returned: one bad module does not cost a program the messages of
// the rest. The error, if any, joins the refusals, each of which wraps
// ErrFormat. A vector that cannot be read at all gives no entries.
//
// Read is a Reader's Vector for a file that has one vector. A file that
// may have more, as an image may, is read with one Reader.
func Read(b []byte) ([]Entry, error) {
	return NewReader(b).Vector(0, len(b))
}

// A Reader reads the vectors of one file, an image's, and keeps what the
// file's bytes can cost within bounds.
//
// A file from a user may name one section many times: a vector lists up
// to MaxSections sections, an image may have many vectors, and nothing
// stops every entry from naming the same bytes. Read alone, each entry
// would be parsed again, and a small file would cost time and memory out
// of all proportion to its size. So a Reader has two rules:
//
//   - A section is parsed once. Entries that name the same place in the
//     file share the one result.
//   - The message sections that it parses hold, together, no more bytes
//     than the file has. Sections that a linker wrote never overlap, so
//     theirs always fit. A section past that budget is refused.
//
// With Parse's rule that a section's texts share one copy of its bytes,
// what a file's messages hold in memory is bounded by a small multiple of
// the file's own size.
type Reader struct {
	data []byte

	// parsed are the sections read so far, and refused the refusals, each
	// by the section's offset in data.
	parsed  map[int]Entry
	refused map[int]error

	// used counts the bytes of the message sections parsed so far.
	used int
}

// NewReader returns a Reader of the file whose bytes are data.
func NewReader(data []byte) *Reader {
	return &Reader{data: data, parsed: map[int]Entry{}, refused: map[int]error{}}
}

// Vector reads every section that the vectored image section at bytes
// start to end of the file lists, as Read does. A range that does not lie
// in the file gives no entries and an error that wraps ErrFormat.
func (r *Reader) Vector(start, end int) ([]Entry, error) {
	if start < 0 || end > len(r.data) || start > end {
		return nil, fmt.Errorf("%w: a vector at bytes %d to %d of %d", ErrFormat, start, end, len(r.data))
	}

	offsets, err := ReadVector(r.data[start:end])
	if err != nil {
		return nil, err
	}

	var (
		entries  []Entry
		refusals []error
	)

	for _, off := range offsets {
		at := start + off

		if e, ok := r.parsed[at]; ok {
			entries = append(entries, e)

			continue
		}

		err, ok := r.refused[at]
		if !ok {
			var e Entry

			if e, err = r.section(at, end); err == nil {
				r.parsed[at] = e
				entries = append(entries, e)

				continue
			}

			r.refused[at] = err
		}

		refusals = append(refusals, fmt.Errorf("section at %d: %w", off, err))
	}

	return entries, errors.Join(refusals...)
}

// section parses the section at offset at of the file, which ends at or
// before end.
func (r *Reader) section(at, end int) (Entry, error) {
	b := r.data[at:end]

	kind, err := Kind(b)
	if err != nil {
		return Entry{}, err
	}

	if kind == KindPointer {
		p, err := ParsePointer(b)
		if err != nil {
			return Entry{}, err
		}

		return Entry{Pointer: &p}, nil
	}

	// The budget is asked before the section is parsed, so that a section
	// past it costs nothing. Kind has checked that b has the 8 bytes.
	size := binary.LittleEndian.Uint32(b[4:])
	if uint64(r.used)+uint64(size) > uint64(len(r.data)) {
		return Entry{}, fmt.Errorf("%w: the file's sections hold more bytes than the file", ErrFormat)
	}

	s, err := Parse(b)
	if err != nil {
		return Entry{}, err
	}

	r.used += int(size)

	return Entry{Messages: s}, nil
}

// BuildVector lays sections out as the linker lays out the Message utility's
// program sections: the header, a self-relative longword for each section, a
// longword of 0, and the sections one after another. Each element of
// sections is the bytes of a message section or of a pointer section.
//
// govax uses it for the compiled sections that it carries itself, and the
// tests use it to make inputs.
func BuildVector(sections ...[]byte) []byte {
	list := len(VectorHeader)
	first := list + 4*len(sections) + 4

	b := append([]byte(nil), VectorHeader[:]...)
	b = append(b, make([]byte, first-list)...)

	at := first

	for i, s := range sections {
		longword := list + 4*i
		binary.LittleEndian.PutUint32(b[longword:], uint32(at-longword))

		b = append(b, s...)
		at += len(s)
	}

	return b
}
