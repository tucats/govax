package edt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/edt/buffer"
)

// paraLines are testdata/edt167b's PARA.TXT, the text L01 fills.
var paraLines = []string{
	"With regard to your letter of January 4th,",
	"I am unable to satisfy your need for terminals",
	"that scroll sideways.  To the best of my knowledge,",
	"no such terminals are available on today's market.",
	"We do, however,",
	"have an editor named EDT with this capability.",
	"",
	"   An indented line starts the second paragraph,",
	"and a long word: Supercalifragilisticexpialidociousandsomemoretext",
	"   ",
	"Tab\tinside a line to be filled.",
	"Last.",
}

// widthLines are testdata/edt167c's WIDTH.TXT, the text X06 fills.
var widthLines = []string{
	"aaaaa bbbb cccc dddd eeee ffff gggg hhhh",
	"iiii",
	"",
	"aaaaaaaaa bbbbbbbbb ccccccccc dddddddd.  Next word.",
	"",
	"one", "two", "three", "four", "five", "six",
}

// numberedBuffer is a buffer of texts numbered 1, 2, 3, ...
func numberedBuffer(texts []string) *buffer.Buffer {
	b := buffer.New("MAIN")
	for i, text := range texts {
		b.Append(buffer.Line{Num: buffer.Whole(i + 1), Text: text})
	}

	return b
}

// TestFillCases is every fill VMS was seen to do (testdata/edt167b's L01,
// edt167c's X06), each on the text its case started from (PARA.TXT,
// WIDTH.TXT, or the result of the case it names), and each line's number
// and text after it, as TYPE WHOLE showed them (a range of "" is WHOLE;
// SET SCREEN 30's 29 columns, and NOWRAP's 79, are given as widths). The
// numbers are the hard part: they come from how EDT works through a
// paragraph (fillParagraph).
func TestFillCases(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, from, first, last string
		width                   int
		want                    []string
	}{
		{name: "L01a", from: "P", first: "1", last: "6", width: 40, want: []string{
			"0.1|With regard to your letter of January",
			"0.2|4th, I am unable to satisfy your need",
			"1.2|for terminals that scroll sideways.  To",
			"2.2|the best of my knowledge, no such",
			"2.3|terminals are available on today's",
			"3.3|market. We do, however, have an editor",
			"4.3|named EDT with this capability. ",
			"7|",
			"8|   An indented line starts the second paragraph,",
			"9|and a long word: Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"11|Tab\tinside a line to be filled.",
			"12|Last.",
		}},
		{name: "L01b", from: "L01a", first: "", last: "", width: 40, want: []string{
			"0.1|With regard to your letter of January",
			"0.2|4th, I am unable to satisfy your need",
			"1.2|for terminals that scroll sideways.  To",
			"1.3|the best of my knowledge, no such",
			"2.3|terminals are available on today's",
			"3.3|market. We do, however, have an editor",
			"4.3|named EDT with this capability. ",
			"7|",
			"7.1|   An indented line starts the second",
			"7.2|paragraph, and a long word:",
			"7.3|Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"11|Tab\tinside a line to be filled.",
			"12|Last. ",
		}},
		{name: "L01c", from: "L01b", first: "", last: "", width: 79, want: []string{
			"0.1|With regard to your letter of January 4th, I am unable to satisfy your need for",
			"1.1|terminals that scroll sideways.  To the best of my knowledge, no such terminals",
			"2.1|are available on today's market. We do, however, have an editor named EDT with",
			"3.1|this capability. ",
			"7|",
			"7.1|   An indented line starts the second paragraph, and a long word:",
			"8.1|Supercalifragilisticexpialidociousandsomemoretext ",
			"10|   ",
			"11|Tab\tinside a line to be filled. Last. ",
		}},
		{name: "L01d", from: "L01c", first: "", last: "", width: 29, want: []string{
			"0.01|With regard to your letter of",
			"0.02|January 4th, I am unable to",
			"0.12|satisfy your need for",
			"0.22|terminals that scroll",
			"0.32|sideways.  To the best of my",
			"0.42|knowledge, no such terminals",
			"0.52|are available on today's",
			"0.62|market. We do, however, have",
			"1.62|an editor named EDT with this",
			"2.62|capability. ",
			"7|",
			"7.01|   An indented line starts",
			"7.02|the second paragraph, and a",
			"7.12|long word:",
			"7.22|Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"10.1|Tab\tinside a line to be",
			"11.1|filled. Last. ",
		}},
		{name: "L01e", from: "L01d", first: "", last: "", width: 10, want: []string{
			"0.001|With",
			"0.002|regard to",
			"0.003|your",
			"0.004|letter of",
			"0.005|January",
			"0.006|4th, I am",
			"0.016|unable to",
			"0.026|satisfy",
			"0.036|your need",
			"0.046|for",
			"0.056|terminals",
			"0.066|that",
			"0.166|scroll",
			"0.176|sideways. ",
			"0.186|To the",
			"0.196|best of my",
			"0.296|knowledge,",
			"0.306|no such",
			"0.406|terminals",
			"0.416|are",
			"0.426|available",
			"0.436|on today's",
			"0.446|market. We",
			"0.456|do,",
			"0.466|however,",
			"0.566|have an",
			"0.666|editor",
			"0.766|named EDT",
			"0.866|with this",
			"0.966|capability.",
			"7|",
			"7.001|   An",
			"7.002|indented",
			"7.003|line",
			"7.004|starts the",
			"7.005|second",
			"7.006|paragraph,",
			"7.016|and a long",
			"7.116|word:",
			"7.126|Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"10.01|Tab\tinside",
			"10.02|a line to",
			"10.12|be filled.",
			"11.12|Last. ",
		}},
		{name: "L01f", from: "P", first: "7", last: "12", width: 40, want: []string{
			"1|With regard to your letter of January 4th,",
			"2|I am unable to satisfy your need for terminals",
			"3|that scroll sideways.  To the best of my knowledge,",
			"4|no such terminals are available on today's market.",
			"5|We do, however,",
			"6|have an editor named EDT with this capability.",
			"7|",
			"7.1|   An indented line starts the second",
			"7.2|paragraph, and a long word:",
			"7.3|Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"11|Tab\tinside a line to be filled.",
			"12|Last. ",
		}},
		{name: "X200", from: "P", first: "1", last: "6", width: 200, want: []string{
			"1|With regard to your letter of January 4th, I am unable to satisfy your need for terminals that scroll sideways.  To the best of my knowledge, no such terminals are available on today's market. We do,",
			"2|however, have an editor named EDT with this capability. ",
			"7|",
			"8|   An indented line starts the second paragraph,",
			"9|and a long word: Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"11|Tab\tinside a line to be filled.",
			"12|Last.",
		}},
		{name: "X20", from: "P", first: "1", last: "2", width: 20, want: []string{
			"0.1|With regard to your",
			"0.2|letter of January",
			"0.3|4th, I am unable to",
			"0.4|satisfy your need",
			"1.4|for terminals ",
			"3|that scroll sideways.  To the best of my knowledge,",
			"4|no such terminals are available on today's market.",
			"5|We do, however,",
			"6|have an editor named EDT with this capability.",
			"7|",
			"8|   An indented line starts the second paragraph,",
			"9|and a long word: Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"11|Tab\tinside a line to be filled.",
			"12|Last.",
		}},
		{name: "X30", from: "P", first: "3", last: "3", width: 30, want: []string{
			"1|With regard to your letter of January 4th,",
			"2|I am unable to satisfy your need for terminals",
			"2.1|that scroll sideways.  To the",
			"2.2|best of my knowledge, ",
			"4|no such terminals are available on today's market.",
			"5|We do, however,",
			"6|have an editor named EDT with this capability.",
			"7|",
			"8|   An indented line starts the second paragraph,",
			"9|and a long word: Supercalifragilisticexpialidociousandsomemoretext",
			"10|   ",
			"11|Tab\tinside a line to be filled.",
			"12|Last.",
		}},
		{name: "W40a", from: "W", first: "1", last: "2", width: 40, want: []string{
			"0.1|aaaaa bbbb cccc dddd eeee ffff gggg hhhh",
			"1.1|iiii ",
			"3|",
			"4|aaaaaaaaa bbbbbbbbb ccccccccc dddddddd.  Next word.",
			"5|",
			"6|one",
			"7|two",
			"8|three",
			"9|four",
			"10|five",
			"11|six",
		}},
		{name: "W40b", from: "W40a", first: "4", last: "4", width: 40, want: []string{
			"0.1|aaaaa bbbb cccc dddd eeee ffff gggg hhhh",
			"1.1|iiii ",
			"3|",
			"3.1|aaaaaaaaa bbbbbbbbb ccccccccc dddddddd. ",
			"3.2|Next word. ",
			"5|",
			"6|one",
			"7|two",
			"8|three",
			"9|four",
			"10|five",
			"11|six",
		}},
		{name: "W40c", from: "W40b", first: "6", last: "11", width: 40, want: []string{
			"0.1|aaaaa bbbb cccc dddd eeee ffff gggg hhhh",
			"1.1|iiii ",
			"3|",
			"3.1|aaaaaaaaa bbbbbbbbb ccccccccc dddddddd. ",
			"3.2|Next word. ",
			"5|",
			"6|one two three four five six ",
		}},
		{name: "W2", from: "W", first: "6", last: "11", width: 2, want: []string{
			"1|aaaaa bbbb cccc dddd eeee ffff gggg hhhh",
			"2|iiii",
			"3|",
			"4|aaaaaaaaa bbbbbbbbb ccccccccc dddddddd.  Next word.",
			"5|",
			"5.1|one",
			"5.2|two",
			"6.2|three",
			"7.2|four",
			"8.2|five",
			"9.2|six",
		}},
	}

	results := map[string][]buffer.Line{}

	for _, c := range cases {
		var b *buffer.Buffer

		switch c.from {
		case "P":
			b = numberedBuffer(paraLines)
		case "W":
			b = numberedBuffer(widthLines)
		default:
			b = buffer.New("MAIN")
			b.Append(results[c.from]...)
		}

		from, to := 0, b.Len()-1
		if c.first != "" {
			first, _ := buffer.ParseNumber(c.first)
			last, _ := buffer.ParseNumber(c.last)
			from, to = b.AtOrAfter(first), b.After(last)-1
		}

		f := filler{buf: b, width: c.width}
		f.fill(from, to)

		got := b.Lines(0, b.Len())
		results[c.name] = got

		shown := make([]string, len(got))
		for i, l := range got {
			shown[i] = l.Num.String() + "|" + l.Text
		}

		if strings.Join(shown, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s:\n got %q\nwant %q", c.name, shown, c.want)
		}
	}
}

// TestFillNumber is buffer.FillNumber's rule at its edges: room for one
// more line at the step taken.
func TestFillNumber(t *testing.T) {
	t.Parallel()

	n := func(s string) buffer.Number {
		v, _ := buffer.ParseNumber(s)

		return v
	}

	tests := []struct{ prev, next, want string }{
		{"0", "1", "0.1"},
		{"0.2", "3", "1.2"},     // 2.2 is room for another 1
		{"0.2", "2", "0.3"},     // 1.2 would leave none
		{"0.02", "1.1", "0.12"}, // nor would 1.02
		{"0.016", "0.12", "0.026"},
		{"5", "6", "5.1"},
	}

	for _, tt := range tests {
		if got := buffer.FillNumber(n(tt.prev), n(tt.next), true); got != n(tt.want) {
			t.Errorf("FillNumber(%s, %s) = %s, want %s", tt.prev, tt.next, got, tt.want)
		}
	}
}

// TestFillCommand is testdata/edt167b's L01 as commands: SHOW WRAP and
// SET WRAP, FILL's silence, the current line after it, its errors, and
// FILL of a buffer named alone (the numbers are TestFillCases').
func TestFillCommand(t *testing.T) {
	t.Parallel()

	noSelect := said(errNoSelect)

	runTranscript(t, paraLines, "\r"+row("1", paraLines[0]), []step{
		typed("SHOW WRAP", said("nowrap")),
		typed("SET WRAP 40", ""),
		typed("SHOW WRAP", said("40")),
		typed("FILL 1 THRU 6", ""),
		typed("TYPE .", "\r"+row("7", "")),
		typed("TYPE BEGIN THRU 2.3", "\r"+row("0.1", "With regard to your letter of January")+
			row("0.2", "4th, I am unable to satisfy your need")+
			row("1.2", "for terminals that scroll sideways.  To")+
			row("2.2", "the best of my knowledge, no such")+
			row("2.3", "terminals are available on today's")),
		typed("FILL WHOLE", ""),
		typed("TYPE .", said("[EOB]")),
		typed("TYPE 7.1 THRU 12", "\r"+row("7.1", "   An indented line starts the second")+
			row("7.2", "paragraph, and a long word:")+
			row("7.3", "Supercalifragilisticexpialidociousandsomemoretext")+
			row("10", "   ")+
			row("11", "Tab inside a line to be filled.")+
			row("12", "Last. ")),
		typed("FILL", noSelect),
		typed("FILL SELECT", noSelect),
		typed("SET NOWRAP", ""),
		typed("SHOW WRAP", said("nowrap")),
		typed("FILL 11 THRU 12", ""),
		typed("TYPE 11", "\r"+row("11", "Tab inside a line to be filled. Last. ")),
		typed("FILL =PASTE", ""),
		typed("SHOW BUFFER", buffersShown(" MAIN   13      lines", "=PASTE  No      lines")),
		typed("SET WRAP", "\r"+strings.Repeat(" ", 9)+"^\n"+errNumeric+"\n"),
		typed("SET WRAP 256", said(errIllegal)),
		typed("SHOW WRAP", said("nowrap")),
	})
}

// TestTabAdjust is testdata/edt167b's A01: TAB ADJUST without and with
// SET TAB, indents moved up and down (not below 0) and written as tabs
// then blanks, an empty line's too, its errors, and SHOW TAB.
func TestTabAdjust(t *testing.T) {
	t.Parallel()

	files := listFiles()

	runTranscriptFiles(t, files, shownList(1), []step{
		typed("SHOW TAB", said("notab")),
		typed("TAB ADJUST 1 2", ""),
		typed("SET TAB 4", ""),
		typed("SHOW TAB", said("tab size 4; tab level 1")),
		typed("TAB ADJUST 1 2", ""),
		typed("TYPE .", said("    2           Staff meeting at nine, Glen Room")),
		typed("TAB ADJUST 2 3", ""),
		typed("TAB ADJUST 3 4 THRU 5", ""),
		typed("TAB ADJUST 5 6", ""),
		typed("TYPE 1 THRU 6", "\r"+
			"    1       Calendar for Tuesday\n"+
			"    2           Staff meeting at nine, Glen Room\n"+
			"    3           Lecture at eleven\n"+
			"    4               Lunch seminar at noon\n"+
			"    5               \n"+
			"    6                       Calendar for Wednesday\n"),
		typed("TAB ADJUST -1 3", ""),
		typed("TAB ADJUST -9 4", ""),
		typed("TAB ADJUST 0 6", ""),
		typed("TYPE 1 THRU 6", "\r"+
			"    1       Calendar for Tuesday\n"+
			"    2           Staff meeting at nine, Glen Room\n"+
			"    3           Lecture at eleven\n"+
			"    4       Lunch seminar at noon\n"+
			"    5               \n"+
			"    6                       Calendar for Wednesday\n"),
		typed("TAB ADJUST -1", said(errNoSelect)),
		typed("TAB ADJUST", "\r"+strings.Repeat(" ", 11)+"^\n"+errNumeric+"\n"),
		typed("TAB 1 7", "\r"+strings.Repeat(" ", 5)+"^\n"+errUnrecognized+"\n"),
		typed("TA A 1 7", ""),
		typed("TAB ADJ 1 8", ""),
		typed("TYPE 7 THRU 8", "\r"+
			"    7           Budget review at ten\n"+
			"    8           Lunch with the auditors\n"),
		typed("SET TAB 0", ""),
		typed("SHOW TAB", said("notab")),
		typed("SET TAB 4", ""),
		typed("SET NOTAB", ""),
		typed("SHOW TAB", said("notab")),
	})
}

// TestAdjustIndent is the text TAB ADJUST writes (A01's TABBED.TXT):
// the indent as tabs, then blanks.
func TestAdjustIndent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text  string
		shift int
		want  string
	}{
		{"Staff", 4, "    Staff"},
		{"Lecture", 8, "\tLecture"},
		{"", 12, "\t    "},
		{"Calendar", 20, "\t\t    Calendar"},
		{"\t    Lunch", -36, "Lunch"},
		{"\tLecture", -4, "    Lecture"},
	}

	for _, tt := range tests {
		if got := adjustIndent(tt.text, tt.shift); got != tt.want {
			t.Errorf("adjustIndent(%q, %d) = %q, want %q", tt.text, tt.shift, got, tt.want)
		}
	}
}
