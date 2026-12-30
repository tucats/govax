package section

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// The fixed numbers of the format (MESSAGE-FORMAT.md, section 2).
const (
	// HeaderSize is the size in bytes of a message section's header.
	HeaderSize = 40

	// Mark is the word at offset 2 of every section, of either kind. The
	// reader takes it as the sign that the bytes are a section at all.
	Mark = 1234

	// indexMark is the word at offset 2 of every index block.
	indexMark = 123

	// indexHeader is the size in bytes of an index block's header, and
	// entrySize the size of each entry after it.
	indexHeader = 8
	entrySize   = 8

	// IndexEntries is the greatest number of entries in one index block,
	// which makes the block 512 bytes.
	IndexEntries = 63

	// recordHeader is the size in bytes of a message record before its two
	// counted strings.
	recordHeader = 9

	// MaxText is the longest text that the Message utility accepts. A text
	// of exactly this length is written with a count byte of 0 (the format
	// document's "A text of 256 bytes").
	MaxText = 256

	// maxDepth limits how many index blocks the reader follows from the
	// root to a message record. Eight levels of 63 entries is far more
	// messages than a section's offsets can address.
	maxDepth = 8
)

// The kinds of section, the byte at offset 0.
const (
	KindMessages = 0
	KindPointer  = 1
)

// CodeMask selects the part of a condition value that identifies a message
// in a section's index: the message number, the facility-specific bit, and
// the facility number (bits 3 to 27). The severity (bits 0 to 2) and the
// control bits (28 to 31) are not part of a message's identity.
const CodeMask = 0x0FFFFFF8

// ErrFormat is the error that every refusal of the reader wraps. Test for it
// with errors.Is.
var ErrFormat = errors.New("message section format")

// ErrNotSection is the refusal of bytes that do not carry a section's mark.
// It wraps ErrFormat.
var ErrNotSection = fmt.Errorf("%w: no section mark", ErrFormat)

// Message is one message of a section.
type Message struct {
	// Code is the message's condition value with the severity and the
	// control bits clear (see CodeMask).
	Code uint32

	// Name is the message's identification: the SYNTAX of
	// %JSON-E-SYNTAX. The Message utility keeps 15 characters at most.
	Name string

	// FAOCount is the number of $FAO arguments that the text takes
	// (/FAO_COUNT), and UserValue is the number that the source gave with
	// /USER_VALUE. $GETMSG returns both to its caller.
	FAOCount  uint8
	UserValue uint8

	// Text is the text as the source has it, FAO directives included. It
	// is bytes, not necessarily UTF-8.
	Text string
}

// Facility is one row of a section's facility table.
type Facility struct {
	// Number is bits 16 to 27 of the facility's condition values. A
	// facility of a customer's has the customer bit, 0x800, in it.
	Number uint16

	// Name is the facility's name: the JSON of %JSON-E-SYNTAX.
	Name string
}

// Section is a message section: its messages in ascending order of their
// codes, and its facilities in ascending order of their numbers.
type Section struct {
	Messages   []Message
	Facilities []Facility
}

// Lookup finds the message for a condition value. The value's severity and
// control bits are ignored, as $GETMSG ignores them.
func (s *Section) Lookup(value uint32) (Message, bool) {
	code := value & CodeMask

	// sort.Search does a binary search: it returns the first position whose
	// code is not less than the one we want.
	i := sort.Search(len(s.Messages), func(i int) bool {
		return s.Messages[i].Code >= code
	})

	if i < len(s.Messages) && s.Messages[i].Code == code {
		return s.Messages[i], true
	}

	return Message{}, false
}

// FacilityName finds a facility's name by its number, which is bits 16 to
// 27 of a condition value.
func (s *Section) FacilityName(number uint16) (string, bool) {
	for _, f := range s.Facilities {
		if f.Number == number {
			return f.Name, true
		}
	}

	return "", false
}

// Kind reports which kind of section starts at b's first byte: KindMessages
// or KindPointer. It checks the mark and nothing else.
func Kind(b []byte) (int, error) {
	if len(b) < 8 || binary.LittleEndian.Uint16(b[2:]) != Mark {
		return 0, ErrNotSection
	}

	switch b[0] {
	case KindMessages, KindPointer:
		return int(b[0]), nil
	}

	return 0, fmt.Errorf("%w: section kind %d", ErrFormat, b[0])
}

// Parse reads the message section that starts at b's first byte. Bytes
// after the section's own size are ignored, so b may be the rest of an image
// section.
//
// Parse trusts nothing in b. Any size or offset that does not lie within the
// section is an error that wraps ErrFormat, and so is an index whose codes
// do not ascend.
//
// The names and texts of the result share one copy of the section's bytes.
// Nothing stops the index of a section from naming one record for every
// code, so a copy of the text for each message could cost many times the
// section's size.
func Parse(b []byte) (*Section, error) {
	kind, err := Kind(b)
	if err != nil {
		return nil, err
	}

	if kind != KindMessages {
		return nil, fmt.Errorf("%w: a pointer section, not messages", ErrFormat)
	}

	if len(b) < HeaderSize {
		return nil, fmt.Errorf("%w: %d bytes is less than a header", ErrFormat, len(b))
	}

	size := binary.LittleEndian.Uint32(b[4:])
	if size < HeaderSize || uint64(size) > uint64(len(b)) {
		return nil, fmt.Errorf("%w: size %d of %d bytes", ErrFormat, size, len(b))
	}

	// From here on b is exactly the section, so one bounds check against
	// len(b) serves for every offset.
	b = b[:size]

	p := indexReader{b: b, text: string(b)}
	if err := p.block(binary.LittleEndian.Uint32(b[8:]), 0, 0); err != nil {
		return nil, err
	}

	facilities, err := parseFacilities(b, binary.LittleEndian.Uint32(b[12:]))
	if err != nil {
		return nil, err
	}

	return &Section{Messages: p.messages, Facilities: facilities}, nil
}

// indexReader collects the messages of a section while its index is walked.
type indexReader struct {
	b        []byte
	messages []Message

	// text is one copy of b as a string. Each message's name and text is
	// a part of it, which costs no copy of its own.
	text string

	// blocks counts the index blocks read so far. A section cannot hold
	// more blocks than its size divided by a block's header, so a higher
	// count means that entries name one block many times over, which
	// could otherwise cost time without end.
	blocks int
}

// block reads the index block at offset off and everything below it.
//
// after is the offset of the block that named this one (0 for the root): a
// lower block must lie at a higher offset, which is what keeps a chain of
// blocks from circling. depth counts the blocks above this one.
func (p *indexReader) block(off, after uint32, depth int) error {
	if depth >= maxDepth {
		return fmt.Errorf("%w: index deeper than %d blocks", ErrFormat, maxDepth)
	}

	p.blocks++
	if p.blocks > len(p.b)/indexHeader {
		return fmt.Errorf("%w: the index names its blocks more than once", ErrFormat)
	}

	if depth > 0 && off <= after {
		return fmt.Errorf("%w: index block at %d is named by a block at %d", ErrFormat, off, after)
	}

	if uint64(off)+indexHeader > uint64(len(p.b)) {
		return fmt.Errorf("%w: index block at %d", ErrFormat, off)
	}

	size := uint32(binary.LittleEndian.Uint16(p.b[off:]))
	if size < indexHeader || (size-indexHeader)%entrySize != 0 || uint64(off)+uint64(size) > uint64(len(p.b)) {
		return fmt.Errorf("%w: index block at %d has size %d", ErrFormat, off, size)
	}

	for e := off + indexHeader; e < off+size; e += entrySize {
		code := binary.LittleEndian.Uint32(p.b[e:])
		target := binary.LittleEndian.Uint32(p.b[e+4:])

		// An odd offset names a lower index block, one byte before it.
		if target&1 != 0 {
			if err := p.block(target-1, off, depth+1); err != nil {
				return err
			}

			continue
		}

		if n := len(p.messages); n > 0 && p.messages[n-1].Code >= code {
			return fmt.Errorf("%w: code %08X follows %08X", ErrFormat, code, p.messages[n-1].Code)
		}

		m, err := parseRecord(p.b, p.text, target)
		if err != nil {
			return err
		}

		m.Code = code
		p.messages = append(p.messages, m)
	}

	return nil
}

// parseRecord reads the message record at offset off of section b. text is
// b as a string, and the record's name and text are parts of it.
func parseRecord(b []byte, text string, off uint32) (Message, error) {
	// The shortest record has its header and two empty counted strings.
	const shortest = recordHeader + 2

	if uint64(off)+shortest > uint64(len(b)) {
		return Message{}, fmt.Errorf("%w: message record at %d", ErrFormat, off)
	}

	size := uint32(binary.LittleEndian.Uint16(b[off:]))
	if size < shortest || uint64(off)+uint64(size) > uint64(len(b)) {
		return Message{}, fmt.Errorf("%w: message record at %d has size %d", ErrFormat, off, size)
	}

	// r is the record alone, so the strings are checked against its size
	// and cannot reach into the next record.
	r := b[off : off+size]

	// The name is a counted string after the record's header, and the
	// text is a counted string after the name. Each is taken from text by
	// its place in the section.
	nameAt := recordHeader + 1
	if len(r) < nameAt || len(r) < nameAt+int(r[recordHeader]) {
		return Message{}, fmt.Errorf("%w: message record at %d: its name", ErrFormat, off)
	}

	nameEnd := nameAt + int(r[recordHeader])

	textAt := nameEnd + 1
	if len(r) < textAt || len(r) < textAt+int(r[nameEnd]) {
		return Message{}, fmt.Errorf("%w: message record at %d: its text", ErrFormat, off)
	}

	textEnd := textAt + int(r[nameEnd])

	return Message{
		Name:      text[int(off)+nameAt : int(off)+nameEnd],
		FAOCount:  r[5],
		UserValue: r[6],
		Text:      text[int(off)+textAt : int(off)+textEnd],
	}, nil
}

// parseFacilities reads the facility table at offset off of section b.
func parseFacilities(b []byte, off uint32) ([]Facility, error) {
	if uint64(off)+2 > uint64(len(b)) {
		return nil, fmt.Errorf("%w: facility table at %d", ErrFormat, off)
	}

	size := uint32(binary.LittleEndian.Uint16(b[off:]))
	if uint64(off)+2+uint64(size) > uint64(len(b)) {
		return nil, fmt.Errorf("%w: facility table at %d has size %d", ErrFormat, off, size)
	}

	t := b[off+2 : off+2+size]

	var facilities []Facility

	for len(t) > 0 {
		if len(t) < 3 {
			return nil, fmt.Errorf("%w: facility table at %d: a short entry", ErrFormat, off)
		}

		number := binary.LittleEndian.Uint16(t)

		name, rest, ok := counted(t[2:])
		if !ok {
			return nil, fmt.Errorf("%w: facility table at %d: a name", ErrFormat, off)
		}

		facilities = append(facilities, Facility{Number: number, Name: name})
		t = rest
	}

	return facilities, nil
}

// counted takes a counted string from the front of b: one byte with the
// length, then that many bytes. It returns the string and the bytes after
// it, and false if b is too short.
func counted(b []byte) (string, []byte, bool) {
	if len(b) < 1 || len(b) < 1+int(b[0]) {
		return "", nil, false
	}

	n := int(b[0])

	return string(b[1 : 1+n]), b[1+n:], true
}
