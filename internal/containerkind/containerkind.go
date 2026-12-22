// Package containerkind tells a disk container from a tape reel: what a
// host file holds, read from its first bytes, and the class an
// administrator gives a container in containers.json.
//
// A container is a host file that govax puts in a drive (rms's
// attach.go). A disk drive's holds a Files-11 volume, 512-byte blocks
// with a home block in the second; a tape drive's is a reel in the SIMH
// tape image format (docs/planning/TAPE-FORMAT.md), records and tape
// marks each framed by length words. Put one in the other kind of drive
// and the first write ruins it: INITIALIZE of a tape writes its label
// over a disk's boot and home blocks, and INITIALIZE of a disk writes a
// volume over a tape's records.
//
// Identify looks at a file and says which it is when the bytes leave no
// doubt, and Unknown otherwise:
//
//   - a disk: "DECFILE11" (ODS-1's DECFILE11A or ODS-2's DECFILE11B) in
//     the format field of a home block at block 1, where INITIALIZE puts
//     it, or a raw CD-ROM's sector dump (IsRawCD). The checksums aren't
//     asked: a disk whose home block is damaged is still a disk, worth
//     protecting;
//   - a tape: a record first, and the objects after it, as many as
//     tapeObjects, well-formed, or ending at the end of the medium. A
//     disk's first bytes are never that by chance: the length words that
//     frame a record must agree, object after object.
//
// What is neither is Unknown: an empty file, which is a blank reel (and
// a disk of no blocks, which nothing can use), a container that is all
// zeros (to a tape drive, nothing but tape marks), or one holding raw
// data. Nothing in those is lost to a write, so they aren't refused; a
// container list's class covers them when it matters.
//
// A leaf: it imports only tapeimage, for the tape format's walk.
package containerkind

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tucats/govax/internal/tapeimage"
)

// Kind is what a container is, or is to be.
type Kind int

// The kinds of container.
const (
	// Unknown is a container that Identify can't place, or a list entry
	// with no class.
	Unknown Kind = iota

	// Disk is a disk container: a Files-11 volume's blocks.
	Disk

	// Tape is a tape reel in the SIMH tape image format.
	Tape
)

// String is the kind as a word, as the container list writes a class:
// "disk", "tape", or "unknown".
func (k Kind) String() string {
	switch k {
	case Disk:
		return "disk"
	case Tape:
		return "tape"
	}

	return "unknown"
}

// ParseClass reads a container list's "class": "disk" or "tape", in any
// case. Anything else is an error, which makes the list unusable (it
// fails closed), so that a misspelled class doesn't quietly protect
// nothing.
func ParseClass(s string) (Kind, error) {
	switch strings.ToLower(s) {
	case "disk":
		return Disk, nil
	case "tape":
		return Tape, nil
	}

	return Unknown, fmt.Errorf("class %q is not \"disk\" or \"tape\"", s)
}

// Evidence is what a file held that Identify went by, for the message
// that refuses it.
type Evidence int

// The evidence Identify finds.
const (
	// NoEvidence: Identify found nothing (Unknown).
	NoEvidence Evidence = iota

	// HomeBlock: a Files-11 home block in block 1.
	HomeBlock

	// RawCD: a raw CD-ROM sector dump.
	RawCD

	// TapeImage: records and tape marks in the SIMH tape image format.
	TapeImage
)

// The places and sizes Identify reads.
const (
	// blockSize is a disk block's size.
	blockSize = 512

	// homeBlockLBN is the block INITIALIZE puts the home block in.
	homeBlockLBN = 1

	// formatOffset is where the home block's format field begins
	// (HM2$T_FORMAT in ODS-2, H.INDF's in ODS-1: 496 in both).
	formatOffset = 496

	// formatID is the format field's text, less its last letter, the
	// structure level: DECFILE11A is ODS-1, DECFILE11B ODS-2.
	formatID = "DECFILE11"

	// tapeObjects is how many objects of a tape Identify walks: enough
	// that a disk's bytes can't pass by chance, few enough that an all-zero
	// container (one tape mark per 4 bytes) costs nothing.
	tapeObjects = 16

	// rawCDSectorSize is a raw CD-ROM sector's size: 12 bytes of sync, 4
	// of header, 2048 of data, and 288 of error correction.
	rawCDSectorSize = 2352
)

// Identify says what the file r of size bytes holds, and what it went
// by: Disk, Tape, or Unknown with NoEvidence. A read that fails counts
// as nothing found: the attach that follows reports a host failure on
// its own terms.
func Identify(r io.ReaderAt, size int64) (Kind, Evidence) {
	if hasHomeBlock(r, size) {
		return Disk, HomeBlock
	}

	if IsRawCD(r, size) {
		return Disk, RawCD
	}

	if isTapeImage(r) {
		return Tape, TapeImage
	}

	return Unknown, NoEvidence
}

// hasHomeBlock reports whether block 1 has a Files-11 home block's
// format field.
func hasHomeBlock(r io.ReaderAt, size int64) bool {
	off := int64(homeBlockLBN*blockSize + formatOffset)
	if size < off+int64(len(formatID))+1 {
		return false
	}

	b := make([]byte, len(formatID)+1)
	if _, err := r.ReadAt(b, off); err != nil {
		return false
	}

	level := b[len(formatID)]

	return string(b[:len(formatID)]) == formatID && (level == 'A' || level == 'B')
}

// IsRawCD reports whether the file r of size bytes is a raw CD-ROM's
// sector dump: a whole number of 2352-byte sectors, the first beginning
// with a sector's 12 bytes of sync (00, ten FFs, 00).
func IsRawCD(r io.ReaderAt, size int64) bool {
	if size <= 0 || size%rawCDSectorSize != 0 {
		return false
	}

	sync := make([]byte, 12)
	if _, err := r.ReadAt(sync, 0); err != nil {
		return false
	}

	if sync[0] != 0 || sync[11] != 0 {
		return false
	}

	for _, b := range sync[1:11] {
		if b != 0xFF {
			return false
		}
	}

	return true
}

// isTapeImage reports whether r begins as a tape does: a record, then
// well-formed objects to the tapeObjects'th, or to the end of the
// medium.
func isTapeImage(r io.ReaderAt) bool {
	seen := 0
	good := true

	// tapeimage.Walk calls this function with each object in turn; it
	// returns false to stop the walk.
	visit := func(o tapeimage.Object) bool {
		switch {
		case seen == 0 && o.Kind != tapeimage.KindRecord:
			good = false
		case o.Kind == tapeimage.KindEnd && o.Status != tapeimage.StatusEOM:
			good = false
		}

		seen++

		return good && o.Kind != tapeimage.KindEnd && seen < tapeObjects
	}

	if _, err := tapeimage.Walk(readOnly{r}, visit); err != nil {
		return false
	}

	return good && seen > 0
}

// readOnly gives a reader the write method a tapeimage.Medium has too,
// which Walk never calls. (Embedding io.ReaderAt in the struct gives it
// the reader's ReadAt as its own.)
type readOnly struct {
	io.ReaderAt
}

// errReadOnly is readOnly's answer to a write.
var errReadOnly = errors.New("containerkind: the file is only read")

func (readOnly) WriteAt([]byte, int64) (int, error) { return 0, errReadOnly }

// simhFooterSignature begins the block of metadata simh writes after a
// disk image's last block: "simh", then the simulator's name, the
// drive's type ("RX33"), and its sizes, as the probe's containers had
// them (testdata/inc202's source.dsk and target.dsk, 2401 blocks of
// which the disk's are 2400).
const simhFooterSignature = "simh"

// HasSimhFooter reports whether the disk image r of size bytes ends with
// simh's block of metadata, which isn't one of the disk's blocks.
func HasSimhFooter(r io.ReaderAt, size int64) bool {
	const block = 512

	if size < 2*block || size%block != 0 {
		return false
	}

	buf := make([]byte, len(simhFooterSignature))
	if _, err := r.ReadAt(buf, size-block); err != nil {
		return false
	}

	return string(buf) == simhFooterSignature
}
