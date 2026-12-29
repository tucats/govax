package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// TestDump: DUMP's block and record layouts (VMS 7.3's, testdata/dcl50's
// rounds 4 and 6, which the round's oracles compare whole), its ranges,
// and its failures (Phase 51).
func TestDump(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	records := [][]byte{[]byte("first"), []byte(strings.Repeat("x", 40)), {}, []byte("last")}
	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "D.DAT"}, rms.TextRecords, records); err != nil {
		t.Fatal(err)
	}

	buf.Reset()

	if err := d.Dispatch("DUMP/RECORD=(START=2,COUNT=2) D.DAT"); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(buf.String(), "\n")
	want := []string{
		"\f",
		"Dump of file DUA0:[000000]D.DAT;1 on ",
		"File ID",
		"",
		"Record number 2 (00000002), 40 (0028) bytes, RFA(0001,0000,0008)",
		"",
		" 78787878 78787878 78787878 78787878 78787878 78787878 78787878 78787878 xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx 000000",
		"                                                       78787878 78787878 xxxxxxxx........................ 000020",
		"",
		"Record number 3 (00000003), 0 (0000) bytes, RFA(0001,0000,0032)",
		"",
		"",
	}

	for i, w := range want {
		if i >= len(lines) || (lines[i] != w && !strings.HasPrefix(lines[i], w)) || (w == "" && lines[i] != "") {
			t.Fatalf("DUMP/RECORD line %d: %q, want %q\n%s", i, lines[min(i, len(lines)-1)], w, buf.String())
		}
	}

	buf.Reset()

	if err := d.Dispatch("DUMP D.DAT"); err != nil {
		t.Fatal(err)
	}

	if got := buf.String(); !strings.Contains(got, "\nVirtual block number 1 (00000001), 512 (0200) bytes\n\n 78787878 ") ||
		!strings.Contains(got, " 78780028 00747372 69660005 ..first.(.xxxxxxxxxxxxxxxxxxxxxx 000000\n") ||
		strings.Count(got, "\n 00000000 00000000") < 10 || strings.Contains(got, "block number 2") {
		t.Errorf("DUMP:\n%s", got)
	}

	// A wildcard that finds a file dumps it (dclcmd's
	// TestDumpListAndWildcards); one that finds none is a failure.
	for _, line := range []string{"DUMP NOSUCH.DAT", "DUMP *.NON", "DUMP/BLOCK=(BOGUS=1) D.DAT", "DUMP/BLOCK=START=X D.DAT"} {
		if err := d.Dispatch(line); err == nil {
			t.Errorf("%s succeeded", line)
		}
	}

	if err := d.Dispatch("DUMP NOSUCH.DAT"); err == nil || !strings.HasPrefix(err.Error(), "DUMP-E-OPENIN, error opening DUA0:[000000]NOSUCH.DAT; as input\n-RMS-E-FNF") {
		t.Errorf("DUMP of a missing file: %v", err)
	}

	if r, err := dclcmd.ParseDumpRange("(START=3,END=9)"); err != nil || r != (dclcmd.DumpRange{Start: 3, End: 9}) {
		t.Errorf("ParseDumpRange = %+v, %v", r, err)
	}
}

// TestDumpWidthAndPages: DUMP/WIDTH=80's 16 bytes a line, as VMS 7.1's
// DUMP showed them at an 80-column terminal, and the dump's pages of 60
// lines, a record that doesn't fit on what is left of one starting the
// next, after the form feed and the heading again (testdata/xch178's X01,
// testdata/ana163's DUMP; docs/planning/PHASE-178 - running probes.md,
// subtask 3). A width other than 80 or 132 is refused.
func TestDumpWidthAndPages(t *testing.T) {
	t.Parallel()
	d, c, buf := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	// Ten records of 100 bytes: seven lines each at 80 columns (a blank
	// line, the record's, a blank line, and seven of 16 bytes) is ten
	// lines, so the first page holds the heading and five (52 lines),
	// and the sixth starts the second.
	records := make([][]byte, 10)
	for i := range records {
		records[i] = []byte(strings.Repeat(string(rune('a'+i)), 100))
	}

	if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "P.DAT"}, rms.TextRecords, records); err != nil {
		t.Fatal(err)
	}

	buf.Reset()

	if err := d.Dispatch("DUMP/RECORD/WIDTH=80 P.DAT"); err != nil {
		t.Fatal(err)
	}

	pages := strings.Split(buf.String(), "\f\n")
	if len(pages) != 3 || pages[0] != "" {
		t.Fatalf("DUMP/WIDTH=80: %d pages, want 2:\n%s", len(pages)-1, buf.String())
	}

	first := strings.Split(strings.TrimSuffix(pages[1], "\n"), "\n")
	if len(first) != 52 || !strings.HasPrefix(first[0], "Dump of file DUA0:[000000]P.DAT;1 on ") ||
		!strings.HasPrefix(first[1], "File ID") || !strings.HasPrefix(first[2+4*10+1], "Record number 5 ") {
		t.Errorf("the first page (%d lines):\n%s", len(first), pages[1])
	}

	if want := " 61616161 61616161 61616161 61616161 aaaaaaaaaaaaaaaa 000000"; first[5] != want {
		t.Errorf("an 80-column line: %q, want %q", first[5], want)
	}

	second := strings.Split(pages[2], "\n")
	if !strings.HasPrefix(second[0], "Dump of file DUA0:[000000]P.DAT;1 on ") || second[2] != "" ||
		!strings.HasPrefix(second[3], "Record number 6 ") {
		t.Errorf("the second page:\n%s", pages[2])
	}

	if err := d.Dispatch("DUMP/WIDTH=100 P.DAT"); err == nil || !strings.Contains(err.Error(), "IVVALU") {
		t.Errorf("DUMP/WIDTH=100: %v", err)
	}
}
