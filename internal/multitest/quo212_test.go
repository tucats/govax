package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// quo212Dir is the quota probe's directory.
var quo212Dir = filepath.Join("..", "..", "testdata", "quo212")

// TestQuo212Runs runs Phase 212's quota probe, testdata/quo212, at
// govax as `govax probe` runs it at VMS (docs/planning/PHASE-212 -
// process quotas.md, subtask 2): QU212 assembled and linked there, each
// case's image run, the DCL processes of each kind started. It checks
// that the probe is sound before the author runs it at the simh VAX:
// the script ends without a failure, every case of QU212 writes its
// lines, and each DCL process writes its counts. What the counts are is
// TestQuo212Oracle's, once VMS's capture is there.
func TestQuo212Runs(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// The script's WAITs alone take two minutes.
	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true, Budget: 10 * time.Minute})

	// A queue file of its own, so that the script's setup can start the
	// queue manager for its batch job.
	queues := filepath.Join(t.TempDir(), "queues.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	res, _ := s.RunProbe(filepath.Join(quo212Dir, "quo212.probe"), t.TempDir())
	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := exit175Steps(t, rec)

	text := func(id string) string {
		var b strings.Builder

		for _, step := range got[id] {
			b.WriteString(strings.Join(step.out, "\n"))
			b.WriteString("\n")
		}

		return b.String()
	}

	// Each QU case shows its name and ends with a normal status; one
	// that shows steps ends with the last step's line.
	for id, last := range map[string]string{
		"AA": "START: st", "TM": "CANWAK: st", "AS": "ASTS DELIVERED", "MB": "DELMBX DASSGN: st",
		"EF": "DLCEFC DACEFC: st", "FI": "DASSGN DISK: st", "LK": "DEQ 2: st", "TT": "DASSGN TT: st",
		"LA": "AFTER", "LT": "AFTER: st", "LW": "AFTER: st", "LM": "AFTER: st", "LB": "AFTER: st",
		"LQ": "AFTER: st", "LF": "AFTER: st",
	} {
		out := text(id)
		for _, want := range []string{"CASE " + id, last, "STATUS %X00000001"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %q in\n%s", id, want, out)
			}
		}
	}

	// The DCL processes' counts.
	for id, wants := range map[string][]string{
		"RW": {"CASE RW", "WAIT ", "AFTER: st"},
		"D1": {"AST ", "BYT ", "TQ ", "Process Quotas:"},
		"D3": {"QU212J START INTERACTIVE [NEST]", "QU212J END [INNER]", "QU212J END [NEST]"},
		"D4": {"QU212J START INTERACTIVE []", "QU212J END []"},
		"D5": {"QU212J START INTERACTIVE []", "QU212J END []"},
		"D6": {"QU212J END [HOLD]"},
		"D7": {"QU212J START OTHER []", "QU212J END []"},
		"D8": {"QU212X START", "CASE LF", "CASE FI", "QU212X END"},
		"D9": {"QU212J START BATCH []", "QU212J END []"},
	} {
		out := text(id)
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s: no %q in\n%s", id, want, out)
			}
		}
	}

	if t.Failed() {
		t.Logf("the capture:\n%s", res.Capture)
	}
}
