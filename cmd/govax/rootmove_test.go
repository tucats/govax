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

// oldProfileDir makes a profile directory as a govax before roots left
// it: the files named, each holding its own name, and the profiles.
func oldProfileDir(t *testing.T, names ...string) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), ".govax")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, name := range append(names, "govax.json") {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// settingsOf is a profile's settings, from a map.
func settingsOf(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

// TestRootMove: the default profile's new root takes its system from the
// profile directory, each file announced, the lock files beside them
// deleted, and the profiles and anything else left where they were.
func TestRootMove(t *testing.T) {
	t.Parallel()

	dir := oldProfileDir(t, "govax-system.dsk", "govax-system.dsk.old", "sysuaf.json", "sysuaf.json.lock",
		"qman.json", "qman.json.lock", "qman.json.manager", "ssh_host_ed25519_key", "ssh_host_ed25519_key.pub",
		"history.txt", "debug_history.txt", "asm_history.txt", "notes.txt")
	root := filepath.Join(dir, "default_root")

	var out bytes.Buffer
	if err := makeRoot(&out, root, dir, &rootSource{dir: dir, setting: settingsOf(nil)}); err != nil {
		t.Fatal(err)
	}

	quoted := `"` + dir + `"`
	want := `%GOVAX-I-ROOT, host root directory is "` + root + `"` + "\n"

	for _, name := range []string{"govax-system.dsk", "govax-system.dsk.old", "sysuaf.json", "qman.json",
		"ssh_host_ed25519_key", "ssh_host_ed25519_key.pub", "history.txt", "debug_history.txt", "asm_history.txt"} {
		want += `%GOVAX-I-ROOTMOVED, moved "` + name + `" from ` + quoted + "\n"

		if data, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(data) != name {
			t.Errorf("%s in the root: %q, %v", name, data, err)
		}

		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still in the profile directory: %v", name, err)
		}
	}

	if out.String() != want {
		t.Errorf("said\n%s\nwant\n%s", out.String(), want)
	}

	for _, name := range []string{"sysuaf.json.lock", "qman.json.lock", "qman.json.manager"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("lock file %s left: %v", name, err)
		}

		if _, err := os.Stat(filepath.Join(root, name)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("lock file %s moved: %v", name, err)
		}
	}

	for _, name := range []string{"govax.json", "notes.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s not left where it was: %v", name, err)
		}
	}

	// A second start finds the root, and moves nothing more.
	if err := os.WriteFile(filepath.Join(dir, "sysuaf.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	out.Reset()

	if err := makeRoot(&out, root, dir, &rootSource{dir: dir, setting: settingsOf(nil)}); err != nil || out.Len() != 0 {
		t.Errorf("second start: %v, said %q", err, out.String())
	}

	if _, err := os.Stat(filepath.Join(dir, "sysuaf.json")); err != nil {
		t.Errorf("second start moved a file: %v", err)
	}
}

// TestRootMoveKeys: a file the profile names elsewhere with its key was
// never the profile's by default, and stays.
func TestRootMoveKeys(t *testing.T) {
	t.Parallel()

	dir := oldProfileDir(t, "govax-system.dsk", "sysuaf.json", "qman.json")
	root := filepath.Join(dir, "default_root")
	setting := settingsOf(map[string]string{
		"vax.authorization.file": "~/.govax/sysuaf.json",
		"vax.default.system.file": "/vax/system.dsk",
	})

	var out bytes.Buffer
	if err := makeRoot(&out, root, dir, &rootSource{dir: dir, setting: setting}); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"govax-system.dsk", "sysuaf.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s moved: %v", name, err)
		}
	}

	if _, err := os.Stat(filepath.Join(root, "qman.json")); err != nil {
		t.Errorf("qman.json not moved: %v", err)
	}

	if strings.Count(out.String(), "ROOTMOVED") != 1 {
		t.Errorf("said %q", out.String())
	}
}

// TestRootMoveBusy: a govax that still runs on the old files (it holds
// the system container's lock, or the queue manager's) stops the new
// one before it makes the root or moves a file.
func TestRootMoveBusy(t *testing.T) {
	t.Parallel()

	for _, held := range []string{"govax-system.dsk", "qman.json.manager"} {
		dir := oldProfileDir(t, "govax-system.dsk", "sysuaf.json", "qman.json", "qman.json.manager")
		root := filepath.Join(dir, "default_root")

		lock, err := hostlock.TryLock(filepath.Join(dir, held))
		if err != nil {
			t.Fatal(err)
		}

		var out bytes.Buffer

		err = makeRoot(&out, root, dir, &rootSource{dir: dir, setting: settingsOf(nil)})
		_ = lock.Close()

		if err == nil || !strings.Contains(err.Error(),
			`GOVAX-F-ROOTBUSY, another govax session is using "`+dir+`" - end it first`) {
			t.Errorf("%s held: %v", held, err)
		}

		if _, err := os.Stat(root); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s held: the root was made", held)
		}

		if _, err := os.Stat(filepath.Join(dir, "sysuaf.json")); err != nil {
			t.Errorf("%s held: a file moved", held)
		}

		// Once the other session has ended, the move happens whole.
		if err := makeRoot(&out, root, dir, &rootSource{dir: dir, setting: settingsOf(nil)}); err != nil {
			t.Fatal(err)
		}

		if _, err := os.Stat(filepath.Join(root, "govax-system.dsk")); err != nil {
			t.Errorf("%s held, then let go: not moved: %v", held, err)
		}
	}
}

// TestMoveFileCopy: a file that can't be renamed (as across file
// systems) is copied, with its mode, and then deleted; one that can't be
// copied either stays where it was.
func TestMoveFileCopy(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	from := filepath.Join(dir, "a")

	if err := os.WriteFile(from, []byte("data"), 0o640); err != nil {
		t.Fatal(err)
	}

	if err := copyFile(from, filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Join(dir, "b"))
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("copy's mode: %v, %v", info, err)
	}

	// The target's directory isn't there: neither a rename nor a copy
	// can make it, and the file stays.
	if err := moveFile(from, filepath.Join(dir, "none", "a")); err == nil {
		t.Error("a move into no directory worked")
	}

	if _, err := os.Stat(from); err != nil {
		t.Errorf("a failed move lost the file: %v", err)
	}
}

// TestRootNotMoved: a file that can't be moved is reported, with RMS's
// reason, and left where it was; the others still move.
func TestRootNotMoved(t *testing.T) {
	t.Parallel()

	dir := oldProfileDir(t, "sysuaf.json", "qman.json")
	root := filepath.Join(dir, "default_root")

	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}

	// A directory in the root where sysuaf.json would go: neither a
	// rename nor a copy can put the file there.
	if err := os.MkdirAll(filepath.Join(root, "sysuaf.json", "x"), 0o700); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer

	s := rootSource{dir: dir, setting: settingsOf(nil)}
	s.move(&out, root, s.files())

	text := out.String()
	if !strings.Contains(text, `%GOVAX-W-ROOTNOTMOVED, "sysuaf.json" was not moved from "`+dir+`"`+"\n-RMS-") ||
		!strings.Contains(text, `%GOVAX-I-ROOTMOVED, moved "qman.json" from "`+dir+`"`) {
		t.Errorf("said\n%s", text)
	}

	if _, err := os.Stat(filepath.Join(dir, "sysuaf.json")); err != nil {
		t.Errorf("the file that couldn't move was lost: %v", err)
	}
}
