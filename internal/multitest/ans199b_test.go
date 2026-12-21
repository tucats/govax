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

// ans199bStart is when VMS's run of ans199b began: govax's clock starts
// there, so that the labels carry the dates VMS's did.
var ans199bStart = time.Date(2026, 12, 20, 21, 34, 0, 0, time.Local)

// ans199bDiffer are the cases govax doesn't yet run as VMS 7.1 did, with
// the reason, and ans199bReelDiffer the reels' records; the oracle checks
// both for stale entries.
var (
	ans199bDiffer     = map[string]string{}
	ans199bReelDiffer = map[string]map[int]string{}
)

// TestANS199bProbe holds govax to testdata/ans199b, VMS 7.1's encoding
// of a tape volume's protection and owner (docs/planning/PHASE-199 -
// ANSI tape volumes.md, subtask 8), as TestANS199Oracle holds it to
// ans199: it runs the probe at govax, dated as VMS's run was, and
// compares each case but S00 with VMS's capture, and each reel govax
// wrote with VMS's, record by record.
//
// With ANS199_DUMP naming a file, govax's capture is written there.
func TestANS199bProbe(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := newANS199System(t, ans199bStart)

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

	rec, err := termscript.ParseRecord("govax", []byte(res.Capture))
	if err != nil {
		t.Fatal(err)
	}

	got := ans199Cases(rec)
	want := ans199Cases(mustReadRecord(t, filepath.Join(ans199bDir, "vax", "ans199b.capture")))

	for id, text := range got {
		if id == "S00" {
			continue
		}

		w, ok := want[id]
		reason, listed := ans199bDiffer[id]

		switch {
		case !ok:
			t.Errorf("%s: VMS's capture has no such case", id)
		case text == w && listed:
			t.Errorf("%s matches VMS's record now: take it out of ans199bDiffer (%s)", id, reason)
		case text != w && !listed:
			t.Errorf("%s differs from VMS's record:\n%s", id, lineDiff(w, text))
		}
	}

	for i := 1; i <= ans199bReels; i++ {
		reel := fmt.Sprintf("v%02d.tap", i)

		w, err := os.ReadFile(filepath.Join(ans199bDir, "vax", reel))
		if err != nil {
			t.Fatal(err)
		}

		g, err := os.ReadFile(filepath.Join(fetched, "vax", reel))
		if err != nil {
			t.Errorf("%s: %v", reel, err)

			continue
		}

		compareReels(t, reel, tapRecords(g), tapRecords(w), ans199bReelDiffer[reel])
	}
}
