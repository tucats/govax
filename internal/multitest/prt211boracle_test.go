package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestPrt211bOracle holds govax to the terminal's side of
// testdata/prt211b (docs/planning/PHASE-211 - deviations round.md, the
// third sitting): the forms that the probe defines, of many widths and
// lengths, and the jobs that it prints, one a case, as DCL shows them.
// The pages themselves, what VMS's symbiont sent the printer, are the
// symbiont's own oracle's (internal/symbiont).
func TestPrt211bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:      "prt211b",
		queues:    true,
		skip:      []string{"S00"},
		normalize: prt211bNormalize,
	}.run(t)
}

// prt211bNormalize is prt211Normalize, and for Z99 puts back together
// the lines that the terminal wrapped.
//
// Z99 types the listing that SHOW QUEUE/FULL/OUTPUT wrote, whose lines
// are longer than the terminal's 80 columns, so the terminal breaks each
// at column 80. Where the break falls depends on the node's name and on
// "Lowercase", which differ between the two systems, so a line of 80
// characters is joined with the one after it before those are taken
// out. That both systems' lines are longer than 80 columns is the
// probe's answer: the listing in a file isn't fitted to the terminal.
func prt211bNormalize(id string, lines []string) []string {
	if id != "Z99" {
		return prt211Normalize(id, lines)
	}

	var (
		out     []string
		wrapped bool // the line before was a full row
	)

	for _, line := range lines {
		text := strings.TrimPrefix(line, "\r")

		if wrapped {
			out[len(out)-1] += text
		} else {
			out = append(out, line)
		}

		wrapped = len(text) == 80
	}

	return prt211Normalize(id, out)
}
