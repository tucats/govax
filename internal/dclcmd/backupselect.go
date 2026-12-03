package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// BACKUP's /SELECT and /EXCLUDE on an input save set (docs/planning/PHASE-69 -
// backup save sets.md, subtask 9): file specifications matched against
// the names the save set holds ("[B69.SUB1]A.TXT;1"), not against a
// directory on a volume, so they are matched here as text.
//
// The manual's rules (System Management Utilities Reference Manual, 7.3.3,
// and /SELECT): any DCL wildcard may be used; an omitted name, type, or
// version is "*"; and ";" (the latest version) and ";-n" match every
// version. What VMS V7.1 did with them (testdata/backup69's log): a
// specification with no directory matches files in any directory
// (/SELECT=*.TXT restored [B69]ACL.TXT and [B69.SUB1]A.TXT, and
// /EXCLUDE=*.DAT left out [B69.SUB1]MEDIUM.DAT); a device is ignored.
//
// A restore to [dir...] carries part of each file's directory below dir
// (7.3.3): with /SELECT, "only the ellipsis portion of the selected file
// specification". So /SELECT=[B69.SUB1...] restored [B69.SUB1.SUB2]B.TXT
// to [R3.SUB2], and /SELECT=*.TXT, taken as [*...]*.TXT, restored
// [B69.SUB1]A.TXT to [R5.SUB1]: the "*" matched B69, which isn't carried.

// savedName is a name a save set holds, split: "[B69.SUB1]A.TXT;1".
type savedName struct {
	dirs               []string
	name, typ, version string
}

// parseSavedName splits a saved file's name.
func parseSavedName(text string) savedName {
	var s savedName

	dir, rest, _ := rms.SplitDirectory(strings.ToUpper(text))
	s.dirs = rms.DirectoryComponents(dir)

	name, version, _ := strings.Cut(rest, ";")
	s.name, s.typ, _ = strings.Cut(name, ".")
	s.version = version

	return s
}

// match reports whether p matches the saved name s, and the components of
// s's directory its ellipses matched (rms.NamePattern's Match).
func match(p rms.NamePattern, s savedName) ([]string, bool) {
	return p.Match(s.dirs, s.name, s.typ, s.version)
}

// backupSelection is a restore's /SELECT and /EXCLUDE.
type backupSelection struct {
	selects, excludes []rms.NamePattern
}

// newBackupSelection parses /SELECT's and /EXCLUDE's values.
func newBackupSelection(selects, excludes []string) backupSelection {
	var b backupSelection

	for _, s := range selects {
		b.selects = append(b.selects, rms.ParseNamePattern(s))
	}

	for _, e := range excludes {
		b.excludes = append(b.excludes, rms.ParseNamePattern(e))
	}

	return b
}

// selected reports whether the saved file name is restored, and the part
// of its directory a restore to [dir...] carries below dir: all of it
// without /SELECT ("[* . . . ] ... carr[ies] over the entire directory
// name from the first level on"), and with it the part the first
// matching specification's ellipses matched.
func (b backupSelection) selected(name string) ([]string, bool) {
	s := parseSavedName(name)

	for _, e := range b.excludes {
		if _, ok := match(e, s); ok {
			return nil, false
		}
	}

	if len(b.selects) == 0 {
		return s.dirs, true
	}

	for _, p := range b.selects {
		if carried, ok := match(p, s); ok {
			return carried, true
		}
	}

	return nil, false
}
