package rms

import (
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// RecordAttribute is one field of a file's record attributes, the FAT$
// area of its header that RMS reads to know how the file's bytes make
// records: SET FILE/ATTRIBUTES' keywords name them (the DCL Dictionary's
// table; docs/planning/PHASE-196 - save sets from elsewhere.md).
type RecordAttribute int

// The record attributes SET FILE/ATTRIBUTES changes, each with its
// keyword and its field in the header.
const (
	RecAttrBucketSize       RecordAttribute = iota // BKS, FAT$B_BKTSIZE
	RecAttrDefaultExtend                           // DEQ, FAT$W_DEFEXT
	RecAttrEndOfFileBlock                          // EBK, FAT$L_EFBLK
	RecAttrFirstFreeByte                           // FFB, FAT$W_FFBYTE
	RecAttrVFCSize                                 // FSZ, FAT$B_VFCSIZE
	RecAttrGlobalBuffers                           // GBC, FAT$W_GBC
	RecAttrHighestBlock                            // HBK, FAT$L_HIBLK
	RecAttrRecordSize                              // LRL, FAT$W_RSIZE
	RecAttrMaxRecordSize                           // MRS, FAT$W_MAXREC
	RecAttrOrganization                            // ORG, FAT$V_FILEORG: 0 sequential, 1 relative, 2 indexed
	RecAttrRecordAttributes                        // RAT, FAT$B_RATTRIB
	RecAttrRecordFormat                            // RFM, FAT$V_RTYPE: FAB$C_UDF 0 to FAB$C_STMCR 6
	RecAttrVersionLimit                            // VRS, FAT$W_VERSIONS
)

// recAttrSetters write one field each. The record format and the
// organization share a byte, FAT$B_RTYPE: each keeps the other's half,
// so the order they're written in doesn't matter. A value is the
// field's own size; the caller has checked that it fits.
var recAttrSetters = map[RecordAttribute]func(*ondisk.RecAttr, uint32){
	RecAttrBucketSize:     func(ra *ondisk.RecAttr, v uint32) { ra.BucketSize = uint8(v) },
	RecAttrDefaultExtend:  func(ra *ondisk.RecAttr, v uint32) { ra.DefaultExtend = uint16(v) },
	RecAttrEndOfFileBlock: func(ra *ondisk.RecAttr, v uint32) { ra.EndOfFileBlock = v },
	RecAttrFirstFreeByte:  func(ra *ondisk.RecAttr, v uint32) { ra.FirstFreeByte = uint16(v) },
	RecAttrVFCSize:        func(ra *ondisk.RecAttr, v uint32) { ra.VfcSize = uint8(v) },
	RecAttrGlobalBuffers:  func(ra *ondisk.RecAttr, v uint32) { ra.GlobalBufferCount = uint16(v) },
	RecAttrHighestBlock:   func(ra *ondisk.RecAttr, v uint32) { ra.HighestBlock = v },
	RecAttrRecordSize:     func(ra *ondisk.RecAttr, v uint32) { ra.RecordSize = uint16(v) },
	RecAttrMaxRecordSize:  func(ra *ondisk.RecAttr, v uint32) { ra.MaxRecordSize = uint16(v) },
	RecAttrOrganization: func(ra *ondisk.RecAttr, v uint32) {
		ra.Format = ra.Format.Record() | ondisk.RecordFormat(v&0x0F)<<4
	},
	RecAttrRecordAttributes: func(ra *ondisk.RecAttr, v uint32) { ra.Attributes = uint8(v) },
	RecAttrRecordFormat: func(ra *ondisk.RecAttr, v uint32) {
		ra.Format = ra.Format&0xF0 | ondisk.RecordFormat(v&0x0F)
	},
	RecAttrVersionLimit: func(ra *ondisk.RecAttr, v uint32) { ra.VersionLimit = uint16(v) },
}

// SetRecordAttributes writes values into the file's record attributes,
// each field to its value, as given: SET FILE/ATTRIBUTES, a tool for
// repairing a file, checks nothing about how they go together. The
// highest block (HBK) is the one field it can't change: the allocation
// is what the header's map gives, and ods2's UpdateHeader keeps it, as
// VMS's file system keeps it from a program's write of the attributes
// (unconfirmed for SET FILE/ATTRIBUTES=HBK). It's a
// change to the file, so the protection must give write access, as
// SetEraseOnDelete's does (unconfirmed: the probe ran as SYSTEM).
func (o *SecurityObject) SetRecordAttributes(values map[RecordAttribute]uint32) error {
	if !o.writable || !unchecked(o.creds) && !may(o.creds, o.vol, &o.file.Header, security.Write) {
		return ErrNoPrivilege
	}

	return volume.UpdateHeader(o.file, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		for field, v := range values {
			if set := recAttrSetters[field]; set != nil {
				set(&h.RecordAttributes, v)
			}
		}
	})
}
