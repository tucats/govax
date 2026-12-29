package multitest_test

import (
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
				normalize:   tty211Normalize,
				differences: pwd211Differences,
			}.run(t)
		})
	}
}

// pwd211Differences are the cases whose output differs from VMS's, with
// the reason for each.
var pwd211Differences = map[string]string{}
