package tapeimage

import "encoding/binary"

// The 32-bit words of the format (TAPE-FORMAT.md §3). Every one is
// little-endian in the file.
const (
	// wordTapeMark is a tape mark: a file separator.
	wordTapeMark uint32 = 0x00000000

	// wordEOM is the end-of-medium marker: reading forward stops before
	// it, as at the end of the file.
	wordEOM uint32 = 0xFFFFFFFF

	// wordGap is one 4-byte word of an erase gap, skipped when read.
	wordGap uint32 = 0xFFFFFFFE

	// wordHalfGapForward is what a forward reader sees where a record of
	// odd size was written over the start of a gap and left only the
	// last two bytes of a gap word (TAPE-FORMAT.md §6.3): the reader
	// steps 2 bytes, not 4, and goes on with whole gap words.
	wordHalfGapForward uint32 = 0xFFFEFFFF

	// errorFlag is bit 31 of a record's length word: the record was
	// recorded with an error. Its data is there and is read, but the read
	// reports a data error.
	errorFlag uint32 = 0x80000000

	// reservedBits are bits 30:24 of a length word, which must be zero.
	// Every marker has them all ones (or is zero), which is why a length
	// can never be mistaken for a marker.
	reservedBits uint32 = 0x7F000000

	// lengthBits are bits 23:0 of a length word: the record's byte count.
	lengthBits uint32 = 0x00FFFFFF
)

// MaxRecord is the largest record the format can hold: 16,777,215
// bytes. VMS never writes a tape block over 65,535 bytes; the drivers
// above set their own limits.
const MaxRecord = int(lengthBits)

// wordSize is the size of every metadatum in the file.
const wordSize = 4

// padded is the size n bytes of data take in the file: n, rounded up to
// an even number.
func padded(n int) int64 { return int64(n + n&1) }

// recordSize is the whole size of a record of n bytes in the file: its two
// length words, its data, and its pad byte.
func recordSize(n int) int64 { return 2*wordSize + padded(n) }

// isLength reports whether w is a well-formed record length word: zero in
// bits 30:24 and a byte count that isn't zero.
func isLength(w uint32) bool { return w&reservedBits == 0 && w&lengthBits != 0 }

// isReverseHalfGap reports whether w, read backward (the word ending at
// the position), is a half-gap as a reverse reader sees one: the last two
// bytes of what came before the gap, then FF FF (TAPE-FORMAT.md §6.3).
// What came before may be a tape mark (FFFF0000), a record's trailing
// length (FFFF00xx, or FFFF80xx with the error flag), or another gap word
// (FFFFFFFF; never an end-of-medium marker, which a reverse reader can't
// meet, since the position never goes past one).
func isReverseHalfGap(w uint32) bool {
	if w == wordEOM {
		return true
	}

	high := w & 0xFFFFFF00

	return high == 0xFFFF0000 || high == 0xFFFF8000
}

// encodeRecord returns a record of data as it goes in the file, with the
// error flag set if flagged: leading length, data, a zero pad byte if the
// size is odd, trailing length.
func encodeRecord(data []byte, flagged bool) []byte {
	w := uint32(len(data))
	if flagged {
		w |= errorFlag
	}

	b := make([]byte, recordSize(len(data)))
	binary.LittleEndian.PutUint32(b, w)
	copy(b[wordSize:], data)
	binary.LittleEndian.PutUint32(b[len(b)-wordSize:], w)

	return b
}
