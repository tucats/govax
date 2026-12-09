package asm

import (
	"strings"
	"testing"
)

// TestTerminalReport holds what the MACRO command shows at the terminal
// to VMS 7.1's MACRO (testdata/msg157's K06): the lines with messages as
// the listing shows them, each message under its line, a missing .END's
// warning after where the source ended, then the summary and the command
// line.
func TestTerminalReport(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		what, source string
		want         []string
	}{
		{"text that isn't MACRO", "hello\n", []string{
			"                                     0000     1 hello",
			"%MACRO-E-UNRECSTMT, Unrecognized statement      !",
			"                                     0000       ",
			"%MACRO-W-MISSINGEND, Missing .END statement",
			"",
			"There were 1 error, 1 warning and 0 information messages, on lines:",
			"    1 (1)     ",
			"",
			"MACRO/NOOBJECT T.TXT",
		}},
		{"an empty file", "", []string{
			"                                     0000     1 .END",
			"%MACRO-W-MISSINGEND, Missing .END statement",
			"",
			"There were 0 errors, 1 warning and 0 information messages, on lines:",
			"    1 (1)     ",
			"",
			"MACRO/NOOBJECT T.TXT",
		}},
		{"a good source", "\tNOP\n\t.END\n", nil},
	} {
		a := New(false)
		a.SetDialect(DialectMACRO)
		a.SetListing(true)
		a.SetRequireEnd(true)
		_, _ = a.Assemble(tc.source)

		got := a.TerminalReport("MACRO/NOOBJECT T.TXT", true)
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s:\n%s\nwant\n%s", tc.what, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}

	// With a listing, the summary and the command line are the
	// listing's alone.
	a := New(false)
	a.SetDialect(DialectMACRO)
	a.SetListing(true)
	a.SetRequireEnd(true)
	_, _ = a.Assemble("hello\n")

	if got := a.TerminalReport("MACRO/LIST T.TXT", false); len(got) != 4 {
		t.Errorf("with a listing:\n%s", strings.Join(got, "\n"))
	}
}
