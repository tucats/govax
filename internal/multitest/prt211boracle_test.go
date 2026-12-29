package multitest_test

import (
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
		normalize: prt211Normalize,
	}.run(t)
}
