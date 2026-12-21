package rms

import (
	"cmp"
	"slices"
)

// This file has what DCL's commands can't do to a labeled tape's files,
// and how VMS 7.1 said so (testdata/rms200's C06): a tape's files are
// written one after another, each ending the volume, so none can be
// deleted, renamed, or given new attributes.

// deleteOnTape is DELETE of n's files on a tape: each one found is
// refused, FILNOTDEL over RMS$_IOP, as VMS 7.1 refused DELETE
// MUA0:V.TXT;1. As on a disk, a version is needed; a name with no
// wildcard is a lookup, the first match from the tape's place, which
// leaves the tape at it.
func (s *Session) deleteOnTape(n TapeName, specText string) error {
	if !n.HasVersion {
		return &VersionRequiredError{Spec: specText}
	}

	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return err
	}

	names := make([]string, len(files))
	for i, e := range files {
		names[i] = n.Spec(e.Name, e.Version)
	}

	return &NotDeletedError{Names: names, Reason: rmsIOP}
}

// purgeOnTape is PURGE of n's files on a tape (every file when n names
// none): the versions of each name past the keep newest are refused,
// FILNOTPUR over RMS$_IOP each, as VMS 7.1's PURGE MUA0: refused the two
// older of three V.TXT;1 files. Files of the same version are taken in
// the order on the tape, the first kept (unconfirmed which VMS kept: the
// names it showed are the same).
func (s *Session) purgeOnTape(n TapeName, keep uint16) error {
	if n.Name == "" {
		n.Name = "*"
	}

	if n.Type == "" {
		n.Type = "*"
	}

	n.Version, n.HasVersion = "*", true

	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return err
	}

	// Each name's versions, newest first, in the order the names came.
	var (
		order    []string
		versions = map[string][]TapeEntry{}
	)

	for _, e := range files {
		if _, seen := versions[e.Name]; !seen {
			order = append(order, e.Name)
		}

		versions[e.Name] = append(versions[e.Name], e)
	}

	var names []string

	for _, name := range order {
		v := versions[name]
		slices.SortStableFunc(v, func(a, b TapeEntry) int { return cmp.Compare(b.Version, a.Version) })

		for _, e := range v[min(int(keep), len(v)):] {
			names = append(names, n.Spec(e.Name, e.Version))
		}
	}

	if len(names) == 0 {
		return nil
	}

	return &NotDeletedError{Names: names, Reason: rmsIOP}
}

// renameOnTape is RENAME of input's files when input names a labeled
// tape's, and ok false when it doesn't: each file found is refused at
// the $RENAME, OPENIN over RMS$_IOP, named with the default directory and
// its version as VMS 7.1's RENAME MUA0:F80.DAT MUA0:G80.DAT named it
// ("MUA0:[RMS200]F80.DAT;1"); none found is a search's RMS$_FNF. The new
// name isn't looked at (unconfirmed: VMS's refusal came first for a new
// name on the same tape).
func (s *Session) renameOnTape(input string) (refused []RenamedFile, ok bool) {
	n, ok := s.TapeNameOf(input)
	if !ok {
		return nil, false
	}

	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		return []RenamedFile{{Old: n.OpenSpec(n.File(), 0), Status: rmsFileNotFound, STV: rmsFileNotFound, Stage: RenameSearching}}, true
	}

	for _, e := range files {
		refused = append(refused, RenamedFile{Old: n.OpenSpec(e.Name, e.Version), Status: rmsIOP, Stage: RenameRenaming})
	}

	return refused, true
}
