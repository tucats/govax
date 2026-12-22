package rms

import (
	"errors"
	"strings"

	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// SET FILE/REMOVE and SET FILE/ENTER (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 19): a file's directory entry taken away
// with the file left, and another entry made for it, as the DCL
// Dictionary gives them. Each is the ACP's: an entry removed without the
// file (IO$_DELETE without IO$M_DELETE, ACPDelete) and an existing file
// entered (IO$_CREATE without IO$M_CREATE, ACPEnter).
//
// A file whose entry is removed from the directory its back link names
// has its back link cleared, as VMS 7.1's ACP left it: inc202's
// [B]LOST.TXT, made with SET FILE/REMOVE, had back link (0,0,0)
// (testdata/inc202's vax/source.dsk). A file entered with no back link
// gets the directory it's entered in (unconfirmed).

// ErrSameVolume is SET FILE/ENTER given an alias on another volume than
// the file's: an entry names a file of its own volume.
var ErrSameVolume = errors.New("rms: an alias must be on the file's own volume")

// RemoveEntry removes the directory entry the file was found by, leaving
// the file itself, which no longer has that name: SET FILE/REMOVE. The
// process needs R and W on the directory, as the ACP wants for any entry
// removed (a *DeniedError if not); a reserved file's entry is
// ErrACPProtected, and a volume mounted /NOWRITE ErrACPWriteLocked.
func (o *SecurityObject) RemoveEntry() error {
	if o.parent == nil {
		return ErrACPNoSuchFile
	}

	if !o.writable {
		return ErrACPWriteLocked
	}

	dir, err := o.parent.Directory()
	if err != nil {
		return err
	}

	if !needChange.allows(o.creds, o.vol, dir) {
		return &DeniedError{Name: o.Name}
	}

	if o.file.Header.Fid.Number() <= uint32(o.vol.Devices[0].Home.ReservedFiles) {
		return ErrACPProtected
	}

	bm, ib, err := deviceBitmaps(o.vol.Devices[0])
	if err != nil {
		return err
	}

	if err := dir.Remove(o.match.Name+"."+o.match.Type, o.match.Version, bm, ib); err != nil {
		return err
	}

	if err := clearBacklink(o.vol, o.file.Header.Fid, dir.Header.Fid); err != nil {
		return err
	}

	return flushBitmaps(bm, ib)
}

// clearBacklink clears the back link of the file fid when it names the
// directory dir, whose entry for the file has gone.
func clearBacklink(vol *volume.Volume, fid, dir ondisk.Fid) error {
	f, err := vol.OpenFID(fid)
	if err != nil {
		return err
	}

	if !sameFileID(f.Header.Backlink, dir) {
		return nil
	}

	return volume.UpdateHeader(f, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		h.Backlink = ondisk.Fid{}
	})
}

// setMissingBacklink gives the file fid the back link dir when it has
// none.
func setMissingBacklink(vol *volume.Volume, fid, dir ondisk.Fid) error {
	f, err := vol.OpenFID(fid)
	if err != nil {
		return err
	}

	if !f.Header.Backlink.IsZero() {
		return nil
	}

	return volume.UpdateHeader(f, func(h *ondisk.FileHeader, _ *ondisk.Ident) {
		h.Backlink = dir
	})
}

// EnterAlias enters the file o is in a directory as alias, another name
// for it: SET FILE/ENTER=alias. alias is a file specification, its
// omitted device and directory the default's and its omitted name and
// type the file's (unconfirmed); its version, when it gives none, is the
// next in the directory. The entry made is returned as a user sees
// it ("DUA2:[B]NEW.TXT;1"). The directory must exist (a *DCLFileError
// with RMS$_DNF), be on the file's volume (ErrSameVolume), and give the
// process R and W (ErrNoPrivilege); a name and version already there is
// ErrACPDuplicate.
func (s *Session) EnterAlias(o *SecurityObject, alias string) (string, error) {
	defaults := s.Default
	defaults.Name, defaults.Type = o.match.Name, o.match.Type

	specs, err := expandSpec(s.Logicals, alias, defaults)
	if err != nil {
		return "", err
	}

	r := specs[0]

	vol, spec, err := s.mounted(r)
	if err != nil {
		return "", err
	}

	if vol != o.vol {
		return "", ErrSameVolume
	}

	if spec.Recursive || strings.ContainsAny(spec.Name+spec.Type+spec.Version+strings.Join(spec.Dirs, "."), "*%") {
		return "", newDCLFileError(fullName(s, alias), rmsWildcardError)
	}

	dir, err := filespec.ResolveDirectory(vol, spec.Dirs)
	if err != nil {
		return "", newDCLFileError(r.shownDir(spec.Dirs), rmsDirNotFound)
	}

	name := spec.Name + "." + spec.Type
	if v := strings.TrimPrefix(spec.Version, ";"); v != "" && v != "0" {
		name += ";" + v
	}

	entered, err := s.Mounts.ACPEnterAs(o.creds, spec.Device, fileIDFrom(dir.Header.Fid), name, fileIDFrom(o.file.Header.Fid), false)
	if err != nil {
		return "", err
	}

	return r.shownDir(spec.Dirs) + entered, nil
}
