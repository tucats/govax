package rms_test

import (
	"errors"
	"path/filepath"
	"slices"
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

	r, err := mounts.AnalyzeDiskStructure(security.SystemCredentials(), "DUA1:", anldisk.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}

	if len(r.Findings) != 1 || r.Findings[0].Ident != "OPENQUOTA" {
		t.Errorf("SYSTEM's findings: %+v", r.Findings)
	}

	user := security.Credentials{UIC: security.NewUIC(0o200, 0o201), DefaultProtection: security.DefaultFileProtection}

	_, err = mounts.AnalyzeDiskStructure(user, "DUA1:", anldisk.Options{Now: now})

	var fatal *anldisk.FatalError
	if !errors.As(err, &fatal) || fatal.Message() !=
		"%ANALDISK-F-OPENINDEX, error opening INDEXF.SYS, RVN 1\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation" {
		t.Errorf("an unprivileged user: %v", err)
	}

	if _, err := mounts.AnalyzeDiskStructure(user, "DUA9:", anldisk.Options{Now: now}); err == nil {
		t.Error("a device not mounted was analyzed")
	}
}

// TestRepairDiskStructureMounted: /REPAIR of a mounted volume (the probe's
// ANA4, three lost files) goes through ods2's write paths, so that RMS,
// with the volume still mounted, finds the files in [SYSLOST] at once, and
// a second scan is clean. A user without privileges may not repair it
// (LOCKVOL), and no one may repair a volume mounted read-only (NOREPAIR).
func TestRepairDiskStructureMounted(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ana4.dsk")
	if err := damage.BuildProbeVolume(4, path, nil); err != nil {
		t.Fatal(err)
	}

	now := vmstime.FromTime(vmstime.VMSTime(0).Time().AddDate(300, 0, 0))
	user := security.Credentials{UIC: security.NewUIC(0o200, 0o201), DefaultProtection: security.DefaultFileProtection}
	system := security.SystemCredentials()

	readOnly := rms.NewMountTable()
	if err := readOnly.Mount("DUA1:", path, false); err != nil {
		t.Fatal(err)
	}

	var fatal *anldisk.FatalError
	if err := readOnly.MayRepair(system, "DUA1:"); !errors.As(err, &fatal) || fatal.Ident != "NOREPAIR" {
		t.Errorf("a volume mounted read-only: %v", err)
	}

	if err := readOnly.DismountAll(); err != nil {
		t.Fatal(err)
	}

	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA1:", path, true); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = mounts.DismountAll() })

	if err := mounts.MayRepair(user, "DUA1:"); !errors.As(err, &fatal) || fatal.Message() !=
		"%ANALDISK-E-LOCKVOL, error locking volume set - /REPAIR cancelled\n-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation" {
		t.Errorf("an unprivileged user: %v", err)
	}

	if err := mounts.MayRepair(system, "DUA1:"); err != nil {
		t.Fatalf("SYSTEM may not repair: %v", err)
	}

	r, err := mounts.AnalyzeDiskStructure(system, "DUA1:", anldisk.Options{Now: now, Repair: true})
	if err != nil {
		t.Fatal(err)
	}

	if failed, err := mounts.RepairDiskStructure("DUA1:", r); err != nil || len(failed) > 0 {
		t.Fatalf("RepairDiskStructure: %v %v", failed, err)
	}

	s := rms.NewSession(mounts)

	found, err := s.Search("DUA1:[SYSLOST]*.*;*")
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"DUA1:[SYSLOST]B.DIR;1", "DUA1:[SYSLOST]ONE.TXT;1", "DUA1:[SYSLOST]SMALL.TXT;1"}; !slices.Equal(found, want) {
		t.Errorf("[SYSLOST] holds %v, want %v", found, want)
	}

	again, err := mounts.AnalyzeDiskStructure(system, "DUA1:", anldisk.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}

	if len(again.Findings) != 1 {
		t.Errorf("after the repair: %+v", again.Findings)
	}
}
