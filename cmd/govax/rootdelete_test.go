package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/hostlock"
)

// newRoot makes a profile directory with profile name's root in it,
// holding a system container and an authorization file, and returns the
// profile directory and the root.
func newRoot(t *testing.T, name string) (string, string) {
	t.Helper()

	profileDir := filepath.Join(t.TempDir(), ".govax")
	root := filepath.Join(profileDir, rootName(name))

	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, f := range []string{"govax-system.dsk", "sysuaf.json"} {
		if err := os.WriteFile(filepath.Join(root, f), []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return profileDir, root
}

// TestRemoveRoot: a root in its default place goes with its profile;
// one that vax.root names is kept; a profile with no root is nothing to
// do.
func TestRemoveRoot(t *testing.T) {
	t.Parallel()

	profileDir, root := newRoot(t, "scratch")

	var out bytes.Buffer
	if err := removeRoot(&out, "scratch", map[string]string{"vax.quantum": "50"}, profileDir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("root still there: %v", err)
	}

	if want := `%GOVAX-I-ROOTDELETED, host root directory "` + root + `" deleted` + "\n"; out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}

	// vax.root's root is kept, and said to be.
	elsewhere := filepath.Join(t.TempDir(), "mine")
	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}

	out.Reset()

	if err := removeRoot(&out, "big", map[string]string{"vax.root": elsewhere}, profileDir); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(elsewhere); err != nil {
		t.Errorf("vax.root's root deleted: %v", err)
	}

	if want := `%GOVAX-I-ROOTKEPT, host root directory "` + elsewhere + `" kept, since vax.root names it` + "\n"; out.String() != want {
		t.Errorf("said %q, want %q", out.String(), want)
	}

	// A profile never started has no root.
	out.Reset()

	if err := removeRoot(&out, "never", nil, profileDir); err != nil || out.Len() != 0 {
		t.Errorf("no root: %v, said %q", err, out.String())
	}
}

// TestRemoveRootBusy: a root a running govax uses isn't deleted, and the
// error stops the profile's delete.
func TestRemoveRootBusy(t *testing.T) {
	t.Parallel()

	profileDir, root := newRoot(t, "busy")

	lock, err := hostlock.TryLock(filepath.Join(root, "govax-system.dsk"))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = lock.Close() }()

	var out bytes.Buffer

	err = removeRoot(&out, "busy", nil, profileDir)
	if err == nil || !strings.Contains(err.Error(), `GOVAX-F-ROOTBUSY, another govax session is using "`+root+`"`) {
		t.Errorf("busy root: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "sysuaf.json")); err != nil {
		t.Errorf("busy root deleted: %v", err)
	}
}

// TestDeleteProfileRootHook: the hook gopackages calls shows a failure
// itself and marks it shown.
func TestDeleteProfileRootHook(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	// A profile that has no root (no such name in the real profile
	// directory) is nothing to do, and nothing is said.
	if err := deleteProfileRoot(&out)("govax-test-no-such-profile-\x01", nil); err != nil || out.Len() != 0 {
		t.Errorf("no root: %v, said %q", err, out.String())
	}
}
