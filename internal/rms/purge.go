package rms

import (
	"fmt"
	"slices"
	"sort"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// This file implements docs/planning/PHASE-23 - Files-11 console cmds.md subtask
// 7: PURGE, the operator-
// console command that trims every name a file specification matches down
// to its N most recent surviving versions. Its behavioral reference is the
// sibling ods2 module's own cmd/ods2/internal/session/purge.go (read-only,
// per this phase's own "behavioral spec, not code to link against" framing
// -- see docs/planning/PHASE-23 - Files-11 console cmds.md's "Why this phase
// looks different from most others"); Session.Purge below follows that file's
// shape closely (the same "*.* means everything", the same forced ";*" version
// override, the same group-by-directory/PurgeVersions loop, the same deferred
// bitmap flush) without being a literal port, since ods2's own session.Session
// type lives in an internal/ package this module isn't allowed to import.
//
// # A note for a reader new to VMS
//
// PURGE is DELETE's "housekeeping" cousin: instead of naming one exact
// version to remove, it looks at every name a (possibly wildcarded) file
// specification matches and keeps only the N newest versions of each,
// deleting the rest -- the everyday way a VMS user cleans up the pile of
// numbered backup versions a text editor or compiler leaves behind, without
// having to know or type each individual version number. Because of this,
// PURGE deliberately ignores any version a typed spec happens to include
// (see Purge's own doc comment below) -- unlike DELETE, where the version
// is the whole point.

// Purge trims every distinct name specText matches down to its keep most
// recent surviving versions (volume.PurgeVersions does the actual survivor
// selection and deletion), and returns the distinct "NAME.TYPE" names it
// deleted -- enough for PURGE/LOG to name each (internal/dclcmd's
// showPurged; PURGE without /LOG says nothing, as VMS's does).
//
// An empty specText defaults to "*.*" (every name in the current default
// directory), the same convenience default DIRECTORY itself uses. Whatever
// version selector specText's own text happens to carry is overridden
// outright (not rejected as an error the way DELETE rejects a missing
// version) -- PURGE always considers every surviving version of a matched
// name, regardless of what, if anything, was typed after a ";".
//
// keep must be at least 1; a caller wanting to remove every version of a
// name should use Delete's own ";*" version selector instead (matching
// real VMS's convention that DELETE, not PURGE, is the tool for removing
// everything).
func (s *Session) Purge(specText string, keep uint16) (purged []DeletedFile, err error) {
	return s.PurgeSelected(specText, keep, FileSelection{})
}

// PurgeSelected is Purge of the versions sel selects (PURGE's file
// selection qualifiers), counted as VMS 7.1's PURGE counted them
// (purgeVersions): the newest version always counts toward keep, and
// an older one counts only if sel takes it. A version sel leaves out is
// never deleted.
func (s *Session) PurgeSelected(specText string, keep uint16, sel FileSelection) (purged []DeletedFile, err error) {
	if keep == 0 {
		return nil, fmt.Errorf("purge: %w", &InvalidLimitError{Limit: keep})
	}

	if specText == "" {
		specText = "*.*"
	}

	if n, ok := s.TapeNameOf(specText); ok {
		return nil, s.purgeOnTape(n, keep)
	}

	// A search list purges in each of its elements (User's Manual
	// §11.7.1).
	err = s.eachSpec(specText, func(vol *volume.Volume, r resolvedSpec) error {
		files, err := s.purgeOnVolume(vol, r, keep, sel)
		purged = append(purged, files...)

		return err
	})
	if err != nil {
		return purged, fmt.Errorf("purge: %w", err)
	}

	return purged, nil
}

// purgeOnVolume is Purge for one resolved spec on one volume, returning
// the files it purged (even when it fails partway). Only the versions
// sel selects are considered (PurgeSelected).
//
// Each version purged needs D, and its directory R and W (access.go): one
// the process may not delete is passed over, and the others purged, as
// VMS 7.1's PURGE did, and the versions passed over are a
// *NotDeletedError at the end (the probe's A.4).
func (s *Session) purgeOnVolume(vol *volume.Volume, r resolvedSpec, keep uint16, sel FileSelection) (purged []DeletedFile, err error) {
	spec := r.Spec
	spec.Version = "*"

	if len(vol.Devices) != 1 {
		return nil, fmt.Errorf("%s is a %d-device volume set; PURGE only supports a single-device volume", spec.Device, len(vol.Devices))
	}

	dev := vol.Devices[0]

	// A name that matches no file, or a directory that isn't there, is a
	// *NotFoundError, as VMS 7.1's PURGE said SEARCHFAIL of it
	// (testdata/msg157's F06).
	matches, err := s.globChecked(vol, spec)
	if _, denied := IsDenied(err); denied {
		return nil, err
	}

	if err != nil || len(matches) == 0 {
		return nil, &NotFoundError{Spec: spec.String()}
	}

	// Which versions the file selection qualifiers take (purgeVersions
	// counts with them).
	selected := make(map[ondisk.Fid]bool, len(matches))
	for _, m := range selectMatches(vol, matches, sel) {
		selected[m.Fid] = true
	}

	creds := s.Identity()

	var (
		refused []string
		locked  map[string]bool
	)

	defer func() {
		if err == nil && len(refused) > 0 {
			err = &NotDeletedError{Names: refused, Locked: locked}
		}
	}()

	bm, err := dev.Bitmap()
	if err != nil {
		return nil, err
	}

	ib, err := dev.IndexBitmap()
	if err != nil {
		return nil, err
	}

	// Flushed once, however this function returns -- see deleteOnVolume's
	// identical pattern (delete.go) and doc comment for why a deferred
	// flush (rather than one only on the success path) is correct here
	// too: a PURGE that trims some names before failing on a later one
	// still keeps whatever storage it already freed.
	defer func() {
		if flushErr := bm.Flush(); flushErr != nil && err == nil {
			err = flushErr
		}

		if flushErr := ib.Flush(); flushErr != nil && err == nil {
			err = flushErr
		}
	}()

	for _, group := range groupMatchesByDir(matches) {
		dir, dirErr := filespec.ResolveDirectory(vol, group.dirs)
		if dirErr != nil {
			return purged, dirErr
		}

		dirAllowed := needChange.allows(creds, vol, dir)

		for _, name := range distinctNames(group.matches) {
			doomed := purgeVersions(group.matches, name, keep, selected)
			if len(doomed) == 0 {
				continue
			}

			// Each version is deleted in turn, newest first, as VMS
			// 7.1's PURGE did (testdata/sel139's P03), its blocks read
			// first.
			for _, version := range doomed {
				i := slices.IndexFunc(group.matches, func(m filespec.Match) bool {
					return m.Name+"."+m.Type == name && m.Version == version
				})
				m := group.matches[i]

				// Between two files the machine may be given up
				// (yield.go), after which the directory is opened again.
				if len(purged)+len(refused) > 0 && s.yieldPoint() {
					if err := reopenDirectory(vol, &dir); err != nil {
						return purged, err
					}
				}

				d := DeletedFile{Name: m.Name, Type: m.Type, Version: m.Version, Full: r.shownFile(m)}

				// /CONFIRM: a version passed over is kept (it was
				// already counted out of the versions keep keeps). The
				// question is DELETE's (testdata/sel139's K07).
				if !sel.Confirm.Confirm("DELETE " + d.Full) {
					continue
				}

				f, openErr := vol.OpenFID(m.Fid)
				if openErr == nil {
					d.Blocks = f.Header.RecordAttributes.HighestBlock
				}

				if !dirAllowed || openErr == nil && !unchecked(creds) && !may(creds, vol, &f.Header, security.Delete) {
					refused = append(refused, d.Full)

					continue
				}

				// A version a writer has open stays (delete.go's
				// writerHas); one only read goes.
				if writerHas(vol, m.Fid) {
					refused = append(refused, d.Full)
					locked = lockedName(locked, d.Full)

					continue
				}

				if sel.Erase && openErr == nil {
					if eraseErr := eraseBeforeDelete(f); eraseErr != nil {
						return purged, eraseErr
					}
				}

				if delErr := volume.DeleteFile(dir, name, version, bm, ib); delErr != nil {
					return purged, fmt.Errorf("volume: purging %s: %w", name, delErr)
				}

				purged = append(purged, d)
				sel.Confirm.acted(d)
			}
		}
	}

	return purged, nil
}

// InvalidLimitError reports a /LIMIT value PURGE can't use -- currently
// just zero (volume.PurgeVersions' own doc comment explains why: "DELETE
// NAME;*" is the correct way to remove every version of a name, not
// "PURGE/KEEP=0"). Given its own type (matching NotMountedError/
// VersionRequiredError's own reasoning elsewhere in this package), the
// console layer can report this as a distinct VMS status (DCL's IVVALU)
// rather than lumping it in with an ordinary malformed file specification.
type InvalidLimitError struct {
	Limit uint16
}

func (e *InvalidLimitError) Error() string {
	return fmt.Sprintf("rms: /LIMIT=%d is invalid; must be at least 1 (DELETE NAME;* removes every version)", e.Limit)
}

// purgeVersions returns the versions of name in matches that a purge
// keeping keep versions deletes, newest first. It counts as VMS 7.1's
// PURGE did with the file selection qualifiers (testdata/sel139's P01 to
// P08): walking the versions newest first, the newest always counts as
// kept, selected or not; an older version the selection leaves out is
// neither counted nor deleted; each one it takes counts, and is deleted
// once the count passes keep. With no selection, every version counts,
// and all but the newest keep are deleted.
func purgeVersions(matches []filespec.Match, name string, keep uint16, selected map[ondisk.Fid]bool) []uint16 {
	var versions []filespec.Match

	for _, m := range matches {
		if m.Name+"."+m.Type == name {
			versions = append(versions, m)
		}
	}

	sort.Slice(versions, func(i, j int) bool { return versions[i].Version > versions[j].Version })

	var (
		doomed []uint16
		count  int
	)

	for i, m := range versions {
		if i > 0 && !selected[m.Fid] {
			continue
		}

		count++

		if count > int(keep) {
			doomed = append(doomed, m.Version)
		}
	}

	return doomed
}

// distinctNames returns matches' combined "NAME.TYPE" names with
// duplicates removed, in first-seen order -- Glob's flat match list has one
// entry per surviving version, so a name with several surviving versions
// appears several times, but volume.PurgeVersions only needs to be called
// once per distinct name (it resolves every version itself via
// Directory.List internally), matching ods2's own identically named,
// identically shaped helper in its purge.go.
func distinctNames(matches []filespec.Match) []string {
	seen := make(map[string]bool, len(matches))
	names := make([]string, 0, len(matches))

	for _, m := range matches {
		full := m.Name + "." + m.Type
		if !seen[full] {
			seen[full] = true

			names = append(names, full)
		}
	}

	return names
}
