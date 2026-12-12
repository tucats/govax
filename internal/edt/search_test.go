package edt

import (
	"fmt"
	"strings"
	"testing"
)

// searchLines are testdata/edt167b's SEARCH.TXT (MKSEARCH.COM's): letters
// of the DEC Multinational set with marks (252 u", 220 U", 243 o', 232 e`)
// and a form feed alone on line 17.
var searchLines = []string{
	"fur in lowercase",
	"FUR in capitals",
	"Fur with a capital",
	"f\xfcr with an umlaut",
	"F\xdcR in capitals with an umlaut",
	"eon plain",
	"EON plain capitals",
	"e\xf3n with an accent",
	"piece plain",
	"Piece capital",
	"pi\xe8ce with a grave",
	"Pi\xe8ce capital with a grave",
	"The first",
	"THE second",
	"the third",
	"tHE fourth",
	"\f",
	"Martha after the page",
}

// substLines are testdata/edt167b's SUBST.TXT.
var substLines = []string{
	"This is file A.",
	"This is file B.",
	"This is file C.",
	"This is file D.",
	"This is file E.",
	"one two one two one",
	"The meeting is on the 19th.",
	"April 19 and April 19 again.",
}

// searchSymbols are the 8-bit letters of searchLines as line mode shows
// them, by Appendix A's symbols (testdata/edt167b's Y01, after H01).
var searchSymbols = strings.NewReplacer("\xfc", `<u">`, "\xdc", `<U">`, "\xf3", "<o'>", "\xe8", "<e`>")

// shownOf is lines ns of text as line mode shows them (numbered 1, 2,
// ...), after the read's CR; 0 is [EOB].
func shownOf(text []string, ns ...int) string {
	var b strings.Builder

	b.WriteString("\r")

	for _, n := range ns {
		if n == 0 {
			b.WriteString("[EOB]\n")

			continue
		}

		fmt.Fprintf(&b, "%5d       %s\n", n, searchSymbols.Replace(text[n-1]))
	}

	return b.String()
}

// TestSetSearch is testdata/edt167b's H01: SHOW SEARCH, each matching of
// SET SEARCH over the Multinational letters, BEGIN, END, BOUNDED (which
// changes nothing in line mode), the shortenings, and the errors.
func TestSetSearch(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return shownOf(searchLines, ns...) }
	search := func(text string) string { return said(text) }

	runTranscript(t, searchLines, sh(1), []step{
		typed("SHOW SEARCH", search("general begin unbounded")),
		typed(`TYPE ALL "fur"`, sh(1, 2, 3, 4, 5)),
		typed(`TYPE ALL "EON"`, sh(6, 7, 8)),
		typed(`TYPE ALL "piece"`, sh(9, 10, 11, 12)),
		typed(`TYPE ALL "The"`, sh(13, 14, 15, 16, 18)),
		typed("SET SEARCH EXACT", ""),
		typed("SHOW SEARCH", search("exact begin unbounded")),
		typed(`TYPE ALL "fur"`, sh(1)),
		typed(`TYPE ALL "FUR"`, sh(2)),
		typed(`TYPE ALL "piece"`, sh(9)),
		typed("SET SEARCH WPS", ""),
		typed("SHOW SEARCH", search("wps begin unbounded")),
		typed(`TYPE ALL "Fur"`, sh(2, 3)),
		typed(`TYPE ALL "The"`, sh(13, 14)),
		typed(`TYPE ALL "the"`, sh(13, 14, 15, 16, 18)),
		typed(`TYPE ALL "tHE"`, sh(14, 16)),
		typed("SET SEARCH CASE INSENSITIVE", ""),
		typed("SHOW SEARCH", search("case insensitive begin unbounded")),
		typed(`TYPE ALL "EON"`, sh(6, 7)),
		typed(`TYPE ALL "fur"`, sh(1, 2, 3)),
		typed("SET SEARCH DIACRITICAL INSENSITIVE", ""),
		typed("SHOW SEARCH", search("diacriticical insensitive begin unbounded")),
		typed(`TYPE ALL "piece"`, sh(9, 11)),
		typed(`TYPE ALL "Fur"`, sh(3)),
		typed(`TYPE ALL "FUR"`, sh(2, 5)),
		typed("SET SEARCH GENERAL", ""),
		typed("SET SEARCH END", ""),
		typed("SHOW SEARCH", search("general end unbounded")),
		typed("SET SEARCH BEGIN", ""),
		typed("SET SEARCH BOUNDED", ""),
		typed("SHOW SEARCH", search("general begin bounded")),
		typed("TYPE 1", sh(1)),
		typed(`TYPE "Martha"`, sh(18)),
		typed(`TYPE ALL "Martha"`, sh(18)),
		typed("TYPE END", sh(0)),
		typed(`TYPE -"fur"`, sh(5)),
		typed("SET SEARCH UNBOUNDED", ""),
		typed("TYPE 1", sh(1)),
		typed(`TYPE "Martha"`, sh(18)),
		typed("SET SEARCH CI", ""),
		typed("SHOW SEARCH", search("case insensitive begin unbounded")),
		typed("SET SEARCH DI", ""),
		typed("SHOW SEARCH", search("diacriticical insensitive begin unbounded")),
		typed("SET SEARCH CASE", caret(15, errUnrecognized)),
		typed("SET SEARCH EX", ""),
		typed("SHOW SEARCH", search("exact begin unbounded")),
		typed("SET SEARCH GEN BOUND", caret(15, errUnexpected)),
		typed("SHOW SEARCH", search("exact begin unbounded")),
		typed("SET SEARCH NOSUCH", caret(11, errSetValue)),
		typed("SET SEARCH", caret(10, errSetValue)),
	})
}

// TestSubstitute is testdata/edt167b's U01: SUBSTITUTE with strings left
// out, on one line and a range, its reports, /NOTYPE and /BRIEF, the
// delimiters, SET SEARCH's matching, and another buffer.
func TestSubstitute(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return shownOf(substLines, ns...) }
	line := func(n int, text string) string { return fmt.Sprintf("%5d       %s\n", n, text) }

	runTranscript(t, substLines, sh(1), []step{
		typed("SUBSTITUTE/file/buffer/", "\r"+line(1, "This is buffer A.")+"1 substitution\n"),
		typed("TYPE 2", sh(2)),
		typed("SUBSTITUTE///", caret(13, errNullFind)),
		typed("TYPE 3", sh(3)),
		typed("SUBSTITUTE/file//", "\r"+line(3, "This is  C.")+"1 substitution\n"),
		typed("TYPE 4", sh(4)),
		typed("SUBSTITUTE//buffer/", "\r"+line(4, "This is buffer D.")+"1 substitution\n"),
		typed("TYPE 5", sh(5)),
		typed(`SUBSTITUTE//buffer/ "e."`, "\r"+line(5, "This is file buffer")+"1 substitution\n"),
		typed("TYPE 6", sh(6)),
		typed("SUBSTITUTE/one/1/", "\r"+line(6, "1 two one two one")+"1 substitution\n"),
		typed("SUBSTITUTE/two/2/ .", "\r"+line(6, "1 2 one 2 one")+"2 substitutions\n"),
		typed("SUBSTITUTE/zzz/y/", said("No substitutions")),
		typed("SUBSTITUTE/zzz/y/ WHOLE", said("No substitutions")),
		typed("TYPE 1", "\r"+line(1, "This is buffer A.")),
		typed("SUBSTITUTE/19/20/ WHOLE", "\r"+line(7, "The meeting is on the 20th.")+
			line(8, "April 20 and April 20 again.")+"3 substitutions\n"),
		typed("TYPE .", "\r"+line(1, "This is buffer A.")),
		typed("SUBSTITUTE*April*May* WHOLE /NOTYPE", said("2 substitutions")),
		typed("TYPE .", "\r"+line(1, "This is buffer A.")),
		typed("SUBSTITUTE!May!June! WHOLE /BRIEF", "\r"+line(8, "June 20 an")+"2 substitutions\n"),
		typed("SUBSTITUTE!June!July! WHOLE /BRIEF:4", "\r"+line(8, "July")+"2 substitutions\n"),
		typed("SUBSTITUTE%a%b%", caret(11, errDelimiter)),
		typed("SUBSTITUTE_a_b_", caret(0, errUnrecognized)),
		typed(`SUBSTITUTE"This"THAT" 1`, "\r"+line(1, "THAT is buffer A.")+"1 substitution\n"),
		typed("SUBSTITUTE 1This1That1 1", caret(11, errDelimiter)),
		typed("SUBSTITUTE/a/b", "\r"+line(1, "THbT is buffer A.")+"1 substitution\n"),
		typed("SUBSTITUTE/a", caret(10, errBadString)),
		typed("SUBSTITUTE", caret(10, errBadString)),
		typed("SUBSTITUTE/This/That/ 1 THRU 3 /NOTYPE /BRIEF", said("2 substitutions")),
		typed("SET SEARCH EXACT", ""),
		typed("SUBSTITUTE/this/X/ WHOLE", said("No substitutions")),
		typed("SET SEARCH GENERAL", ""),
		typed("SUBSTITUTE/THIS/X/ 4", "\r"+line(4, "X is buffer D.")+"1 substitution\n"),
		typed("SUBSTITUTE/This/That/ =OTHER", said("No substitutions")),
		typed("SHOW BUFFER", buffersShown(
			"=OTHER  No      lines",
			" MAIN   8       lines",
			" PASTE  No      lines")),
	})
}

// TestSubstituteQuery is testdata/edt167b's U02: SUBSTITUTE /QUERY asks
// of each match, shows the line after each answer and the next match's
// line when it is another, and with A replaces the rest.
func TestSubstituteQuery(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return shownOf(substLines, ns...) }
	line := func(n int, text string) string { return fmt.Sprintf("%5d       %s\n", n, text) }
	r := func(text string) string { return "\r" + text }

	runTranscript(t, substLines, sh(1), []step{
		typed("SUBSTITUTE/is/IS/ WHOLE /QUERY", r(line(1, "This is file A."))),
		queried("Y", r(line(1, "ThIS is file A."))),
		queried("N", r(line(1, "ThIS is file A.")+line(2, "This is file B."))),
		queried("Y", r(line(2, "ThIS is file B."))),
		queried("A", r(line(2, "ThIS IS file B.")+line(3, "ThIS IS file C.")+line(4, "ThIS IS file D.")+
			line(5, "ThIS IS file E.")+line(7, "The meeting IS on the 19th.")+"10 substitutions\n")),
		typed("TYPE WHOLE", r(line(1, "ThIS is file A.")+line(2, "ThIS IS file B.")+line(3, "ThIS IS file C.")+
			line(4, "ThIS IS file D.")+line(5, "ThIS IS file E.")+line(6, substLines[5])+
			line(7, "The meeting IS on the 19th.")+line(8, substLines[7])+"[EOB]\n")),
		typed("SUBSTITUTE/IS/is/ WHOLE /QUERY /BRIEF:6", r(line(1, "ThIS i"))),
		queried("Y", r(line(1, "This i"))),
		queried("Q", r(line(1, "This i")+"1 substitution\n")),
		typed("TYPE .", r(line(1, "This is file A."))),
		typed("SUBSTITUTE/one/ONE/ 6 /QUERY", r(line(6, "one two one two one"))),
		queried("Y", r(line(6, "ONE two one two one"))),
		queried("N", r(line(6, "ONE two one two one"))),
		queried("Y", r(line(6, "ONE two one two ONE")+"2 substitutions\n")),
		typed("Q", caret(0, errUnrecognized)),
		typed("TYPE 6", r(line(6, "ONE two one two ONE"))),
	})
}

// TestSubstituteNext is testdata/edt167b's U03: SUBSTITUTE NEXT and NEXT
// with strings left out, nothing found, the shortenings, and the errors.
func TestSubstituteNext(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return shownOf(substLines, ns...) }
	line := func(n int, text string) string { return fmt.Sprintf("\r%5d       %s\n", n, text) }

	runTranscript(t, substLines, sh(1), []step{
		typed("SUBSTITUTE NEXT/This/THAT/", line(1, "THAT is file A.")),
		typed("TYPE .", line(1, "THAT is file A.")),
		typed("SUBSTITUTE NEXT", line(2, "THAT is file B.")),
		typed("NEXT", line(3, "THAT is file C.")),
		typed("S NEXT", line(4, "THAT is file D.")),
		typed("S N", line(5, "THAT is file E.")),
		typed("N", ""),
		typed("NEXT///", caret(7, errNullFind)),
		typed("NEXT//X/", ""),
		typed("NEXT/one/", ""),
		typed("NEXT/one//", ""),
		typed("TYPE .", sh(0)),
		typed("NEXT/qqq/r/", ""),
		typed("TYPE .", sh(0)),
		typed("TYPE 1", line(1, "THAT is file A.")),
		typed("N/is/IS/", line(1, "THAT IS file A.")),
		typed("N:file:FILE:", line(1, "THAT IS FILE A.")),
		typed("SUBSTITUTENEXT/a/b/", caret(0, errUnrecognized)),
		typed("NEXT/file/FILE/ 3", caret(16, errUnexpected)),
	})
}
