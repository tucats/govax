package librtl_test

import (
	"os"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLib158TreesOracle runs Phase 158's round 2 tree probe,
// testdata/lib158's LIB158T, and holds its output to VMS 7.1's
// (vax/lib158t-vax.txt) line for line: LIB$INSERT_TREE's shapes after
// each run of inserts, its duplicates and errors, LIB$LOOKUP_TREE, and
// LIB$TRAVERSE_TREE (docs/planning/PHASE-158, V.12 and D.7). The program
// is built as LIB158B.COM built it: MACRO L158M+LIB158T, linked with
// L158U.
func TestLib158TreesOracle(t *testing.T) {
	t.Parallel()

	read := func(name string) []string {
		t.Helper()

		data, err := os.ReadFile(consoletest.RepoPath(t, "testdata", "lib158", name))
		if err != nil {
			t.Fatal(err)
		}

		return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	}

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[L158]", "SET DEFAULT SYS$SYSDEVICE:[L158]")

	for _, name := range []string{"l158m.mar", "lib158t.mar", "l158u.mar"} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	for _, command := range []string{
		"MACRO/NOLIST/OBJECT=LIB158T L158M+LIB158T",
		"MACRO/NOLIST L158U",
		"LINK/NOMAP LIB158T,L158U",
	} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s:\n%s", command, out)
		}
	}

	got := strings.Split(strings.TrimRight(s.Run("RUN LIB158T"), "\n"), "\n")
	want := read("vax/lib158t-vax.txt")

	for i := range max(len(got), len(want)) {
		var g, w string
		if i < len(got) {
			g = got[i]
		}

		if i < len(want) {
			w = want[i]
		}

		if g != w {
			t.Errorf("line %d:\n\tgot  %q\n\twant %q", i+1, g, w)
		}
	}
}
