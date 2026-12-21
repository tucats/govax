package corevms

import (
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// The attributes the tape ACP reads (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 7), as VMS 7.1 gave them for testdata/ans199's
// A05: a disk's record attributes, protection, owner, dates, and name,
// and a tape file's own: ATR$C_BLOCKSIZE (HDR2's block length),
// ATR$C_HDR1_ACC (HDR1's accessibility character), ATR$C_BUFFER_OFFSET
// (0: VMS's files have none), and ATR$C_FILNAM (the name's first nine
// characters in RAD-50). User labels (ATR$C_USERLABEL, ATR$C_ENDLBLAST)
// are SS$_BADATTRIB, as they were on VMS 7.1. A file's protection is 0
// and its owner the volume's (the device's owner UIC), as there.

// tapeAttributes is every attribute code the tape ACP reads.
var tapeAttributes = func() map[uint32]diskAttribute {
	t := map[uint32]diskAttribute{}

	for _, name := range []string{
		"ATR$C_UCHAR", "ATR$C_RECATTR", "ATR$C_FPRO", "ATR$C_UIC", "ATR$C_CREDATE",
		"ATR$C_REVDATE", "ATR$C_EXPDATE", "ATR$C_BAKDATE", "ATR$C_ASCNAME",
	} {
		t[atrCode(name)] = diskAttributes[atrCode(name)]
	}

	t[atrCode("ATR$C_BLOCKSIZE")] = diskAttribute{
		get: func(a *rms.ACPAttributes) []byte { return wordBytes(a.BlockSize) },
		max: int(atrCode("ATR$S_BLOCKSIZE")),
	}
	t[atrCode("ATR$C_HDR1_ACC")] = diskAttribute{
		get: func(a *rms.ACPAttributes) []byte { return []byte{a.Accessibility} },
		max: int(atrCode("ATR$S_HDR1_ACC")),
	}
	t[atrCode("ATR$C_BUFFER_OFFSET")] = diskAttribute{
		get: func(*rms.ACPAttributes) []byte { return wordBytes(0) },
		max: int(atrCode("ATR$S_BUFFER_OFFSET")),
	}
	t[atrCode("ATR$C_FILNAM")] = diskAttribute{
		get: func(a *rms.ACPAttributes) []byte { return rad50Name(a.Name) },
		max: int(atrCode("ATR$S_FILNAM")),
	}

	return t
}()

// rad50Chars are RAD-50's 40 characters, each's value its index: a
// space, the letters, $, a period, an unused code, and the digits.
const rad50Chars = " ABCDEFGHIJKLMNOPQRSTUVWXYZ$.%0123456789"

// rad50Name is spec's name (before its type) as ATR$C_FILNAM holds it:
// its first nine characters, padded with spaces, in RAD-50, three to a
// word (the first times 40 squared, plus the second times 40, plus the
// third). A character RAD-50 lacks counts as a space (unconfirmed).
func rad50Name(spec string) []byte {
	name, _, _ := strings.Cut(strings.ToUpper(spec), ".")
	name = (name + "         ")[:9]

	var out []byte

	for i := 0; i < 9; i += 3 {
		word := uint16(0)

		for _, c := range name[i : i+3] {
			v := strings.IndexRune(rad50Chars, c)
			if v < 0 {
				v = 0
			}

			word = word*40 + uint16(v)
		}

		out = append(out, wordBytes(word)...)
	}

	return out
}
