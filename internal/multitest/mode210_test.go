package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// mode210Dir is Phase 210's mode probe: what a user-mode program sees of
// the way VMS keeps DCL apart from the image that DCL runs.
const mode210Dir = "../../testdata/mode210"

// TestMode210DryRun runs testdata/mode210's probe at govax, as `govax
// probe` runs it through the govax connection: MD210 assembled and
// linked there, and every case's image run (docs/planning/PHASE-210 -
// DCL in supervisor mode.md, subtask 2). It holds the probe itself: its
// script must run to its end at govax with no case failing, every case
// must be in the capture, and DCL must go on after the last of them,
// whatever each case answers. What VMS answers is the probe's own
// question, and an oracle holds govax to those answers once they are
// recorded (subtask 10).
//
// GOVAX_MODE210_CAPTURE names a host file to write the capture to, to
// read govax's answers beside VMS's.
func TestMode210DryRun(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{DrivenConsole: true, SystemVolume: true})

	res, _ := s.RunProbe(filepath.Join(mode210Dir, "mode210.probe"), t.TempDir())

	if path := os.Getenv("GOVAX_MODE210_CAPTURE"); path != "" {
		if err := os.WriteFile(path, []byte(res.Capture), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	// Each run of MD210 starts with these lines and names its case, so
	// a case that the script skipped or that never ran shows here.
	for _, text := range []string{
		"ENTRY PSL ", "ENTRY FRAMES ", "STACK PATTERN ",
		"CASE K1", "CASE T1", "CASE A1", "CASE A2", "CASE A3", "CASE E2", "CASE E3", "CASE X5",
		"CASE C1", "CASE C2", "CASE C3", "CASE C4", "CASE S1", "CASE Y1", "CASE Y2", "CASE Y3",
	} {
		if !strings.Contains(res.Capture, text) {
			t.Errorf("the capture has no %q", text)
		}
	}

	if t.Failed() {
		t.Logf("the capture:\n%s", res.Capture)
	}
}
