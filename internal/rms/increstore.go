package rms

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// BACKUP/INCREMENTAL's restore (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 10): an incremental save set laid over
// a volume mounted Files-11, as VMS 7.1's BACKUP laid INC1.BCK and
// INC2.BCK over the volume its image restore had made, in either order
// (testdata/inc202's R02 and R03).
//
// # A note for a reader new to VMS
//
// An incremental save set holds the files changed since the last
// backup, and every directory file of the volume, each with the list of
// files it held when the save was made. The manual's procedure restores
// the last image backup and then the incrementals, newest first, and
// says that any order gives the same volume. So an older save set must
// not undo what a newer one did: put back a file the newer one replaced
// or deleted, or delete a file the newer one made.
//
// # The rules (from what VMS 7.1 did; the method behind them unconfirmed)
//
// The save set's records are taken in their order. A directory file comes
// before the files in it.
//
// A saved directory is applied when it is as new as the volume's copy, or
// newer, each dated by its backup date: the saved directory's is the time
// of its save, and the volume's is the save of the last incremental
// restore that applied it, or of the image backup. An applied directory
// takes the saved one's backup date. Its entries that the saved directory
// doesn't list are deleted (INCDELETE). A subdirectory's files are
// deleted first, named under the parent's path: "DUA3:[000000.C]C1.TXT;1",
// then "DUA3:[000000]C.DIR;1". A saved directory missing from the volume
// is created (CREDIR) when its parent was applied. Otherwise it was
// deleted after the save, and the files saved in it are passed over
// without a word. In R02, INC1's [C] wasn't made after INC2, whose save
// came later and had no [C]. In R03, made after the image restore, it
// was made. VMS's R02 and R03 left every directory with the backup date
// of the newer save set, INC2's, whichever came last.
//
// A saved file missing from its directory is created. A file of the same
// name and version that is there is replaced when its backup date is
// earlier than the saved one, and otherwise left: INC1's NEW.TXT was left
// alone after INC2's. A replacement is a new file, its header made before
// the old file is deleted, so it takes a new file ID. VMS's R02 gave
// CHG.TXT (26,1) and then REN.TXT the (23,2) that CHG.TXT's deletion
// freed. A directory's revision date stays as it was.
//
// One case is not settled. VMS's BACKUP may decide a missing file in a
// directory that wasn't applied by the newer directory's list, which the
// volume doesn't keep in govax: here such a file is created.

// IncrementalTarget is an incremental restore in progress on one volume.
type IncrementalTarget struct {
	vol *volume.Volume
	dev *volume.Device
	bm  *volume.Bitmap
	ib  *volume.IndexBitmap
	who creator

	// shown is the device as the messages name it, "DUA3:".
	shown string

	// dirs are the directories the save set's records have reached, by
	// path ("" for the MFD, "A.SUB" for [A.SUB]).
	dirs map[string]*incrementalDirectory
}

// incrementalDirectory is one saved directory's state in the restore.
type incrementalDirectory struct {
	// absent is a directory the volume doesn't have and the restore didn't
	// make: the files saved in it are passed over.
	absent bool

	// applied is a saved directory at least as new as the volume's.
	applied bool
}

// IncrementalEvent is one thing an incremental restore did, for BACKUP's
// messages: a file deleted, a directory made, or a file made.
type IncrementalEvent struct {
	Kind IncrementalKind
	Name string // "DUA3:[A]GONE.TXT;1", or "DUA3:[C]" for a directory made
}

// IncrementalKind is the kind of an IncrementalEvent.
type IncrementalKind int

const (
	IncrementalDeleted IncrementalKind = iota
	IncrementalCreatedDirectory
	IncrementalCreated
)

// IncrementalDeleteError is a file an incremental restore couldn't
// delete, Name as a message names it.
type IncrementalDeleteError struct {
	Name string
	Err  error
}

func (e *IncrementalDeleteError) Error() string { return e.Name + ": " + e.Err.Error() }

func (e *IncrementalDeleteError) Unwrap() error { return e.Err }

// BeginIncrementalRestore starts an incremental restore onto the volume
// mounted Files-11 on device, which shown names in messages. The volume
// must be writable and a single device.
func (s *Session) BeginIncrementalRestore(device, shown string) (*IncrementalTarget, error) {
	vol, ok := s.lookupVolume(device)
	if !ok {
		return nil, s.notMounted(device)
	}

	if !s.Mounts.Writable(device) {
		return nil, fmt.Errorf("restore: %s: %w", device, ErrACPWriteLocked)
	}

	if len(vol.Devices) != 1 {
		return nil, fmt.Errorf("restore: %s is a %d-device volume set; only a single-device volume is supported", device, len(vol.Devices))
	}

	// The restore reaches every directory of the volume, as an image
	// save does: it needs INDEXF.SYS's write access, as an image save
	// does (unconfirmed: the probe ran as SYSTEM). Each file it makes or
	// deletes is checked as well.
	if err := s.mayImage(vol, resolvedSpec{Display: strings.TrimSuffix(shown, ":"), Spec: filespec.Spec{Device: device}}); err != nil {
		return nil, err
	}

	dev := vol.Devices[0]

	bm, err := dev.Bitmap()
	if err != nil {
		return nil, fmt.Errorf("restore: %w", err)
	}

	ib, err := dev.IndexBitmap()
	if err != nil {
		return nil, fmt.Errorf("restore: %w", err)
	}

	return &IncrementalTarget{
		vol: vol, dev: dev, bm: bm, ib: ib,
		who:   s.creator(ExplicitProfile{}),
		shown: shown,
		dirs:  map[string]*incrementalDirectory{},
	}, nil
}

// savedPlace splits a saved file's name, "[A.SUB]S1.TXT;1", into its
// directory's components, its name and type, and its version.
func savedPlace(name string) (dirs []string, fullName string, version uint16) {
	dir, rest, _ := SplitDirectory(name)

	for _, d := range DirectoryComponents(dir) {
		if d != "000000" {
			dirs = append(dirs, strings.ToUpper(d))
		}
	}

	fullName, version = savedIdentName(rest)

	return dirs, strings.ToUpper(fullName), version
}

// directoryPath is the key of a directory in IncrementalTarget.dirs.
func directoryPath(dirs []string) string {
	return strings.Join(dirs, ".")
}

// Restore lays the saved file f over the volume, reporting each thing it
// did to report.
func (t *IncrementalTarget) Restore(f *backup.File, report func(IncrementalEvent)) error {
	dirs, fullName, version := savedPlace(f.Name)

	if f.Directory() {
		return t.restoreDirectory(f, dirs, fullName, report)
	}

	state := t.dirs[directoryPath(dirs)]
	if state != nil && state.absent {
		return nil
	}

	parent, err := t.directory(dirs)
	if err != nil {
		return err
	}

	// A directory no record of the save set reached and the volume
	// doesn't have: passed over, as one deleted later is.
	if parent == nil {
		return nil
	}

	made, err := t.restoreFile(f, parent, dirs, fullName, version)
	if err != nil || !made {
		return err
	}

	report(IncrementalEvent{Kind: IncrementalCreated, Name: t.shownFile(dirs, fullName, version)})

	return nil
}

// shownFile is a file's name in a message, "DUA3:[A]NEW.TXT;1".
func (t *IncrementalTarget) shownFile(dirs []string, fullName string, version uint16) string {
	dir := directoryPath(dirs)
	if dir == "" {
		dir = "000000"
	}

	return fmt.Sprintf("%s[%s]%s;%d", t.shown, dir, fullName, version)
}

// restoreDirectory handles a saved directory file: the MFD
// ("[000000]000000.DIR;1"), or a directory in parentDirs.
func (t *IncrementalTarget) restoreDirectory(f *backup.File, parentDirs []string, fullName string, report func(IncrementalEvent)) error {
	dirs := parentDirs

	name := strings.TrimSuffix(fullName, ".DIR")
	if !(len(parentDirs) == 0 && name == "000000") {
		dirs = append(append([]string(nil), parentDirs...), name)
	}

	state := &incrementalDirectory{}
	t.dirs[directoryPath(dirs)] = state

	if parentState := t.dirs[directoryPath(parentDirs)]; len(dirs) > 0 && parentState != nil && parentState.absent {
		state.absent = true

		return nil
	}

	dir, err := t.directory(dirs)
	if err != nil {
		return err
	}

	if dir == nil {
		return t.missingDirectory(f, parentDirs, name, state, report)
	}

	id, err := dir.File.Header.Ident()
	if err != nil {
		return err
	}

	if f.Backup < uint64(id.BackupDate) {
		return nil
	}

	state.applied = true

	if err := t.stampDirectory(dirs, f.Backup); err != nil {
		return err
	}

	if dir, err = t.directory(dirs); err != nil || dir == nil {
		return err
	}

	saved, err := savedEntries(f)
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name, err)
	}

	have, err := dir.List()
	if err != nil {
		return err
	}

	for _, e := range have {
		if saved[entryKey(e.Name, e.Version)] {
			continue
		}

		// The MFD lists itself; a saved MFD always does too.
		if err := t.deleteEntry(dir, dirs, e, report); err != nil {
			return err
		}

		// Deleting may move the directory's blocks: opened again.
		if dir, err = t.directory(dirs); err != nil || dir == nil {
			return err
		}
	}

	return nil
}

// missingDirectory is a saved directory the volume doesn't have: made
// when its parent was applied, else passed over with what's in it.
func (t *IncrementalTarget) missingDirectory(f *backup.File, parentDirs []string, name string, state *incrementalDirectory, report func(IncrementalEvent)) error {
	parentState := t.dirs[directoryPath(parentDirs)]

	parent, err := t.directory(parentDirs)
	if err != nil {
		return err
	}

	if parent == nil || parentState != nil && !parentState.applied {
		state.absent = true

		return nil
	}

	w := &volumeRestore{vol: t.vol, dev: t.dev, bm: t.bm, ib: t.ib, file: f, who: t.who}
	spec := filespec.Spec{Dirs: parentDirs, Name: name, Type: "DIR"}

	result, err := w.restoreDirectory(parent, spec, 1, RestoreOptions{}, RestoreResult{})
	if err != nil {
		return err
	}

	if !result.Created {
		return nil
	}

	// A directory made new is the saved one: applied, with nothing to
	// delete, and its backup date the saved one. Its other dates are new,
	// as a file restore's directories' are (unconfirmed: R03's [C] was
	// deleted before the volume was listed).
	state.applied = true

	dirs := append(append([]string(nil), parentDirs...), name)
	if err := t.stampDirectory(dirs, f.Backup); err != nil {
		return err
	}

	report(IncrementalEvent{Kind: IncrementalCreatedDirectory, Name: t.shown + "[" + directoryPath(dirs) + "]"})

	return nil
}

// directory opens the directory dirs names ([] the MFD), each level
// NAME.DIR;1 in the one above it: nil, with no error, for one the volume
// doesn't have.
func (t *IncrementalTarget) directory(dirs []string) (*volume.Directory, error) {
	dir, err := t.vol.OpenDirectory(ondisk.MasterFileDirectoryFid)
	if err != nil {
		return nil, err
	}

	for _, name := range dirs {
		e, err := dir.Lookup(name+".DIR", 1)
		if errors.Is(err, volume.ErrNotFound) {
			return nil, nil
		}

		if err != nil {
			return nil, err
		}

		if dir, err = t.vol.OpenDirectory(e.Fid); err != nil {
			// An entry that isn't a directory: as none.
			return nil, nil //nolint:nilerr // a .DIR entry that isn't a directory is no directory
		}
	}

	return dir, nil
}

// savedEntries are the names and versions a saved directory file lists.
func savedEntries(f *backup.File) (map[string]bool, error) {
	entries := map[string]bool{}
	data := f.Data()

	for at := 0; at+ondisk.BlockSize <= len(data); at += ondisk.BlockSize {
		block, err := ondisk.DecodeDirectoryBlock(data[at : at+ondisk.BlockSize])
		if err != nil {
			return nil, err
		}

		for _, e := range block {
			entries[entryKey(e.Name, e.Version)] = true
		}
	}

	return entries, nil
}

// entryKey is a directory entry's name and version as one string.
func entryKey(name string, version uint16) string {
	return fmt.Sprintf("%s;%d", strings.ToUpper(name), version)
}

// maxDirectoryDepth bounds a deletion's walk beneath a directory: ODS-2
// allows eight levels, and a damaged volume's loop must end.
const maxDirectoryDepth = 16

// deleteEntry deletes entry e of dir, the directory dirs names, and for a
// subdirectory what's in it first, reporting each file deleted.
func (t *IncrementalTarget) deleteEntry(dir *volume.Directory, dirs []string, e ondisk.DirEntry, report func(IncrementalEvent)) error {
	return t.deleteNamed(dir, t.shownDirectory(dirs), e, 0, report)
}

// shownDirectory is a directory as a deletion names it, "[A]" or
// "[000000]".
func (t *IncrementalTarget) shownDirectory(dirs []string) string {
	if len(dirs) == 0 {
		return "000000"
	}

	return directoryPath(dirs)
}

// deleteNamed deletes e from dir, shown as path ("000000", "A.SUB"); a
// subdirectory's files are deleted first, under path.NAME.
func (t *IncrementalTarget) deleteNamed(dir *volume.Directory, path string, e ondisk.DirEntry, depth int, report func(IncrementalEvent)) error {
	name := fmt.Sprintf("%s[%s]%s;%d", t.shown, path, e.Name, e.Version)

	err := t.deleteOne(dir, path, e, name, depth, report)

	var already *IncrementalDeleteError
	if err != nil && !errors.As(err, &already) {
		err = &IncrementalDeleteError{Name: name, Err: err}
	}

	return err
}

// deleteOne is deleteNamed's work, name the file as a message names it.
func (t *IncrementalTarget) deleteOne(dir *volume.Directory, path string, e ondisk.DirEntry, name string, depth int, report func(IncrementalEvent)) error {
	f, err := t.vol.OpenFID(e.Fid)
	if err != nil {
		// A stale entry: removed, with nothing to free.
		if rmErr := dir.Remove(e.Name, e.Version, t.bm, t.ib); rmErr != nil {
			return rmErr
		}

		report(IncrementalEvent{Kind: IncrementalDeleted, Name: name})

		return nil
	}

	creds := t.who.creds
	if !unchecked(creds) && (!needChange.allows(creds, t.vol, dir) || !may(creds, t.vol, &f.Header, security.Delete)) {
		return &DeniedError{Name: name}
	}

	if writerHas(t.vol, e.Fid) {
		return ErrACPAccessConflict
	}

	if f.Header.FileCharacteristics&ondisk.FchDirectory != 0 && depth < maxDirectoryDepth {
		sub, err := t.vol.OpenDirectory(e.Fid)
		if err == nil {
			subName := strings.TrimSuffix(strings.ToUpper(e.Name), ".DIR")

			for {
				inside, err := sub.List()
				if err != nil {
					return err
				}

				if len(inside) == 0 {
					break
				}

				if err := t.deleteNamed(sub, path+"."+subName, inside[0], depth+1, report); err != nil {
					return err
				}

				if sub, err = t.vol.OpenDirectory(e.Fid); err != nil {
					return err
				}
			}
		}
	}

	if err := volume.DeleteFile(dir, e.Name, e.Version, t.bm, t.ib); err != nil {
		return err
	}

	report(IncrementalEvent{Kind: IncrementalDeleted, Name: name})

	return nil
}

// restoreFile makes the saved file f in parent, or replaces the older
// file there of its name and version. It reports whether it did either.
func (t *IncrementalTarget) restoreFile(f *backup.File, parent *volume.Directory, dirs []string, fullName string, version uint16) (bool, error) {
	if version == 0 {
		return false, fmt.Errorf("%s: no version", f.Name)
	}

	saved, err := ondisk.DecodeRecAttr(f.RecordAttributes[:])
	if err != nil {
		return false, fmt.Errorf("%s: %w", f.Name, err)
	}

	owner := savedOwner(f.Owner)
	w := &volumeRestore{vol: t.vol, dev: t.dev, bm: t.bm, ib: t.ib, file: f, who: t.who}

	entry, err := parent.Lookup(fullName, version)
	if errors.Is(err, volume.ErrNotFound) {
		made, hold, err := createVersion(t.who, t.vol, parent, fullName, version, copiedAttributes(saved), t.bm, t.ib)
		if err != nil {
			return false, err
		}

		err = w.fill(made, saved, owner, true)
		releaseNewFile(hold, &err)

		if err != nil {
			_ = volume.DeleteFile(parent, fullName, version, t.bm, t.ib)

			return false, err
		}

		return true, w.setEntryLimit(parent, fullName)
	}

	if err != nil {
		return false, err
	}

	old, err := t.vol.OpenFID(entry.Fid)
	if err == nil {
		id, err := old.Header.Ident()
		if err != nil {
			return false, err
		}

		if uint64(id.BackupDate) >= f.Backup {
			return false, nil
		}

		creds := t.who.creds
		if !unchecked(creds) && (!needChange.allows(creds, t.vol, parent) || !may(creds, t.vol, &old.Header, security.Delete)) {
			return false, &DeniedError{Output: true, Name: t.shownFile(dirs, fullName, version)}
		}

		if t.vol.Accessed(entry.Fid) {
			return false, fmt.Errorf("%s;%d: %w", fullName, version, ErrACPAccessConflict)
		}
	}

	// The new file's header first, so it takes a new file ID, then the
	// old file deleted and the new one entered in its place.
	made, err := volume.CreateHeader(t.dev, t.ib, volume.NewFileHeader{
		Name:             fullName,
		Version:          version,
		Directory:        parent.File.Header.Fid,
		Characteristics:  f.Characteristics &^ (ondisk.FchMarkDel | ondisk.FchDirectory),
		RecordAttributes: copiedAttributes(saved),
		Owner:            &owner,
	})
	if err != nil {
		return false, err
	}

	if err := made.OpenForWrite(t.bm, t.ib); err != nil {
		return false, err
	}

	if err := w.fill(made, saved, owner, true); err != nil {
		_ = volume.DeleteHeader(t.dev, made.Header.Fid, t.bm, t.ib)

		return false, err
	}

	if err := volume.DeleteFile(parent, fullName, version, t.bm, t.ib); err != nil {
		return false, err
	}

	if parent, err = t.directory(dirs); err != nil {
		return false, err
	}

	if parent == nil {
		return false, fmt.Errorf("%s: %w", f.Name, volume.ErrNotFound)
	}

	if err := parent.Insert(fullName, version, made.Header.Fid, t.bm, t.ib); err != nil {
		return false, err
	}

	return true, w.setEntryLimit(parent, fullName)
}

// stampDirectory gives the directory dirs names the backup date backup.
func (t *IncrementalTarget) stampDirectory(dirs []string, backup uint64) error {
	dir, err := t.directory(dirs)
	if err != nil || dir == nil {
		return err
	}

	return volume.UpdateHeader(dir.File, func(_ *ondisk.FileHeader, id *ondisk.Ident) {
		id.BackupDate = vmstime.VMSTime(backup)
	})
}

// Finish ends the restore: the bitmaps are written.
func (t *IncrementalTarget) Finish() error {
	if err := t.bm.Flush(); err != nil {
		_ = t.ib.Flush() // the first error is the one reported

		return err
	}

	return t.ib.Flush()
}
