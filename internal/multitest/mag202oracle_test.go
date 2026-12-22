package multitest_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// mag202Dir is the SET MAGTAPE probe's directory.
var mag202Dir = filepath.Join("..", "..", "testdata", "mag202")

// mag202Start is when the probe's run begins at govax: VMS's run's date
// once there is one.
var mag202Start = time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)

// TestMAG202Oracle runs testdata/mag202, the SET MAGTAPE probe
// (docs/planning/PHASE-202 - image and incremental backup.md, subtask
// 20), at govax, a multiuser system with tape drives. Until VMS's
// capture is in vax/, it checks only that the script runs through.
// With MAG202_DUMP naming a file, govax's capture is written there.
func TestMAG202Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newRMS200bSystem(t)
	s.C.RTL.System.Clock = clockFrom(mag202Start)

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(mag202Dir, "mag202.probe"), fetched, termscript.Selection{})

	if dump := os.Getenv("MAG202_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v", res.Failures)
	}
}
