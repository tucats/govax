package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/rms"
)

// An incremental save's selection (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 3), as VMS 7.1's BACKUP made it
// (testdata/inc202's N01 to N04).
//
// /SINCE=BACKUP takes a file whose date (/MODIFIED's, the revision date,
// by default) is later than its own backup date, and a file never backed
// up. /RECORD gives each file saved, its directory files included, the
// time the save began as its backup date, so the next /SINCE=BACKUP
// passes over what hasn't changed since (N03).
//
// VMS 7.0 and 7.1 saved "all files and subdirectories under directories
// that had been modified" (the System Management Utilities Reference
// Manual's /NOINCREMENTAL): a directory file the search finds whose date
// passes /SINCE brings in everything beneath it, the files' dates not
// tested; /EXCLUDE and /BY_OWNER still are. N04 showed it: on a volume
// never backed up, a file just recorded with /RECORD was saved again,
// its directory, and the MFD, having no backup date. Adding or removing
// a directory's entries doesn't revise the directory file (N01: [A]'s
// new file left A.DIR's revision date alone), so a directory is modified
// by what changes its own header: made new, renamed, its protection
// changed. The rule is applied with /SINCE and the /MODIFIED date, the
// one the probe tried (unconfirmed for /CREATED, /EXPIRED, and /BACKUP).
// Version 7.2's /NOINCREMENTAL, which turns it off, is not VMS 7.1's.
//
// The search finds a directory file before the files in it (rms's
// SaveSearch walks each directory as it meets its entry), so a directory
// is known modified by the time its files come.

// changedSinceBackup reports whether file's date of kind is later than
// its backup date, or it was never backed up: /SINCE=BACKUP's test.
func changedSinceBackup(file rms.SelectFile, kind rms.DateKind) bool {
	if file.Backup == 0 {
		return true
	}

	date := file.Revised

	switch kind {
	case rms.DateCreated:
		date = file.Created
	case rms.DateExpired:
		date = file.Expires
	case rms.DateBackup:
		date = file.Backup
	}

	return date > file.Backup
}

// sinceModified reports whether the selection takes everything under a
// modified directory: /SINCE, a date or BACKUP, on the /MODIFIED date.
func (f saveFilter) sinceModified() bool {
	return (f.sel.Since != 0 || f.sinceBackup) && f.sel.Date == rms.DateModified
}

// noteDirectory records the directory file name, with attributes a, as
// modified when its date passes the selection.
func (s *backupSave) noteDirectory(name string, a backup.Attributes) {
	if !s.filter.sinceModified() {
		return
	}

	dated := s.filter
	dated.sel.Exclude, dated.sel.Owner = nil, nil

	if !dated.takes(a) {
		return
	}

	if spec, ok := directorySpec(name); ok {
		if s.modified == nil {
			s.modified = map[string]bool{}
		}

		s.modified[spec] = true
	}
}

// underModified reports whether the file name is in a modified
// directory, or under one.
func (s *backupSave) underModified(name string) bool {
	if len(s.modified) == 0 {
		return false
	}

	device, dirs, ok := fileDirectory(name)
	if !ok {
		return false
	}

	for n := len(dirs); n >= 0; n-- {
		if s.modified[device+directoryText(dirs[:n])] {
			return true
		}
	}

	return false
}

// fileDirectory splits a file's full name ("DUA2:[A.SUB]X.TXT;1") into
// its device ("DUA2:") and its directory's components (A, SUB; none for
// [000000]).
func fileDirectory(name string) (device string, dirs []string, ok bool) {
	open := strings.IndexAny(name, "[<")
	if open < 0 {
		return "", nil, false
	}

	dir, _, _ := rms.SplitDirectory(name[open:])
	dirs = rms.DirectoryComponents(dir)

	if len(dirs) == 1 && dirs[0] == "000000" {
		dirs = nil
	}

	return strings.ToUpper(name[:open]), dirs, true
}

// directorySpec is the directory a directory file names: [A]SUB.DIR;1's
// [A.SUB], [000000]A.DIR;1's [A], and the MFD's, [000000]000000.DIR;1,
// [000000].
func directorySpec(name string) (string, bool) {
	device, dirs, ok := fileDirectory(name)
	if !ok {
		return "", false
	}

	_, rest, _ := rms.SplitDirectory(name[strings.IndexAny(name, "[<"):])
	base, _, _ := strings.Cut(rest, ".")
	base = strings.ToUpper(base)

	if base != "000000" || len(dirs) != 0 {
		dirs = append(dirs, base)
	}

	return device + directoryText(dirs), true
}

// directoryText is a directory's specification from its components,
// [000000] for none.
func directoryText(dirs []string) string {
	if len(dirs) == 0 {
		return "[000000]"
	}

	return "[" + strings.ToUpper(strings.Join(dirs, ".")) + "]"
}
