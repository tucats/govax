package damage

import (
	"encoding/binary"
	"fmt"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// Each function here makes one problem, named for the message VMS's
// ANALYZE/DISK_STRUCTURE gives it (docs/planning/PHASE-163 -
// ANALYZE DISK_STRUCTURE.md, A.4).

// BadChecksum spoils file n's header's checksum (BADHEADER).
func (v *Volume) BadChecksum(n uint32) error {
	return v.editHeader(n, false, func(raw []byte) {
		raw[offChecksum] ^= 0x55
	})
}

// SetAreaOffsets sets the word offsets of file n's header's ident, map,
// ACL, and reserved areas, in that order; out of order, the header is
// invalid (BADHEADER with BAD_MPOFFSET, AC_LSS_MP, or RS_LSS_AC).
func (v *Volume) SetAreaOffsets(n uint32, ident, mapArea, acl, reserved uint8) error {
	return v.EditHeader(n, func(raw []byte) {
		raw[offIdentOffset] = ident
		raw[offMapOffset] = mapArea
		raw[offACLOffset] = acl
		raw[offResOffset] = reserved
	})
}

// FreeHeader rewrites file n's header as a deleted one, its file number
// zero, leaving its index file bitmap bit set (DELHEADER_BUSY), its
// directory entry (BADDIRENT), and its blocks allocated (ALLOCCLR): a
// delete cut short.
func (v *Volume) FreeHeader(n uint32) error {
	return v.EditHeader(n, func(raw []byte) {
		binary.LittleEndian.PutUint16(raw[offFid:], 0)
		raw[offFid+5] = 0 // the file number's high byte, FID$B_NMX
	})
}

// SetSequence sets file n's header's sequence number, so that the
// directory entry naming the file has the wrong one (BADDIRENT).
func (v *Volume) SetSequence(n uint32, seq uint16) error {
	return v.EditHeader(n, func(raw []byte) {
		binary.LittleEndian.PutUint16(raw[offFid+2:], seq)
	})
}

// SetBacklink sets file n's back link, the FID of the directory that
// names it (BACKLINK when it's another directory; a lost directory's
// files when it names none).
func (v *Volume) SetBacklink(n uint32, dir ondisk.Fid) error {
	return v.EditHeader(n, func(raw []byte) {
		copy(raw[offBacklink:], ondisk.EncodeFid(dir))
	})
}

// SetDate sets one of file n's dates (FUTCREDAT, FUTREVDAT, FUTBAKDAT
// for a date in the future).
func (v *Volume) SetDate(n uint32, which Date, t vmstime.VMSTime) error {
	at := map[Date]int{Created: identCreated, Revised: identRevised, BackedUp: identBackedUp}[which]

	return v.EditHeader(n, func(raw []byte) {
		ident := int(raw[offIdentOffset]) * 2
		binary.LittleEndian.PutUint64(raw[ident+at:], uint64(t))
	})
}

// putInverted stores a longword as the record attributes keep their block
// numbers: high word first.
func putInverted(b []byte, n uint32) {
	binary.LittleEndian.PutUint16(b, uint16(n>>16))
	binary.LittleEndian.PutUint16(b[2:], uint16(n))
}

// SetEndOfFile sets file n's end of file block and first free byte
// (BADEFBLK when the block is past what the map allocates).
func (v *Volume) SetEndOfFile(n, block uint32, firstFree uint16) error {
	return v.EditHeader(n, func(raw []byte) {
		putInverted(raw[offEOFBlock:], block)
		binary.LittleEndian.PutUint16(raw[offFirstFree:], firstFree)
	})
}

// SetHighBlock sets file n's highest block allocated (BADHIBLK when it
// isn't what the map allocates).
func (v *Volume) SetHighBlock(n, block uint32) error {
	return v.EditHeader(n, func(raw []byte) {
		putInverted(raw[offHighBlock:], block)
	})
}

// SetRecordAttributes sets file n's record attribute byte (FAT$B_RATTR):
// a bit with no meaning, or two carriage controls, is BAD_RECATTR.
func (v *Volume) SetRecordAttributes(n uint32, attributes uint8) error {
	return v.EditHeader(n, func(raw []byte) {
		raw[offRecAttr+1] = attributes
	})
}

// SetCharacteristics sets and clears bits of file n's characteristics:
// ondisk.FchMarkDel (DELHEADER), ondisk.FchDirectory on a file not named
// .DIR;1 (DIRNAME), ondisk.FchLocked (LOCKHEADER).
func (v *Volume) SetCharacteristics(n, set, clear uint32) error {
	return v.EditHeader(n, func(raw []byte) {
		c := binary.LittleEndian.Uint32(raw[offFileChar:])
		binary.LittleEndian.PutUint32(raw[offFileChar:], c&^clear|set)
	})
}

// SetExtension sets file n's link to its next extension header: a link to
// a header not in use (INVEXTFID), or zero, which leaves the extension
// header no file's (LOSTEXTHDR, its blocks ALLOCEXT).
func (v *Volume) SetExtension(n uint32, ext ondisk.Fid) error {
	return v.EditHeader(n, func(raw []byte) {
		copy(raw[offExtFid:], ondisk.EncodeFid(ext))
	})
}

// SetSegment sets file n's segment number, its place in its file's
// extension chain (INVEXTHDR when it isn't one more than the header
// before it).
func (v *Volume) SetSegment(n uint32, segment uint16) error {
	return v.EditHeader(n, func(raw []byte) {
		binary.LittleEndian.PutUint16(raw[offSegNum:], segment)
	})
}

// MoveExtent moves file n's first extent to start at lbn, keeping its
// count, by rewriting the first retrieval pointer, which must be format 1
// or 2. The blocks it held become no file's (ALLOCCLR) and the blocks at
// lbn, if another file's, are two files' (MULTALLOC); if free in the
// bitmap, ALLOCSET.
func (v *Volume) MoveExtent(n, lbn uint32) error {
	var failed error

	err := v.EditHeader(n, func(raw []byte) {
		at := int(raw[offMapOffset]) * 2
		word := binary.LittleEndian.Uint16(raw[at:])

		// A retrieval pointer's top two bits are its format: 1 is a
		// longword (count in the low byte, the LBN's high 6 bits beside
		// it, its low 16 bits in the next word); 2 is two longwords (a
		// count of 14 bits, then the LBN).
		switch word >> 14 {
		case 1:
			if lbn >= 1<<22 {
				failed = fmt.Errorf("damage: LBN %d doesn't fit a format 1 pointer", lbn)

				return
			}

			raw[at+1] = byte(1<<6 | lbn>>16)
			binary.LittleEndian.PutUint16(raw[at+2:], uint16(lbn))
		case 2:
			binary.LittleEndian.PutUint32(raw[at+2:], lbn)
		default:
			failed = fmt.Errorf("damage: file %d's first pointer is format %d", n, word>>14)
		}
	})
	if err != nil {
		return err
	}

	return failed
}

// RemoveEntry takes spec's directory entry out of its directory, leaving
// the file it names in no directory (LOSTHEADER): a create cut short
// before the file was entered. The directory's block must hold another
// entry.
func (v *Volume) RemoveEntry(spec string) error {
	return v.editEntry(spec, func(block []ondisk.DirEntry, i int) []ondisk.DirEntry {
		return append(block[:i:i], block[i+1:]...)
	})
}

// SetEntryFid makes spec's directory entry name fid (BADDIRENT for a
// file not in use, or a sequence that isn't the header's).
func (v *Volume) SetEntryFid(spec string, fid ondisk.Fid) error {
	return v.editEntry(spec, func(block []ondisk.DirEntry, i int) []ondisk.DirEntry {
		block[i].Fid = fid

		return block
	})
}

// SetFirstRecordSize writes size into the length word of the first
// record of directory file dir's virtual block vbn, a size its records
// can't have (BADDIR, with BAD_DIRSIZE).
func (v *Volume) SetFirstRecordSize(dir, vbn uint32, size uint16) error {
	extents, err := v.Map(dir)
	if err != nil {
		return err
	}

	lbn, ok := mapLBN(extents, vbn)
	if !ok {
		return fmt.Errorf("damage: directory %d's VBN %d isn't mapped", dir, vbn)
	}

	raw, err := v.ReadLBN(lbn)
	if err != nil {
		return err
	}

	binary.LittleEndian.PutUint16(raw, size)

	return v.WriteLBN(lbn, raw)
}
