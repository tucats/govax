package dclcmd_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
)

// TestMountQuota: MOUNT/QUOTA of a volume without a quota file is VMS
// 7.1's warning, QUOTAFNF over NOSUCHFILE, and the volume is mounted
// anyway (testdata/dq164); /NOQUOTA says nothing.
func TestMountQuota(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)

	got := s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s"/QUOTA DUA1:`, path))
	fnf := "%MOUNT-W-QUOTAFNF, quota file not found on volume\n" +
		"-SYSTEM-W-NOSUCHFILE, no such file\n"

	if !strings.HasPrefix(got, fnf) || !strings.Contains(got, "MOUNTED") {
		t.Errorf("MOUNT/QUOTA without a quota file:\n%s", got)
	}

	s.Quietly("DISMOUNT DUA1:")

	got = s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s"/NOQUOTA DUA1:`, path))
	if strings.Contains(got, "QUOTA") || !strings.Contains(got, "MOUNTED") {
		t.Errorf("MOUNT/NOQUOTA:\n%s", got)
	}
}
