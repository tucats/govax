package edt

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// listFiles is a FileSystem with LIST.TXT as its input, whose files are
// all written as N;1, and the files INCLUDE reads.
func listFiles() *fakeFiles {
	return &fakeFiles{
		in:   &InputFile{Name: "DUA1:[EDT]LIST.TXT;1", Lines: listLines},
		name: "N;1",
		includes: map[string][]string{
			"PART.TXT": listLines[1:4],
			"SEQW.TXT": listLines,
		},
	}
}

// TestWriteAndInclude is testdata/edt167b's W01: WRITE's summary, its
// range and buffer, /SEQUENCE's numbers (edt167c's X01), and INCLUDE's
// numbers, buffer, and errors.
func TestWriteAndInclude(t *testing.T) {
	t.Parallel()

	files := listFiles()

	runTranscriptFiles(t, files, shownList(1), []step{
		typed("WRITE PART.TXT 2 THRU 4", said("N;1 3 lines")),
		typed("TYPE .", shownList(1)),
		typed("WRITE EMPTYP.TXT =PASTE", said("N;1 No lines")),
		typed("WRITE", said(msgSpecRequired)),
		typed("WRITE SEQW.TXT /SEQUENCE:10:5", said("N;1 12 lines")),
		typed("WRITE SEQX.TXT 3 THRU 6 /SEQUENCE", said("N;1 4 lines")),
		typed("INSERT 3;a fraction", shownList(3)),
		typed("INSERT 3;another", shownList(3)),
		typed("WRITE SEQF.TXT 1 THRU 4 /SEQUENCE", said("N;1 6 lines")),
		typed("WRITE SEQI.TXT 1 THRU 3 /SEQUENCE:7", said("N;1 5 lines")),
		typed("WRITE SEQBIG.TXT 1 THRU 3 /SEQUENCE:65534:1", said("N;1 5 lines")),
		typed("WRITE SEQZ.TXT 1 THRU 3 /SEQUENCE:0:0", said("N;1 5 lines")),
		typed("SHOW BUFFER", buffersShown("=MAIN   14      lines", " PASTE  No      lines")),
		typed("TYPE 1", shownList(1)),
		typed("INCLUDE PART.TXT", ""),
		typed("TYPE .", shownList(1)),
		typed("TYPE BEGIN THRU 5", "\r"+row("0.1", l(2))+row("0.2", l(3))+row("0.3", l(4))+listShown(1, 2)+
			row("2.1", "a fraction")+row("2.2", "another")+listShown(3, 4, 5)),
		typed("INCLUDE PART.TXT =INC", ""),
		typed("SHOW BUFFER", buffersShown("=INC    3       lines", " MAIN   17      lines", " PASTE  No      lines")),
		typed("TYPE WHOLE", "\r"+row("1", l(2))+row("2", l(3))+row("3", l(4))+"[EOB]\n"),
		typed("FIND =MAIN", ""),
		typed("INCLUDE SEQW.TXT 2", ""),
		typed("TYPE 1 THRU 2", shownList(1)+row("1.01", l(1))+row("1.02", l(2))+row("1.03", l(3))+
			row("1.04", l(4))+row("1.05", l(5))+row("1.06", l(6))+row("1.07", l(7))+row("1.08", l(8))+
			row("1.09", l(9))+row("1.1", l(10))+row("1.11", l(11))+row("1.12", l(12))+listShown(2)),
		typed("INCLUDE NOSUCH.TXT", said(msgNoInclude+"\n"+msgFileName+"NOSUCH.TXT;\n%RMS-E-FNF, file not found")),
		typed("INCLUDE", said(msgSpecRequired)),
		typed("INCLUDE NOSUCH.TXT =W1", said(msgNoInclude+"\n"+msgFileName+"NOSUCH.TXT;\n%RMS-E-FNF, file not found")),
		typed("SHOW BUFFER", buffersShown(" INC    3       lines", "=MAIN   29      lines", " PASTE  No      lines")),
	})

	want := []struct {
		spec string
		n    int
		seq  []int
	}{
		{"PART.TXT", 3, nil},
		{"EMPTYP.TXT", 0, nil},
		{"SEQW.TXT", 12, []int{10, 15, 20, 25, 30, 35, 40, 45, 50, 55, 60, 65}},
		{"SEQX.TXT", 4, []int{3, 4, 5, 6}},
		{"SEQF.TXT", 6, []int{1, 2, 2, 2, 3, 4}},
		{"SEQI.TXT", 5, []int{7, 8, 9, 10, 11}},
		{"SEQBIG.TXT", 5, []int{65534, 65535, 65535, 65535, 65535}},
		{"SEQZ.TXT", 5, []int{0, 0, 0, 0, 0}},
	}

	if len(files.writes) != len(want) {
		t.Fatalf("%d files written, want %d", len(files.writes), len(want))
	}

	for i, w := range want {
		got := files.writes[i]
		if got.Spec != w.spec || len(got.Lines) != w.n || !reflect.DeepEqual(got.Sequence, w.seq) ||
			got.Default != "DUA1:[EDT]LIST.TXT;1" || got.Keep != nil {
			t.Errorf("write %d: %+v, want %s, %d lines, %v", i, got, w.spec, w.n, w.seq)
		}
	}

	if got := files.writes[0].Lines; !reflect.DeepEqual(got, listLines[1:4]) {
		t.Errorf("PART.TXT: %q", got)
	}
}

// briefRows are TYPE WHOLE /BRIEF:8's rows of texts numbered nums, then
// [EOB].
func briefRows(texts []string, nums ...string) string {
	var b strings.Builder

	b.WriteString("\r")

	for i, n := range nums {
		b.WriteString(row(n, texts[i][:min(8, len(texts[i]))]))
	}

	b.WriteString("[EOB]\n")

	return b.String()
}

// counted is the numbers from first by step, n of them.
func counted(first, step, n int) []string {
	nums := make([]string, n)
	for i := range nums {
		nums[i] = strconv.Itoa(first + i*step)
	}

	return nums
}

// TestResequence is testdata/edt167b's W02: RESEQUENCE of the whole
// buffer, with /SEQUENCE, of a range whose numbers would clash (refused),
// of a range that fits, past 65535, and of other buffers.
func TestResequence(t *testing.T) {
	t.Parallel()

	texts := append([]string{l(1), l(2), "a fraction"}, listLines[2:]...)
	whole := func(nums ...string) string { return briefRows(texts, nums...) }

	runTranscript(t, listLines, shownList(1), []step{
		typed("INSERT 3;a fraction", shownList(3)),
		typed("RESEQUENCE", said("13 lines resequenced")),
		typed("TYPE .", "\r"+row("4", l(3))),
		typed("TYPE WHOLE /BRIEF:8", whole(counted(1, 1, 13)...)),
		typed("RESEQUENCE /SEQUENCE:100:10", said("13 lines resequenced")),
		typed("TYPE WHOLE /BRIEF:8", whole(counted(100, 10, 13)...)),
		typed("RESEQUENCE 130 THRU 150 /SEQUENCE:105:1", said(errResequence)),
		typed("TYPE WHOLE /BRIEF:8", whole(counted(100, 10, 13)...)),
		typed("RESEQUENCE 130 THRU 150", said(errResequence)),
		typed("RESEQUENCE 100 THRU 110", said("2 lines resequenced")),
		typed("RESEQUENCE /SEQUENCE:5", said("13 lines resequenced")),
		typed("TYPE WHOLE /BRIEF:8", whole(counted(5, 1, 13)...)),
		typed("RESEQUENCE /SEQUENCE:0:0", said("13 lines resequenced")),
		typed("RESEQUENCE /SEQUENCE:65530:1", said("13 lines resequenced")),
		typed("TYPE WHOLE /BRIEF:8", whole(counted(65530, 1, 13)...)),
		typed("FIND =OTHER", ""),
		typed("INSERT;x", shownList(0)),
		typed("INSERT;y", shownList(0)),
		typed("FIND =MAIN", ""),
		typed("RESEQUENCE =OTHER /SEQUENCE:50:50", said("2 lines resequenced")),
		typed("SHOW BUFFER", buffersShown("=OTHER  2       lines", " MAIN   13      lines", " PASTE  No      lines")),
		typed("TYPE WHOLE", "\r"+row("50", "x")+row("100", "y")+"[EOB]\n"),
		typed("RESEQUENCE =PASTE", said("No lines resequenced")),
	})
}

// TestResequenceAnyNumbers is testdata/edt167c's X04: RESEQUENCE takes
// zeros, repeats, and fractions.
func TestResequenceAnyNumbers(t *testing.T) {
	t.Parallel()

	whole := func(nums ...string) string {
		var b strings.Builder

		b.WriteString("\r")

		for i, n := range nums {
			b.WriteString(row(n, listLines[i]))
		}

		return b.String() + "[EOB]\n"
	}

	repeat := func(n string) []string {
		nums := make([]string, 12)
		for i := range nums {
			nums[i] = n
		}

		return nums
	}

	runTranscript(t, listLines, shownList(1), []step{
		typed("RESEQUENCE /SEQUENCE:0:0", said("12 lines resequenced")),
		typed("TYPE WHOLE", whole(repeat("0")...)),
		typed("RESEQUENCE /SEQUENCE:0:1", said("12 lines resequenced")),
		typed("TYPE WHOLE", whole(counted(0, 1, 12)...)),
		typed("RESEQUENCE /SEQUENCE:1:0", said("12 lines resequenced")),
		typed("TYPE WHOLE", whole(repeat("1")...)),
		typed("RESEQUENCE /SEQUENCE:0.5:0.25", said("12 lines resequenced")),
		typed("TYPE WHOLE", whole("0.5", "0.75", "1", "1.25", "1.5", "1.75", "2", "2.25", "2.5", "2.75", "3", "3.25")),
	})
}

// TestPrint is testdata/edt167b's W03: PRINT's records, a form feed and
// two empty ones before each 60 lines, the lines as TYPE shows them, a
// buffer, and its error.
func TestPrint(t *testing.T) {
	t.Parallel()

	files := listFiles()

	runTranscriptFiles(t, files, shownList(1), []step{
		typed("INSERT 3;a fraction", shownList(3)),
		typed("PRINT PRINTED.LIS", ""),
		typed("PRINT PART.LIS 2 THRU 4", ""),
		typed("FIND =INC", ""),
		typed("INSERT;in INC", shownList(0)),
		typed("FIND =MAIN", ""),
		typed("PRINT P2.LIS =INC", ""),
		typed("SHOW BUFFER", buffersShown(" INC    1       lines", "=MAIN   13      lines", " PASTE  No      lines")),
		typed("COPY 1 TO END /DUPLICATE:130", said("1 line copied 130 times")),
		typed("PRINT LONG.LIS", ""),
		typed("PRINT", said(msgSpecRequired)),
	})

	if len(files.writes) != 4 {
		t.Fatalf("%d files written", len(files.writes))
	}

	part := []string{"\f", "", "", row("2", l(2)), row("2.1", "a fraction"), row("3", l(3)), row("4", l(4))}
	for i := range part {
		part[i] = strings.TrimSuffix(part[i], "\n")
	}

	if got := files.writes[1].Lines; !reflect.DeepEqual(got, part) {
		t.Errorf("PART.LIS: %q\nwant %q", got, part)
	}

	if got := files.writes[2].Lines; !reflect.DeepEqual(got, []string{"\f", "", "", "    1       in INC"}) {
		t.Errorf("P2.LIS: %q", got)
	}

	// LONG.LIS: 143 lines, pages of 60; record 58 is line 54, 64 the
	// second page's form feed, 67 line 60, 127 the third page's form feed.
	long := files.writes[3].Lines
	if len(long) != 143+3*3 {
		t.Fatalf("LONG.LIS: %d records", len(long))
	}

	for rec, want := range map[int]string{
		58: "   54       " + l(1), 64: "\f", 65: "", 66: "", 67: "   60       " + l(1),
		126: "  119       " + l(1), 127: "\f",
	} {
		if long[rec-1] != want {
			t.Errorf("LONG.LIS record %d: %q, want %q", rec, long[rec-1], want)
		}
	}
}
