package rms

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// The file selection qualifiers (docs/planning/PHASE-139 - file selection
// qualifiers.md). Every DCL command that takes a wildcard list of files
// on VMS -- DIRECTORY, DELETE, PURGE, COPY, RENAME, TYPE, PRINT, SUBMIT,
// SET FILE, SET and SHOW SECURITY, and BACKUP's input -- chooses among
// the files its search finds with the same qualifiers (OpenVMS DCL
// Dictionary, each command's entry):
//
//   - /EXCLUDE=(filespec[,...]): files left out by name;
//   - /BY_OWNER[=uic]: only files with that owner;
//   - /SINCE[=time] and /BEFORE[=time]: only files dated on or after,
//     or before, the time;
//   - /CREATED, /MODIFIED, /EXPIRED, /BACKUP: which of a file's four
//     dates /SINCE and /BEFORE test, at most one of them.
//
// FileSelection is those qualifiers, read; Selects applies them to one
// file. Each command's search calls selectMatches on what its wildcard
// search found, so the rules live here once, whatever the command.

// DateKind is which of a file's dates /SINCE and /BEFORE test. A DCL
// command's default is DateCreated ("If you specify none of these four
// time qualifiers, the default is the /CREATED qualifier"); BACKUP's is
// DateModified, its own manual's.
type DateKind int

const (
	DateCreated DateKind = iota
	DateModified
	DateExpired
	DateBackup
)

// FileSelection is a command's file selection qualifiers. The zero value
// selects every file.
type FileSelection struct {
	// Exclude are /EXCLUDE's specifications.
	Exclude []NamePattern

	// Owner is /BY_OWNER's UIC, nil when it isn't given.
	Owner *OwnerPattern

	// Since and Before are /SINCE's and /BEFORE's times, in VMS's 64-bit
	// time (100-nanosecond ticks since 17-NOV-1858), 0 when not given;
	// Date is the date of each file they test.
	Since, Before uint64
	Date          DateKind

	// Confirm is /CONFIRM, asked about each file the rest of the
	// selection takes, just before the command acts on it; nil when not
	// given.
	Confirm *Confirmer

	// NeverSetBefore is BACKUP's rule for a date never set (a file never
	// backed up, one with no expiration date): it is before every time,
	// so /BEFORE takes it and /SINCE doesn't (System Management
	// Utilities Reference Manual, BACKUP/BACKUP). Without it, the DCL
	// commands' rule: /SINCE and /BEFORE never take such a file (VMS
	// 7.1, testdata/sel139's D07, D09, X11).
	NeverSetBefore bool

	// Erase is DELETE's and PURGE's /ERASE: each file the selection takes
	// is erased as it's deleted, its blocks written over before they're
	// freed, whatever the file's and the volume's erase characteristics
	// (eraseBeforeDelete). It chooses nothing.
	Erase bool
}

// SelectFile is what a FileSelection needs to know of one file: its name
// and its header's owner and dates (VMS times, 0 for a date never set,
// such as the backup date of a file never backed up).
type SelectFile struct {
	Dirs       []string
	Name, Type string
	Version    string

	Owner                             uint32
	Created, Revised, Expires, Backup uint64
}

// Empty reports whether the selection selects every file, so that a
// search need not read any header.
func (sel FileSelection) Empty() bool {
	return len(sel.Exclude) == 0 && !sel.needsHeader()
}

// needsHeader reports whether the selection tests anything only a file's
// header holds: its owner or a date.
func (sel FileSelection) needsHeader() bool {
	return sel.Owner != nil || sel.Since != 0 || sel.Before != 0
}

// Excludes reports whether one of /EXCLUDE's specifications names the
// file.
func (sel FileSelection) Excludes(f SelectFile) bool {
	for _, p := range sel.Exclude {
		if _, ok := p.Match(f.Dirs, f.Name, f.Type, f.Version); ok {
			return true
		}
	}

	return false
}

// Selects reports whether the selection takes the file: no /EXCLUDE
// names it, its owner is /BY_OWNER's, and the date Date picks is on or
// after /SINCE and before /BEFORE.
//
// A date never set (0) is taken by neither /SINCE nor /BEFORE, as VMS
// 7.1's DCL commands did with a file never backed up or with no
// expiration date; with NeverSetBefore, BACKUP's rule, it is before every
// time instead.
func (sel FileSelection) Selects(f SelectFile) bool {
	if sel.Excludes(f) {
		return false
	}

	if sel.Owner != nil && !sel.Owner.Matches(f.Owner) {
		return false
	}

	date := f.date(sel.Date)

	if date == 0 && (sel.Since != 0 || sel.Before != 0) {
		return sel.NeverSetBefore && sel.Since == 0
	}

	if sel.Since != 0 && date < sel.Since {
		return false
	}

	if sel.Before != 0 && date >= sel.Before {
		return false
	}

	return true
}

// date is the file's date of the kind given.
func (f SelectFile) date(kind DateKind) uint64 {
	switch kind {
	case DateModified:
		return f.Revised
	case DateExpired:
		return f.Expires
	case DateBackup:
		return f.Backup
	default:
		return f.Created
	}
}

// selectMatches is the matches of a search on vol that sel selects, in
// their order. A file's header is read only when sel tests its owner or
// a date; a header that can't be read leaves its file out (it can't be
// shown to be selected).
func selectMatches(vol *volume.Volume, matches []filespec.Match, sel FileSelection) []filespec.Match {
	if sel.Empty() {
		return matches
	}

	kept := make([]filespec.Match, 0, len(matches))

	for _, m := range matches {
		f := matchSelectFile(m)

		if sel.needsHeader() {
			file, err := vol.OpenFID(m.Fid)
			if err != nil {
				continue
			}

			headerSelectFile(&f, file)
		}

		if sel.Selects(f) {
			kept = append(kept, m)
		}
	}

	return kept
}

// selectFound is selectMatches for a command that needs a file: none
// found is a *NotFoundError for spec, and files found that sel leaves out
// every one of are one marked LeftOut.
func selectFound(vol *volume.Volume, matches []filespec.Match, sel FileSelection, spec string) ([]filespec.Match, error) {
	if len(matches) == 0 {
		return nil, &NotFoundError{Spec: spec}
	}

	matches = selectMatches(vol, matches, sel)
	if len(matches) == 0 {
		return nil, &NotFoundError{Spec: spec, LeftOut: true}
	}

	return matches, nil
}

// matchSelectFile is a search's match as a SelectFile, its name only.
func matchSelectFile(m filespec.Match) SelectFile {
	return SelectFile{Dirs: m.Dirs, Name: m.Name, Type: m.Type, Version: strconv.Itoa(int(m.Version))}
}

// headerSelectFile fills in f's owner and dates from the file's header.
func headerSelectFile(f *SelectFile, file *volume.File) {
	f.Owner = uicValue(file.Header.Owner)

	if id, err := file.Header.Ident(); err == nil {
		f.Created = uint64(id.CreationDate)
		f.Revised = uint64(id.RevisionDate)
		f.Expires = uint64(id.ExpirationDate)
		f.Backup = uint64(id.BackupDate)
	}
}

// HostSelectFile is a host file as a file selection sees it (TYPE/HOST,
// COPY's host input): its name and type from its base name, version 1,
// in no directory; its one date, its modification time, stands for all
// four of a volume file's, and its owner is owner, the process's UIC. A
// host file has neither a VMS owner nor four dates; this is govax's
// choice (docs/planning/PHASE-139 - file selection qualifiers.md,
// Decision 7).
func HostSelectFile(a hfs.Attributes, owner uint32) SelectFile {
	name, typ := filepath.Base(a.Path), ""
	if i := strings.LastIndex(name, "."); i >= 0 {
		name, typ = name[:i], name[i+1:]
	}

	when := uint64(vmstime.FromTime(a.Revised))

	return SelectFile{
		Name: strings.ToUpper(name), Type: strings.ToUpper(typ), Version: "1",
		Owner:   owner,
		Created: when, Revised: when, Expires: when, Backup: when,
	}
}

// OwnerPattern is /BY_OWNER's UIC: a group and a member, either of which
// may be "*", any.
type OwnerPattern struct {
	Group, Member       uint16
	AnyGroup, AnyMember bool
}

// Matches reports whether uic, its group in the high word, is one the
// pattern names.
func (p OwnerPattern) Matches(uic uint32) bool {
	return (p.AnyGroup || uint16(uic>>16) == p.Group) && (p.AnyMember || uint16(uic) == p.Member)
}

// NamePattern is one /EXCLUDE specification (or one of BACKUP's /SELECT
// specifications), upper case, matched against a file's directory, name,
// type, and version as text.
//
// The manual's rules (DCL Dictionary, /EXCLUDE; System Management
// Utilities Reference Manual, BACKUP 7.3.3): a directory may be given but
// not a device; any DCL wildcard may be used; an omitted name, type, or
// version is "*"; and a relative version, ";-n", or the latest, ";" or
// ";0", matches every version ("you cannot use relative version numbers
// to exclude a specific version"). A specification with no directory
// matches files in any directory, as VMS V7.1's BACKUP did
// (testdata/backup69: /EXCLUDE=*.DAT left out [B69.SUB1]MEDIUM.DAT); a
// device is ignored. A type given as a period alone ("NOTYPE.") is an
// empty type, not an omitted one: VMS 7.1's DIRECTORY/EXCLUDE=NOTYPE.
// listed NOTYPE.JOU (testdata/edt171b's J03).
type NamePattern struct {
	// dirs are the directory's components, each possibly wild, with
	// Ellipsis for "..."; anyDir is a specification with no
	// directory, which is [*...].
	dirs   []string
	anyDir bool

	name, typ, version string
}

// Ellipsis stands for "..." among the directory components
// DirectoryComponents returns.
const Ellipsis = "\x00"

// ParseNamePattern parses one /EXCLUDE (or /SELECT) value.
func ParseNamePattern(text string) NamePattern {
	return ParseNamePatternIn(text, nil)
}

// ParseNamePatternIn is ParseNamePattern with a relative directory,
// "[.SUB]" or "[-]", taken from base, the default directory's components:
// VMS 7.1's DIRECTORY/EXCLUDE=[.SUB]*.* in [SEL139W] left out
// [SEL139W.SUB] (testdata/sel139's D47).
func ParseNamePatternIn(text string, base []string) NamePattern {
	text = strings.ToUpper(strings.TrimSpace(text))

	// A device names nothing a pattern matches.
	if i := strings.Index(text, ":"); i >= 0 && !strings.ContainsAny(text[:i], "[<") {
		text = text[i+1:]
	}

	var p NamePattern

	if dir, rest, ok := SplitDirectory(text); ok {
		p.dirs = relativeComponents(dir, base)
		text = rest
	} else {
		p.anyDir = true
		p.dirs = []string{"*", Ellipsis}
	}

	name, version, _ := strings.Cut(text, ";")
	name, typ, dotted := strings.Cut(name, ".")

	p.name, p.typ, p.version = orStar(name), orStar(typ), orStar(version)

	if dotted && typ == "" {
		p.typ = ""
	}

	// The latest version, -n, or 0: every version.
	if strings.HasPrefix(p.version, "-") || p.version == "0" {
		p.version = "*"
	}

	return p
}

// SplitDirectory splits text, "[B69.SUB1]A.TXT", into the text between
// its brackets and the rest. ok is false when text has no directory.
func SplitDirectory(text string) (dir, rest string, ok bool) {
	if text == "" || (text[0] != '[' && text[0] != '<') {
		return "", text, false
	}

	end := strings.IndexAny(text, "]>")
	if end < 0 {
		return text[1:], "", true
	}

	return text[1:end], text[end+1:], true
}

// DirectoryComponents is a directory's text, "B69.SUB1...", as its
// components, "..." as an ellipsis component. "000000" and nothing at all
// are the master file directory, no components.
func DirectoryComponents(dir string) []string {
	dir = strings.ReplaceAll(dir, "...", "."+Ellipsis+".")

	var out []string

	for _, c := range strings.Split(dir, ".") {
		if c == "" || c == "000000" {
			continue
		}

		out = append(out, c)
	}

	return out
}

// relativeComponents is a directory's components, a relative one
// (".SUB", "-", "-.X") made from base's: each leading "-" goes up a
// level, and a leading "." goes down from there.
func relativeComponents(dir string, base []string) []string {
	if dir == "" || (dir[0] != '.' && dir[0] != '-') {
		return DirectoryComponents(dir)
	}

	comps := slices.Clone(base)

	for strings.HasPrefix(dir, "-") {
		dir = strings.TrimPrefix(dir[1:], ".")
		comps = comps[:max(0, len(comps)-1)]
	}

	return append(comps, DirectoryComponents(dir)...)
}

// orStar is s, or "*" when it's empty.
func orStar(s string) string {
	if s == "" {
		return "*"
	}

	return s
}

// Match reports whether p matches a file in the directory whose
// components are dirs, and the components of dirs its ellipses matched:
// what a BACKUP restore to [dir...] carries below dir.
func (p NamePattern) Match(dirs []string, name, typ, version string) ([]string, bool) {
	if !lnm.Match(p.name, strings.ToUpper(name)) || !lnm.Match(p.typ, strings.ToUpper(typ)) || !lnm.Match(p.version, version) {
		return nil, false
	}

	// A file in [000000] is in no directory [*...] names.
	if p.anyDir && len(dirs) == 0 {
		return nil, true
	}

	return matchDirectories(p.dirs, upperAll(dirs))
}

// upperAll is dirs, each upper case.
func upperAll(dirs []string) []string {
	out := make([]string, len(dirs))
	for i, d := range dirs {
		out[i] = strings.ToUpper(d)
	}

	return out
}

// matchDirectories matches directory components against a pattern's,
// where Ellipsis matches any number of components (none included),
// and returns the components the ellipses matched.
func matchDirectories(pattern, dirs []string) ([]string, bool) {
	if len(pattern) == 0 {
		return nil, len(dirs) == 0
	}

	if pattern[0] == Ellipsis {
		// The longest run first, so a pattern ending in "..." carries
		// everything below its fixed part.
		for n := len(dirs); n >= 0; n-- {
			if rest, ok := matchDirectories(pattern[1:], dirs[n:]); ok {
				return append(append([]string(nil), dirs[:n]...), rest...), true
			}
		}

		return nil, false
	}

	if len(dirs) == 0 || !lnm.Match(pattern[0], dirs[0]) {
		return nil, false
	}

	return matchDirectories(pattern[1:], dirs[1:])
}

// hostSelected is nil when sel selects the host file at path, and
// otherwise the error of a host file not found, as nothing selected is
// nothing found. The file is seen as HostSelectFile sees it, its owner
// the session's UIC. A path that isn't a host file (not there, or one of
// govax's own files found by its bare name, which has no host date) is
// left for the read to judge.
func (s *Session) hostSelected(path string, sel FileSelection) error {
	if sel.Empty() {
		return nil
	}

	a, err := s.HostStat(path)
	if err != nil {
		return nil //nolint:nilerr // the read reports a missing file, or finds a fallback
	}

	if sel.Selects(HostSelectFile(a, uint32(s.Identity().UIC))) {
		return nil
	}

	return &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
}

// ConfirmReply is an answer to /CONFIRM's question about one file.
type ConfirmReply int

const (
	// ConfirmNo passes the file over (NO, FALSE, 0, or RETURN).
	ConfirmNo ConfirmReply = iota

	// ConfirmYes takes the file (YES, TRUE, 1).
	ConfirmYes

	// ConfirmAll takes this file and every one after it, unasked (ALL).
	ConfirmAll

	// ConfirmQuit takes no more files: the command stops where it is
	// (QUIT, or Ctrl/Z).
	ConfirmQuit
)

// Confirmer is /CONFIRM, the last of the file selection qualifiers: a
// question asked about each file the others have selected, just before
// the command acts on it (OpenVMS DCL Dictionary, DELETE/CONFIRM and the
// others). A nil *Confirmer asks nothing and takes every file.
//
// The question is the command's verb and the file, as VMS 7.3's DELETE
// asked it (the author's session):
//
//	DELETE SYS$SYSROOT:[SYSMGR]ZAP.COM;1 ? [N]:
//
// ALL and QUIT hold for the rest of the command: after ALL every file is
// taken unasked, after QUIT none is, and a walk over several elements
// stops at the next (Quit).
type Confirmer struct {
	// Ask asks the question, the command's own text ("DELETE file"),
	// and returns the answer; the caller reads and checks the reply.
	Ask func(question string) ConfirmReply

	// Acted, when set, is called with what the command did with each
	// file once it has acted on it (a DeletedFile, a CopyResult, a
	// RenamedFile, the text TYPE shows), so that the command's report
	// of one file (its /LOG line, TYPE's text) comes before the
	// question about the next, as at VMS's terminal. A command that
	// sets it reports its files there, not from the walk's result.
	Acted func(result any)

	all, quit bool
}

// Confirm asks about one file, question being the command's verb and
// the file ("DELETE DUA1:[A]B.TXT;1"), and reports whether the command
// takes it. A nil Confirmer takes every file.
func (c *Confirmer) Confirm(question string) bool {
	switch {
	case c == nil || c.all:
		return true
	case c.quit:
		return false
	}

	switch c.Ask(question) {
	case ConfirmYes:
		return true
	case ConfirmAll:
		c.all = true

		return true
	case ConfirmQuit:
		c.quit = true
	}

	return false
}

// Quit reports whether QUIT (or Ctrl/Z) was the answer to a question: a
// command over several files or elements stops.
func (c *Confirmer) Quit() bool { return c != nil && c.quit }

// Reports says whether the command reports each file through Acted.
func (c *Confirmer) Reports() bool { return c != nil && c.Acted != nil }

// acted passes result to Acted, if there is one.
func (c *Confirmer) acted(result any) {
	if c.Reports() {
		c.Acted(result)
	}
}
