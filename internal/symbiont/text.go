package symbiont

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// The text of a file, laid out on the form's pages as VMS 7.1's symbiont
// laid it out (A.4's "The symbiont's text" and A.5's FORTRAN file).
//
// Each record goes on the page as its carriage control says: a record
// with a line feed before it (most of them) is preceded by one, and the
// first record on a page by nothing. When a page's lines are used up the
// record is preceded by a form feed instead, and the new page begins with
// the form's top margin and, with /HEADER, a heading. A carriage return
// that a record asks for after itself is sent only when the next record
// doesn't move the paper (a FORTRAN "+" or NUL record), since a line feed
// or form feed does its work.

// motion is how the paper moves before a record, and what it asks for
// after.
type motion struct {
	lines   int  // line feeds before it
	page    bool // a form feed before it
	returns bool // a carriage return after it
	fresh   bool // a carriage-return file's form feed alone: the next record is the page's first
	text    []byte
}

// recordMotion is a record's motion under its file's carriage control.
func recordMotion(c Control, r Record) motion {
	switch c {
	case ControlFortran:
		if len(r.Data) == 0 {
			return motion{lines: 1, returns: true}
		}

		m := motion{text: r.Data[1:]}

		switch r.Data[0] {
		case '0':
			m.lines, m.returns = 2, true
		case '1':
			m.page, m.returns = true, true
		case '+':
			m.returns = true
		case '$':
			m.lines = 1
		case 0:
		default:
			m.lines, m.returns = 1, true
		}

		return m
	case ControlPrint:
		m := motion{text: r.Data}
		m.lines, m.page = prnBefore(r.Prefix)
		m.returns = r.Post != 0

		return m
	default:
		// A record's own form feed at its start moves the paper in place
		// of its line feed.
		if len(r.Data) > 0 && r.Data[0] == '\f' {
			return motion{page: true, returns: true, text: r.Data[1:], fresh: len(r.Data) == 1}
		}

		return motion{lines: 1, returns: true, text: r.Data}
	}
}

// prnBefore reads a print file's prefix byte: a count of line feeds, or a
// control character (a form feed is a new page).
func prnBefore(b byte) (int, bool) {
	switch {
	case b == 0:
		return 0, false
	case b&0x80 == 0:
		return int(b & 0x7F), false
	case b&0xE0 == 0x80:
		ch := b & 0x1F

		switch ch {
		case '\f':
			return 0, true
		case '\n':
			return 1, false
		}
	}

	return 0, false
}

// pager lays one copy of a file's records out on pages.
type pager struct {
	out bytes.Buffer

	form    Form
	header  bool
	space   bool
	feed    bool
	heading func(page int) string

	first, last int // pages printed; 0 for the start, 0 for the end

	page       int  // the page the paper is on
	line       int  // the page's line the carriage is on
	pageTop    bool // no record yet on this page
	afterHead  bool // the page's heading printed, no record after it
	pendingCR  bool // the last record asked for a return not yet sent
	dirty      bool // text printed since the carriage last returned
	done       bool // past the last page asked for
	perPage    int
	textWidth  int
	margin     string
	topMargin  int
	spacing    int
	discarding bool
}

// newPager readies a pager for one copy of a file.
func newPager(form Form, header, space, feed bool, first, last int, heading func(int) string) *pager {
	p := &pager{form: form, header: header, space: space, feed: feed, first: first, last: last, heading: heading}

	p.spacing = 1
	if space {
		p.spacing = 2
	}

	p.topMargin = form.Top
	p.perPage = form.Length - form.Top - form.Bottom

	if !feed {
		p.perPage = form.Length - form.Top
	}

	p.perPage = max(p.perPage, 1)
	p.textWidth = max(form.Width-form.Left-form.Right, 1)
	p.margin = strings.Repeat(" ", form.Left)
	p.page = 1
	p.discarding = first > 1
	p.beginPage()

	return p
}

// write sends bytes to the page, unless the page isn't one printed.
func (p *pager) write(s string) {
	if !p.discarding {
		p.out.WriteString(s)
	}
}

// beginPage starts a page: its top margin, and its heading.
func (p *pager) beginPage() {
	p.line = 1
	p.pageTop = true
	p.afterHead = false

	for range p.topMargin {
		p.write(blank + "\n")
	}

	if p.header {
		if p.dirty {
			p.write("\r")
		}

		p.write(p.margin + p.heading(p.page))
		p.dirty = true
		p.pendingCR = false
		p.write(strings.Repeat("\n", 2*p.spacing))
		p.line += 2 * p.spacing
		p.pageTop = false
		p.afterHead = true
	}
}

// newPage ends a page with a form feed and begins the next; done when the
// pages asked for are printed.
func (p *pager) newPage() {
	if p.last > 0 && p.page >= p.last {
		// Past the last page asked for: the paper goes to the next
		// page's top, its margin, and no further.
		p.write("\f")

		for range p.topMargin {
			p.write(blank + "\n")
		}

		p.done = true

		return
	}

	p.page++

	if p.discarding && p.page >= p.first {
		p.discarding = false
	} else {
		p.write("\f")
	}

	if p.pendingCR {
		p.dirty = false
	}

	p.pendingCR = false
	p.beginPage()
}

// lineFeeds moves the paper n lines, a new page when they pass the page's
// end and pages are fed.
func (p *pager) lineFeeds(n int) {
	if p.feed && p.line+n > p.perPage {
		p.newPage()

		return
	}

	if !p.feed && p.header && p.line+n > p.perPage {
		// Without page breaks the heading still recurs, each form's
		// length of lines.
		if p.last > 0 && p.page >= p.last {
			p.write("\f")
			p.done = true

			return
		}

		p.write("\n")
		p.page++

		if p.pendingCR {
			p.dirty = false
		}

		p.pendingCR = false
		p.beginPage()

		return
	}

	p.write(strings.Repeat("\n", n))
	p.line += n

	if p.pendingCR {
		p.dirty = false
	}

	p.pendingCR = false
}

// record puts one record on the page.
func (p *pager) record(m motion) {
	if p.done {
		return
	}

	switch {
	case p.pageTop || p.afterHead:
		// The first record on a page moves the paper no further.
		p.pageTop = false
	case m.page:
		p.newPage()
	case m.lines > 0:
		p.lineFeeds(m.lines * p.spacing)
	default:
		if p.pendingCR && len(m.text) > 0 {
			p.write("\r")
			p.dirty = false
			p.pendingCR = false
		}
	}

	if p.done {
		return
	}

	// The record is on the page now, unless it was a carriage-return
	// file's form feed alone: the next record is then the page's first.
	p.pageTop = p.pageTop && m.fresh

	if p.afterHead {
		p.afterHead = false

		if len(m.text) > 0 {
			p.write("\r")
		}
	}

	p.text(m.text)
	p.pendingCR = m.returns
}

// text prints a record's text at the left margin, wrapped or cut to the
// form's width; each line it wraps to is a line of the page.
func (p *pager) text(t []byte) {
	if len(t) == 0 {
		// An empty record still gets its left margin.
		p.write(p.margin)

		return
	}

	pieces := [][]byte{t}

	if len(t) > p.textWidth {
		if p.form.Wrap {
			pieces = nil
			for len(t) > p.textWidth {
				pieces = append(pieces, t[:p.textWidth])
				t = t[p.textWidth:]
			}

			pieces = append(pieces, t)
		} else {
			pieces = [][]byte{t[:p.textWidth]}
		}
	}

	for i, piece := range pieces {
		if i > 0 {
			// A wrapped line's end returns the carriage, as a record's.
			p.pendingCR = true
			p.lineFeeds(1)

			if p.done {
				return
			}

			if p.afterHead {
				p.afterHead = false
				p.write("\r")
			}

			p.pageTop = false
		}

		p.write(p.margin)
		p.write(string(piece))
		p.dirty = true
	}
}

// headingFor gives the /HEADER line of each page: the file's name, the
// time the file was last revised, and the page's number, as wide as the
// form's text. What VMS 7.1 wrote (testdata/prt161, testdata/prt211's L
// cases, and testdata/prt211b's B and H cases, whose text is 33 to 126
// columns wide):
//
//   - The page's number is the line's last ten columns.
//   - The time is 17 columns, with as many blanks before it as after it,
//     between the name and the number. It has two blanks or more on
//     either side: where they would leave it one, the line has no time.
//   - A name that would reach the number is written without its device,
//     "[PRT211B]PRT211S.TXT;1", and one that would reach it even so
//     without its directory too.
//
// Unconfirmed: a time with three blanks to share (here it is left out);
// how close the name may come to the number (VMS left out the device of
// a name that would touch it, and kept one nine columns short of it;
// here one blank is enough); and a name too long without its directory,
// which here is written whole with no number.
func headingFor(name string, when time.Time, width int) func(int) string {
	return func(page int) string {
		number := fmt.Sprintf("Page %-5d", page)
		room := width - len(number)

		// The name whole, then without its device, then without its
		// directory: the first that leaves a blank before the number.
		shown := name

		if at := strings.Index(shown, ":["); at >= 0 && len(shown) >= room {
			shown = shown[at+1:]
		}

		if at := strings.IndexByte(shown, ']'); at >= 0 && len(shown) >= room {
			shown = shown[at+1:]
		}

		if len(shown) >= room {
			return name + strings.Repeat(" ", max(width-len(name), 0))
		}

		date := paddedDate(when)

		free := room - len(shown) - len(date)
		if free < 2*headingDateGap {
			return shown + strings.Repeat(" ", room-len(shown)) + number
		}

		before := free / 2

		return shown + strings.Repeat(" ", before) + date + strings.Repeat(" ", free-before) + number
	}
}

// headingDateGap is the fewest blanks on either side of a heading's time.
const headingDateGap = 2

// errNoRecords is a file Open gave no reader for.
var errNoRecords = errors.New("symbiont: no records")

// printText lays out one copy of a file's text; a file the symbiont
// can't open gives its error lines.
func printText(j *Job, f *File, q *Queue) (text []byte, failed error) {
	if f.Open == nil {
		return nil, errNoRecords
	}

	r, err := f.Open()
	if err != nil {
		return nil, err
	}

	if f.Passall {
		var b bytes.Buffer

		for {
			rec, err := r.Next()
			if err != nil {
				break
			}

			b.Write(rec.Data)
		}

		b.WriteByte('\f')

		return b.Bytes(), nil
	}

	p := newPager(j.Form, f.Header, f.Space, feeds(j, f, q), f.FirstPage, f.LastPage,
		headingFor(f.Info.Name, f.Info.Revised, max(j.Form.Width-j.Form.Left-j.Form.Right, 1)))

	for !p.done {
		rec, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return p.out.Bytes(), err
		}

		p.record(recordMotion(f.Control, rec))
	}

	if !p.done {
		p.out.WriteByte('\f')
	}

	return p.out.Bytes(), nil
}

// feeds is whether a file's pages break at the bottom margin: its own
// /[NO]FEED, else its job's, else its queue's default.
func feeds(j *Job, f *File, q *Queue) bool {
	switch {
	case f != nil && f.Feed != SwitchUnset:
		return f.Feed == SwitchOn
	case j.Feed != SwitchUnset:
		return j.Feed == SwitchOn
	case q != nil:
		return !q.DefaultNoFeed
	}

	return true
}
