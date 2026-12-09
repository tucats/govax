package dclcmd

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SEARCH (docs/planning/PHASE-139 - file selection qualifiers.md,
// subtask 10): the lines of files that hold strings, as the DCL
// Dictionary describes the command.
//
//	SEARCH filespec[,...] search-string[,...]
//
// What VMS 7.1 showed (testdata/sel139's E and K cases): a file's matches
// under a heading, a line of 30 asterisks and the file's name, when more
// than one file may be searched (a wildcard or a list); "Search file X ?
// [N]: " at /CONFIRM; nothing selected "%SEARCH-E-NOFILE, no file found",
// its value %X08D7804A, and a search that matched SS$_NORMAL. The rest is
// the Dictionary's words, and what they don't settle govax's
// (unconfirmed): the line /NUMBERS writes, /LOG's messages, the message
// and value of no match, a file not found's message, and /WINDOW's
// separators (the Dictionary says both 15 and 30 asterisks; govax takes
// 15 between windows of one file, 30 before each file).

// SearchOptions are SEARCH's parameters and qualifiers.
type SearchOptions struct {
	// Files and Strings are the two parameters' lists.
	Files, Strings []string

	// Exact is /EXACT: case counts. Match is /MATCH's keyword, "" for OR.
	Exact bool
	Match string

	// Heading is /HEADING's word: "" for the default (a heading when
	// more than one file may be searched), "YES" for /HEADING, "NO" for
	// /NOHEADING.
	Heading string

	// Numbers is /NUMBERS: each line's number before it.
	Numbers bool

	// Window is /WINDOW's values (none for /WINDOW alone), HasWindow
	// whether it was given; Remaining is /REMAINING.
	Window    []string
	HasWindow bool
	Remaining bool

	// Output is /OUTPUT's file, "" for SYS$OUTPUT; NoOutput /NOOUTPUT.
	Output   string
	NoOutput bool

	// Log is /LOG; NoWarnings /NOWARNINGS; Format /FORMAT's keyword.
	Log        bool
	NoWarnings bool
	Format     string

	// Selection is the file selection qualifiers and /CONFIRM.
	Selection SelectionQualifiers
}

// SEARCH's condition values: its facility, 0x8D7, and NOFILE's number as
// VMS 7.1 left them (%X08D7804A); NOMATCHES's govax's (unconfirmed).
const (
	searchFacility  = 0x8D7
	searchNoFile    = searchFacility<<16 | 0x8000 | 9<<3 | 2
	searchNoMatches = searchFacility<<16 | 0x8000 | 10<<3 | 3
)

// searchHeading and searchWindowRule are SEARCH's separators: before each
// file's matches, and between windows of one file.
const (
	searchHeading    = "******************************"
	searchWindowRule = "***************"
)

// Search is SEARCH: each file the specifications find and the selection
// takes, read, and its matching records shown.
func (c *Context) Search(o SearchOptions) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	sel, err := c.FileSelection(o.Selection)
	if err != nil {
		return err
	}

	m, err := newSearchMatcher(o)
	if err != nil {
		return err
	}

	specs := o.Files
	if len(specs) > 1 {
		specs = c.ContainerSession.ListElements(specs)
	}

	// /HEADING is the default's rule, a heading when more than one file
	// may be searched; one file has none even with it (VMS 7.1,
	// testdata/sel139's H09).
	headed := o.Heading != "NO" && (len(specs) > 1 || strings.ContainsAny(strings.Join(specs, ","), "*%"))

	var (
		out      strings.Builder
		searched int
		matched  int
		failure  error
	)

	emit := func(text string) {
		if o.NoOutput {
			return
		}

		if o.Output != "" {
			out.WriteString(text)

			return
		}

		c.Printf("%s", text)
	}

	for _, spec := range specs {
		if sel.Confirm.Quit() {
			break
		}

		err := c.ContainerSession.SearchFiles(spec, sel, func(f rms.SearchedFile) error {
			searched++

			// An empty file says so first, whatever the heading
			// (testdata/sel139's H10, H12).
			if len(f.Records) == 0 && !o.NoWarnings {
				c.Printf("%%SEARCH-I-NULLFILE, file %s contains no records\n", f.Name)
			}

			text, hits := m.file(f, headed)
			matched += hits

			emit(text)

			if o.Log {
				c.Printf("%s\n", searchLog(f, hits))
			}

			return nil
		})

		if err == nil || rms.IsLeftOut(err) {
			continue
		}

		// A file another process has open to write, which keeps SEARCH
		// out: OPENIN over RMS$_FLK, and the file counts as searched, with
		// no match (VMS 7.1: testdata/shr155's W1, NOMATCHES after it).
		var locked *rms.LockedError
		if errors.As(err, &locked) {
			searched++
			c.Printf("%%SEARCH-W-OPENIN, error opening %s as input\n%s\n", locked.Name, ConditionLine(rmsFLK))

			continue
		}

		// A specification that finds no file: OPENIN, and the next is
		// searched (testdata/sel139's H17, H18).
		failure = c.searchFailure(spec, err)
	}

	if o.Output != "" {
		if err := c.writeDirectoryListing("SEARCH-E", o.Output, out.String()); err != nil {
			return err
		}
	}

	switch {
	case searched == 0:
		return vmserrors.ConditionError{Status: searchNoFile, Text: "SEARCH-E-NOFILE, no file found"}
	case matched == 0:
		// An informational status: shown here, as DCL shows only
		// failures (unless /NOWARNINGS).
		nomatches := vmserrors.ConditionError{Status: searchNoMatches, Text: "SEARCH-I-NOMATCHES, no strings matched"}
		if !o.NoWarnings {
			c.Printf("%%%s\n", nomatches.Text)
		}

		return vmserrors.InhibitMessage(nomatches)
	}

	_ = failure // shown; a file searched leaves the command's status alone (H18)

	return nil
}

// searchFailure is SEARCH's message for spec, which found no file:
// "%SEARCH-W-OPENIN, error opening X as input" over RMS's reason, as VMS
// 7.1 said it (testdata/sel139's H17).
func (c *Context) searchFailure(spec string, err error) error {
	missing := c.ContainerSession.NotFound(spec)
	if missing == nil {
		return FileFailure(err, spec)
	}

	text := "SEARCH-W-OPENIN, error opening " + missing.Name + " as input\n" + StatusLines(missing.Status, missing.STV)
	c.Printf("%%%s\n", text)

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: missing.Status&^7 | stsInhibitMsg, Text: text})
}

// searchLog is /LOG's line for a file searched, as VMS 7.1 wrote it
// (testdata/sel139's H11, H12).
func searchLog(f rms.SearchedFile, hits int) string {
	if hits == 0 {
		return fmt.Sprintf("%%SEARCH-S-NOMATCH, %s - %d record%s", f.Name, len(f.Records), plural(uint32(len(f.Records))))
	}

	return fmt.Sprintf("%%SEARCH-S-MATCHED, %s - %d record%s, %d match%s", f.Name, len(f.Records),
		plural(uint32(len(f.Records))), hits, map[bool]string{true: "", false: "es"}[hits == 1])
}

// searchMatcher is SEARCH's strings and how a record matches them.
type searchMatcher struct {
	strings       [][]byte
	exact         bool
	match         string
	before, after int  // /WINDOW's lines before and after a match
	namesOnly     bool // /WINDOW=0
	windowed      bool // /WINDOW given (not /REMAINING alone): windows are ruled off
	numbers       bool
	format        string
}

// newSearchMatcher reads o's strings, /MATCH, /WINDOW, and /FORMAT.
func newSearchMatcher(o SearchOptions) (*searchMatcher, error) {
	m := &searchMatcher{exact: o.Exact, numbers: o.Numbers, match: strings.ToUpper(o.Match), format: strings.ToUpper(o.Format)}

	for _, s := range o.Strings {
		if !o.Exact {
			s = strings.ToUpper(s)
		}

		m.strings = append(m.strings, []byte(s))
	}

	switch m.match {
	case "", "OR", "AND", "NOR", "NAND", "EQV", "XOR":
	default:
		return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, m.match)
	}

	switch m.format {
	case "", "TEXT", "PASSALL", "DUMP", "NOFF", "NONULLS":
	default:
		return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, m.format)
	}

	if o.HasWindow {
		if err := m.window(o.Window); err != nil {
			return nil, err
		}

		m.windowed = m.before > 0 || m.after > 0
	}

	if o.Remaining {
		m.after = 1 << 30
	}

	return m, nil
}

// window reads /WINDOW's values: none, two lines before and after; n,
// n lines in all, half before (one more after when n is even); (n1,n2),
// n1 before and n2 after; 0, the names of the files that match alone.
func (m *searchMatcher) window(values []string) error {
	var n []int

	for _, v := range values {
		if strings.TrimSpace(v) == "" {
			continue
		}

		var i int
		if _, err := fmt.Sscan(strings.TrimSpace(v), &i); err != nil || i < 0 {
			return vmserrors.NewSegment(vmserrors.CLI_NUMBER, strings.TrimSpace(v))
		}

		n = append(n, i)
	}

	switch len(n) {
	case 0:
		m.before, m.after = 2, 2
	case 1:
		if n[0] == 0 {
			m.namesOnly = true

			return nil
		}

		m.before = (n[0] - 1) / 2
		m.after = n[0] - 1 - m.before
	default:
		m.before, m.after = n[0], n[1]
	}

	return nil
}

// matches reports whether record matches the strings as /MATCH says.
func (m *searchMatcher) matches(record []byte) bool {
	if !m.exact {
		record = bytes.ToUpper(record)
	}

	found := 0

	for _, s := range m.strings {
		if bytes.Contains(record, s) {
			found++
		}
	}

	all, any := found == len(m.strings), found > 0

	switch m.match {
	case "AND":
		return all
	case "NOR":
		return !any
	case "NAND":
		return !all
	case "EQV":
		return all || !any
	case "XOR":
		return any && !all
	default:
		return any
	}
}

// file is the text SEARCH shows for f, and how many of its records
// matched: under the heading if headed, each match with its window.
func (m *searchMatcher) file(f rms.SearchedFile, headed bool) (string, int) {
	var hits []int

	for i, r := range f.Records {
		if m.matches(r) {
			hits = append(hits, i)
		}
	}

	if len(hits) == 0 {
		return "", 0
	}

	var b strings.Builder

	if headed || m.namesOnly {
		if !m.namesOnly {
			b.WriteString(searchHeading + "\n")
		}

		b.WriteString(f.Name + "\n")
	}

	if m.namesOnly {
		return b.String(), len(hits)
	}

	// The windows, as VMS 7.1 showed them (testdata/sel139's H03 to
	// H06, H31): each match starts a window of its before-lines and
	// itself, ruled off from the one before unless its first line (the
	// match less its before-lines) was already shown; the lines after a
	// match are shown until the next match, which starts its own.
	last, afterLeft := -1, 0
	windowing := m.windowed
	isHit := make(map[int]bool, len(hits))

	for _, h := range hits {
		isHit[h] = true
	}

	show := func(i int) {
		if m.numbers {
			fmt.Fprintf(&b, "%6d\t", i+1)
		}

		b.WriteString(m.shown(f.Records[i]) + "\n")
		last = i
	}

	for i := range f.Records {
		switch {
		case isHit[i]:
			if windowing && last >= 0 && i-m.before > last {
				b.WriteString(searchWindowRule + "\n")
			}

			for j := max(0, i-m.before, last+1); j <= i; j++ {
				show(j)
			}

			afterLeft = m.after
		case afterLeft > 0:
			show(i)
			afterLeft--
		}
	}

	return b.String(), len(hits)
}

// searchMnemonics are the ASCII control characters' names, as /FORMAT
// shows them: "<NUL>" for 0.
var searchMnemonics = [...]string{
	"NUL", "SOH", "STX", "ETX", "EOT", "ENQ", "ACK", "BEL", "BS", "HT", "LF", "VT", "FF", "CR", "SO", "SI",
	"DLE", "DC1", "DC2", "DC3", "DC4", "NAK", "SYN", "ETB", "CAN", "EM", "SUB", "ESC", "FS", "GS", "RS", "US",
}

// shown is a record as /FORMAT shows it: PASSALL as it is; TEXT (the
// default) a control character's mnemonic but HT, CR, LF, VT, and FF's;
// NOFF FF's too; DUMP every one's; NONULLS DUMP's without the NULs.
func (m *searchMatcher) shown(record []byte) string {
	if m.format == "PASSALL" {
		return string(record)
	}

	var b strings.Builder

	for _, c := range record {
		switch {
		case c == 0 && m.format == "NONULLS":
			continue
		case c == 0x7F:
			b.WriteString("<DEL>")
		case c >= 0x20:
			b.WriteByte(c)
		case (m.format == "" || m.format == "TEXT" || m.format == "NOFF") && strings.ContainsRune("\t\r\n\v", rune(c)),
			(m.format == "" || m.format == "TEXT") && c == '\f':
			b.WriteByte(c)
		default:
			b.WriteString("<" + searchMnemonics[c] + ">")
		}
	}

	return b.String()
}
