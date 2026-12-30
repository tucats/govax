package multitest_test

import (
	"slices"
	"strings"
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
// vax/rms213.capture, line for line, but for what rms213Normalize takes
// out. The cases that differ are rms213Differences'.
func TestRMS213Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "rms213",
		skip:        []string{"S00", "Z99"},
		normalize:   rms213Normalize,
		whole:       func(id string) bool { return id == "IB" },
		differences: rms213Differences,
	}.run(t)
}

// rms213Differences are the cases whose output differs from VMS's, with
// the reason for each. A case that comes to match fails the test.
var rms213Differences = map[string]string{}

// rms213Normalize takes out of a case's output the two values that
// belong to the system that ran it:
//
//   - FAB$L_STV after $OPEN, the second number of a LOOK or OPEN line.
//     On VMS it is the channel that RMS assigned (%X70, %X50, %X40 in
//     the capture). govax's RMS assigns no channel of its own to a
//     terminal, and stores 0 for every device.
//   - RAB$L_STV after $GET of a mailbox's message, the second number of
//     a GET line in the mailbox cases: the PID of the process that wrote
//     the message, which must not be 0.
//
// IB is compared whole, because its keys were typed ahead at the VAX:
// the script typed its first line when it saw READING, the $READ had
// failed by then, and DCL took the line and the ST after it as typed
// ahead. Every line is there in both, in one order, but VMS's answer to
// ST came after the script had ended the case. The case's output
// therefore ends at the ST command here.
func rms213Normalize(id string, lines []string) []string {
	if id == "IB" {
		if at := slices.IndexFunc(lines, func(l string) bool { return strings.HasSuffix(l, "$ ST") }); at >= 0 {
			lines = lines[:at+1]
		}
	}

	out := make([]string, len(lines))

	for i, line := range lines {
		f := strings.Fields(line)

		switch {
		case len(f) > 2 && (f[0] == "LOOK" || f[0] == "OPEN"):
			f[2] = "(channel)"
			line = strings.Join(f, " ")

		case len(f) > 2 && f[0] == "GET" && strings.HasPrefix(id, "M") && f[1] == "00010001" && f[2] != "00000000":
			f[2] = "(PID)"
			line = strings.Join(f, " ")
		}

		out[i] = line
	}

	return out
}
