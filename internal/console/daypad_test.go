package console

import "github.com/tucats/govax/internal/testproc"

// unpadDay is testproc.UnpadDay: a one-digit day's padding blank taken
// out, so that a time mask written for two-digit days ("16-NOV-2026")
// gives the same text on the first nine days of a month as on the others.
func unpadDay(s string) string {
	return testproc.UnpadDay(s)
}
