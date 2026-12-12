package edt

import (
	"strings"
	"testing"
)

// transcript is a Terminal that gives its reads in turn and keeps what
// EDT wrote after each: outs[0] is what came before the first read.
type transcript struct {
	reads   []Input
	outs    []string
	prompts []string
	width   int
}

func (tr *transcript) ReadLine(prompt string) Input {
	tr.prompts = append(tr.prompts, prompt)
	tr.outs = append(tr.outs, "")

	if len(tr.reads) == 0 {
		return Input{Kind: InputStopped}
	}

	in := tr.reads[0]
	tr.reads = tr.reads[1:]

	return in
}

func (tr *transcript) Write(text string) {
	if len(tr.outs) == 0 {
		tr.outs = append(tr.outs, "")
	}

	tr.outs[len(tr.outs)-1] += text
}

func (tr *transcript) Interactive() bool { return true }

func (tr *transcript) Size() (width, height int) {
	if tr.width == 0 {
		return 80, 24
	}

	return tr.width, 24
}

// step is a line typed (or another read) and what EDT writes after it, up
// to its next prompt; "\n" is CR LF at the terminal.
type step struct {
	in   Input
	want string
}

// typed is a step of a line typed.
func typed(text, want string) step { return step{in: line(text), want: want} }

// letterLines are testdata/edt166's LETTER.TXT.
var letterLines = []string{
	"Dear Pat,",
	"The meeting is on Tuesday afternoon",
	"in the second floor room.",
	"Please bring the report",
	"and the budget figures.",
	"Regards, Lee",
}

// longLines are testdata/edt166's LONG.TXT: a 100-character line, a tab.
var longLines = []string{
	"A line of one hundred characters, to see how EDT's line mode shows a line longer than the screen 100",
	"Tab\tbetween",
	"Last",
}

// runTranscript runs a session on lines with the steps, checking what EDT
// wrote first (start) and after each step, and the prompts.
func runTranscript(t *testing.T, lines []string, start string, steps []step) {
	t.Helper()

	files := &fakeFiles{in: &InputFile{Name: "DUA1:[EDT]LETTER.TXT;1", Lines: lines}, name: "DUA1:[EDT]LETTER.TXT;2"}
	runTranscriptFiles(t, files, start, steps)
}

// runTranscriptFiles is runTranscript over files.
func runTranscriptFiles(t *testing.T, files *fakeFiles, start string, steps []step) {
	t.Helper()

	tr := &transcript{}
	for _, st := range steps {
		tr.reads = append(tr.reads, st.in)
	}

	Run(tr, Options{Input: "LETTER.TXT", Files: files})

	if len(tr.outs) == 0 || tr.outs[0] != start {
		t.Errorf("start: %q, want %q", tr.outs, start)
	}

	for i, st := range steps {
		got := ""
		if i+1 < len(tr.outs) {
			got = tr.outs[i+1]
		}

		if got != st.want {
			t.Errorf("after %q: %q, want %q", st.in.Text, got, st.want)
		}
	}
}

// TestTypeForms is testdata/edt166's T01: TYPE's ranges, and the current
// line after each.
func TestTypeForms(t *testing.T) {
	t.Parallel()

	l := func(n int) string { return "    " + string(rune('0'+n)) + "       " + letterLines[n-1] + "\n" }
	lines := func(ns ...int) string {
		var b strings.Builder
		for _, n := range ns {
			b.WriteString(l(n))
		}

		return b.String()
	}

	runTranscript(t, letterLines, "\r"+l(1), []step{
		typed("TYPE", "\r"+l(1)),
		typed("TYPE 3", "\r"+l(3)),
		typed("TYPE", "\r"+l(3)),
		typed("TYPE 2 THRU 4", "\r"+lines(2, 3, 4)),
		typed("TYPE 2:4", "\r"+lines(2, 3, 4)),
		typed("TYPE 5 THRU 2", "\r"+l(5)),
		typed("TYPE WHOLE", "\r"+lines(1, 2, 3, 4, 5, 6)+"[EOB]\n"),
		typed("TYPE 3", "\r"+l(3)),
		typed("TYPE REST", "\r"+lines(3, 4, 5, 6)+"[EOB]\n"),
		typed("TYPE 3", "\r"+l(3)),
		typed("TYPE BEFORE", "\r"+lines(1, 2)),
		typed("TYPE BEGIN", "\r"+l(1)),
		typed("TYPE END", "\r[EOB]\n"),
		typed("TYPE 3", "\r"+l(3)),
		typed("TYPE +1", "\r"+l(4)),
		typed("TYPE -2", "\r"+l(2)),
		typed("TYPE .", "\r"+l(2)),
		typed(`TYPE "budget"`, "\r"+l(5)),
		typed("TYPE 'meeting'", "\rString was not found\n"+l(5)),
		typed(`TYPE -"meeting"`, "\r"+l(2)),
		typed(`TYPE "nosuchtext"`, "\rString was not found\n"+l(2)),
		typed(`TYPE 2 THRU "report"`, "\r"+lines(2, 3, 4)),
		typed("TYPE 3 /BRIEF", "\r    3       in the sec\n"),
		typed("TYPE 3 /BRIEF:4", "\r    3       in t\n"),
		typed("TYPE 2 /STAY", "\r"+l(2)),
		typed("TYPE", "\r"+l(3)),
		typed("TYPE 9", "\r[EOB]\n"),
		typed("TYPE 0", "\r"+l(1)),
		typed("TYPE 2.5", "\r"+l(3)),
		typed("TYPE 2 THRU 99", "\r"+lines(2, 3, 4, 5, 6)),
		typed("TYPE END", "\r[EOB]\n"),
		typed("TYPE +1", "\r[EOB]\n"),
		typed("TYPE 1", "\r"+l(1)),
		typed("TYPE -1", "\r"+l(1)),
		typed("QUIT", "\r\n"+reset),
	})
}

// TestImpliedType is testdata/edt166's T02.
func TestImpliedType(t *testing.T) {
	t.Parallel()

	l := func(n int) string { return "    " + string(rune('0'+n)) + "       " + letterLines[n-1] + "\n" }
	whole := l(1) + l(2) + l(3) + l(4) + l(5) + l(6) + "[EOB]\n"

	runTranscript(t, letterLines, "\r"+l(1), []step{
		typed("", "\r"+l(2)),
		typed("", "\r"+l(3)),
		typed("4", "\r"+l(4)),
		typed("2 THRU 3", "\r"+l(2)+l(3)),
		typed("+2", "\r"+l(4)),
		typed("-1", "\r"+l(3)),
		typed("%WHOLE", "\r"+whole),
		typed("%BEGIN", "\r"+l(1)),
		typed("%END", "\r[EOB]\n"),
		typed("", "\r[EOB]\n"),
		typed("", "\r[EOB]\n"),
		typed("WHOLE", "\r ^\nUnrecognized command\n"),
		typed(".", "\r[EOB]\n"),
		typed(`"Regards"`, "\rString was not found\n[EOB]\n"),
		typed("=MAIN", "\r"+whole),
		typed("=PASTE", "\r[EOB]\n"),
		typed("=MAIN 2", "\r"+l(2)),
		typed("QUIT", "\r\n"+reset),
	})
}

// TestAbbreviationsAndLongLines is testdata/edt166's T03 and C01: T, TY,
// TYP; lowercase; commands joined by ";"; a line wider than the terminal
// broken at its width; a tab to the screen's next stop; and the commands
// EDT can't take, with their carets.
func TestAbbreviationsAndLongLines(t *testing.T) {
	t.Parallel()

	one := "\r    1       A line of one hundred characters, to see how EDT's line mode shows a\n" +
		"\r line longer than the screen 100\n"
	two := "    2       Tab between\n"

	runTranscript(t, longLines, one, []step{
		typed("T 2", "\r"+two),
		typed("TY 3", "\r    3       Last\n"),
		typed("TYP 1", one),
		typed("type 2", "\r"+two),
		typed("TYPE 1; TYPE 3", one+"    3       Last\n"),
		typed("TYPE 2;TYPE 3", "\r"+two+"    3       Last\n"),
		typed("QUI", "\r ^\nUnrecognized command\n"),
		typed("FROB", "\r ^\nUnrecognized command\n"),
		typed("TYPE 2 THRU", "\r"+two),
		typed("TYPE /XYZ", "\r       ^\nUnrecognized command option\n"),
		typed("TYPE 2 3", "\r        ^\nUnexpected characters after end of command\n"),
		typed(`TYPE "unclosed`, "\rString was not found\n"+two),
		typed("INSERT 3 abc", "\r          ^\nUnexpected characters after end of command\n"),
		typed("@ATTR FIXED.DAT", "\r ^\nUnexpected characters after end of command\n"),
		typed("EXIT/SAVE SAVED.TXT", "\r           ^\nUnexpected characters after end of command\n"),
		typed("SHOW SYMBOL $STATUS", "\r      ^\nInvalid parameter for SET or SHOW\n"),
		typed("TYPE =NOSUCH", "\r[EOB]\n"),
		typed("TYPE", "\r[EOB]\n"),
		typed("QUIT", "\r\n"+reset),
	})
}

// TestInsert is testdata/edt166's I01, I02, and B10: INSERT ;text, the
// insert state and the numbers its lines get, and a Ctrl/C there.
func TestInsert(t *testing.T) {
	t.Parallel()

	end := step{in: Input{Kind: InputEnd}}
	l := func(n int) string { return "    " + string(rune('0'+n)) + "       " + letterLines[n-1] + "\n" }

	runTranscript(t, letterLines, "\r"+l(1), []step{
		typed("INSERT 3", ""),
		typed("first of three", ""),
		typed("second of three", ""),
		typed("third of three", ""),
		{in: end.in, want: "\r" + l(3)},
		typed("TYPE 2 THRU 3", "\r"+l(2)+"    2.1     first of three\n    2.2     second of three\n    2.3     third of three\n"+l(3)),
		typed("INSERT 2.2", ""),
		typed("between 2.1 and 2.2", ""),
		{in: end.in, want: "\r    2.2     second of three\n"},
		typed("INSERT 2.2", ""),
		typed("again between", ""),
		{in: end.in, want: "\r    2.2     second of three\n"},
		typed("TYPE 2.1 THRU 2.2", "\r    2.1     first of three\n    2.11    between 2.1 and 2.2\n"+
			"    2.12    again between\n    2.2     second of three\n"),
		typed("INSERT 1;before", "\r"+l(1)),
		typed("TYPE BEGIN", "\r    0.1     before\n"),
		typed("INSERT END", ""),
		typed("kept?", ""),
		{in: Input{Kind: InputCancelled}, want: ""},
		typed("after the Ctrl/C", ""),
		{in: end.in, want: "\r[EOB]\nCTRL/C ignored\n"},
		typed("TYPE -3 THRU END", "\r    7       kept?\n    8       \n    9       after the Ctrl/C\n[EOB]\n"),
		typed("INSERT END", ""),
		{in: end.in, want: "\r[EOB]\n"},
		typed("QUIT", "\r\n"+reset),
	})
}

// TestInsertPrompts: the insert state's prompt is CR and twelve blanks,
// after a Ctrl/C CR LF and the blanks (A.6's B10).
func TestInsertPrompts(t *testing.T) {
	t.Parallel()

	tr := &transcript{reads: []Input{
		line("INSERT"), line("one"), {Kind: InputCancelled}, line("two"), {Kind: InputEnd}, line("QUIT"),
	}}
	Run(tr, Options{Input: "X", Files: &fakeFiles{in: letter()}})

	blanks := strings.Repeat(" ", 12)
	want := []string{"\r*", "\r" + blanks, "\r" + blanks, "\r\n" + blanks, "\r" + blanks, "\r*"}

	if strings.Join(tr.prompts, "|") != strings.Join(want, "|") {
		t.Errorf("prompts %q, want %q", tr.prompts, want)
	}
}

// TestExitLeaves: EXIT's summary and then the leaving sequence; under SET
// NOSUMMARY the CR alone before it (A.5's X03).
func TestExitLeaves(t *testing.T) {
	t.Parallel()

	runTranscript(t, letterLines, "\r    1       Dear Pat,\n", []step{
		typed("SHOW SUMMARY", "\rsummary\n"),
		typed("EXIT", "\rDUA1:[EDT]LETTER.TXT;2 6 lines\n"+reset),
	})

	runTranscript(t, letterLines, "\r    1       Dear Pat,\n", []step{
		typed("SET NOSUMMARY", ""),
		typed("SHOW SUMMARY", "\rnosummary\n"),
		typed("EXIT", "\r"+reset),
	})
}
