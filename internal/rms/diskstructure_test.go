package rms_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/vmstime"
)

// TestAnalyzeDiskStructureAccess: SYSTEM analyzes the sample volume; a
// user in a group of its own, with no privileges, can't open INDEXF.SYS
// (Phase 163, Decision 6).
func TestAnalyzeDiskStructureAccess(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA1:", path, false); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = mounts.DismountAll() })

	now := vmstime.FromTime(vmstime.VMSTime(0).Time().AddDate(300, 0, 0))

	r, err := mounts.AnalyzeDiskStructure(security.SystemCredentials(), "DUA1:", now)
	if err != nil {
		t.Fatal(err)
	}

	if len(r.Findings) != 1 || r.Findings[0].Ident != "OPENQUOTA" {
		t.Errorf("SYSTEM's findings: %+v", r.Findings)
	}

	user := security.Credentials{UIC: security.NewUIC(0o200, 0o201), DefaultProtection: security.DefaultFileProtection}

	_, err = mounts.AnalyzeDiskStructure(user, "DUA1:", now)

	var fatal *anldisk.FatalError
	if !errors.As(err, &fatal) || fatal.Message() !=
		"%ANALDISK-F-OPENINDEX, error opening INDEXF.SYS, RVN 1\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation" {
		t.Errorf("an unprivileged user: %v", err)
	}

	if _, err := mounts.AnalyzeDiskStructure(user, "DUA9:", now); err == nil {
		t.Error("a device not mounted was analyzed")
	}
}
