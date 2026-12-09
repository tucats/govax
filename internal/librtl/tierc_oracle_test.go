package librtl_test

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLib158TierCOracle runs Phase 158's probes of the routines no manual
// describes, testdata/lib158's LIB158X (round 2) and LIB158Y (round 4),
// and holds their output to VMS 7.1's (vax/lib158x-vax.txt,
// lib158y-vax.txt) line for line (docs/planning/PHASE-158, V.23, V.42;
// D.13). LIB158A's PARSE_NCB cases are TestLib158NodeNameOracle's.
//
// The VM_*_P cases' addresses (X41 to X48) are where each system's heap
// happened to be, so their R0 is compared as "R0=<address>". What they
// show of the heaps' layout is held instead to the rule VMS's answers
// gave: a block freed is the next one given (X41 and X44), and
// LIB$VM_MALLOC's blocks are not the _P heap's (X48).
func TestLib158TierCOracle(t *testing.T) {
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

	for _, name := range []string{"l158m.mar", "l158u.mar", "l158v.mar", "lib158x.mar", "lib158y.mar"} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	s.Quietly(
		"MACRO/NOLIST L158U",
		"MACRO/NOLIST L158V",
		"MACRO/NOLIST/OBJECT=LIB158X L158M+LIB158X",
		"LINK/NOMAP LIB158X,L158U",
		"MACRO/NOLIST/OBJECT=LIB158Y L158M+LIB158Y",
		"LINK/NOMAP LIB158Y,L158U,L158V",
	)

	lines := func(out string) []string {
		return strings.Split(strings.TrimRight(out, "\n"), "\n")
	}

	got := lines(s.Run("RUN LIB158X"))
	checkHeaps(t, got)
	compare(t, "LIB158X", maskHeapAddresses(got), maskHeapAddresses(read("vax/lib158x-vax.txt")))

	s.Quietly("R3 := $SYS$SYSDEVICE:[L158]LIB158Y.EXE")

	got = nil
	for n := range 12 {
		got = append(got, lines(s.Run("R3 "+strconv.Itoa(n)))...)
	}

	compare(t, "LIB158Y", got, read("vax/lib158y-vax.txt"))
}

// heapCase matches a VM_*_P case's line (and X48's LIB$VM_MALLOC), its R0
// the block's address.
var heapCase = regexp.MustCompile(`^(X4[1-8] .*) R0=([0-9A-F]{8})( .*)$`)

// maskHeapAddresses returns lines with the heap cases' R0 written as
// "R0=<address>".
func maskHeapAddresses(lines []string) []string {
	out := make([]string, len(lines))

	for i, line := range lines {
		if m := heapCase.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[1], "X42 ") && !strings.HasPrefix(m[1], "X43 ") {
			line = m[1] + " R0=<address>" + m[3]
		}

		out[i] = line
	}

	return out
}

// checkHeaps holds LIB158X's heap addresses to what VMS's showed: X44's
// block is the one X41 got and X42 freed, and X48's, from LIB$VM_MALLOC,
// is none of the _P heap's.
func checkHeaps(t *testing.T, lines []string) {
	t.Helper()

	addr := map[string]string{}

	for _, line := range lines {
		if m := heapCase.FindStringSubmatch(line); m != nil {
			addr[m[1][:3]] = m[2]
		}
	}

	if addr["X41"] == "" || addr["X41"] != addr["X44"] {
		t.Errorf("LIB$VM_MALLOC_P after LIB$VM_FREE_P: X41's block %q, X44's %q; want the same block", addr["X41"], addr["X44"])
	}

	for _, c := range []string{"X41", "X45", "X46", "X47"} {
		if addr["X48"] == addr[c] {
			t.Errorf("LIB$VM_MALLOC's block %s is %s's, from the _P heap", addr["X48"], c)
		}
	}
}
