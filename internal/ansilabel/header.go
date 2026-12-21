package ansilabel

import (
	"encoding/binary"
	"strconv"
)

// Header1 is a file's HDR1 label, or, with Kind EOF or EOV, its EOF1 or
// EOV1 trailer label:
//
//	1-4    "HDR1"
//	5-21   the file identifier: the first 17 characters of its name
//	22-27  the file-set identifier: the first volume's label
//	28-31  the file section number
//	32-35  the file sequence number
//	36-39  the generation number
//	40-41  the generation version number
//	42-47  the creation date (Date)
//	48-53  the expiration date
//	54     the accessibility character
//	55-60  the block count: 0 in a header, the section's blocks in a
//	       trailer
//	61-73  the system code, "DECFILE11A" for VMS
//	74-80  reserved
type Header1 struct {
	Kind          Kind
	FileID        string // up to 17 characters, trailing spaces removed
	FileSet       string // up to 6 characters
	Section       int    // the file section number, from 1
	Sequence      int    // the file sequence number, from 1
	Generation    int    // from 1
	GenVersion    int    // 0 to 99
	Created       Date
	Expires       Date
	Accessibility byte // 0 for none (a space on the tape)
	BlockCount    int
	System        string // up to 13 characters
}

// Name is "HDR1", "EOF1", or "EOV1".
func (h *Header1) Name() string { return string(h.kind()) + "1" }

// kind is h's kind, HDR when it has none.
func (h *Header1) kind() Kind { return kindOr(h.Kind) }

// Version is the file's version, from its generation numbers.
func (h *Header1) Version() int { return Version(h.Generation, h.GenVersion) }

// SetVersion sets the generation numbers for the file's version v.
func (h *Header1) SetVersion(v int) { h.Generation, h.GenVersion = Generation(v) }

// Format is h as the 80 bytes written on the tape.
func (h *Header1) Format() []byte {
	r := newRecord(h.Name())
	r.put(5, 21, h.FileID)
	r.put(22, 27, h.FileSet)
	r.putNumber(28, 31, h.Section)
	r.putNumber(32, 35, h.Sequence)
	r.putNumber(36, 39, h.Generation)
	r.putNumber(40, 41, h.GenVersion)
	r.put(42, 47, h.Created.String())
	r.put(48, 53, h.Expires.String())
	r.putByte(54, h.Accessibility)
	r.putNumber(55, 60, h.BlockCount)
	r.put(61, 73, h.System)

	return r.b
}

// ParseHeader1 reads a HDR1, EOF1, or EOV1 label.
func ParseHeader1(b []byte) (*Header1, error) {
	r, err := readRecord(b, "HDR1", "EOF1", "EOV1")
	if err != nil {
		return nil, err
	}

	h := &Header1{
		Kind:          Kind(r.id[:3]),
		FileID:        r.trimmed(5, 21),
		FileSet:       r.trimmed(22, 27),
		Accessibility: blankAsZero(r.b[53]),
		System:        r.trimmed(61, 73),
	}

	numbers := []struct {
		first, last int
		field       string
		into        *int
	}{
		{28, 31, "file section number", &h.Section},
		{32, 35, "file sequence number", &h.Sequence},
		{36, 39, "generation number", &h.Generation},
		{40, 41, "generation version number", &h.GenVersion},
		{55, 60, "block count", &h.BlockCount},
	}

	for _, n := range numbers {
		if *n.into, err = r.number(n.first, n.last, n.field); err != nil {
			return nil, err
		}
	}

	dates := []struct {
		first, last int
		field       string
		into        *Date
	}{
		{42, 47, "creation date", &h.Created},
		{48, 53, "expiration date", &h.Expires},
	}

	for _, d := range dates {
		var ok bool
		if *d.into, ok = ParseDate(r.text(d.first, d.last)); !ok {
			return nil, &FieldError{Label: r.id, Field: d.field, Text: r.text(d.first, d.last)}
		}
	}

	return h, nil
}

// The record formats HDR2 names (its position 5).
const (
	FormatFixed     = 'F' // fixed-length records
	FormatVariable  = 'D' // variable-length records, each with a 4-digit length
	FormatSpanned   = 'S' // spanned records (another system's)
	FormatUndefined = 'U' // anything else
)

// The form controls HDR2's position 37 holds.
const (
	FormControlFortran = 'A' // FORTRAN carriage control
	FormControlNone    = 'M' // the records carry their own
	FormControlCR      = ' ' // a line feed and carriage return between records
)

// Header2 is a file's HDR2 label, or its EOF2 or EOV2:
//
//	1-4    "HDR2"
//	5      the record format (FormatFixed, ...)
//	6-10   the block length
//	11-15  the record length
//	16-50  the implementation-dependent field: VMS's position 16 a
//	       space when the RMS attributes are in HDR3, else the first of
//	       them (16-36 and 38-50); position 37 the form control
//	51-52  the buffer offset length
//	53-80  reserved
type Header2 struct {
	Kind         Kind
	RecordFormat byte
	BlockLength  int
	RecordLength int

	// RMSAttributes is positions 16 to 36 and 38 to 50, when position 16
	// isn't a space (RMS's attributes kept in HDR2 rather than HDR3): 34
	// characters, or "" when position 16 is a space.
	RMSAttributes string

	FormControl  byte // FormControlCR (a space) when 0
	BufferOffset int
}

// Name is "HDR2", "EOF2", or "EOV2".
func (h *Header2) Name() string { return string(kindOr(h.Kind)) + "2" }

// Format is h as the 80 bytes written on the tape.
func (h *Header2) Format() []byte {
	r := newRecord(h.Name())
	r.putByte(5, h.RecordFormat)
	r.putNumber(6, 10, h.BlockLength)
	r.putNumber(11, 15, h.RecordLength)

	if h.RMSAttributes != "" {
		a := h.RMSAttributes + "                                  "
		r.put(16, 36, a[:21])
		r.put(38, 50, a[21:34])
	}

	r.putByte(37, h.FormControl)
	r.putNumber(51, 52, h.BufferOffset)

	return r.b
}

// ParseHeader2 reads a HDR2, EOF2, or EOV2 label.
func ParseHeader2(b []byte) (*Header2, error) {
	r, err := readRecord(b, "HDR2", "EOF2", "EOV2")
	if err != nil {
		return nil, err
	}

	h := &Header2{
		Kind:         Kind(r.id[:3]),
		RecordFormat: r.b[4],
		FormControl:  r.b[36],
	}

	if r.b[15] != ' ' {
		h.RMSAttributes = r.text(16, 36) + r.text(38, 50)
	}

	numbers := []struct {
		first, last int
		field       string
		into        *int
	}{
		{6, 10, "block length", &h.BlockLength},
		{11, 15, "record length", &h.RecordLength},
		{51, 52, "buffer offset length", &h.BufferOffset},
	}

	for _, n := range numbers {
		if *n.into, err = r.number(n.first, n.last, n.field); err != nil {
			return nil, err
		}
	}

	return h, nil
}

// AttributesSize is the size of RMS's record attributes in HDR3.
const AttributesSize = 32

// Header3 is VMS's HDR3 label (or EOF3, EOV3): RMS's 32 bytes of record
// attributes, which VMS writes as eight little-endian longwords, each in
// 8 upper-case hexadecimal digits, so that the attributes' first four
// bytes (RTYPE, RATTRIB, and RSIZE) read "00C80202" for a variable
// record format (02) with carriage return (02) and a maximum of 200
// bytes (testdata/tp197's files.tap):
//
//	1-4    "HDR3"
//	5-68   the attributes, 64 hexadecimal digits
//	69-80  spaces
//
// What the 32 bytes mean is RMS's (the I/O manual's ACP-QIO record
// attributes area).
type Header3 struct {
	Kind       Kind
	Attributes [AttributesSize]byte
}

// Name is "HDR3", "EOF3", or "EOV3".
func (h *Header3) Name() string { return string(kindOr(h.Kind)) + "3" }

// Format is h as the 80 bytes written on the tape.
func (h *Header3) Format() []byte {
	r := newRecord(h.Name())

	for i := range AttributesSize / 4 {
		long := binary.LittleEndian.Uint32(h.Attributes[i*4:])
		r.put(5+i*8, 12+i*8, hex(uint64(long), 8))
	}

	return r.b
}

// ParseHeader3 reads a HDR3, EOF3, or EOV3 label.
func ParseHeader3(b []byte) (*Header3, error) {
	r, err := readRecord(b, "HDR3", "EOF3", "EOV3")
	if err != nil {
		return nil, err
	}

	h := &Header3{Kind: Kind(r.id[:3])}

	for i := range AttributesSize / 4 {
		text := r.text(5+i*8, 12+i*8)

		long, err := strconv.ParseUint(text, 16, 32)
		if err != nil {
			return nil, &FieldError{Label: r.id, Field: "record attributes", Text: r.text(5, 68)}
		}

		binary.LittleEndian.PutUint32(h.Attributes[i*4:], uint32(long))
	}

	return h, nil
}

// NameRestSize is the most HDR4 holds of a name past its first 17
// characters, so that a name has at most 17 + 62 = 79.
const NameRestSize = 62

// Header4 is VMS's HDR4 label (or EOF4, EOV4): the rest of a file's name
// past HDR1's 17 characters (testdata/tp197's files.tap):
//
//	1-4    "HDR4"
//	5      a space (its meaning unknown)
//	6-67   the rest of the name
//	68-69  the length of the rest, 2 digits ("00" for none)
//	70-80  spaces
//
// VMS writes a HDR4 for every file whose HDR3 it writes, long name or not.
type Header4 struct {
	Kind     Kind
	NameRest string // up to NameRestSize characters
}

// Name is "HDR4", "EOF4", or "EOV4".
func (h *Header4) Name() string { return string(kindOr(h.Kind)) + "4" }

// Format is h as the 80 bytes written on the tape.
func (h *Header4) Format() []byte {
	r := newRecord(h.Name())

	rest := h.NameRest
	if len(rest) > NameRestSize {
		rest = rest[:NameRestSize]
	}

	r.put(6, 67, rest)
	r.putNumber(68, 69, len(rest))

	return r.b
}

// ParseHeader4 reads a HDR4, EOF4, or EOV4 label. The rest of the name is
// as long as positions 68 and 69 say, or, when they don't hold a length
// that fits, positions 6 to 67 with their trailing spaces removed.
func ParseHeader4(b []byte) (*Header4, error) {
	r, err := readRecord(b, "HDR4", "EOF4", "EOV4")
	if err != nil {
		return nil, err
	}

	h := &Header4{Kind: Kind(r.id[:3])}

	n, err := r.number(68, 69, "name length")
	if err != nil || n > NameRestSize {
		h.NameRest = r.trimmed(6, 67)
	} else {
		h.NameRest = r.text(6, 5+n)
	}

	return h, nil
}

// kindOr is k, or HDR for none.
func kindOr(k Kind) Kind {
	if k == "" {
		return KindHeader
	}

	return k
}
