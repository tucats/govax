package edt

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/edt/buffer"
)

// listLines are testdata/edt167's LIST.TXT.
var listLines = []string{
	"Calendar for Tuesday",
	"Staff meeting at nine, Glen Room",
	"Lecture at eleven",
	"Lunch seminar at noon",
	"",
	"Calendar for Wednesday",
	"Budget review at ten",
	"Lunch with the auditors",
	"Planning meeting at two",
	"",
	"Calendar for Thursday",
	"Nothing planned",
}

// listShown is LIST.TXT's lines ns as line mode shows them, 0 for [EOB].
func listShown(ns ...int) string {
	var b strings.Builder

	for _, n := range ns {
		if n == 0 {
			b.WriteString("[EOB]\n")

			continue
		}

		fmt.Fprintf(&b, "%5d       %s\n", n, listLines[n-1])
	}

	return b.String()
}

// listSpan is listShown of from to to.
func listSpan(from, to int) []int {
	var ns []int
	for n := from; n <= to; n++ {
		ns = append(ns, n)
	}

	return ns
}

// caret is a refusal's caret under index pos of the command, and reason.
func caret(pos int, reason string) string {
	return "\r" + strings.Repeat(" ", pos+1) + "^\n" + reason + "\n"
}

// TestRangeForms is testdata/edt167's R01: FOR, #, AND, commas, ALL,
// LAST, ORIGINAL, SELECT, and the current line after each.
func TestRangeForms(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return "\r" + listShown(ns...) }

	runTranscript(t, listLines, sh(1), []step{
		typed("TYPE 2 FOR 3", sh(2, 3, 4)),
		typed("TYPE .", sh(2)),
		typed("TYPE 2 # 3", sh(2, 3, 4)),
		typed("TYPE 1 AND 4", sh(1, 4)),
		typed("TYPE 1,3,6", sh(1, 3, 6)),
		typed("TYPE .", sh(1)),
		typed(`TYPE ALL "meeting"`, sh(2, 9)),
		typed("TYPE .", sh(1)),
		typed(`TYPE WHOLE ALL "lunch"`, sh(4, 8)),
		typed("TYPE 1 THRU 6 ALL 'calendar'", sh(1, 6)),
		typed(`TYPE ALL "nothing here"`, sh(0)),
		typed("TYPE ALL", caret(8, errQuoted)),
		typed("TYPE 3", sh(3)),
		typed("TYPE 7", sh(7)),
		typed("TYPE LAST", sh(7)),
		typed("%LAST", sh(7)),
		typed("TYPE ORIGINAL 4", "\r"+errOriginal+"\n"+listShown(7)),
		typed("TYPE SELECT", "\r"+errNoSelect+"\n"+listShown(7)),
		typed("TYPE 2 FOR 0", sh(2)),
		typed("TYPE 9 FOR 99", sh(9, 10, 11, 12, 0)),
		typed("TYPE 2 FOR", caret(10, errNumeric)),
		typed("QUIT", "\r\n"+reset),
	})
}

// TestRangeCombinations is testdata/edt167's R02: strings and numbers
// plus or minus lines, the % forms, a string not found as a range's end,
// numbers too large or with too many places, THRU's spellings, + and -
// alone.
func TestRangeCombinations(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return "\r" + listShown(ns...) }

	runTranscript(t, listLines, sh(1), []step{
		typed(`"Calendar"+1`, sh(2)),
		typed("TYPE .", sh(2)),
		typed(`TYPE "Lunch"-1`, sh(3)),
		typed("TYPE BEGIN+2", sh(3)),
		typed("TYPE END-1", sh(12)),
		typed("TYPE 3+2", sh(5)),
		typed("TYPE 6-1", sh(5)),
		typed("TYPE . THRU +2", sh(5, 6, 7)),
		typed("TYPE -2 THRU .", sh(3, 4, 5)),
		typed(`TYPE "Budget" THRU END`, sh(7, 8, 9, 10, 11, 12, 0)),
		typed("TYPE .", sh(7)),
		typed(`TYPE BEGIN THRU "Lecture"`, sh(1, 2, 3)),
		typed("TYPE 2.5 THRU 4", sh(3, 4)),
		typed("TYPE %WHOLE", sh(append(listSpan(1, 12), 0)...)),
		typed("%BEFORE", sh(1)),
		typed("TYPE 6", sh(6)),
		typed("%BEFORE", sh(1, 2, 3, 4, 5)),
		typed("%REST", sh(append(listSpan(1, 12), 0)...)),
		typed(`%ALL "Calendar"`, sh(1, 6, 11)),
		typed("%END", sh(0)),
		typed(`TYPE 3 THRU "zzz"`, "\r"+errNotFound+"\n"+listShown(3)),
		typed("TYPE .", sh(3)),
		typed("TYPE 99999999", sh(0)),
		typed("TYPE 1.1234567", sh(2)),
		typed("TYPE 1.12345", sh(2)),
		typed("TYPE 65536", sh(0)),
		typed("TYPE =PASTE WHOLE", sh(0)),
		typed("=MAIN 2:3", sh(2, 3)),
		typed("TYPE 2 : 3", sh(2, 3)),
		typed("TYPE 2THRU3", caret(6, errUnexpected)),
		typed("TYPE 2 THR 3", caret(7, errUnexpected)),
		typed("TYPE 2 THROUGH 3", caret(7, errUnexpected)),
		typed("TYPE +", sh(3)),
		typed("TYPE -", sh(2)),
		typed("QUIT", "\r\n"+reset),
	})
}

// TestRangeLast is testdata/edt167c's X03: LAST is the line current in
// the buffer that was current before the last change of buffer, or the
// current line, and a range of its own. (X03 changes buffer by FIND, which
// is subtask 3's; TYPE changes it the same way.)
func TestRangeLast(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return "\r" + listShown(ns...) }

	runTranscript(t, listLines, sh(1), []step{
		typed("TYPE LAST", sh(1)),
		typed("TYPE 3 THRU 5", sh(3, 4, 5)),
		typed("TYPE LAST", sh(3)),
		typed("TYPE 6", sh(6)),
		typed("TYPE =OTHER", sh(0)),
		typed("INSERT;other text", sh(0)),
		typed("TYPE LAST", sh(6)),
		typed("TYPE =OTHER BEGIN", "\r    1       other text\n"),
		typed("TYPE =MAIN 9", sh(9)),
		typed("TYPE LAST", "\r    1       other text\n"),
		typed("TYPE LAST THRU 7", caret(10, errUnexpected)),
		typed("QUIT", "\r\n"+reset),
	})
}

// TestRangeLastFind is testdata/edt167c's X03 as typed: FIND to another
// buffer, TYPE LAST going back, and FIND =MAIN from MAIN, which counts as
// a change of buffer (LAST is then MAIN's first line).
func TestRangeLastFind(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return "\r" + listShown(ns...) }

	runTranscript(t, listLines, sh(1), []step{
		typed("TYPE LAST", sh(1)),
		typed("TYPE 3 THRU 5", sh(3, 4, 5)),
		typed("TYPE LAST", sh(3)),
		typed("TYPE 8", sh(8)),
		typed("FIND 2", ""),
		typed("TYPE LAST", sh(2)),
		typed("TYPE 6", sh(6)),
		typed("FIND =OTHER", ""),
		typed("INSERT;other text", sh(0)),
		typed("TYPE LAST", sh(6)),
		typed("FIND =MAIN", ""),
		typed("TYPE LAST", sh(1)),
		typed("TYPE 9", sh(9)),
		typed("COPY 1 TO 4", said("1 line copied")),
		typed("TYPE LAST", sh(4)),
	})
}

// TestCommandLine is testdata/edt167's Z01 and Z02: the null command, a
// ";" at either end, words that run into digits, lowercase after blanks,
// the commands not yet done, the qualifiers' shortest forms, and a
// qualifier given before a command's other parameters read first.
func TestCommandLine(t *testing.T) {
	t.Parallel()

	sh := func(ns ...int) string { return "\r" + listShown(ns...) }

	runTranscript(t, listLines, sh(1), []step{
		typed("T3", caret(0, errUnrecognized)),
		typed("TYPE3", caret(0, errUnrecognized)),
		typed("W /ZZZ", caret(0, errUnrecognized)),
		typed("  type 4", sh(4)),
		typed("TYPE 5;;TYPE 6", sh(5, 6, 6)),
		typed("TYPE 7;", sh(7)),
		typed(";TYPE 8", sh(8, 8)),
		typed("TYPE 1 /B", "\r    1       Calendar f\n"),
		typed("TYPE 1 /BR:3", "\r    1       Cal\n"),
		typed("TYPE 1/BRIEF", "\r    1       Calendar f\n"),
		typed("TYPE 1 /BRIEF:0", "\r    1       Calendar f\n"),
		typed("TYPE 3 /S", caret(8, errOption)),
		typed("TYPE 4 /ST", sh(4)),
		typed("TYPE .", sh(1)),
		typed("SE SUMMARY", ""),
		typed("FIL /ZZZ", caret(5, errOption)),
		typed("I /ZZZ", caret(3, errOption)),
		typed("INC /ZZZ", caret(5, errOption)),
		typed("P /ZZZ", caret(3, errOption)),
		typed("R /ZZZ", caret(3, errOption)),
		typed("WR /ZZZ", caret(4, errOption)),
		typed("C /ZZZ", caret(3, errOption)),
		typed("SET TERMINAL VT52", ""),
		typed("TYPE 2; C", "\r"+listShown(2)+strings.Repeat(" ", 9)+"^\n"+errUnrecognized+"\n"),
		typed("QUIT /ZZZ", caret(6, errOption)),
		typed("QUIT", "\r\n"+reset),
	})
}

// interrupting is a transcript whose Ctrl/C comes after so many writes.
type interrupting struct {
	*transcript
	after int
}

func (it *interrupting) Interrupted() bool {
	it.after--

	return it.after == 0
}

// TestTypeAborted is testdata/edt167's N01's Ctrl/C in a long TYPE: the
// lines stop, "Aborted by CTRL/C" after a CR LF, and the current line is
// the range's first.
func TestTypeAborted(t *testing.T) {
	t.Parallel()

	tr := &transcript{reads: []Input{line("TYPE 2 THRU 9"), line("TYPE ."), line("QUIT")}}
	it := &interrupting{transcript: tr, after: 3}

	Run(it, Options{Input: "LIST.TXT", Files: &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]LIST.TXT;1", Lines: listLines}}})

	want := []string{
		"\r" + listShown(1),
		"\r" + listShown(2, 3, 4) + "\r\n" + errAborted + "\n",
		"\r" + listShown(2),
	}

	for i, w := range want {
		if i >= len(tr.outs) || tr.outs[i] != w {
			t.Errorf("output %d: %q, want %q", i, tr.outs, w)

			break
		}
	}
}

// TestLineListExisting: what the commands other than TYPE take of a
// range: no [EOB], nothing for a number naming no line (R01's COPY 9),
// and a list's first to last line as a span.
func TestLineListExisting(t *testing.T) {
	t.Parallel()

	s := &session{term: &transcript{}, buffers: buffer.NewSet()}
	b := s.buffers.Current()
	b.Append(buffer.Line{Num: buffer.Whole(1)}, buffer.Line{Num: buffer.Whole(2)}, buffer.Line{Num: buffer.Whole(3)})

	tests := []struct {
		spec     string
		existing []int
		from, to int
		ok       bool
	}{
		{"WHOLE", []int{0, 1, 2}, 0, 2, true},
		{"3,1", []int{2, 0}, 0, 2, true},
		{"2.5", nil, 0, 0, false},
		{"9", nil, 0, 0, false},
		{"END", []int{}, 0, 0, false},
		{"2 THRU 2.5", []int{1}, 1, 1, true},
	}

	for _, tt := range tests {
		r, given, err := s.rangeSpec(&scanner{text: tt.spec}, b)
		if err != nil || !given {
			t.Fatalf("%s: %v, %v", tt.spec, given, err)
		}

		if got := r.existing(); fmt.Sprint(got) != fmt.Sprint(tt.existing) {
			t.Errorf("%s: existing %v, want %v", tt.spec, got, tt.existing)
		}

		from, to, ok := r.span()
		if from != tt.from || to != tt.to || ok != tt.ok {
			t.Errorf("%s: span %d, %d, %v; want %d, %d, %v", tt.spec, from, to, ok, tt.from, tt.to, tt.ok)
		}
	}
}
