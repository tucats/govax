package console

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestSetDirectory: SET DIRECTORY through the grammar: /VERSION_LIMIT on
// one directory, on [A...] (the directory and those below), and as new
// files take it; /OWNER_UIC on [A.*] with /EXCLUDE; nothing selected,
// which says nothing; a directory not found, SET's SYNTAX over RMS$_DNF.
func TestSetDirectory(t *testing.T) {
	t.Parallel()

	c, buf := newTestConsole(t)
	d := NewDispatcher(c, loadEvaxGrammar(t))
	mountFreshContainer(t, c, "DUA0")

	for _, dir := range []string{"DUA0:[A.B]", "DUA0:[A.C]"} {
		if _, err := c.ContainerSession.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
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
		{"SET DIRECTORY/VERSION_LIMIT=2/LOG DUA0:[A.B]", "%SET-I-MODIFIED, DUA0:[A.B] modified\n"},
		{"SET DIRECTORY/VERSION_LIMIT=5/LOG DUA0:[A...]", "%SET-I-MODIFIED, DUA0:[A] modified\n%SET-I-MODIFIED, DUA0:[A.B] modified\n%SET-I-MODIFIED, DUA0:[A.C] modified\n"},
		{"SET DIRECTORY/VERSION_LIMIT=2 DUA0:[A.B]", ""},
		{"SET DIRECTORY/OWNER_UIC=[200,1]/LOG DUA0:[A.*]/EXCLUDE=C.DIR", "%SET-I-MODIFIED, DUA0:[A.B] modified\n"},
		{"DIRECTORY/NOHEADING/NOTRAILING/OWNER DUA0:[A]", ""},
		{"SET DIRECTORY/VERSION_LIMIT=1/LOG DUA0:[A.*]/BEFORE=YESTERDAY", ""},
		// VMS 7.1's (testdata/sel139's G03).
		{"SET DIRECTORY/LOG DUA0:[A.NONE]", "%SET-F-SYNTAX, error parsing 'DUA0:[A.NONE]'\n-RMS-E-DNF, directory not found\n"},
	}

	for _, tc := range steps {
		got := run(tc.line)

		if strings.HasPrefix(tc.line, "DIRECTORY") {
			if !strings.Contains(got, "B.DIR;1") || !strings.Contains(got, "[200,1]") || strings.Count(got, "[200,1]") != 1 {
				t.Errorf("%s: %q, want B.DIR alone owned by [200,1]", tc.line, got)
			}

			continue
		}

		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}

	// New files in [A.B] keep two versions.
	for range 3 {
		if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:[A.B]X.TXT"}, rms.TextRecords, [][]byte{[]byte("x")}); err != nil {
			t.Fatal(err)
		}
	}

	if got := run("DIRECTORY/NOHEADING/NOTRAILING DUA0:[A.B]"); got != "DUA0:[A.B]X.TXT;3\nDUA0:[A.B]X.TXT;2\n" {
		t.Errorf("[A.B] after three versions: %q", got)
	}
}
