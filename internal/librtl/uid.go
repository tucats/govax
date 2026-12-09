package librtl

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// The UID routines: LIB$UID_TO_ASCII, LIB$ASCII_TO_UID, and
// LIB$COMPARE_UID (docs/planning/PHASE-158, V.23 and D.13). A UID is the
// 16-byte universally unique identifier $CREATE_UID makes. No manual at
// hand describes the routines; VMS 7.1's answers to testdata/lib158's
// LIB158X settled what govax does.
//
// A UID's text is DCE's: 36 characters, five groups of hexadecimal digits
// joined by hyphens, "04030201-0605-0807-090A-0B0C0D0E0F10" for the bytes
// 01 02 ... 10. The first three groups are numbers, a longword and two
// words, so their bytes appear reversed (the VAX stores a number's low
// byte first); the last two groups are the remaining eight bytes in the
// order they lie in memory.

// uidLength is the bytes in a UID, and uidTextLength the characters in
// its text.
const (
	uidLength     = 16
	uidTextLength = 36
)

// libBadFormat is LIB$_BADFORMAT: ASCII_TO_UID's text isn't a UID.
var libBadFormat = vmsdef.Symbols["LIB$_BADFORMAT"]

// uidText returns the text of the UID uid.
func uidText(uid []byte) string {
	return fmt.Sprintf("%08X-%04X-%04X-%02X%02X-%X",
		binary.LittleEndian.Uint32(uid[0:4]),
		binary.LittleEndian.Uint16(uid[4:6]),
		binary.LittleEndian.Uint16(uid[6:8]),
		uid[8], uid[9], uid[10:16])
}

// parseUID returns the UID whose text is s, in either case, and whether
// s is one. Trailing blanks are ignored, so that a fixed-length string
// UID_TO_ASCII padded reads back (govax's choice, unconfirmed).
func parseUID(s string) ([]byte, bool) {
	s = strings.TrimRight(s, " ")

	groups := strings.Split(s, "-")
	if len(s) != uidTextLength || len(groups) != 5 {
		return nil, false
	}

	// The digits each group holds, and how many of its bytes are a
	// number (shown high byte first) rather than bytes in order.
	widths := [5]int{8, 4, 4, 4, 12}
	numeric := [5]bool{true, true, true, false, false}
	uid := make([]byte, 0, uidLength)

	for i, g := range groups {
		if len(g) != widths[i] {
			return nil, false
		}

		var part []byte

		for j := 0; j < len(g); j += 2 {
			b, err := strconv.ParseUint(g[j:j+2], 16, 8)
			if err != nil {
				return nil, false
			}

			part = append(part, byte(b))
		}

		if numeric[i] {
			for l, r := 0, len(part)-1; l < r; l, r = l+1, r-1 {
				part[l], part[r] = part[r], part[l]
			}
		}

		uid = append(uid, part...)
	}

	return uid, true
}

// loadUID reads the UID at addr.
func loadUID(env *corevms.Environment, addr uint32) ([]byte, error) {
	uid := make([]byte, uidLength)

	return uid, env.Memory().Load(env.CPU(), addr, uid)
}

// libUIDToASCII is LIB$UID_TO_ASCII:
//
//	status = LIB$UID_TO_ASCII(uid, string)
//
// It writes the UID at uid (by reference) as text into string (by
// descriptor), padded with blanks; LIB$_STRTRU when the 36 characters
// don't fit, as VMS 7.1's did into 32 (X22). A third argument isn't
// touched (X11). A UID or string that can't be reached is SS$_ACCVIO,
// signaled (unconfirmed).
func libUIDToASCII(env *corevms.Environment, argv []uint32) (uint32, error) {
	uid, err := loadUID(env, arg(argv, 0))
	if err != nil {
		return memoryFault(env, err)
	}

	_, truncated, err := writeString(env, arg(argv, 1), uidText(uid))
	if err != nil {
		return stringFailure(env, err)
	}

	if truncated {
		return libStrTru, nil
	}

	return ssNormal, nil
}

// libASCIIToUID is LIB$ASCII_TO_UID:
//
//	status = LIB$ASCII_TO_UID(string, uid)
//
// It reads string (by descriptor) as a UID's text, in either case, and
// writes the UID at uid (by reference). Text that isn't a UID's is
// LIB$_BADFORMAT, returned, with nothing written (X14).
func libASCIIToUID(env *corevms.Environment, argv []uint32) (uint32, error) {
	text, err := readString(env, arg(argv, 0))
	if err != nil {
		return stringFailure(env, err)
	}

	uid, ok := parseUID(text)
	if !ok {
		return libBadFormat, nil
	}

	if err := env.Memory().Store(env.CPU(), arg(argv, 1), uid); err != nil {
		return memoryFault(env, writing(err))
	}

	return ssNormal, nil
}

// libCompareUID is LIB$COMPARE_UID:
//
//	status = LIB$COMPARE_UID(uid1, uid2, result)
//
// It compares the two UIDs (by reference) and writes the longword result:
// 0 when they are equal, -1 when uid1 is the lesser (X19, X20), 1 when
// it is the greater (unconfirmed: VMS's case was lost to the probe's
// argument list). The UIDs compare as their text does: the three
// numbers, then the bytes in order. The result is required: without it
// the write to address 0 is SS$_ACCVIO, signaled, as on VMS 7.1 (X16).
func libCompareUID(env *corevms.Environment, argv []uint32) (uint32, error) {
	a, err := loadUID(env, arg(argv, 0))
	if err != nil {
		return memoryFault(env, err)
	}

	b, err := loadUID(env, arg(argv, 1))
	if err != nil {
		return memoryFault(env, err)
	}

	// The text is fixed-width uppercase hexadecimal, so comparing it is
	// comparing the numbers and bytes it shows.
	result := uint32(strings.Compare(uidText(a), uidText(b)))

	if err := env.Memory().StoreLongword(env.CPU(), arg(argv, 2), result); err != nil {
		return memoryFault(env, writing(err))
	}

	return ssNormal, nil
}
