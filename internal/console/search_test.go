package console

import (
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestSearchCommand: SEARCH through the grammar: one file without a
// heading, a list with them, /MATCH and /EXACT, /OUTPUT, the file
// selection qualifiers, and its messages: NOMATCHES (and $STATUS
// %X08D78053, no failure), NOFILE for nothing selected (VMS 7.1's,
// testdata/sel139's E02), and a file not found.
func TestSearchCommand(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[S]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	for name, lines := range map[string][]string{
		"A.TXT": {"one apple", "two pear", "three Apple pie"},
		"B.TXT": {"a pear and an apple"},
	} {
		var records [][]byte
		for _, l := range lines {
			records = append(records, []byte(l))
		}

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, records); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) string {
		t.Helper()
		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		return buf.String()
	}

	heading := "******************************\n"

	steps := []struct{ line, want string }{
		{"SEARCH DUA0:[S]A.TXT APPLE", "one apple\nthree Apple pie\n"},
		{"SEARCH DUA0:[S]A.TXT,B.TXT PEAR", heading + "DUA0:[S]A.TXT;1\ntwo pear\n" + heading + "DUA0:[S]B.TXT;1\na pear and an apple\n"},
		{"SEARCH DUA0:[S]*.TXT APPLE,PEAR/MATCH=AND", heading + "DUA0:[S]B.TXT;1\na pear and an apple\n"},
		{`SEARCH DUA0:[S]A.TXT "Apple"/EXACT`, "three Apple pie\n"},
		{"SEARCH DUA0:[S]*.TXT APPLE/EXCLUDE=A.TXT/NOHEADING", "a pear and an apple\n"},
		{"SEARCH DUA0:[S]*.TXT PLUM", "%SEARCH-I-NOMATCHES, no strings matched\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X08D78053\"\n"},
		{"SEARCH DUA0:[S]*.TXT APPLE/BEFORE=YESTERDAY", "%SEARCH-E-NOFILE, no file found\n"},
		{"SEARCH DUA0:[S]NONE.TXT APPLE", "%SEARCH-W-OPENIN, error opening DUA0:[S]NONE.TXT; as input\n-RMS-E-FNF, file not found\n%SEARCH-E-NOFILE, no file found\n"},
		{"SEARCH/OUTPUT=DUA0:[S]FOUND DUA0:[S]A.TXT PEAR", ""},
		{"TYPE DUA0:[S]FOUND.LIS", "two pear\n"},
	}

	for _, tc := range steps {
		if got := run(tc.line); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}

// TestAppendCommand: APPEND through the grammar: a list onto a file, its
// /LOG lines, the selection, /NEW_VERSION (an output made only when a
// file is appended), an output that isn't there, and an input not found.
func TestAppendCommand(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	if _, err := c.ContainerSession.CreateDirectory("DUA0:[S]", rms.CreateDirectoryOptions{}); err != nil {
		t.Fatal(err)
	}

	for name, lines := range map[string][]string{"A.TXT": {"in a"}, "B.TXT": {"in b", "more b"}, "ALL.OUT": {"all"}} {
		var records [][]byte
		for _, l := range lines {
			records = append(records, []byte(l))
		}

		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, records); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) string {
		t.Helper()
		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		return buf.String()
	}

	steps := []struct{ line, want string }{
		{"APPEND/LOG DUA0:[S]A.TXT,B.TXT DUA0:[S]ALL.OUT",
			"%APPEND-S-APPENDED, DUA0:[S]A.TXT;1 appended to DUA0:[S]ALL.OUT;1 (1 record)\n" +
				"%APPEND-S-APPENDED, DUA0:[S]B.TXT;1 appended to DUA0:[S]ALL.OUT;1 (2 records)\n"},
		{"TYPE DUA0:[S]ALL.OUT", "all\nin a\nin b\nmore b\n"},
		{"APPEND DUA0:[S]*.TXT DUA0:[S]ALL.OUT/EXCLUDE=A.TXT", ""},
		{"TYPE DUA0:[S]ALL.OUT", "all\nin a\nin b\nmore b\nin b\nmore b\n"},
		{"APPEND DUA0:[S]*.TXT DUA0:[S]NEW.OUT", "%APPEND-E-OPENOUT, error opening DUA0:[S]NEW.OUT; as output\n-RMS-E-FNF, file not found\n"},
		{"APPEND/NEW_VERSION DUA0:[S]*.TXT DUA0:[S]NEW.OUT/BEFORE=YESTERDAY", ""},
		{"DIRECTORY DUA0:[S]NEW.OUT", "%DIRECT-W-NOFILES, no files found\n"},
		{"APPEND/NEW_VERSION DUA0:[S]A.TXT DUA0:[S]NEW.OUT", ""},
		{"TYPE DUA0:[S]NEW.OUT", "in a\n"},
		// An input not there ends the command, the rest NOTCOPIED (VMS 7.1,
		// testdata/sel139's A05).
		{"APPEND DUA0:[S]NOPE.TXT,A.TXT DUA0:[S]ALL.OUT", "%APPEND-E-OPENIN, error opening DUA0:[S]NOPE.TXT; as input\n-RMS-E-FNF, file not found\n" +
			"%APPEND-W-NOTCOPIED, DUA0:[S]A.TXT; not copied\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X1071109A\"\n"},
		// /NEW_VERSION makes the output from the first file, as VMS 7.1's
		// did (A02).
		{"APPEND/NEW_VERSION/LOG DUA0:[S]B.TXT,A.TXT DUA0:[S]MADE.OUT", "%APPEND-I-CREATED, DUA0:[S]MADE.OUT;1 created\n" +
			"%APPEND-S-COPIED, DUA0:[S]B.TXT;1 copied to DUA0:[S]MADE.OUT;1 (1 block)\n" +
			"%APPEND-S-APPENDED, DUA0:[S]A.TXT;1 appended to DUA0:[S]MADE.OUT;1 (1 record)\n"},
		{"TYPE DUA0:[S]MADE.OUT", "in b\nmore b\nin a\n"},
	}

	for _, tc := range steps {
		if got := run(tc.line); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}

// TestCopyConcatenation: COPY of several inputs to an output naming one
// file, as VMS 7.1's (docs/planning/PHASE-139 - file selection
// qualifiers.md, C.1): a list and A+B joined into one file, the output at
// the first input's version; /NOCONCATENATE an output each, HIGHVER below
// a higher version and OPENOUT, FEX, and NOTCOPIED at one there; every
// version to *.* with HIGHVER; a + input not there OPENIN.
func TestCopyConcatenation(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	for _, dir := range []string{"DUA0:[S]", "DUA0:[C]"} {
		if _, err := c.ContainerSession.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"A.TXT", "B.TXT", "V.TXT", "V.TXT"} {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[S]" + name}, rms.TextRecords, [][]byte{[]byte("in " + name)}); err != nil {
			t.Fatal(err)
		}
	}

	run := func(line string) string {
		t.Helper()
		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			buf.WriteString("%" + err.Error() + "\n")
		}

		return buf.String()
	}

	clear := "DELETE DUA0:[C]*.*;*"

	steps := []struct{ line, want string }{
		{"COPY/LOG DUA0:[S]A.TXT;1,B.TXT;1 DUA0:[C]ONE.OUT",
			"%COPY-S-COPIED, DUA0:[S]A.TXT;1 copied to DUA0:[C]ONE.OUT;1 (1 block)\n" +
				"%COPY-S-APPENDED, DUA0:[S]B.TXT;1 appended to DUA0:[C]ONE.OUT;1 (1 record)\n"},
		{"TYPE DUA0:[C]ONE.OUT", "in A.TXT\nin B.TXT\n"},
		{clear, ""},
		{"COPY DUA0:[S]A.TXT;1+B.TXT;1 DUA0:[C]ONE.OUT", ""},
		{"TYPE DUA0:[C]ONE.OUT", "in A.TXT\nin B.TXT\n"},
		{clear, ""},
		{"COPY/LOG DUA0:[S]V.TXT;* DUA0:[C]ONE.OUT",
			"%COPY-S-COPIED, DUA0:[S]V.TXT;2 copied to DUA0:[C]ONE.OUT;2 (1 block)\n" +
				"%COPY-S-APPENDED, DUA0:[S]V.TXT;1 appended to DUA0:[C]ONE.OUT;2 (1 record)\n"},
		{clear, ""},
		{"COPY/NOCONCATENATE/LOG DUA0:[S]*.TXT;* DUA0:[C]ONE.OUT",
			"%COPY-S-COPIED, DUA0:[S]A.TXT;1 copied to DUA0:[C]ONE.OUT;1 (1 block)\n" +
				"%COPY-E-OPENOUT, error opening DUA0:[C]ONE.OUT;1 as output\n-RMS-E-FEX, file already exists, not superseded\n" +
				"%COPY-W-NOTCOPIED, DUA0:[S]B.TXT;1 not copied\n" +
				"%COPY-S-COPIED, DUA0:[S]V.TXT;2 copied to DUA0:[C]ONE.OUT;2 (1 block)\n" +
				"%COPY-E-OPENOUT, error opening DUA0:[C]ONE.OUT;1 as output\n-RMS-E-FEX, file already exists, not superseded\n" +
				"%COPY-W-NOTCOPIED, DUA0:[S]V.TXT;1 not copied\n" +
				"%COPY-S-NEWFILES, 2 files created\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X106710A2\"\n"},
		{clear, ""},
		{"COPY/LOG DUA0:[S]V.TXT;* DUA0:[C]*.*",
			"%COPY-S-COPIED, DUA0:[S]V.TXT;2 copied to DUA0:[C]V.TXT;2 (1 block)\n" +
				"%COPY-W-HIGHVER, higher version of DUA0:[C]V.TXT;1 already exists\n" +
				"%COPY-S-COPIED, DUA0:[S]V.TXT;1 copied to DUA0:[C]V.TXT;1 (1 block)\n" +
				"%COPY-S-NEWFILES, 2 files created\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X10671148\"\n"},
		{clear, ""},
		{"COPY DUA0:[S]A.TXT;1+NONE.TXT DUA0:[C]ONE.OUT",
			"%COPY-E-OPENIN, error opening DUA0:[S]NONE.TXT; as input\n-RMS-E-FNF, file not found\n"},
		{"SHOW SYMBOL $STATUS", "  $STATUS == \"%X1067109A\"\n"},
	}

	for _, tc := range steps {
		if got := run(tc.line); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}
