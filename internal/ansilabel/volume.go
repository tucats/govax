package ansilabel

import (
	"strconv"
	"strings"
)

// Volume1 is a tape's VOL1 label, the first record on the tape:
//
//	1-4    "VOL1"
//	5-10   the volume identifier (its label), padded with spaces
//	11     the accessibility character, a space for none; VMS writes
//	       ProtectedAccessibility, "1", on a volume it protects
//	12-24  reserved
//	25-37  the implementation identifier, "DECFILE11A" when a VOL2
//	       follows (VMS writes it only then)
//	38-51  the owner identifier
//	52-79  reserved
//	80     the label standard's version: "3", or "4" on a volume VMS
//	       protects
//
// VMS 7.1 wrote the protected forms for every volume INITIALIZE/
// PROTECTION made (testdata/ans199b), and the others for the rest
// (testdata/tp197, ans199).
type Volume1 struct {
	ID             string // the volume's label, up to 6 characters
	Accessibility  byte   // 0 for none (a space on the tape)
	Implementation string // up to 13 characters
	Owner          string // up to 14 characters
	Version        byte   // the standard's version: '3', or '4' protected
}

// Implementation is the implementation identifier VMS writes in VOL1
// when it writes a VOL2, and in every HDR1 as the system code.
const Implementation = "DECFILE11A"

// StandardVersion is the label standard's version VMS writes in VOL1's
// last position, and ProtectedVersion the one it writes on a volume it
// protects (a VOL2 follows).
const (
	StandardVersion  = '3'
	ProtectedVersion = '4'
)

// ProtectedAccessibility is the accessibility character VMS writes in
// VOL1 and in each HDR1 of a volume it protects, unless /LABEL=
// VOLUME_ACCESSIBILITY gives VOL1 another. It isn't a lock, as other
// characters are: VMS mounts such a volume without /OVERRIDE=
// ACCESSIBILITY, its VOL2 deciding who may (testdata/ans199's P cases).
const ProtectedAccessibility = '1'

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
// Applications guide, 1.3.1.5.2), as VMS 7.1 wrote it for fourteen
// protections and owners (testdata/ans199b):
//
//	1-4    "VOL2"
//	5-7    "D%C"
//	8-13   the world's access and the owner's group
//	14-19  the group's access and the owner's member
//	20-80  spaces
//
// Each of the two fields is a category's access and a number: the
// number in six octal digits, the first of them offset by the access,
// "0" for none ("000200"), "A" for read ("A00200"; member 123456 is
// "B23456"). A category that may write has a blank field, which records
// no number. So only read and write are kept, and write-only is kept as
// read and write; execute and delete, and the system and owner
// categories, aren't kept at all. VMS read a blank field back as read,
// write, execute, and delete, and its number as the mounter's (a VOL2 of
// "D%CA00200" and a blank group field mounted by [1,4] had owner
// [200,4]), "0" as execute and delete, and "A" as read, execute, and
// delete.
type Volume2 struct {
	// Owner is the owner UIC, group<<16 | member. A part a blank field
	// doesn't record is 0 in a label read, and GroupKnown or MemberKnown
	// is false.
	Owner uint32

	// Protection is the protection mask, a set bit denying. Format reads
	// only the group's and the world's read and write bits; ParseVolume2
	// gives only those, execute and delete granted in every category.
	Protection uint16

	// GroupKnown and MemberKnown say that a label read recorded the
	// owner's group and member.
	GroupKnown, MemberKnown bool
}

// The bits of a protection mask's category (a set bit denies): read and
// write, the only ones VOL2 keeps, and where the group's and the world's
// categories are.
const (
	denyRead    = 1
	denyWrite   = 2
	groupShift  = 8
	worldShift  = 12
	volumeMark  = "D%C"
	accessNone  = '0'
	accessRead  = 'A'
	fieldDigits = 6
)

// Name is "VOL2".
func (*Volume2) Name() string { return "VOL2" }

// Format is v as the 80 bytes written on the tape.
func (v *Volume2) Format() []byte {
	r := newRecord("VOL2")
	r.put(5, 7, volumeMark)
	r.put(8, 13, ownerField(v.Protection>>worldShift, v.Owner>>16))
	r.put(14, 19, ownerField(v.Protection>>groupShift, v.Owner&0xFFFF))

	return r.b
}

// OwnerFor is the volume's owner as VMS reads it for a mounter whose
// UIC is uic: the group and member VOL2 recorded, and the mounter's own
// for a part a blank field didn't (testdata/ans199b's V07 and V08,
// [200,4] for SYSTEM's mount). A VOL2 made by Format and not read has
// both parts.
func (v *Volume2) OwnerFor(uic uint32) uint32 {
	if !v.GroupKnown && !v.MemberKnown && v.Owner != 0 {
		return v.Owner
	}

	owner := v.Owner
	if !v.GroupKnown {
		owner = owner&0xFFFF | uic&^0xFFFF
	}

	if !v.MemberKnown {
		owner = owner&^0xFFFF | uic&0xFFFF
	}

	return owner
}

// ownerField is one of VOL2's two fields: a category's access (its four
// mask bits, a set bit denying) and the number written with it.
func ownerField(category uint16, n uint32) string {
	if category&denyWrite == 0 {
		return "" // may write: a blank field
	}

	digits := strconv.FormatUint(uint64(n), 8)
	if len(digits) < fieldDigits {
		digits = strings.Repeat("0", fieldDigits-len(digits)) + digits
	}

	base := byte(accessNone)
	if category&denyRead == 0 {
		base = accessRead
	}

	return string(base+digits[0]-'0') + digits[1:]
}

// ParseVolume2 reads a VOL2 label.
func ParseVolume2(b []byte) (*Volume2, error) {
	r, err := readRecord(b, "VOL2")
	if err != nil {
		return nil, err
	}

	v := &Volume2{}

	world, group, ok := parseOwnerField(r.text(8, 13))
	if !ok {
		return nil, &FieldError{Label: r.id, Field: "world access and group", Text: r.text(8, 13)}
	}

	v.Protection |= world.deny << worldShift
	v.Owner |= group.n << 16
	v.GroupKnown = group.known

	groupAccess, member, ok := parseOwnerField(r.text(14, 19))
	if !ok {
		return nil, &FieldError{Label: r.id, Field: "group access and member", Text: r.text(14, 19)}
	}

	v.Protection |= groupAccess.deny << groupShift
	v.Owner |= member.n
	v.MemberKnown = member.known

	return v, nil
}

// fieldAccess is a VOL2 field's access, as mask bits denying; fieldNumber
// its number, and whether the field recorded one.
type (
	fieldAccess struct{ deny uint16 }
	fieldNumber struct {
		n     uint32
		known bool
	}
)

// parseOwnerField reads one of VOL2's two fields, six characters: blank,
// or an access letter or digit and five octal digits.
func parseOwnerField(text string) (fieldAccess, fieldNumber, bool) {
	if strings.TrimSpace(text) == "" {
		return fieldAccess{}, fieldNumber{}, true
	}

	if len(text) != fieldDigits {
		return fieldAccess{}, fieldNumber{}, false
	}

	var (
		access fieldAccess
		high   byte
	)

	switch c := text[0]; {
	case c >= accessNone && c <= accessNone+7:
		access.deny, high = denyRead|denyWrite, c-accessNone
	case c >= accessRead && c <= accessRead+7:
		access.deny, high = denyWrite, c-accessRead
	default:
		return fieldAccess{}, fieldNumber{}, false
	}

	n := uint32(high)

	for i := 1; i < fieldDigits; i++ {
		c := text[i]
		if c < '0' || c > '7' {
			return fieldAccess{}, fieldNumber{}, false
		}

		n = n<<3 | uint32(c-'0')
	}

	if n > 0xFFFF {
		return fieldAccess{}, fieldNumber{}, false
	}

	return access, fieldNumber{n: n, known: true}, true
}

// hex is n in width upper-case hexadecimal digits, zero-filled.
func hex(n uint64, width int) string {
	s := strings.ToUpper(strconv.FormatUint(n, 16))
	if len(s) < width {
		s = strings.Repeat("0", width-len(s)) + s
	}

	return s
}
