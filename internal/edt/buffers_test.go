package edt

import (
	"fmt"
	"strings"
	"testing"
)

// shownList is "\r" and LIST.TXT's lines ns as line mode shows them, 0
// for [EOB]: what a command that shows lines writes after its line.
func shownList(ns ...int) string { return "\r" + listShown(ns...) }

// buffersShown is SHOW BUFFER's rows, after the read's CR.
func buffersShown(rows ...string) string {
	return "\r" + strings.Join(rows, "\n") + "\n"
}

// TestBuffers is testdata/edt167's B01: SHOW BUFFER (MAIN's count while
// unread, the "=" mark, the order), FIND =name making a buffer, BUFFER
// name, =MAIN . returning to MAIN's line, and the name rules.
func TestBuffers(t *testing.T) {
	t.Parallel()

	notes := func(ns ...int) string {
		texts := []string{"first note", "second note"}

		var b strings.Builder

		b.WriteString("\r")

		for _, n := range ns {
			if n == 0 {
				b.WriteString("[EOB]\n")

				continue
			}

			b.WriteString(listShownText(n, texts[n-1]))
		}

		return b.String()
	}

	long := "ABCDEFGHIJKLMNOPQRSTUVWXYZABCDEFGHIJKLMNOP"

	runTranscript(t, listLines, shownList(1), []step{
		typed("SHOW BUFFER", buffersShown(
			"=MAIN   1*      lines",
			" PASTE  No      lines")),
		typed("FIND =NOTES", ""),
		typed("SHOW BUFFER", buffersShown(
			"=NOTES  No      lines",
			" MAIN   1*      lines",
			" PASTE  No      lines")),
		typed("INSERT;first note", shownList(0)),
		typed("INSERT;second note", shownList(0)),
		typed("SHOW BUFFER", buffersShown(
			"=NOTES  2       lines",
			" MAIN   1*      lines",
			" PASTE  No      lines")),
		typed("TYPE BUFFER MAIN 2", shownList(2)),
		typed("SHOW BUFFER", buffersShown(
			" NOTES  2       lines",
			"=MAIN   2*      lines",
			" PASTE  No      lines")),
		typed("TYPE 3", shownList(3)),
		typed("TYPE BUFFER NOTES", notes(1, 2, 0)),
		typed("FIND =MAIN .", ""),
		typed("TYPE .", shownList(3)),
		typed("FIND =NOTES", ""),
		typed("TYPE .", notes(1)),
		typed("FIND =MAIN", ""),
		typed("TYPE .", shownList(1)),
		typed("TYPE 4", shownList(4)),
		typed("=NOTES", notes(1, 2, 0)),
		typed("=MAIN .", shownList(4)),
		typed("=MAIN.", shownList(4)),
		typed("FIND =notes", ""),
		typed("SHOW BUFFER", buffersShown(
			"=NOTES  2       lines",
			" MAIN   4*      lines",
			" PASTE  No      lines")),
		typed("FIND =Z_9", ""),
		typed("FIND =9Z", caret(6, errBufferName)),
		typed("FIND =_Z", caret(6, errBufferName)),
		typed("FIND =A$B", caret(7, errUnexpected)),
		typed("FIND =A-B", caret(8, errUnexpected)),
		typed("FIND ="+long, ""),
		typed("FIND =", caret(6, errBufferName)),
		typed("SHOW BUFFER", buffersShown(
			"="+long+"     No      lines",
			" Z_9    No      lines",
			" NOTES  2       lines",
			" MAIN   4*      lines",
			" PASTE  No      lines")),
		typed("FIND =MAIN", ""),
		typed("TYPE BUFFER", caret(11, errBufferName)),
		typed("TYPE BUFFER NOSUCH2", shownList(0)),
		typed("SHOW BUFFER", buffersShown(
			"=NOSUCH2        No      lines",
			" "+long+"     No      lines",
			" Z_9    No      lines",
			" NOTES  2       lines",
			" MAIN   4*      lines",
			" PASTE  No      lines")),
	})
}

// listShownText is line n with text as line mode shows it.
func listShownText(n int, text string) string {
	return fmt.Sprintf("%5d       %s\n", n, text)
}

// TestClear is testdata/edt167's B02: CLEAR of PASTE, of a buffer, of the
// current buffer (back to MAIN's line), of MAIN, and its errors. B02 fills
// PASTE by COPY; here INSERT does.
func TestClear(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("TYPE 6", shownList(6)),
		typed("FIND =PASTE", ""),
		typed("INSERT;one", "\r[EOB]\n"),
		typed("INSERT;two", "\r[EOB]\n"),
		typed("FIND =NOTES", ""),
		typed("INSERT;a note", "\r[EOB]\n"),
		typed("FIND =MAIN .", ""),
		typed("SHOW BUFFER", buffersShown(
			" NOTES  1       lines",
			"=MAIN   6*      lines",
			" PASTE  2       lines")),
		typed("CLEAR PASTE", ""),
		typed("CLEAR NOTES", ""),
		typed("SHOW BUFFER", buffersShown(
			"=MAIN   6*      lines",
			" PASTE  No      lines")),
		typed("TYPE 4", shownList(4)),
		typed("FIND =Z_9", ""),
		typed("INSERT;z", "\r[EOB]\n"),
		typed("CLEAR Z_9", ""),
		typed("TYPE .", shownList(4)),
		typed("SHOW BUFFER", buffersShown(
			"=MAIN   6*      lines",
			" PASTE  No      lines")),
		typed("CLEAR", caret(5, errBufferName)),
		typed("CLEAR NOSUCH", ""),
		typed("CLEAR =PASTE", caret(6, errBufferName)),
		typed("CLEAR BUFFER PASTE", caret(13, errUnexpected)),
		typed("CLEAR PASTE MAIN", caret(12, errUnexpected)),
		typed("CLEAR MAIN", ""),
		typed("SHOW BUFFER", buffersShown(
			"=MAIN   No      lines",
			" PASTE  No      lines")),
		typed("TYPE WHOLE", shownList(0)),
	})
}

// TestFind is testdata/edt167's F01: FIND to a line, strings both ways, a
// string not found, END, a number past the end, a range, FIND alone,
// buffers, the same string twice, and a qualifier.
func TestFind(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("FIND 5", ""),
		typed("TYPE .", shownList(5)),
		typed(`FIND "Budget"`, ""),
		typed("TYPE .", shownList(7)),
		typed(`FIND -"Calendar"`, ""),
		typed("TYPE .", shownList(6)),
		typed(`FIND "nowhere"`, "\r"+errNotFound+"\n"),
		typed("TYPE .", shownList(6)),
		typed("FIND 99", ""),
		typed("TYPE .", shownList(0)),
		typed("FIND BEGIN", ""),
		typed("TYPE .", shownList(1)),
		typed("FIND 3 THRU 5", ""),
		typed("TYPE .", shownList(3)),
		typed("FIND", ""),
		typed("TYPE .", shownList(3)),
		typed("FIND =PASTE", ""),
		typed("TYPE .", shownList(0)),
		typed("FIND =MAIN .", ""),
		typed("TYPE .", shownList(3)),
		typed(`FIND "Lunch"`, ""),
		typed(`FIND "Lunch"`, ""),
		typed("TYPE .", shownList(8)),
		typed("FIND /STAY", "\r"+errNotHere+"\n"),
		typed("FIND /ZZZ", caret(6, errOption)),

		// A search after any other command begins at the line's start.
		typed(`FIND "Lunch"`, ""),
		typed("TYPE .", shownList(8)),
		typed(`TYPE "Lunch"`, shownList(8)),
	})
}

// TestFindEnd is F01's FIND END, then a line inserted there.
func TestFindEnd(t *testing.T) {
	t.Parallel()

	runTranscript(t, listLines, shownList(1), []step{
		typed("FIND END", ""),
		typed("INSERT; cc: someone", "\r[EOB]\n"),
		typed("TYPE -1 THRU .", "\r   13        cc: someone\n[EOB]\n"),
	})
}
