package multitest_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestFil211cOracle holds govax to testdata/fil211c, the second
// follow-up to the files probe (docs/planning/PHASE-211 - deviations
// round.md, the third sitting): how full a directory file's blocks get
// with entries of several sizes, and where the file system puts files
// that needn't be contiguous, files on a volume with clusters of
// several blocks, and files made after others were deleted or the
// volume was mounted again.
//
// Each case's commands and their output must match VMS's capture, line
// for line, once fil211cNormalize has taken out what belongs to each
// system. The cases that differ are fil211cDifferences'.
func TestFil211cOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:        "fil211c",
		skip:        []string{"S00", "Z99"},
		normalize:   fil211cNormalize,
		differences: fil211cDifferences,
	}.run(t)
}

// fil211cDifferences are the cases whose output differs from VMS's,
// with the reason for each. A case that comes to match fails the test.
var fil211cDifferences = map[string]string{}

// fil211cNormalize is fil211Normalize, and for the W cases puts each
// list of the files' places in the order of the files' names.
//
// F211CW.COM dumps every file's header into F211W.TMP and searches
// every version of it for each file's name and its blocks' place. VMS
// 7.1's DUMP/OUTPUT makes a version for each file that its wildcard
// finds, so SEARCH shows the newest file first there; govax's DUMP
// writes one file, with the files in the order of their names. The
// lines between "the files:" and the line that begins "end of the
// files" are taken as records, each a "Dump of file" line with the
// lines that follow it, and sorted by that line.
func fil211cNormalize(id string, lines []string) []string {
	lines = fil211Normalize(id, lines)

	if !strings.HasPrefix(id, "W") {
		return lines
	}

	var (
		out     []string
		records [][]string
		listing bool
	)

	// flush writes the records gathered so far, sorted.
	flush := func() {
		slices.SortStableFunc(records, func(a, b []string) int { return strings.Compare(a[0], b[0]) })

		for _, record := range records {
			out = append(out, record...)
		}

		records = nil
	}

	for _, line := range lines {
		switch {
		case line == "the files:":
			listing = true

			out = append(out, line)
		case listing && strings.HasPrefix(line, "end of the files"):
			listing = false

			flush()

			out = append(out, line)
		case listing:
			if strings.Contains(line, "Dump of file") || len(records) == 0 {
				records = append(records, nil)
			}

			records[len(records)-1] = append(records[len(records)-1], line)
		default:
			out = append(out, line)
		}
	}

	// A listing that never ended: its lines as they came.
	flush()

	return out
}
