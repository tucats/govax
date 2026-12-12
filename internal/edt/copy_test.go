package edt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/edt/buffer"
)

// row is a line numbered num with text, as line mode shows it.
func row(num, text string) string {
	n, ok := buffer.ParseNumber(num)
	if !ok {
		panic("bad line number " + num)
	}

	return n.Column() + text + "\n"
}

// rows is a row for each number, all with the same text.
func rows(text string, nums ...string) string {
	var b strings.Builder
	for _, n := range nums {
		b.WriteString(row(n, text))
	}

	return b.String()
}

// said is what a command says, after the read's CR.
func said(text string) string { return "\r" + text + "\n" }

// queried is a /QUERY step: an answer typed, and what EDT writes after it.
func queried(text, want string) step { return typed(text, want) }

// ended is Ctrl/Z typed (the insert state's end, or a /QUERY answer).
func ended(want string) step { return step{in: Input{Kind: InputEnd}, want: want} }

// l is LIST.TXT's line n's text.
func l(n int) string { return listLines[n-1] }

// TestNumbersRunOut is testdata/edt167's N01: /DUPLICATE between two
// lines takes the largest step that fits, down to 0.00001; past that the
// new lines take 0.00001 steps and the lines after are numbered up.
func TestNumbersRunOut(t *testing.T) {
	t.Parallel()

	cale := func(nums ...string) string { return rows("Cale", nums...) }

	runTranscript(t, listLines, shownList(1), []step{
		typed("COPY 1 TO 5 /DUPLICATE:150", said("1 line copied 150 times")),
		typed("TYPE 4 THRU 4.012 /BRIEF:4", "\r"+row("4", "Lunc")+cale("4.001", "4.002", "4.003", "4.004",
			"4.005", "4.006", "4.007", "4.008", "4.009", "4.01", "4.011", "4.012")),
		typed("TYPE 4.145 THRU 5 /BRIEF:4", "\r"+cale("4.145", "4.146", "4.147", "4.148", "4.149", "4.15")+row("5", "")),
		typed("COPY 1 TO 4.002 /DUPLICATE:3", said("1 line copied 3 times")),
		typed("TYPE 4.001 THRU 4.002 /BRIEF:4", "\r"+cale("4.001", "4.0011", "4.0012", "4.0013", "4.002")),
		typed("COPY 1 TO 4.0012 /DUPLICATE:3", said("1 line copied 3 times")),
		typed("TYPE 4.0011 THRU 4.0012 /BRIEF:4", "\r"+cale("4.0011", "4.00111", "4.00112", "4.00113", "4.0012")),
		typed("COPY 1 TO 4.00112 /DUPLICATE:3", said("1 line copied 3 times")),
		typed("TYPE 4.00111 THRU 4.00112 /BRIEF:4", "\r"+cale("4.00111", "4.00112")),
		typed("COPY 1 TO 4.001112 /DUPLICATE:3", said("1 line copied 3 times")),
		typed("TYPE 4.001111 THRU 4.001112 /BRIEF:4", "\r"+cale("4.00111")),
		typed("INSERT 4.001112;one more", "\r"+row("4.00112", l(1))),
		typed("INSERT 4.001112;and another", "\r"+row("4.00112", "one more")),
		typed("TYPE 4.0011 THRU 4.0012 /BRIEF:4", "\r"+cale("4.0011")+row("4.00111", "and ")+row("4.00112", "one ")+
			cale("4.00113", "4.00114", "4.00115", "4.00116", "4.00117", "4.00118", "4.00119", "4.0012")),
		// The rest of N01's TYPE WHOLE, before its Ctrl/C.
		typed("TYPE 4.0012 THRU 4.003 /BRIEF:4", "\r"+cale("4.0012", "4.00121", "4.00122", "4.0013", "4.002", "4.003")),
		typed("COPY 1 TO 2 /DUPLICATE:1200", said("1 line copied 1200 times")),
		typed("TYPE 1 THRU 1.0003 /BRIEF:4", "\r"+cale("1", "1.0001", "1.0002", "1.0003")),
		typed("TYPE 1.1198 THRU 2 /BRIEF:4", "\r"+cale("1.1198", "1.1199", "1.12")+row("2", "Staf")),
	})
}

// TestNumbersBetween is testdata/edt167's N02: lines put between lines
// with more places than the step are counted on from the line before.
func TestNumbersBetween(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("INSERT 3;a", shownList(3)),
		typed("INSERT 2.1;b", "\r"+row("2.1", "a")),
		typed("INSERT 3;c", shownList(3)),
		typed("INSERT 2.2;d", "\r"+row("2.2", "c")),
		typed("TYPE 2 THRU 3", shownList(2)+row("2.01", "b")+row("2.1", "a")+row("2.11", "d")+row("2.2", "c")+listShown(3)),
		typed("DELETE 2.2", said("1 line deleted")+listShown(3)),
		typed("INSERT 3;e", shownList(3)),
		typed("INSERT 3;f", shownList(3)),
		typed("INSERT 2.1;g", "\r"+row("2.1", "a")),
		typed("TYPE 2 THRU 3", shownList(2)+row("2.01", "b")+row("2.02", "g")+row("2.1", "a")+row("2.11", "d")+
			row("2.21", "e")+row("2.31", "f")+listShown(3)),
		typed("INSERT 2.01", ""),
		typed("h1", ""),
		typed("h2", ""),
		ended("\r" + row("2.01", "b")),
		typed("TYPE 2 THRU 3", shownList(2)+row("2.001", "h1")+row("2.002", "h2")+row("2.01", "b")+row("2.02", "g")+
			row("2.1", "a")+row("2.11", "d")+row("2.21", "e")+row("2.31", "f")+listShown(3)),
	})
}

// TestCopy is testdata/edt167's C01: COPY's reports, the current line
// after it, TO's forms, other buffers, /DUPLICATE, and its errors.
func TestCopy(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("COPY 2 TO 5", said("1 line copied")),
		typed("TYPE .", shownList(5)),
		typed("TYPE 4 THRU 6", shownList(4)+row("4.1", l(2))+listShown(5, 6)),
		typed("COPY 1 THRU 3 TO END", said("3 lines copied")),
		typed("TYPE .", shownList(0)),
		typed("TYPE 12 THRU END", shownList(12)+row("13", l(1))+row("14", l(2))+row("15", l(3))+"[EOB]\n"),
		typed("COPY 2 TO 8 /DUPLICATE:3", said("1 line copied 3 times")),
		typed("TYPE 7 THRU 8", shownList(7)+rows(l(2), "7.1", "7.2", "7.3")+listShown(8)),
		typed("COPY 2 THRU 4 TO 3", said("3 lines copied")),
		typed("TYPE 1 THRU 5", shownList(1, 2)+row("2.1", l(2))+row("2.2", l(3))+row("2.3", l(4))+
			listShown(3, 4)+row("4.1", l(2))+listShown(5)),
		typed("TYPE 6", shownList(6)),
		typed("COPY 9", caret(6, errRange)),
		typed("COPY 9 TO", said("1 line copied")),
		typed("TYPE .", shownList(6)),
		typed("TYPE -1", "\r"+row("5.1", l(9))),
		typed("COPY =MAIN 1 THRU 2 TO =OTHER", said("2 lines copied")),
		typed("SHOW BUFFER", buffersShown(
			"=OTHER  2       lines",
			" MAIN   23      lines",
			" PASTE  No      lines")),
		typed("TYPE .", shownList(0)),
		typed("COPY =MAIN 9 TO =OTHER 2", said("1 line copied")),
		typed("TYPE WHOLE", "\r"+row("1", l(1))+row("1.1", l(9))+row("2", l(2))+"[EOB]\n"),
		typed("COPY TO =MAIN 1", said("1 line copied")),
		typed("TYPE .", shownList(1)),
		typed("SHOW BUFFER", buffersShown(
			" OTHER  3       lines",
			"=MAIN   24      lines",
			" PASTE  No      lines")),
		typed("COPY =EMPTY TO 3", said("No lines copied")),
		typed("SHOW BUFFER", buffersShown(
			" EMPTY  No      lines",
			" OTHER  3       lines",
			"=MAIN   24      lines",
			" PASTE  No      lines")),
		typed("COPY 1 TO 3 /DUPLICATE:0", said("1 line copied No times")),
		typed("COPY 1 TO 3 /DUPLICATE:32768", said("1 line copied 32768 times")),
		typed("COPY 1 TO 3 /DUPLICATE", said("1 line copied No times")),
		typed("COPY 1 TO 3 TO 4", caret(12, errUnexpected)),
		typed("COPY 1 THRU 3 TO 4 THRU 5", said("32774 lines copied")),
		typed("COPY 99 TO 3", said("No lines copied")),
		typed(`COPY "zzz" TO 3`, said(errNotFound)),
	})
}

// TestCopyQuery is testdata/edt167's C02: /QUERY's answers, in either
// case, its complaint, Ctrl/Z, and Q with /DUPLICATE.
func TestCopyQuery(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("COPY 1 THRU 4 TO 10 /QUERY", shownList(1)),
		queried("Y", shownList(2)),
		queried("N", shownList(3)),
		queried("A", said("3 lines copied")),
		typed("TYPE 9 THRU 10", shownList(9)+row("9.1", l(1))+row("9.2", l(3))+row("9.3", l(4))+listShown(10)),
		typed("TYPE .", shownList(9)),
		typed("COPY 1 THRU 4 TO 12 /QUERY", shownList(1)),
		queried("Y", shownList(2)),
		queried("Q", said("1 line copied")),
		typed("TYPE 11 THRU 12", shownList(11)+row("11.1", l(1))+listShown(12)),
		typed("COPY 1 THRU 4 TO 6 /QUERY", shownList(1)),
		queried("y", shownList(2)),
		queried("X", said(errAnswer)),
		queried("", said(errAnswer)),
		queried("YES", shownList(3)),
		queried("Q", said("2 lines copied")),
		typed("TYPE 5 THRU 6", shownList(5)+row("5.1", l(1))+row("5.2", l(2))+listShown(6)),
		typed("COPY 1 THRU 2 TO 6 /QUERY", shownList(1)),
		ended(said(errAnswer)),
		queried("Q", said("No lines copied")),
		typed("COPY 1 TO 3 /QUERY /DUPLICATE:2", shownList(1)),
		queried("Y", said("1 line copied 2 times")),
		typed("Q", caret(0, errUnrecognized)),
		typed("TYPE 2 THRU 3", shownList(2)+rows(l(1), "2.1", "2.2")+listShown(3)),
	})
}

// TestMove is testdata/edt167's M01: MOVE's reports, other buffers, the
// current line, ranges of numbers naming no lines, and its errors (and
// NEXT with nothing to look for, silent).
func TestMove(t *testing.T) {
	t.Parallel()

	whole := "\r" + row("0.1", "") + listShown(4) + row("4.1", l(1)) + row("4.2", l(2)) + row("4.3", l(3)) +
		listShown(6, 7, 8, 9, 10, 11, 12, 0)
	after := "\r" + row("0.1", "") + row("4.1", l(1)) + row("4.2", l(2)) + row("4.3", l(3)) +
		listShown(6, 7, 8, 9, 10, 11, 12, 0)

	runTranscript(t, listLines, shownList(1), []step{
		typed("MOVE 5 TO 1", said("1 line moved")),
		typed("TYPE .", shownList(1)),
		typed("TYPE 1 THRU 3", shownList(1, 2, 3)),
		typed("MOVE 1 THRU 3 TO =HOLD", said("3 lines moved")),
		typed("SHOW BUFFER", buffersShown(
			"=HOLD   3       lines",
			" MAIN   3*      lines",
			" PASTE  No      lines")),
		typed("TYPE .", shownList(0)),
		typed("FIND =MAIN", ""),
		typed("MOVE =HOLD TO 6", said("3 lines moved")),
		typed("TYPE .", shownList(6)),
		typed("SHOW BUFFER", buffersShown(
			" HOLD   No      lines",
			"=MAIN   6*      lines",
			" PASTE  No      lines")),
		typed("TYPE WHOLE", whole),
		typed("TYPE 4", shownList(4)),
		typed("MOVE TO =PASTE", said("1 line moved")),
		typed("SHOW BUFFER", buffersShown(
			" HOLD   No      lines",
			" MAIN   11      lines",
			"=PASTE  1       lines")),
		typed("FIND =MAIN", ""),
		typed("MOVE 2 THRU 4 TO 3", said("No lines moved")),
		typed("MOVE 2 THRU 4 TO 4", said("No lines moved")),
		typed("MOVE 2 THRU 4 TO 5", said("No lines moved")),
		typed("TYPE WHOLE", after),
		typed("MOVE 1 THRU 4 TO END /QUERY", said("No lines moved")),
		typed("Y", caret(0, errUnrecognized)),
		typed("N", ""),
		typed("A", caret(0, errUnrecognized)),
		typed("TYPE WHOLE", after),
		typed("MOVE 1 TO", said("No lines moved")),
		typed("MOVE", caret(4, errRange)),
	})
}

// TestMoveIntoItself is testdata/edt167c's X02: MOVE into its own range,
// or to the line after it, changes nothing but reports; MOVE /QUERY moves
// the lines answered Y.
func TestMoveIntoItself(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("MOVE 2 THRU 4 TO 3", said("3 lines moved")),
		typed("TYPE .", shownList(5)),
		typed("MOVE 2 THRU 4 TO 4", said("3 lines moved")),
		typed("MOVE 2 THRU 4 TO 2", said("3 lines moved")),
		typed("TYPE .", shownList(5)),
		typed("MOVE 2 THRU 4 TO 5", said("3 lines moved")),
		typed("TYPE .", shownList(5)),
		typed("TYPE WHOLE", "\r"+listShown(append(listSpan(1, 12), 0)...)),
	})

	runTranscript(t, listLines, shownList(1), []step{
		typed("MOVE 1 THRU 4 TO END /QUERY", shownList(1)),
		queried("Y", shownList(2)),
		queried("N", shownList(3)),
		queried("Y", shownList(4)),
		queried("Q", said("2 lines moved")),
		typed("TYPE .", shownList(0)),
		typed("TYPE WHOLE", "\r"+listShown(2, 4, 5, 6, 7, 8, 9, 10, 11, 12)+row("13", l(1))+row("14", l(3))+"[EOB]\n"),
		typed("MOVE 1 THRU 3 TO 9 /QUERY", shownList(2)),
		queried("A", said("1 line moved")),
		typed("TYPE .", shownList(9)),
	})
}

// TestDelete is testdata/edt167's D01: DELETE's reports, the line shown
// after, strings, buffers, /QUERY, and DELETE at [EOB].
func TestDelete(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("DELETE", said("1 line deleted")+listShown(2)),
		typed("TYPE .", shownList(2)),
		typed("DELETE 2 THRU 4", said("3 lines deleted")+listShown(5)),
		typed(`DELETE "Budget"`, said("1 line deleted")+listShown(8)),
		typed("TYPE WHOLE", shownList(5, 6, 8, 9, 10, 11, 12, 0)),
		typed("DELETE 1 THRU 9 /QUERY", shownList(5)),
		queried("Y", shownList(6)),
		queried("N", shownList(8)),
		queried("A", said("3 lines deleted")+listShown(10)),
		typed("TYPE WHOLE", shownList(6, 10, 11, 12, 0)),
		typed("DELETE 1 THRU 3 /QUERY", said("No lines deleted")+listShown(6)),
		typed("Q", caret(0, errUnrecognized)),
		typed("DELETE END", said("No lines deleted")+"[EOB]\n"),
		typed("TYPE END", shownList(0)),
		typed("DELETE", said("1 line deleted")+"[EOB]\n"),
		typed("FIND =SCRATCH", ""),
		typed("INSERT;one", shownList(0)),
		typed("INSERT;two", shownList(0)),
		typed("FIND =MAIN", ""),
		typed("DELETE =SCRATCH", said("2 lines deleted")+"[EOB]\n"),
		typed("SHOW BUFFER", buffersShown(
			"=SCRATCH        No      lines",
			" MAIN   4       lines",
			" PASTE  No      lines")),
		typed("FIND =MAIN", ""),
		typed(`DELETE "nowhere"`, said(errNotFound)+listShown(6)),
		typed("DELETE WHOLE", said("4 lines deleted")+"[EOB]\n"),
		typed("TYPE WHOLE", shownList(0)),
		typed("DELETE", said("1 line deleted")+"[EOB]\n"),
	})
}

// TestReplace is testdata/edt167's P01: REPLACE with a line after ";",
// with the insert state, with nothing typed, in another buffer, and with
// nothing deleted, when the text after ";" is the next command.
func TestReplace(t *testing.T) {
	t.Parallel()

	refused := func(pos int) string {
		return said("No lines deleted") + strings.Repeat(" ", pos+1) + "^\n" + errUnrecognized + "\n"
	}

	runTranscript(t, listLines, shownList(1), []step{
		typed("REPLACE 3 ;Lecture moved to one", said("1 line deleted")+listShown(4)),
		typed("TYPE .", shownList(4)),
		typed("TYPE 2 THRU 4", shownList(2)+row("3", "Lecture moved to one")+listShown(4)),
		typed(`REPLACE "Budget"`, said("1 line deleted")),
		typed("New line one", ""),
		typed("New line two", ""),
		ended(shownList(8)),
		typed("TYPE .", shownList(8)),
		typed("TYPE 6 THRU 9", shownList(6)+row("6.1", "New line one")+row("6.2", "New line two")+listShown(8, 9)),
		typed("REPLACE 8 THRU 9", said("2 lines deleted")),
		ended(shownList(10)),
		typed("TYPE 6 THRU 11", shownList(6)+row("6.1", "New line one")+row("6.2", "New line two")+listShown(10, 11)),
		typed("FIND =HEADING", ""),
		typed("INSERT;DATE: July 8", shownList(0)),
		typed("INSERT;TO: Sam", shownList(0)),
		typed("FIND =MAIN", ""),
		typed("REPLACE =HEADING 1;DATE: August 20", said("1 line deleted")+row("2", "TO: Sam")),
		typed("SHOW BUFFER", buffersShown(
			"=HEADING        2       lines",
			" MAIN   11*     lines",
			" PASTE  No      lines")),
		typed("TYPE WHOLE", "\r"+row("1", "DATE: August 20")+row("2", "TO: Sam")+"[EOB]\n"),
		typed("FIND =MAIN", ""),
		typed("REPLACE;only text", said("1 line deleted")+listShown(2)),
		typed("TYPE -1 THRU .", "\r"+row("1", "only text")+listShown(2)),
		typed("REPLACE END;at the end", refused(12)),
		typed("TYPE -2 THRU END", shownList(11, 12, 0)),
		typed("REPLACE 99;past the end", refused(11)),
	})
}
