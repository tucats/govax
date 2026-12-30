package message

import (
	"fmt"
	"strings"
	"time"
)

// bodyLine is one line of the part of a listing that shows the sources.
type bodyLine struct {
	text string

	// line is the index of the source line that the listing line shows
	// or is about.
	line int

	// statement is the index of the statement that the line belongs to.
	statement int
}

// body is the part of a listing that shows the sources: every line with
// its number, a statement's value beside its last line, and each diagnostic
// under the line that it is about. Page headings and the summary are added
// round it.
//
// The order within a statement is VMS's, which follows when the compiler
// came to each thing (the probe's E09 and E39):
//
//   - A diagnostic prints its line with no value, then a marker under the
//     word in error, then the message.
//   - A value prints the statement's lines with the value beside the last.
//     A statement that was already printed for a diagnostic is printed
//     again.
//   - A statement with neither is printed once, plain.
func (r *Result) body() []bodyLine {
	var out []bodyLine

	for n, s := range r.Statements {
		add := func(line int, text string) {
			out = append(out, bodyLine{text: text, line: line, statement: n})
		}

		plain := func(line int) {
			add(line, r.sourceLine(line))
		}

		// printed is the first line of the statement that nothing has
		// shown yet.
		printed := s.First

		for _, e := range s.Events {
			if e.HasValue {
				for line := s.First; line < s.Last; line++ {
					plain(line)
				}

				add(s.Last, listingLine(fmt.Sprintf("%25s%08X%6d %s", "", e.Value, s.Last+1, r.Lines[s.Last].Text)))
				printed = s.Last + 1

				continue
			}

			d := e.Diagnostic

			// The lines of a continued statement before the one in
			// error are shown first (unconfirmed: the probe's
			// diagnostics are all about statements of one line).
			for ; printed < d.Line-1; printed++ {
				plain(printed)
			}

			plain(d.Line - 1)
			printed = d.Line

			add(d.Line-1, strings.Repeat(" ", 40+d.Column)+"!")
			add(d.Line-1, d.String())
		}

		for ; printed <= s.Last; printed++ {
			plain(printed)
		}
	}

	return out
}

// sourceLine is a source line as the listing and the terminal show it: its
// number, counted from 1 through all the sources, and its text.
func (r *Result) sourceLine(line int) string {
	return listingLine(fmt.Sprintf("%33s%6d %s", "", line+1, r.Lines[line].Text))
}

// listingBody is the text of the body's lines.
func (r *Result) listingBody() []string {
	body := r.body()
	out := make([]string, len(body))

	for i, b := range body {
		out[i] = b.text
	}

	return out
}

// ListingOptions is what a listing shows besides the sources.
type ListingOptions struct {
	// Processor names the program that compiled the sources.
	Processor string

	// Compiled is the time of the compilation.
	Compiled time.Time

	// Command is the command line, which is the listing's last line.
	Command string
}

// The lines on a page of the listing, with the three lines of the heading.
// The first page has one line fewer.
const (
	pageLines      = 60
	firstPageLines = 59
	headingLines   = 3
)

// defaultTitle is the title in the page headings before any .TITLE.
const defaultTitle = "Message definitions"

// Listing is the whole listing file, a line to each element.
//
// Every page begins with a form feed and a heading of three lines:
//
//	MSGA                            Three messages               30-DEC-2026 03:48:53  Message T02-12                   Page   2
//	                                                             30-DEC-2026 03:47:40  DUA1:[MSG214]MA.MSG;1
//
// The first line has the module's name, the title, the time of the
// compilation, the compiler's name, and the page number. The second has the
// source file's revision date and its specification. The name is the
// source file's until a .TITLE names the module, and a .TITLE shows from
// the next page on: the first page's heading is written before the first
// line is read. A new source file and a .PAGE directive each start a page.
func (r *Result) Listing(opts ListingOptions) []string {
	var (
		out    []string
		page   int
		room   int    // lines left on the page
		source = -1   // the source file of the page's heading
		name   string // the module's name in the heading
		title  = defaultTitle
		titled = 0 // statements whose .TITLE the heading already shows
	)

	heading := func() {
		page++

		room = pageLines - headingLines
		if page == 1 {
			room = firstPageLines - headingLines
		}

		var src Source
		if source >= 0 && source < len(r.Sources) {
			src = r.Sources[source]
		}

		out = append(out,
			fmt.Sprintf("\f%-32.31s%-28.28s %s  %-33sPage%4d", name, title, listingTime(opts.Compiled), opts.Processor, page),
			fmt.Sprintf("%61s%s  %-44s", "", listingTime(src.Revised), src.Spec),
			" ")
	}

	line := func(text string) {
		if room == 0 {
			heading()
		}

		out = append(out, text)
		room--
	}

	body := r.body()
	if len(body) == 0 {
		// Sources with no line at all still have a first page.
		if len(r.Sources) > 0 {
			source, name = 0, r.Sources[0].Name
		}

		heading()
	}

	for i, b := range body {
		// A .TITLE of an earlier statement shows in headings from now
		// on.
		for ; titled < b.statement; titled++ {
			if s := r.Statements[titled]; s.Titled {
				name, title = s.Module, s.Title
			}
		}

		switch {
		case r.Lines[b.line].Source != source:
			// A new source file starts a page, under its own name.
			source = r.Lines[b.line].Source
			name = r.Sources[source].Name

			heading()
		case r.Statements[b.statement].Page && (i == 0 || body[i-1].statement != b.statement):
			heading()
		}

		line(b.text)
	}

	line("")
	line(r.Summary())
	line(opts.Command)

	return out
}

// listingTime is a time as a listing's heading shows it: 30-DEC-2026
// 03:48:53, the day of the month with a space before one digit.
func listingTime(t time.Time) string {
	return strings.ToUpper(t.Format("_2-Jan-2006 15:04:05"))
}

// Terminal is what the command shows at the terminal: for each diagnostic,
// the line that it is about and the message, and then the count. A
// compilation with nothing to report shows nothing.
func (r *Result) Terminal() []string {
	var out []string

	for _, d := range r.Diagnostics {
		out = append(out, r.sourceLine(d.Line-1), d.String())
	}

	if r.NoMessages {
		none := Diagnostic{Status: StatusNoMessages}
		out = append(out, none.String())
	}

	if len(out) == 0 {
		return nil
	}

	return append(out, "", r.Summary())
}

// listingWidth is the longest line of a listing, in bytes. VMS cuts a
// source line that would make a longer one: after the 40 columns of the
// value and the line number, 93 bytes of the source are shown.
const listingWidth = 133

// listingLine cuts a line of the listing to the listing's width.
func listingLine(line string) string {
	if len(line) > listingWidth {
		return line[:listingWidth]
	}

	return line
}

// Summary is the line that ends a listing, and that the terminal shows
// after a compilation with diagnostics:
//
//	There were 2 errors, 0 warnings, and 0 informational messages issued.
//
// The utility has no warnings and no informational messages of its own, so
// every diagnostic counts as an error.
func (r *Result) Summary() string {
	errors := "errors"
	if len(r.Diagnostics) == 1 {
		errors = "error"
	}

	return fmt.Sprintf("There were %d %s, 0 warnings, and 0 informational messages issued.",
		len(r.Diagnostics), errors)
}
