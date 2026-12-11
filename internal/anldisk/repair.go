package anldisk

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// /REPAIR (docs/planning/PHASE-163 - ANALYZE DISK_STRUCTURE.md, subtask
// 6). VMS's utility mends what it finds as it goes, so that a repair made
// in one stage changes what a later stage sees: a file marked for delete
// is deleted in stage 3, and its directory entry is then BADDIRENT in
// stage 5; a lost extension header deleted in stage 3 leaves its blocks
// ALLOCEXT in stage 4. This engine does the same with its own picture of
// the volume (Options.Repair): it decides each repair as the finding is
// made, asking Options.Confirm first under /CONFIRM, changes its picture
// to match, and records the repair, with the bytes it will write, in
// Report.Repairs. Report.Apply then carries them out, in order, through a
// Writer: internal/rms's, which goes through ods2's write paths wherever
// ods2 keeps a cache (the bitmaps, directories, a file someone has open).
//
// What each repair does is what VMS 7.1 did to the Phase 163 probe's
// volumes (testdata/ana163, the containers its /REPAIR left compared
// block by block with the ones it was given):
//
//   - BADHEADER: the header rewritten as deleted, its index file bit
//     cleared. A header whose areas could be read but whose checksum was
//     wrong kept its contents, its file number cleared, its sequence
//     number one more, its checksum 0; any other was cleared to its area
//     offsets, its structure level, and its sequence number (VMS wrote a
//     sequence number there that nothing in the header explains; govax
//     writes one more than the old, unconfirmed).
//   - FUTCREDAT, FUTREVDAT, FUTBAKDAT: the date set to the run's start.
//   - BADEFBLK, BADHIBLK: as the messages manual says; BADEFBLK's lowers
//     a high-water mark past the new end of file to it.
//   - LOCKHEADER: the lock cleared.
//   - DELHEADER: the file deleted, without the message (VMS 7.1 printed
//     none on /REPAIR); its directory entry is then BADDIRENT.
//   - INVEXTHDR, READHEADER: the link to the extension cleared. VMS 7.1
//     left INVEXTHDR's link, so that the file named a header its own
//     repair deleted, and DIRECTORY found "no such file" (ANA1's
//     MANY.DAT): govax clears it, as the manual says.
//   - LOSTEXTHDR: the header deleted as BADHEADER's are (its contents
//     kept), without asking; its blocks then ALLOCEXT, freed.
//   - DIRNAME: the file renamed NAME.DIR;1, in its header and its entry.
//     BADDIRATTR: the header's directory bit cleared. Each counts as a
//     revision of the header, as BADDIR's does of the directory's.
//   - BADDIR: the bad block's records from the bad one on dropped; their
//     files are then lost.
//   - BADDIRENT: the entry removed.
//   - BACKLINK and LOSTHEADER: the file entered in [SYSLOST], made if it
//     isn't there, under the name and version its header records, its
//     back link [SYSLOST]'s. VMS 7.1 mended a wrong back link that way
//     too (ANA3's C07.TXT, then in [C] and [SYSLOST]); a lost directory
//     went to [SYSLOST] though its back link named a directory still
//     there (ANA4's B.DIR). Each is entered after the scan (stage 8).
//   - ALLOCCLR, ALLOCSET, ALLOCEXT: the storage bitmap's bits.
//   - A valid header whose index file bit is clear: the bit set, with no
//     message (VMS's run can't show the bit, but its repaired ANA2 had
//     it set).

// Answer is /CONFIRM's answer to "Repair this error?".
type Answer int

// The answers. AnswerDelete is LOSTHEADER's D: the lost file deleted.
const (
	AnswerNo Answer = iota
	AnswerYes
	AnswerDelete
)

// Writer carries out repairs on the volume. internal/rms's goes through
// ods2's write paths, so that what ods2 holds in memory stays true; a
// test's may write a container directly.
type Writer interface {
	// WriteBlock writes logical block lbn: stage 1's home blocks, storage
	// control block, and index file headers, and a directory block BADDIR
	// cut short.
	WriteBlock(lbn uint32, buf []byte) error

	// WriteHeader writes header raw, which was file fid's, at lbn: a
	// header repaired, or rewritten as deleted.
	WriteHeader(fid ondisk.Fid, lbn uint32, raw []byte) error

	// MarkFree and MarkAllocated change count blocks' bits in the storage
	// bitmap, from lbn.
	MarkFree(lbn, count uint32) error
	MarkAllocated(lbn, count uint32) error

	// SetIndexBit sets or clears file number n's index file bitmap bit.
	SetIndexBit(n uint32, inUse bool) error

	// DeleteFile deletes file fid, which no directory names, freeing its
	// headers and blocks.
	DeleteFile(fid ondisk.Fid) error

	// RemoveEntry removes name;version from directory dir; InsertEntry
	// enters fid there under it.
	RemoveEntry(dir ondisk.Fid, name string, version uint16) error
	InsertEntry(dir ondisk.Fid, name string, version uint16, fid ondisk.Fid) error

	// LostDirectory is [SYSLOST]'s FID, the directory made in the MFD if
	// it isn't there.
	LostDirectory() (ondisk.Fid, error)

	// SetQuotaUsage sets owner's usage in the volume's quota file to
	// usage, adding a record for it with [0,0]'s limits if it has none.
	SetQuotaUsage(owner, usage uint32) error

	// Flush writes back what the writer holds in memory.
	Flush() error
}

// The header fields the repairs write (VMS's FH2$ and FI2$ names; byte
// offsets from the header's start, or the ident area's).
const (
	fhSegment          = 4
	fhExtFid           = 14
	fhRecordAttributes = 20 // FH2$W_RECATTR: FAT$B_RTYPE, then FAT$B_RATTR
	fhHighBlock        = 24 // FH2$W_RECATTR + FAT$L_HIBLK, high word first
	fhEOFBlock         = 28 // FAT$L_EFBLK, high word first
	fhFirstFree        = 32 // FAT$W_FFBYTE
	fhFileChar         = 52
	fhBacklink         = 66
	fhHighWater        = 76
	fiFilename         = 0
	fiRevision         = 20
	fiCreated          = 22
	fiRevised          = 30
	fiBackedUp         = 46
	fiFilenameExt      = 54

	fiFilenameLength    = 20
	fiFilenameExtLength = 66
)

// putInverted stores a longword as record attributes keep block numbers:
// high word first.
func putInverted(b []byte, n uint32) {
	binary.LittleEndian.PutUint16(b, uint16(n>>16))
	binary.LittleEndian.PutUint16(b[2:], uint16(n))
}

// setChecksum stores a header's checksum, the sum of its first 255 words.
func setChecksum(raw []byte) {
	if sum, err := ondisk.Checksum(raw); err == nil {
		binary.LittleEndian.PutUint16(raw[fhChecksum:], sum)
	}
}

// revise counts a change as a revision of the header, as the file system
// does: its revision count one more, its revision date now.
func revise(raw []byte, now vmstime.VMSTime) {
	ident := int(raw[fhIdentOffset]) * 2
	if ident+fiBackedUp > len(raw) {
		return
	}

	rev := binary.LittleEndian.Uint16(raw[ident+fiRevision:])
	binary.LittleEndian.PutUint16(raw[ident+fiRevision:], rev+1)
	binary.LittleEndian.PutUint64(raw[ident+fiRevised:], uint64(now))
}

// setIdentName stores name;version in the header's ident area, as ods2
// lays a name out: the first 20 characters, then the rest, each field
// padded with spaces.
func setIdentName(raw []byte, name string, version uint16) {
	ident := int(raw[fhIdentOffset]) * 2
	if ident+fiFilenameExt+fiFilenameExtLength > len(raw) {
		return
	}

	first, rest := ondisk.IdentName(name, version)
	copy(raw[ident+fiFilename:ident+fiFilename+fiFilenameLength], pad(first, fiFilenameLength))
	copy(raw[ident+fiFilenameExt:ident+fiFilenameExt+fiFilenameExtLength], pad(rest, fiFilenameExtLength))
}

// pad is s, space padded to n bytes.
func pad(s string, n int) []byte {
	b := []byte(s + strings.Repeat(" ", max(0, n-len(s))))

	return b[:n]
}

// deletedKeeping is header raw rewritten as deleted the way VMS 7.1's
// repair deleted a header it could read (BAD_CHECKSUM, LOSTEXTHDR): its
// contents kept but for its area offsets, set as a new header's (an
// extension header's map offset, its ident offset in ods2's, went to
// VMS's 100 bytes), its file number cleared, its sequence number one
// more, its checksum 0.
func deletedKeeping(raw []byte) []byte {
	out := append([]byte(nil), raw...)
	copy(out, newHeaderOffsets)

	binary.LittleEndian.PutUint16(out[fhFid:], 0)
	out[fhFid+5] = 0
	seq := binary.LittleEndian.Uint16(out[fhFid+2:])
	binary.LittleEndian.PutUint16(out[fhFid+2:], seq+1)
	binary.LittleEndian.PutUint16(out[fhChecksum:], 0)

	return out
}

// newHeaderOffsets are a new header's area offsets, in words: the ident
// area at 40 bytes, the map at 100, no ACL or reserved area (255).
var newHeaderOffsets = []byte{0x28, 0x64, 0xFF, 0xFF}

// deletedFresh is header raw rewritten as deleted the way VMS 7.1's
// repair deleted a header whose areas couldn't be trusted: cleared but for
// the area offsets VMS gives a new header, the structure level, and the
// sequence number, one more.
func deletedFresh(raw []byte) []byte {
	out := make([]byte, ondisk.BlockSize)
	copy(out, newHeaderOffsets)
	copy(out[fhStrucLevel:fhStrucLevel+2], raw[fhStrucLevel:fhStrucLevel+2])
	seq := binary.LittleEndian.Uint16(raw[fhFid+2:])
	binary.LittleEndian.PutUint16(out[fhFid+2:], seq+1)

	return out
}

// repairing says the run repairs.
func (s *scan) repairing() bool { return s.opts.Repair }

// decide is the answer to finding f's repair: no repair on a scan or for a
// finding with none; /CONFIRM's answer where it asks; yes otherwise.
func (s *scan) decide(f Finding) Answer {
	if !s.opts.Repair || f.Repair.Kind == NoRepair {
		return AnswerNo
	}

	if f.Repair.Confirm && s.opts.Confirm != nil {
		answer := s.opts.Confirm(f)
		if answer == AnswerDelete && !f.Repair.MayDelete {
			answer = AnswerNo
		}

		return answer
	}

	return AnswerYes
}

// offer reports finding f and decides its repair.
func (s *scan) offer(f Finding) Answer {
	s.report.add(f)

	return s.decide(f)
}

// accept records a repair to be carried out.
func (s *scan) accept(r Repair) {
	s.report.Repairs = append(s.report.Repairs, r)
}

// headerLBN is the logical block holding file number n's header.
func (s *scan) headerLBN(n uint32) uint32 {
	lbn, _ := mapLBN(s.index, s.headerVBN(n))

	return lbn
}

// edit changes header hd's bytes, sets its checksum, and records repair r
// with the header as it will be written; the engine's picture of the
// header is the new one from then on.
func (s *scan) edit(hd *header, r Repair, change func(raw []byte)) {
	was := hd.h.Fid

	raw := append([]byte(nil), hd.raw...)
	change(raw)
	setChecksum(raw)

	hd.raw = raw
	if h, err := ondisk.DecodeFileHeader(raw); err == nil {
		hd.h = h
	}

	r.File, r.Fid, r.LBN, r.Raw = hd.n, was, s.headerLBN(hd.n), raw
	s.accept(r)
}

// forget takes deleted header hd, and its extension headers, out of the
// engine's picture: no cluster is its, no entry names it.
func (s *scan) forget(hd *header) {
	delete(s.headers, hd.n)

	for _, n := range hd.segments {
		delete(s.headers, n)
	}
}

// pruneOrder drops the file numbers forget took from the headers.
func (s *scan) pruneOrder() {
	kept := s.order[:0]

	for _, n := range s.order {
		if _, ok := s.headers[n]; ok {
			kept = append(kept, n)
		}
	}

	s.order = kept
}

// freeClusters marks a deleted file's clusters free in the engine's
// picture of the storage bitmap, as its deletion will on the disk.
func (s *scan) freeClusters(extents []ondisk.Extent) {
	if s.freed == nil {
		s.freed = map[uint32]bool{}
	}

	for _, x := range extents {
		if x.Count == 0 {
			continue
		}

		for c := x.StartLBN / s.cluster; c <= (x.StartLBN+x.Count-1)/s.cluster; c++ {
			s.freed[c] = true
		}
	}
}

// ErrLostDirectory is LostDirectory's error when [SYSLOST] exists but
// isn't a directory.
var ErrLostDirectory = errors.New("anldisk: [SYSLOST] is not a directory")

// Apply carries out the repairs the run decided on, in order, then those
// stage 8 does (the lost files entered in [SYSLOST]), and flushes the
// writer. A repair that fails is reported as VMS's utility reports it
// (WRITEHEADER, REMOVE, DELETE, CREATELOST, ENTERLOST), in the findings
// it returns, and the rest go on; the error is one that stopped
// everything (a bitmap that couldn't be written).
func (r *Report) Apply(w Writer) ([]Finding, error) {
	var failed []Finding

	fail := func(ident string, args ...any) {
		failed = append(failed, Finding{Stage: 8, Ident: ident, Args: args})
	}

	for _, n := range r.BitsToSet {
		if err := w.SetIndexBit(n, true); err != nil {
			return failed, err
		}
	}

	// The lost files are entered after the rest, and the quota file is
	// corrected last, when every file a repair deletes is gone: a usage
	// is set, not adjusted, so that a delete's credit after it would put
	// it wrong again.
	var lost, quotas []Repair

	for _, rp := range r.Repairs {
		var err error

		switch rp.Kind {
		case RewriteHome, CopyIndexHeader, RewriteSCB, TruncateDirectory, EraseHomeBlock:
			if rp.Raw != nil {
				err = w.WriteBlock(rp.LBN, rp.Raw)
			}
		case DeleteHeader, DeleteLostExtension:
			if rp.Raw != nil {
				err = w.WriteHeader(rp.Fid, rp.LBN, rp.Raw)
			}

			if err == nil {
				err = w.SetIndexBit(rp.File, false)
			}

			if err != nil {
				fail("WRITEHEADER", fidText(rp.File, rp.Fid.Seq), "")

				continue
			}
		case MarkFree:
			err = w.MarkFree(rp.LBN, rp.Count)
		case MarkAllocated:
			err = w.MarkAllocated(rp.LBN, rp.Count)
		case DeleteFile:
			if err := w.DeleteFile(rp.Fid); err != nil {
				fail("DELETE", fidText(rp.File, rp.Fid.Seq), rp.Name)
			}

			continue
		case RemoveEntry:
			if err := w.RemoveEntry(rp.Dir, rp.Name, rp.Version); err != nil {
				fail("REMOVE", fidText(rp.Dir.Number(), rp.Dir.Seq))
			}

			continue
		case RenameDirectory:
			if err := w.WriteHeader(rp.Fid, rp.LBN, rp.Raw); err != nil {
				fail("WRITEHEADER", fidText(rp.File, rp.Fid.Seq), "")

				continue
			}

			if err := w.RemoveEntry(rp.Dir, rp.OldName, rp.Version); err != nil {
				fail("REMOVE", fidText(rp.Dir.Number(), rp.Dir.Seq))

				continue
			}

			if err := w.InsertEntry(rp.Dir, rp.Name, 1, rp.Fid); err != nil {
				fail("WRITEHEADER", fidText(rp.File, rp.Fid.Seq), "")
			}

			continue
		case EnterLost:
			lost = append(lost, rp)

			continue
		case SetQuotaUsage:
			quotas = append(quotas, rp)

			continue
		default:
			// The header edits: dates, record attributes, characteristics,
			// links.
			if err := w.WriteHeader(rp.Fid, rp.LBN, rp.Raw); err != nil {
				fail("WRITEHEADER", fidText(rp.File, rp.Fid.Seq), "")
			}

			continue
		}

		if err != nil {
			return failed, err
		}
	}

	if len(lost) > 0 {
		failed = append(failed, r.enterLost(w, lost)...)
	}

	for _, rp := range quotas {
		if err := w.SetQuotaUsage(rp.Owner, rp.Usage); err != nil {
			return failed, err
		}
	}

	return failed, w.Flush()
}

// enterLost is stage 8: each file enters [SYSLOST] under its header's
// name and version, its back link [SYSLOST]'s, the change a revision of
// its header.
func (r *Report) enterLost(w Writer, lost []Repair) []Finding {
	syslost, err := w.LostDirectory()
	if err != nil {
		return []Finding{{Stage: 8, Ident: "CREATELOST"}}
	}

	var failed []Finding

	for _, rp := range lost {
		fail := func() {
			failed = append(failed, Finding{Stage: 8, Ident: "ENTERLOST", File: rp.File,
				Args: []any{fidText(rp.File, rp.Fid.Seq), fmt.Sprintf("%s;%d", rp.Name, rp.Version)}})
		}

		if err := w.InsertEntry(syslost, rp.Name, rp.Version, rp.Fid); err != nil {
			fail()

			continue
		}

		raw := append([]byte(nil), rp.Raw...)
		copy(raw[fhBacklink:fhBacklink+6], ondisk.EncodeFid(syslost))
		revise(raw, r.now)
		setChecksum(raw)

		if err := w.WriteHeader(rp.Fid, rp.LBN, raw); err != nil {
			fail()
		}
	}

	return failed
}
