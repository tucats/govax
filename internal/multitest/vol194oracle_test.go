package multitest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// vol194Dir is the probe's directory.
var vol194Dir = filepath.Join("..", "..", "testdata", "vol194")

// TestVOL194Oracle holds SET VOLUME, SET SECURITY/CLASS=VOLUME, and what
// a volume's home block and profile decide to testdata/vol194, VMS 7.1's
// answers (docs/planning/PHASE-194 - SET VOLUME.md), by running the
// probe itself at govax, at a multiuser console set up as the VAX was
// (mnt191System), and comparing each case's output with VMS's capture.
//
// Until the author's run is in vax/vol194.capture, the test runs the
// probe and checks only that the script ran to its end. With VOL194_DUMP
// naming a file, govax's capture is written there; VOL194_CASES selects
// cases, as govax probe's --case does.
func TestVOL194Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := mnt191System(t)

	// The VAX's rights database names group 200 PROT93, as mnt193's
	// oracle says.
	if st := s.C.RTL.AddIdentifier("PROT93", 0o200<<16|0xFFFF, 0); st != 1 {
		t.Fatalf("AddIdentifier PROT93: %#x", st)
	}

	sel := termscript.Selection{Cases: os.Getenv("VOL194_CASES")}
	res, _ := s.RunProbeSelecting(filepath.Join(vol194Dir, "vol194.probe"), t.TempDir(), sel)

	if dump := os.Getenv("VOL194_DUMP"); dump != "" {
		if err := os.WriteFile(dump, []byte(res.Capture), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	if len(res.Failures) != 0 {
		t.Fatalf("the probe's failures: %+v", res.Failures)
	}
}
