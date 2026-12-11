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
	for at := 0; at+2 <= len(b); {
		size := int(binary.LittleEndian.Uint16(b[at:]))
		if size == dirEnd {
			return records, false, ""
		}

		end := at + 2 + size
		if size%2 != 0 || end > len(b) || at+dirRecordHeader > len(b) {
			return records, true, "BAD_DIRSIZE"
		}

		limit := binary.LittleEndian.Uint16(b[at+2:])
		flags := b[at+4]
		count := int(b[at+5])
		entries := at + dirRecordHeader + (count+1)&^1

		if count == 0 || entries+dirEntry > end || (end-entries)%dirEntry != 0 {
			return records, true, "BAD_DIRSIZE"
		}

		name := string(b[at+dirRecordHeader : at+dirRecordHeader+count])

		// A name with no dot: VMS 7.1 called such a record's size invalid
		// (Phase 88's [ODD], testdata/vms88/vax/vms88.log).
		if !strings.Contains(name, ".") {
			return records, true, "BAD_DIRSIZE"
		}

		if flags&7 != 0 || limit == 0 || limit >= 0x8000 {
			return records, true, ""
		}

		r := dirRecord{name: name}

		for e := entries; e < end; e += dirEntry {
			fid, _ := ondisk.DecodeFid(b[e+2 : e+dirEntry])
			v := dirVersion{version: binary.LittleEndian.Uint16(b[e:]), fid: fid}

			if n := len(r.entries); n > 0 && v.version >= r.entries[n-1].version {
				return records, true, ""
			}

			r.entries = append(r.entries, v)
		}

		records = append(records, r)
		at = end
	}

	return records, false, ""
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
	lbn, ok := mapLBN(s.index, s.headerVBN(ondisk.MasterFileDirectoryFid.Number()))
	if !ok {
		return false, nil
	}

	raw, err := s.block(lbn)
	if err != nil {
		return false, err
	}

	h, err := ondisk.DecodeFileHeader(raw)
	if err != nil {
		return false, nil
	}

	extents, err := h.RetrievalPointers()
	if err != nil {
		return false, nil
	}

	for vbn := uint32(1); vbn <= usedBlocks(h, mapSize(extents)); vbn++ {
		lbn, _ := mapLBN(extents, vbn)

		b, err := s.block(lbn)
		if err != nil {
			return false, err
		}

		records, _, _ := parseDirectoryBlock(b)
		for _, r := range records {
			for _, e := range r.entries {
				if r.name == name && e.version == version {
					return true, nil
				}
			}
		}
	}

	return false, nil
}

// walk is stage 5's state: the directories reached, each with its spec.
type walk struct {
	paths map[uint32]string

	// found is the files found in a directory, in the order first found,
	// and firstSpec the spec each was first found by.
	found     []uint32
	firstSpec map[uint32]string

	// backlinks are the findings that wait for the whole walk to decide
	// whether a back link is wrong (pending), by the index of their place
	// among the findings.
	backlinks []pendingBacklink
}

// pendingBacklink is a back link found not to be the directory being
// walked, which is wrong only if no directory it names lists the file.
type pendingBacklink struct {
	at  int
	n   uint32
	dir ondisk.Fid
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

	mfd, ok := s.headers[ondisk.MasterFileDirectoryFid.Number()]
	if !ok || !mfd.directory {
		s.report.DirectoryErrors = true
	} else if err := s.walkDirectory(mfd, "[000000]"); err != nil {
		return err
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

	s.resolveBacklinks()

	if s.report.Unreadable {
		s.report.add(Finding{Stage: 5, Ident: "NOPRIVDIRSUM"})
	}

	s.lostFiles()

	// Last, the free count, when the bitmap's repairs would change it.
	if s.freeNow != s.freeRight {
		s.report.add(Finding{Stage: 6, Ident: "FREESPADRIFT", Args: []any{s.freeNow, 1, s.freeRight}})
	}

	return nil
}

// walkDirectory reads directory hd, whose spec is path, and each directory
// it names, depth first.
func (s *scan) walkDirectory(hd *header, path string) error {
	w := s.walk
	w.paths[hd.n] = path

	if s.opts.CanRead != nil && !s.opts.CanRead(hd.h.Fid) {
		s.report.Unreadable = true

		return nil
	}

	if reasons := dirAttributes(hd.h); reasons != nil {
		s.report.add(Finding{Stage: 5, Ident: "BADDIRATTR", File: hd.n, Args: []any{path}, Reasons: reasons})
		s.report.DirectoryErrors = true

		return nil
	}

	bad := func(reason string) {
		f := Finding{Stage: 5, Ident: "BADDIR", File: hd.n, Args: []any{path}}
		if reason != "" {
			f.Reasons = []string{reason}
		}

		s.report.add(f)
		s.report.DirectoryErrors = true
	}

	var children []*header

	previous := ""

	for vbn := uint32(1); vbn <= usedBlocks(hd.h, mapSize(hd.chain)); vbn++ {
		lbn, _ := mapLBN(hd.chain, vbn)

		b, err := s.block(lbn)
		if err != nil {
			return err
		}

		records, isBad, reason := parseDirectoryBlock(b)
		if isBad {
			bad(reason)

			break
		}

		for _, r := range records {
			if r.name <= previous {
				bad("")

				return s.walkChildren(children, path)
			}

			previous = r.name

			for _, e := range r.entries {
				if child := s.entry(hd, path, r.name, e); child != nil {
					children = append(children, child)
				}
			}
		}
	}

	return s.walkChildren(children, path)
}

// walkChildren walks the subdirectories a directory named, in its order.
func (s *scan) walkChildren(children []*header, path string) error {
	for _, child := range children {
		if _, seen := s.walk.paths[child.n]; !seen {
			if err := s.walkDirectory(child, childPath(path, dirStem(child.name))); err != nil {
				return err
			}
		}
	}

	return nil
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
		s.report.add(Finding{Stage: 5, Ident: "BADDIRENT", File: dir.n, Args: []any{spec}, Reasons: []string{reason},
			Repair: Repair{Kind: RemoveEntry, Dir: dir.h.Fid, Name: name, Version: e.version, Confirm: true}})
		s.report.DirectoryErrors = true

		return nil
	}

	if len(target.foundIn) == 0 {
		w.found = append(w.found, target.n)
		w.firstSpec[target.n] = spec
	}

	target.foundIn = append(target.foundIn, dir.h.Fid)

	// A wrong back link names the directory, with its FID, and the entry
	// (ANA3: "directory (13,1,1) [000000]C.DIR;1", "entry C07.TXT;1").
	if target.h.Backlink != dir.h.Fid && len(target.foundIn) == 1 {
		w.backlinks = append(w.backlinks, pendingBacklink{at: len(s.report.Findings), n: target.n, dir: dir.h.Fid})
		s.report.add(Finding{Stage: 5, Ident: "BACKLINK", File: target.n,
			Args:   []any{fidText(dir.n, dir.h.Fid.Seq), s.spec(dir.name, dir.h.Backlink), fmt.Sprintf("%s;%d", name, e.version)},
			Repair: Repair{Kind: SetBacklink, File: target.n, Fid: target.h.Fid, Dir: dir.h.Fid, Confirm: true}})
	}

	// A file marked a directory is walked as one whatever its name, the
	// path made from the name before its dot; one not named .DIR;1 is
	// DIRNAME first (ANA1: [C]C10.TXT;1, then "directory [C.C10]").
	if !target.h.IsDirectory() {
		return nil
	}

	if !target.directory {
		s.report.add(Finding{Stage: 5, Ident: "DIRNAME", File: target.n, Args: []any{spec}})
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

// resolveBacklinks drops each BACKLINK finding whose file turned out to be
// listed in the directory its back link names: a file in two directories
// is right to name either.
func (s *scan) resolveBacklinks() {
	drop := map[int]bool{}

	for _, p := range s.walk.backlinks {
		hd := s.headers[p.n]
		for _, dir := range hd.foundIn {
			if dir == hd.h.Backlink {
				drop[p.at] = true
			}
		}
	}

	if len(drop) == 0 {
		return
	}

	kept := s.report.Findings[:0]

	for i, f := range s.report.Findings {
		if !drop[i] {
			kept = append(kept, f)
		}
	}

	s.report.Findings = kept
}

// lostFiles is stage 6: each file in use that no directory names. A lost
// directory is entered again in its parent, when its back link names a
// directory the walk reached; any other lost file goes to [SYSLOST]. The
// caller doesn't enter any when stage 5 found a directory error
// (LOSTSCAN) or couldn't read a directory (NOPRIVDIRSUM).
func (s *scan) lostFiles() {
	for _, n := range s.order {
		hd := s.headers[n]
		if hd.isExtension() || len(hd.foundIn) > 0 {
			continue
		}

		name, version := splitVersion(hd.name)
		repair := Repair{Kind: EnterLost, File: n, Fid: hd.h.Fid, Name: name, Version: version, Confirm: true}

		if hd.directory {
			if _, ok := s.walk.paths[hd.h.Backlink.Number()]; ok && hd.h.Backlink.Number() != n {
				repair.Dir = hd.h.Backlink
			}
		}

		s.report.add(Finding{Stage: 6, Ident: "LOSTHEADER", File: n,
			Args: []any{fidText(n, hd.h.Fid.Seq), hd.name}, Repair: repair})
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
