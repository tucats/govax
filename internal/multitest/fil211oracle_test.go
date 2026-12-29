package multitest_test

import (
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
func TestFil211Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name: "fil211",
		skip: []string{"S00", "Z99"},
	}.run(t)
}
