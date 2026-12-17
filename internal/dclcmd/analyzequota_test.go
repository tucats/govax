package dclcmd_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
)

// TestAnalyzeDiskQuotas runs ANALYZE/DISK_STRUCTURE on a volume with a
// quota file, as Phase 164's probe ran VMS 7.1's (testdata/dq164, R7A):
// nothing at all while the file is right, not even the start line; the
// start line and INCQUOTA's two lines for each owner the file has wrong,
// SYSTEM by name; /REPAIR the same, then the file right and a scan silent
// again, with the quotas on throughout.
func TestAnalyzeDiskQuotas(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "quota.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	if err := damage.GiveQuotas(path); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	if got := s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA1:`, path)); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT:\n%s", got)
	}

	if got := s.Run("ANALYZE/DISK_STRUCTURE DUA1:"); got != "" {
		t.Errorf("a volume whose quota file is right:\n%s", got)
	}

	// SYSTEM's record told it has 1 block, through the quota API, as
	// DISKQUOTA's MODIFY of a usage would.
	system := security.SystemCredentials()

	e, err := s.Console.Mounts.ExamineQuota(system, "DUA1", uint32(security.SystemUIC))
	if err != nil {
		t.Fatal(err)
	}

	// A usage changes only with the volume locked (FIB$V_MOD_USE).
	if err := s.Console.Mounts.LockVolume(system, "DUA1"); err != nil {
		t.Fatal(err)
	}

	change := rms.QuotaChange{Usage: 1, SetUsage: true}
	if _, _, err := s.Console.Mounts.ModifyQuota(system, "DUA1", rms.QuotaPattern{Owner: e.Owner}, 0, change); err != nil {
		t.Fatal(err)
	}

	s.Console.Mounts.UnlockVolume("DUA1")

	want := fmt.Sprintf("%%ANALDISK-W-INCQUOTA, QUOTA.SYS indicates 1 blocks used,\n"+
		"\tactual use is %d blocks for [SYSTEM]\n", e.Usage)

	for _, command := range []string{"ANALYZE/DISK_STRUCTURE DUA1:", "ANALYZE/DISK_STRUCTURE/REPAIR DUA1:"} {
		got := s.Run(command)
		start, rest, _ := strings.Cut(got, "\n\n")

		if !strings.HasPrefix(start, "Analyze/Disk_Structure") || rest != want {
			t.Errorf("%s:\n%s\nwant a start line, then\n%s", command, got, want)
		}
	}

	if got := s.Run("ANALYZE/DISK_STRUCTURE DUA1:"); got != "" {
		t.Errorf("after /REPAIR:\n%s", got)
	}

	if !s.Console.Mounts.QuotasOn("DUA1") {
		t.Error("quotas off after /REPAIR")
	}

	if got, err := s.Console.Mounts.ExamineQuota(system, "DUA1", uint32(security.SystemUIC)); err != nil || got.Usage != e.Usage {
		t.Errorf("SYSTEM's usage after /REPAIR: %+v, %v (want %d)", got, err, e.Usage)
	}
}
