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
// decided to write over it). The save set goes on one volume whatever
// its size; BeginTapeSaveSet writes one that goes on from reel to reel.
func (t *MountTable) WriteTapeSaveSet(device string, w TapeSaveSetWrite) (*ansilabel.Header1, error) {
	if w.BlockSize <= 0 || len(w.Blocks)%w.BlockSize != 0 {
		return nil, ErrSaveSetBlocks
	}

	sw, err := t.BeginTapeSaveSet(device, w)
	if err != nil {
		return nil, err
	}

	if _, err := sw.Write(w.Blocks); err != nil {
		return nil, err
	}

	return sw.Close()
}

// TapeSaveSetWriter is a save set being written on tape a block at a
// time (BeginTapeSaveSet), from volume to volume as each reel reaches
// its end-of-tape marker, as VMS 7.1's BACKUP wrote MV.BCK across two
// reels (testdata/bck201's mv1.tap and mv2.tap):
//
//	VOL1 HDR1 HDR2 TM  block ... block  TM  EOV1 EOV2 TM TM
//	VOL1 HDR1 HDR2 TM  block ... block  TM  EOF1 EOF2 TM TM
//
// Each volume's HDR1 is the first's but for its section number, 1 on
// the first volume, 2 on the second, and so on, the file set identifier
// the first volume's label; EOV1 and EOF1 give the blocks on their own
// volume. A volume's blocks go on past its end-of-tape marker until
// the save set's writer ends it (EndVolume), as BACKUP's did.
type TapeSaveSetWriter struct {
	t      *MountTable
	device string

	hdr1      ansilabel.Header1
	hdr2      ansilabel.Header2
	blockSize int

	// blocks counts the blocks written on this volume.
	blocks int
}

// BeginTapeSaveSet begins the save set w (its Blocks unused) on the reel
// in device's drive: the volume's labels with /REWIND, else the reel
// moved past the volume's last file, then the save set's header labels
// and their tape mark. Its refusals are WriteTapeSaveSet's.
func (t *MountTable) BeginTapeSaveSet(device string, w TapeSaveSetWrite) (*TapeSaveSetWriter, error) {
	if w.BlockSize <= 0 {
		return nil, ErrSaveSetBlocks
	}

	u, err := t.writableReel(device)
	if err != nil {
		return nil, err
	}

	sequence, fileSet, err := t.saveSetPlace(device, u, w)
	if err != nil {
		return nil, err
	}

	expires := w.Expires
	if expires.IsZero() {
		expires = w.Today
	}

	sw := &TapeSaveSetWriter{
		t: t, device: device, blockSize: w.BlockSize,
		hdr1: ansilabel.Header1{
			Kind: ansilabel.KindHeader, FileID: w.Name, FileSet: fileSet,
			Section: 1, Sequence: sequence, Generation: 1,
			Created: w.Today, Expires: expires, System: BackupSystemCode,
		},
		hdr2: ansilabel.Header2{
			Kind: ansilabel.KindHeader, RecordFormat: ansilabel.FormatFixed,
			BlockLength: w.BlockSize, RecordLength: w.BlockSize,
			FormControl: ansilabel.FormControlNone,
		},
	}

	return sw, sw.beginSection(u)
}

// writableReel is the unit of device's drive when it holds a reel that
// takes writes: ErrTapeNotLoaded or ErrTapeWriteLocked otherwise.
func (t *MountTable) writableReel(device string) (*TapeUnit, error) {
	tape, ok := t.Tape(device)
	if !ok {
		return nil, ErrTapeNotLoaded
	}

	if tape.WriteLocked() {
		return nil, ErrTapeWriteLocked
	}

	return t.TapeUnit(device), nil
}

// beginSection writes the header labels of the volume's section of the
// save set, and their tape mark.
func (s *TapeSaveSetWriter) beginSection(u *TapeUnit) error {
	hdr1, hdr2 := s.hdr1, s.hdr2
	s.blocks = 0

	for _, step := range []func() error{writeLabels(u, &hdr1, &hdr2), writeMarks(u, 1)} {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

// Write writes data, whole blocks, a block a record, at the tape's
// position: ErrSaveSetBlocks for bytes that aren't whole blocks.
func (s *TapeSaveSetWriter) Write(data []byte) (int, error) {
	if len(data)%s.blockSize != 0 {
		return 0, ErrSaveSetBlocks
	}

	if err := writeSaveSetBlocks(s.t.TapeUnit(s.device), data, s.blockSize)(); err != nil {
		return 0, err
	}

	s.blocks += len(data) / s.blockSize

	return len(data), nil
}

// AtEnd reports whether the tape is at or past its end-of-tape marker:
// the volume's end, which the save set's writer ends when it will.
func (s *TapeSaveSetWriter) AtEnd() bool {
	tape, ok := s.t.Tape(s.device)

	return ok && tape.EOT()
}

// EndVolume ends the volume's section of the save set, which goes on on
// the next volume: a tape mark, EOV1 and EOV2, and the two tape marks
// that end the volume. Unloading the reel is the caller's.
func (s *TapeSaveSetWriter) EndVolume() error {
	return s.end(ansilabel.KindEOV)
}

// BeginVolume begins the save set's next section on the reel now in the
// drive, which BACKUP has checked or decided to write over: the reel
// rewound, the volume labels volume and, if given, protection (VOL2),
// and the section's header labels, its number one more than the last.
func (s *TapeSaveSetWriter) BeginVolume(volume ansilabel.Volume1, protection *ansilabel.Volume2) error {
	u, err := s.t.writableReel(s.device)
	if err != nil {
		return err
	}

	u.PackAck()

	if r := u.Rewind(); r.Outcome != TapeOK {
		return tapeFailure(r, nil)
	}

	u.SetCharacteristics()

	labels := []ansilabel.Label{&volume}
	if protection != nil {
		labels = append(labels, protection)
	}

	if err := writeLabels(u, labels...)(); err != nil {
		return err
	}

	s.hdr1.Section++

	return s.beginSection(u)
}

// Close ends the save set: a tape mark, EOF1 and EOF2, and the two tape
// marks that end the volume, the reel left before the second, where the
// next save set goes. It returns the last section's HDR1 label.
func (s *TapeSaveSetWriter) Close() (*ansilabel.Header1, error) {
	if err := s.end(ansilabel.KindEOF); err != nil {
		return nil, err
	}

	u := s.t.TapeUnit(s.device)
	if r, err := u.SkipRecords(-1); err != nil || r.Outcome != TapeMark {
		return nil, tapeFailure(r, err)
	}

	// The drive doesn't report the tape mark that the skip met: VMS
	// 7.1's DEVDEPEND after a save showed no EOF (testdata/bck201's W01,
	// %X008005C0), however its BACKUP placed the tape.
	u.eof = false

	hdr1 := s.hdr1

	return &hdr1, nil
}

// end writes the section's trailer labels of kind (EOF or EOV) between
// their tape marks, and the volume's closing tape mark.
func (s *TapeSaveSetWriter) end(kind ansilabel.Kind) error {
	u := s.t.TapeUnit(s.device)

	trailer1, trailer2 := s.hdr1, s.hdr2
	trailer1.Kind, trailer2.Kind = kind, kind
	trailer1.BlockCount = s.blocks

	for _, step := range []func() error{writeMarks(u, 1), writeLabels(u, &trailer1, &trailer2), writeMarks(u, 2)} {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

// saveSetPlace positions u's reel where w goes, writing the volume's
// labels first for /REWIND, and returns the save set's file sequence
// number and its file set identifier. Once it knows where the save set
// goes, and before it writes, it sets the drive's characteristics, as
// VMS 7.1's BACKUP did: the density then reads GCR 6250 whatever was
// asked (TapeDensity; testdata/bck201's W01, W05, W09), where a save
// refused before it wrote (W03's NOTANSI) leaves BACKUP's sense, PE
// 1600.
func (t *MountTable) saveSetPlace(device string, u *TapeUnit, w TapeSaveSetWrite) (int, string, error) {
	u.PackAck()

	if w.Rewind {
		if r := u.Rewind(); r.Outcome != TapeOK {
			return 0, "", tapeFailure(r, nil)
		}

		u.SetCharacteristics()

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

	u.SetCharacteristics()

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
// its blocks, as written. Continues says the reel's section of it ended
// at EOV labels: the save set goes on on the next volume
// (ReadTapeSaveSetSection).
type TapeSaveSetRead struct {
	Header    ansilabel.Header1
	Record    *ansilabel.Header2
	Blocks    []byte
	Continues bool
}

// ErrTapeWrongSection is a reel loaded for a save set's next section
// that doesn't begin with it: unlabeled, or its first file not the save
// set's next section.
var ErrTapeWrongSection = errors.New("rms: the reel doesn't hold the save set's next section")

// ReadTapeSaveSets reads the save sets on the reel in device's drive
// whose names (HDR1's file identifiers) want accepts, the first only
// unless all. With rewind, or with the tape at its beginning, the search
// starts at the volume's first file; otherwise it starts where the tape
// is, and goes forward only, as VMS 7.1's BACKUP's did (testdata/bck201's
// R01: a save set before the tape's position isn't found). The tape is
// left past the last save set read, after its trailer labels' tape mark,
// where the next file's header labels begin; with none read, at the
// volume's end. A save set that goes on on another volume (its section
// ends at EOV labels) is the last read, Continues set, the tape left
// past its trailer labels. A reel with no ANSI volume labels is
// ErrTapeNotANSI, an empty drive ErrTapeNotLoaded.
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

		read, err := readSaveSetSection(u, h)
		if err != nil {
			return sets, err
		}

		sets = append(sets, read)

		if !all || read.Continues {
			return sets, nil
		}
	}
}

// readSaveSetSection reads the section of a save set whose header labels
// h were just read: its blocks, then its trailer labels, passed, which
// say whether it goes on on the next volume.
func readSaveSetSection(u *TapeUnit, h tapeHeaders) (TapeSaveSetRead, error) {
	read := TapeSaveSetRead{Header: h.h1, Record: h.h2}

	blocks, err := readFileData(u)
	if err != nil {
		return read, err
	}

	read.Blocks = blocks

	if read.Continues, err = sectionEnded(u); err != nil {
		return read, err
	}

	// Past the trailer labels and their tape mark.
	return read, skipMarks(u, 1)
}

// ReadTapeSaveSetSection reads the next section of the save set whose
// last section's HDR1 was last, from the reel now in device's drive: its
// first file, which must be that save set's section after last's, of the
// same file set (ErrTapeWrongSection otherwise; unconfirmed what VMS's
// BACKUP checks). An empty drive is ErrTapeNotLoaded.
func (t *MountTable) ReadTapeSaveSetSection(device string, last ansilabel.Header1) (TapeSaveSetRead, error) {
	if _, ok := t.Tape(device); !ok {
		return TapeSaveSetRead{}, ErrTapeNotLoaded
	}

	u := t.TapeUnit(device)
	u.PackAck()

	labels, err := t.ReadTapeLabels(device)
	if err != nil {
		return TapeSaveSetRead{}, err
	}

	if !labels.Labeled() {
		return TapeSaveSetRead{}, ErrTapeWrongSection
	}

	if err := seekFile(u, 1); err != nil {
		return TapeSaveSetRead{}, err
	}

	h, end, err := readHeaders(u)
	if err != nil {
		return TapeSaveSetRead{}, err
	}

	if end || h.h1.FileID != last.FileID || h.h1.FileSet != last.FileSet || h.h1.Section != last.Section+1 {
		return TapeSaveSetRead{}, ErrTapeWrongSection
	}

	return readSaveSetSection(u, h)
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
