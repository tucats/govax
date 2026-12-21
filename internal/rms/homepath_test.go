package rms

import (
	"path/filepath"
	"testing"
)

// fakeHome points the user's home directory at a temporary one for the
// test: $HOME on macOS and Linux, %USERPROFILE% on Windows. A test that
// calls it can't run in parallel (t.Setenv).
func fakeHome(t *testing.T) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	return home
}

// TestHomePaths: a host name with a leading "~" is in the home
// directory, wherever RMS meets one: a file name placed on the host
// (Side, and so Locate), INITIALIZE/CONTAINER's container, and a
// container put in a drive.
func TestHomePaths(t *testing.T) {
	home := fakeHome(t)
	s := newLocateSession(t)

	for name, want := range map[string]string{
		"~/notes.txt":     filepath.Join(home, "notes.txt"),
		"~/src/hello.mar": filepath.Join(home, "src", "hello.mar"),
		"src/~/x":         "src/~/x",
	} {
		loc, err := s.Locate(name, false)
		if err != nil || !loc.Host || loc.Name != want {
			t.Errorf("Locate(%q) = %+v, %v; want the host file %s", name, loc, err, want)
		}
	}

	// /HOST, whatever the name looks like.
	if loc, err := s.Locate("~", true); err != nil || loc.Name != home {
		t.Errorf("Locate(~, /HOST) = %+v, %v; want %s", loc, err, home)
	}

	if err := InitializeContainer("~/work.dsk", 400, "WORK", 0, ""); err != nil {
		t.Fatalf("InitializeContainer(~/work.dsk): %v", err)
	}

	mt := NewMountTable()

	a, err := mt.Attach("DUA1:", AttachOptions{Name: "~/work.dsk", Path: "~/work.dsk"})
	if err != nil {
		t.Fatalf("Attach(~/work.dsk): %v", err)
	}

	if a.Path != filepath.Join(home, "work.dsk") {
		t.Errorf("the attachment's path %q, want the home directory's work.dsk", a.Path)
	}

	if err := mt.MountAttached("DUA1", false); err != nil {
		t.Fatalf("MountAttached: %v", err)
	}

	if label, _ := mt.VolumeLabel("DUA1"); label != "WORK" {
		t.Errorf("label %q, want WORK", label)
	}

	_ = mt.Dismount("DUA1")
	_ = mt.Detach("DUA1")
}
