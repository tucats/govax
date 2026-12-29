package multitest_test

import (
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestPrt211Oracle holds govax to the terminal's side of
// testdata/prt211 (docs/planning/PHASE-211 - deviations round.md,
// subtasks 18a and 18b): the forms that the probe defines and the jobs
// that it prints, one a case, as DCL shows them. The pages themselves,
// what VMS's symbiont sent the printer, are the symbiont's own oracle's
// (internal/symbiont).
func TestPrt211Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:   "prt211",
		queues: true,
		skip:   []string{"S00"},
	}.run(t)
}
