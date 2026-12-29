package symbiont

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// The flag, burst, and trailer pages, laid out as VMS 7.1's symbiont laid
// them out (testdata/prt161, A.4 and A.5 of docs/planning/PHASE-161 -
// print queues.md). Each is a list of lines, each blank line a single
// blank; the caller ends the page with a form feed.
//
// A page is as wide as its form (its margins don't apply), and as long as
// a whole number of the form's pages: its block letters and borders at
// the top, the paragraphs about the file and job at the bottom, and blank
// lines between to fill it.
//
// A file's page is the fewest of the form's pages that hold its fixed
// parts: the borders, the paragraphs, a flag page's user name, a trailer
// page's "END OF FILE". The rest is added while there is room, in order:
// the block letters, then a trailer page's Qualifiers lines. A 20-line
// form's trailer page so has two pages, and at 80 columns the user's name
// and no Qualifiers lines, where at 60 columns it has the Qualifiers
// lines and no name (testdata/prt211's E and N cases). A block of letters
// too wide for the form is left out.

// pageText is what every separation page of one file or job needs.
type pageText struct {
	width, lines int // the form's width, and its lines to a page
	letter       byte
	digit        byte
	banner       string
	short        string // the banner for a form too narrow for it, or ""
	device       string
	job          *Job
	queue        *Queue
	file         *File
	start, end   time.Time
}

// blank is a blank line of a separation page.
const blank = " "

// fill puts filler blank lines at index at of lines, enough that the page
// is a whole number of the form's pages less reserve lines.
func (p *pageText) fill(lines []string, at, reserve int) []string {
	filler := p.room(len(lines), reserve)

	out := make([]string, 0, len(lines)+filler)
	out = append(out, lines[:at]...)
	out = append(out, blanks(filler)...)

	return append(out, lines[at:]...)
}

// room is how many more lines fit on a page that has fixed lines so far:
// the page is the fewest of the form's pages that hold them, less reserve
// lines.
func (p *pageText) room(fixed, reserve int) int {
	per := max(p.lines, 1)
	total := (fixed + reserve + per - 1) / per * per

	return total - reserve - fixed
}

// blanks are n blank lines.
func blanks(n int) []string {
	out := make([]string, max(n, 0))
	for i := range out {
		out[i] = blank
	}

	return out
}

// centered is block text centered on the page, or nothing when it's too
// wide for it.
func (p *pageText) centered(text string, double bool) []string {
	w := blockWidth(text, double)
	if text == "" || w > p.width {
		return nil
	}

	return blankRows(blockRows(text, double, (p.width-w)/2))
}

// blankRows makes each empty row a single blank, as a page's blank lines.
func blankRows(rows []string) []string {
	for i, r := range rows {
		if r == "" {
			rows[i] = blank
		}
	}

	return rows
}

// fileBorder is a file page's three-line border: ten of the letter, four
// blanks, the digit to fill, four blanks, ten of the letter; its middle
// line has the banner written over it.
func (p *pageText) fileBorder() []string {
	letters := strings.Repeat(string(p.letter), 10)
	digits := max(p.width-28, 0)
	edge := letters + "    " + strings.Repeat(string(p.digit), digits) + "    " + letters

	return []string{edge, p.bannerOver(edge), edge}
}

// jobBorder is a job page's border: the digit across the page, the banner
// written over its middle line.
func (p *pageText) jobBorder() []string {
	edge := strings.Repeat(string(p.digit), p.width)

	return []string{edge, p.bannerOver(edge), edge}
}

// bannerOver is a border's middle line: the border's line with the banner
// written over its middle, an odd column on the right. What VMS 7.1 wrote
// at each width (testdata/prt211's W cases; its banner has 56
// characters):
//
//   - With room for it, the banner has two blanks on either side. At 132
//     columns the digits show beside them, at 80 only the ten letters,
//     and at 65 two letters and three. At 60 the line is the banner and
//     its blanks.
//   - A form too narrow for the blanks has the banner without them: at 59
//     columns, a letter, the banner, and two letters.
//   - A form narrower than the banner has the banner's first columns: at
//     55 columns, all of it but its last character.
//   - A form narrower still has a shorter banner, where the printer has
//     one: VMS's is "DEC" for "Digital Equipment Corporation", at 50
//     columns and less.
//
// Where VMS changes to the shorter banner is unconfirmed between 51 and
// 54 columns; here it is wherever more than one of the banner's
// characters would be lost. Whether the blanks go one at a time (57 and
// 58 columns) is unconfirmed too; here they go together.
func (p *pageText) bannerOver(line string) string {
	text := p.banner
	if p.short != "" && len(text) > p.width+1 {
		text = p.short
	}

	if len(text)+4 <= p.width {
		text = "  " + text + "  "
	}

	if len(text) >= p.width || len(line) < p.width {
		return strings.TrimRight(text[:min(len(text), max(p.width, 0))], " ")
	}

	left := (p.width - len(text)) / 2

	return strings.TrimRight(line[:left]+text+line[left+len(text):], " ")
}

// wrapWords breaks text into lines for a page width columns wide, as
// VMS 7.1's symbiont filled the paragraphs of its flag and trailer pages
// (testdata/prt211, 272 paragraphs at widths from 40 to 132):
//
//   - The text is broken at its blanks, each line shorter than width: at
//     most width-1 columns, the last line too. Where the first width
//     columns of what is left hold no blank, the line is those columns,
//     whatever word they cut. Two blanks inside a line stay two.
//   - If that takes more lines than the text's length needs at width
//     columns a line, the text isn't broken at blanks at all: it is cut
//     every width columns, mid-word or not, so a blank may begin a line.
//
// So a paragraph never takes more lines than its length needs, and a
// narrow form's paragraphs are mostly cut. A line's blanks at its end
// aren't printed.
func wrapWords(text string, width int) []string {
	width = max(width, 1)

	// The lines that the text's length needs, and no more.
	needs := (len(text) + width - 1) / width

	var lines []string

	for rest := strings.TrimRight(text, " "); rest != ""; {
		if len(rest) < width {
			lines = append(lines, rest)

			break
		}

		at := strings.LastIndexByte(rest[:width], ' ')
		if at <= 0 {
			lines = append(lines, rest[:width])
			rest = rest[width:]
		} else {
			lines = append(lines, strings.TrimRight(rest[:at], " "))
			rest = strings.TrimLeft(rest[at+1:], " ")
		}

		if len(lines) > needs {
			break
		}
	}

	if len(lines) <= needs {
		return lines
	}

	lines = lines[:0]

	for rest := text; rest != ""; {
		n := min(width, len(rest))
		lines = append(lines, strings.TrimRight(rest[:n], " "))
		rest = rest[n:]
	}

	return lines
}

// dateText is a time as the pages write it, "9-DEC-2026 17:30".
func dateText(t time.Time) string {
	return strings.ToUpper(t.Format("2-Jan-2006 15:04"))
}

// paddedDate is a time with its day padded to two, " 9-DEC-2026 17:30".
func paddedDate(t time.Time) string {
	return fmt.Sprintf("%17s", dateText(t))
}

// fileParagraph is what a file page says of its file.
func (p *pageText) fileParagraph() []string {
	f := p.file.Info

	text := fmt.Sprintf("File %s %s, last revised on %s, is a %d block %s file owned by UIC %s.  "+
		"The records are %s.  The longest record is %d bytes.",
		f.Name, f.FID, paddedDate(f.Revised), f.Blocks, f.Organization, f.Owner, f.Records, f.Longest)

	return wrapWords(text, p.width)
}

// jobParagraph is what a page says of its job, which started or completed
// as done says.
func (p *pageText) jobParagraph(done string, when time.Time) []string {
	j := p.job

	account := j.Account
	if account == "" {
		account = " "
	}

	text := fmt.Sprintf("Job %s (%d) queued to %s on %s by user %s, UIC %s, under account %s at priority %d, "+
		"%s on printer %s on %s from queue %s.",
		j.Name, j.Entry, j.Queue, dateText(j.Queued), j.User, j.UIC, account, j.Priority,
		done, p.device, dateText(when), j.Queue)

	return wrapWords(text, p.width)
}

// noteLines are the note's lines on a flag page.
func (p *pageText) noteLines() []string {
	if p.job.Note == "" {
		return []string{blank, blank}
	}

	return append(append([]string{blank}, wrapWords("NOTE: "+p.job.Note, p.width)...), blank)
}

// flagBody is a file flag page without its last lines, filled to the
// form's pages less reserve lines.
//
// Its fixed parts are the borders, the note, the user's name in block
// letters, and the two paragraphs. Below the user's name go the file's
// name and its type and version, each in letters of double size, where
// the page has the room: 32 lines more. Where it hasn't, the file's name
// goes there in letters of the ordinary size, as a trailer page has it
// (nameBlock), if that fits: a 20-line form's flag page has it at 100
// columns, and at 80 only the second flag page of a burst page has, with
// its one more line (testdata/prt211's L cases).
func (p *pageText) flagBody(reserve int) []string {
	top := p.fileBorder()
	top = append(top, p.noteLines()...)

	// The blocks follow the note with nothing between, and one another
	// after two blank lines.
	blocks := 0
	block := func(rows []string) []string {
		if rows == nil {
			return nil
		}

		if blocks++; blocks > 1 {
			return append(blanks(2), rows...)
		}

		return rows
	}

	top = append(top, block(p.centered(p.job.User, false))...)

	bottom := p.fileParagraph()
	bottom = append(bottom, blank)
	bottom = append(bottom, p.jobParagraph("started", p.start)...)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.fileBorder()...)

	free := p.room(len(top)+len(bottom), reserve)
	name, typ := splitNameType(p.file.NameType)
	were := blocks

	large := block(p.centered(name, true))
	large = append(large, block(p.centered(typ, true))...)

	if len(large) > free || large == nil {
		blocks = were
		large = block(p.nameBlock())
	}

	if len(large) <= free {
		top = append(top, large...)
		free -= len(large)
	}

	return append(append(top, blanks(free)...), bottom...)
}

// nameBlock is the file's name in block letters of the ordinary size, as
// a trailer page has it: its name, type, and version where the form is
// wide enough for them all, and otherwise its name alone, cut to the
// characters the form has room for.
//
// VMS 7.1 showed PRT211S.TXT;1 whole from 90 columns, "PRT211S" from 59
// to 80, "PRT211" at 45, 50, and 55, and "PRT2" at 40 (testdata/prt211's
// W cases). The count here, twice the letters of double size that the
// form holds, is the simplest that gives those five; what a longer name
// shows is unconfirmed.
func (p *pageText) nameBlock() []string {
	if b := p.centered(p.file.NameType, false); b != nil {
		return b
	}

	name, _ := splitNameType(p.file.NameType)
	if n := 2 * (p.width / doubleCell); len(name) > n {
		name = name[:n]
	}

	return p.centered(name, false)
}

// doubleCell is the columns that a block letter of double size takes with
// the gap after it.
const doubleCell = 14

// splitNameType divides "PRT161S.TXT;1" into its name and its type and
// version, the two blocks of a flag page.
func splitNameType(s string) (string, string) {
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return s[:i], s[i:]
	}

	return s, ""
}

// jobFlagBody is a job flag page without its last lines.
func (p *pageText) jobFlagBody(reserve int) []string {
	lines := p.jobBorder()
	lines = append(lines, p.noteLines()...)

	if b := p.centered(p.job.User, true); b != nil {
		lines = append(lines, b...)
		lines = append(lines, blank, blank)
	}

	lines = append(lines, p.centered(p.job.Name, false)...)
	at := len(lines)

	lines = append(lines, p.centered("JOB "+strconv.Itoa(p.job.Entry), false)...)
	lines = append(lines, blank, blank)
	lines = append(lines, p.jobParagraph("started", p.start)...)
	lines = append(lines, blank)
	lines = append(lines, p.jobBorder()...)

	return p.fill(lines, at, reserve)
}

// bars are a burst page's six lines of "OpenVMS", to lie across the
// paper's fold, the last overprinted with a blank.
func (p *pageText) bars() []string {
	n := max((p.width-18)/9, 1)
	row := strings.TrimSuffix(strings.Repeat("OpenVMS  ", n), "  ")

	lines := make([]string, 6)
	for i := range lines {
		indent := 10
		if i%2 == 1 {
			indent = 14
		}

		lines[i] = strings.Repeat(" ", indent) + row
	}

	lines[5] += "\r "

	return lines
}

// burst is a burst page: a flag page, the bars, and the flag page again.
func (p *pageText) burst(body func(reserve int) []string) []string {
	lines := body(2)
	lines = append(lines, blank, blank)
	lines = append(lines, p.bars()...)
	lines = append(lines, blank)

	return append(lines, body(1)...)
}

// FilePages are the lines of a file flag page.
func (p *pageText) flagPage() []string {
	return append(p.flagBody(2), blank, blank)
}

// jobFlagPage is a job flag page.
func (p *pageText) jobFlagPage() []string {
	return append(p.jobFlagBody(2), blank)
}

// longEndWidth is the narrowest form whose trailer pages say "END OF
// FILE" in full: VMS 7.1 wrote "EOF" at 131 columns and less, though the
// longer text fits from 105 (testdata/prt211's W14 to W24). That a job's
// "END OF JOB" goes by the same width is unconfirmed.
const longEndWidth = 132

// endBlock is "END OF FILE" (or "END OF JOB") in block letters with border
// pieces beside its middle three rows; on a form of less than 132
// columns, its short form ("EOF"). edge gives the first n columns of the
// border's left piece, and the right piece is its mirror image.
func (p *pageText) endBlock(long, short string, edge func(n int) string) []string {
	text := short
	if p.width >= longEndWidth {
		text = long
	}

	w := blockWidth(text, false)
	if w+4 > p.width {
		return nil
	}

	free := p.width - w - 4
	left := free / 2
	right := free - left

	pad := left + 2
	rows := blockRows(text, false, 0)
	out := make([]string, len(rows))

	for i, r := range rows {
		if i >= 2 && i <= 4 {
			out[i] = edge(left) + "  " + r + strings.Repeat(" ", w-len(r)) + "  " + reverseEdge(edge(right))
		} else {
			out[i] = strings.TrimRight(strings.Repeat(" ", pad)+r, " ")
		}

		if out[i] == "" {
			out[i] = blank
		}
	}

	return out
}

// reverseEdge turns a left edge ("HHHHHHHHHH   555") into its right one
// ("555   HHHHHHHHHH").
func reverseEdge(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}

	return string(b)
}

// ruler is a trailer page's last two lines, the columns numbered.
func (p *pageText) ruler() []string {
	var tens, ones strings.Builder

	for c := 1; c <= p.width; c++ {
		d := byte('0' + c%10)
		ones.WriteByte(d)

		if c%10 == 0 {
			tens.WriteByte(byte('0' + (c/10)%10))
		} else {
			tens.WriteByte(' ')
		}
	}

	return []string{strings.TrimRight(tens.String(), " "), ones.String()}
}

// qualifierLines are a file trailer page's "Qualifiers:" lines: the
// label, the qualifiers filled as a paragraph is (wrapWords) in the
// columns after it, and the later lines indented twelve.
//
// The text has one oddity of its own, which VMS 7.1's pages show
// wherever the qualifiers are cut and not broken at blanks: the
// qualifiers that fit in the first line's columns but two are followed
// by two blanks, and the rest by one each. "/LENGTH=20  /LIBRARY=..." is
// that seam (testdata/prt161's P63; testdata/prt211's N, W, and B
// cases, among them B02, whose 119 columns of qualifiers at a width of
// 120 have the two blanks and fill the line).
func qualifierLines(items []string, width int) []string {
	const lead = "Qualifiers: "

	columns := max(width-len(lead), 1)

	var text strings.Builder

	// seamed says the two blanks have been written: the qualifiers
	// from there on are the rest.
	seamed := false

	for i, item := range items {
		switch {
		case i == 0:
		case seamed, text.Len()+1+len(item) <= columns-2:
			text.WriteByte(' ')
		default:
			text.WriteString("  ")

			seamed = true
		}

		text.WriteString(item)
	}

	lines := wrapWords(text.String(), columns)

	for i, line := range lines {
		if i == 0 {
			lines[i] = lead + line
		} else {
			lines[i] = strings.Repeat(" ", len(lead)) + line
		}
	}

	return lines
}

// trailerQualifiers are the options a file printed with, as its trailer
// page lists them, in order of their names.
func (p *pageText) trailerQualifiers(burst, flag bool) []string {
	f, form := p.file, p.job.Form

	var items []string

	if burst {
		items = append(items, "/BURST")
	}

	if f.Copies > 1 {
		items = append(items, fmt.Sprintf("/COPIES=%d", f.Copies))
	}

	if p.noFeed() {
		items = append(items, "/NOFEED")
	} else {
		items = append(items, "/FEED")
	}

	if flag {
		items = append(items, "/FLAG")
	}

	items = append(items, "/FORM="+form.Name)

	if f.Header {
		items = append(items, "/HEADER")
	}

	items = append(items, fmt.Sprintf("/LENGTH=%d", form.Length), "/LIBRARY=SYS$LIBRARY:SYSDEVCTL.TLB")

	var margins []string

	for _, m := range []struct {
		name string
		n    int
	}{{"TOP", form.Top}, {"BOTTOM", form.Bottom}, {"LEFT", form.Left}, {"RIGHT", form.Right}} {
		if m.n > 0 {
			margins = append(margins, fmt.Sprintf("%s=%d", m.name, m.n))
		}
	}

	if len(margins) > 0 {
		items = append(items, "/MARGIN=("+strings.Join(margins, ",")+")")
	}

	if f.FirstPage > 0 || f.LastPage > 0 {
		items = append(items, pagesText(f.FirstPage, f.LastPage))
	}

	if f.Passall {
		items = append(items, "/PASSALL")
	}

	if f.Space {
		items = append(items, "/SPACE")
	}

	items = append(items, "/TRAILER")

	if !form.Wrap {
		items = append(items, "/TRUNCATE")
	}

	items = append(items, fmt.Sprintf("/WIDTH=%d", form.Width))

	if form.Wrap {
		items = append(items, "/WRAP")
	}

	return items
}

// pagesText is /PAGES as a trailer page names it.
func pagesText(first, last int) string {
	switch {
	case first <= 1 && last > 0:
		return fmt.Sprintf("/PAGES=%d", last)
	case last == 0:
		return fmt.Sprintf(`/PAGES=(%d,"")`, first)
	default:
		return fmt.Sprintf("/PAGES=(%d,%d)", first, last)
	}
}

// noFeed is whether the file prints without page breaks.
func (p *pageText) noFeed() bool {
	return !feeds(p.job, p.file, p.queue)
}

// trailerPage is a file trailer page.
//
// Its fixed parts are "END OF FILE", the two paragraphs, the border, and
// the ruler. The user's name and then the file's name go below "END OF
// FILE" in block letters while the page has room, each after two blank
// lines. The Qualifiers lines go above the paragraphs if the page then
// has their lines to spare and two more, a blank line above them and one
// below: a 20-line form's page at 100 columns, which has three lines
// free under the user's name, has no Qualifiers lines, though they are
// two (testdata/prt211's L04).
func (p *pageText) trailerPage(burst, flag bool) []string {
	letters := strings.Repeat(string(p.letter), 10)

	// The border's left piece: the ten letters, three blanks, and the
	// digit to fill. A narrow form has its first columns only: eight of
	// the letters at 40 columns.
	edge := func(n int) string {
		piece := letters + "   " + strings.Repeat(string(p.digit), max(n-13, 0))

		return piece[:max(min(n, len(piece)), 0)]
	}

	top := p.endBlock("END OF FILE", "EOF", edge)

	bottom := p.fileParagraph()
	bottom = append(bottom, blank)
	bottom = append(bottom, p.jobParagraph("completed", p.end)...)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.fileBorder()...)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.ruler()...)

	free := p.room(len(top)+len(bottom), 2)

	for _, b := range [][]string{p.centered(p.job.User, false), p.nameBlock()} {
		if b == nil {
			continue
		}

		if len(top) > 0 {
			b = append(blanks(2), b...)
		}

		if len(b) <= free {
			top = append(top, b...)
			free -= len(b)
		}
	}

	var options []string

	if q := qualifierLines(p.trailerQualifiers(burst, flag), p.width); len(q)+2 <= free {
		options = append(q, blank)
		free -= len(options)
	}

	lines := append(top, blanks(free)...)
	lines = append(lines, options...)

	return append(lines, bottom...)
}

// operatorBox is the job trailer page's box for the operator, beside
// "JOB n".
var operatorBox = []string{
	"+--------------------------------------+",
	"!                                      !",
	"! Received: .......................... !",
	"!                                      !",
	"! Date    : .......................... !",
	"!                                      !",
	"! Operator: .......................... !",
	"+--------------------------------------+",
}

// jobTrailerPage is a job trailer page.
func (p *pageText) jobTrailerPage() []string {
	edge := func(n int) string { return strings.Repeat(string(p.digit), max(n, 0)) }

	lines := p.endBlock("END OF JOB", "EOJ", edge)

	if user := p.centered(p.job.User, false); user != nil {
		lines = append(lines, blank, blank)
		lines = append(lines, user...)
	}

	if name := p.centered(p.job.Name, false); name != nil {
		lines = append(lines, blank, blank)
		lines = append(lines, name...)
	}

	at := len(lines)

	lines = append(lines, p.jobBox()...)
	lines = append(lines, blank)
	lines = append(lines, p.jobParagraph("completed", p.end)...)
	lines = append(lines, blank)
	lines = append(lines, p.jobBorder()...)
	lines = append(lines, blank)
	lines = append(lines, p.ruler()...)

	return p.fill(lines, at, 2)
}

// jobBox is "JOB n" in block letters beside the operator's box at the
// page's right edge; on a form too narrow for both, "JOB n" alone.
func (p *pageText) jobBox() []string {
	text := "JOB " + strconv.Itoa(p.job.Entry)
	w := blockWidth(text, false)
	boxAt := p.width - len(operatorBox[0])

	if boxAt < w+2 {
		return p.centered(text, false)
	}

	rows := blockRows(text, false, (boxAt-w)/2)
	out := make([]string, len(operatorBox))

	for i := range out {
		row := ""
		if i < len(rows) {
			row = rows[i]
		}

		out[i] = row + strings.Repeat(" ", boxAt-len(row)) + operatorBox[i]
	}

	return out
}
