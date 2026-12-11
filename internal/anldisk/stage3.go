package anldisk

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/tucats/ods2/ondisk"
)

// The header fields stage 3 reads raw, before the header decodes (VMS's
// FH2$ names; byte offsets).
const (
	fhIdentOffset = 0  // FH2$B_IDOFFSET, in words
	fhMapOffset   = 1  // FH2$B_MPOFFSET
	fhACLOffset   = 2  // FH2$B_ACOFFSET
	fhResOffset   = 3  // FH2$B_RSOFFSET
	fhStrucLevel  = 6  // FH2$W_STRUCLEV
	fhFid         = 8  // FH2$W_FID: number, sequence, RVN, high number
	fhChecksum    = 510
)

// fchBadBlock is FH2$V_BADBLOCK: the file has suspected bad blocks.
const fchBadBlock = 0x4000

// badHeader is a header in use that isn't valid: why, and what can be read
// of it.
type badHeader struct {
	n       uint32
	seq     uint16
	reasons []string
	name     string
	backlink ondisk.Fid

	// raw is the header's block, for the repair that rewrites it as
	// deleted.
	raw []byte

	// beyond says INDEXF.SYS doesn't reach the header at all.
	beyond bool
}

// checkHeaders is stage 3: every header in use, read and judged first,
// then its findings made in file number order, when every header's name
// and back link are known.
func (s *scan) checkHeaders() error {
	s.headers = map[uint32]*header{}

	var bad []*badHeader

	for n := uint32(1); n <= s.home.MaxFiles; n++ {
		// A header is judged by what it holds, not by its bit: VMS 7.1
		// said nothing of a valid header whose bit was clear (a crash
		// before the bit was written), counting the file in use, its
		// entry and blocks good (the Phase 163 probe's ANA2, C03.TXT).
		// /REPAIR sets such a bit (BitsToSet; unconfirmed, VMS's run not
		// showing the bit, but the only safe choice: a slot marked free
		// is the next file's). An invalid header is reported only when
		// its bit says it's in use ("marked busy").
		busy := s.inUse(n)

		lbn, ok := mapLBN(s.index, s.headerVBN(n))
		if !ok {
			if busy {
				bad = append(bad, &badHeader{n: n, beyond: true, reasons: []string{"INVHEADER_BUSY"}})
			}

			continue
		}

		raw, err := s.block(lbn)
		if err != nil {
			return err
		}

		if b := judge(n, raw); b != nil {
			if busy {
				bad = append(bad, b)
			}

			continue
		}

		if !busy {
			s.report.BitsToSet = append(s.report.BitsToSet, n)
		}

		h, _ := ondisk.DecodeFileHeader(raw)
		hd := &header{n: n, h: h, raw: raw}

		// An extension header has no ident area worth reading: VMS names
		// none (LOSTEXTHDR's "file (487,0,1)").
		if h.SegmentNumber == 0 {
			hd.name = identName(&h)
		}

		if extents, err := h.RetrievalPointers(); err != nil {
			hd.badMap = true
		} else {
			hd.extents = extents
		}

		s.headers[n] = hd
		s.order = append(s.order, n)
	}

	for _, hd := range s.headers {
		hd.directory = !hd.isExtension() && hd.h.IsDirectory() && strings.HasSuffix(hd.name, ".DIR;1")
	}

	s.chains()

	// The findings, by file number: the bad headers' and the good ones'
	// interleaved.
	next := 0

	// (A repair may delete a header on the way: a file marked for delete,
	// with its extension headers.)
	for _, n := range s.order {
		for next < len(bad) && bad[next].n < n {
			s.badHeaderFinding(bad[next])
			next++
		}

		if hd, ok := s.headers[n]; ok {
			s.headerFindings(hd)
		}
	}

	for ; next < len(bad); next++ {
		s.badHeaderFinding(bad[next])
	}

	// Extension headers no chain reached. /REPAIR deletes each without
	// asking, and stage 4 then frees its blocks (ALLOCEXT).
	for _, n := range s.order {
		hd, ok := s.headers[n]
		if !ok || !hd.isExtension() || hd.primary != 0 {
			continue
		}

		if s.offer(Finding{Stage: 3, Ident: "LOSTEXTHDR", File: n,
			Args:   []any{fidText(n, hd.h.Fid.Seq), hd.name},
			Repair: Repair{Kind: DeleteLostExtension, File: n, Fid: hd.h.Fid}}) == AnswerYes {
			s.accept(Repair{Kind: DeleteLostExtension, File: n, Fid: hd.h.Fid, LBN: s.headerLBN(n), Raw: deletedKeeping(hd.raw)})
			s.lostExtents = append(s.lostExtents, hd.extents...)
			s.forget(hd)
		}
	}

	s.pruneOrder()
	s.claim()

	return nil
}

// judge decides whether header raw, in use as file n, is valid, and if
// not says why: nil for a valid header.
func judge(n uint32, raw []byte) *badHeader {
	b := &badHeader{n: n, seq: binary.LittleEndian.Uint16(raw[fhFid+2:]), raw: raw}

	// What can be read of its name and back link, its checksum put right
	// first in a copy.
	fixed := append([]byte(nil), raw...)
	if sum, err := ondisk.Checksum(fixed); err == nil {
		binary.LittleEndian.PutUint16(fixed[fhChecksum:], sum)
	}

	if h, err := ondisk.DecodeFileHeader(fixed); err == nil {
		b.name = identName(&h)
		b.backlink = h.Backlink
	}

	number := uint32(binary.LittleEndian.Uint16(raw[fhFid:])) | uint32(raw[fhFid+5])<<16
	sum, _ := ondisk.Checksum(raw)
	sumOK := sum == binary.LittleEndian.Uint16(raw[fhChecksum:])

	id, mp, ac, rs := raw[fhIdentOffset], raw[fhMapOffset], raw[fhACLOffset], raw[fhResOffset]

	stored := binary.LittleEndian.Uint16(raw[fhChecksum:])

	// A header with file number 0 (the Phase 163 probe's ANA2): one never
	// used, all zeros, sequence and checksum 0 too, is idle; one deleted
	// as VMS and ods2 delete, everything cleared but the sequence number,
	// its checksum 0, is a deleted header (unconfirmed: VMS's run had
	// none with its bit set); any other, its checksum good or not, isn't
	// a valid deleted header.
	switch {
	case number == 0 && stored == 0 && b.seq == 0:
		b.reasons = []string{"IDLEHEADER_BUSY"}

		return b
	case number == 0 && stored == 0:
		b.reasons = []string{"HEADER_DEL", "DELHEADER_BUSY"}

		return b
	case number == 0:
		b.reasons = []string{"FIDNUM_ZERO", "INVHEADER_BUSY"}

		return b
	case !sumOK:
		b.reasons = []string{"BAD_CHECKSUM", "INVHEADER_BUSY"}

		return b
	case number != n, binary.LittleEndian.Uint16(raw[fhStrucLevel:])>>8 != 2:
		b.reasons = []string{"INVHEADER_BUSY"}

		return b
	}

	if mp < id {
		b.reasons = append(b.reasons, "BAD_MPOFFSET")
	}

	if ac < mp {
		b.reasons = append(b.reasons, "AC_LSS_MP")
	}

	if rs < ac {
		b.reasons = append(b.reasons, "RS_LSS_AC")
	}

	if b.reasons == nil {
		if _, err := ondisk.DecodeFileHeader(raw); err == nil {
			return nil
		}
	}

	b.reasons = append(b.reasons, "INVHEADER_BUSY")

	return b
}

// identName is the name, type, and version h's ident area records
// ("INDEXF.SYS;1"), or "".
func identName(h *ondisk.FileHeader) string {
	id, err := h.Ident()
	if err != nil {
		return ""
	}

	return strings.TrimRight(id.Filename+id.FilenameExtension, " ")
}

// fidText is a FID as VMS's messages show it: "number,sequence,RVN", the
// RVN 1 on a volume that is no volume set's.
func fidText(n uint32, seq uint16) string {
	return fmt.Sprintf("%d,%d,1", n, seq)
}

// directoryPath is the directory spec of the directory whose FID is dir,
// found by back links up to the MFD ("[A.B]"), or "" when a link on the
// way isn't a directory in use.
func (s *scan) directoryPath(dir ondisk.Fid) string {
	var parts []string

	for depth := 0; depth < 32; depth++ {
		n := dir.Number()
		if n == ondisk.MasterFileDirectoryFid.Number() {
			if len(parts) == 0 {
				return "[000000]"
			}

			return "[" + strings.Join(parts, ".") + "]"
		}

		hd, ok := s.headers[n]
		if !ok || !hd.directory || hd.h.Fid.Seq != dir.Seq {
			return ""
		}

		parts = append([]string{strings.TrimSuffix(hd.name, ".DIR;1")}, parts...)
		dir = hd.h.Backlink
	}

	return ""
}

// spec is a file's name as stage 3's messages give it: its back link's
// directory and its own name ("[000000]INDEXF.SYS;1").
func (s *scan) spec(name string, backlink ondisk.Fid) string {
	return s.directoryPath(backlink) + name
}

// badHeaderFinding reports an invalid header in use. VMS 7.1 named no
// file for one, whatever could be read of its name (the probe's ANA1).
//
// Its repair rewrites it as deleted and clears its bit (repair.go): its
// contents kept when only its checksum was wrong, cleared otherwise. A
// deleted header marked busy, or one past the index file's end, keeps
// what it has; only the bit is cleared.
func (s *scan) badHeaderFinding(b *badHeader) {
	fid := ondisk.Fid{Num: uint16(b.n), Seq: b.seq, Nmx: uint8(b.n >> 16)}
	if s.offer(Finding{Stage: 3, Ident: "BADHEADER", File: b.n, Reasons: b.reasons,
		Args:   []any{fidText(b.n, b.seq), ""},
		Repair: Repair{Kind: DeleteHeader, File: b.n, Fid: fid, Confirm: true}}) != AnswerYes {
		return
	}

	repair := Repair{Kind: DeleteHeader, File: b.n, Fid: fid, LBN: s.headerLBN(b.n)}

	switch {
	case b.beyond || b.reasons[0] == "HEADER_DEL":
	case b.reasons[0] == "BAD_CHECKSUM":
		repair.Raw = deletedKeeping(b.raw)
	default:
		repair.Raw = deletedFresh(b.raw)
	}

	s.accept(repair)
}

// chains follows each primary header's extension headers, recording each
// one's primary and the whole map. The chain's problems are reported by
// headerFindings.
func (s *scan) chains() {
	for _, n := range s.order {
		hd := s.headers[n]
		if hd.isExtension() {
			continue
		}

		hd.chain = append([]ondisk.Extent(nil), hd.extents...)

		for prev := hd; !prev.h.ExtensionFid.IsZero(); {
			next, ok := s.headers[prev.h.ExtensionFid.Number()]
			if !ok || !next.isExtension() || next.primary != 0 ||
				next.h.SegmentNumber != prev.h.SegmentNumber+1 || next.h.Fid.Seq != prev.h.ExtensionFid.Seq {
				break
			}

			next.primary = n
			hd.segments = append(hd.segments, next.n)
			hd.chain = append(hd.chain, next.extents...)
			prev = next
		}
	}
}

// headerFindings reports a valid header's problems: its map, dates,
// characteristics, name, extension chain, and end of file; on /REPAIR,
// each one's repair is decided as it is reported, and the header's later
// checks see it repaired (a header's end of file set right is no longer
// BADHIGHWATER's).
func (s *scan) headerFindings(hd *header) {
	fid := fidText(hd.n, hd.h.Fid.Seq)
	spec := s.spec(hd.name, hd.h.Backlink)

	// A file is named with its directory but in DELHEADER and
	// BADHIGHWATER, which VMS 7.1 gave the name alone (the probe's ANA1;
	// BADHIGHWATER so in Phase 69's run too). After the extension chain
	// is followed, a message names the last header read, as VMS's did:
	// MANY.DAT's BADHIBLK named its extension header, which has no name
	// (ANA1). On VMS 7.1's /REPAIR, after INVEXTHDR's repair, BADHIBLK
	// named the primary header and BADEFBLK the extension again, as if
	// the repair had read the primary and BADHIBLK's the chain
	// (unconfirmed beyond that one file): primaryNext says the next end
	// of file finding names the primary.
	named := spec
	primaryNext := false

	report := func(ident string, repair Repair) Answer {
		repair.File, repair.Fid = hd.n, hd.h.Fid

		name := named

		switch {
		case ident == "DELHEADER" || ident == "BADHIGHWATER":
			name = hd.name
		case primaryNext && (ident == "BADHIBLK" || ident == "BADEFBLK"):
			name, primaryNext = spec, false
		}

		return s.offer(Finding{Stage: 3, Ident: ident, File: hd.n, Args: []any{fid, name}, Repair: repair})
	}

	if !hd.badMap {
		for _, x := range hd.extents {
			if x.StartLBN+x.Count > s.totalClusters()*s.cluster {
				hd.badMap = true
			}
		}
	}

	if hd.badMap {
		report("MAPAREA", Repair{})
	}

	if hd.isExtension() {
		return
	}

	if id, err := hd.h.Ident(); err == nil {
		for _, d := range []struct {
			ident string
			when  uint64
			which Date
			at    int
		}{
			{"FUTCREDAT", uint64(id.CreationDate), Created, fiCreated},
			{"FUTREVDAT", uint64(id.RevisionDate), Revised, fiRevised},
			{"FUTBAKDAT", uint64(id.BackupDate), BackedUp, fiBackedUp},
		} {
			if d.when == 0 || d.when <= uint64(s.opts.Now) {
				continue
			}

			if report(d.ident, Repair{Kind: SetDate, Date: d.which, Confirm: true}) == AnswerYes {
				s.edit(hd, Repair{Kind: SetDate}, func(raw []byte) {
					binary.LittleEndian.PutUint64(raw[int(raw[fhIdentOffset])*2+d.at:], uint64(s.opts.Now))
				})
			}
		}
	}

	chars := hd.h.FileCharacteristics

	// A file marked for delete is deleted. VMS 7.1's /REPAIR said nothing
	// of it (the probe's ANA1, C08.TXT); with /CONFIRM, the message and
	// the question (unconfirmed).
	if chars&ondisk.FchMarkDel != 0 {
		repair := Repair{Kind: DeleteFile, Confirm: true}

		if s.repairing() && s.opts.Confirm == nil {
			s.deleteFile(hd)

			return
		}

		if report("DELHEADER", repair) == AnswerYes {
			s.deleteFile(hd)

			return
		}
	}

	if chars&ondisk.FchLocked != 0 {
		if report("LOCKHEADER", Repair{Kind: ClearLock, Confirm: true}) == AnswerYes {
			s.edit(hd, Repair{Kind: ClearLock}, func(raw []byte) {
				c := binary.LittleEndian.Uint32(raw[fhFileChar:])
				binary.LittleEndian.PutUint32(raw[fhFileChar:], c&^ondisk.FchLocked)
			})
		}
	}

	if chars&fchBadBlock != 0 {
		report("BBLHEADER", Repair{})
	}

	last, cleared := s.chainFindings(hd, report)
	if last != hd {
		named = last.name
	}

	primaryNext = cleared && last != hd

	if s.opts.OpenForWrite == nil || !s.opts.OpenForWrite(hd.h.Fid) {
		s.endOfFile(hd, report)
	}

	s.recordAttributes(hd, fid, spec)

	if s.opts.ReadCheck {
		s.readCheck(hd, fid, spec)
	}
}

// deleteFile is DELHEADER's repair: file hd deleted, its headers and
// blocks freed, and gone from the engine's picture, so that its entry is
// BADDIRENT and its blocks free in stage 4.
func (s *scan) deleteFile(hd *header) {
	s.accept(Repair{Kind: DeleteFile, File: hd.n, Fid: hd.h.Fid, Name: hd.name})
	s.freeClusters(hd.chain)
	s.forget(hd)
}

// chainFindings reports what's wrong with a primary header's extension
// chain: a link to a header not in use, a segment out of sequence, an
// extension header another chain has too, its back link or owner not the
// primary header's. It returns the last header the chain reached,
// readable, whether or not it belongs to the chain, and whether a repair
// cleared the link that went wrong.
func (s *scan) chainFindings(hd *header, report func(string, Repair) Answer) (*header, bool) {
	prev := hd

	for _, n := range hd.segments {
		next := s.headers[n]

		if next.h.Backlink != hd.h.Fid {
			if report("INVEXTBACK", Repair{Kind: SetExtensionBacklink, Confirm: true}) == AnswerYes {
				s.edit(next, Repair{Kind: SetExtensionBacklink}, func(raw []byte) {
					copy(raw[fhBacklink:fhBacklink+6], ondisk.EncodeFid(hd.h.Fid))
				})
			}
		}

		if next.h.Owner != hd.h.Owner {
			report("WRONGOWNER", Repair{})
		}

		prev = next
	}

	link := prev.h.ExtensionFid
	if link.IsZero() {
		return prev, false
	}

	// clear is the repair that ends the chain at prev.
	clear := func(f Finding) bool {
		f.Repair = Repair{Kind: ClearExtension, File: prev.n, Fid: prev.h.Fid, Confirm: true}
		if s.offer(f) != AnswerYes {
			return false
		}

		s.edit(prev, Repair{Kind: ClearExtension}, func(raw []byte) {
			copy(raw[fhExtFid:fhExtFid+6], make([]byte, 6))
		})

		return true
	}

	// The chain stopped short: say why. A link past the index file's end
	// is a header VMS 7.1 couldn't read, the read's status under the
	// message, named by the link (the probe's ANA1, DEEP.TXT's link to
	// file 590). An extension header out of sequence is named, by itself,
	// as the header read (ANA1's MANY.DAT).
	next, ok := s.headers[link.Number()]

	switch {
	case !ok && s.pastIndexFile(link.Number()):
		return prev, clear(Finding{Stage: 3, Ident: "READHEADER", File: hd.n,
			Args: []any{fidText(link.Number(), link.Seq), ""}, Status: ssEndOfFile})
	case !ok || !next.isExtension() || next.h.Fid.Seq != link.Seq:
		report("INVEXTFID", Repair{})

		return prev, false
	case next.primary != 0:
		report("MULTEXTHDR", Repair{})

		return next, false
	}

	return next, clear(Finding{Stage: 3, Ident: "INVEXTHDR", File: hd.n,
		Args: []any{fidText(next.n, next.h.Fid.Seq), next.name}})
}

// pastIndexFile says file number n's header would lie past the index
// file's blocks, or past the volume's files.
func (s *scan) pastIndexFile(n uint32) bool {
	if n == 0 || n > s.home.MaxFiles {
		return true
	}

	_, ok := mapLBN(s.index, s.headerVBN(n))

	return !ok
}

// endOfFile checks a primary header's record attributes against its map:
// the highest block allocated must be the blocks its chain maps, and the
// end of file can't be past them.
func (s *scan) endOfFile(hd *header, report func(string, Repair) Answer) {
	total := mapSize(hd.chain)

	if hd.h.RecordAttributes.HighestBlock != total {
		if report("BADHIBLK", Repair{Kind: SetHighBlock, HighBlock: total, Confirm: true}) == AnswerYes {
			s.edit(hd, Repair{Kind: SetHighBlock}, func(raw []byte) { putInverted(raw[fhHighBlock:], total) })
		}
	}

	// The end of file is set just past the allocation; a high-water mark
	// past it comes down to it, as VMS 7.1's repair of ANA2's MANY.DAT
	// left it (its ANA1 repair didn't, the chain's quirk again).
	ra := hd.h.RecordAttributes
	if ra.EndOfFileBlock > total+1 || (ra.EndOfFileBlock == total+1 && ra.FirstFreeByte != 0) {
		if report("BADEFBLK", Repair{Kind: SetEndOfFile, EndOfFile: total + 1, Confirm: true}) == AnswerYes {
			s.edit(hd, Repair{Kind: SetEndOfFile}, func(raw []byte) {
				putInverted(raw[fhEOFBlock:], total+1)
				binary.LittleEndian.PutUint16(raw[fhFirstFree:], 0)

				if hwm := binary.LittleEndian.Uint32(raw[fhHighWater:]); hwm > total+1 {
					binary.LittleEndian.PutUint32(raw[fhHighWater:], total+1)
				}
			})
		}
	}

	// The high-water mark is the first block never written (blocks below
	// it hold data); 0 means none is kept. Every block up to the end of
	// file's should have been written: VMS 7.1 reported one that wasn't,
	// as an information message, for a /NOBACKUP file BACKUP restored as
	// its header alone (testdata/backup69/vax/round2/run2.log). The rule
	// is from that run, the manuals saying nothing of it; what /REPAIR
	// does about it is unconfirmed, so it does nothing.
	ra = hd.h.RecordAttributes

	last := ra.EndOfFileBlock
	if ra.FirstFreeByte == 0 && last > 0 {
		last--
	}

	if hwm := hd.h.HighWaterMark; hwm != 0 && last >= hwm {
		report("BADHIGHWATER", Repair{})
	}
}

// claim counts, per cluster, the headers whose maps claim it: every valid
// header's but one whose map is bad. A lost extension header's clusters
// count as claimed: VMS 7.1 reported no ALLOCEXT or ALLOCCLR for them,
// and its free count's correct value counted them in use (the probe's
// ANA1 and ANA2); the repair that deletes the header frees them.
func (s *scan) claim() {
	total := s.totalClusters()
	s.claims = make([]uint16, total)

	for _, n := range s.order {
		hd := s.headers[n]
		if hd.badMap {
			continue
		}

		for _, x := range hd.extents {
			if x.Count == 0 {
				continue
			}

			for c := x.StartLBN / s.cluster; c <= (x.StartLBN+x.Count-1)/s.cluster && c < total; c++ {
				if s.claims[c] < 0xFFFF {
					s.claims[c]++
				}
			}
		}
	}
}
