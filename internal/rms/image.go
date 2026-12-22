package rms

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/security"
)

// This file is RMS's side of an image save (BACKUP/IMAGE,
// docs/planning/PHASE-202 - image and incremental backup.md, subtask 8):
// what the save set keeps of a mounted volume as a whole, and every file
// on it in the order VMS 7.1's BACKUP/IMAGE saved them (testdata/inc202's
// I01 and I02):
//
//   - the directories from the master file directory down, each
//     directory's entries in order and a subdirectory gone into where its
//     entry is, as a [000000...]*.*;* save goes (000000.DIR saved where
//     its entry is in itself, and not gone into again);
//   - then the files no directory holds, found in the index file, in
//     file number order, named "[]LOST.TXT;1" from their headers.
//
// INDEXF.SYS, BITMAP.SYS, BADBLK.SYS, and BADLOG.SYS are saved without
// their data ("%BACKUP-S-HEADCOPIED"): an image restore makes them anew.
// The other reserved files are saved whole.

// headerOnlyFiles are the reserved files an image or file save keeps
// only the headers of, by file number: INDEXF.SYS, BITMAP.SYS, BADBLK.SYS, and
// BADLOG.SYS (VMS 7.1: testdata/inc202's I01).
var headerOnlyFiles = map[uint16]bool{1: true, 2: true, 3: true, 9: true}

// mfdNumber is the master file directory's file number.
const mfdNumber = 4

// ImageVolume is what an image save set keeps of a mounted volume: its
// volume summary, the volume set's name, and its headers' sequence
// numbers.
type ImageVolume struct {
	// Label is the volume's label, as its home block has it, without
	// padding.
	Label string

	Summary backup.VolumeSummary
	SetName string
	FileIDs backup.FileIDTable
}

// ImageVolume reads what an image save keeps of the volume mounted on
// device ("DUA2:"), from its home block and index file.
func (s *Session) ImageVolume(device string) (*ImageVolume, error) {
	var image *ImageVolume

	err := s.firstSpec(imageSpec(device), func(vol *volume.Volume, r resolvedSpec) error {
		if err := s.mayImage(vol, r); err != nil {
			return err
		}

		dev := vol.Devices[0]
		h := dev.Home

		// The index file's header blocks follow its bitmap.
		first := uint32(h.IndexBitmapVBN) + uint32(h.IndexBitmapSize)
		headers := dev.IndexFile.Blocks() - min(dev.IndexFile.Blocks(), first-1)

		image = &ImageVolume{
			Label:   strings.TrimRight(h.VolumeName, " "),
			SetName: h.StructureName,
			Summary: backup.VolumeSummary{
				StructureLevel:   h.StructureLevel,
				Label:            h.VolumeName,
				OwnerName:        h.OwnerName,
				Format:           h.Format,
				OwnerUIC:         uicValue(h.VolumeOwner),
				Protection:       h.Protection,
				FileProtection:   h.FileProtection,
				RecordProtection: h.RecordProtection,
				Characteristics:  h.VolumeCharacteristics,
				Created:          uint64(h.CreationDate),
				Windows:          h.WindowSize,
				AccessCount:      h.DirectoryPreAccessLimit,
				Extension:        h.DefaultExtendSize,
				ClusterSize:      h.ClusterSize,
				ReservedFiles:    h.ReservedFiles,
				TotalBlocks:      volumeSize(vol, dev),
				MaxFiles:         h.MaxFiles,
				Headers:          headers,
				SerialNumber:     h.SerialNumber,
				IndexBitmapLBN:   h.IndexBitmapLBN,
				RetentionMin:     uint64(h.RetentionMin),
				RetentionMax:     uint64(h.RetentionMax),
				Number:           max(h.RelativeVolumeNumber, 1),
			},
		}

		seqs, err := headerSequences(dev, headers)
		if err != nil {
			return err
		}

		image.FileIDs = backup.FileIDTable{RVN: 1, First: 1, Sequences: seqs}

		return nil
	})

	return image, err
}

// volumeSize is the volume's size in blocks: its storage control
// block's (BITMAP.SYS's first block), as VMS 7.1's image save gave it
// (2400 for testdata/inc202's source.dsk, whose container holds 2401
// blocks), or the container's when that can't be read.
func volumeSize(vol *volume.Volume, dev *volume.Device) uint32 {
	buf := make([]byte, ondisk.BlockSize)

	if f, err := vol.OpenFID(ondisk.Fid{Num: 2, Seq: 2}); err == nil && f.ReadBlock(1, buf) == nil {
		if scb, err := ondisk.DecodeStorageControlBlock(buf); err == nil && scb.VolumeSize != 0 {
			return scb.VolumeSize
		}
	}

	return dev.Container.Blocks()
}

// mayImage checks that the process may save the whole volume, as the
// manual gives BACKUP/IMAGE's rule: write access to its INDEXF.SYS, or
// the volume mounted write-locked (/NOWRITE). A *DeniedError naming
// INDEXF.SYS if not (VMS's message is unconfirmed: the probe ran as
// SYSTEM).
func (s *Session) mayImage(vol *volume.Volume, r resolvedSpec) error {
	creds := s.Identity()
	if unchecked(creds) || !s.Mounts.Writable(r.Spec.Device) {
		return nil
	}

	index, err := vol.OpenFID(ondisk.Fid{Num: 1, Seq: 1})
	if err != nil {
		return err
	}

	if !may(creds, vol, &index.Header, security.Write) {
		return &DeniedError{Name: r.Display + ":[000000]INDEXF.SYS;1"}
	}

	return nil
}

// imageSpec is the specification an image save searches device with:
// every file of its master file directory.
func imageSpec(device string) string {
	return strings.TrimSuffix(device, ":") + ":[000000]*.*;*"
}

// headerSequences are the sequence numbers of the first n headers of
// dev's index file: a slot holding an ODS-2 header gives its file ID's,
// whether the file is there or deleted (that VMS gives a deleted file's
// is unconfirmed: the probe's volume had none deleted when it was
// saved), and a slot never used gives 0.
func headerSequences(dev *volume.Device, n uint32) ([]uint16, error) {
	seqs := make([]uint16, n)
	buf := make([]byte, ondisk.BlockSize)

	for i := range n {
		if err := dev.IndexFile.ReadBlock(headerVBN(dev, i+1), buf); err != nil {
			return nil, fmt.Errorf("rms: reading header %d: %w", i+1, err)
		}

		// FH2$W_STRUCLEV's high byte is 2 for an ODS-2 header;
		// FH2$W_FID_SEQ is the word at 10.
		if buf[7] == 2 {
			seqs[i] = binary.LittleEndian.Uint16(buf[10:])
		}
	}

	return seqs, nil
}

// headerVBN is where file number n's header is in dev's index file.
func headerVBN(dev *volume.Device, n uint32) uint32 {
	return n - 1 + uint32(dev.Home.IndexBitmapVBN) + uint32(dev.Home.IndexBitmapSize)
}

// ImageSearch finds every file on the volume mounted on device, in the
// order an image save saves them, calling visit for each: the
// directories' files from the master file directory down, then the
// files no directory holds. visit's error ends the search.
func (s *Session) ImageSearch(device string, visit func(*SaveFile) error) error {
	return s.firstSpec(imageSpec(device), func(vol *volume.Volume, r resolvedSpec) error {
		mfd, err := vol.OpenDirectory(ondisk.Fid{Num: mfdNumber, Seq: mfdNumber})
		if err != nil {
			return err
		}

		found := map[uint32]bool{}

		search := &saveSearch{
			mounts: s.Mounts, device: r.Spec.Device, vol: vol, name: r, recursive: true, all: true,
			creds: s.Identity(),
			visit: func(f *SaveFile) error {
				found[f.fid.Number()] = true
				num := f.fid.Num

				switch {
				case f.fid.Nmx != 0:
				case headerOnlyFiles[num]:
					f.HeaderOnly = true
				case num == mfdNumber:
					// The master file directory's record has no
					// DIR_STATUS, and its data records no directory flag
					// (VMS 7.1's FULL.BCK).
					f.Root = true
					f.Attributes.DirStatus = 0
				}

				return visit(f)
			},
		}

		if err := search.directory(nil, mfd); err != nil {
			return err
		}

		return s.lostFiles(vol, r, found, visit)
	})
}

// lostFiles visits the files of vol no directory holds: each header in
// use, in file number order, that the directories' search didn't find
// (found, by file number) and that is a file's primary header.
func (s *Session) lostFiles(vol *volume.Volume, r resolvedSpec, found map[uint32]bool, visit func(*SaveFile) error) error {
	dev := vol.Devices[0]
	h := dev.Home

	inUse, err := indexBitmap(dev)
	if err != nil {
		return err
	}

	buf := make([]byte, ondisk.BlockSize)

	for n := uint32(1); n <= h.MaxFiles; n++ {
		if found[n] || n-1 >= uint32(len(inUse))*8 || inUse[(n-1)/8]&(1<<((n-1)%8)) == 0 {
			continue
		}

		vbn := headerVBN(dev, n)
		if vbn > dev.IndexFile.Blocks() {
			break
		}

		if err := dev.IndexFile.ReadBlock(vbn, buf); err != nil {
			return fmt.Errorf("rms: reading header %d: %w", n, err)
		}

		header, err := ondisk.DecodeFileHeader(buf)
		if err != nil || header.Fid.Number() != n || header.SegmentNumber != 0 || header.FileCharacteristics&ondisk.FchMarkDel != 0 {
			continue
		}

		f, err := vol.OpenFID(header.Fid)
		if err != nil {
			continue
		}

		name := headerName(header)
		version := uint16(1)

		if base, v, ok := strings.Cut(name, ";"); ok {
			name = base

			fmt.Sscan(v, &version)
		}

		a := savedAttributes(f, nil, nil, ondisk.DirEntry{Name: name, Version: version})
		a.Name = "[]" + dottedName(name) + fmt.Sprintf(";%d", version)
		a.Lost = true
		a.VersionLimit = 0

		saved := &SaveFile{
			Name:       r.Display + ":" + a.Name,
			Attributes: a,
			mounts:     s.Mounts,
			device:     r.Spec.Device,
			vol:        vol,
			fid:        header.Fid,
			creds:      s.Identity(),
		}

		if err := visit(saved); err != nil {
			return err
		}
	}

	return nil
}

// indexBitmap is dev's index file bitmap: a bit set for each file number
// in use, file 1's the low bit of the first byte.
func indexBitmap(dev *volume.Device) ([]byte, error) {
	h := dev.Home
	bits := make([]byte, int(h.IndexBitmapSize)*ondisk.BlockSize)

	for i := range uint32(h.IndexBitmapSize) {
		if err := dev.IndexFile.ReadBlock(uint32(h.IndexBitmapVBN)+i, bits[i*ondisk.BlockSize:(i+1)*ondisk.BlockSize]); err != nil {
			return nil, fmt.Errorf("rms: reading the index file bitmap: %w", err)
		}
	}

	return bits, nil
}
