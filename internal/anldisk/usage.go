package anldisk

import (
	"encoding/binary"
	"strings"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// The disk usage accounting file /USAGE writes (the System Management
// Utilities manual's appendix E, "ANALYZE/DISK_STRUCTURE—Usage File"):
// variable-length records with carriage return carriage control, an
// identification record first, then a record per file. Every number is
// little-endian, as everything on a VAX is. VMS 7.1's file for the Phase
// 163 probe's clean volume (V0E, dumped record by record) fixed the
// offsets, which the manual names but doesn't give:
//
//	identification record, 61 bytes:
//	  0  type, 1 (USG$K_IDENT)
//	  1  the volume's serial number, a longword
//	  5  the volume set's name, 12 bytes (spaces for a volume in none)
//	 17  the volume's name, 12 bytes
//	 29  the volume's owner name, 12 bytes
//	 41  the format, "DECFILE11B  "
//	 53  when the file was made, a quadword VMS time
//
//	file record, 17 bytes and the spec:
//	  0  type, 2 (USG$K_FILE)
//	  1  the owner's UIC: member, then group, a word each
//	  5  blocks allocated, the file's headers included, a longword
//	  9  blocks used, through the end of file block, a longword
//	 13  the directory's length in the spec, brackets included, a word
//	 15  the spec's length, a word
//	 17  the spec, "[dir]name.type;version"
const (
	usageIdent = 1
	usageFile  = 2

	usageIdentLen  = 61
	usageFileFixed = 17

	// usageNameLen is the width of the identification record's names.
	usageNameLen = 12
)

// usageEntry is one file's record in the usage file, before its bytes.
type usageEntry struct {
	owner           ondisk.Uic
	allocated, used uint32

	// dir is the directory part of spec ("[A.B]"); spec is the whole.
	dir, spec string
}

// usage makes the report's usage entries: each file a directory names, in
// the order the walk first found it, under the spec it was found by (the
// manual: "a file that has more than one directory entry is listed under
// the first file specification found"); then each lost file, with an
// empty directory and its header's name. The manual writes that empty
// directory "[ ]"; govax writes "[]", as the utility's own LOSTHEADER
// example names a file with no directory ("[]Z.;2"): unconfirmed, the
// probe's volume having no lost file.
func (s *scan) usage() {
	add := func(hd *header, dir, spec string) {
		ra := hd.h.RecordAttributes

		used := ra.EndOfFileBlock
		if ra.FirstFreeByte == 0 && used > 0 {
			used--
		}

		s.report.usage = append(s.report.usage, usageEntry{
			owner:     hd.h.Owner,
			allocated: mapSize(hd.chain) + 1 + uint32(len(hd.segments)),
			used:      used,
			dir:       dir,
			spec:      spec,
		})
	}

	for _, n := range s.walk.found {
		spec := s.walk.firstSpec[n]
		dir := spec[:strings.IndexByte(spec, ']')+1]
		add(s.headers[n], dir, spec)
	}

	for _, n := range s.order {
		hd := s.headers[n]
		if hd.isExtension() || len(hd.foundIn) > 0 {
			continue
		}

		add(hd, "[]", "[]"+hd.name)
	}
}

// Usage is the usage file's records (/USAGE): the identification record,
// made at the time at, then one record per file.
func (r *Report) Usage(at vmstime.VMSTime) [][]byte {
	records := make([][]byte, 0, len(r.usage)+1)

	ident := make([]byte, usageIdentLen)
	ident[0] = usageIdent
	binary.LittleEndian.PutUint32(ident[1:], r.Home.SerialNumber)
	copy(ident[5:], pad(r.Home.StructureName, usageNameLen))
	copy(ident[17:], pad(r.Home.VolumeName, usageNameLen))
	copy(ident[29:], pad(r.Home.OwnerName, usageNameLen))
	copy(ident[41:], pad(r.Home.Format, usageNameLen))
	binary.LittleEndian.PutUint64(ident[53:], uint64(at))
	records = append(records, ident)

	for _, u := range r.usage {
		rec := make([]byte, usageFileFixed+len(u.spec))
		rec[0] = usageFile
		binary.LittleEndian.PutUint16(rec[1:], u.owner.Member)
		binary.LittleEndian.PutUint16(rec[3:], u.owner.Group)
		binary.LittleEndian.PutUint32(rec[5:], u.allocated)
		binary.LittleEndian.PutUint32(rec[9:], u.used)
		binary.LittleEndian.PutUint16(rec[13:], uint16(len(u.dir)))
		binary.LittleEndian.PutUint16(rec[15:], uint16(len(u.spec)))
		copy(rec[17:], u.spec)
		records = append(records, rec)
	}

	return records
}
