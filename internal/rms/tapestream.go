package rms

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/tucats/ods2/ondisk"
)

// A tape file's records (Phase 200, Decision 1).
//
// A labeled tape holds a file as blocks between its header and trailer
// labels (tapeacp.go). RMS cuts those blocks into records, and packs
// records into blocks, by the file's record format, as testdata/tp197's
// files.tap shows VMS 7.1 wrote them:
//
//   - Variable-length records are ANSI's D format: each record has a
//     4-digit decimal count in front of it, the count included in itself
//     (a 50-byte record is written "0054" and its 50 bytes). A record
//     that doesn't fit what is left of a block starts the next one, and
//     each block is padded with circumflexes (^) to the full block size,
//     the last one too. VFC records are D records whose data starts with
//     the fixed control area.
//   - Stream records (Stream, Stream_LF, Stream_CR) are D records too,
//     each with its terminator kept in it: files.tap's TP197T.TXT, a
//     Stream_LF file, holds "0064TP197T.TXT ... (README.md).\n".
//   - Fixed-length records are packed one after another, as many whole
//     records as fit in a block; a block a record doesn't fit is padded
//     to the block size, and the last block is short, not padded:
//     TPVAL.EXE's six 512-byte records are blocks of 2048 and 1024 bytes,
//     and a program's FIX.DAT, 25 records of 100 bytes, blocks of 2048
//     (20 records and 48 bytes of padding) and 500 (testdata/rms200's
//     rms.tap, where the 48 bytes are counted; the padding's character
//     isn't seen, and is taken to be the circumflex D records use).
//   - Undefined records are packed the same way (TP197B.BIN's four
//     512-byte pieces are one 2048-byte block), each block padded with
//     zeros, the last one too, and a block read back is one record (COPY
//     of TP197B.BIN back from the tape gave "longest 2048 bytes").

// The bytes of a D record and of padding.
const (
	// tapeCountSize is the size of a D record's count.
	tapeCountSize = 4

	// tapeMaxCount is the largest count four digits hold: a record of
	// 9,995 bytes, the File Applications guide's largest (1.3.1.6).
	tapeMaxCount = 9999

	// tapePad is the circumflex that fills a block after its last
	// record, and that starts a count field where no record follows.
	tapePad = '^'

	// tapeReadSize is the most a block read asks for: a block no larger
	// than the largest FAB$W_BLS (65,535) is read whole.
	tapeReadSize = 65536
)

// Errors of a tape file's records.
var (
	// ErrTapeRecordSize is a record that the file's blocks can't hold: a
	// variable one longer than a block less its count (or 9,995 bytes), a
	// fixed one not the file's record size, or a fixed record size larger
	// than a block. RMS$_RSZ.
	ErrTapeRecordSize = errors.New("rms: invalid record size for the tape file")

	// ErrTapeBadRecord is a block whose D records don't parse: a count
	// that isn't four digits, smaller than itself, or past the end of the
	// block. RMS$_RER.
	ErrTapeBadRecord = errors.New("rms: a tape block's records aren't valid")
)

// tapeBlocks is where a TapeStream reads and writes its blocks: a
// TapeFile, or a test's list of blocks.
type tapeBlocks interface {
	Read(size int) (TapeResult, error)
	Write(data []byte) (TapeResult, error)
}

// TapeStream reads and writes a tape file's records, cutting the file's
// blocks into records and packing records into blocks by its record
// format. A stream either reads or writes: Get reads from the blocks
// the file gives, Put writes to them, and Flush writes the block Put
// was filling, which must be done before the file is closed.
type TapeStream struct {
	blocks tapeBlocks

	// format is the file's record format, size its record size (a fixed
	// record's, else 0), and blockSize its blocks' size.
	format    ondisk.RecordFormat
	size      int
	blockSize int

	// block is the block Get is cutting into records, and at the offset
	// in it of the next record.
	block []byte
	at    int

	// out is the block Put is filling.
	out []byte

	// buffer is the last undefined block written, whose bytes past the
	// records of the next fill it out: RMS writes an undefined file's
	// blocks from one buffer, zeros at first (VMS 7.1's UDF.DAT, whose
	// second block's 605 bytes were followed by the first block's bytes
	// from 605 on, testdata/rms200's rms.tap).
	buffer []byte

	// records counts the records Get returned or Put wrote.
	records int
}

// Stream is a TapeStream over f's blocks, by the record attributes and
// block size its labels give (TapeFile.Attributes).
func (f *TapeFile) Stream() (*TapeStream, error) {
	a := f.Attributes()

	// A file made with record attributes is written by them, though its
	// labels have only HDR2's: VMS 7.1 wrote T.TXT, a Stream_LF file, to
	// a tape mounted /NOHDR3 as D records that kept their line feeds
	// (testdata/rms200's B02).
	fat := a.RecordAttributes
	if f.given != nil {
		fat = *f.given
	}

	return newTapeStream(f, fat, int(a.BlockSize))
}

// newTapeStream is a TapeStream over blocks, for a file whose record
// attributes are fat ($FATDEF's layout) in blocks of blockSize bytes.
func newTapeStream(blocks tapeBlocks, fat [32]byte, blockSize int) (*TapeStream, error) {
	if blockSize <= 0 {
		return nil, fmt.Errorf("rms: tape block size %d", blockSize)
	}

	s := &TapeStream{
		blocks:    blocks,
		format:    ondisk.RecordFormat(fat[0] & 0x0F),
		blockSize: blockSize,
	}

	if s.format == ondisk.RecordFormatFixed {
		s.size = int(binary.LittleEndian.Uint16(fat[2:]))
		if s.size == 0 || s.size > blockSize {
			return nil, ErrTapeRecordSize
		}
	}

	return s, nil
}

// Format is the stream's record format.
func (s *TapeStream) Format() ondisk.RecordFormat { return s.format }

// BlockSize is the size of the stream's blocks.
func (s *TapeStream) BlockSize() int { return s.blockSize }

// Records is the number of records Get has returned or Put written.
func (s *TapeStream) Records() int { return s.records }

// MaxRecord is the largest record Put takes: a fixed record's size, a
// block for undefined records, else a block less a D record's count (at
// most 9,995 bytes), less the terminator for a stream format (the
// RMS manual's FAB$W_MRS: on tape, 0 is "the block size minus 4").
func (s *TapeStream) MaxRecord() int {
	switch s.format {
	case ondisk.RecordFormatFixed:
		return s.size
	case ondisk.RecordFormatUndefined:
		return s.blockSize
	}

	n := min(s.blockSize, tapeMaxCount) - tapeCountSize

	return n - len(s.terminator())
}

// terminator is what ends each record of a stream format on the tape.
func (s *TapeStream) terminator() []byte {
	switch s.format {
	case ondisk.RecordFormatStreamLF:
		return []byte{'\n'}
	case ondisk.RecordFormatStreamCR:
		return []byte{'\r'}
	case ondisk.RecordFormatStreamCRLF:
		return []byte{'\r', '\n'}
	}

	return nil
}

// dFormat reports whether the stream's records are D records.
func (s *TapeStream) dFormat() bool {
	switch s.format {
	case ondisk.RecordFormatFixed, ondisk.RecordFormatUndefined:
		return false
	}

	return true
}

// Get returns the file's next record, ErrACPEndOfFile after the last.
// A stream format's record comes without its terminator. The record is
// the stream's own until the next Get.
func (s *TapeStream) Get() ([]byte, error) {
	for {
		if rec, ok, err := s.next(); err != nil || ok {
			if ok {
				s.records++
			}

			return rec, err
		}

		r, err := s.blocks.Read(tapeReadSize)
		if err != nil {
			return nil, err
		}

		if r.Outcome != TapeOK {
			return nil, tapeFailure(r, nil)
		}

		s.block, s.at = r.Data, 0
	}
}

// next cuts the next record from the block Get is reading, false when
// the block has no more.
func (s *TapeStream) next() ([]byte, bool, error) {
	rest := s.block[s.at:]

	switch {
	case len(rest) == 0:
		return nil, false, nil
	case s.format == ondisk.RecordFormatUndefined:
		s.at = len(s.block)

		return rest, true, nil
	case s.format == ondisk.RecordFormatFixed:
		// What is left that is shorter than a record is padding, which
		// ANSI lets a fixed block end with.
		if len(rest) < s.size {
			s.at = len(s.block)

			return nil, false, nil
		}

		s.at += s.size

		return rest[:s.size], true, nil
	}

	// A D record, or the padding that ends the block's records.
	if len(rest) < tapeCountSize || rest[0] == tapePad {
		s.at = len(s.block)

		return nil, false, nil
	}

	count := 0

	for _, c := range rest[:tapeCountSize] {
		if c < '0' || c > '9' {
			return nil, false, ErrTapeBadRecord
		}

		count = count*10 + int(c-'0')
	}

	if count < tapeCountSize || count > len(rest) {
		return nil, false, ErrTapeBadRecord
	}

	s.at += count
	rec := rest[tapeCountSize:count]

	if t := s.terminator(); len(t) > 0 {
		rec = bytes.TrimSuffix(rec, t)
	}

	return rec, true, nil
}

// Put writes rec as the file's next record: a stream format's
// terminator added, a D record's count in front of it, the block
// written when the next record won't fit in it.
func (s *TapeStream) Put(rec []byte) error {
	switch s.format {
	case ondisk.RecordFormatFixed:
		if len(rec) != s.size {
			return ErrTapeRecordSize
		}

		return s.pack(rec)
	case ondisk.RecordFormatUndefined:
		if len(rec) > s.blockSize {
			return ErrTapeRecordSize
		}

		return s.pack(rec)
	}

	if len(rec) > s.MaxRecord() {
		return ErrTapeRecordSize
	}

	t := s.terminator()
	count := tapeCountSize + len(rec) + len(t)

	if len(s.out)+count > s.blockSize {
		if err := s.Flush(); err != nil {
			return err
		}
	}

	s.out = fmt.Appendf(s.out, "%04d", count)
	s.out = append(s.out, rec...)
	s.out = append(s.out, t...)
	s.records++

	return nil
}

// pack adds rec, a fixed or undefined record, to the block Put is
// filling, writing each block as it fills.
//
// A write that must wait for the next volume of a set (a
// *TapeVolumeNeeded, tapeset.go) leaves its block to be written first by
// the stream's next Put or Flush, which return the need, having done
// nothing, until the volume is there: the record that filled the block
// has been taken, and Put called again after the switch doesn't take it
// twice.
func (s *TapeStream) pack(rec []byte) error {
	if err := s.drain(); err != nil {
		return err
	}

	// A record never straddles blocks: a block holds as many whole
	// records as fit, the rest of it padding (a program's UDF.DAT, four
	// records of 600 bytes and one of 5, was blocks of 1800 bytes and 248
	// zeros, then 605 bytes and zeros, testdata/rms200's rms.tap). Flush
	// pads an undefined block; a fixed one is padded here, since the last
	// is left short.
	if len(s.out) > 0 && len(s.out)+len(rec) > s.blockSize {
		if s.format == ondisk.RecordFormatFixed {
			for len(s.out) < s.blockSize {
				s.out = append(s.out, tapePad)
			}
		}

		if err := s.Flush(); err != nil {
			return err
		}
	}

	s.records++
	s.out = append(s.out, rec...)

	if err := s.drain(); err != nil && AsTapeVolumeNeeded(err) == nil {
		return err
	}

	return nil
}

// drain writes the whole blocks the block being filled holds, an
// undefined one's bytes kept as its buffer.
func (s *TapeStream) drain() error {
	for len(s.out) >= s.blockSize {
		if s.format == ondisk.RecordFormatUndefined {
			s.buffer = append(s.buffer[:0], s.out[:s.blockSize]...)
		}

		if err := s.write(s.out[:s.blockSize]); err != nil {
			return err
		}

		s.out = append(s.out[:0], s.out[s.blockSize:]...)
	}

	return nil
}

// Flush writes the block Put was filling, if it holds anything: a D
// block padded with circumflexes to the block size, an undefined one
// with what its buffer held, zeros in the first (VMS 7.1's U.BIN, three
// records of 512 bytes in a block of 2048, testdata/rms200's
// scratch.tap), a fixed one as it is (F80.DAT, five records of 80 in a
// block of 400).
//
// A write that must wait for the next volume (a *TapeVolumeNeeded)
// keeps the block, padded, for Flush called again after the switch.
func (s *TapeStream) Flush() error {
	if err := s.drain(); err != nil {
		return err
	}

	if len(s.out) == 0 {
		return nil
	}

	switch {
	case s.dFormat():
		for len(s.out) < s.blockSize {
			s.out = append(s.out, tapePad)
		}
	case s.format == ondisk.RecordFormatUndefined:
		if len(s.buffer) != s.blockSize {
			s.buffer = make([]byte, s.blockSize)
		}

		copy(s.buffer, s.out)
		s.out = append(s.out[:0], s.buffer...)
	}

	err := s.write(s.out)
	if AsTapeVolumeNeeded(err) == nil {
		s.out = s.out[:0]
	}

	return err
}

// write writes one block.
func (s *TapeStream) write(block []byte) error {
	r, err := s.blocks.Write(block)
	if err != nil {
		return err
	}

	if r.Outcome != TapeOK {
		return tapeFailure(r, nil)
	}

	return nil
}

// Reset forgets the block Get was reading, for a stream whose file has
// been moved to another place (a rewind, a space): the next Get reads
// a block.
func (s *TapeStream) Reset() {
	s.block, s.at = nil, 0
}
