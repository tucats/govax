package multitest_test

import (
	"os"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// tty211Parts are the parts that TestTty211Oracle runs the probe in,
// each at a govax of its own: the probe's waits are host time (every
// logout waits for the console to go quiet), and the whole of it takes
// a quarter of an hour. Every part runs S00, which makes the accounts.
//
// The last part's three cases wait 200 seconds each for a read's time
// limit, so it runs only when GOVAX_TTY211_LIMITS is set.
var tty211Parts = []struct{ name, cases string }{
	{"output", "S00,O01-O03,I01-I03"},
	{"programs", "S00,W01-R01"},
	{"interrupts", "S00,Y01-Y02"},
	{"dialog", "S00,U01-U99"},
	{"password", "S00,P01-P02"},
	{"changes", "S00,P03-P04,P08"},
	{"limits", "S00,P05-P07"},
}

// TestTty211Oracle holds govax to testdata/tty211, VMS 7.1's answers
// about a terminal (docs/planning/PHASE-211 - deviations round.md,
// subtasks 18 and 18b): Ctrl/O's notices, the bytes of INQUIRE's,
// READ's, and DCL's continuation prompts, a $QIO write after a line
// read, a read that $CANCEL ends, the debugger's prompt for a recalled
// line, a REPLY with control characters, a Ctrl/Y at a command's read,
// the login dialog's keys, and SET PASSWORD's checks, statuses, and
// time limits. The probe logs out and in at the console, so govax is a
// multiuser system.
func TestTty211Oracle(t *testing.T) {
	testproc.Parallel(t)

	for _, part := range tty211Parts {
		t.Run(part.name, func(t *testing.T) {
			if part.name == "limits" && os.Getenv("GOVAX_TTY211_LIMITS") == "" && os.Getenv("GOVAX_PROBE211_CASES") == "" {
				t.Skip("the time limits' cases wait ten minutes: set GOVAX_TTY211_LIMITS to run them")
			}

			if testproc.Isolate(t) {
				return
			}

			probe211{
				name:   "tty211",
				dialog: true,
				skip:   []string{"S00"},
				cases:  part.cases,
				part:   part.name,
			}.run(t)
		})
	}
}
