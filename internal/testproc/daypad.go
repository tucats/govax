package testproc

import "regexp"

// paddedDay is a date whose one-digit day VMS padded with a blank to two
// characters (" 1-DEC-2026"), as $ASCTIM writes it: the blank, and a
// blank or a line's start before it.
var paddedDay = regexp.MustCompile(`(?m)(^| ) (\d-[A-Z]{3}-\d{4})`)

// UnpadDay takes the padding blank out of such dates. An oracle test's
// expected output was captured on one day and its output is made on
// another; with the blank gone, a date masked as "<time>" lines up the
// same on the first nine days of a month as on the others.
func UnpadDay(s string) string {
	return paddedDay.ReplaceAllString(s, "${1}${2}")
}
