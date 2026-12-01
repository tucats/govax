package console

import "regexp"

// paddedDay is a date whose one-digit day VMS padded with a blank to two
// characters (" 1-DEC-2026"), as $ASCTIM writes it: the blank and a blank
// or a line's start before it.
var paddedDay = regexp.MustCompile(`(?m)(^| ) (\d-[A-Z]{3}-\d{4})`)

// unpadDay takes the padding blank out of such dates, so that a time mask
// written for two-digit days ("16-NOV-2026") gives the same text on the
// first nine days of a month as on the others.
func unpadDay(s string) string {
	return paddedDay.ReplaceAllString(s, "${1}${2}")
}
