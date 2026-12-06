package multitest_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestBatchJobLendsNoTerminal: on a multiuser system the console's
// terminal is the operator's: a batch job, which has no terminal, runs a
// host program on none, not on the console's (Phase 147's security
// review).
func TestBatchJobLendsNoTerminal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	var lent atomic.Bool

	s.C.LendTerminal = func(*exec.Cmd) error {
		lent.Store(true)

		return nil
	}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	// SYSTEM's job, with SYSPRV, as the host's gate asks.
	s.WriteFile("DUA1:[ALICE]HOST.COM", "$ SPAWN/HOST echo batch-host", "$ WRITE SYS$OUTPUT \"job done\"")

	for _, cmd := range []string{
		"START/QUEUE/MANAGER",
		"INITIALIZE/QUEUE/BATCH/START LEND147_Q",
		"SUBMIT/QUEUE=LEND147_Q/NOPRINTER/LOG=DUA1:[ALICE]HOST.LOG DUA1:[ALICE]HOST.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	// The job has run when no process but process 1 is left, after a
	// moment for the queue manager to start it.
	sys := s.C.RTL.System
	settle := time.Now().Add(500 * time.Millisecond)

	if err := s.RunUntil(func() bool {
		return lent.Load() || time.Now().After(settle) && sys.ProcessesLeft(nil) == 0
	}); err != nil {
		t.Fatal(err)
	}

	if lent.Load() {
		t.Error("a batch job's host program was lent the console's terminal")
	}

	// The program ran, its output the job's log's.
	if log := s.Dispatch("TYPE DUA1:[ALICE]HOST.LOG"); !strings.Contains(log, "batch-host") || !strings.Contains(log, "job done") {
		t.Errorf("the job's log:\n%s", log)
	}
}
