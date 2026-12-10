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
// lines between to fill it. A block of letters too wide for the form is
// left out.

// pageText is what every separation page of one file or job needs.
type pageText struct {
	width, lines int // the form's width, and its lines to a page
	letter       byte
	digit        byte
	banner       string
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
	per := max(p.lines, 1)
	total := (len(lines) + reserve + per - 1) / per * per
	filler := total - reserve - len(lines)

	out := make([]string, 0, len(lines)+filler)
	out = append(out, lines[:at]...)

	for range filler {
		out = append(out, blank)
	}

	return append(out, lines[at:]...)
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
// line has the banner in the digits.
func (p *pageText) fileBorder() []string {
	letters := strings.Repeat(string(p.letter), 10)
	digits := max(p.width-28, 0)
	edge := letters + "    " + strings.Repeat(string(p.digit), digits) + "    " + letters

	middle := ""
	if len(p.banner)+4 > digits {
		middle = strings.TrimRight(centerText(p.banner, p.width), " ")
	} else {
		middle = letters + "    " + bannerIn(p.banner, p.digit, digits) + "    " + letters
	}

	return []string{edge, middle, edge}
}

// jobBorder is a job page's border: the digit across the page, the banner
// in its middle line.
func (p *pageText) jobBorder() []string {
	edge := strings.Repeat(string(p.digit), p.width)

	middle := ""
	if len(p.banner)+4 > p.width {
		middle = strings.TrimRight(centerText(p.banner, p.width), " ")
	} else {
		middle = bannerIn(p.banner, p.digit, p.width)
	}

	return []string{edge, middle, edge}
}

// bannerIn is width digits with the banner in their middle, two blanks
// on either side of it, an odd digit on the right.
func bannerIn(banner string, digit byte, width int) string {
	left := (width - len(banner) - 4) / 2
	right := width - len(banner) - 4 - left

	return strings.Repeat(string(digit), left) + "  " + banner + "  " + strings.Repeat(string(digit), right)
}

// centerText is text centered in width columns.
func centerText(text string, width int) string {
	if len(text) >= width {
		return text
	}

	left := (width - len(text)) / 2

	return strings.Repeat(" ", left) + text + strings.Repeat(" ", width-len(text)-left)
}

// wrapWords breaks text into lines of at most width-1 columns at its
// blanks; two blanks inside a line stay two. A word too long for a line
// is cut.
func wrapWords(text string, width int) []string {
	limit := max(width-1, 1)

	var (
		lines []string
		line  string
		begun bool
	)

	for word := range strings.SplitSeq(text, " ") {
		switch {
		case !begun:
			if word == "" {
				continue
			}

			line, begun = word, true
		case len(line)+1+len(word) <= limit:
			line += " " + word
		default:
			lines = append(lines, strings.TrimRight(line, " "))
			line, begun = word, word != ""
		}

		for len(line) > limit {
			lines = append(lines, line[:limit])
			line = line[limit:]
		}
	}

	if begun {
		lines = append(lines, strings.TrimRight(line, " "))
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
func (p *pageText) flagBody(reserve int) []string {
	lines := p.fileBorder()
	lines = append(lines, p.noteLines()...)

	name, typ := splitNameType(p.file.NameType)

	blocks := [][]string{p.centered(p.job.User, false), p.centered(name, true), p.centered(typ, true)}
	first := true

	for _, b := range blocks {
		if b == nil {
			continue
		}

		if !first {
			lines = append(lines, blank, blank)
		}

		lines, first = append(lines, b...), false
	}

	at := len(lines)

	lines = append(lines, p.fileParagraph()...)
	lines = append(lines, blank)
	lines = append(lines, p.jobParagraph("started", p.start)...)
	lines = append(lines, blank)
	lines = append(lines, p.fileBorder()...)

	return p.fill(lines, at, reserve)
}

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
	n := max((p.width-22)/9, 1)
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

// endBlock is "END OF FILE" (or "END OF JOB") in block letters with border
// pieces beside its middle three rows; on a form too narrow for it, its
// short form ("EOF"), or nothing.
func (p *pageText) endBlock(long, short string, edge func(n int) string, sides int) []string {
	text := long
	if blockWidth(text, false)+sides+4 > p.width {
		text = short
	}

	w := blockWidth(text, false)
	if w+sides+4 > p.width {
		return nil
	}

	free := p.width - w - 4 - sides
	left := free / 2
	right := free - left

	pad := len(edge(left)) + 2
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

// qualifiers is a file trailer page's "Qualifiers:" line, wrapped, its
// later lines indented twelve.
func qualifierLines(items []string, width int) []string {
	const lead = "Qualifiers: "

	limit := max(width-1, len(lead)+1)
	line := lead
	fresh := true

	var lines []string

	for _, item := range items {
		for item != "" {
			room := limit - len(line)

			switch {
			case len(item)+1 <= room:
				line += item + " "
				item = ""
				fresh = false
			case !fresh:
				lines = append(lines, strings.TrimRight(line, " "))
				line, fresh = strings.Repeat(" ", len(lead)), true
			default:
				line += item[:room]
				item = item[room:]
				lines = append(lines, line)
				line, fresh = strings.Repeat(" ", len(lead)), true
			}
		}
	}

	return append(lines, strings.TrimRight(line, " "))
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
func (p *pageText) trailerPage(burst, flag bool) []string {
	letters := strings.Repeat(string(p.letter), 10)
	edge := func(n int) string { return letters + "   " + strings.Repeat(string(p.digit), n) }

	lines := p.endBlock("END OF FILE", "EOF", edge, 26)

	name := p.centered(p.file.NameType, false)
	if user := p.centered(p.job.User, false); name != nil && user != nil {
		lines = append(lines, blank, blank)
		lines = append(lines, user...)
		lines = append(lines, blank, blank)
		lines = append(lines, name...)
	}

	at := len(lines)

	lines = append(lines, qualifierLines(p.trailerQualifiers(burst, flag), p.width)...)
	lines = append(lines, blank)
	lines = append(lines, p.fileParagraph()...)
	lines = append(lines, blank)
	lines = append(lines, p.jobParagraph("completed", p.end)...)
	lines = append(lines, blank)
	lines = append(lines, p.fileBorder()...)
	lines = append(lines, blank)
	lines = append(lines, p.ruler()...)

	return p.fill(lines, at, 2)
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
	edge := func(n int) string { return strings.Repeat(string(p.digit), n) }

	lines := p.endBlock("END OF JOB", "EOJ", edge, 0)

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
