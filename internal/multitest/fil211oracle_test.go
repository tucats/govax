package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestFil211Oracle holds govax to testdata/fil211, VMS 7.1's answers
// about files (docs/planning/PHASE-211 - deviations round.md, subtasks
// 17 and 18b): a Stream_LF file's carriage control after COPY and after
// OPEN/APPEND, what TYPE writes for each record of a print file when
// its output is a file, what revises a directory file, where the file
// system puts each of a run of files, and where MACRO writes an error's
// summary.
//
// Each case's commands and their output must match VMS's capture, line
// for line, once fil211Normalize has taken out what belongs to each
// system. The cases in fil211Differences are expected to differ, each
// for its reason.
func TestFil211Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "fil211",
		skip:        []string{"S00", "Z99"},
		normalize:   fil211Normalize,
		differences: fil211Differences,
	}.run(t)
}

// fil211Differences are the cases whose output differs from VMS's, with
// the reason for each.
var fil211Differences = map[string]string{
	"R01": "a directory file's blocks: thirty more entries took VMS 3 more blocks and govax 5, since ods2 " +
		"splits a full block in half where VMS fills each (DEVIATIONS.md, [Phase 139])",
	"M02": "MACRO is a Go command, which writes to the process's own output: it doesn't see SYS$OUTPUT " +
		"defined as a file (PLAN.md's candidate, Go commands on an image's footing). VMS's wrote the " +
		"error's line to SYS$OUTPUT and the summary to SYS$ERROR",
	"M03": "as M02's: SYS$ERROR defined as a file took VMS's summary",
	"M04": "as M02's: the two files took VMS's error line and its summary",
	"W01": "the probe's fault: VMS's DUMP/OUTPUT made a version of its output for each file, so SEARCH " +
		"showed the last file's place alone, and VMS 7.1's DUMP refused a list. The last file's place " +
		"differs by 6 blocks; testdata/fil211b asks each file's place again",
	"W02": "as W01's: the last file's place differs by 5 blocks",
}

var (
	fil211Date = regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`)
	fil211Node = regexp.MustCompile(`_(GOVAX|SIMVAX)\$`)
)

// fil211Normalize takes out of a command's output the times of day, the
// node's name, and the bold that VMS's SEARCH gives a match at a
// terminal.
func fil211Normalize(_ string, lines []string) []string {
	out := make([]string, len(lines))

	for i, line := range lines {
		line = fil211Date.ReplaceAllString(line, "(a time)")
		line = fil211Node.ReplaceAllString(line, "_NODE$")
		line = strings.NewReplacer("\x1b[1m", "", "\x1b[0m", "").Replace(line)
		out[i] = line
	}

	return out
}
