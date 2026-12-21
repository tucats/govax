package ansilabel

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Size is the length of every label, in bytes.
const Size = 80

// Kind is a label's first three characters: VOL, HDR, EOF, or EOV.
type Kind string

// The kinds of label.
const (
	KindVolume Kind = "VOL"
	KindHeader Kind = "HDR"
	KindEOF    Kind = "EOF"
	KindEOV    Kind = "EOV"
)

// Trailer reports whether k is a trailer label's kind, EOF or EOV.
func (k Kind) Trailer() bool {
	return k == KindEOF || k == KindEOV
}

// Label is any label this package reads: a *Volume1, *Volume2,
// *Header1, *Header2, *Header3, or *Header4.
type Label interface {
	// Name is the label's identifier, its first four characters: "VOL1",
	// "HDR2", "EOF1", ...
	Name() string

	// Format is the label as the 80 bytes written on the tape.
	Format() []byte
}

// ErrSize is a record that isn't 80 bytes long, which can't be a label.
var ErrSize = errors.New("ansilabel: a label is 80 bytes")

// ErrUnknown is an 80-byte record that isn't a label this package reads:
// another standard's label, or data. VMS ignores such labels on input
// (the File Applications guide, 1.3.1.3).
var ErrUnknown = errors.New("ansilabel: not a label VMS reads")

// FieldError is a label whose field doesn't hold what it must: a number
// with something other than digits in it, or a date that isn't one.
type FieldError struct {
	Label string // the label's identifier, "HDR1"
	Field string // the field's name, "block count"
	Text  string // what the field held
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("ansilabel: %s's %s is %q", e.Label, e.Field, e.Text)
}

// Identify is the identifier of the label in record, its first four
// characters ("VOL1", "HDR3", ...), or "" when record isn't 80 bytes or
// doesn't begin with one this package reads.
func Identify(record []byte) string {
	if len(record) != Size {
		return ""
	}

	switch id := string(record[:4]); id {
	case "VOL1", "VOL2",
		"HDR1", "HDR2", "HDR3", "HDR4",
		"EOF1", "EOF2", "EOF3", "EOF4",
		"EOV1", "EOV2", "EOV3", "EOV4":
		return id
	}

	return ""
}

// Parse reads the label in record. It fails with ErrSize for a record
// that isn't 80 bytes, ErrUnknown for one that isn't a label this package
// reads, and a *FieldError for a label whose fields are malformed.
func Parse(record []byte) (Label, error) {
	if len(record) != Size {
		return nil, ErrSize
	}

	id := Identify(record)
	if id == "" {
		return nil, ErrUnknown
	}

	kind := Kind(id[:3])

	switch id[3] {
	case '1':
		if kind == KindVolume {
			return ParseVolume1(record)
		}

		return ParseHeader1(record)
	case '2':
		if kind == KindVolume {
			return ParseVolume2(record)
		}

		return ParseHeader2(record)
	case '3':
		return ParseHeader3(record)
	default:
		return ParseHeader4(record)
	}
}

// record is a label being read or written: 80 bytes and its identifier,
// with field access by the standard's 1-based character positions.
type record struct {
	b  []byte
	id string
}

// newRecord is an empty label, all spaces, beginning with id.
func newRecord(id string) *record {
	b := make([]byte, Size)
	for i := range b {
		b[i] = ' '
	}

	copy(b, id)

	return &record{b: b, id: id}
}

// readRecord is record, checked to be an 80-byte label whose identifier
// is id.
func readRecord(b []byte, kinds ...string) (*record, error) {
	if len(b) != Size {
		return nil, ErrSize
	}

	id := string(b[:4])
	if !slices.Contains(kinds, id) {
		return nil, ErrUnknown
	}

	return &record{b: b, id: id}, nil
}

// text is the field at character positions first to last, inclusive, as
// written.
func (r *record) text(first, last int) string {
	return string(r.b[first-1 : last])
}

// trimmed is the field at first to last, its trailing spaces removed.
func (r *record) trimmed(first, last int) string {
	return strings.TrimRight(r.text(first, last), " ")
}

// number is the decimal field at first to last: all spaces is 0, and
// anything but digits and spaces a *FieldError.
func (r *record) number(first, last int, field string) (int, error) {
	s := r.text(first, last)
	n := 0
	seen := false

	for i := 0; i < len(s); i++ {
		c := s[i]

		switch {
		case c >= '0' && c <= '9':
			n = n*10 + int(c-'0')
			seen = true
		case c == ' ' && !seen:
			// Leading spaces are padding.
		case c == ' ' && strings.TrimRight(s[i:], " ") == "":
			return n, nil
		default:
			return 0, &FieldError{Label: r.id, Field: field, Text: s}
		}
	}

	return n, nil
}

// put writes s at first to last, padded with spaces on the right, or cut
// to fit.
func (r *record) put(first, last int, s string) {
	field := r.b[first-1 : last]
	for i := range field {
		field[i] = ' '
	}

	copy(field, s)
}

// putNumber writes n at first to last as decimal digits, zero-filled on
// the left; a number too large for the field keeps its low digits, and a
// negative one is 0.
func (r *record) putNumber(first, last, n int) {
	if n < 0 {
		n = 0
	}

	width := last - first + 1
	s := fmt.Sprintf("%0*d", width, n)
	r.put(first, last, s[len(s)-width:])
}

// putByte writes c at position pos, a space for 0.
func (r *record) putByte(pos int, c byte) {
	if c == 0 {
		c = ' '
	}

	r.b[pos-1] = c
}

// blankAsZero is c, or 0 for a space: an accessibility character's "none".
func blankAsZero(c byte) byte {
	if c == ' ' {
		return 0
	}

	return c
}
