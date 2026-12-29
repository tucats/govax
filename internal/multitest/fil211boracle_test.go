package multitest_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestFil211bOracle holds govax to testdata/fil211b, the follow-up to
// the files probe (docs/planning/PHASE-211 - deviations round.md,
// subtask 18b): how a directory file's blocks fill, and where the file
// system puts each of a run of 8-block files.
//
// Each case's commands and their output must match VMS's capture, line
// for line, once fil211bNormalize has taken out what belongs to each
// system. The cases that differ are fil211bDifferences': where the
// file system puts a file, which is the ods2 module's to follow.
func TestFil211bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "fil211b",
		skip:        []string{"S00", "Z99"},
		normalize:   fil211bNormalize,
		differences: fil211bDifferences,
	}.run(t)
}

// fil211bDifferences are the cases whose output differs from VMS's,
// with the reason for each. A case that comes to match fails the test,
// so that its entry goes when ods2 follows VMS.
var fil211bDifferences = map[string]string{
	"W01": fil211bCache,
	"W02": fil211bCache,
}

// fil211bCache is W01's and W02's reason (testdata/fil211b/README.md,
// "The run at the VAX").
const fil211bCache = "VMS allocates from its extent cache, a tenth of the volume's free blocks at a time, " +
	"and a contiguous file that doesn't fit in what is left of the cache goes after it; " +
	"ods2 takes the first free run that fits (PLAN.md's candidate, where a file goes)"

// fil211bNormalize is fil211Normalize, and for W01 and W02 puts the
// files' places in the order of the files' names.
//
// F211BW.COM dumps every file's header into F211W.TMP and searches
// every version of it for each file's name and its blocks' place. VMS
// 7.1's DUMP/OUTPUT makes a version for each file that its wildcard
// finds, so SEARCH shows the newest file first there; govax's DUMP
// writes one file, with the files in the order of their names. The
// lines between "the files:" and "the index file:" are taken as
// records, each a "Dump of file" line with the lines that follow it,
// and sorted by that line.
func fil211bNormalize(id string, lines []string) []string {
	lines = fil211Normalize(id, lines)

	if id != "W01" && id != "W02" {
		return lines
	}

	from := slices.Index(lines, "the files:")
	to := slices.Index(lines, "the index file:")

	if from < 0 || to < from {
		return lines
	}

	var records [][]string

	for _, line := range lines[from+1 : to] {
		if strings.Contains(line, "Dump of file") || len(records) == 0 {
			records = append(records, nil)
		}

		records[len(records)-1] = append(records[len(records)-1], line)
	}

	slices.SortStableFunc(records, func(a, b []string) int { return strings.Compare(a[0], b[0]) })

	out := slices.Clone(lines[:from+1])
	for _, record := range records {
		out = append(out, record...)
	}

	return append(out, lines[to:]...)
}
