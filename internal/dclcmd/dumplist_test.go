package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestDumpListAndWildcards: DUMP takes a list of file specifications,
// and each may have wildcards (DCL Dictionary, DUMP: "DUMP filespec
// [,...]", "the file specification can contain the asterisk (*) and the
// percent sign (%) wildcard characters"). Each file is dumped in turn
// under its own heading; an element takes the directory that the one
// before it named; /OUTPUT's one file holds them all.
func TestDumpListAndWildcards(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[D211]")
	s.WriteText("[D211]A1.TXT", "alpha")
	s.WriteText("[D211]A2.TXT", "beta")
	s.WriteText("[D211]B.DAT", "gamma")

	headings := func(text string) []string {
		var names []string

		for _, line := range strings.Split(text, "\n") {
			if rest, ok := strings.CutPrefix(line, "Dump of file "); ok {
				name, _, _ := strings.Cut(rest, " on ")
				names = append(names, name[strings.Index(name, "]")+1:])
			}
		}

		return names
	}

	same := func(what string, got []string, want ...string) {
		t.Helper()

		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: dumped %v, want %v", what, got, want)
		}
	}

	same("a wildcard", headings(s.Run("DUMP/WIDTH=80 SYS$SYSDEVICE:[D211]A*.TXT")), "A1.TXT;1", "A2.TXT;1")
	same("a percent sign", headings(s.Run("DUMP/WIDTH=80 SYS$SYSDEVICE:[D211]A%.TXT")), "A1.TXT;1", "A2.TXT;1")
	same("a list", headings(s.Run("DUMP/WIDTH=80 SYS$SYSDEVICE:[D211]B.DAT,A2.TXT")), "B.DAT;1", "A2.TXT;1")
	same("a list with a wildcard", headings(s.Run("DUMP/WIDTH=80 SYS$SYSDEVICE:[D211]B.DAT,A*.TXT")),
		"B.DAT;1", "A1.TXT;1", "A2.TXT;1")

	// A wildcard that finds nothing is the file not found; an element
	// that isn't there is told of and the list goes on.
	if got := s.Run("DUMP SYS$SYSDEVICE:[D211]Z*.TXT"); !strings.Contains(got, "%DUMP-E-OPENIN, error opening ") ||
		!strings.Contains(got, "-RMS-E-FNF, file not found") {
		t.Errorf("a wildcard that finds nothing:\n%s", got)
	}

	got := s.Run("DUMP/WIDTH=80 SYS$SYSDEVICE:[D211]NONE.TXT,B.DAT")
	if !strings.Contains(got, "%DUMP-E-OPENIN, error opening ") || !strings.Contains(got, "NONE.TXT;") {
		t.Errorf("a list whose first file isn't there: no message in\n%s", got)
	}

	same("a list whose first file isn't there", headings(got), "B.DAT;1")

	// /OUTPUT: one file for every dump, named for the first file.
	if got := s.Run("DUMP/OUTPUT=SYS$SYSDEVICE:[D211] SYS$SYSDEVICE:[D211]A*.TXT,B.DAT"); strings.TrimSpace(got) != "" {
		t.Errorf("DUMP/OUTPUT wrote to the terminal:\n%s", got)
	}

	same("/OUTPUT's file", headings(s.Run("TYPE SYS$SYSDEVICE:[D211]A1.DMP")), "A1.TXT;1", "A2.TXT;1", "B.DAT;1")
}
