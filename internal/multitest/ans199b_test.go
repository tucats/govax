package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// ans199bDir is the second probe's directory.
var ans199bDir = filepath.Join("..", "..", "testdata", "ans199b")

// ans199bReels is the number of reels ans199b initializes, V01 to V14.
const ans199bReels = 14

// TestANS199bProbe runs testdata/ans199b, VMS's encoding of a tape
// volume's protection and owner (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 8), at govax, as TestANS199Oracle runs ans199:
// the probe must run without a failure. Once VMS's run is in vax/, it
// compares each case but S00 with VMS's capture and the reels govax
// wrote with VMS's, record by record.
//
// With ANS199_DUMP naming a file, govax's capture is written there.
func TestANS199bProbe(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newANS199System(t, time.Now())

	fetched := t.TempDir()
	res, _ := s.RunProbeSelecting(filepath.Join(ans199bDir, "ans199b.probe"), fetched, termscript.Selection{})

	if dump := os.Getenv("ANS199_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v\n%s", res.Failures, res.Capture)
	}

	for i := 1; i <= ans199bReels; i++ {
		reel := fmt.Sprintf("v%02d.tap", i)
		if _, err := os.Stat(filepath.Join(fetched, "vax", reel)); err != nil {
			t.Errorf("%s: %v", reel, err)
		}
	}
}
