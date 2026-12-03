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
		{"SEARCH DUA0:[S]NONE.TXT APPLE", "%SEARCH-W-SEARCHFAIL, error searching for DUA0:[S]NONE.TXT;\n-RMS-E-FNF, file not found\n"},
		{"SEARCH/OUTPUT=DUA0:[S]FOUND DUA0:[S]A.TXT PEAR", ""},
		{"TYPE DUA0:[S]FOUND.LIS", "two pear\n"},
	}

	for _, tc := range steps {
		if got := run(tc.line); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}
