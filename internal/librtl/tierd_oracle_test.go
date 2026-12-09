package librtl_test

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLib158TierDOracle runs Phase 158's probes of the other facilities'
// LIBRTL entries, OTS$DIV_PK_LONG, OTS$DIV_PK_SHORT, CVT$FTOF, and
// FOR$CNV_OUT_x: testdata/lib158's LIB158P (round 2), LIB158O (round 3),
// and LIB158K (round 4). It holds their output to VMS 7.1's
// (vax/lib158p-vax.txt, lib158o-vax.txt, lib158k-vax.txt) line for line
// (docs/planning/PHASE-158, V.19, V.30 to V.33, V.39, V.40; D.12, D.16,
// D.17).
//
// OTS$DIV_PK_SHORT never returned on VMS for a precision-data other than
// 0, so those cases aren't compared: LIB158P's output ends at P12, the
// first (govax's run is cut there too), and LIB158O's and LIB158K's,
// which ran one case to an image, are run without them and their
// watchdog's "** timed out" lines taken out of VMS's. govax answers them
// with the quotient the manual defines (D.12), which is checked instead.
//
// LIB158K's "cpu=" lines, the CPU time a DIV_PK_SHORT case took in 10 ms
// units, are held only to being there: VMS 7.1's was 0, too quick to
// measure, while the test's govax counts each instruction as a
// millisecond of CPU time (QUANTUM 1), so the ~110 the case and its
// printing take show.
func TestLib158TierDOracle(t *testing.T) {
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

	for _, name := range []string{"l158m.mar", "l158u.mar", "l158v.mar", "lib158p.mar", "lib158o.mar", "lib158k.mar"} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	s.Quietly(
		"MACRO/NOLIST L158U",
		"MACRO/NOLIST L158V",
		"MACRO/NOLIST/OBJECT=LIB158P L158M+LIB158P",
		"LINK/NOMAP LIB158P,L158U",
		"MACRO/NOLIST/OBJECT=LIB158O L158M+LIB158O",
		"LINK/NOMAP LIB158O,L158U,L158V",
		"MACRO/NOLIST/OBJECT=LIB158K L158M+LIB158K",
		"LINK/NOMAP LIB158K,L158U,L158V",
	)

	lines := func(out string) []string {
		return strings.Split(strings.TrimRight(out, "\n"), "\n")
	}

	want := read("vax/lib158p-vax.txt")
	got := lines(s.Run("RUN LIB158P"))

	if len(got) > len(want) {
		got = got[:len(want)]
	}

	compare(t, "LIB158P", got, want)

	// runParts runs program's cases 0 to last, one to an image, but for
	// those in skip, and returns their lines, and each skipped case's.
	runParts := func(program string, last int, skip []int) (got []string, skipped map[int][]string) {
		s.Quietly("R3 := $SYS$SYSDEVICE:[L158]" + program + ".EXE")

		skipped = map[int][]string{}

		for n := 0; n <= last; n++ {
			out := lines(s.Run("R3 " + strconv.Itoa(n)))
			if slices.Contains(skip, n) {
				skipped[n] = out
			} else {
				got = append(got, out...)
			}
		}

		return got, skipped
	}

	withoutTimeouts := func(lines []string) []string {
		return slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "  ** timed out") })
	}

	// LIB158O: P12, P13, P14, P17, and P25 (cases 9, 10, 11, 13, 15).
	got, skipped := runParts("LIB158O", 56, []int{9, 10, 11, 13, 15})
	compare(t, "LIB158O", got, withoutTimeouts(read("vax/lib158o-vax.txt")))

	checkQuotient(t, skipped[9], "P12", "01428571 42857142 85714285 7142857C")
	checkQuotient(t, skipped[15], "P25", "00000142 857C")

	// LIB158K: S02 to S08, S10, and S11 (cases 27 to 33, 35, and 36).
	got, skipped = runParts("LIB158K", 36, []int{27, 28, 29, 30, 31, 32, 33, 35, 36})
	compare(t, "LIB158K", maskCPU(got), maskCPU(withoutTimeouts(read("vax/lib158k-vax.txt"))))

	checkQuotient(t, skipped[27], "S02", "00000000 001C")
	checkQuotient(t, skipped[33], "S08", "00000033 333C")
	checkQuotient(t, skipped[36], "S11", "00000142 857C")
}

// cpuLine matches LIB158K's CPU time lines.
var cpuLine = regexp.MustCompile(`^  cpu=[0-9]+$`)

// maskCPU returns lines with each CPU time line's number masked.
func maskCPU(lines []string) []string {
	out := slices.Clone(lines)

	for i, line := range out {
		if cpuLine.MatchString(line) {
			out[i] = "  cpu=<n>"
		}
	}

	return out
}

// checkQuotient holds a skipped DIV_PK_SHORT case's output to the
// quotient the manual defines: its line with R0 0 and no signal, then its
// quotient line starting with want.
func checkQuotient(t *testing.T, out []string, label, want string) {
	t.Helper()

	if len(out) < 2 || !strings.HasPrefix(out[0], label+" ") || !strings.Contains(out[0], " R0=00000000 sig=0 ") ||
		!strings.HasPrefix(out[1], "  quotient "+want) {
		t.Errorf("%s: got %q, want R0 0 and a quotient starting %q", label, out, want)
	}
}
