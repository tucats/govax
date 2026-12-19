package rms

import "testing"

// TestMarkForDismount: a volume marked for dismount keeps its open file
// and is found by a lookup (a directory search), refuses a new open
// (RMS$_DNR), has no mounts left, and is dismounted by DismountMarked
// once the file closes, done called then and only then (docs/planning/
// PHASE-193 - mount services.md, Decision 9).
func TestMarkForDismount(t *testing.T) {
	mt := NewMountTable()
	if err := mt.MountAs("DUA0", newTestVolumeFile(t, "MARK"), true, Ownership{Kind: MountShared, Job: 0x84}); err != nil {
		t.Fatal(err)
	}

	file, err := mt.ACPAccess("DUA0", mfd, false)
	if err != nil {
		t.Fatal(err)
	}

	done := 0
	if !mt.MarkForDismount("DUA0", false, func() { done++ }) {
		t.Fatal("MarkForDismount found nothing mounted")
	}

	if !mt.MarkedForDismount("DUA0") {
		t.Error("the volume isn't marked")
	}

	if o, _ := mt.Ownership("DUA0"); o.MountCount() != 0 {
		t.Errorf("a marked volume's mounts: %+v", o)
	}

	if _, ok := mt.Lookup("DUA0"); !ok {
		t.Error("a marked volume isn't found by a lookup")
	}

	ctx := &Context{Mounts: mt}
	if _, ok := ctx.lookupVolumeToOpen("DUA0"); ok {
		t.Error("an open found a marked volume")
	} else if st := ctx.refusedStatus(rmsDeviceError); st != rmsDeviceNotReady {
		t.Errorf("an open's status %#x, want RMS$_DNR", st)
	}

	mt.DismountMarked()

	if done != 0 || !mt.MarkedForDismount("DUA0") {
		t.Fatal("DismountMarked dismounted a volume with a file open")
	}

	if err := file.Deaccess(); err != nil {
		t.Fatal(err)
	}

	mt.DismountMarked()

	if _, ok := mt.Lookup("DUA0"); ok || done != 1 {
		t.Errorf("after the last close: mounted %t, done %d times", ok, done)
	}
}
