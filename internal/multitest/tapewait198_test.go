package multitest_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestTapeMountWaits: MOUNT/FOREIGN of an empty tape drive waits for a
// reel, as VMS 7.1's did (testdata/drv198's Y02; docs/planning/PHASE-198
// - magtape driver.md, Decision 9). /NOASSIST fails at once with MEDOFL;
// a Ctrl/Y gives the wait up and leaves $STATUS as it was; and a reel
// loaded meanwhile, out of band (the script's ATTACH REEL), lets the
// mount finish, with nothing said until MOUNTED. A DETACH REEL of the
// drive once empty does nothing and fails nothing, as simh's DETACH of
// an empty unit (a connection's TAPE_UNLOAD before any load,
// testdata/rms200b).
func TestTapeMountWaits(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, SystemVolume: true})

	reel := filepath.Join(t.TempDir(), "wait.tap")
	if err := os.WriteFile(reel, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	user, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	res := user.RunScript(`TYPE "MOUNT/FOREIGN/NOASSIST MUA2:"
WAIT INPUT
TYPE "MOUNT/FOREIGN MUA2:"
WAIT QUIET 1
KEY CTRL/Y
WAIT INPUT
TYPE "WRITE SYS$OUTPUT ""AFTER="", $STATUS"
WAIT INPUT
TYPE "MOUNT/FOREIGN MUA2: WAIT"
WAIT QUIET 1
NOTE "waiting"
ATTACH REEL "MUA2:" "` + reel + `" WRITE
WAIT "%MOUNT-I-MOUNTED"
WAIT INPUT
TYPE "SHOW DEVICE MUA2:"
WAIT INPUT
TYPE "DISMOUNT/NOUNLOAD MUA2:"
WAIT INPUT
DETACH REEL "MUA2:"
DETACH REEL "MUA2:"
`)
	if len(res.Failures) != 0 {
		t.Fatalf("failures %+v\n%s", res.Failures, res.Capture)
	}

	text := user.Transcript()

	if !strings.Contains(text, "MOUNT/FOREIGN/NOASSIST MUA2:\n%MOUNT-F-MEDOFL, medium is offline\n") {
		t.Errorf("/NOASSIST didn't fail at once:\n%s", text)
	}

	// The canceled wait leaves $STATUS as /NOASSIST's MEDOFL left it.
	if !strings.Contains(text, "AFTER=%X107201A4\n") {
		t.Errorf("$STATUS after the canceled wait:\n%s", text)
	}

	// Between the command and MOUNTED, nothing: no operator was asked.
	if !strings.Contains(text, "MOUNT/FOREIGN MUA2: WAIT\n%MOUNT-I-MOUNTED, WAIT mounted on _") {
		t.Errorf("the waiting mount:\n%s", text)
	}

	if !regexp.MustCompile(`\$MUA2: +Mounted alloc +0 +WAIT +0 +1 +1`).MatchString(text) {
		t.Errorf("SHOW DEVICE:\n%s", text)
	}

	if _, attached := s.C.Mounts.AttachmentOf("MUA2"); attached {
		t.Error("DETACH REEL left the reel in MUA2:")
	}
}
