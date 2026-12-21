package ansilabel

import (
	"strconv"
	"strings"
)

// Volume1 is a tape's VOL1 label, the first record on the tape:
//
//	1-4    "VOL1"
//	5-10   the volume identifier (its label), padded with spaces
//	11     the accessibility character, a space for none
//	12-24  reserved
//	25-37  the implementation identifier, "DECFILE11A" when a VOL2
//	       follows (VMS writes it only then)
//	38-51  the owner identifier
//	52-79  reserved
//	80     the label standard's version, "3"
type Volume1 struct {
	ID             string // the volume's label, up to 6 characters
	Accessibility  byte   // 0 for none (a space on the tape)
	Implementation string // up to 13 characters
	Owner          string // up to 14 characters
	Version        byte   // the standard's version: '3' for VMS's tapes
}

// Implementation is the implementation identifier VMS writes in VOL1
// when it writes a VOL2, and in every HDR1 as the system code.
const Implementation = "DECFILE11A"

// StandardVersion is the label standard's version VMS writes in VOL1's
// last position.
const StandardVersion = '3'

// Name is "VOL1".
func (*Volume1) Name() string { return "VOL1" }

// Format is v as the 80 bytes written on the tape.
func (v *Volume1) Format() []byte {
	r := newRecord("VOL1")
	r.put(5, 10, v.ID)
	r.putByte(11, v.Accessibility)
	r.put(25, 37, v.Implementation)
	r.put(38, 51, v.Owner)
	r.putByte(80, v.Version)

	return r.b
}

// ParseVolume1 reads a VOL1 label.
func ParseVolume1(b []byte) (*Volume1, error) {
	r, err := readRecord(b, "VOL1")
	if err != nil {
		return nil, err
	}

	return &Volume1{
		ID:             r.trimmed(5, 10),
		Accessibility:  blankAsZero(r.b[10]),
		Implementation: r.trimmed(25, 37),
		Owner:          r.trimmed(38, 51),
		Version:        r.b[79],
	}, nil
}

// Volume2 is VMS's VOL2 label, the volume's protection and owner, which
// VMS writes only when a volume is given a protection (the File
// Applications guide, 1.3.1.5.2). Neither the guide nor a tape VMS wrote
// shows its layout, so this one is govax's own (the phase doc's Decision
// 4), unconfirmed:
//
//	1-4    "VOL2"
//	5-12   the owner UIC, 8 hexadecimal digits
//	13-16  the protection mask, 4 hexadecimal digits (VMS's: a set bit
//	       denies the access)
//	17-80  spaces
type Volume2 struct {
	Owner      uint32 // the owner UIC, group<<16 | member
	Protection uint16 // the protection mask, a set bit denying
}

// Name is "VOL2".
func (*Volume2) Name() string { return "VOL2" }

// Format is v as the 80 bytes written on the tape.
func (v *Volume2) Format() []byte {
	r := newRecord("VOL2")
	r.put(5, 12, hex(uint64(v.Owner), 8))
	r.put(13, 16, hex(uint64(v.Protection), 4))

	return r.b
}

// ParseVolume2 reads a VOL2 label.
func ParseVolume2(b []byte) (*Volume2, error) {
	r, err := readRecord(b, "VOL2")
	if err != nil {
		return nil, err
	}

	owner, err1 := strconv.ParseUint(r.text(5, 12), 16, 32)
	prot, err2 := strconv.ParseUint(r.text(13, 16), 16, 16)

	switch {
	case err1 != nil:
		return nil, &FieldError{Label: r.id, Field: "owner UIC", Text: r.text(5, 12)}
	case err2 != nil:
		return nil, &FieldError{Label: r.id, Field: "protection", Text: r.text(13, 16)}
	}

	return &Volume2{Owner: uint32(owner), Protection: uint16(prot)}, nil
}

// hex is n in width upper-case hexadecimal digits, zero-filled.
func hex(n uint64, width int) string {
	s := strings.ToUpper(strconv.FormatUint(n, 16))
	if len(s) < width {
		s = strings.Repeat("0", width-len(s)) + s
	}

	return s
}
