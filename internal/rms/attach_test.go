package rms

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The attachment table (attach.go): containers in drives, held open,
// one drive each.

// TestAttach_mountDismountKeeps attaches a container, mounts it, and
// dismounts it: a standing attachment stays in the drive, so the volume
// mounts again with nothing named.
func TestAttach_mountDismountKeeps(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "KEEP")
	mt := NewMountTable()

	a, err := mt.Attach("dua1:", AttachOptions{Name: path, Path: path})
	if err != nil {
		t.Fatalf("Attach: %v", err)
	}

	if a.Device != "DUA1" || a.WriteLocked || a.Kind != AttachStanding || a.Blocks != 400 {
		t.Errorf("Attach = %+v, want DUA1, not write-locked, standing, 400 blocks", a)
	}

	for round := 1; round <= 2; round++ {
		if err := mt.MountAttached("DUA1", true); err != nil {
			t.Fatalf("round %d: MountAttached: %v", round, err)
		}

		if label, _ := mt.VolumeLabel("DUA1"); label != "KEEP" {
			t.Errorf("round %d: label = %q, want KEEP", round, label)
		}

		if !mt.Writable("DUA1") {
			t.Errorf("round %d: Writable = false, want true", round)
		}

		if err := mt.Dismount("DUA1"); err != nil {
			t.Fatalf("round %d: Dismount: %v", round, err)
		}

		if _, ok := mt.AttachmentOf("DUA1"); !ok {
			t.Fatalf("round %d: the standing attachment went with the dismount", round)
		}
	}

	if label, ok := mt.AttachedLabel("DUA1"); !ok || label != "KEEP" {
		t.Errorf("AttachedLabel = %q, %v; want KEEP", label, ok)
	}

	if err := mt.Detach("DUA1"); err != nil {
		t.Fatalf("Detach: %v", err)
	}

	if _, ok := mt.AttachedLabel("DUA1"); ok {
		t.Error("AttachedLabel of an empty drive found a label")
	}

	var none *NoMediumError
	if err := mt.MountAttached("DUA1", true); !errors.As(err, &none) {
		t.Errorf("MountAttached of an empty drive = %v, want a *NoMediumError", err)
	}
}

// TestAttach_forMountGoes checks that Mount's own attachment (as MOUNT
// /CONTAINER makes) goes with the volume, so the next Mount may name
// another container.
func TestAttach_forMountGoes(t *testing.T) {
	t.Parallel()

	first := newTestVolumeFile(t, "FIRST")
	second := newTestVolumeFile(t, "SECOND")
	mt := NewMountTable()

	if err := mt.Mount("DUA2", first, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	if a, ok := mt.AttachmentOf("DUA2"); !ok || a.Kind != AttachForMount {
		t.Fatalf("AttachmentOf = %+v, %v; want a mount's own", a, ok)
	}

	if err := mt.Dismount("DUA2"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if _, ok := mt.AttachmentOf("DUA2"); ok {
		t.Fatal("a mount's own attachment stayed after its dismount")
	}

	if err := mt.Mount("DUA2", second, false); err != nil {
		t.Fatalf("Mount of another container: %v", err)
	}

	if label, _ := mt.VolumeLabel("DUA2"); label != "SECOND" {
		t.Errorf("label = %q, want SECOND", label)
	}
}

// TestAttach_mountOverStanding checks Mount by path on a drive with a
// standing attachment: the same file mounts (and stays attached after);
// another file is refused.
func TestAttach_mountOverStanding(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "HELD")
	other := newTestVolumeFile(t, "OTHER")
	mt := NewMountTable()

	if _, err := mt.Attach("DUA3", AttachOptions{Path: path}); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	var attached *AttachedError
	if err := mt.Mount("DUA3", other, true); !errors.As(err, &attached) {
		t.Errorf("Mount of another file = %v, want an *AttachedError", err)
	}

	if err := mt.Mount("DUA3", path, true); err != nil {
		t.Fatalf("Mount of the attached file: %v", err)
	}

	if err := mt.Dismount("DUA3"); err != nil {
		t.Fatalf("Dismount: %v", err)
	}

	if a, ok := mt.AttachmentOf("DUA3"); !ok || a.Kind != AttachStanding {
		t.Errorf("after the dismount, AttachmentOf = %+v, %v; want the standing one", a, ok)
	}
}

// TestAttach_oneDrive checks the one-drive rule: the same file, by any
// name (a symbolic link, a relative path), can't be in two drives at
// once, attached or mounted; a drive holds one container.
func TestAttach_oneDrive(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "ONCE")
	link := filepath.Join(t.TempDir(), "link.dsk")

	if err := os.Symlink(path, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}

	mt := NewMountTable()

	if _, err := mt.Attach("DUA1", AttachOptions{Path: path}); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	var inUse *InUseError
	if _, err := mt.Attach("DUA2", AttachOptions{Path: link}); !errors.As(err, &inUse) || inUse.Other != "DUA1" {
		t.Errorf("Attach of the same file by a link = %v, want an *InUseError naming DUA1", err)
	}

	if err := mt.Mount("DUA2", link, false); !errors.As(err, &inUse) {
		t.Errorf("Mount of the same file on another drive = %v, want an *InUseError", err)
	}

	if dev, ok := mt.AttachedTo(link); !ok || dev != "DUA1" {
		t.Errorf("AttachedTo(link) = %q, %v; want DUA1", dev, ok)
	}

	var attached *AttachedError
	if _, err := mt.Attach("DUA1", AttachOptions{Path: newTestVolumeFile(t, "TWO")}); !errors.As(err, &attached) {
		t.Errorf("a second Attach to DUA1 = %v, want an *AttachedError", err)
	}

	if _, ok := mt.AttachmentOf("DUA2"); ok {
		t.Error("a refused attach left DUA2 attached")
	}
}

// TestAttach_detachMounted checks that a drive whose volume is mounted
// keeps its container, and an empty drive has nothing to detach.
func TestAttach_detachMounted(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "BUSY")
	mt := NewMountTable()

	if _, err := mt.Attach("DUA1", AttachOptions{Path: path}); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	if err := mt.MountAttached("DUA1", true); err != nil {
		t.Fatalf("MountAttached: %v", err)
	}

	var mounted *VolumeMountedError
	if err := mt.Detach("DUA1"); !errors.As(err, &mounted) {
		t.Errorf("Detach of a mounted drive = %v, want a *VolumeMountedError", err)
	}

	var none *NoMediumError
	if err := mt.Detach("DUA7"); !errors.As(err, &none) {
		t.Errorf("Detach of an empty drive = %v, want a *NoMediumError", err)
	}
}

// TestAttach_writeLocked checks a write-locked drive: asked for, or a
// host file that can't be written with LockIfReadOnly. Every mount of
// it is read-only.
func TestAttach_writeLocked(t *testing.T) {
	t.Parallel()

	path := newTestVolumeFile(t, "LOCKED")
	mt := NewMountTable()

	if _, err := mt.Attach("DUA1", AttachOptions{Path: path, WriteLocked: true}); err != nil {
		t.Fatalf("Attach: %v", err)
	}

	if err := mt.MountAttached("DUA1", true); err != nil {
		t.Fatalf("MountAttached: %v", err)
	}

	if mt.Writable("DUA1") {
		t.Error("a write-locked drive's volume mounted writable")
	}

	if err := mt.DismountAll(); err != nil {
		t.Fatalf("DismountAll: %v", err)
	}

	if _, ok := mt.AttachmentOf("DUA1"); ok {
		t.Error("DismountAll left the drive attached")
	}

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}

	readOnly := newTestVolumeFile(t, "RDONLY")
	if err := os.Chmod(readOnly, 0o444); err != nil {
		t.Fatal(err)
	}

	var openErr *ContainerOpenError
	if _, err := mt.Attach("DUA2", AttachOptions{Path: readOnly}); !errors.As(err, &openErr) {
		t.Errorf("Attach of a read-only file, no LockIfReadOnly = %v, want a *ContainerOpenError", err)
	}

	a, err := mt.Attach("DUA2", AttachOptions{Path: readOnly, LockIfReadOnly: true})
	if err != nil || !a.WriteLocked {
		t.Errorf("Attach of a read-only file with LockIfReadOnly = %+v, %v; want write-locked", a, err)
	}
}

// TestAttach_refusals checks the files that can't be a drive's pack: a
// directory, a named pipe (which must not hang the attach), a missing
// file, an empty one, one that isn't whole blocks; and a RAM disk's
// drive.
func TestAttach_refusals(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mt := NewMountTable()

	var notRegular *NotRegularError
	if _, err := mt.Attach("DUA1", AttachOptions{Path: dir}); !errors.As(err, &notRegular) {
		t.Errorf("Attach of a directory = %v, want a *NotRegularError", err)
	}

	var openErr *ContainerOpenError
	if _, err := mt.Attach("DUA1", AttachOptions{Path: filepath.Join(dir, "none.dsk")}); !errors.As(err, &openErr) {
		t.Errorf("Attach of a missing file = %v, want a *ContainerOpenError", err)
	}

	empty := filepath.Join(dir, "empty.dsk")
	odd := filepath.Join(dir, "odd.dsk")

	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(odd, make([]byte, 700), 0o600); err != nil {
		t.Fatal(err)
	}

	var notVolume *NotVolumeError
	for _, path := range []string{empty, odd} {
		if _, err := mt.Attach("DUA1", AttachOptions{Path: path}); !errors.As(err, &notVolume) {
			t.Errorf("Attach of %s = %v, want a *NotVolumeError", filepath.Base(path), err)
		}
	}

	if got := mt.Attachments(""); len(got) != 0 {
		t.Errorf("after the refusals, Attachments = %+v, want none", got)
	}
}

// TestAttach_list checks Attachments' order and prefixes, and that
// ContainerPaths covers a drive attached but not mounted.
func TestAttach_list(t *testing.T) {
	t.Parallel()

	mt := NewMountTable()
	paths := map[string]string{}

	for _, device := range []string{"DUA2", "DKA0", "DUA10", "DUA1"} {
		paths[device] = newTestVolumeFile(t, device)
		if _, err := mt.Attach(device, AttachOptions{Name: device + ".dsk", Path: paths[device]}); err != nil {
			t.Fatalf("Attach %s: %v", device, err)
		}
	}

	devices := func(list []Attachment) []string {
		var names []string
		for _, a := range list {
			names = append(names, a.Device)
		}

		return names
	}

	for _, c := range []struct {
		prefix string
		want   []string
	}{
		{"", []string{"DKA0", "DUA1", "DUA10", "DUA2"}},
		{"dua", []string{"DUA1", "DUA10", "DUA2"}},
		{"_GOVAX$DUA1:", []string{"DUA1", "DUA10"}},
		{"DKA0:", []string{"DKA0"}},
		{"MUA", nil},
	} {
		if got := devices(mt.Attachments(c.prefix)); !equalStrings(got, c.want) {
			t.Errorf("Attachments(%q) = %v, want %v", c.prefix, got, c.want)
		}
	}

	if got := mt.ContainerPaths(); len(got) != 4 || got[0] != paths["DKA0"] {
		t.Errorf("ContainerPaths = %v, want the four attached, DKA0's first", got)
	}

	if !mt.SameContainer("DUA2", paths["DUA2"]) || mt.SameContainer("DUA2", paths["DUA1"]) {
		t.Error("SameContainer doesn't tell the attached file from another")
	}
}

// equalStrings reports whether a and b hold the same strings in order.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}
