package rms

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestInitializeContainerMode: a new container is its owner's alone
// (0600), whatever the umask; one that exists, initialized again, keeps
// the mode its owner gave it (docs/SECURITY.md, finding S1-11).
func TestInitializeContainerMode(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fresh := filepath.Join(dir, "new.dsk")

	if err := InitializeContainer(fresh, 400, testVolumnName, 0, "RD54"); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Stat(fresh); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("a new container's mode is %v (%v), want 0600", info.Mode().Perm(), err)
	}

	shared := filepath.Join(dir, "shared.dsk")
	if err := os.WriteFile(shared, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Chmod(shared, 0o640); err != nil {
		t.Fatal(err)
	}

	if err := InitializeContainer(shared, 400, testVolumnName, 0, "RD54"); err != nil {
		t.Fatal(err)
	}

	if info, err := os.Stat(shared); err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("an existing container's mode is %v (%v), want 0640, as it was", info.Mode().Perm(), err)
	}
}

// TestContainerPaths: the containers mounted, in device order, and no
// RAM disk's volume.
func TestContainerPaths(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mt := NewMountTable()

	for _, m := range []struct{ device, name string }{{"DUA1", "b.dsk"}, {"DUA0", "a.dsk"}} {
		path := filepath.Join(dir, m.name)
		if err := InitializeContainer(path, 400, testVolumnName, 0, "RD54"); err != nil {
			t.Fatal(err)
		}

		if err := mt.Mount(m.device, path, false); err != nil {
			t.Fatal(err)
		}
	}

	want := []string{filepath.Join(dir, "a.dsk"), filepath.Join(dir, "b.dsk")}
	if got := mt.ContainerPaths(); !slices.Equal(got, want) {
		t.Errorf("ContainerPaths() = %q, want %q", got, want)
	}
}
