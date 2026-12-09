package librtl_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestLib158GetquiOracle runs Phase 158's LIB$GETQUI and
// LIB$GET_ACCNAM_BY_CONTEXT probes, testdata/lib158's LIB158Q (round 2),
// LIB158G (round 3), and LIB158H (round 4), and holds their output to
// VMS 7.1's (vax/lib158q-vax.txt, lib158g-vax.txt, lib158h-vax.txt) line
// for line (docs/planning/PHASE-158, V.13 to V.16, V.34, V.41; D.8). The
// queue, its characteristics, and its held job are set up as
// LIB158B.COM, LIB158C.COM, and LIB158R4.COM set them up, the
// characteristics only for LIB158Q and LIB158G. LIB158G and LIB158H run
// one case an image (L158V), as LIB158C.COM's RUNPART ran them.
//
// What can't read the same on two systems is evened out first: the job's
// submission time (H10), and LIB158Q's LIB$GET_HOSTNAME lines (H01 to
// H06), which subtask 5 holds to VMS's (they are left out here).
func TestLib158GetquiOracle(t *testing.T) {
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

	// Each program has a queue database of its own, so that its job is
	// entry 1, as each of VMS's was.
	freshQueues := func(name string) {
		t.Helper()

		s.Console.QueueFile = filepath.Join(t.TempDir(), name)
		s.Console.RTL.System.SetQueueFile(s.Console.QueueFile)
		s.Run("START/QUEUE/MANAGER")
	}

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[L158]", "SET DEFAULT SYS$SYSDEVICE:[L158]")

	for _, name := range []string{"l158m.mar", "l158u.mar", "l158v.mar", "l158w.com", "lib158q.mar", "lib158g.mar", "lib158h.mar"} {
		s.WriteText("[L158]"+strings.ToUpper(name), read(name)...)
	}

	s.Quietly(
		"MACRO/NOLIST L158U",
		"MACRO/NOLIST L158V",
		"MACRO/NOLIST/OBJECT=LIB158Q L158M+LIB158Q",
		"LINK/NOMAP LIB158Q,L158U",
		"MACRO/NOLIST/OBJECT=LIB158G L158M+LIB158G",
		"LINK/NOMAP LIB158G,L158U,L158V",
		"MACRO/NOLIST/OBJECT=LIB158H L158M+LIB158H",
		"LINK/NOMAP LIB158H,L158U,L158V",
	)

	setUp := func(characteristics bool) {
		t.Helper()

		qualifiers := ""
		if characteristics {
			s.Quietly("DEFINE/CHARACTERISTIC L158_C1 23", "DEFINE/CHARACTERISTIC L158_C2 42")
			qualifiers = "/CHARACTERISTICS=(L158_C1,L158_C2)"
		}

		s.Quietly("INITIALIZE/QUEUE/BATCH/JOB_LIMIT=3/BASE_PRIORITY=3" + qualifiers + " L158$BATCH")

		if out := s.Run(`SUBMIT/QUEUE=L158$BATCH/HOLD/AFTER="1-JAN-2030 10:00"/NAME=L158JOB L158W`); !strings.Contains(out, "L158JOB") {
			t.Fatalf("SUBMIT: %s", out)
		}
	}

	takeDown := func(characteristics bool) {
		t.Helper()

		s.Quietly("DELETE/QUEUE L158$BATCH")

		if characteristics {
			s.Quietly("DELETE/CHARACTERISTIC L158_C1", "DELETE/CHARACTERISTIC L158_C2")
		}
	}

	lines := func(out string) []string {
		return strings.Split(strings.TrimRight(out, "\n"), "\n")
	}

	// runParts runs program's cases one to an image, from 0 (the header)
	// until the image says there are no more (^X10001233), as RUNPART did.
	runParts := func(program string) []string {
		t.Helper()

		s.Quietly("R3 := $SYS$SYSDEVICE:[L158]" + program + ".EXE")

		var got []string

		for n := 0; n < 100; n++ {
			out := s.Run("R3 " + strconv.Itoa(n))
			if status := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL", $STATUS)`)); status == "10001233" {
				break
			} else if status != "00000001" && status != "10000001" {
				t.Errorf("%s case %d: $STATUS %s", program, n, status)
			}

			if out != "" {
				got = append(got, lines(out)...)
			}
		}

		return got
	}

	// LIB158Q (round 2): the whole program in one image. Its
	// LIB$GET_HOSTNAME lines are subtask 5's.
	hostname := func(list []string) []string {
		var kept []string

		skip := false

		for _, line := range list {
			switch {
			case regexp.MustCompile(`^H0[1-6] GET_HOSTNAME`).MatchString(line):
				skip = true

				continue
			case skip && strings.HasPrefix(line, "  "):
				continue
			}

			skip = false

			kept = append(kept, line)
		}

		return kept
	}

	freshQueues("q.json")
	setUp(true)
	compare(t, "LIB158Q", hostname(lines(s.Run("RUN LIB158Q"))), hostname(read("vax/lib158q-vax.txt")))
	takeDown(true)

	// LIB158G (round 3).
	freshQueues("g.json")
	setUp(true)
	compare(t, "LIB158G", runParts("LIB158G"), read("vax/lib158g-vax.txt"))
	takeDown(true)

	// LIB158H (round 4): the queue without characteristics. Its job's
	// submission time is the run's.
	freshQueues("h.json")
	setUp(false)

	submitted := regexp.MustCompile(`^(  value=)[0-9A-F]{8} [0-9A-F]{8}( 55555555 55555555 len=0017 str=).*$`)
	mask := func(list []string) []string {
		for i := range list {
			if i > 0 && strings.HasPrefix(list[i-1], "H10 ") {
				list[i] = submitted.ReplaceAllString(list[i], "${1}######## ########${2}(the time)")
			}
		}

		return list
	}

	compare(t, "LIB158H", mask(runParts("LIB158H")), mask(read("vax/lib158h-vax.txt")))
	takeDown(false)
}
