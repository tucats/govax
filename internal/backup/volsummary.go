package backup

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
