package rms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
)

// BACKUP's save sets on tape (docs/planning/PHASE-201 - BACKUP on
// tape.md, Decisions 1 and 2).
//
// BACKUP mounts a tape foreign and does its own label processing: a save
// set on tape is an ANSI file whose records are the save set's blocks,
// one block a record, written as VMS 7.1's BACKUP wrote them
// (testdata/tp197's saveset.tap, testdata/bck201's reels):
//
//	VOL1 [VOL2]                         (with /REWIND only)
//	HDR1 HDR2 TM  block ... block  TM  EOF1 EOF2 TM  [next save set]  TM
//
// HDR1 names the save set (its file identifier) and the volume (its file
// set identifier, the volume's label), section 1, the file's sequence
// number on the volume from 1, generation 1, created and expiring the
// day of the save, the block count 0 (EOF1 gives the count), and the
// system code DECVMSBACKUP. HDR2 says fixed-length records whose block
// and record lengths are the block size, form control M, buffer offset
// 0; there is no HDR3 or HDR4. With /REWIND the volume's labels come
// first, and no empty file after them, as INITIALIZE writes: the save
// set is the volume's first file. Without it the save set goes after the
// volume's last file, over the second of the two tape marks that ended
// the volume. A save set's blocks are written whole (the caller has
// them in memory, as dclcmd's disk saves do), and the reel is left after
// the trailer's tape mark, before the one that now ends the volume.

// BackupSystemCode is HDR1's system code on a save set BACKUP wrote.
const BackupSystemCode = "DECVMSBACKUP"

// TapeSaveSetWrite is a save set to write on a tape.
type TapeSaveSetWrite struct {
	// Name is the save set's name, HDR1's file identifier ("A1.BCK").
	Name string

	// Rewind is /REWIND: the reel rewound and a new volume begun, with
	// the volume labels Volume and, if given, Protection (VOL2).
	// Without it the save set follows the volume's last file, and
	// FileSet is the volume's label.
	Rewind     bool
	Volume     ansilabel.Volume1
	Protection *ansilabel.Volume2
	FileSet    string

	// Blocks is the save set, BlockSize bytes a block.
	Blocks    []byte
	BlockSize int

	// Today is the date the save set is created, and Expires the date
	// it expires (/TAPE_EXPIRATION), Today when zero, as VMS 7.1 wrote it
	// (testdata/tp197's saveset.tap).
	Today   ansilabel.Date
	Expires ansilabel.Date
}

// TapeSaveSetFile is a save set on a reel, as a scan finds it.
type TapeSaveSetFile struct {
	// Header is its HDR1 label, and Record its HDR2 (nil when it has
	// none).
	Header ansilabel.Header1
	Record *ansilabel.Header2
}

// TapeSaveSetVolume is what a scan of a reel finds: its labels and its
// files, in order.
type TapeSaveSetVolume struct {
	Labels TapeLabels
	Files  []TapeSaveSetFile
}

// ErrSaveSetBlocks is a save set whose bytes aren't whole blocks.
var ErrSaveSetBlocks = errors.New("rms: a save set's bytes aren't whole blocks")

// ErrTapeNotANSI is a save set to be appended to a reel with no ANSI
// volume labels, which has no volume to append it to.
var ErrTapeNotANSI = errors.New("rms: the reel has no ANSI volume labels")

// ScanTapeSaveSets reads the reel in device's drive from its beginning:
// its volume labels and each file's header labels, to the end of the
// volume. A reel that isn't labeled has no files. The reel is left after
// its last file, between the two tape marks that end the volume.
func (t *MountTable) ScanTapeSaveSets(device string) (TapeSaveSetVolume, error) {
	labels, err := t.ReadTapeLabels(device)
	if err != nil {
		return TapeSaveSetVolume{}, err
	}

	v := TapeSaveSetVolume{Labels: labels}
	if !labels.Labeled() {
		return v, nil
	}

	u := t.TapeUnit(device)

	_, _, err = scanFiles(u, 1, func(e tapeEntry) bool {
		v.Files = append(v.Files, TapeSaveSetFile{Header: e.hdrs.h1, Record: e.hdrs.h2})

		return false
	})

	return v, err
}

// WriteTapeSaveSet writes the save set w on the reel in device's drive,
// as this file's comment describes, and returns its HDR1 label. It fails
// with ErrTapeNotLoaded for an empty drive, ErrTapeWriteLocked for a
// reel without its write ring, and ErrSaveSetBlocks for bytes that
// aren't whole blocks. The caller has checked the volume's label (or
// decided to write over it).
func (t *MountTable) WriteTapeSaveSet(device string, w TapeSaveSetWrite) (*ansilabel.Header1, error) {
	if w.BlockSize <= 0 || len(w.Blocks)%w.BlockSize != 0 {
		return nil, ErrSaveSetBlocks
	}

	tape, ok := t.Tape(device)
	if !ok {
		return nil, ErrTapeNotLoaded
	}

	if tape.WriteLocked() {
		return nil, ErrTapeWriteLocked
	}

	u := t.TapeUnit(device)

	sequence, fileSet, err := t.saveSetPlace(device, u, w)
	if err != nil {
		return nil, err
	}

	expires := w.Expires
	if expires.IsZero() {
		expires = w.Today
	}

	hdr1 := &ansilabel.Header1{
		Kind: ansilabel.KindHeader, FileID: w.Name, FileSet: fileSet,
		Section: 1, Sequence: sequence, Generation: 1,
		Created: w.Today, Expires: expires, System: BackupSystemCode,
	}

	hdr2 := &ansilabel.Header2{
		Kind: ansilabel.KindHeader, RecordFormat: ansilabel.FormatFixed,
		BlockLength: w.BlockSize, RecordLength: w.BlockSize,
		FormControl: ansilabel.FormControlNone,
	}

	eof1, eof2 := *hdr1, *hdr2
	eof1.Kind, eof2.Kind = ansilabel.KindEOF, ansilabel.KindEOF
	eof1.BlockCount = len(w.Blocks) / w.BlockSize

	steps := []func() error{
		writeLabels(u, hdr1, hdr2),
		writeMarks(u, 1),
		writeSaveSetBlocks(u, w.Blocks, w.BlockSize),
		writeMarks(u, 1),
		writeLabels(u, &eof1, &eof2),
		writeMarks(u, 2),
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}

	// Before the tape mark that ends the volume, where the next save set
	// goes.
	if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeMark {
		return nil, tapeFailure(r, err)
	}

	return hdr1, nil
}

// saveSetPlace positions u's reel where w goes, writing the volume's
// labels first for /REWIND, and returns the save set's file sequence
// number and its file set identifier.
func (t *MountTable) saveSetPlace(device string, u *TapeUnit, w TapeSaveSetWrite) (int, string, error) {
	u.PackAck()

	if w.Rewind {
		if r := u.Rewind(); r.Outcome != TapeOK {
			return 0, "", tapeFailure(r, nil)
		}

		labels := []ansilabel.Label{&w.Volume}
		if w.Protection != nil {
			labels = append(labels, w.Protection)
		}

		if err := writeLabels(u, labels...)(); err != nil {
			return 0, "", err
		}

		return 1, w.Volume.ID, nil
	}

	v, err := t.ScanTapeSaveSets(device)
	if err != nil {
		return 0, "", err
	}

	if !v.Labels.Labeled() {
		return 0, "", fmt.Errorf("%w to append a save set after in %s", ErrTapeNotANSI, device)
	}

	fileSet := w.FileSet
	if fileSet == "" {
		fileSet = v.Labels.Volume.ID
	}

	return len(v.Files) + 1, fileSet, nil
}

// writeSaveSetBlocks is a step writing data on u's reel, a record of size bytes
// each.
func writeSaveSetBlocks(u *TapeUnit, data []byte, size int) func() error {
	return func() error {
		for off := 0; off < len(data); off += size {
			r, err := u.Write(data[off : off+size])
			if err != nil || r.Outcome != TapeOK {
				return tapeFailure(r, err)
			}
		}

		return nil
	}
}

// TapeSaveSetRead is a save set read from a reel: its header labels and
// its blocks, as written.
type TapeSaveSetRead struct {
	Header ansilabel.Header1
	Record *ansilabel.Header2
	Blocks []byte
}

// ReadTapeSaveSets reads the save sets on the reel in device's drive
// whose names (HDR1's file identifiers) want accepts, the first only
// unless all. With rewind, or with the tape at its beginning, the search
// starts at the volume's first file; otherwise it starts where the tape
// is, and goes forward only, as VMS 7.1's BACKUP's did (testdata/bck201's
// R01: a save set before the tape's position isn't found). The tape is
// left past the last save set read, after its trailer labels' tape mark,
// where the next file's header labels begin; with none read, at the
// volume's end. A reel with no ANSI volume labels is ErrTapeNotANSI, an
// empty drive ErrTapeNotLoaded.
func (t *MountTable) ReadTapeSaveSets(device string, rewind bool, want func(name string) bool, all bool) ([]TapeSaveSetRead, error) {
	tape, ok := t.Tape(device)
	if !ok {
		return nil, ErrTapeNotLoaded
	}

	u := t.TapeUnit(device)
	u.PackAck()

	if rewind || tape.AtBOT() {
		labels, err := t.ReadTapeLabels(device)
		if err != nil {
			return nil, err
		}

		if !labels.Labeled() {
			return nil, ErrTapeNotANSI
		}

		if err := seekFile(u, 1); err != nil {
			return nil, err
		}
	}

	var sets []TapeSaveSetRead

	for {
		h, end, err := readHeaders(u)
		if err != nil || end {
			return sets, err
		}

		if !want(strings.TrimSpace(h.h1.FileID)) {
			if err := skipToNext(u); err != nil {
				return sets, err
			}

			continue
		}

		blocks, err := readFileData(u)
		if err != nil {
			return sets, err
		}

		// Past the trailer labels and their tape mark.
		if err := skipMarks(u, 1); err != nil {
			return sets, err
		}

		sets = append(sets, TapeSaveSetRead{Header: h.h1, Record: h.h2, Blocks: blocks})

		if !all {
			return sets, nil
		}
	}
}

// readFileData reads a file's data records, from just past its header
// labels' tape mark to the tape mark that ends them, which it passes.
func readFileData(u *TapeUnit) ([]byte, error) {
	var data []byte

	for {
		r, err := u.Read(false, MaxTapeRead)
		if err != nil {
			return data, err
		}

		switch r.Outcome {
		case TapeOK:
			data = append(data, r.Data...)
		case TapeMark:
			return data, nil
		default:
			return data, tapeFailure(r, nil)
		}
	}
}
