package section

import (
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// ErrEncode is the error that every refusal of the writer wraps: a section
// that the format cannot hold.
var ErrEncode = errors.New("message section cannot be written")

// Bytes writes the section as the VMS Message utility writes it
// (MESSAGE-FORMAT.md, section 2). The messages and the facilities need not
// be in order: Bytes sorts copies of them.
//
// It is an error (ErrEncode) for two messages to have one code, for two
// facilities to have one number, or for a name or a text to be longer than
// its count byte allows.
func (s *Section) Bytes() ([]byte, error) {
	messages := append([]Message(nil), s.Messages...)
	sort.SliceStable(messages, func(i, j int) bool { return messages[i].Code < messages[j].Code })

	facilities := append([]Facility(nil), s.Facilities...)
	sort.SliceStable(facilities, func(i, j int) bool { return facilities[i].Number < facilities[j].Number })

	if err := check(messages, facilities); err != nil {
		return nil, err
	}

	// The index comes first in the section, but its entries hold the
	// offsets of what follows it. So the layout is worked out before any
	// byte is written: the index blocks' offsets, then each record's.
	levels := indexLevels(len(messages))

	offset := uint32(HeaderSize)

	for _, level := range levels {
		for i := range level {
			level[i].offset = offset
			offset += indexHeader + entrySize*uint32(level[i].count)
		}
	}

	firstRecord := offset

	recordOffsets := make([]uint32, len(messages))
	for i, m := range messages {
		recordOffsets[i] = offset
		offset += recordSize(m)
	}

	facilityTable := offset

	facilitySize := 0
	for _, f := range facilities {
		facilitySize += 2 + 1 + len(f.Name)
	}

	if facilitySize > 0xFFFF {
		return nil, fmt.Errorf("%w: the facility table is %d bytes", ErrEncode, facilitySize)
	}

	size := uint64(facilityTable) + 2 + uint64(facilitySize)
	if size > 0xFFFFFFFF {
		return nil, fmt.Errorf("%w: the section is %d bytes", ErrEncode, size)
	}

	b := make([]byte, size)
	le := binary.LittleEndian

	// The header. Bytes that are left alone are zero.
	b[0] = KindMessages
	le.PutUint16(b[2:], Mark)
	le.PutUint32(b[4:], uint32(size))
	le.PutUint32(b[8:], HeaderSize)
	le.PutUint32(b[12:], facilityTable)
	le.PutUint32(b[16:], firstRecord)

	// The index. The last level's blocks are the leaves, whose entries
	// name records. An entry of a higher block names a block of the level
	// below, with the last code that the lower block reaches and its
	// offset made odd.
	leaves := len(levels) - 1

	for n, level := range levels {
		for _, blk := range level {
			at := blk.offset
			le.PutUint16(b[at:], uint16(indexHeader+entrySize*blk.count))
			le.PutUint16(b[at+2:], indexMark)

			for e := 0; e < blk.count; e++ {
				entry := at + indexHeader + entrySize*uint32(e)

				if n == leaves {
					le.PutUint32(b[entry:], messages[blk.first+e].Code)
					le.PutUint32(b[entry+4:], recordOffsets[blk.first+e])

					continue
				}

				child := levels[n+1][blk.first+e]
				le.PutUint32(b[entry:], messages[child.lastMessage].Code)
				le.PutUint32(b[entry+4:], child.offset+1)
			}
		}
	}

	// The records.
	for i, m := range messages {
		r := b[recordOffsets[i]:]
		le.PutUint16(r, uint16(recordSize(m)))
		r[5] = m.FAOCount
		r[6] = m.UserValue

		r[recordHeader] = byte(len(m.Name))
		copy(r[recordHeader+1:], m.Name)

		// A text of 256 bytes gets a count byte of 0, as VMS writes it:
		// the conversion to a byte drops the ninth bit.
		t := r[recordHeader+1+len(m.Name):]
		t[0] = byte(len(m.Text))
		copy(t[1:], m.Text)
	}

	// The facility table.
	t := b[facilityTable:]
	le.PutUint16(t, uint16(facilitySize))
	t = t[2:]

	for _, f := range facilities {
		le.PutUint16(t, f.Number)
		t[2] = byte(len(f.Name))
		copy(t[3:], f.Name)
		t = t[3+len(f.Name):]
	}

	return b, nil
}

// check refuses what the format cannot hold. Both slices are sorted.
func check(messages []Message, facilities []Facility) error {
	for i, m := range messages {
		if i > 0 && messages[i-1].Code == m.Code {
			return fmt.Errorf("%w: two messages have the code %08X", ErrEncode, m.Code)
		}

		if len(m.Name) > 255 {
			return fmt.Errorf("%w: the name of %08X is %d bytes", ErrEncode, m.Code, len(m.Name))
		}

		if len(m.Text) > MaxText {
			return fmt.Errorf("%w: the text of %08X is %d bytes", ErrEncode, m.Code, len(m.Text))
		}
	}

	for i, f := range facilities {
		if i > 0 && facilities[i-1].Number == f.Number {
			return fmt.Errorf("%w: two facilities have the number %d", ErrEncode, f.Number)
		}

		if len(f.Name) > 255 {
			return fmt.Errorf("%w: the name of facility %d is %d bytes", ErrEncode, f.Number, len(f.Name))
		}
	}

	return nil
}

// recordSize is the size in bytes of a message's record: the header, the two
// counted strings, and a byte of padding when that sum is odd.
func recordSize(m Message) uint32 {
	n := uint32(recordHeader + 1 + len(m.Name) + 1 + len(m.Text))

	return n + n&1
}

// indexBlock is one block of the index while the layout is worked out.
type indexBlock struct {
	// first is the position of the block's first entry in what the block
	// lists: the messages for a leaf, the blocks of the level below for
	// any other. count is how many it lists.
	first, count int

	// lastMessage is the position of the last message that the block
	// reaches, whose code the entry that names this block carries.
	lastMessage int

	// offset is the block's place in the section.
	offset uint32
}

// indexLevels divides n messages into index blocks of IndexEntries entries
// at most. The result is the levels from the root down: the first level is
// one block, and the last level is the leaves.
//
// Sixty-three messages or fewer make one block, which is both. More make a
// root over leaves. More than 63 leaves make a third level, which VMS's own
// output was not seen to need (the format document marks it unconfirmed).
func indexLevels(n int) [][]indexBlock {
	// The leaves, each listing a run of messages. A section with no
	// messages still has one block, with no entries.
	level := []indexBlock{}

	for first := 0; first < n; first += IndexEntries {
		count := min(IndexEntries, n-first)
		level = append(level, indexBlock{first: first, count: count, lastMessage: first + count - 1})
	}

	if len(level) == 0 {
		level = append(level, indexBlock{})
	}

	levels := [][]indexBlock{level}

	// While a level has more than one block, put a level above it whose
	// blocks each list a run of this level's blocks.
	for len(level) > 1 {
		var above []indexBlock

		for first := 0; first < len(level); first += IndexEntries {
			count := min(IndexEntries, len(level)-first)
			above = append(above, indexBlock{
				first:       first,
				count:       count,
				lastMessage: level[first+count-1].lastMessage,
			})
		}

		// Prepend, so that the root ends up first.
		levels = append([][]indexBlock{above}, levels...)
		level = above
	}

	return levels
}
