// Package damage makes the problems ANALYZE/DISK_STRUCTURE finds, on
// purpose, in a govax volume's container: a header whose checksum is
// wrong, a storage bitmap that disagrees with the files, a directory entry
// naming a file that isn't there, a file no directory names, and the rest
// (docs/planning/PHASE-163 - ANALYZE DISK_STRUCTURE.md, subtask 2). The
// tests of internal/anldisk and the ANALYZE command use it, and so does the
// Phase 163 probe's generator (testdata/ana163), which damages volumes for
// VMS's own ANALYZE/DISK_STRUCTURE to judge.
//
// It works on the container's raw blocks, as a crash or a failing disk
// would, never through RMS or ods2's volume package: the point is to make
// states the file system itself would never leave. A volume is opened with
// Open, edited, and closed; it must not be mounted while it is edited.
//
// A short tour of what is edited, for a reader new to ODS-2 (Files-11
// On-Disk Structure Level 2). Block 1 is the home block, which says where
// the index file, INDEXF.SYS, is. INDEXF.SYS holds the index file bitmap
// (one bit per file number, set while the number is in use) and then one
// 512-byte file header per file number. A header names its file (the FID:
// the file number, a sequence number bumped each time the number is
// reused, and a relative volume number), and its map area lists the
// file's extents ("retrieval pointers": a count of blocks and the logical
// block, LBN, where they start). Its ident area holds the name and the
// dates. BITMAP.SYS, the storage bitmap, has a bit per cluster of blocks,
// set when the cluster is free. A directory is a file of 512-byte blocks
// of records, each a name and its versions' FIDs.
package damage

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/tucats/ods2/ondisk"
)

// The offsets, in bytes, of the fields of an ODS-2 file header this
// package edits (VMS's FH2$ names; the header is 512 bytes, its last word
// the checksum, a 16-bit sum of the 255 words before it).
const (
	offIdentOffset = 0  // FH2$B_IDOFFSET: where the ident area starts, in words
	offMapOffset   = 1  // FH2$B_MPOFFSET: where the map area starts, in words
	offACLOffset   = 2  // FH2$B_ACOFFSET: where the ACL area starts, in words
	offResOffset   = 3  // FH2$B_RSOFFSET: where the reserved area starts, in words
	offSegNum      = 4  // FH2$W_SEG_NUM: 0 for a primary header, 1, 2, ... for extensions
	offFid         = 8  // FH2$W_FID: the header's own FID (number, sequence, RVN)
	offExtFid      = 14 // FH2$W_EXT_FID: the next extension header's FID, or zero
	offRecAttr     = 20 // FH2$W_RECATTR: RMS's record attributes, 32 bytes
	offFileChar    = 52 // FH2$L_FILECHAR: the file characteristics (directory, marked for delete, ...)
	offBacklink    = 66 // FH2$W_BACKLINK: the FID of the directory that names the file
	offChecksum    = 510

	// In the record attributes (FAT$): the highest block allocated and the
	// end of file block, each a longword with its two words swapped (VMS's
	// "inverted" longword, high word first), and the first free byte.
	offHighBlock = offRecAttr + 4
	offEOFBlock  = offRecAttr + 8
	offFirstFree = offRecAttr + 12

	// In the ident area (FI2$), relative to its start: the dates, each a
	// quadword of 100-nanosecond units since 17-NOV-1858.
	identCreated  = 22
	identRevised  = 30
	identBackedUp = 46
)

// Date names one of a header's dates.
type Date int

// The dates SetDate can change.
const (
	Created Date = iota
	Revised
	BackedUp
)

// Volume is a container opened for editing.
type Volume struct {
	f *os.File

	// Home is the volume's home block, as it was read when the volume was
	// opened.
	Home ondisk.HomeBlock

	// index is INDEXF.SYS's map: its primary header's extents and any
	// extension headers', in virtual block order.
	index []ondisk.Extent
}

// Open opens the container at path for editing.
func Open(path string) (*Volume, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}

	v := &Volume{f: f}
	if err := v.load(); err != nil {
		_ = f.Close()

		return nil, err
	}

	return v, nil
}

// Close closes the container.
func (v *Volume) Close() error { return v.f.Close() }

// load reads the home block and INDEXF.SYS's map.
func (v *Volume) load() error {
	raw, err := v.ReadLBN(1)
	if err != nil {
		return err
	}

	if v.Home, err = ondisk.DecodeHomeBlock(raw); err != nil {
		return fmt.Errorf("damage: home block: %w", err)
	}

	// INDEXF.SYS's own header, file 1, follows the index file bitmap; its
	// extension headers lie in blocks its map already reaches.
	raw, err = v.ReadLBN(v.Home.IndexBitmapLBN + uint32(v.Home.IndexBitmapSize))
	if err != nil {
		return err
	}

	for {
		h, err := ondisk.DecodeFileHeader(raw)
		if err != nil {
			return fmt.Errorf("damage: INDEXF.SYS's header: %w", err)
		}

		more, err := h.RetrievalPointers()
		if err != nil {
			return fmt.Errorf("damage: INDEXF.SYS's map: %w", err)
		}

		v.index = append(v.index, more...)

		if h.ExtensionFid.IsZero() {
			return nil
		}

		lbn, err := v.HeaderLBN(h.ExtensionFid.Number())
		if err != nil {
			return err
		}

		if raw, err = v.ReadLBN(lbn); err != nil {
			return err
		}
	}
}

// ReadLBN reads logical block lbn.
func (v *Volume) ReadLBN(lbn uint32) ([]byte, error) {
	b := make([]byte, ondisk.BlockSize)
	if _, err := v.f.ReadAt(b, int64(lbn)*ondisk.BlockSize); err != nil {
		return nil, fmt.Errorf("damage: reading LBN %d: %w", lbn, err)
	}

	return b, nil
}

// WriteLBN writes logical block lbn.
func (v *Volume) WriteLBN(lbn uint32, b []byte) error {
	if _, err := v.f.WriteAt(b[:ondisk.BlockSize], int64(lbn)*ondisk.BlockSize); err != nil {
		return fmt.Errorf("damage: writing LBN %d: %w", lbn, err)
	}

	return nil
}

// mapLBN is the logical block of virtual block vbn (1 is the first) of a
// file with map extents.
func mapLBN(extents []ondisk.Extent, vbn uint32) (uint32, bool) {
	v := vbn - 1
	for _, x := range extents {
		if v < x.Count {
			return x.StartLBN + v, true
		}

		v -= x.Count
	}

	return 0, false
}

// HeaderLBN is the logical block holding file number n's header: file n's
// header is INDEXF.SYS's virtual block (bitmap VBN + bitmap size + n - 1).
func (v *Volume) HeaderLBN(n uint32) (uint32, error) {
	vbn := uint32(v.Home.IndexBitmapVBN) + uint32(v.Home.IndexBitmapSize) + n - 1
	if v.index == nil { // file 1's own header, while load is reading it
		return v.Home.IndexBitmapLBN + uint32(v.Home.IndexBitmapSize) + n - 1, nil
	}

	lbn, ok := mapLBN(v.index, vbn)
	if !ok {
		return 0, fmt.Errorf("damage: file %d's header, VBN %d, is past INDEXF.SYS's end", n, vbn)
	}

	return lbn, nil
}

// Header reads file number n's header, decoded and raw.
func (v *Volume) Header(n uint32) (ondisk.FileHeader, []byte, error) {
	lbn, err := v.HeaderLBN(n)
	if err != nil {
		return ondisk.FileHeader{}, nil, err
	}

	raw, err := v.ReadLBN(lbn)
	if err != nil {
		return ondisk.FileHeader{}, nil, err
	}

	h, err := ondisk.DecodeFileHeader(raw)

	return h, raw, err
}

// EditHeader changes file number n's header's bytes with edit, then sets
// its checksum, so that the header is still valid, only wrong.
func (v *Volume) EditHeader(n uint32, edit func(raw []byte)) error {
	return v.editHeader(n, true, edit)
}

// editHeader changes file n's header, setting its checksum if sum.
func (v *Volume) editHeader(n uint32, sum bool, edit func(raw []byte)) error {
	lbn, err := v.HeaderLBN(n)
	if err != nil {
		return err
	}

	raw, err := v.ReadLBN(lbn)
	if err != nil {
		return err
	}

	edit(raw)

	if sum {
		s, err := ondisk.Checksum(raw)
		if err != nil {
			return err
		}

		binary.LittleEndian.PutUint16(raw[offChecksum:], s)
	}

	return v.WriteLBN(lbn, raw)
}

// Map is file n's extents, its extension headers' too, in order.
func (v *Volume) Map(n uint32) ([]ondisk.Extent, error) {
	var all []ondisk.Extent

	for seen := 0; n != 0; seen++ {
		if seen > 1000 {
			return nil, fmt.Errorf("damage: file %d's extension chain loops", n)
		}

		h, _, err := v.Header(n)
		if err != nil {
			return nil, err
		}

		more, err := h.RetrievalPointers()
		if err != nil {
			return nil, err
		}

		all = append(all, more...)
		n = h.ExtensionFid.Number()
	}

	return all, nil
}

// ---- The bitmaps ----

// indexBitLBN is the block of the index file bitmap holding file n's bit,
// and the bit's byte and mask in it.
func (v *Volume) indexBitLBN(n uint32) (lbn uint32, at int, mask byte) {
	bit := n - 1

	return v.Home.IndexBitmapLBN + bit/4096, int(bit % 4096 / 8), 1 << (bit % 8)
}

// SetIndexBit sets (inUse) or clears file number n's bit in the index file
// bitmap: a header in use the bitmap calls free, or a free slot it calls
// in use.
func (v *Volume) SetIndexBit(n uint32, inUse bool) error {
	lbn, at, mask := v.indexBitLBN(n)

	raw, err := v.ReadLBN(lbn)
	if err != nil {
		return err
	}

	if inUse {
		raw[at] |= mask
	} else {
		raw[at] &^= mask
	}

	return v.WriteLBN(lbn, raw)
}

// IndexBit reports whether file number n's bit is set.
func (v *Volume) IndexBit(n uint32) (bool, error) {
	lbn, at, mask := v.indexBitLBN(n)

	raw, err := v.ReadLBN(lbn)
	if err != nil {
		return false, err
	}

	return raw[at]&mask != 0, nil
}

// storageMap is BITMAP.SYS's map. Its first block is the storage control
// block; the bitmap proper starts at its second.
func (v *Volume) storageMap() ([]ondisk.Extent, error) { return v.Map(2) }

// SetBitmap marks the clusters holding count blocks from lbn allocated or
// free in the storage bitmap, whatever the files say. A set bit is a free
// cluster.
func (v *Volume) SetBitmap(lbn, count uint32, allocated bool) error {
	extents, err := v.storageMap()
	if err != nil {
		return err
	}

	cluster := uint32(v.Home.ClusterSize)

	for c := lbn / cluster; c <= (lbn+count-1)/cluster; c++ {
		block, ok := mapLBN(extents, 2+c/4096)
		if !ok {
			return fmt.Errorf("damage: cluster %d is past BITMAP.SYS's end", c)
		}

		raw, err := v.ReadLBN(block)
		if err != nil {
			return err
		}

		if allocated {
			ondisk.BitmapClear(raw, c%4096)
		} else {
			ondisk.BitmapSet(raw, c%4096)
		}

		if err := v.WriteLBN(block, raw); err != nil {
			return err
		}
	}

	return nil
}

// Allocated reports whether the storage bitmap marks lbn's cluster
// allocated.
func (v *Volume) Allocated(lbn uint32) (bool, error) {
	extents, err := v.storageMap()
	if err != nil {
		return false, err
	}

	c := lbn / uint32(v.Home.ClusterSize)

	block, ok := mapLBN(extents, 2+c/4096)
	if !ok {
		return false, fmt.Errorf("damage: cluster %d is past BITMAP.SYS's end", c)
	}

	raw, err := v.ReadLBN(block)
	if err != nil {
		return false, err
	}

	return !ondisk.BitmapTest(raw, c%4096), nil
}

// ---- Directories ----

// directory is a directory's blocks in use, decoded, and where each is.
type directory struct {
	lbns   []uint32
	blocks [][]ondisk.DirEntry
}

// readDirectory reads directory file n's blocks up to its end of file.
func (v *Volume) readDirectory(n uint32) (*directory, error) {
	h, _, err := v.Header(n)
	if err != nil {
		return nil, err
	}

	extents, err := v.Map(n)
	if err != nil {
		return nil, err
	}

	// The blocks in use run to the end of file block, which, with a first
	// free byte of 0, is the block after the last.
	used := h.RecordAttributes.EndOfFileBlock
	if h.RecordAttributes.FirstFreeByte == 0 && used > 0 {
		used--
	}

	d := &directory{}

	for vbn := uint32(1); vbn <= used; vbn++ {
		lbn, ok := mapLBN(extents, vbn)
		if !ok {
			return nil, fmt.Errorf("damage: directory %d's VBN %d isn't mapped", n, vbn)
		}

		raw, err := v.ReadLBN(lbn)
		if err != nil {
			return nil, err
		}

		entries, err := ondisk.DecodeDirectoryBlock(raw)
		if err != nil {
			return nil, fmt.Errorf("damage: directory %d's VBN %d: %w", n, vbn, err)
		}

		d.lbns = append(d.lbns, lbn)
		d.blocks = append(d.blocks, entries)
	}

	return d, nil
}

// writeBlock writes back directory block i.
func (v *Volume) writeBlock(d *directory, i int) error {
	raw, err := ondisk.EncodeDirectoryBlock(d.blocks[i])
	if err != nil {
		return err
	}

	return v.WriteLBN(d.lbns[i], raw)
}

// ErrNotFound is a name Lookup or an entry edit can't find.
var ErrNotFound = errors.New("damage: no such file")

// Lookup finds spec, such as "[A.B]X.TXT;1" or "[000000]A.DIR;1", by its
// directory entries from the MFD down, and returns the FID the entry
// names. A version is required.
func (v *Volume) Lookup(spec string) (ondisk.Fid, error) {
	dirFid, name, version, err := v.splitSpec(spec)
	if err != nil {
		return ondisk.Fid{}, err
	}

	fid, err := v.lookupIn(dirFid.Number(), name, version)
	if err != nil {
		return ondisk.Fid{}, fmt.Errorf("%w: %s", err, spec)
	}

	return fid, nil
}

// lookupIn finds name;version in directory file dir.
func (v *Volume) lookupIn(dir uint32, name string, version uint16) (ondisk.Fid, error) {
	d, err := v.readDirectory(dir)
	if err != nil {
		return ondisk.Fid{}, err
	}

	for _, block := range d.blocks {
		for _, e := range block {
			if e.Name == name && e.Version == version {
				return e.Fid, nil
			}
		}
	}

	return ondisk.Fid{}, ErrNotFound
}

// Number is Lookup's file number.
func (v *Volume) Number(spec string) (uint32, error) {
	fid, err := v.Lookup(spec)

	return fid.Number(), err
}

// splitSpec resolves spec's directory and splits off its name and
// version: "[A.B]X.TXT;2" is [A.B]'s FID, "X.TXT", and 2.
func (v *Volume) splitSpec(spec string) (ondisk.Fid, string, uint16, error) {
	end := strings.IndexByte(spec, ']')
	if !strings.HasPrefix(spec, "[") || end < 0 {
		return ondisk.Fid{}, "", 0, fmt.Errorf("damage: %q has no directory", spec)
	}

	rest := spec[end+1:]

	semi := strings.LastIndexByte(rest, ';')
	if semi < 0 {
		return ondisk.Fid{}, "", 0, fmt.Errorf("damage: %q has no version", spec)
	}

	version, err := strconv.ParseUint(rest[semi+1:], 10, 16)
	if err != nil {
		return ondisk.Fid{}, "", 0, fmt.Errorf("damage: %q's version: %w", spec, err)
	}

	dir := ondisk.Fid{Num: 4, Seq: 4} // the MFD, [000000]
	if path := spec[1:end]; path != "000000" {
		for part := range strings.SplitSeq(path, ".") {
			if dir, err = v.lookupIn(dir.Number(), part+".DIR", 1); err != nil {
				return ondisk.Fid{}, "", 0, fmt.Errorf("%w: [%s] in %s", err, part, spec)
			}
		}
	}

	return dir, rest[:semi], uint16(version), nil
}

// editEntry finds spec's directory entry and calls edit on its block,
// which edit may change, with the entry's index in it; the block is then
// written back.
func (v *Volume) editEntry(spec string, edit func(block []ondisk.DirEntry, i int) []ondisk.DirEntry) error {
	dirFid, name, version, err := v.splitSpec(spec)
	if err != nil {
		return err
	}

	d, err := v.readDirectory(dirFid.Number())
	if err != nil {
		return err
	}

	for b, block := range d.blocks {
		for i, e := range block {
			if e.Name == name && e.Version == version {
				d.blocks[b] = edit(block, i)

				return v.writeBlock(d, b)
			}
		}
	}

	return fmt.Errorf("%w: %s", ErrNotFound, spec)
}
