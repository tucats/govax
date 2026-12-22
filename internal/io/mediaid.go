package io

import (
	"strconv"
	"strings"
)

// MediaID is a device's DVI$_MEDIA_ID: its media name and type packed in
// a longword as DIGITAL packs them: the name's number in bits 0 to 6, up
// to three letters of the name before it in the 5-bit fields at bits 17,
// 12, and 7 (first letter highest), and the type's two letters at bits
// 27 and 22, each letter its place in the alphabet (A is 1) and a
// missing one 0. A TU81 drive of type MU is %X6D695051: 81, then T, U,
// none, then M, U, as VMS 7.1's MUA0: said (testdata/tp197's D01); an
// RX33 of type DU is %X25658021, as VMS 7.1's BACKUP/PHYSICAL recorded
// it (testdata/inc202's P01). A name or type that isn't letters and a
// number gives what it can: a character that isn't a letter counts as
// none.
func MediaID(name, mediaType string) uint32 {
	name = strings.ToUpper(name)

	// The name's letters are its leading non-digits; its number the
	// digits after them.
	i := 0
	for i < len(name) && (name[i] < '0' || name[i] > '9') {
		i++
	}

	letters, number := name[:i], name[i:]

	n, _ := strconv.ParseUint(number, 10, 32)
	id := uint32(n) & 0x7F

	for k, shift := range []uint{17, 12, 7} {
		id |= mediaLetter(letters, k) << shift
	}

	mediaType = strings.ToUpper(mediaType)
	for k, shift := range []uint{27, 22} {
		id |= mediaLetter(mediaType, k) << shift
	}

	return id
}

// mediaLetter is the kth character of s as a media ID's 5-bit letter:
// 1 for A to 26 for Z, and 0 past the end of s or for anything else.
func mediaLetter(s string, k int) uint32 {
	if k >= len(s) || s[k] < 'A' || s[k] > 'Z' {
		return 0
	}

	return uint32(s[k]-'A') + 1
}
