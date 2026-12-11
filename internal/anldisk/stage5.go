package anldisk

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/tucats/ods2/ondisk"
)

// A directory block holds records, one per name, from its first byte:
//
//	size     word   the record's length in bytes, less this word
//	limit    word   the name's version limit, 1 to 32767
//	flags    byte   its low 3 bits the record's type, 0 for "FIDs follow"
//	count    byte   the name's length
//	name     count bytes, padded to an even length
//	entries  8 bytes each: a version word and the version's FID
//
// The versions are highest first, the records sorted by name, and a size
// of 0xFFFF ends the block's records.
const (
	dirRecordHeader = 6
	dirEntry        = 8
	dirEnd          = 0xFFFF
)

// dirRecord is a directory record: a name and its versions.
type dirRecord struct {
	name    string
	entries []dirVersion
}

// dirVersion is one version's entry.
type dirVersion struct {
	version uint16
	fid     ondisk.Fid
}

// parseDirectoryBlock reads a directory block's records. A block it can't
// read is bad, and reason is the second message saying why, when VMS has
// one ("BAD_DIRSIZE"), or "".
func parseDirectoryBlock(b []byte) (records []dirRecord, bad bool, reason string) {
	records, _, bad, reason = parseDirectoryRecords(b)

	return records, bad, reason
}

// parseDirectoryRecords is parseDirectoryBlock, saying too where in the
// block the bad record starts.
func parseDirectoryRecords(b []byte) (records []dirRecord, badAt int, bad bool, reason string) {
	for at := 0; at+2 <= len(b); {
		size := int(binary.LittleEndian.Uint16(b[at:]))
		if size == dirEnd {
			return records, 0, false, ""
		}

		end := at + 2 + size
		if size%2 != 0 || end > len(b) || at+dirRecordHeader > len(b) {
			return records, at, true, "BAD_DIRSIZE"
		}

		limit := binary.LittleEndian.Uint16(b[at+2:])
		flags := b[at+4]
		count := int(b[at+5])
		entries := at + dirRecordHeader + (count+1)&^1

		if count == 0 || entries+dirEntry > end || (end-entries)%dirEntry != 0 {
			return records, at, true, "BAD_DIRSIZE"
		}

		name := string(b[at+dirRecordHeader : at+dirRecordHeader+count])

		// A name with no dot: VMS 7.1 called such a record's size invalid
		// (Phase 88's [ODD], testdata/vms88/vax/vms88.log).
		if !strings.Contains(name, ".") {
			return records, at, true, "BAD_DIRSIZE"
		}

		if flags&7 != 0 || limit == 0 || limit >= 0x8000 {
			return records, at, true, ""
		}

		r := dirRecord{name: name}

		for e := entries; e < end; e += dirEntry {
			fid, _ := ondisk.DecodeFid(b[e+2 : e+dirEntry])
			v := dirVersion{version: binary.LittleEndian.Uint16(b[e:]), fid: fid}

			if n := len(r.entries); n > 0 && v.version >= r.entries[n-1].version {
				return records, at, true, ""
			}

			r.entries = append(r.entries, v)
		}

		records = append(records, r)
		at = end
	}

	return records, 0, false, ""
}

// usedBlocks is how many of a directory's blocks hold records: up to its
// end of file block, which, with a first free byte of 0, is the block after
// the last; no more than its map has.
func usedBlocks(h ondisk.FileHeader, mapped uint32) uint32 {
	used := h.RecordAttributes.EndOfFileBlock
	if h.RecordAttributes.FirstFreeByte == 0 && used > 0 {
		used--
	}

	return min(used, mapped)
}

// inMFD looks name;version up in the MFD, reading its header directly
// (stage 2 comes before stage 3 has read the headers). A MFD it can't read
// is left for stage 5 to report.
func (s *scan) inMFD(name string, version uint16) (bool, error) {
	_, found, err := s.lookupMFD(name, version)

	return found, err
}

// lookupMFD is inMFD, with the FID the entry gives.
func (s *scan) lookupMFD(name string, version uint16) (ondisk.Fid, bool, error) {
	lbn, ok := mapLBN(s.index, s.headerVBN(ondisk.MasterFileDirectoryFid.Number()))
	if !ok {
		return ondisk.Fid{}, false, nil
	}

	raw, err := s.block(lbn)
	if err != nil {
		return ondisk.Fid{}, false, err
	}

	h, err := ondisk.DecodeFileHeader(raw)
	if err != nil {
		return ondisk.Fid{}, false, nil
	}

	extents, err := h.RetrievalPointers()
	if err != nil {
		return ondisk.Fid{}, false, nil
	}

	for vbn := uint32(1); vbn <= usedBlocks(h, mapSize(extents)); vbn++ {
		lbn, _ := mapLBN(extents, vbn)

		b, err := s.block(lbn)
		if err != nil {
			return ondisk.Fid{}, false, err
		}

		records, _, _ := parseDirectoryBlock(b)
		for _, r := range records {
			for _, e := range r.entries {
				if r.name == name && e.version == version {
					return e.fid, true, nil
				}
			}
		}
	}

	return ondisk.Fid{}, false, nil
}

// walk is stage 5's state: the directories reached, each with its spec.
type walk struct {
	paths map[uint32]string

	// found is the files found in a directory, in the order first found,
	// and firstSpec the spec each was first found by.
	found     []uint32
	firstSpec map[uint32]string

}

// childPath is the spec of directory stem in the directory whose spec is
// parent: [000000] and A give [A]; [A] and B give [A.B].
func childPath(parent, stem string) string {
	if parent == "[000000]" {
		return "[" + stem + "]"
	}

	return strings.TrimSuffix(parent, "]") + "." + stem + "]"
}

// directories is stages 5 and 6: the directory tree walked from the MFD,
// then any directory the walk didn't reach (a lost directory, whose files
// aren't lost with it); each entry's file checked; back links; lost files.
func (s *scan) directories() error {
	w := &walk{paths: map[uint32]string{}, firstSpec: map[uint32]string{}}
	s.walk = w

	if mfd, ok := s.headers[ondisk.MasterFileDirectoryFid.Number()]; ok && mfd.directory {
		if err := s.walkDirectory(mfd, "[000000]"); err != nil {
			return err
		}
	}

	for _, n := range s.order {
		hd := s.headers[n]
		if _, seen := w.paths[n]; hd.directory && !seen {
			path := "[" + dirStem(hd.name) + "]"
			if parent, ok := w.paths[hd.h.Backlink.Number()]; ok {
				path = childPath(parent, dirStem(hd.name))
			}

			if err := s.walkDirectory(hd, path); err != nil {
				return err
			}
		}
	}

	if s.report.Unreadable {
		s.report.add(Finding{Stage: 5, Ident: "NOPRIVDIRSUM"})
	}

	s.lostFiles()

	// The files stage 8 enters in [SYSLOST] are entered as their headers
	// stand by then.
	for i, r := range s.report.Repairs {
		if hd, ok := s.headers[r.File]; ok && r.Kind == EnterLost {
			s.report.Repairs[i].Raw = hd.raw
		}
	}

	// Last, the free count, when the bitmap's repairs would change it.
	if s.freeNow != s.freeRight {
		s.report.add(Finding{Stage: 6, Ident: "FREESPADRIFT", Args: []any{s.freeNow, 1, s.freeRight}})
	}

	return nil
}

// walkDirectory reads directory hd, whose spec is path, and each directory
// it names, depth first: a subdirectory is walked when its entry is met,
// before the entries after it, the order of VMS 7.1's usage file (the
// Phase 163 probe, V0E: [000000]A.DIR;1, then [A]B.DIR;1, [A.B]DEEP.TXT;1,
// [A]MANY.DAT;1, ..., then [000000]BACKUP.SYS;1).
func (s *scan) walkDirectory(hd *header, path string) error {
	w := s.walk
	w.paths[hd.n] = path

	if s.opts.CanRead != nil && !s.opts.CanRead(hd.h.Fid) {
		s.report.Unreadable = true

		return nil
	}

	// A directory whose header isn't a directory's isn't read; its repair
	// makes it no directory (VMS 7.1's of ANA1's C10.TXT, a text file
	// marked a directory).
	if reasons := dirAttributes(hd.h); reasons != nil {
		if s.offer(Finding{Stage: 5, Ident: "BADDIRATTR", File: hd.n, Args: []any{path}, Reasons: reasons,
			Repair: Repair{Kind: ClearDirectoryBit, File: hd.n, Fid: hd.h.Fid, Confirm: true}}) == AnswerYes {
			s.edit(hd, Repair{Kind: ClearDirectoryBit}, func(raw []byte) {
				c := binary.LittleEndian.Uint32(raw[fhFileChar:])
				binary.LittleEndian.PutUint32(raw[fhFileChar:], c&^ondisk.FchDirectory)
				revise(raw, s.opts.Now)
			})
			hd.directory = false
		}

		return nil
	}

	// A bad record ends the directory's walk. Its repair drops it and the
	// records after it in its block (VMS 7.1's left ANA3's [A.B] block
	// empty, its one record the bad one: whether records before a bad one
	// are kept is unconfirmed). Under /CONFIRM, VMS 7.1 asked before the
	// message (ANA3, V3C). A record out of order is reported, not
	// repaired (unconfirmed).
	bad := func(reason string, lbn uint32, block []byte, at int) {
		f := Finding{Stage: 5, Ident: "BADDIR", File: hd.n, Args: []any{path}}
		if reason != "" {
			f.Reasons = []string{reason}
		}

		if block != nil {
			f.Repair = Repair{Kind: TruncateDirectory, File: hd.n, Fid: hd.h.Fid, LBN: lbn, Confirm: true}
		}

		answer := s.decide(f)
		s.report.add(f)

		if answer != AnswerYes {
			return
		}

		cut := make([]byte, len(block))
		copy(cut, block[:at])
		binary.LittleEndian.PutUint16(cut[at:], dirEnd)
		s.accept(Repair{Kind: TruncateDirectory, File: hd.n, Fid: hd.h.Fid, LBN: lbn, Raw: cut})
		s.edit(hd, Repair{Kind: SetDate, Date: Revised}, func(raw []byte) { revise(raw, s.opts.Now) })
	}

	previous := ""

	for vbn := uint32(1); vbn <= usedBlocks(hd.h, mapSize(hd.chain)); vbn++ {
		lbn, _ := mapLBN(hd.chain, vbn)

		b, err := s.block(lbn)
		if err != nil {
			return err
		}

		records, at, isBad, reason := parseDirectoryRecords(b)
		if isBad {
			bad(reason, lbn, b, at)

			break
		}

		for _, r := range records {
			if r.name <= previous {
				bad("", 0, nil, 0)

				return nil
			}

			previous = r.name

			for _, e := range r.entries {
				if child := s.entry(hd, path, r.name, e); child != nil {
					if err := s.walkChild(child, path); err != nil {
						return err
					}
				}
			}
		}
	}

	return nil
}

// walkChild walks child, a subdirectory the directory whose spec is path
// names, unless the walk has been there (the MFD names itself).
func (s *scan) walkChild(child *header, path string) error {
	if _, seen := s.walk.paths[child.n]; seen {
		return nil
	}

	return s.walkDirectory(child, childPath(path, dirStem(child.name)))
}

// entry checks one directory entry: the file it names must be in use with
// the FID's sequence number. It returns the file's header when the entry
// is a subdirectory to walk.
func (s *scan) entry(dir *header, path, name string, e dirVersion) *header {
	w := s.walk
	spec := fmt.Sprintf("%s%s;%d", path, name, e.version)

	// The second message says which, as VMS 7.1's did (the Phase 163
	// probe's ANA1 to ANA3): no valid header for the number (one not in
	// use, or invalid), or a sequence number not the header's.
	reason := ""

	target, ok := s.headers[e.fid.Number()]

	switch {
	case !ok || target.isExtension() || e.fid.Rvn > 1:
		reason = "BAD_DIRHEADER"
	case target.h.Fid.Seq != e.fid.Seq:
		reason = "BAD_DIRFIDSEQ"
	}

	if reason != "" {
		repair := Repair{Kind: RemoveEntry, Dir: dir.h.Fid, Name: name, Version: e.version, Confirm: true}
		if s.offer(Finding{Stage: 5, Ident: "BADDIRENT", File: dir.n, Args: []any{spec}, Reasons: []string{reason},
			Repair: repair}) == AnswerYes {
			s.accept(repair)
		}

		return nil
	}

	if len(target.foundIn) == 0 {
		w.found = append(w.found, target.n)
		w.firstSpec[target.n] = spec
	}

	target.foundIn = append(target.foundIn, dir.h.Fid)

	// A wrong back link names the directory, with its FID, and the entry
	// (ANA3: "directory (13,1,1) [000000]C.DIR;1", "entry C07.TXT;1"): a
	// back link is wrong when the directory it names doesn't list the
	// file, wherever else it is (a file in two directories is right to
	// name either). VMS 7.1's repair entered the file in [SYSLOST], whose
	// entry set its back link (ANA3's C07.TXT, then in [C] and [SYSLOST]).
	if target.h.Backlink != dir.h.Fid && len(target.foundIn) == 1 && !s.dirLists(target.h.Backlink, target.h.Fid) {
		lostName, lostVersion := splitVersion(target.name)
		repair := Repair{Kind: EnterLost, File: target.n, Fid: target.h.Fid, Name: lostName, Version: lostVersion, Confirm: true}

		if s.offer(Finding{Stage: 5, Ident: "BACKLINK", File: target.n,
			Args:   []any{fidText(dir.n, dir.h.Fid.Seq), s.spec(dir.name, dir.h.Backlink), fmt.Sprintf("%s;%d", name, e.version)},
			Repair: repair}) == AnswerYes {
			repair.LBN = s.headerLBN(target.n)
			s.accept(repair)
		}
	}

	// A file marked a directory is walked as one whatever its name, the
	// path made from the name before its dot; one not named .DIR;1 is
	// DIRNAME first (ANA1: [C]C10.TXT;1, then "directory [C.C10]"). Its
	// repair names it NAME.DIR;1, in its header and its entry, as VMS 7.1
	// renamed C10.TXT.
	if !target.h.IsDirectory() {
		return nil
	}

	if !target.directory {
		renamed := dirStem(target.name) + ".DIR"
		repair := Repair{Kind: RenameDirectory, File: target.n, Fid: target.h.Fid, Dir: dir.h.Fid,
			Name: renamed, OldName: name, Version: e.version, Confirm: true}

		if s.offer(Finding{Stage: 5, Ident: "DIRNAME", File: target.n, Args: []any{spec}, Repair: repair}) == AnswerYes {
			s.edit(target, repair, func(raw []byte) {
				setIdentName(raw, renamed, 1)
				revise(raw, s.opts.Now)
			})
			target.name = renamed + ";1"
			target.directory = true
		}
	}

	return target
}

// dirStem is the part of a directory file's name a path is made of: the
// name before its first dot ("A.DIR;1" is A).
func dirStem(name string) string {
	stem, _, _ := strings.Cut(name, ".")

	return stem
}

// dirAttributes are the second messages saying why directory h's header
// isn't a directory's, or nil: a directory file is contiguous, its records
// don't span blocks, and it has at least a block (ANA1's [C.C10], a text
// file marked a directory, had all three). A directory with any of them
// isn't read (unconfirmed: VMS's run said nothing of C10.TXT's contents).
func dirAttributes(h ondisk.FileHeader) []string {
	var reasons []string

	if h.FileCharacteristics&ondisk.FchContig == 0 {
		reasons = append(reasons, "BAD_DIRCONTIG")
	}

	if h.RecordAttributes.Attributes&ondisk.AttrNoSpan == 0 {
		reasons = append(reasons, "BAD_DIRNOSPAN")
	}

	if h.RecordAttributes.EndOfFileBlock <= 1 {
		reasons = append(reasons, "BAD_DIREFBLK")
	}

	return reasons
}

// dirLists says directory dir, a directory in use, has an entry naming
// fid. What each directory names is read once.
func (s *scan) dirLists(dir, fid ondisk.Fid) bool {
	hd, ok := s.headers[dir.Number()]
	if !ok || !hd.directory || hd.h.Fid.Seq != dir.Seq {
		return false
	}

	if s.listed == nil {
		s.listed = map[uint32]map[ondisk.Fid]bool{}
	}

	names, ok := s.listed[hd.n]
	if !ok {
		names = map[ondisk.Fid]bool{}
		s.listed[hd.n] = names

		for vbn := uint32(1); vbn <= usedBlocks(hd.h, mapSize(hd.chain)); vbn++ {
			lbn, _ := mapLBN(hd.chain, vbn)

			b, err := s.block(lbn)
			if err != nil {
				break
			}

			records, _, _ := parseDirectoryBlock(b)
			for _, r := range records {
				for _, e := range r.entries {
					names[ondisk.Fid{Num: e.fid.Num, Seq: e.fid.Seq, Nmx: e.fid.Nmx}] = true
				}
			}
		}
	}

	return names[ondisk.Fid{Num: fid.Num, Seq: fid.Seq, Nmx: fid.Nmx}]
}

// lostFiles is stage 6: each file in use that no directory names, entered
// in [SYSLOST] by /REPAIR, a directory too (VMS 7.1's ANA4: B.DIR went
// there though its back link named [A], still there), or deleted, a file
// that isn't a directory, under /CONFIRM's D. VMS 7.1 entered them though
// a directory was bad (ANA3: [A.B]'s DEEP.TXT), so LOSTSCAN is never
// given (when VMS gives it is unconfirmed); none is entered when a
// directory couldn't be read (NOPRIVDIRSUM).
func (s *scan) lostFiles() {
	for _, n := range s.order {
		hd := s.headers[n]
		if hd.isExtension() || len(hd.foundIn) > 0 {
			continue
		}

		name, version := splitVersion(hd.name)
		repair := Repair{Kind: EnterLost, File: n, Fid: hd.h.Fid, Name: name, Version: version,
			Confirm: true, MayDelete: !hd.h.IsDirectory()}

		if s.report.Unreadable {
			repair = Repair{}
		}

		switch s.offer(Finding{Stage: 6, Ident: "LOSTHEADER", File: n,
			Args: []any{fidText(n, hd.h.Fid.Seq), hd.name}, Repair: repair}) {
		case AnswerYes:
			repair.LBN = s.headerLBN(n)
			s.accept(repair)
		case AnswerDelete:
			s.accept(Repair{Kind: DeleteFile, File: n, Fid: hd.h.Fid, Name: hd.name})
		}
	}
}

// splitVersion splits "NAME.TYP;3" into "NAME.TYP" and 3; a name with no
// version is version 1.
func splitVersion(full string) (string, uint16) {
	semi := strings.LastIndexByte(full, ';')
	if semi < 0 {
		return full, 1
	}

	var v uint16
	if _, err := fmt.Sscanf(full[semi+1:], "%d", &v); err != nil || v == 0 {
		v = 1
	}

	return full[:semi], v
}

// files makes the report's list of files in use, for /LIST and /USAGE.
func (s *scan) files() {
	for _, n := range s.order {
		hd := s.headers[n]
		if hd.isExtension() {
			s.report.Files = append(s.report.Files, FileInfo{Fid: hd.h.Fid,
				Segment: hd.h.SegmentNumber, Name: rawIdentName(hd.raw), Owner: hd.h.Owner,
				Allocated: mapSize(hd.extents) + 1})

			continue
		}

		info := FileInfo{Fid: hd.h.Fid, Name: hd.name, Owner: hd.h.Owner,
			Allocated: mapSize(hd.chain) + 1 + uint32(len(hd.segments))}

		if len(hd.foundIn) > 0 {
			info.Directory = s.walk.paths[hd.foundIn[0].Number()]
		}

		ra := hd.h.RecordAttributes

		info.Used = ra.EndOfFileBlock
		if ra.FirstFreeByte == 0 && info.Used > 0 {
			info.Used--
		}

		s.report.Files = append(s.report.Files, info)
	}
}

// rawIdentName is the 20 bytes where the header raw's ident area's name
// field would be, as they stand: an extension header's, whose ident area
// ods2 leaves empty, so that its offset is the map's and the bytes are
// retrieval pointers. VMS 7.1's listing showed exactly that (the Phase
// 163 probe, V0D: MANY.DAT's extension, ".@\xD3..@\xD5..."): it reads the
// field wherever the offset points, ident area or not. A byte that isn't
// printable in DEC's multinational character set is a dot (VMS showed
// 0x00 and 0x01 as dots, 0xD3 as it is; the bounds between, 0x7F to
// 0xA0 and 0xFF, are unconfirmed); trailing spaces go.
func rawIdentName(raw []byte) string {
	const nameLength = 20 // FI2$S_FILENAME

	at := int(raw[0]) * 2
	if at+nameLength > len(raw) {
		return ""
	}

	name := make([]byte, nameLength)
	for i, b := range raw[at : at+nameLength] {
		if !printableMCS(b) {
			b = '.'
		}

		name[i] = b
	}

	return strings.TrimRight(string(name), " ")
}

// printableMCS reports whether b is a printable character of DEC's
// multinational character set: ASCII's 0x20 to 0x7E, and 0xA1 to 0xFE.
func printableMCS(b byte) bool {
	return (b >= 0x20 && b <= 0x7E) || (b >= 0xA1 && b <= 0xFE)
}
