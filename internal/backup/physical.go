package backup

import (
	"fmt"
	"strconv"
	"strings"
)

// A physical save set (BACKUP/PHYSICAL, docs/planning/PHASE-202 - image
// and incremental backup.md, subtask 12) holds a disk block by block,
// without regard to its files. After the save set summary in its first
// block comes a physical volume record (type 5), the disk's geometry and
// label, and then logical block records (type 6), each a run of the
// disk's 512-byte blocks from the logical block number its address
// gives, every block of the disk from 0 on in order. A record takes as
// many whole blocks as its save set block has room for: VMS 7.1's
// PHYS.BCK (testdata/inc202's phys.tap, 8192-byte blocks) had 14 in its
// first block, after the summary and the volume record, and 15 in each
// after, 2400 blocks of an RX33 in all.
//
// The physical volume record's body is an attribute list, as the
// summary's is. The types and their meanings were read from PHYS.BCK
// against VMS's listing of it and the RX33 it was saved from: its
// sectors per track (15), tracks per cylinder (2), cylinders (80), total
// blocks (2400), media ID (%X25658021, "RX33" as SHOW DEVICE names the
// type), serial number (0), device name, and label. VMS 7.1 wrote the
// device name as ":" alone, and listed it so ("Device:            :").

// The physical volume record's attribute types.
const (
	AttrPhysSectors     AttributeType = 58 // sectors per track
	AttrPhysTracks      AttributeType = 59 // tracks per cylinder
	AttrPhysCylinders   AttributeType = 60 // cylinders
	AttrPhysTotalBlocks AttributeType = 61 // the disk's logical blocks
	AttrPhysMediaID     AttributeType = 62 // DVI$_MEDIA_ID
	AttrPhysSerial      AttributeType = 63 // the pack serial number
	AttrPhysDevice      AttributeType = 64 // the device name
	AttrPhysLabel       AttributeType = 65 // the volume label, blank-padded to 12
)

// LBNSize is the size of a logical block.
const LBNSize = 512

// PhysicalVolume is a physical volume record: the saved disk's geometry,
// name, and label.
type PhysicalVolume struct {
	Sectors      uint8
	Tracks       uint8
	Cylinders    uint16
	TotalBlocks  uint32
	MediaID      uint32
	SerialNumber uint32
	Device       string
	Label        string // as written: blank-padded to 12

	// List is every attribute as read, in order.
	List []Attribute
}

// LBNRun is a logical block record: the blocks from LBN on.
type LBNRun struct {
	LBN  uint32
	Data []byte
}

// parsePhysicalVolume decodes a physical volume record's body.
func parsePhysicalVolume(body []byte) (PhysicalVolume, error) {
	list, err := attributeList(body)
	p := PhysicalVolume{List: list}

	for _, a := range list {
		n := unsigned(a.Value)

		switch a.Type {
		case AttrPhysSectors:
			p.Sectors = uint8(n)
		case AttrPhysTracks:
			p.Tracks = uint8(n)
		case AttrPhysCylinders:
			p.Cylinders = uint16(n)
		case AttrPhysTotalBlocks:
			p.TotalBlocks = uint32(n)
		case AttrPhysMediaID:
			p.MediaID = uint32(n)
		case AttrPhysSerial:
			p.SerialNumber = uint32(n)
		case AttrPhysDevice:
			p.Device = string(a.Value)
		case AttrPhysLabel:
			p.Label = string(a.Value)
		}
	}

	return p, err
}

// EncodePhysicalVolume is a physical volume record's body: p's attributes
// in the order VMS 7.1 wrote them, the label blank-padded to 12.
func EncodePhysicalVolume(p PhysicalVolume) []byte {
	label := p.Label
	for len(label) < userNameSize {
		label += " "
	}

	a := newAttributeWriter()
	a.byte1(AttrPhysSectors, p.Sectors)
	a.byte1(AttrPhysTracks, p.Tracks)
	a.word(AttrPhysCylinders, p.Cylinders)
	a.long(AttrPhysTotalBlocks, p.TotalBlocks)
	a.long(AttrPhysMediaID, p.MediaID)
	a.long(AttrPhysSerial, p.SerialNumber)
	a.text(AttrPhysDevice, p.Device)
	a.text(AttrPhysLabel, label)

	return a.b
}

// AddPhysicalVolume writes a physical save's volume record, which follows
// the save set summary.
func (w *Writer) AddPhysicalVolume(p PhysicalVolume) error {
	if w.err == nil {
		w.put(RecordPhysVolume, 0, 0, EncodePhysicalVolume(p))
	}

	return w.err
}

// AddBlocks writes a run of a disk's logical blocks, from lbn on: as
// many in each record as its save set block has room for (a whole
// number of blocks; a short last block is padded with zeros).
func (w *Writer) AddBlocks(lbn uint32, data []byte) error {
	if rem := len(data) % LBNSize; rem != 0 {
		data = append(data[:len(data):len(data)], make([]byte, LBNSize-rem)...)
	}

	return w.AddDisk(lbn, uint32(len(data)/LBNSize), func(at, n uint32) ([]byte, error) {
		from := int(at-lbn) * LBNSize

		return data[from : from+int(n)*LBNSize], nil
	})
}

// AddDisk writes count of a disk's logical blocks, from lbn on, as
// AddBlocks does, read records' worth at a time: read gives n blocks
// from at, n*LBNSize bytes. A read's error ends the save set's writing.
func (w *Writer) AddDisk(lbn, count uint32, read func(at, n uint32) ([]byte, error)) error {
	for count > 0 && w.err == nil {
		blocks := uint32(w.room() / LBNSize)
		if blocks == 0 {
			w.endBlock()

			continue
		}

		n := min(blocks, count)

		data, err := read(lbn, n)
		if err == nil && len(data) != int(n)*LBNSize {
			err = fmt.Errorf("backup: %d bytes read of %d blocks", len(data), n)
		}

		if err != nil {
			w.err = err

			break
		}

		w.put(RecordLBN, 0, lbn, data)
		lbn += n
		count -= n
	}

	return w.err
}

// MediaName is the device type a media ID names, as SHOW DEVICE names it:
// %X25658021 is "RX33". The ID packs up to three letters, A as 1, in the
// 5-bit fields at bits 17, 12, and 7, and a number in bits 0 to 6.
func MediaName(id uint32) string {
	var b strings.Builder

	for _, shift := range []uint{17, 12, 7} {
		if c := id >> shift & 0x1F; c >= 1 && c <= 26 {
			b.WriteByte(byte('A' + c - 1))
		}
	}

	if n := id & 0x7F; n != 0 {
		b.WriteString(strconv.Itoa(int(n)))
	}

	return b.String()
}

// PhysicalBlocks is how many of the disk's blocks a physical save set's
// records hold, counted from LBN 0 without a gap: the restore writes
// those.
func (s *SaveSet) PhysicalBlocks() uint32 {
	next := uint32(0)

	for _, r := range s.LBNs {
		if r.LBN != next {
			break
		}

		next += uint32(len(r.Data) / LBNSize)
	}

	return next
}
