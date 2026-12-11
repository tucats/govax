package anldisk

import (
	"fmt"

	"github.com/tucats/ods2/ondisk"
)

// scan is one analysis: the volume being read and what has been learned of
// it so far, stage by stage.
type scan struct {
	disk   Disk
	opts   Options
	report *Report

	home    ondisk.HomeBlock
	cluster uint32

	// index is INDEXF.SYS's map, and indexBits the index file bitmap.
	index     []ondisk.Extent
	indexBits []byte

	// headers are the headers in use (stage 3): valid, their bit set, by
	// file number.
	headers map[uint32]*header

	// order is the file numbers of headers, ascending.
	order []uint32

	// claims counts, per cluster, the headers whose maps claim it (stage
	// 3).
	claims []uint16

	// freeNow is the volume's free blocks as BITMAP.SYS has them, and
	// freeRight as they would be were the bitmap right (stage 4), for
	// FREESPADRIFT.
	freeNow, freeRight uint32

	// walk is stage 5's: the directories reached and where.
	walk *walk

	// freed are the clusters of files a repair deletes in stage 3, free
	// from then on (repair.go); lostExtents the maps of the lost extension
	// headers a repair deletes, whose blocks stage 4 calls ALLOCEXT.
	freed       map[uint32]bool
	lostExtents []ondisk.Extent

	// listed caches, per directory, the FIDs its entries name (dirLists).
	listed map[uint32]map[ondisk.Fid]bool

	// volumeSize is the storage control block's volume size, 0 until a
	// valid one is read (volumeBlocks).
	volumeSize uint32
	// quotas are QUOTA.SYS's records in use, in its order (stage 2); nil
	// for a volume without one.
	quotas []ondisk.QuotaRecord
}

// header is a header in use.
type header struct {
	n   uint32
	h   ondisk.FileHeader
	raw []byte

	// name is the name, type, and version its ident area records, or "" if
	// it has none.
	name string

	// extents is this header's own map; chain is a primary header's whole
	// map, its extension headers' with it, in virtual block order.
	extents []ondisk.Extent
	chain   []ondisk.Extent

	// segments are a primary header's extension headers, in order.
	segments []uint32

	// primary is, for an extension header a chain reached, its primary
	// header's file number; 0 for a lost extension header.
	primary uint32

	// directory says it is a directory, by its characteristics and its
	// name (*.DIR;1), so stage 5 walks it.
	directory bool

	// badMap says its map didn't decode or ran past the volume's end.
	badMap bool

	// foundIn is the directories that name it (stage 5), first found
	// first.
	foundIn []ondisk.Fid
}

// isExtension says h is an extension header.
func (h *header) isExtension() bool { return h.h.SegmentNumber != 0 }

// block reads logical block lbn.
func (s *scan) block(lbn uint32) ([]byte, error) {
	b := make([]byte, ondisk.BlockSize)
	if err := s.disk.ReadBlock(lbn, b); err != nil {
		return nil, fmt.Errorf("anldisk: reading LBN %d: %w", lbn, err)
	}

	return b, nil
}

// mapLBN is the logical block of virtual block vbn (1 is the first) of a
// file mapped by extents.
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

// mapSize is how many blocks extents map.
func mapSize(extents []ondisk.Extent) (n uint32) {
	for _, x := range extents {
		n += x.Count
	}

	return n
}

// headerVBN is INDEXF.SYS's virtual block holding file number n's header.
func (s *scan) headerVBN(n uint32) uint32 {
	return uint32(s.home.IndexBitmapVBN) + uint32(s.home.IndexBitmapSize) + n - 1
}

// inUse says file number n's index file bitmap bit is set.
func (s *scan) inUse(n uint32) bool {
	bit := n - 1
	if int(bit/8) >= len(s.indexBits) {
		return false
	}

	return s.indexBits[bit/8]&(1<<(bit%8)) != 0
}

// validHome decodes b as a home block VMS would use: its checksums right,
// structure level 2, a cluster size.
func validHome(b []byte) (ondisk.HomeBlock, bool) {
	h, err := ondisk.DecodeHomeBlock(b)
	if err != nil || h.StructureLevel>>8 != 2 || h.ClusterSize == 0 {
		return h, false
	}

	return h, true
}

// homeSearchLimit is how far past LBN 1 the search for a home block goes
// when the primary one is bad.
const homeSearchLimit = 1000

// volume is stage 1: the home block, the index file's header and map, the
// index file bitmap, and the storage control block.
func (s *scan) volume() error {
	raw, err := s.block(1)
	if err != nil {
		return err
	}

	home, ok := validHome(raw)
	if !ok {
		found := false

		for lbn := uint32(2); lbn < s.disk.Blocks() && lbn < homeSearchLimit; lbn++ {
			if raw, err = s.block(lbn); err != nil {
				return err
			}

			if home, ok = validHome(raw); ok {
				found = true

				break
			}
		}

		if !found {
			return &FatalError{Ident: "FINDHOME", Args: []any{1}}
		}

		if s.offer(Finding{Stage: 1, Ident: "CHKPRIHOME", Args: []any{uint32(home.HomeVBN), 1},
			Repair: Repair{Kind: RewriteHome, LBN: 1, Confirm: true}}) == AnswerYes {
			s.accept(Repair{Kind: RewriteHome, LBN: 1, Raw: homeCopy(raw, 1)})
		}
	}

	s.home = home
	s.report.Home = home
	s.cluster = uint32(home.ClusterSize)

	if home.AlternateHomeLBN != 0 {
		if alt, err := s.block(home.AlternateHomeLBN); err != nil || !isValidHome(alt) {
			if s.offer(Finding{Stage: 1, Ident: "CHKALTHOME", Args: []any{uint32(home.AlternateHomeVBN), 1},
				Repair: Repair{Kind: RewriteHome, LBN: home.AlternateHomeLBN, Confirm: true}}) == AnswerYes {
				s.accept(Repair{Kind: RewriteHome, LBN: home.AlternateHomeLBN, Raw: homeCopy(raw, home.AlternateHomeLBN)})
			}
		}
	}

	if err := s.indexFile(); err != nil {
		return err
	}

	return s.storageControlBlock()
}

// homeCopy is home block raw, valid, as the copy at lbn: the copies differ
// only in where each says it is, and in their checksums.
func homeCopy(raw []byte, lbn uint32) []byte {
	h, err := ondisk.DecodeHomeBlock(raw)
	if err != nil {
		return nil
	}

	h.HomeLBN, h.HomeVBN = lbn, 2
	if lbn == h.AlternateHomeLBN {
		h.HomeVBN = h.AlternateHomeVBN
	}

	b, err := ondisk.EncodeHomeBlock(h)
	if err != nil {
		return nil
	}

	return b
}

// isValidHome is validHome's verdict alone.
func isValidHome(b []byte) bool {
	_, ok := validHome(b)

	return ok
}

// validIndexHeader decodes b as INDEXF.SYS's header: file 1, valid.
func validIndexHeader(b []byte) (ondisk.FileHeader, bool) {
	h, err := ondisk.DecodeFileHeader(b)
	if err != nil || h.Fid.Number() != ondisk.IndexFileFid.Number() || h.SegmentNumber != 0 {
		return h, false
	}

	if _, err := h.RetrievalPointers(); err != nil {
		return h, false
	}

	return h, true
}

// indexFile reads INDEXF.SYS's primary header (it follows the index file
// bitmap) and its alternate (the home block says where), its map, and the
// index file bitmap.
func (s *scan) indexFile() error {
	primaryLBN := s.home.IndexBitmapLBN + uint32(s.home.IndexBitmapSize)

	raw, err := s.block(primaryLBN)
	if err != nil {
		return err
	}

	primary, primaryOK := validIndexHeader(raw)
	primaryRaw := raw

	altOK := false

	var altRaw []byte

	if s.home.AlternateIndexLBN != 0 {
		alt, err := s.block(s.home.AlternateIndexLBN)
		if err != nil {
			return err
		}

		var altHeader ondisk.FileHeader
		if altHeader, altOK = validIndexHeader(alt); altOK {
			altRaw = alt

			if !primaryOK {
				primary = altHeader
			}
		}
	}

	// A bad copy is rewritten from the good one: the two are the same
	// block.
	switch {
	case !primaryOK && !altOK:
		return &FatalError{Ident: "FINDIHD", Args: []any{1}}
	case !primaryOK:
		if s.offer(Finding{Stage: 1, Ident: "PRIIHDBAD", Args: []any{1},
			Repair: Repair{Kind: CopyIndexHeader, LBN: primaryLBN, Confirm: true}}) == AnswerYes {
			s.accept(Repair{Kind: CopyIndexHeader, LBN: primaryLBN, Raw: altRaw})
		}
	case !altOK && s.home.AlternateIndexLBN != 0:
		if s.offer(Finding{Stage: 1, Ident: "ALTIHDBAD", Args: []any{1},
			Repair: Repair{Kind: CopyIndexHeader, LBN: s.home.AlternateIndexLBN, Confirm: true}}) == AnswerYes {
			s.accept(Repair{Kind: CopyIndexHeader, LBN: s.home.AlternateIndexLBN, Raw: primaryRaw})
		}
	}

	// INDEXF.SYS's map: its header's, and any extension headers', which
	// must lie in blocks the map already reaches.
	s.index, _ = primary.RetrievalPointers()

	for seen, segment := 0, primary; !segment.ExtensionFid.IsZero() && seen < 100; seen++ {
		lbn, ok := mapLBN(s.index, s.headerVBN(segment.ExtensionFid.Number()))
		if !ok {
			break
		}

		raw, err := s.block(lbn)
		if err != nil {
			return err
		}

		next, err := ondisk.DecodeFileHeader(raw)
		if err != nil {
			break
		}

		more, err := next.RetrievalPointers()
		if err != nil {
			break
		}

		s.index = append(s.index, more...)
		segment = next
	}

	for i := range uint32(s.home.IndexBitmapSize) {
		b, err := s.block(s.home.IndexBitmapLBN + i)
		if err != nil {
			return &FatalError{Ident: "OPENINDEX", Args: []any{1}}
		}

		s.indexBits = append(s.indexBits, b...)
	}

	return nil
}

// totalClusters is how many clusters the volume has, a partial last one
// counted.
func (s *scan) totalClusters() uint32 {
	return (s.volumeBlocks() + s.cluster - 1) / s.cluster
}

// volumeBlocks is how many blocks the volume has: its storage control
// block's size, when that is valid and the disk holds it, else the
// disk's. A container may be bigger than the volume on it: simh's RX33
// container holds 2,401 blocks, the volume VMS initialized on it 2,400
// (Phase 164's probe volume), and the bit for block 2,400, which VMS's
// INITIALIZE leaves set, is past the volume, not ALLOCCLR.
func (s *scan) volumeBlocks() uint32 {
	if s.volumeSize > 0 && s.volumeSize <= s.disk.Blocks() {
		return s.volumeSize
	}

	return s.disk.Blocks()
}

// storageControlBlock checks BITMAP.SYS (file 2): its first block, the
// storage control block, valid and agreeing with the home block; and
// enough blocks after it for a bit per cluster, contiguous.
func (s *scan) storageControlBlock() error {
	lbn, ok := mapLBN(s.index, s.headerVBN(ondisk.BitmapFileFid.Number()))
	if !ok {
		return &FatalError{Ident: "OPENBITMAP", Args: []any{1}}
	}

	raw, err := s.block(lbn)
	if err != nil {
		return err
	}

	h, err := ondisk.DecodeFileHeader(raw)
	if err != nil {
		return &FatalError{Ident: "OPENBITMAP", Args: []any{1}}
	}

	extents, err := h.RetrievalPointers()
	if err != nil || len(extents) == 0 {
		return &FatalError{Ident: "OPENBITMAP", Args: []any{1}}
	}

	raw, err = s.block(extents[0].StartLBN)
	if err != nil {
		return err
	}

	scb, err := ondisk.DecodeStorageControlBlock(raw)
	valid := err == nil && scb.ClusterSize == s.home.ClusterSize && scb.StructureLevel>>8 == 2

	if valid {
		s.volumeSize = scb.VolumeSize
	}

	need := 1 + (s.totalClusters()+4095)/4096
	if mapSize(extents) < need || len(extents) > 1 {
		s.report.add(Finding{Stage: 1, Ident: "BADBITMAP", Args: []any{1}})
	}

	if !valid {
		if s.offer(Finding{Stage: 1, Ident: "CHKSCB", Args: []any{1},
			Repair: Repair{Kind: RewriteSCB, LBN: extents[0].StartLBN, Confirm: true}}) == AnswerYes {
			s.accept(Repair{Kind: RewriteSCB, LBN: extents[0].StartLBN, Raw: s.rebuiltSCB(scb)})
		}
	}

	return nil
}

// rebuiltSCB is the storage control block made again from the home block:
// its structure level, cluster size, and the volume's size, the rest (the
// geometry, the mount's counts) kept from what could be read of it.
func (s *scan) rebuiltSCB(old ondisk.StorageControlBlock) []byte {
	old.StructureLevel = s.home.StructureLevel
	old.ClusterSize = s.home.ClusterSize
	old.VolumeSize = s.disk.Blocks()
	old.BlockSize = ondisk.BlockSize

	b, err := ondisk.EncodeStorageControlBlock(old)
	if err != nil {
		return nil
	}

	return b
}

// ssNoSuchFile is SS$_NOSUCHFILE, "no such file".
const ssNoSuchFile = 0x910

// ssEndOfFile is SS$_ENDOFFILE, "end of file": a header past the index
// file's end (READHEADER's second message).
const ssEndOfFile = 0x870
