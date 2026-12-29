package multitest_test

import (
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// TestDcl211bOracle holds govax to testdata/dcl211b, the second round
// of VMS 7.1's answers about DCL (docs/planning/PHASE-211 - deviations
// round.md, subtasks 17a and 18b): which of two qualifiers counts where
// VMS allows both, the element that a refused combination names, a
// mailbox closed or written with no reader, two volumes of one label
// mounted privately, beside a system volume, and beside one marked for
// dismount, and a few rules of procedures. VMS's queue manager was
// running, so govax's is started.
func TestDcl211bOracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	probe211{
		name:   "dcl211b",
		queues: true,
		skip:   []string{"S00"},
	}.run(t)
}
