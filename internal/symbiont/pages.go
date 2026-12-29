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
// page's "END OF FILE"; and never less than 34 lines (room). The rest is
// added while there is room, in order:
// the block letters, then a trailer page's Qualifiers lines. A 20-line
// form's trailer page so has two pages, and at 80 columns the user's name
// and no Qualifiers lines, where at 60 columns it has the Qualifiers
// lines and no name (testdata/prt211's E and N cases). A block of letters
// too wide for the form is left out.

// pageText is what every separation page of one file or job needs.
type pageText struct {
	width, length int // the form's width, and its length in lines
	letter        byte
	digit         byte
	banner        string
	short         string // the banner for a form too narrow for it, or ""
	device        string
	job           *Job
	queue         *Queue
	file          *File
	start, end    time.Time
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
//
// A separation page ends six lines above the end of the form's last page
// that it takes, and is written through the pages before that one from
// top to bottom: on a form of 20 lines, one page is 14 lines and two are
// 34. The six lines are the same whatever the form's own margins are: a
// form with a top margin of 1 and a bottom margin of 2 has the same 34
// (VMS 7.1: testdata/prt211b's P cases, forms of 16 to 56 lines with a
// bottom margin of 6, and testdata/prt161's and prt211's forms of 20
// lines with other margins). Six is a form's bottom margin when none is
// given; where VMS takes it from is unconfirmed.
//
// A separation page is never less than 34 lines, so a short form's has
// pages that its fixed lines don't need: on a form of 18 lines, where two
// pages are 30 lines, a flag page whose fixed lines are 26 takes three,
// 48 lines (the P cases). The least that VMS was seen to print is the
// 34 lines of a 20-line form's two pages; that 31 to 33 lines are too
// few is unconfirmed.
func (p *pageText) room(fixed, reserve int) int {
	length := max(p.length, separationBottom+1)
	total := length - separationBottom

	for total < max(fixed+reserve, separationLeast) {
		total += length
	}

	return total - reserve - fixed
}

const (
	// separationBottom is the lines that a separation page leaves at the
	// bottom of the last of the form's pages that it takes (room).
	separationBottom = 6

	// separationLeast is the fewest lines of a separation page (room).
	separationLeast = 34
)

// blanks are n blank lines.
func blanks(n int) []string {
	out := make([]string, max(n, 0))
	for i := range out {
		out[i] = blank
	}

	return out
}

// bannerLoss is how many of the banner's last characters a narrow form
// may lose before the shorter banner is used in its place (bannerOver).
const bannerLoss = 4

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
//     55 columns, all of it but its last character, and at 52, all but
//     its last four.
//   - A form narrower still has a shorter banner, where the printer has
//     one: VMS's is "DEC" for "Digital Equipment Corporation", at 51
//     columns and less (testdata/prt211b's T cases, every width from 50
//     to 60).
//
// So VMS changes to the shorter banner where more than four of the
// banner's characters would be lost. That the count is four for a banner
// of another length is unconfirmed: VMS has the one. The blanks go
// together: at 57 and 58 columns the banner has letters beside it.
func (p *pageText) bannerOver(line string) string {
	text := p.banner
	if p.short != "" && len(text) > p.width+bannerLoss {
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
//
// The text that is cut is the text as the breaking at blanks left it,
// which differs in one case. A line doesn't begin with a blank, and a
// blank can be next after a word that was cut at a line's end: breaking
// moves the line after it left over the blank, and where that line ends
// at a blank, the column that it left is one blank more. The paragraph
// of testdata/prt211b's T10, at 54 columns, is so: a file's name of 59
// characters is cut after 54, the blank that followed it is gone ("TXT;1"
// and "(13,1,0)" are together), and the next break, after "is a 1", has
// two blanks. That is one paragraph, and the rule is what explains it:
// a line moved left that ends where a word is cut, or the text's end, is
// unconfirmed (here its blank is taken out and nothing is added).
func wrapWords(text string, width int) []string {
	width = max(width, 1)
	text = strings.TrimRight(text, " ")

	// The lines that the text's length needs, and no more.
	needs := (len(text) + width - 1) / width

	var (
		lines []string
		moved strings.Builder // the text as breaking it at blanks left it
		pos   int             // how much of the text is in lines
	)

	for pos < len(text) && len(lines) <= needs {
		// A line doesn't begin with a blank. One can follow a word that
		// was cut at the line's end, or a break at the first of two.
		start := pos
		for start < len(text) && text[start] == ' ' {
			start++
		}

		if len(text)-start < width {
			lines = append(lines, text[start:])
			moved.WriteString(text[start:])
			pos = len(text)

			break
		}

		at := strings.LastIndexByte(text[start:start+width], ' ')
		if at <= 0 {
			lines = append(lines, text[start:start+width])
			moved.WriteString(text[start : start+width])
			pos = start + width

			continue
		}

		lines = append(lines, strings.TrimRight(text[start:start+at], " "))

		// The line was moved left over the blanks that began it, and
		// the columns that it left at its end are blanks.
		lead := start - pos
		pos = start + at + 1

		moved.WriteString(text[start:pos])
		moved.WriteString(strings.Repeat(" ", lead))
	}

	if len(lines) <= needs {
		return lines
	}

	moved.WriteString(text[pos:])
	lines = lines[:0]

	for rest := moved.String(); rest != ""; {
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
// letters, and the two paragraphs. What the page then has of the file's
// name is flagName's.
func (p *pageText) flagBody(reserve int) []string {
	top := p.fileBorder()
	top = append(top, p.noteLines()...)

	// The file's name follows the user's after two blank lines, and
	// follows the note with nothing between.
	lead := 0

	if user := p.centered(p.job.User, false); user != nil {
		top = append(top, user...)
		lead = 2
	}

	bottom := p.fileParagraph()
	bottom = append(bottom, blank)
	bottom = append(bottom, p.jobParagraph("started", p.start)...)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.fileBorder()...)

	free := p.room(len(top)+len(bottom), reserve)
	name := p.flagName(free, lead)
	top = append(top, name...)

	return append(append(top, blanks(free-len(name))...), bottom...)
}

// The lines that each of a flag page's layouts of the file's name takes,
// without the blank lines before it (flagName).
const (
	flagDouble = 2*glyphHeight + 2 + 2*glyphHeight // two rows of double size, two blank lines between
	flagTwo    = glyphHeight + 1 + glyphHeight     // two rows of the ordinary size, a blank line between
	flagThree  = flagTwo + 1 + glyphHeight         // three rows
	flagOne    = glyphHeight                       // one row
)

// flagThreeRoom is the free lines at which VMS 7.1 gave the name, the
// type, and the version a row each: it did with 40 free and didn't with
// 36, so the true number is from 37 to 40.
const flagThreeRoom = 40

// flagName is the file's name on a flag page that has free lines for it,
// with the lead blank lines that go before it. What VMS 7.1 printed
// (testdata/prt211b's F, P, B, and H cases; testdata/prt211's L cases):
//
//   - The name, and under it the type and version, in letters of double
//     size, where the form is wide enough for both and has the lines: a
//     form of 132 columns and 66 lines has.
//   - Else one row of the ordinary size with the name, type, and
//     version, where the form is wide enough for the whole of it: a form
//     of 132 columns and 20 to 56 lines. A trailer page has such a row on
//     a narrower form, cut at the right edge (nameBlock); a flag page
//     doesn't.
//   - Else rows of the ordinary size: the name, and under it the type and
//     version, each after one blank line. A name too wide for the form
//     begins at the left edge and is cut at the right one. With 40 lines
//     free the type and the version have a row each.
//   - Else, with lines for one row only, the name as a trailer page has
//     it, and with fewer, nothing.
//
// Unconfirmed: how many free lines the two rows need between 17, which is
// what they take, and 22; and the three rows' number (flagThreeRoom).
func (p *pageText) flagName(free, lead int) []string {
	name, typ := splitNameType(p.file.NameType)
	out := blanks(lead)

	double := p.centered(name, true)
	if double != nil && typ != "" {
		if under := p.centered(typ, true); under != nil {
			double = append(append(double, blank, blank), under...)
		} else {
			double = nil
		}
	}

	switch {
	case double != nil && free >= lead+len(double):
		return append(out, double...)
	case free < lead+flagOne:
		return nil
	case typ != "" && blockWidth(p.file.NameType, false) <= p.width:
		return append(out, p.clipped(p.file.NameType)...)
	case typ == "" || free < lead+flagTwo:
		return append(out, p.nameBlock()...)
	}

	out = append(out, p.clipped(name)...)

	dot, version := typ, ""
	if i := strings.IndexByte(typ, ';'); i >= 0 && free >= flagThreeRoom {
		dot, version = typ[:i], typ[i:]
	}

	out = append(append(out, blank), p.clipped(dot)...)

	if version != "" {
		out = append(append(out, blank), p.clipped(version)...)
	}

	return out
}

// clipped is block text of the ordinary size, centered where the form is
// wide enough for it; otherwise it begins at the left edge and is cut at
// the right one, through a letter if that is where the edge falls.
func (p *pageText) clipped(text string) []string {
	indent := max((p.width-blockWidth(text, false))/2, 0)
	rows := blockRows(text, false, indent)

	for i, row := range rows {
		if len(row) > p.width {
			rows[i] = strings.TrimRight(row[:p.width], " ")
		}
	}

	return blankRows(rows)
}

// nameHoldsType reports whether the form's count of letters holds the
// file's name with its type, so that nameBlock has them in one row.
func (p *pageText) nameHoldsType() bool {
	name, typ := splitNameType(p.file.NameType)
	dot, _, _ := strings.Cut(typ, ";")

	return typ != "" && len(name)+len(dot) <= p.letterCount()
}

// letterCount is the letters of the ordinary size that the form has room
// for in a row of a file's name: twice the letters of double size that
// it holds (nameBlock).
func (p *pageText) letterCount() int { return 2 * (p.width / doubleCell) }

// nameBlock is the file's name in block letters of the ordinary size, as
// a trailer page has it. The form has room for a count of letters: twice
// the letters of double size that it holds.
//
//   - A name longer than the count is cut to it, and centered.
//   - A name that the count holds with its type has its type and version
//     after it. The row is centered if the form is wide enough for it,
//     and otherwise begins at the left edge and is cut at the right one,
//     through a letter if that is where the edge falls.
//   - Any other name is alone, centered.
//
// VMS 7.1 showed PRT211S.TXT;1 whole from 90 columns, "PRT211S" from 59
// to 80, "PRT211" at 45, 50, and 55, and "PRT2" at 40 (testdata/prt211's
// W cases); 26 letters cut to the count at 34 widths; and
// ABCDEFGHI.TXT;1, which is 103 columns, as far as ";" at 98 columns and
// with all but the last column of its "1" at 102, where ABCDEFGHIJ.TXT;1
// at 100 columns lost ";1" and at 80, where the count is 10, had no type
// (testdata/prt211b's T, G, and F cases). Every version there was ";1":
// that the version isn't counted is unconfirmed for a longer one.
func (p *pageText) nameBlock() []string {
	name, _ := splitNameType(p.file.NameType)

	switch count := p.letterCount(); {
	case len(name) > count:
		return p.centered(name[:count], false)
	case p.nameHoldsType():
		return p.clipped(p.file.NameType)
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

// jobFlagBody is a job flag page without its last lines. What VMS 7.1
// printed (testdata/prt161, testdata/prt211b's J cases):
//
//   - The user's name is in letters of double size, or of the ordinary
//     size on a form too narrow for those (60 columns and 40).
//   - The job's number is "JOB 184", or "184" alone on a form too narrow
//     for that (40 columns), above the paragraph with two blank lines
//     between.
//   - A page with fewer than eleven lines free has no number: the number's
//     seven rows fit in the nine and ten lines that a 26-line form's two
//     pages left, and VMS left it out. That eleven is the number with two
//     blank lines before it as after it is a guess, the true number from
//     eleven up.
func (p *pageText) jobFlagBody(reserve int) []string {
	top := p.jobBorder()
	top = append(top, p.noteLines()...)

	user := p.centered(p.job.User, true)
	if user == nil {
		user = p.centered(p.job.User, false)
	}

	if user != nil {
		top = append(top, user...)
		top = append(top, blank, blank)
	}

	top = append(top, p.centered(p.job.Name, false)...)

	bottom := p.jobParagraph("started", p.start)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.jobBorder()...)

	free := p.room(len(top)+len(bottom), reserve)

	if number := p.jobNumber(p.width, 0); number != nil && free >= jobNumberRoom {
		top = append(top, blanks(free-len(number)-2)...)
		top = append(top, number...)

		return append(append(top, blank, blank), bottom...)
	}

	return append(append(top, blanks(free)...), bottom...)
}

// jobNumberRoom is the free lines that a job page needs for the job's
// number (jobFlagBody).
const jobNumberRoom = 2 + glyphHeight + 2

// jobNumber is the job's entry number in block letters, centered in the
// page's first width columns: "JOB 184", or "184" where that is too
// wide, or nothing. The text is to leave gap of the columns free.
func (p *pageText) jobNumber(width, gap int) []string {
	digits := strconv.Itoa(p.job.Entry)

	for _, text := range []string{"JOB " + digits, digits} {
		if w := blockWidth(text, false); w+gap <= width {
			return blankRows(blockRows(text, false, (width-w)/2))
		}
	}

	return nil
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

// endLetter is the columns of a form for each character of a trailer
// page's long text, "END OF FILE" or "END OF JOB": VMS 7.1 wrote the
// eleven characters of "END OF FILE" at 132 columns and "EOF" at 131,
// though the longer text fits from 105 (testdata/prt211's W14 to W24),
// and the ten of "END OF JOB" at 120 columns and "EOJ" at 100
// (testdata/prt211b's J cases). Twelve columns a character is the one
// number that both agree with; a job page of 101 to 119 columns is
// unconfirmed.
const endLetter = 12

// endBlock is "END OF FILE" (or "END OF JOB") in block letters with border
// pieces beside its middle three rows; on a form too narrow for it
// (endLetter), its short form ("EOF"). edge gives the first n columns of the
// border's left piece, and the right piece is its mirror image.
func (p *pageText) endBlock(long, short string, edge func(n int) string) []string {
	text := short
	if p.width >= endLetter*len(long) {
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

// jobTrailerPage is a job trailer page: "END OF JOB", the user's name,
// the job's name, and at the bottom the job's number beside the
// operator's box, the paragraph, the border, and the ruler.
//
// The number is there where a job flag page would have it
// (jobNumberRoom), and the box where the page has its eight lines and
// one more. VMS 7.1's page for a form of 132 columns and 26 lines, with
// nine lines free, has the box and no number (testdata/prt211b's J09).
// Its page for one of 80 columns and 26 lines, with eight free, has
// neither in their place, and has the number written over the paragraph
// and the border under them (J08). govax leaves that page's number out:
// the writing over looks to be VMS's defect.
func (p *pageText) jobTrailerPage() []string {
	edge := func(n int) string { return strings.Repeat(string(p.digit), max(n, 0)) }

	top := p.endBlock("END OF JOB", "EOJ", edge)

	if user := p.centered(p.job.User, false); user != nil {
		top = append(top, blank, blank)
		top = append(top, user...)
	}

	if name := p.centered(p.job.Name, false); name != nil {
		top = append(top, blank, blank)
		top = append(top, name...)
	}

	bottom := []string{blank}
	bottom = append(bottom, p.jobParagraph("completed", p.end)...)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.jobBorder()...)
	bottom = append(bottom, blank)
	bottom = append(bottom, p.ruler()...)

	free := p.room(len(top)+len(bottom), 2)

	// The box has a blank line before it, or isn't there.
	var box []string
	if free > len(operatorBox) {
		box = p.jobBox(free >= jobNumberRoom)
	}

	top = append(top, blanks(free-len(box))...)

	return append(append(top, box...), bottom...)
}

// jobBox is the operator's box at the page's right edge, with the job's
// number in block letters, if numbered, centered in the columns before
// it: "JOB 190" at 100 columns, "188" alone at 80, where the longer text
// has no room, and the box alone at 60 and 40. The number has two columns
// or more between it and the box: at 60 columns "186", 19 columns wide,
// isn't written in the 20 before the box. A form narrower than the box
// has the number alone.
func (p *pageText) jobBox(numbered bool) []string {
	boxAt := p.width - len(operatorBox[0])
	if boxAt < 0 {
		if numbered {
			return p.jobNumber(p.width, 0)
		}

		return nil
	}

	var rows []string
	if numbered {
		rows = p.jobNumber(boxAt, 2)
	}

	out := make([]string, len(operatorBox))

	for i := range out {
		row := ""
		if i < len(rows) {
			row = strings.TrimRight(rows[i], " ")
		}

		out[i] = row + strings.Repeat(" ", boxAt-len(row)) + operatorBox[i]
	}

	return out
}
