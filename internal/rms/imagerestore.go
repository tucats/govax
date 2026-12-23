package rms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// BACKUP/IMAGE's restore (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 9): an image save set's volume put back
// on a disk mounted foreign. The pack is initialized first, and each
// saved file is then made at the file ID it was saved with, its data
// written as saved: a directory's records name its files by their IDs,
// and so the directories, restored like any file, are right once every
// file is back. A file found in no directory when the volume was saved
// comes back the same way, in none ("[]LOST.TXT;1").
//
// With /INITIALIZE, the default, the volume is initialized from the save
// set's volume summary: its label, owner, protections, cluster size,
// extension, windows, characteristics, headers, and serial number, its
// creation date and retention afterwards. VMS 7.1's restore of a volume
// saved with 300 maximum files gave 400, INITIALIZE's default for the
// size and cluster (testdata/inc202's R01), so the maximum is left to
// INITIALIZE's default. With /NOINITIALIZE it is initialized from its
// own home block: VMS 7.1 kept the label OTHER, cluster size 3, and 100
// maximum files of a pack INITIALIZE had made so (R03). That the
// headers are INITIALIZE's default then, rather than the pack's index
// file's, is unconfirmed.
//
// Before any file is made, the index file is grown to hold every file
// number the save set's file ID records cover, which VMS 7.1 said with
// EXTINDEXF when it had to (R03; ImageTarget.Extended). INDEXF.SYS, BITMAP.SYS,
// BADBLK.SYS, and BADLOG.SYS, saved as headers only (image.go), keep the
// new volume's, with the saved owner, protection, and dates; the other
// reserved files are overlaid with what was saved. VMS 7.1 stored each
// file in one extent where it could ("stored contiguously", the manual
// says): volume.Extend takes the longest free run, which on a new volume
// is the rest of it.

// ImageRestoreOptions are what an image restore takes from its save set
// and its command.
type ImageRestoreOptions struct {
	// Initialize is /INITIALIZE (true, the default) or /NOINITIALIZE.
	Initialize bool

	// Volume is the save set's volume summary.
	Volume backup.VolumeSummary

	// FileIDs are the save set's file ID records, which give the highest
	// file number it holds.
	FileIDs []backup.FileIDTable
}

// ImageTarget is an image restore's output volume while the restore
// runs: the pack of a disk mounted foreign, open to the restore alone.
type ImageTarget struct {
	vol *volume.Volume
	dev *volume.Device
	bm  *volume.Bitmap
	ib  *volume.IndexBitmap

	// Extended says the index file was grown to hold the save set's
	// file numbers (BACKUP's EXTINDEXF).
	Extended bool
}

// ErrNotForeign is BeginImageRestore's refusal of a drive whose disk
// isn't mounted foreign.
var ErrNotForeign = errors.New("the disk is not mounted foreign")

// ErrForeignWriteLocked is BeginImageRestore's refusal of a disk mounted
// foreign that can't be written.
var ErrForeignWriteLocked = errors.New("the disk is mounted foreign without write access")

// BeginImageRestore initializes the pack of the disk mounted foreign on
// device as opts says and opens it for the restore's files.
func (t *MountTable) BeginImageRestore(device string, opts ImageRestoreOptions) (*ImageTarget, error) {
	key := normalizeDeviceName(device)

	m, ok := t.foreignDisks[key]
	if !ok {
		return nil, ErrNotForeign
	}

	a, ok := t.attached[key]
	if !ok || a.tape != nil {
		return nil, &NoMediumError{Device: key}
	}

	if !m.Writable || a.WriteLocked {
		return nil, ErrForeignWriteLocked
	}

	image := writableHeldImage{heldImage{a}}

	init, after, err := imageInitOptions(image, opts)
	if err != nil {
		return nil, fmt.Errorf("rms: restoring the image on %s: %w", key, err)
	}

	init.Clock = t.volumeClock()

	if err := volume.Initialize(image, init); err != nil {
		return nil, fmt.Errorf("rms: restoring the image on %s: initializing: %w", key, err)
	}

	r, err := openImageTarget(image, t.volumeClock())
	if err != nil {
		return nil, fmt.Errorf("rms: restoring the image on %s: %w", key, err)
	}

	if err := r.dev.UpdateHome(after); err != nil {
		return nil, fmt.Errorf("rms: restoring the image on %s: the home block: %w", key, err)
	}

	if last := lastFileNumber(opts.FileIDs); last > 0 {
		if err := r.holdHeaders(last); err != nil {
			return nil, fmt.Errorf("rms: restoring the image on %s: %w", key, err)
		}
	}

	if err := r.releaseSecurityFile(); err != nil {
		return nil, fmt.Errorf("rms: restoring the image on %s: %w", key, err)
	}

	// The pack's name for the rest of its foreign mount.
	m.Label = r.dev.Home.VolumeName

	return r, nil
}

// imageInitOptions are the initialization of an image restore's pack, and
// what's set in its home block afterwards: from the save set's volume
// summary, or with /NOINITIALIZE from the pack's own home block.
func imageInitOptions(image writableHeldImage, opts ImageRestoreOptions) (volume.InitializeOptions, func(h *ondisk.HomeBlock), error) {
	if !opts.Initialize {
		home, err := packHome(image)
		if err != nil {
			return volume.InitializeOptions{}, nil, err
		}

		init := volume.InitializeOptions{
			Label:                 home.VolumeName,
			Owner:                 home.VolumeOwner,
			OwnerName:             home.OwnerName,
			VolumeProtection:      home.Protection,
			FileProtection:        home.FileProtection,
			ClusterSize:           home.ClusterSize,
			MaxFiles:              home.MaxFiles,
			Extension:             home.DefaultExtendSize,
			WindowSize:            home.WindowSize,
			VolumeCharacteristics: home.VolumeCharacteristics,
			SerialNumber:          home.SerialNumber,
		}

		return init, func(h *ondisk.HomeBlock) {
			h.CreationDate = home.CreationDate
			h.RecordProtection = home.RecordProtection
			h.DirectoryPreAccessLimit = home.DirectoryPreAccessLimit
			h.RetentionMin, h.RetentionMax = home.RetentionMin, home.RetentionMax
		}, nil
	}

	v := opts.Volume
	init := volume.InitializeOptions{
		Label:                 strings.TrimRight(v.Label, " "),
		Owner:                 savedOwner(v.OwnerUIC),
		OwnerName:             strings.TrimRight(v.OwnerName, " "),
		VolumeProtection:      v.Protection,
		FileProtection:        v.FileProtection,
		ClusterSize:           v.ClusterSize,
		Extension:             v.Extension,
		Headers:               v.Headers,
		WindowSize:            v.Windows,
		VolumeCharacteristics: v.Characteristics,
		SerialNumber:          v.SerialNumber,
	}

	return init, func(h *ondisk.HomeBlock) {
		if v.Created != 0 {
			h.CreationDate = vmstime.VMSTime(v.Created)
		}

		h.RecordProtection = v.RecordProtection
		h.DirectoryPreAccessLimit = v.AccessCount
		h.RetentionMin, h.RetentionMax = vmstime.VMSTime(v.RetentionMin), vmstime.VMSTime(v.RetentionMax)
	}, nil
}

// packHome is the home block of the pack image holds, which must be a
// Files-11 volume's for /NOINITIALIZE.
func packHome(image writableHeldImage) (ondisk.HomeBlock, error) {
	vol, err := volume.Mount(image)
	if err != nil {
		return ondisk.HomeBlock{}, fmt.Errorf("the pack is not a Files-11 volume: %w", err)
	}

	home := vol.Devices[0].Home

	return home, vol.Dismount()
}

// openImageTarget opens the new volume on image for the restore, dated
// by clock (volclock.go).
func openImageTarget(image writableHeldImage, clock volume.Clock) (*ImageTarget, error) {
	vol, err := volume.Mount(image)
	if err != nil {
		return nil, err
	}

	vol.SetClock(clock)

	dev := vol.Devices[0]

	bm, err := dev.Bitmap()
	if err != nil {
		return nil, err
	}

	ib, err := dev.IndexBitmap()
	if err != nil {
		return nil, err
	}

	return &ImageTarget{vol: vol, dev: dev, bm: bm, ib: ib}, nil
}

// lastFileNumber is the last file number the file ID records cover,
// 0 for none.
func lastFileNumber(tables []backup.FileIDTable) uint32 {
	var last uint32

	for _, t := range tables {
		if n := len(t.Sequences); n > 0 {
			last = max(last, uint32(t.First)+uint32(n)-1)
		}
	}

	return last
}

// holdHeaders grows the index file to hold the headers of file numbers
// up to last, and puts its end of file after the last one's, as VMS
// 7.1's restore left it: 74/75 blocks on a volume of cluster size 3,
// its index bitmap at VBN 13, for a save set whose file ID record
// covered 61 files (testdata/inc202's R03), 70/70 for the volume
// initialized with the saved 61 headers (R01).
func (r *ImageTarget) holdHeaders(last uint32) error {
	grew, err := volume.GrowIndexFileFor(r.dev, last)
	if err != nil {
		return err
	}

	r.Extended = grew

	end := headerVBN(r.dev, last)

	return volume.UpdateHeader(r.dev.IndexFile, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		if end <= h.RecordAttributes.HighestBlock {
			h.RecordAttributes.EndOfFileBlock = end + 1
			h.RecordAttributes.FirstFreeByte = 0
		}
	})
}

// securityFileNumber is SECURITY.SYS's file number.
const securityFileNumber = 10

// releaseSecurityFile gives back the blocks initialization gave
// SECURITY.SYS, which the restore allocates again when the save set's
// copy comes, among the last files: VMS 7.1's restore put the volume's
// first files straight after the index file and SECURITY.SYS after the
// others (testdata/inc202's R01: BIG.DAT at LBN 80 of the restored
// volume, 98 on the source, whose SECURITY.SYS INITIALIZE put at 74).
func (r *ImageTarget) releaseSecurityFile() error {
	sec, err := r.vol.OpenFID(ondisk.Fid{Num: securityFileNumber, Seq: securityFileNumber})
	if err != nil {
		return err
	}

	return volume.Truncate(sec, r.bm, 0)
}

// savedFid is a saved file's ID as a header holds it.
func savedFid(f *backup.File) ondisk.Fid {
	return ondisk.Fid{Num: f.FID[0], Seq: f.FID[1], Nmx: uint8(f.FID[2] >> 8)}
}

// savedIdentName is the name and version in a saved file's name
// ("[A]A1.TXT;1" is A1.TXT, 1).
func savedIdentName(name string) (string, uint16) {
	if i := strings.LastIndexAny(name, "]>"); i >= 0 {
		name = name[i+1:]
	}

	version := uint16(0)

	if i := strings.LastIndex(name, ";"); i >= 0 {
		var n int
		if _, err := fmt.Sscanf(name[i+1:], "%d", &n); err == nil && n > 0 && n < 65536 {
			version = uint16(n)
		}

		name = name[:i]
	}

	return name, version
}

// Restore puts the saved file f back at its file ID. It reports whether
// a file was made (or a reserved file overlaid): not for a file the save
// set holds only the header of, which keeps the new volume's, given the
// saved owner, protection, and dates.
func (r *ImageTarget) Restore(f *backup.File) (bool, error) {
	fid := savedFid(f)
	n := fid.Number()

	if n == 0 {
		return false, fmt.Errorf("%s: no file ID", f.Name)
	}

	saved, err := ondisk.DecodeRecAttr(f.RecordAttributes[:])
	if err != nil {
		return false, fmt.Errorf("%s: %w", f.Name, err)
	}

	w := &volumeRestore{vol: r.vol, dev: r.dev, bm: r.bm, ib: r.ib, file: f}
	owner := savedOwner(f.Owner)

	used, err := r.ib.InUse(n)
	if err != nil {
		return false, fmt.Errorf("%s: %w", f.Name, err)
	}

	// A reserved file the new volume has: its header only, or overlaid.
	if used && n <= uint32(r.dev.Home.ReservedFiles) {
		have, err := r.vol.OpenFID(ondisk.Fid{Num: uint16(n), Seq: uint16(n)})
		if err != nil {
			return false, fmt.Errorf("%s: %w", f.Name, err)
		}

		if headerOnlyFiles[uint16(n)] {
			return false, restoreHeaderOnly(have, f, owner)
		}

		if err := have.OpenForWrite(r.bm, r.ib); err != nil {
			return false, fmt.Errorf("%s: %w", f.Name, err)
		}

		if err := w.fill(have, saved, owner, false); err != nil {
			return false, fmt.Errorf("%s: %w", f.Name, err)
		}

		return true, r.keepDirectory(have, f)
	}

	name, version := savedIdentName(f.Name)

	made, err := volume.CreateHeader(r.dev, r.ib, volume.NewFileHeader{
		Name:             name,
		Version:          version,
		Directory:        ondisk.Fid{Num: f.BackLink[0], Seq: f.BackLink[1], Nmx: uint8(f.BackLink[2] >> 8)},
		Characteristics:  f.Characteristics &^ ondisk.FchMarkDel,
		RecordAttributes: copiedAttributes(saved),
		Owner:            &owner,
		Fid:              fid,
	})
	if err != nil {
		return false, fmt.Errorf("%s: %w", f.Name, err)
	}

	if err := made.OpenForWrite(r.bm, r.ib); err != nil {
		return false, fmt.Errorf("%s: %w", f.Name, err)
	}

	if err := w.fill(made, saved, owner, true); err != nil {
		return false, fmt.Errorf("%s: %w", f.Name, err)
	}

	return true, r.keepDirectory(made, f)
}

// keepDirectory gives a restored directory file back the directory
// characteristic fill leaves off (a directory a file restore makes is
// made by restoreDirectory).
func (r *ImageTarget) keepDirectory(made *volume.File, f *backup.File) error {
	if f.Characteristics&ondisk.FchDirectory == 0 {
		return nil
	}

	return volume.UpdateHeader(made, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		h.FileCharacteristics |= ondisk.FchDirectory
	})
}

// restoreHeaderOnly gives a reserved file the new volume keeps the saved
// file's owner, protection, and dates.
func restoreHeaderOnly(have *volume.File, f *backup.File, owner ondisk.Uic) error {
	return volume.UpdateHeader(have, func(h *ondisk.FileHeader, id *ondisk.Ident) {
		h.Owner = owner
		h.FileProtection = f.Protection

		id.CreationDate = vmstime.VMSTime(f.Created)
		id.RevisionDate = vmstime.VMSTime(f.Revised)
		id.ExpirationDate = vmstime.VMSTime(f.Expires)
		id.BackupDate = vmstime.VMSTime(f.Backup)
	})
}

// Finish ends the restore: the volume's bitmaps and headers written,
// and the volume closed, the pack left mounted foreign.
func (r *ImageTarget) Finish() error {
	return r.vol.Dismount()
}
