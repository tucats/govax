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
func Read(b []byte) ([]Entry, error) {
	offsets, err := ReadVector(b)
	if err != nil {
		return nil, err
	}

	var (
		entries  []Entry
		refusals []error
	)

	for _, off := range offsets {
		kind, err := Kind(b[off:])
		if err != nil {
			refusals = append(refusals, fmt.Errorf("section at %d: %w", off, err))

			continue
		}

		if kind == KindPointer {
			p, err := ParsePointer(b[off:])
			if err != nil {
				refusals = append(refusals, fmt.Errorf("section at %d: %w", off, err))

				continue
			}

			entries = append(entries, Entry{Pointer: &p})

			continue
		}

		s, err := Parse(b[off:])
		if err != nil {
			refusals = append(refusals, fmt.Errorf("section at %d: %w", off, err))

			continue
		}

		entries = append(entries, Entry{Messages: s})
	}

	return entries, errors.Join(refusals...)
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
