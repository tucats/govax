package listing

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/source"
)

// The heading's columns, and the page's size when Input.PageLines gives
// none: 60 lines, the LIB$ manual's suggestion for a listing on a
// 66-line printer page (LIB$LP_LINES less three lines of top margin and
// three of bottom margin), so that a page prints on one sheet of the
// print symbiont's DEFAULT form, whose bottom margin is 6. Its width is
// MACRO's listing's; a source line too long for it runs past the edge
// rather than being cut.
const (
	defaultPageLines = 60
	headingLines     = 3  // the heading's two lines and a blank one
	dateColumn       = 64 // where the date and the file's date start
	dateWidth        = 20
	versionWidth     = 30
	specWidth        = 44 // the most of a file's specification line 2 shows
	nameWidth        = 31 // the most of a procedure's name or an IDENT shown
	tabStop          = 8
)

// Input is everything a listing shows.
type Input struct {
	// Lines are every line the preprocessor read, in order, and Marks
	// their Table 3-2 marks, Marks[i] Lines[i]'s; Controls are the
	// listing control statements obeyed (prep.Output).
	Lines    []*source.Line
	Marks    []prep.Mark
	Controls []prep.Control

	// Tokens are the tokens the parser reads (prep.Output's), whose
	// Origins give /SHOW=TRACE's and EXPANSION's lines (replacements.go).
	Tokens []lex.Token

	// Levels are the nesting levels of the lines where statements start
	// (Levels).
	Levels map[*source.Line]int

	// Messages are the compilation's messages, in the order reported,
	// the summary last.
	Messages []diag.Message

	// Show is what /SHOW asks for.
	Show Show

	// Procedure is the first external procedure's name, which heads every
	// page, and Ident its IDENT (Ident).
	Procedure, Ident string

	// Revised are the source files' revision dates, by specification,
	// for the heading's second line; a file with none shows no date.
	Revised map[string]time.Time

	// Maps are each block's storage map (with /SHOW=MAP; none after
	// errors), Psects the object's program sections (none without an
	// object), and Definitions the blocks, for the Procedure Definition
	// Map; CommandLine is the command, which ends the map
	// (storagemap.go).
	Maps        []Map
	Psects      []Psect
	Definitions []Definition
	CommandLine string

	// CrossRefs are each block's cross reference, with /CROSS_REFERENCE,
	// made after errors too.
	CrossRefs []CrossRef

	// Machine is the generated code, a run of a PL/I line's at a time in
	// the MACRO file's order, with /MACHINE_CODE, and MachinePlace where
	// it goes: MachineInterspersed, MachineBefore, or MachineAfter
	// (machine.go).
	Machine      []MachineGroup
	MachinePlace string

	// Statistics are the statistics' lines, which end the listing with
	// /SHOW=STATISTICS.
	Statistics []string

	// Version and Compiled are the compiler's version and the
	// compilation's time.
	Version  string
	Compiled time.Time

	// PageLines is how many lines a page has, its heading included; 0
	// (or too few for a heading and a line) is 60.
	PageLines int
}

// switches are the listing controls' switches (20.2.3.15, 16): each starts
// on, and a part of the listing appears where both /SHOW and its switch
// say so. %LIST_ALL and %NOLIST_ALL set them all.
type switches struct {
	source, include, machine, dictionary bool
}

// obey applies a control statement to the switches.
func (s *switches) obey(statement string) {
	on := !strings.HasPrefix(statement, "NO")
	what := strings.TrimPrefix(strings.TrimPrefix(statement, "NO"), "LIST_")

	switch what {
	case "ALL":
		*s = switches{source: on, include: on, machine: on, dictionary: on}
	case "SOURCE":
		s.source = on
	case "INCLUDE":
		s.include = on
	case "MACHINE":
		s.machine = on
	case "DICTIONARY":
		s.dictionary = on
	}
}

// Make lays out the listing, a string per line, each page's first starting
// with a form feed.
func Make(in Input) []string {
	p := &pager{in: in, sourcePages: map[*source.File]int{}}
	p.lines = in.PageLines

	if p.lines <= headingLines {
		p.lines = defaultPageLines
	}

	if in.Show.Trace || in.Show.Expansion {
		p.replacements = newReplacements(in.Tokens)
	}

	if in.MachinePlace == MachineInterspersed {
		p.machine = machineByLine(in.Machine)
	}

	hidden := p.machineHidden()

	if in.MachinePlace == MachineBefore {
		p.machineSection(hidden)
		p.needPage = true
	}

	p.source(hidden)

	if in.MachinePlace == MachineAfter {
		p.machineSection(hidden)
	}

	p.maps()

	if in.Show.Statistics && len(in.Statistics) > 0 {
		p.needPage = true
		p.keep(in.Statistics)
	}

	if p.page == 0 {
		p.newPage()
	}

	return p.out
}

// source writes the source's lines, each under the page heading the
// listing controls leave in force, with the messages about each under it,
// and last the messages that belong to no line.
func (p *pager) source(hidden map[int]bool) {
	about, unplaced := p.placeMessages()

	ends := map[*source.Line][]prep.Control{}
	for _, c := range p.in.Controls {
		ends[c.End] = append(ends[c.End], c)
	}

	p.firstHeadings(ends)

	on := switches{source: true, include: true, machine: true, dictionary: true}

	for i, line := range p.in.Lines {
		p.turnPage(line)

		var mark prep.Mark
		if i < len(p.in.Marks) {
			mark = p.in.Marks[i]
		}

		listed := p.in.Show.Source && on.source
		if line.Depth() > 0 {
			listed = listed && p.in.Show.Include && on.include
		}

		if listed || len(about[i]) > 0 {
			p.keep(p.lineWithMessages(line, mark, about[i]))
		}

		if code := p.machine[line.Listing]; len(code) > 0 && !hidden[line.Listing] {
			p.keep(machineLines(code))
		}

		for _, c := range ends[line] {
			switch c.Statement {
			case "PAGE":
				p.needPage = true
			case "TITLE":
				p.title = c.Text
			case "SBTTL":
				p.subtitle = c.Text
			default:
				on.obey(c.Statement)
			}
		}
	}

	if len(unplaced) > 0 {
		p.blank(1)
	}

	for _, m := range unplaced {
		p.keep(strings.Split(m.String(), "\n"))
	}
}

// firstHeadings has the first page's heading take the %TITLE and %SBTTL
// statements written before the program's first statement, so that a
// title at the top of a file heads its first page: elsewhere a heading
// statement takes effect on the page after the one it's on, and the first
// page has begun by the time its line is listed. (Where the manual's
// compiler puts them isn't shown; this is govax's choice.)
func (p *pager) firstHeadings(ends map[*source.Line][]prep.Control) {
	for _, line := range p.in.Lines {
		if _, ok := p.in.Levels[line]; ok {
			return
		}

		for _, c := range ends[line] {
			switch c.Statement {
			case "TITLE":
				p.title = c.Text
			case "SBTTL":
				p.subtitle = c.Text
			}
		}
	}
}

// turnPage notes the file a line is from, for the heading: a new file of
// the command's starts a page, as does a form feed in the source, which
// also counts a source page (the heading's "(n)").
func (p *pager) turnPage(line *source.Line) {
	file := line.File
	if _, ok := p.sourcePages[file]; !ok {
		p.sourcePages[file] = 1
	}

	if strings.ContainsRune(line.Text, '\f') {
		p.sourcePages[file]++
		p.needPage = true
	}

	if file.Depth == 0 && file != p.file {
		if p.file != nil {
			p.needPage = true
		}

		p.file = file
	}

	if p.file != nil && file.Depth == 0 {
		p.sourcePage = p.sourcePages[file]
	}
}

// placeMessages sorts the messages into those about each line, by the
// line's index in Lines, and those about none. A message knows its line's
// number in the compilation, or failing that its file and line.
func (p *pager) placeMessages() (map[int][]diag.Message, []diag.Message) {
	byListing := map[int]int{}
	byFileLine := map[string]int{}

	for i, line := range p.in.Lines {
		byListing[line.Listing] = i

		key := fmt.Sprintf("%s:%d", line.File.Spec, line.Number)
		if _, ok := byFileLine[key]; !ok {
			byFileLine[key] = i
		}
	}

	about := map[int][]diag.Message{}

	var unplaced []diag.Message

	for _, m := range p.in.Messages {
		i, ok := -1, false

		switch {
		case m.Pos.Listing > 0:
			i, ok = byListing[m.Pos.Listing]
		case m.Pos.Line > 0:
			i, ok = byFileLine[fmt.Sprintf("%s:%d", m.Pos.File, m.Pos.Line)]
		}

		if ok {
			about[i] = append(about[i], m)
		} else {
			unplaced = append(unplaced, m)
		}
	}

	return about, unplaced
}

// notation is the one mark the notation column shows of a line's marks:
// a line passed over first, then a procedure's, then an included line's,
// then a comment's. (Table 3-2 doesn't say which wins; govax's choice.)
func notation(m prep.Mark) string {
	for _, choice := range []struct {
		bit    prep.Mark
		letter string
	}{{prep.NotUsed, "*"}, {prep.InProcedure, "P"}, {prep.Included, "I"}, {prep.CommentOnly, "|"}} {
		if m&choice.bit != 0 {
			return choice.letter
		}
	}

	return ""
}

// lineWithMessages is a source line as the listing shows it, its number,
// level, and notation before it, then for each message about it a pointer
// to its column and the message's first line. (The message's lines on the
// terminal that say where it is and quote the line aren't needed here.)
func (p *pager) lineWithMessages(line *source.Line, mark prep.Mark, messages []diag.Message) []string {
	level := ""
	if n, ok := p.in.Levels[line]; ok {
		level = fmt.Sprint(n)
	}

	prefix := fmt.Sprintf("%5d %3s %1s  ", line.Listing, level, notation(mark))
	out := []string{strings.TrimRight(prefix+expand(line.Text), " ")}

	out = append(out, p.replacements.lines(line, p.in.Show.Trace, p.in.Show.Expansion, func(letter string) string {
		return fmt.Sprintf("%5s %3s %1s  ", "", "", letter)
	})...)

	for _, m := range messages {
		if m.Pos.Column > 0 {
			out = append(out, strings.Repeat(" ", len(prefix)+columnWidth(line.Text, m.Pos.Column))+"^")
		}

		out = append(out, headline(m))
	}

	return out
}

// headline is a message's first line.
func headline(m diag.Message) string {
	text, _, _ := strings.Cut(m.String(), "\n")

	return text
}

// expand is a source line with its tabs made blanks, so its columns on a
// page are those a terminal shows, and any other control character made a
// blank, so a form feed in a source starts no page of its own.
func expand(text string) string {
	var b strings.Builder

	for i := range len(text) {
		switch c := text[i]; {
		case c == '\t':
			b.WriteString(strings.Repeat(" ", tabStop-b.Len()%tabStop))
		case c < ' ' || c == 0x7F:
			b.WriteByte(' ')
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// columnWidth is how far along a page a column of a source line is (from
// 1, as a message counts it). A column past the line's end is that far
// past on the page.
func columnWidth(text string, column int) int {
	before := column - 1
	if before <= len(text) {
		return len(expand(text[:before]))
	}

	return before + len(expand(text)) - len(text)
}

// pager is Make's state: the lines so far, and what the heading says.
type pager struct {
	// lines is how many lines a page has, its heading included.
	lines int

	in  Input
	out []string

	// page is the page's number, and used how many of its lines are
	// written. needPage says the next line starts a page.
	page, used int
	needPage   bool

	// title and subtitle are %TITLE's and %SBTTL's text in force.
	title, subtitle string

	// file is the command's file being listed, which line 2 names, and
	// sourcePage its source page; sourcePages counts each file's pages.
	file        *source.File
	sourcePage  int
	sourcePages map[*source.File]int

	// replacements are the lines with replacements, with /SHOW=TRACE or
	// EXPANSION.
	replacements replacements

	// machine is each line's code, with /MACHINE_CODE=INTERSPERSED.
	machine map[int][]MachineLine
}

// machineHidden are the lines whose code %NOLIST_MACHINE hides: those
// after a %NOLIST_MACHINE (or %NOLIST_ALL) and before the next
// %LIST_MACHINE (or %LIST_ALL), each taking effect after the line it ends
// on.
func (p *pager) machineHidden() map[int]bool {
	hidden := map[int]bool{}

	if len(p.in.Machine) == 0 {
		return hidden
	}

	ends := map[*source.Line][]prep.Control{}
	for _, c := range p.in.Controls {
		ends[c.End] = append(ends[c.End], c)
	}

	on := switches{machine: true}

	for _, line := range p.in.Lines {
		if !on.machine {
			hidden[line.Listing] = true
		}

		for _, c := range ends[line] {
			on.obey(c.Statement)
		}
	}

	return hidden
}

// newPage starts a page with its heading:
//
//	METRIC  title                                                   1-DEC-2026 14:05:11  GOVAX PL/I V1.0-115            Page 1
//	V001  subtitle                                                  1-DEC-2026 09:12:40  DUA0:[WORK]METRIC.PLI;1 (1)
func (p *pager) newPage() {
	p.page++
	p.needPage = false

	spec, revised := "", ""

	if p.file != nil {
		spec = p.file.Spec
		if len(spec) > specWidth {
			spec = spec[len(spec)-specWidth:]
		}

		if t, ok := p.in.Revised[p.file.Spec]; ok && !t.IsZero() {
			revised = dateTime(t)
		}

		spec += fmt.Sprintf(" (%d)", p.sourcePage)
	}

	p.out = append(p.out,
		strings.TrimRight(fmt.Sprintf("\f%-*s%-*s %-*sPage %d", dateColumn, cut(p.in.Procedure)+"  "+p.title,
			dateWidth, dateTime(p.in.Compiled), versionWidth, "GOVAX PL/I V"+p.in.Version, p.page), " "),
		strings.TrimRight(fmt.Sprintf("%-*s%-*s %s", dateColumn, cut(p.in.Ident)+"  "+p.subtitle,
			dateWidth, revised, spec), " "),
		"")
	p.used = headingLines
}

// cut is a name as long as the heading lets it be.
func cut(text string) string {
	if len(text) > nameWidth {
		return text[:nameWidth]
	}

	return text
}

// dateTime is t as the heading shows it: 1-DEC-2026 14:05:11.
func dateTime(t time.Time) string {
	return strings.ToUpper(t.Format("2-Jan-2006 15:04:05"))
}

// keep writes lines on one page, on a new one if they don't fit on this
// one but would on a page of their own.
func (p *pager) keep(lines []string) {
	if p.page == 0 || p.needPage || (p.used+len(lines) > p.lines && len(lines) <= p.lines-headingLines) {
		p.newPage()
	}

	for _, line := range lines {
		if p.used >= p.lines {
			p.newPage()
		}

		p.out = append(p.out, line)
		p.used++
	}
}

// blank writes n blank lines, unless the next line starts a page anyway.
func (p *pager) blank(n int) {
	if p.page == 0 || p.needPage || p.used+n >= p.lines {
		return
	}

	for range n {
		p.out = append(p.out, "")
	}

	p.used += n
}
