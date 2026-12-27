package rms

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/ods2/filespec"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// This file implements docs/planning/PHASE-23 - Files-11 console cmds.md
// subtask 5: DIRECTORY, the operator-console command that lists the files on a
// mounted volume. Its behavioral reference is the sibling ods2 module's own
// cmd/ods2/internal/session/directory.go (read-only, per this phase's own
// "behavioral spec, not code to link against" framing — see docs/
// PHASE-23 - Files-11 console cmds.md's "Why this phase looks different from
// most others"); this implementation follows that file's shape closely (the
// same grouping-by-
// directory, the same /FULL/FILE/SIZE/DATE qualifier meanings) without
// being a literal port, since ods2's own session.Session type lives in an
// internal/ package this module isn't allowed to import.
//
// # A note for a reader new to Go
//
// Directory below returns its listing as a plain string rather than
// writing to an io.Writer the way ods2's own cmdDirectory writes straight
// to s.Stdout. That's deliberate: internal/rms is not allowed to know
// about internal/console.Console's own output stream (see this package's
// other files — InitializeContainer, Session.SetDefault — none of which do
// any printing themselves either), so it hands the finished text back to
// its caller (internal/dclcmd/directory.go's Console.Directory) to print
// via Console.Printf, the same "rms computes, console prints" split
// Session.DefaultString/Console.ShowDefault already established.

// DirectoryOptions selects what DIRECTORY shows of each file, by its
// qualifiers. Full implies the others but Versions and the layout ones.
type DirectoryOptions struct {
	// Missing is the text written in a list's listing for an element
	// whose directory doesn't exist (DIRECTORY's OPENIN with RMS$_DNF),
	// given the element's name and RMS's error; nil writes nothing. A
	// name alone that finds no directory is the caller's to report
	// (DirectoryMissing).
	Missing func(err *DCLFileError) string

	// Width is the width of the terminal the listing goes to, which
	// /FULL's file attributes line keeps within (writeAttributeItems);
	// 0 for a file or a batch job's log, which have no limit.
	Width int

	Full bool
	File bool
	Size bool
	Date bool

	// Dates are /DATE's columns, in their order (DateColumns); with Date
	// and none, the creation date alone.
	Dates []DateColumn

	// Owner and Protection (docs/planning/PHASE-34 - CREATE DIR.md) add each
	// file's owner UIC and protection, as VMS's DIRECTORY/OWNER and /PROTECTION
	// do; /FULL shows both.
	Owner      bool
	Protection bool

	// Security and ACL (docs/planning/PHASE-93 - file protection.md,
	// subtask 12) are DIRECTORY/SECURITY, the owner and protection columns
	// with each ACE after a file's line, and DIRECTORY/ACL, the name alone
	// with its ACEs, each entry on its own line indented ten, as VMS 7.1
	// laid them out (A.4, "Display").
	Security bool
	ACL      bool

	// SizeMode is /SIZE's value: SizeUsed (the default, and /SIZE=USED),
	// SizeAllocation, or SizeAll ("used/allocated").
	SizeMode SizeMode

	// Versions, when above zero, is DIRECTORY/VERSIONS=n: only the n
	// highest versions of each file name are listed. Zero lists every
	// version the specification matches.
	Versions int

	// NoHeading is /NOHEADING: no "Directory" lines, and each file by its
	// full name, one to a line; NoTrailing is /NOTRAILING: no totals.
	NoHeading, NoTrailing bool

	// Total is /TOTAL: each directory's heading and total, and no files;
	// with /SIZE or /FULL the total has its blocks (VMS 7.1: "Total of 109
	// files, 3669 blocks.", testdata/idx88's idx88c log).
	Total bool

	// GrandTotal is /GRAND_TOTAL: the grand total line alone, after a
	// blank line, with no headings, files, or directory totals, after one
	// directory as after several: VMS's DIRECTORY/GRAND/SIZE wrote
	// "Grand total of 1 directory, 4 files, 6 blocks." for one directory,
	// and "Grand total of 2 directories, 285 files, 6303 blocks." for
	// SYS$MANAGER, a search list of two (the author's simh session,
	// 2026-12-19).
	GrandTotal bool

	// OwnerName writes an owner's UIC (group in the high word) as /OWNER
	// and /FULL show it, "[SYSTEM]"; nil writes it as numbers, "[1,4]".
	OwnerName func(uic uint32) string

	// ACEText writes an access control entry (its bytes) as /ACL,
	// /SECURITY, and /FULL show it, $FORMAT_ACL's text; nil shows an
	// identifier ACE with no options by aceText's own rule.
	ACEText func(ace []byte) string

	// Selection is the file selection qualifiers (/EXCLUDE, /BY_OWNER,
	// /SINCE, /BEFORE, and the date kind): which of the files found are
	// listed. /VERSIONS counts the versions it selected (unconfirmed:
	// the phase's probe).
	Selection FileSelection

	// Columns is /COLUMNS=n, the files to a line, 0 for the default: four
	// in the brief listing, one in a listing with other columns (/SIZE,
	// /DATE, ...), as many as the width takes (sideBySide).
	Columns int
}

// SizeMode is which of a file's sizes DIRECTORY/SIZE shows.
type SizeMode int

const (
	SizeUsed SizeMode = iota
	SizeAllocation
	SizeAll
)

// columns reports which of the optional columns a listing shows: /FULL
// implies every one.
func (o DirectoryOptions) columns() DirectoryOptions {
	if o.Full {
		o.File, o.Size, o.Date, o.Owner, o.Protection = true, true, true, true, true
		o.SizeMode = SizeAll
	}

	if o.Security {
		o.Owner, o.Protection, o.ACL = true, true, true
	}

	return o
}

// brief reports whether the listing is DIRECTORY's brief one: names
// alone, in columns.
func (o DirectoryOptions) brief() bool {
	return !o.Full && !o.File && !o.Size && !o.Date && !o.Owner && !o.Protection && !o.Security && !o.ACL
}

// The brief layout's columns: each name is padded to a column's width,
// four columns to a line, as VMS 7.3's DIRECTORY laid them out
// (testdata/dcl50: ".LOG;1              PROBE50.LOG;1       "). A name
// too long for one column takes as many as it needs (unconfirmed).
const (
	directoryColumnWidth = 20
	directoryColumns     = 4
)

// directoryNameWidth is the width of the name field before the other
// columns (/SIZE, /DATE, ...), as VMS 7.3 laid them out
// ("ASM35.COM;1                1   2-OCT-2026 16:25:34.51"); a longer
// name is on a line of its own, the columns on the next (unconfirmed).
const directoryNameWidth = 19

// Directory lists every file matching specText (an operator-typed file
// specification, possibly wildcarded, possibly partial — resolved against
// the session's current Default exactly like any other command in this
// phase) on its resolved volume, laid out as VMS 7.3's DIRECTORY lays it
// out (testdata/dcl50, testdata/mar's logs): for each directory a
// wildcard reached, a "Directory device:[dir]" heading, its files, and
// "Total of n files." (with blocks when sizes are shown); "Grand total of
// n directories, ..." after more than one.
//
// An empty specText lists everything in the current default directory —
// the same "*.*;*" (every name, every type, every version) ods2's own
// cmdDirectory defaults to when no file spec is typed at all.
//
// A specification that matches nothing returns found false, with nothing
// listed (DIRECTORY's NOFILES warning is the caller's). Errors come from
// specText itself being malformed, or its device not being mounted at all
// (both from the shared resolveVolume helper), or a genuine failure
// opening a matched file's header while gathering detail.
func (s *Session) Directory(specText string, opts DirectoryOptions) (string, bool, error) {
	if specText == "" {
		specText = "*.*;*"
	}

	cols := opts.columns()

	l := directoryListing{opts: opts, cols: cols, creds: s.Identity()}
	l.brief = newBriefColumns(&l.b)
	l.brief.max = cmp.Or(opts.Columns, directoryColumns)

	if opts.Columns > 1 {
		l.side = &sideBySide{b: &l.b, max: opts.Columns, width: cmp.Or(opts.Width, 80)}
	}

	// A list of names (DIRECTORY [R3...],[R4...]), like a search list,
	// lists each element in turn (User's Manual §11.7.1), with one grand
	// total (VMS's log of testdata/backup69). Each element takes the
	// node, device, and directory before it as temporary defaults
	// (TemporaryDefaults), and an element's files in the directory the
	// one before it ended in continue that directory's listing, under
	// one heading and total (DIRECTORY ERRORS.*,ERREND.* in testdata/mar/
	// list's log; *.EXE,*.AN2,*.OLB in testdata/link68's round 2).
	elements := TemporaryDefaults(SplitSpecList(specText))

	for _, text := range elements {
		// An element of a list whose directory doesn't exist is reported
		// in its place, after the directory before it, and the listing
		// goes on, as VMS 7.1's DIRECTORY [VB69CRC...],[VHOST...] showed
		// it (testdata/backup69's round 2). $STATUS after it is the
		// listing's (unconfirmed: the log didn't show it).
		if len(elements) > 1 && opts.Missing != nil {
			if missing := s.directoryMissing(text); missing != nil {
				l.endDirectory()
				l.b.WriteString(opts.Missing(missing))

				continue
			}
		}

		// A labeled tape's files are listed from its labels
		// (tapedirectory.go).
		if n, ok := s.TapeNameOf(text); ok {
			if err := s.listTape(&l, text, n); err != nil {
				return "", false, fmt.Errorf("directory: %w", err)
			}

			continue
		}

		err := s.eachSpec(text, func(vol *volume.Volume, r resolvedSpec) error {
			// A name without a version lists every version, as VMS 7.3's
			// DIRECTORY did (testdata/dcl50's round 4). A version given as
			// nothing, X.TXT;, is the newest alone, as ;0 is: VMS 7.3's
			// DIRECTORY X.TXT; listed X.TXT;3 of three (the author's
			// session, 2026-12-12). NAM$M_EXP_VER tells the two apart.
			spec := r.Spec
			if spec.Version == "" && r.name.FNB&fnbExpVer == 0 {
				spec.Version = "*"
			}

			// A directory the process may not search is OPENIN over
			// RMS$_PRV (VMS 7.1: the probe's Part B), which the caller
			// names (DirectoryName).
			matches, err := s.globChecked(vol, spec)
			if err != nil {
				return err
			}

			// A type given as nothing is the null type alone, not every type
			// (VMS's DIRECTORY .;1 listed .;1 and NOTYPE.;1: testdata/vms88).
			if ExplicitNullType(text) {
				matches = slices.DeleteFunc(matches, func(m filespec.Match) bool { return m.Type != "" })
			}

			// The file selection qualifiers leave some out; a header is
			// read only for an owner or a date.
			matches = selectMatches(vol, matches, opts.Selection)

			for _, group := range groupMatchesByDir(matches) {
				listed := newestVersions(group.matches, opts.Versions)
				if len(listed) == 0 {
					continue
				}

				// Between two directories the machine may be given up
				// (yield.go).
				if l.files > 0 {
					s.yieldPoint()
				}

				if err := l.list(vol, r.shownDir(group.dirs), listed); err != nil {
					return err
				}
			}

			return nil
		})
		if err != nil {
			return "", false, fmt.Errorf("directory: %w", err)
		}
	}

	l.endDirectory()

	if (l.dirs > 1 || opts.GrandTotal && l.dirs > 0) && !opts.NoTrailing {
		fmt.Fprintf(&l.b, "\nGrand total of %s, %s%s.\n", countText(l.dirs, "directory"), countText(l.files, "file"), blocksText(cols, l.totalUsed, l.totalAlloc))
	}

	return l.b.String(), l.files > 0, nil
}

// DirectoryMissing says why specText, which found nothing, found nothing,
// when the reason is its directory: VMS's DIRECTORY reports that as a
// failure to open the name, its fields filled in from "*.*;*" (VMS 7.1:
// testdata/lnm91). It's nil for anything else: a list of names, a search
// list, a wildcard directory, or a directory that's there.
func (s *Session) DirectoryMissing(specText string) *DCLFileError {
	if len(SplitSpecList(specText)) != 1 {
		return nil
	}

	return s.directoryMissing(specText)
}

// directoryMissing is DirectoryMissing for one name: RMS$_DNF when its
// directory, or for [dir...] the directory the search starts in, doesn't
// exist on a mounted volume; nil otherwise, a wildcard in the directory
// included.
func (s *Session) directoryMissing(specText string) *DCLFileError {
	names, err := expandText(s.Logicals, s.Default, nameInputs{Primary: specText, Default: "*.*;*", ThroughPermanent: true})
	if err != nil || len(names) != 1 {
		return nil
	}

	full := names[0].spec()

	vol, ok := s.lookupVolume(full.Device)
	if !ok || strings.ContainsAny(strings.Join(full.Dirs, "."), "*%") {
		return nil
	}

	if _, err := filespec.ResolveDirectory(vol, full.Dirs); err == nil {
		return nil
	}

	return newDCLFileError(names[0].String(), rmsDirNotFound)
}

// DirectoryName is specText as DIRECTORY names it in a message, its
// fields filled in from "*.*;*": "DUA1:[A]*.*;*".
func (s *Session) DirectoryName(specText string) string {
	names, err := expandText(s.Logicals, s.Default, nameInputs{Primary: specText, Default: "*.*;*", ThroughPermanent: true})
	if err != nil || len(names) == 0 {
		return strings.ToUpper(specText)
	}

	return names[0].String()
}

// directoryListing is DIRECTORY's listing as it's written: the text so
// far, the directory being listed (dir, "" before the first) with its
// file count and blocks, and the totals of the directories done.
type directoryListing struct {
	b     strings.Builder
	opts  DirectoryOptions
	cols  DirectoryOptions
	brief *briefColumns
	side  *sideBySide

	dir         string
	count       int
	used, alloc uint32

	// creds are the process's, whose access to each file decides whether
	// its header's facts are shown (readable).
	creds security.Credentials

	dirs, files           int
	totalUsed, totalAlloc uint32
}

// dirEntry is one file a listing shows: its name as listed, its file
// ID's text, whether the process may see its header's facts
// (readable), and those facts. A volume's files read theirs from their
// headers (list), a tape's from its labels (tapedirectory.go).
type dirEntry struct {
	name       string
	fid        string
	readable   func() bool
	attributes func() (FileAttributes, error)
}

// list writes the files listed, found in the directory dirName on vol,
// under that directory's heading (listEntries).
func (l *directoryListing) list(vol *volume.Volume, dirName string, listed []filespec.Match) error {
	entries := make([]dirEntry, len(listed))

	for i, m := range listed {
		entries[i] = dirEntry{
			name:       m.ShortName(directoryVersionDelim),
			fid:        m.Fid.String(),
			readable:   func() bool { return readable(l.creds, vol, m) },
			attributes: func() (FileAttributes, error) { return matchAttributes(vol, m) },
		}
	}

	return l.listEntries(dirName, entries)
}

// listEntries writes entries, the files found in the directory dirName,
// under that directory's heading: a new one unless dirName is the
// directory listed last.
func (l *directoryListing) listEntries(dirName string, listed []dirEntry) error {
	opts := l.opts

	if dirName != l.dir {
		l.endDirectory()
		l.dir = dirName

		if !opts.NoHeading && !opts.GrandTotal {
			fmt.Fprintf(&l.b, "\nDirectory %s\n\n", dirName)
		}
	}

	// /TOTAL and /GRAND_TOTAL count the files, and their blocks when
	// sizes are shown, and list none.
	if opts.Total || opts.GrandTotal {
		l.count += len(listed)

		if !l.cols.Size {
			return nil
		}

		for _, e := range listed {
			if !e.readable() {
				continue
			}

			a, err := e.attributes()
			if err != nil {
				return err
			}

			l.used += a.Used()
			l.alloc += a.Allocated
		}

		return nil
	}

	for _, e := range listed {
		name := e.name
		if opts.NoHeading {
			name = dirName + name
		}

		if opts.brief() && !opts.NoHeading {
			l.brief.add(name)

			continue
		}

		if opts.brief() {
			fmt.Fprintln(&l.b, name)

			continue
		}

		// A file the process may neither read nor control has its name
		// and the reason, and no blocks counted, as VMS 7.1's /FULL
		// showed it (the probe's A.4, answer 12; the other columns' form
		// unconfirmed). The brief form above lists it.
		if !e.readable() {
			width := directoryNameWidth
			if opts.Full {
				width++
			}

			fmt.Fprintf(&l.b, "%-*s%s\n", width, name, noPrivilegeText)

			if opts.Full {
				l.b.WriteString("\n") // as every /FULL entry ends
			}

			continue
		}

		a, err := e.attributes()
		if err != nil {
			return err
		}

		l.used += a.Used()
		l.alloc += a.Allocated

		if opts.Full {
			writeFullEntry(&l.b, name, e.fid, a, opts)

			continue
		}

		if l.side != nil && !l.cols.ACL {
			l.side.add(name, e.fid, a, l.cols, opts)

			continue
		}

		writeColumnsEntry(&l.b, name, e.fid, a, l.cols, opts)
	}

	l.count += len(listed)

	return nil
}

// endDirectory ends the directory being listed, if any: its last brief
// line and its "Total of" line, its counts added to the grand total's.
func (l *directoryListing) endDirectory() {
	if l.dir == "" {
		return
	}

	l.brief.end()

	if l.side != nil {
		l.side.end()
	}

	l.dirs++
	l.files += l.count
	l.totalUsed += l.used
	l.totalAlloc += l.alloc

	if !l.opts.NoTrailing && !l.opts.GrandTotal {
		if !l.opts.Full && !l.opts.Total {
			l.b.WriteString("\n")
		}

		fmt.Fprintf(&l.b, "Total of %s%s.\n", countText(l.count, "file"), blocksText(l.cols, l.used, l.alloc))
	}

	l.dir, l.count, l.used, l.alloc = "", 0, 0, 0
}

// countText is "1 file", "2 files", "2 directories".
func countText(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	if strings.HasSuffix(noun, "y") {
		return fmt.Sprintf("%d %sies", n, strings.TrimSuffix(noun, "y"))
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

// blocksText is a total's blocks, when sizes are shown: ", 7 blocks.",
// ", 74/90 blocks." for /SIZE=ALL and /FULL.
func blocksText(cols DirectoryOptions, used, alloc uint32) string {
	if !cols.Size {
		return ""
	}

	switch cols.SizeMode {
	case SizeAll:
		return fmt.Sprintf(", %d/%d block%s", used, alloc, pluralS(alloc))
	case SizeAllocation:
		return fmt.Sprintf(", %d block%s", alloc, pluralS(alloc))
	}

	return fmt.Sprintf(", %d block%s", used, pluralS(used))
}

// pluralS is "s" unless n is 1.
func pluralS(n uint32) string {
	if n == 1 {
		return ""
	}

	return "s"
}

// briefColumns lays names out in the brief listing's columns, max of
// them to a line (/COLUMNS, four by default).
type briefColumns struct {
	b    *strings.Builder
	used int // columns used on the current line
	max  int
}

func newBriefColumns(b *strings.Builder) *briefColumns { return &briefColumns{b: b} }

// add writes name in the next column(s), starting a new line when it
// doesn't fit on this one.
func (c *briefColumns) add(name string) {
	span := (len(name) + directoryColumnWidth) / directoryColumnWidth

	if c.used > 0 && c.used+span > c.max {
		c.b.WriteString("\n")
		c.used = 0
	}

	// A line's last column is a blank short: VMS's full lines of four are
	// 79 characters (testdata/idx88's round 3, testdata/dcl50).
	width := span * directoryColumnWidth
	if c.used+span == c.max {
		width--
	}

	fmt.Fprintf(c.b, "%-*s", width, name)

	c.used += span
}

// sideBySide lays out a listing with other columns (/SIZE, /DATE, ...)
// several files to a line, as DIRECTORY/COLUMNS=n with n above 1 does:
// the DCL Dictionary's "the system displays only as many columns as can
// fit within the default or specified display width", each name cut to
// its field when longer, its last character a vertical bar
// ("SHOW_QUEUE_CHARACT|"). Unconfirmed: the blanks between the files,
// two here, and the width of a file's entry, its longest line's.
type sideBySide struct {
	b     *strings.Builder
	max   int // files to a line, at most
	width int // the line's width

	row []string
}

// sideGap is the blanks between two files on a line.
const sideGap = "  "

// add lays out a file's entry, writing the line before it when that is
// full.
func (s *sideBySide) add(name, fid string, a FileAttributes, cols, opts DirectoryOptions) {
	if len(name) > directoryNameWidth {
		name = name[:directoryNameWidth-1] + "|"
	}

	var entry strings.Builder

	opts.Width = 0
	writeColumnsEntry(&entry, name, fid, a, cols, opts)

	s.row = append(s.row, strings.TrimSuffix(entry.String(), "\n"))

	if len(s.row) >= s.fits() {
		s.end()
	}
}

// fits is how many files the line takes: max, or fewer when their
// entries would pass its width, but one at least.
func (s *sideBySide) fits() int {
	n := s.max

	if len(s.row) > 0 {
		each := len(s.row[0]) + len(sideGap)
		n = min(n, max((s.width+len(sideGap))/each, 1))
	}

	return n
}

// end writes the line being laid out, if any.
func (s *sideBySide) end() {
	if len(s.row) == 0 {
		return
	}

	w := 0
	for _, e := range s.row {
		w = max(w, len(e))
	}

	for i, e := range s.row {
		if i < len(s.row)-1 {
			e = fmt.Sprintf("%-*s%s", w, e, sideGap)
		}

		s.b.WriteString(e)
	}

	s.b.WriteString("\n")
	s.row = s.row[:0]
}

// end finishes the last line.
func (c *briefColumns) end() {
	if c.used > 0 {
		c.b.WriteString("\n")
		c.used = 0
	}
}

// noPrivilegeText is SS$_NOPRIV's message, which DIRECTORY shows in place
// of a file's facts when the process may not read them.
var noPrivilegeText = func() string {
	m, _ := vmsdef.LookupMessage(ssNoPriv)

	return m.Text
}()

// readable reports whether creds let a utility show the facts in the
// header of the file m found on vol: R or C, as the ACP's read of
// attributes needs (VMS 7.1: the probe's A.4, "The check"). A header that
// can't be read is left to matchAttributes to report.
func readable(creds security.Credentials, vol *volume.Volume, m filespec.Match) bool {
	if unchecked(creds) {
		return true
	}

	f, err := vol.OpenFID(m.Fid)

	return err != nil || mayEither(creds, vol, &f.Header, security.Read, security.Control)
}

// matchAttributes reads the header of the file m found on vol.
func matchAttributes(vol *volume.Volume, m filespec.Match) (FileAttributes, error) {
	f, err := vol.OpenFID(m.Fid)
	if err != nil {
		return FileAttributes{}, fmt.Errorf("opening %s.%s: %w", m.Name, m.Type, err)
	}

	return indexedAttributesOf(f), nil
}

// laterDate reports whether d is one of the dates after the revision
// date, which a line keeps together (writeColumnsEntry).
func laterDate(d DateColumn) bool {
	return d == DateColumnExpired || d == DateColumnBackup || d == DateColumnEffective || d == DateColumnRecording
}

// writeColumnsEntry writes one file's line with the columns cols asks
// for: the name (on a line of its own when it's too long for its field),
// then the file ID, size, date, owner, and protection. A field goes on a
// new line once the line has reached the terminal's width (none for a
// file or a log, opts.Width 0): at 80 columns, VMS 7.1's /SIZE=ALL/DATE=ALL/OWNER/PROTECTION of a
// tape put the dates after the second, and the owner and protection, on
// lines of their own, each line 80 columns when it broke, while its
// /FILE_ID/SECURITY line of 75 columns took the protection after it, 96
// in all (testdata/rms200's C02). The file ID is two spaces after the
// name, in a field of 19 (C02).
func writeColumnsEntry(b *strings.Builder, name, fid string, a FileAttributes, cols, opts DirectoryOptions) {
	more := cols.File || cols.Size || cols.Date || cols.Owner || cols.Protection

	width := opts.Width

	var line strings.Builder

	switch {
	case !more:
		// /ACL alone: the name in its field, the entries below it.
		fmt.Fprintf(&line, "%-*s", directoryNameWidth, name)
	case len(name) > directoryNameWidth:
		fmt.Fprintf(b, "%s\n", name)
		fmt.Fprintf(&line, "%-*s", directoryNameWidth, "")
	default:
		fmt.Fprintf(&line, "%-*s", directoryNameWidth, name)
	}

	add := func(field string) {
		if width > 0 && line.Len() >= width {
			b.WriteString(line.String() + "\n")
			line.Reset()
		}

		line.WriteString(field)
	}

	// joined goes on the line whatever its length: the dates after the
	// revision date follow the first of them, the expiration date, on
	// its line, as VMS 7.1's /DATE=ALL wrote a line of 143 columns when
	// the expiration date began before column 80 (testdata/rms200's R06),
	// and broke the line before it when it began at 80 (C02).
	joined := func(field string) { line.WriteString(field) }

	// The file ID's field is 22 wide on a disk and 19 on a tape, as in
	// /FULL (VMS 7.1: testdata/inc202's INC202V listings, rms200's C02).
	if cols.File {
		fidWidth := 22
		if a.Tape {
			fidWidth = 19
		}

		add(fmt.Sprintf("  %-*s", fidWidth, fid))
	}

	if cols.Size {
		switch cols.SizeMode {
		case SizeAll:
			add(fmt.Sprintf("%9d/%-7d", a.Used(), a.Allocated))
		case SizeAllocation:
			add(fmt.Sprintf("%9d", a.Allocated))
		default:
			add(fmt.Sprintf("%9d", a.Used()))
		}
	}

	if cols.Date {
		dates := cols.Dates
		if len(dates) == 0 {
			dates = []DateColumn{DateColumnCreated}
		}

		for i, d := range dates {
			put := add
			if i > 0 && laterDate(d) && laterDate(dates[i-1]) {
				put = joined
			}

			put("  " + dateColumnText(d, a))
		}
	}

	if cols.Owner {
		add(fmt.Sprintf("  %-31s", ownerText(a.Owner, opts)))
	}

	if cols.Protection {
		add("  " + directoryProtection(a.Protection))
	}

	b.WriteString(line.String() + "\n")

	// /ACL's and /SECURITY's entries, each on a line of its own indented
	// ten, after the file's line (VMS 7.1: the probe's [PROT93.ACE]).
	if cols.ACL {
		for _, ace := range aclEntries(a.ACL) {
			fmt.Fprintf(b, "%10s%s\n", "", entryText(ace, opts))
		}
	}
}

// writeFullEntry writes one file's DIRECTORY/FULL block, as VMS 7.3 laid
// it out (testdata/dcl50's round 4, testdata/mar's listings), and the
// blank line after it.
func writeFullEntry(b *strings.Builder, name, fid string, a FileAttributes, opts DirectoryOptions) {
	optional := func(t uint64, none string) string {
		if t == 0 {
			return none
		}

		return directoryTime(t)
	}

	sizes := fmt.Sprintf("Size: %12d/%d", a.Used(), a.Allocated)

	limit := versionLimitText(a)

	// The file ID's field is 22 wide on a disk, 19 on a tape (VMS 7.1:
	// testdata/rms200's C02, tp197's F01), whose IDs have no extended
	// file number.
	fidWidth := 22
	if a.Tape {
		fidWidth = 19
	}

	// The name's field is 30 wide, 42 for a name longer than the brief
	// listing's 19 (VMS 7.1: names of 22 and 25 characters,
	// testdata/rms200's B02 and F01; unconfirmed past 41).
	nameWidth := 30
	if len(name) > directoryNameWidth {
		nameWidth = 42
	}

	fmt.Fprintf(b, "%-*sFile ID:  %-*s\n", nameWidth, name, fidWidth, fid)
	fmt.Fprintf(b, "%-30sOwner:    %s\n", sizes, ownerText(a.Owner, opts))
	fmt.Fprintf(b, "Created:   %s\n", directoryTime(a.Created))
	// A tape file has no revision date (VMS 7.1, testdata/tp197's F01).
	if a.Revised == 0 {
		b.WriteString("Revised:   <None specified>\n")
	} else {
		fmt.Fprintf(b, "Revised:   %s (%d)\n", directoryTime(a.Revised), a.Revision)
	}
	fmt.Fprintf(b, "Expires:   %s\n", optional(a.Expires, "<None specified>"))
	fmt.Fprintf(b, "Backup:    %s\n", optional(a.Backup, "<No backup recorded>"))
	b.WriteString("Effective: <None specified>\n")
	b.WriteString("Recording: <None specified>\n")
	fmt.Fprintf(b, "File organization:  %s\n", organizationText(a))

	// An indexed file of more than one area says how many under its
	// organization (testdata/idx88's IDX88DIR.TXT).
	if a.Organization == 2 && a.Areas > 1 {
		fmt.Fprintf(b, "%29sIn %d areas\n", "", a.Areas)
	}

	b.WriteString("Shelved state:      Online \n")
	writeAttributeItems(b, attributeItems(a, limit), opts.Width)
	fmt.Fprintf(b, "Record format:      %s\n", recordFormatText(a))
	fmt.Fprintf(b, "Record attributes:  %s\n", recordAttributesText(a.RecordAttributes))
	b.WriteString("RMS attributes:     None\n")
	b.WriteString("Journaling enabled: None\n")
	fmt.Fprintf(b, "File protection:    %s\n", fullProtection(a.Protection))
	fmt.Fprintf(b, "Access Cntrl List:  %s\n\n", aclText(a.ACL, opts))
}

// The access control entry's fields, as the header holds each ACE: its
// length, its type, its flags, and for an identifier ACE the access it
// grants and the identifier, a UIC as member word then group word
// (testdata/backup69's ACL.TXT).
const (
	aceTypeIdentifier = 1
	aceIdentifierSize = 12
)

// aceAccessWords are an identifier ACE's access bits, in the order VMS
// 7.1 joins them with "+" ("ACCESS=READ+WRITE", testdata/backup69's
// tree.lst). The order past READ and WRITE is unconfirmed.
var aceAccessWords = []struct {
	bit  uint32
	text string
}{
	{0x01, "READ"},
	{0x02, "WRITE"},
	{0x04, "EXECUTE"},
	{0x08, "DELETE"},
	{0x10, "CONTROL"},
}

// aclText is /FULL's "Access Cntrl List:" text for acl: "None", or each
// entry in parentheses, the second and later on lines of their own
// beneath the first, as VMS 7.1 lays them out:
//
//	Access Cntrl List:  (IDENTIFIER=[SYSTEM],ACCESS=READ+WRITE)
//	                    (IDENTIFIER=[200,201],ACCESS=READ)
//
// The identifier is the UIC as opts names an owner. Only an identifier
// ACE with no flags is shown as VMS shows it (the only kind the probe
// made); any other entry shows its type and bytes in hexadecimal, govax's
// own text.
func aclText(acl []byte, opts DirectoryOptions) string {
	var entries []string

	for _, ace := range aclEntries(acl) {
		entries = append(entries, entryText(ace, opts))
	}

	if len(entries) == 0 {
		return "None"
	}

	return strings.Join(entries, "\n"+strings.Repeat(" ", len("Access Cntrl List:  ")))
}

// aclEntries are the entries of an ACL as its header holds them, each
// entry's bytes by its length byte; a length of 0, or past the end, ends
// the list.
func aclEntries(acl []byte) [][]byte {
	var entries [][]byte

	for len(acl) > 0 {
		size := int(acl[0])
		if size == 0 || size > len(acl) {
			break
		}

		entries = append(entries, acl[:size])
		acl = acl[size:]
	}

	return entries
}

// entryText is one ACE's text, by opts.ACEText when the caller gave one.
func entryText(ace []byte, opts DirectoryOptions) string {
	if opts.ACEText != nil {
		return opts.ACEText(ace)
	}

	return aceText(ace, opts)
}

// aceText is one access control entry as aclText shows it.
func aceText(ace []byte, opts DirectoryOptions) string {
	le := binary.LittleEndian

	if len(ace) == aceIdentifierSize && ace[1] == aceTypeIdentifier && le.Uint16(ace[2:]) == 0 {
		access := le.Uint32(ace[4:])
		uic := uint32(le.Uint16(ace[10:]))<<16 | uint32(le.Uint16(ace[8:]))

		var words []string

		for _, w := range aceAccessWords {
			if access&w.bit != 0 {
				words = append(words, w.text)
			}
		}

		if len(words) == 0 {
			words = append(words, "NONE")
		}

		return fmt.Sprintf("(IDENTIFIER=%s,ACCESS=%s)", ownerText(uic, opts), strings.Join(words, "+"))
	}

	return fmt.Sprintf("(ACE type %d: %X)", ace[1], ace)
}

// bucketText is what /FULL's file attributes line says of an indexed
// file's bucket size, after its extension: "Maximum bucket size: 2, "
// (testdata/backup69's INDEXED.IDX), and of a relative file's, "Bucket
// size: 3, " (testdata/idx88's round 3, C2H); a sequential file has none.
func bucketText(a FileAttributes) string {
	switch a.Organization {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("Bucket size: %d, ", a.BucketSize)
	}

	return fmt.Sprintf("Maximum bucket size: %d, ", a.BucketSize)
}

// characteristicWords are the words /FULL's file attributes line adds for
// a file's characteristics, in the order VMS 7.1 shows them (by bit, as
// far as the examples go): testdata/pg64's page file shows ", Backups
// disabled, MoveFile disabled", and testdata/backup69's tree shows
// "Contiguous best try", "Contiguous", and "Directory file" (a directory
// says ", Contiguous, Directory file"), and testdata/vol194's J03 "Erase
// before deletion" (SET FILE/ERASE_ON_DELETE). The other characteristics' words
// aren't known, so they show nothing.
var characteristicWords = []struct {
	bit  uint32
	text string
}{
	{ondisk.FchNoBackup, "Backups disabled"},
	{ondisk.FchContigB, "Contiguous best try"},
	{ondisk.FchContig, "Contiguous"},
	{ondisk.FchDirectory, "Directory file"},
	{ondisk.FchErase, "Erase before deletion"},
	{fchNoMove, "MoveFile disabled"},
}

// attributeItems are the items of /FULL's file attributes line, in VMS's
// order: the allocation, the extension, an indexed or relative file's
// bucket size, the global buffer count, the version limit (limit), and
// the words for the file's characteristics.
func attributeItems(a FileAttributes, limit string) []string {
	items := []string{fmt.Sprintf("Allocation: %d", a.Allocated), fmt.Sprintf("Extend: %d", a.Extend)}

	if bucket := bucketText(a); bucket != "" {
		items = append(items, strings.TrimSuffix(bucket, ", "))
	}

	items = append(items, fmt.Sprintf("Global buffer count: %d", a.GlobalBuffers), limit)

	for _, w := range characteristicWords {
		if a.Characteristics&w.bit != 0 {
			items = append(items, w.text)
		}
	}

	return items
}

// writeAttributeItems writes /FULL's file attributes line: the items
// joined by commas after "File attributes:", as long as they fit in
// width. An item that would take the line past width starts a new line
// under the first item, the line before it ending without its comma
// (VMS 7.1 at an 80-column terminal: testdata/vol194's I01 and J03).
// A width of 0 (a file, a batch job's log) puts every item on one line,
// as VMS's listings in files have it (testdata/sel139's logs, 111
// columns). Whether an item ending at exactly the width fits is
// unconfirmed: here it does.
func writeAttributeItems(b *strings.Builder, items []string, width int) {
	const indent = "                    "

	line := "File attributes:    " + items[0]

	for _, item := range items[1:] {
		if width > 0 && len(line)+len(", ")+len(item) > width {
			b.WriteString(line + "\n")
			line = indent + item

			continue
		}

		line += ", " + item
	}

	b.WriteString(line + "\n")
}

// characteristicsText is what /FULL's file attributes line adds for a
// file's characteristics, each after a comma (characteristicWords).
func characteristicsText(fch uint32) string {
	var b strings.Builder

	for _, w := range characteristicWords {
		if fch&w.bit != 0 {
			b.WriteString(", ")
			b.WriteString(w.text)
		}
	}

	return b.String()
}

// versionLimitText is the version limit's part of /FULL's file attributes
// line. A directory's limit is the default for the files in it, and VMS
// 7.1 shows a directory without one as 32767, the largest version number
// (testdata/backup69's tree).
func versionLimitText(a FileAttributes) string {
	switch {
	case a.Directory():
		limit := a.VersionLimit
		if limit == 0 {
			limit = ondisk.NoVersionLimit
		}

		return fmt.Sprintf("Default version limit: %d", limit)

	case a.Tape:
		// A tape file's limit is 0, as VMS 7.1 shows it (testdata/
		// tp197's F01).
		return "Version limit: 0"
	case a.VersionLimit == 0:
		return "No version limit"
	}

	return fmt.Sprintf("Version limit: %d", a.VersionLimit)
}

// ownerText is an owner's UIC as opts writes it.
func ownerText(uic uint32, opts DirectoryOptions) string {
	if opts.OwnerName != nil {
		return opts.OwnerName(uic)
	}

	return fmt.Sprintf("[%o,%o]", uic>>16, uic&0xFFFF)
}

// directoryTime writes a VMS time as DIRECTORY does, $ASCTIM's
// "dd-MMM-yyyy hh:mm:ss.cc", a one-digit day after a blank
// (" 5-OCT-2026 07:00:17.69").
func directoryTime(t uint64) string {
	tm := vmstime.VMSTime(int64(t)).Time()

	return fmt.Sprintf("%2d-%s-%04d %02d:%02d:%02d.%02d", tm.Day(), strings.ToUpper(tm.Month().String()[:3]),
		tm.Year(), tm.Hour(), tm.Minute(), tm.Second(), tm.Nanosecond()/10_000_000)
}

// organizationText is /FULL's file organization: an indexed file's with its
// prolog's level and its keys, "Indexed, Prolog: 3, Using 2 keys", as VMS
// 7.1's (testdata/idx88's IDX88DIR.TXT), and just "Indexed" when govax can't
// read its prolog (a file with none, as VMS's was; a Prolog 1 or 2 file, where
// VMS's has its level and keys).
func organizationText(a FileAttributes) string {
	name := organizationName(a.Organization)

	// A relative file's is with its highest record number, VMS 7.1's
	// "Relative, maximum record number: 500" (testdata/idx88's round 3, C2H;
	// 2147483647 for none given, C2I).
	if a.Organization == 1 && a.MaxRecord != 0 {
		return fmt.Sprintf("%s, maximum record number: %d", name, a.MaxRecord)
	}

	if a.Organization != 2 || a.Prolog == 0 {
		return name
	}

	keys := "keys"
	if a.Keys == 1 {
		keys = "key"
	}

	return fmt.Sprintf("%s, Prolog: %d, Using %d %s", name, a.Prolog, a.Keys, keys)
}

// organizationName is /FULL's file organization.
func organizationName(org uint8) string {
	switch org {
	case 1:
		return "Relative"
	case 2:
		return "Indexed"
	}

	return "Sequential"
}

// recordFormatText is /FULL's record format: VMS 7.3's "VFC, 2 byte
// header, maximum 0 bytes, longest 25 bytes", "Variable length, ...",
// "Stream_LF, ..." (the maximum is the record size limit, the longest
// the longest record written). Fixed, undefined, and the other streams
// are written by the same pattern (unconfirmed).
func recordFormatText(a FileAttributes) string {
	sizes := fmt.Sprintf("maximum %d bytes, longest %d bytes", a.RecordSize, a.LongestRecord)

	switch ondisk.RecordFormat(a.Format) {
	case ondisk.RecordFormatFixed:
		return fmt.Sprintf("Fixed length %d byte records", a.RecordSize)
	case ondisk.RecordFormatVariable:
		return "Variable length, " + sizes
	case ondisk.RecordFormatVFC:
		return fmt.Sprintf("VFC, %d byte header, %s", a.FixedControl, sizes)
	case ondisk.RecordFormatStreamCRLF:
		return "Stream, " + sizes
	case ondisk.RecordFormatStreamLF:
		return "Stream_LF, " + sizes
	case ondisk.RecordFormatStreamCR:
		return "Stream_CR, " + sizes
	}

	return "Undefined, " + sizes
}

// recordAttributesText is /FULL's record attributes: its carriage
// control, as VMS 7.3 wrote "Print file carriage control" and "None";
// "Carriage return carriage control" and "Fortran carriage control"
// (unconfirmed), and ", Non-spanned" for FAB$M_BLK (unconfirmed).
func recordAttributesText(rat uint8) string {
	var text string

	switch {
	case rat&ondisk.AttrFortranCC != 0:
		text = "Fortran carriage control"
	case rat&ondisk.AttrImpliedCC != 0:
		text = "Carriage return carriage control"
	case rat&ondisk.AttrPrintCC != 0:
		text = "Print file carriage control"
	}

	// A directory's records have no carriage control and don't span
	// blocks: VMS 7.1 shows "No carriage control, Non-spanned"
	// (testdata/backup69's tree.lst). With neither, it's "None".
	if rat&ondisk.AttrNoSpan != 0 {
		if text == "" {
			text = "No carriage control"
		}

		text += ", Non-spanned"
	}

	if text == "" {
		return "None"
	}

	return text
}

// fullProtection is /FULL's protection: "System:RWED, Owner:RWED,
// Group:RE, World:".
func fullProtection(mask uint16) string {
	categories := []string{"System", "Owner", "Group", "World"}
	parts := make([]string, len(categories))

	for i, name := range categories {
		parts[i] = name + ":" + ondisk.ProtectionAccess(mask, i)
	}

	return strings.Join(parts, ", ")
}

// dirGroup is every filespec.Match Glob found in one directory, keyed by
// that directory's path — the same shape as ods2's own dirGroup
// (directory.go), reproduced here rather than imported since that type is
// private to ods2's internal/ session package.
type dirGroup struct {
	dirs    []string
	matches []filespec.Match
}

// groupMatchesByDir groups Glob's results by which directory they were
// found in (relevant when a wildcarded directory component matched more
// than one directory) and returns the groups sorted by directory path, so
// DIRECTORY's output is stable and reproducible across runs rather than
// depending on Glob's own internal traversal order.
func groupMatchesByDir(matches []filespec.Match) []dirGroup {
	var order []string

	index := make(map[string]*dirGroup)

	for _, m := range matches {
		key := strings.Join(m.Dirs, ".")

		g, ok := index[key]
		if !ok {
			g = &dirGroup{dirs: m.Dirs}

			index[key] = g

			order = append(order, key)
		}

		g.matches = append(g.matches, m)
	}

	sort.Strings(order)

	groups := make([]dirGroup, len(order))
	for i, key := range order {
		groups[i] = *index[key]
	}

	return groups
}

// newestVersions returns the matches (all in one directory) that are
// among the keep highest versions of their own name.type, in their
// original order; a keep of zero or less returns matches unchanged.
func newestVersions(matches []filespec.Match, keep int) []filespec.Match {
	if keep <= 0 {
		return matches
	}

	// Gather each name.type's versions, then find the lowest version
	// that still makes the cut: a file is listed if its version is at
	// least that one.
	versions := make(map[string][]uint16)

	for _, m := range matches {
		key := m.Name + "." + m.Type
		versions[key] = append(versions[key], m.Version)
	}

	lowest := make(map[string]uint16, len(versions))

	for key, list := range versions {
		sort.Slice(list, func(i, j int) bool { return list[i] > list[j] })

		if len(list) > keep {
			lowest[key] = list[keep-1]
		}
	}

	kept := make([]filespec.Match, 0, len(matches))

	for _, m := range matches {
		if floor, ok := lowest[m.Name+"."+m.Type]; ok && m.Version < floor {
			continue
		}

		kept = append(kept, m)
	}

	return kept
}

// directoryVersionDelim is the character DIRECTORY prints between a file's
// name.type and its version number (e.g. "FOO.TXT;3").
const directoryVersionDelim = ';'

// directoryProtection writes a protection mask the way VMS's DIRECTORY
// /PROTECTION does: the access each of system, owner, group, and world is
// granted, in that order, "(RWED,RWED,RE,)".
func directoryProtection(mask uint16) string {
	parts := make([]string, 4)
	for i := range parts {
		parts[i] = ondisk.ProtectionAccess(mask, i)
	}

	return "(" + strings.Join(parts, ",") + ")"
}

// DateColumn is one of DIRECTORY/DATE's columns.
type DateColumn int

// DIRECTORY/DATE's columns, in the order VMS 7.1 showed them
// (testdata/sel139's round 2, W06; docs/planning/PHASE-139 - file
// selection qualifiers.md, C.4).
const (
	DateColumnCreated DateColumn = iota
	DateColumnModified
	DateColumnExpired
	DateColumnBackup
	DateColumnEffective
	DateColumnRecording
)

// DateColumnNames are /DATE's keywords, each a column; ALL is every one.
var DateColumnNames = []string{"CREATED", "MODIFIED", "EXPIRED", "BACKUP", "EFFECTIVE", "RECORDING"}

// DateColumns are the columns /DATE's keywords name, in the order VMS
// shows them whatever the order given; ok is false, with the word, for a
// keyword that isn't one (an abbreviation is one, a word longer than its
// name isn't: round 2's M20).
func DateColumns(words []string) (cols []DateColumn, bad string, ok bool) {
	want := map[DateColumn]bool{}

	for _, w := range words {
		w = strings.ToUpper(strings.TrimSpace(w))
		if w == "" {
			continue
		}

		if strings.HasPrefix("ALL", w) {
			for c := range DateColumnNames {
				want[DateColumn(c)] = true
			}

			continue
		}

		found := -1

		for c, name := range DateColumnNames {
			if strings.HasPrefix(name, w) {
				if found >= 0 {
					return nil, w, false
				}

				found = c
			}
		}

		if found < 0 {
			return nil, w, false
		}

		want[DateColumn(found)] = true
	}

	for c := range DateColumnNames {
		if want[DateColumn(c)] {
			cols = append(cols, DateColumn(c))
		}
	}

	return cols, "", true
}

// dateColumnText is one date column's text: the date, or for one never
// set "<None specified>" ("<No backup recorded>" for the backup date),
// where a date's leading blank would be (W06's alignment). Effective and
// recording dates are never set on govax's volumes.
func dateColumnText(d DateColumn, a FileAttributes) string {
	var t uint64

	switch d {
	case DateColumnCreated:
		t = a.Created
	case DateColumnModified:
		t = a.Revised
	case DateColumnExpired:
		t = a.Expires
	case DateColumnBackup:
		if a.Backup == 0 {
			return " <No backup recorded>"
		}

		t = a.Backup
	}

	if t == 0 {
		return " <None specified>"
	}

	return directoryTime(t)
}
