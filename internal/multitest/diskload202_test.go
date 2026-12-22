package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestDiskLoad: a script's ATTACH DISK puts a blank disk in DUA2:, out
// of band, as a probe's DISK_LOAD does at govax (docs/planning/PHASE-202
// - image and incremental backup.md, Decision 2): INITIALIZE and MOUNT
// use it, and DETACH DISK takes it out once dismounted, refusing while
// it is mounted; a second DETACH DISK of the empty drive does nothing.
func TestDiskLoad(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, SystemVolume: true})

	disk := filepath.Join(t.TempDir(), "scratch.dsk")
	if err := os.WriteFile(disk, make([]byte, 2400*512), 0o600); err != nil {
		t.Fatal(err)
	}

	user, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	res := user.RunScript(`ATTACH DISK "DUA2:" "` + disk + `" WRITE
TYPE "INITIALIZE DUA2: SCRATCH"
WAIT INPUT
TYPE "MOUNT DUA2: SCRATCH"
WAIT INPUT
TYPE "WRITE SYS$OUTPUT ""BLOCKS="", F$GETDVI(""DUA2:"",""MAXBLOCK"")"
WAIT INPUT
SET FAILURE CONTINUE
DETACH DISK "DUA2:"
SET FAILURE STOP
TYPE "DISMOUNT DUA2:"
WAIT INPUT
DETACH DISK "DUA2:"
DETACH DISK "DUA2:"
`)
	if len(res.Failures) != 1 || !strings.Contains(res.Failures[0].Reason, "can't be taken out of DUA2:") {
		t.Fatalf("failures %+v, want the mounted disk's refusal alone\n%s", res.Failures, res.Capture)
	}

	text := user.Transcript()

	if !strings.Contains(text, "%MOUNT-I-MOUNTED, SCRATCH mounted on _") {
		t.Errorf("the disk didn't mount:\n%s", text)
	}

	if !strings.Contains(text, "BLOCKS=2400\n") {
		t.Errorf("the disk's size:\n%s", text)
	}

	if _, attached := s.C.Mounts.AttachmentOf("DUA2"); attached {
		t.Error("DETACH DISK left the disk in DUA2:")
	}
}
