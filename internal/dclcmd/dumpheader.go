package dclcmd

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
)

// DUMP/HEADER and /FILE_HEADER (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 17): a file header interpreted, as VMS
// 7.1's DUMP showed BIG.DAT's (testdata/inc202's V01), after the dump's
// heading:
//
//	                             File Header
//
//	Header area
//	    Identification area offset:           40
//	    ...
//	Identification area
//	    File name:                            BIG.DAT;1   (86 columns)
//	    ...
//	Map area
//	    Retrieval pointers
//	        Count:         60        LBN:         98
//
//	Checksum:                                 557
//
// Each value starts in column 43, after its name. "Highest block
// written" is the high-water mark less one. The offsets are the
// header's own, in words; the name is the identification area's 20
// characters and its 66 more, as stored, blank-padded. With
// /BLOCKS=COUNT:0 the header is all; otherwise the blocks follow it.
// /FILE_HEADER shows each block that is a valid file header (its
// checksum right, structure level 2) in the same form after the block's
// title, as DUMP/FILE_HEADER of INDEXF.SYS does.
//
// Unconfirmed, the probe having shown one sequential file without an
// ACL: the words for the other record types, attributes, and file
// characteristics; the access control list's place and form (after the
// map area, an ACE a line); the journal flags' names; an extension
// header (govax shows the primary header alone); and /NOFORMATTED (the
// header's 512 bytes in hexadecimal, as a block is shown).

// headerValueColumn is the column, from 0, that a header field's value
// starts in.
const headerValueColumn = 42

// headerNameColumns is how many columns the identification area's name
// takes: its 20 characters and its extension's 66.
const headerNameColumns = 86

// noneSpecified is how DUMP shows a field with nothing in it.
const noneSpecified = "<none specified>"

// dumpHeader shows header, a file header's 512 bytes, interpreted, or in
// hexadecimal when raw is true.
func (c *Context) dumpHeader(header []byte, raw bool, p *dumpPager) {
	if raw {
		p.item("File header", header)

		return
	}

	h, err := ondisk.DecodeFileHeader(header)
	if err != nil {
		p.item("File header", header)

		return
	}

	field := func(indent int, name, value string) {
		p.line(fmt.Sprintf("%-*s%s", headerValueColumn, strings.Repeat(" ", indent)+name, value))
	}

	ra := h.RecordAttributes

	p.line("")
	p.line("                             File Header")
	p.line("")
	p.line("Header area")
	field(4, "Identification area offset:", fmt.Sprint(h.IdentOffset))
	field(4, "Map area offset:", fmt.Sprint(h.MapOffset))
	field(4, "Access control area offset:", fmt.Sprint(h.AclOffset))
	field(4, "Reserved area offset:", fmt.Sprint(h.EndOffset))
	field(4, "Extension segment number:", fmt.Sprint(h.SegmentNumber))
	field(4, "Structure level and version:", fmt.Sprintf("%d, %d", h.StructureLevel>>8, h.StructureLevel&0xFF))
	field(4, "File identification:", h.Fid.String())
	field(4, "Extension file identification:", h.ExtensionFid.String())
	p.line("    VAX-11 RMS attributes")
	field(8, "Record type:", recordTypeName(ra.Format.Record()))
	field(8, "File organization:", organizationName(ra.Format.Organization()))
	field(8, "Record attributes:", flagNames(uint32(ra.Attributes), recordAttributeNames))
	field(8, "Record size:", fmt.Sprint(ra.RecordSize))
	field(8, "Highest block:", fmt.Sprint(ra.HighestBlock))
	field(8, "End of file block:", fmt.Sprint(ra.EndOfFileBlock))
	field(8, "End of file byte:", fmt.Sprint(ra.FirstFreeByte))
	field(8, "Bucket size:", fmt.Sprint(ra.BucketSize))
	field(8, "Fixed control area size:", fmt.Sprint(ra.VfcSize))
	field(8, "Maximum record size:", fmt.Sprint(ra.MaxRecordSize))
	field(8, "Default extension size:", fmt.Sprint(ra.DefaultExtend))
	field(8, "Global buffer count:", fmt.Sprint(ra.GlobalBufferCount))
	field(8, "Directory version limit:", fmt.Sprint(ra.VersionLimit))
	field(4, "File characteristics:", flagNames(h.FileCharacteristics, fileCharacteristicNames))
	field(4, "Map area words in use:", fmt.Sprint(h.MapWordsInUse))
	field(4, "Access mode:", fmt.Sprint(h.AccessMode))
	field(4, "File owner UIC:", fmt.Sprintf("[%o,%o]", h.Owner.Group, h.Owner.Member))
	field(4, "File protection:", headerProtection(h.FileProtection))
	field(4, "Back link file identification:", h.Backlink.String())
	field(4, "Journal control flags:", flagNames(uint32(h.Journaling), journalFlagNames))
	field(4, "Active recovery units:", recoveryUnits(h.RecoveryUnitActive))
	field(4, "Highest block written:", fmt.Sprint(highestWritten(h.HighWaterMark)))

	if id, err := h.Ident(); err == nil {
		name := fmt.Sprintf("%-*s", headerNameColumns, id.Filename+id.FilenameExtension)

		p.line("")
		p.line("Identification area")
		field(4, "File name:", name)
		field(4, "Revision number:", fmt.Sprint(id.Revision))
		field(4, "Creation date:", headerDate(id.CreationDate))
		field(4, "Revision date:", headerDate(id.RevisionDate))
		field(4, "Expiration date:", headerDate(id.ExpirationDate))
		field(4, "Backup date:", headerDate(id.BackupDate))
	}

	p.line("")
	p.line("Map area")
	p.line("    Retrieval pointers")

	if extents, err := h.RetrievalPointers(); err == nil {
		for _, e := range extents {
			p.line(fmt.Sprintf("        Count:%11d        LBN:%11d", e.Count, e.StartLBN))
		}
	}

	if acl, err := h.ACL(); err == nil && len(acl) > 0 {
		p.line("")
		p.line("Access control list")

		for _, ace := range security.SplitACL(acl) {
			p.line("    " + security.FormatACE(ace, rightsNames{c}, nil))
		}
	}

	p.line("")
	field(0, "Checksum:", fmt.Sprint(h.Checksum))
}

// validHeader reports whether block is a valid file header: its
// checksum right and its structure level 2.
func validHeader(block []byte) bool {
	if len(block) != ondisk.FileHeaderSize {
		return false
	}

	sum, err := ondisk.Checksum(block)
	if err != nil || sum != binary.LittleEndian.Uint16(block[ondisk.FileHeaderSize-2:]) {
		return false
	}

	h, err := ondisk.DecodeFileHeader(block)

	return err == nil && h.StructureLevel>>8 == 2
}

// headerDate is a header's date, or noneSpecified for none.
func headerDate(t vmstime.VMSTime) string {
	if t == 0 {
		return noneSpecified
	}

	text, _ := corevms.FormatTime(uint64(t), false)

	return text
}

// headerProtection is a header's protection as DUMP shows it:
// "S:RWED, O:RWED, G:RE, W:".
func headerProtection(mask uint16) string {
	p := security.Protection(mask)

	parts := make([]string, 0, 4)

	for c, label := range []string{"S", "O", "G", "W"} {
		parts = append(parts, label+":"+p.Allows(security.Category(c)).String())
	}

	return strings.Join(parts, ", ")
}

// highestWritten is the highest block written that a header's
// high-water mark gives: the header keeps the block after it, and DUMP
// shows the block itself (VMS 7.1 showed 60 for BIG.DAT's 61,
// testdata/inc202's V01 and its source.dsk).
func highestWritten(mark uint32) uint32 {
	if mark == 0 {
		return 0
	}

	return mark - 1
}

// recoveryUnits is the active recovery units' count: None for 0.
func recoveryUnits(n uint8) string {
	if n == 0 {
		return "None"
	}

	return fmt.Sprint(n)
}

// recordTypeName is a record format's name in a header dump.
func recordTypeName(f ondisk.RecordFormat) string {
	switch f {
	case ondisk.RecordFormatUndefined:
		return "Undefined"
	case ondisk.RecordFormatFixed:
		return "Fixed"
	case ondisk.RecordFormatVariable:
		return "Variable"
	case ondisk.RecordFormatVFC:
		return "Variable with fixed control"
	case ondisk.RecordFormatStreamCRLF:
		return "Stream"
	case ondisk.RecordFormatStreamLF:
		return "Stream_LF"
	case ondisk.RecordFormatStreamCR:
		return "Stream_CR"
	}

	return fmt.Sprintf("Unknown (%d)", uint8(f))
}

// organizationName is a file organization's name in a header dump.
func organizationName(o ondisk.Organization) string {
	switch o {
	case ondisk.OrganizationSequential:
		return "Sequential"
	case ondisk.OrganizationRelative:
		return "Relative"
	case ondisk.OrganizationIndexed:
		return "Indexed"
	case ondisk.OrganizationDirect:
		return "Direct"
	}

	return fmt.Sprintf("Unknown (%d)", uint8(o)>>4)
}

// headerFlag is one bit of a header's flags and its name.
type headerFlag struct {
	bit  uint32
	name string
}

// recordAttributeNames are the record attributes' names (FAT$B_RATTRIB).
var recordAttributeNames = []headerFlag{
	{uint32(ondisk.AttrFortranCC), "Fortran carriage control"},
	{uint32(ondisk.AttrImpliedCC), "Implied carriage control"},
	{uint32(ondisk.AttrPrintCC), "Print carriage control"},
	{uint32(ondisk.AttrNoSpan), "Non-spanned"},
	{uint32(ondisk.AttrMsbRcw), "MSB record length"},
}

// fileCharacteristicNames are the file characteristics' names
// (FH2$L_FILECHAR), in the order of their bits.
var fileCharacteristicNames = []headerFlag{
	{0x1, "Was contiguous"},
	{ondisk.FchNoBackup, "No backup"},
	{0x4, "Write-back cached"},
	{0x8, "Read check"},
	{0x10, "Write check"},
	{ondisk.FchContigB, "Contiguous best try"},
	{ondisk.FchLocked, "Locked"},
	{ondisk.FchContig, "Contiguous"},
	{0x800, "Bad ACL"},
	{0x1000, "Spool file"},
	{ondisk.FchDirectory, "Directory file"},
	{0x4000, "Bad block"},
	{ondisk.FchMarkDel, "Marked for delete"},
	{0x10000, "No charge"},
	{ondisk.FchErase, "Erase on delete"},
}

// journalFlagNames are the journal control flags' names (FH2$B_JOURNAL).
var journalFlagNames = []headerFlag{
	{0x01, "Only RU"},
	{0x02, "RU journal"},
	{0x04, "BI journal"},
	{0x08, "AI journal"},
	{0x10, "AT journal"},
	{0x20, "Never RU"},
	{0x40, "Journal file"},
}

// flagNames are the names of value's flags, by names, "," and a blank
// between them; noneSpecified for none, and a bit with no name in
// hexadecimal.
func flagNames(value uint32, names []headerFlag) string {
	var parts []string

	for _, f := range names {
		if value&f.bit != 0 {
			parts = append(parts, f.name)
			value &^= f.bit
		}
	}

	if value != 0 {
		parts = append(parts, fmt.Sprintf("%%X%X", value))
	}

	if len(parts) == 0 {
		return noneSpecified
	}

	return strings.Join(parts, ", ")
}
