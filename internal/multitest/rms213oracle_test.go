package multitest_test

import (
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestRMS213Oracle holds RMS at a device with no blocks to
// testdata/rms213, VMS 7.1's answers (docs/planning/PHASE-213 - JSON
// library.md, "After the hands-on check"): what $OPEN stores in the FAB
// for a mailbox, the null device, the terminal, and SYS$INPUT when the
// file is opened for records or blocks (FAB$M_GET and FAB$M_BRO), and
// what $GET and $READ do there. It runs the probe itself at govax, as
// `govax probe` runs it through the govax connection.
//
// Each case's commands and their output must match VMS's capture,
// vax/rms213.capture, line for line. The cases that differ are
// rms213Differences'. Until the author has run the probe at the VAX
// there is no capture, and the test only runs the probe and skips.
func TestRMS213Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "rms213",
		skip:        []string{"S00", "Z99"},
		differences: rms213Differences,
	}.run(t)
}

// rms213Differences are the cases whose output differs from VMS's, with
// the reason for each. A case that comes to match fails the test.
var rms213Differences = map[string]string{}
