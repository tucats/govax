package multitest_test

import (
	"regexp"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestMsg214Oracle holds the Message utility and LINK to testdata/msg214,
// VMS 7.1's answers (docs/planning/PHASE-214 - message utility.md): what
// MESSAGE shows at the terminal and leaves in $STATUS for each form of
// its command and each error of a source, what LINK makes of a message
// module, and what DCL shows when a program exits with a condition of its
// own. It runs the probe itself at govax, as `govax probe` runs it
// through the govax connection.
//
// Each case's commands and their output must match VMS's capture,
// vax/msg214.capture, line for line, but for what msg214Normalize takes
// out. The cases that differ are msg214Differences'.
//
// The files that the probe's commands write are held to VMS's by other
// tests: the object modules and listings by internal/message's, and the
// images, maps, and ANALYZE's reports by console's TestLink214Oracle.
func TestMsg214Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "msg214",
		skip:        []string{"S00", "Z99"},
		normalize:   msg214Normalize,
		differences: msg214Differences,
	}.run(t)
}

// msg214Differences are the cases whose output differs from VMS's, with
// the reason for each. A case that comes to match fails the test.
var msg214Differences = map[string]string{
	"L04": "message pointers are subtask 11: MAPTR's messages are in the file that its pointer names",
	"V01": "the case is ANALYZE/IMAGE of VMS's own FORRTL.EXE, which govax doesn't have",
}

// msg214Time is a date and time as LIBRARY/LIST shows them.
var msg214Time = regexp.MustCompile(`[ 0-9]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d`)

// msg214Librarian is the name of the librarian that made a library, as
// LIBRARY/LIST shows it: VMS's, or govax's with the build that made it.
var msg214Librarian = regexp.MustCompile(`Creator:  (Librarian T09-20|GOVAX Librarian.*)$`)

// msg214Normalize takes out of a case's output what belongs to the run
// and to the system: when L11's object library was made, and by which
// librarian.
func msg214Normalize(_ string, lines []string) []string {
	out := make([]string, len(lines))

	for i, line := range lines {
		line = msg214Time.ReplaceAllString(line, "(time)")
		out[i] = msg214Librarian.ReplaceAllString(line, "Creator:  (librarian)")
	}

	return out
}
