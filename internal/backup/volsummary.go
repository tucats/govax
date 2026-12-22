package backup

import (
	"encoding/binary"
	"fmt"
)

// An image save set (BACKUP/IMAGE, docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 7) has a volume summary record (type 2)
// after the save set summary in its first block, one for each volume
// saved, which an image restore initializes the output volume from. Its
// body is an attribute list, as the summary's is. The types and their
// meanings were read from VMS 7.1's image save sets of testdata/inc202
// (FULL.BCK on disk and on the reel FULL01), against the saved volume's
// home block (vax/source.dsk) and VMS's listing of them.

// The volume summary's attribute types.
const (
	AttrVolStructureLevel  AttributeType = 20 // the home block's structure level, %X0201
	AttrVolLabel           AttributeType = 21 // the label, blank-padded to 12
	AttrVolOwnerName       AttributeType = 22 // the owner's name, blank-padded to 12
	AttrVolFormat          AttributeType = 23 // "DECFILE11B  "
	AttrVolOwnerUIC        AttributeType = 25 // the volume's owner
	AttrVolProtection      AttributeType = 26 // the volume protection
	AttrVolFileProtection  AttributeType = 27 // the default file protection
	AttrVolRecordProt      AttributeType = 28 // the default record protection
	AttrVolCharacteristics AttributeType = 29 // the home block's VCH bits
	AttrVolCreated         AttributeType = 30 // when the volume was initialized
	AttrVolWindows         AttributeType = 31 // the window size
	AttrVolAccessCount     AttributeType = 32 // the directory pre-access limit (/ACCESSED)
	AttrVolExtension       AttributeType = 33 // the default extension
	AttrVolClusterSize     AttributeType = 34 // the cluster size
	AttrVolReservedFiles   AttributeType = 35 // the reserved files' count
	AttrVolTotalBlocks     AttributeType = 36 // the volume's blocks
	AttrVolMaxFiles        AttributeType = 39 // the maximum files
	AttrVolHeaders         AttributeType = 40 // the index file's header blocks
	AttrVolSerialNumber    AttributeType = 41 // the pack serial number
	AttrVolIndexBitmapLBN  AttributeType = 67 // the index file bitmap's LBN (unconfirmed)
	AttrVolRetentionMin    AttributeType = 76 // the minimum retention time
	AttrVolRetentionMax    AttributeType = 77 // the maximum retention time
	AttrVolNumber          AttributeType = 88 // the volume's number in its set (unconfirmed)
)

// VolumeSummary is a volume summary record: the saved volume's
// parameters.
type VolumeSummary struct {
	StructureLevel   uint16
	Label            string // as written: blank-padded to 12
	OwnerName        string // as written: blank-padded to 12
	Format           string
	OwnerUIC         uint32 // group in the high word, member in the low
	Protection       uint16 // a bit set denies
	FileProtection   uint16
	RecordProtection uint16
	Characteristics  uint16
	Created          uint64
	Windows          uint8
	AccessCount      uint8
	Extension        uint16
	ClusterSize      uint16
	ReservedFiles    uint16
	TotalBlocks      uint32
	MaxFiles         uint32
	Headers          uint32
	SerialNumber     uint32
	IndexBitmapLBN   uint32
	RetentionMin     uint64
	RetentionMax     uint64
	Number           uint16

	// List is every attribute as read, in order.
	List []Attribute
}

// parseVolumeSummary decodes a volume summary record's body.
func parseVolumeSummary(body []byte) (VolumeSummary, error) {
	list, err := attributeList(body)
	v := VolumeSummary{List: list}

	for _, a := range list {
		n := unsigned(a.Value)

		switch a.Type {
		case AttrVolStructureLevel:
			v.StructureLevel = uint16(n)
		case AttrVolLabel:
			v.Label = string(a.Value)
		case AttrVolOwnerName:
			v.OwnerName = string(a.Value)
		case AttrVolFormat:
			v.Format = string(a.Value)
		case AttrVolOwnerUIC:
			v.OwnerUIC = uint32(n)
		case AttrVolProtection:
			v.Protection = uint16(n)
		case AttrVolFileProtection:
			v.FileProtection = uint16(n)
		case AttrVolRecordProt:
			v.RecordProtection = uint16(n)
		case AttrVolCharacteristics:
			v.Characteristics = uint16(n)
		case AttrVolCreated:
			v.Created = n
		case AttrVolWindows:
			v.Windows = uint8(n)
		case AttrVolAccessCount:
			v.AccessCount = uint8(n)
		case AttrVolExtension:
			v.Extension = uint16(n)
		case AttrVolClusterSize:
			v.ClusterSize = uint16(n)
		case AttrVolReservedFiles:
			v.ReservedFiles = uint16(n)
		case AttrVolTotalBlocks:
			v.TotalBlocks = uint32(n)
		case AttrVolMaxFiles:
			v.MaxFiles = uint32(n)
		case AttrVolHeaders:
			v.Headers = uint32(n)
		case AttrVolSerialNumber:
			v.SerialNumber = uint32(n)
		case AttrVolIndexBitmapLBN:
			v.IndexBitmapLBN = uint32(n)
		case AttrVolRetentionMin:
			v.RetentionMin = n
		case AttrVolRetentionMax:
			v.RetentionMax = n
		case AttrVolNumber:
			v.Number = uint16(n)
		}
	}

	return v, err
}

// EncodeVolumeSummary is a volume summary record's body: v's attributes
// in the order VMS 7.1 wrote them, the label, owner name, and format
// blank-padded to 12.
func EncodeVolumeSummary(v VolumeSummary) []byte {
	pad := func(s string) string {
		for len(s) < userNameSize {
			s += " "
		}

		return s
	}

	a := newAttributeWriter()
	a.word(AttrVolStructureLevel, v.StructureLevel)
	a.text(AttrVolLabel, pad(v.Label))
	a.text(AttrVolOwnerName, pad(v.OwnerName))
	a.text(AttrVolFormat, pad(v.Format))
	a.long(AttrVolOwnerUIC, v.OwnerUIC)
	a.word(AttrVolProtection, v.Protection)
	a.word(AttrVolFileProtection, v.FileProtection)
	a.word(AttrVolRecordProt, v.RecordProtection)
	a.word(AttrVolCharacteristics, v.Characteristics)
	a.quad(AttrVolCreated, v.Created)
	a.byte1(AttrVolWindows, v.Windows)
	a.byte1(AttrVolAccessCount, v.AccessCount)
	a.word(AttrVolExtension, v.Extension)
	a.word(AttrVolClusterSize, v.ClusterSize)
	a.word(AttrVolReservedFiles, v.ReservedFiles)
	a.long(AttrVolTotalBlocks, v.TotalBlocks)
	a.long(AttrVolMaxFiles, v.MaxFiles)
	a.long(AttrVolHeaders, v.Headers)
	a.long(AttrVolSerialNumber, v.SerialNumber)
	a.long(AttrVolIndexBitmapLBN, v.IndexBitmapLBN)
	a.quad(AttrVolRetentionMin, v.RetentionMin)
	a.quad(AttrVolRetentionMax, v.RetentionMax)
	a.word(AttrVolNumber, v.Number)

	return a.b
}

// An image save set has a file ID record (type 7) after its volume
// summary: the sequence number of each header in the volume's index
// file, by file number, so that an image restore gives each file the
// file ID it had. VMS 7.1's (testdata/inc202's FULL.BCK, 144 bytes) was
// two bytes of 1, a word of 1, a word of 1, a word of 61 (the volume's
// header blocks), then 61 words: 1 to 10 for the reserved files, whose
// file IDs are (n,n), 1 for each of files 11 to 25, and 0 for the
// headers never used. The first byte is taken for the relative volume
// number and the word before the count for the first file number the
// record gives; neither, nor the rest of the prefix, nor how a table
// too large for one block is divided, is confirmed.

// fileIDPrefix is the size of a file ID record's fields before its
// sequence numbers.
const fileIDPrefix = 8

// FileIDTable is a file ID record: the sequence numbers of the headers
// from file number First on, on relative volume RVN.
type FileIDTable struct {
	RVN       uint8
	First     uint16
	Sequences []uint16
}

// EncodeFileIDs is a file ID record's body.
func EncodeFileIDs(t FileIDTable) []byte {
	le := binary.LittleEndian

	b := []byte{t.RVN, 1}
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, t.First)
	b = le.AppendUint16(b, uint16(len(t.Sequences)))

	for _, seq := range t.Sequences {
		b = le.AppendUint16(b, seq)
	}

	return b
}

// parseFileIDs decodes a file ID record's body. Its count is held to
// the record's size.
func parseFileIDs(body []byte) (FileIDTable, error) {
	le := binary.LittleEndian

	if len(body) < fileIDPrefix {
		return FileIDTable{}, fmt.Errorf("backup: a file ID record of %d bytes", len(body))
	}

	t := FileIDTable{RVN: body[0], First: le.Uint16(body[4:])}
	n := min(int(le.Uint16(body[6:])), (len(body)-fileIDPrefix)/2)

	for i := range n {
		t.Sequences = append(t.Sequences, le.Uint16(body[fileIDPrefix+2*i:]))
	}

	return t, nil
}

// AddVolume writes an image save's volume summary record, which follows
// the save set summary.
func (w *Writer) AddVolume(v VolumeSummary) error {
	if w.err == nil {
		w.put(RecordVolume, 0, 0, EncodeVolumeSummary(v))
	}

	return w.err
}

// AddFileIDs writes an image save's file ID records, after its volume
// summary: t in one record, or in as many as a block's room needs, each
// holding a whole number of 8 sequence numbers (unconfirmed).
func (w *Writer) AddFileIDs(t FileIDTable) error {
	per := max((w.blockSize-HeaderSize-2*RecordHeaderSize-fileIDPrefix)/2&^7, 8)
	seqs := t.Sequences

	for w.err == nil {
		n := min(len(seqs), per)
		w.put(RecordFileID, 0, 0, EncodeFileIDs(FileIDTable{RVN: t.RVN, First: t.First, Sequences: seqs[:n]}))

		seqs = seqs[n:]
		t.First += uint16(n)

		if len(seqs) == 0 {
			break
		}
	}

	return w.err
}
