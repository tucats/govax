package multitest_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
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
				name:        "tty211",
				dialog:      true,
				skip:        []string{"S00"},
				cases:       part.cases,
				part:        part.name,
				hostClock:   part.name == "programs",
				whole:       tty211Whole,
				normalize:   tty211Normalize,
				differences: tty211Differences,
			}.run(t)
		})
	}
}

// tty211Whole says which cases are compared whole: the login dialog's,
// which type keys at its prompts and no commands.
func tty211Whole(id string) bool {
	return strings.HasPrefix(id, "U") && id != "U99"
}

// tty211Differences are the cases whose output differs from VMS's, with
// the reason for each.
var tty211Differences = map[string]string{}

var (
	// tty211LoggedOut is LOGOUT's line, whose time is the run's.
	tty211LoggedOut = regexp.MustCompile(`logged out at .*$`)

	// tty211Reply is the time of day on REPLY's line.
	tty211Reply = regexp.MustCompile(`(Reply received on \S+ from user \S+ at \S+) +\d\d:\d\d:\d\d$`)

	// tty211Time is a time as F$TIME writes it.
	tty211Time = regexp.MustCompile(`^\d?\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d$`)

	// tty211Line is one of the lines that T211O.COM writes, a second
	// apart: which of them a Ctrl/O lets through is the run's timing.
	tty211Line = regexp.MustCompile(`^t211o line \d\d$`)

	// tty211Node is the node's name, in a device's name and on REPLY's
	// line.
	tty211Node = regexp.MustCompile(`SIMVAX|GOVAX`)
)

// tty211Welcome are the marks of the lines that a login writes before
// DCL's first prompt, which are each system's own: VMS's license
// notice, its welcome and last logins, and govax's welcome.
var tty211Welcome = []string{
	"%LICENSE-I-NOLICENSE", "%LOGIN-S-LOGOPRCON", "Welcome to OpenVMS", "Welcome to GOVAX",
	"Last interactive login", "Last non-interactive login",
}

// tty211Normalize takes from a step's lines what differs for a reason
// that isn't the probe's question: a login's welcome lines (and the
// cursor's return after VMS's SYLOGIN asks the terminal its size, which
// govax's doesn't), the times, the node's name, the debugger's banner,
// and which of T211O.COM's lines a Ctrl/O let through.
func tty211Normalize(id string, lines []string) []string {
	welcomed := slices.ContainsFunc(lines, func(line string) bool {
		return slices.ContainsFunc(tty211Welcome, func(mark string) bool { return strings.Contains(line, mark) })
	})

	// U08 is compared whole as far as its password's prompt: what
	// follows is a login, which the other cases compare.
	if id == "U08" {
		if i := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "\rPassword:") }); i >= 0 {
			lines = lines[:i+1]
		}
	}

	var out []string

	for _, line := range lines {
		if slices.ContainsFunc(tty211Welcome, func(mark string) bool { return strings.Contains(line, mark) }) {
			continue
		}

		if welcomed && strings.TrimSpace(line) == "\x1b8" {
			continue
		}

		if strings.HasPrefix(id, "O") && tty211Line.MatchString(line) {
			continue
		}

		// Y02 shows $STATUS after a Ctrl/Y or Ctrl/C at SET PASSWORD,
		// which leaves it as the login did. VMS's login left the status
		// of a SET command in the system's login procedure, and govax's
		// leaves a plain success.
		if id == "Y02" && (strings.Contains(line, `$STATUS == "%X007780DB"`) || strings.Contains(line, `$STATUS == "%X00000001"`)) {
			line = "  $STATUS as the login left it"
		}

		if strings.Contains(line, "OpenVMS VAX DEBUG Version") || strings.TrimSpace(line) == "GOVAX DEBUG" {
			line = "DEBUG"
		}

		line = tty211LoggedOut.ReplaceAllString(line, "logged out at TIME")
		line = tty211Node.ReplaceAllString(line, "NODE")
		line = tty211Reply.ReplaceAllString(line, "$1 TIME")
		line = tty211Time.ReplaceAllString(line, "TIME")

		out = append(out, line)
	}

	return out
}
