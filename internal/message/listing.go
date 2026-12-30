package message

import (
	"fmt"
	"strings"
)

// listingBody is the part of a listing that shows the sources: every line
// with its number, a statement's value beside its last line, and each
// diagnostic under the line that it is about. Page headings and the summary
// are added round it.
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
func (r *Result) listingBody() []string {
	var out []string

	plain := func(line int) {
		out = append(out, listingLine(fmt.Sprintf("%33s%6d %s", "", line+1, r.Lines[line].Text)))
	}

	for _, s := range r.Statements {
		// printed is the first line of the statement that nothing has
		// shown yet.
		printed := s.First

		for _, e := range s.Events {
			if e.HasValue {
				for line := s.First; line < s.Last; line++ {
					plain(line)
				}

				out = append(out, listingLine(fmt.Sprintf("%25s%08X%6d %s", "", e.Value, s.Last+1, r.Lines[s.Last].Text)))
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

			out = append(out, strings.Repeat(" ", 40+d.Column)+"!", d.String())
		}

		for ; printed <= s.Last; printed++ {
			plain(printed)
		}
	}

	return out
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
