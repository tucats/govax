package librtl_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLib158NodeNameOracle runs Phase 158's node name probes,
// testdata/lib158's LIB158N (round 2) and LIB158A's cases 0 to 2 (round
// 3: the names with quotation marks, and $GETMSG's text of
// IPC-E-BCKTRNSFAIL) and 3 to 8 (LIB$PARSE_NCB), and holds their output
// to VMS 7.1's (vax/lib158n-vax.txt, lib158a-vax.txt) line for line
// (docs/planning/PHASE-158, V.15, V.24, V.35, V.36; D.9, D.13). The node
// is named SIMVAX, as the probe's VAX was, so that the names the
// programs hold, SIMVAX among them, mean what they meant there; and like
// it, it has no TCP/IP name (System.HostName empty), which LIB158N asks
// LIB$GET_HOSTNAME for.
func TestLib158NodeNameOracle(t *testing.T) {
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
	s.Console.RTL.System.NodeName = "SIMVAX"
	s.Console.RTL.System.HostName = ""
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[L158]", "SET DEFAULT SYS$SYSDEVICE:[L158]")

	for _, name := range []string{"l158m.mar", "l158u.mar", "l158v.mar", "lib158n.mar", "lib158a.mar"} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	s.Quietly(
		"MACRO/NOLIST L158U",
		"MACRO/NOLIST L158V",
		"MACRO/NOLIST/OBJECT=LIB158N L158M+LIB158N",
		"LINK/NOMAP LIB158N,L158U",
		"MACRO/NOLIST/OBJECT=LIB158A L158M+LIB158A",
		"LINK/NOMAP LIB158A,L158U,L158V",
	)

	lines := func(out string) []string {
		return strings.Split(strings.TrimRight(out, "\n"), "\n")
	}

	compare(t, "LIB158N", lines(s.Run("RUN LIB158N")), read("vax/lib158n-vax.txt"))

	// LIB158A's cases 0 (the header) to 8, one to an image, as
	// LIB158C.COM's RUNPART ran them. A05's (case 7's) item list holds
	// a line feed (SIMVAX's item is 10 bytes long), which splits its
	// line on both sides alike.
	s.Quietly("R3 := $SYS$SYSDEVICE:[L158]LIB158A.EXE")

	var got []string

	for n := range 9 {
		got = append(got, lines(s.Run("R3 "+strconv.Itoa(n)))...)
	}

	compare(t, "LIB158A", got, read("vax/lib158a-vax.txt"))
}
