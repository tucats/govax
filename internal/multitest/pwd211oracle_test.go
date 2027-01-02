package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// pwd211Parts are the parts that TestPwd211Oracle runs the probe in,
// each at a govax of its own, since the probe's waits are host time.
// Every part runs S00, which makes the accounts.
var pwd211Parts = []struct{ name, cases string }{
	{"old", "S00,Q01-Q02"},
	{"username", "S00,Q03-Q06"},
	{"history", "S00,Q07-Z99"},
}

// TestPwd211Oracle holds govax to testdata/pwd211, the part of SET
// PASSWORD's checks that testdata/tty211's passwords hid by beginning
// with the username (docs/planning/PHASE-211 - deviations round.md, the
// third sitting): a wrong old password with a good new one, a new
// password that is the old one, the username at each place in a
// password, the passwords before this one, and a word. The probe logs
// out and in at the console, so govax is a multiuser system.
func TestPwd211Oracle(t *testing.T) {
	testproc.Parallel(t)

	for _, part := range pwd211Parts {
		t.Run(part.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			probe211{
				name:        "pwd211",
				dialog:      true,
				skip:        []string{"S00"},
				cases:       part.cases,
				part:        part.name,
				normalize:   pwd211Normalize,
				differences: pwd211Differences,
			}.run(t)
		})
	}
}

// pwd211Differences are the cases whose output differs from VMS's, with
// the reason for each.
var pwd211Differences = map[string]string{
	"Q08": "govax's dictionary is its own, a short list, and a listed word that is followed by digits is in it too " +
		"(docs/SECURITY.md, finding S1-9): govax refuses COMPUTER42 as PWDINDIC. " +
		"VMS 7.1, which refused COMPUTER (testdata/tty211's P03), looks for the password whole, and took it",
}

// pwd211Date is a date and time as AUTHORIZE's SHOW writes one.
var pwd211Date = regexp.MustCompile(`[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d`)

// pwd211Queprio is the queue priority in AUTHORIZE's SHOW.
var pwd211Queprio = regexp.MustCompile(`Queprio: +\d+`)

// pwd211Normalize is tty211Normalize, and takes out what else isn't one
// of the probe's questions.
//
// VMS's console is an operator's terminal, and each change to the
// authorization file, AUTHORIZE's and SET PASSWORD's alike, writes a
// security alarm there: OPCOM's line of percent signs and the event's
// lines, as far as the user record's name and, for a password, its
// dates. govax writes no alarm for the authorization file
// (DEVIATIONS.md, security auditing).
//
// An account that AUTHORIZE adds takes the DEFAULT record's login
// procedure, which is LOGIN on the author's VAX and nothing in govax's
// DEFAULT record. Both run SYS$LOGIN:LOGIN.COM. Its queue priority is
// the DEFAULT record's too: 0 on the author's VMS 7.1, and 4 in govax's,
// as VMS 7.3's was (testdata/uaf95). The record's dates, of its
// password's change and its last login, are each run's own.
func pwd211Normalize(id string, lines []string) []string {
	var (
		out []string

		// alarm is true inside an alarm, and dates after its user
		// record's line, where the changed fields may follow.
		alarm, dates bool
	)

	for _, line := range lines {
		text := strings.TrimSpace(line)

		if strings.Contains(line, "%%%%%%%%%%%  OPCOM  ") {
			alarm = true
		}

		if alarm {
			if strings.HasPrefix(text, "User record:") {
				alarm, dates = false, true
			}

			continue
		}

		if dates {
			if strings.HasPrefix(text, "Password Date:") || strings.HasPrefix(text, "Original:") {
				continue
			}

			dates = false
		}

		if text == "LGICMD:   LOGIN" {
			line = "LGICMD:"
		}

		if strings.HasPrefix(text, "Queprio:") {
			line = pwd211Queprio.ReplaceAllString(line, "Queprio: N")
		}

		if strings.HasPrefix(text, "Pwdlifetime:") || strings.HasPrefix(text, "Last Login:") {
			line = pwd211Date.ReplaceAllString(line, "DATE")
		}

		out = append(out, line)
	}

	return tty211Normalize(id, out)
}
