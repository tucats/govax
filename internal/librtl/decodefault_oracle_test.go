package librtl_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLib158FaultOracle runs Phase 158's probes of LIB$SIM_TRAP and
// LIB$DECODE_FAULT, testdata/lib158's LIB158D (round 2) and LIB158E (round
// 3), and holds their output to VMS 7.1's (vax/lib158d-vax.txt,
// lib158e-vax.txt) line for line (docs/planning/PHASE-158, V.17, V.18, V.25
// to V.29; D.11 and D.15).
//
// LIB158D's SIM_TRAP cases are held to VMS's output; its DECODE_FAULT
// cases, which pass the action routine as round 2 did, crashed VMS at the
// first, so its output ends there and they aren't compared. LIB158E's
// cases run one to an image, as LIB158C.COM's RUNPART ran them: the header
// (case 0), D01 by a ZEM descriptor (101) and a BPV descriptor (201), D02
// to D24 by a ZEM descriptor, and T09 (case 25). Three of them crashed
// VMS, and aren't run: D01 with the routine's entry mask for its
// descriptor (case 1), D20 (an access code of 7), and D24 (the signal
// procedure's arguments in the wrong order). Their output, VMS's crash
// reports and RUNPART's "** case n" lines, is taken out of VMS's.
func TestLib158FaultOracle(t *testing.T) {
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

	for _, name := range []string{"l158m.mar", "l158u.mar", "l158v.mar", "lib158d.mar", "lib158e.mar"} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	s.Quietly(
		"MACRO/NOLIST L158U",
		"MACRO/NOLIST L158V",
		"MACRO/NOLIST/OBJECT=LIB158D L158M+LIB158D",
		"LINK/NOMAP LIB158D,L158U",
		"MACRO/NOLIST/OBJECT=LIB158E L158M+LIB158E",
		"LINK/NOMAP LIB158E,L158U,L158V",
	)

	lines := func(out string) []string {
		return strings.Split(strings.TrimRight(out, "\n"), "\n")
	}

	want := read("vax/lib158d-vax.txt")
	got := lines(s.Run("RUN LIB158D"))

	if len(got) > len(want) {
		got = got[:len(want)]
	}

	compare(t, "LIB158D", got, want)

	s.Quietly("R3 := $SYS$SYSDEVICE:[L158]LIB158E.EXE")

	cases := []int{0, 101, 201}
	for n := 2; n <= 24; n++ {
		if n != 20 && n != 24 {
			cases = append(cases, 100+n)
		}
	}

	cases = append(cases, 25)
	got = nil

	for _, n := range cases {
		got = append(got, lines(s.Run("R3 "+strconv.Itoa(n)))...)
	}

	compare(t, "LIB158E", got, withoutCrashes(read("vax/lib158e-vax.txt")))

	// govax's own answers where VMS crashed (D.15): the routine's entry
	// mask taken for a descriptor leads to an access violation, as VMS's
	// crash began; a bad access code is LIB$_INVARG, returned; and so is
	// a context the signal procedure doesn't know.
	for n, line := range map[int]string{
		1:   "R0=0000000C",
		120: "  LIB$DECODE_FAULT returned 00158234",
		124: "  the signal procedure returned 00158234",
	} {
		if out := s.Run("R3 " + strconv.Itoa(n)); !strings.Contains(out, line) {
			t.Errorf("LIB158E case %d: want %q in:\n%s", n, line, out)
		}
	}
}

// withoutCrashes takes out of a RUNPART log each case that crashed: the
// lines from its start, the crash report's first line or the action
// routine's first, back from RUNPART's "** case n" line, to that line.
func withoutCrashes(lines []string) []string {
	var out []string

	for _, line := range lines {
		if !strings.HasPrefix(line, "  ** case ") {
			out = append(out, line)

			continue
		}

		for i := len(out) - 1; i >= 0; i-- {
			if strings.HasPrefix(out[i], "%SYSTEM-F-ACCVIO") || strings.HasPrefix(out[i], "  the action routine reached") {
				out = out[:i]

				break
			}
		}
	}

	return out
}
