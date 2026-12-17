package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckHostModes: govax's own places (the profile directory's files
// and directories, the root at any depth) are made owner-only and each
// repair told; a file elsewhere is only reported, unless repair asks;
// links, and what is already owner-only, are left alone
// (docs/SECURITY.md, finding S1-11).
func TestCheckHostModes(t *testing.T) {
	t.Parallel()

	for _, repair := range []bool{false, true} {
		base := t.TempDir()
		profile := filepath.Join(base, ".govax")
		root := filepath.Join(profile, "default_root")
		other := filepath.Join(base, "elsewhere")

		mk := func(path string, mode fs.FileMode, dir bool) string {
			t.Helper()

			if dir {
				if err := os.MkdirAll(path, 0o700); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}

			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}

			return path
		}

		mk(profile, 0o755, true)
		mk(root, 0o755, true)
		mk(other, 0o755, true)

		profileFile := mk(filepath.Join(profile, "default.json"), 0o644, false)
		history := mk(filepath.Join(root, "history.txt"), 0o644, false)
		volumeDir := mk(filepath.Join(root, "volumes", "work"), 0o755, true)
		container := mk(filepath.Join(volumeDir, "work.dsk"), 0o664, false)
		script := mk(filepath.Join(root, "tool.sh"), 0o755, false)
		tight := mk(filepath.Join(root, "sysuaf.json"), 0o600, false)
		outside := mk(filepath.Join(other, "data.dsk"), 0o644, false)

		link := filepath.Join(root, "link.dsk")
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}

		var out bytes.Buffer
		checkHostModes(&out, hostModePlaces(profile, root, []string{outside, tight, container}), repair)

		want := map[string]fs.FileMode{
			profile:     0o700,
			profileFile: 0o600,
			root:        0o700,
			history:     0o600,
			volumeDir:   0o700,
			container:   0o600,
			script:      0o700,
			tight:       0o600,
			outside:     0o644,
		}

		if repair {
			want[outside] = 0o600
		}

		for path, mode := range want {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}

			if info.Mode().Perm() != mode {
				t.Errorf("repair %v: %s is %04o, want %04o\n%s", repair, path, info.Mode().Perm(), mode, &out)
			}
		}

		text := out.String()

		if strings.Contains(text, tight) || strings.Contains(text, link) {
			t.Errorf("repair %v: a place that needed nothing was named:\n%s", repair, text)
		}

		if want := "%GOVAX-I-MODEFIXED, " + history + " was 0644, and is now 0600"; !strings.Contains(text, want) {
			t.Errorf("repair %v: no %q:\n%s", repair, want, text)
		}

		reported := "%GOVAX-W-HOSTMODE, " + outside + " is 0644"
		if strings.Contains(text, reported) == repair {
			t.Errorf("repair %v: the file outside reported %v:\n%s", repair, !repair, text)
		}

		if got := strings.Count(text, "\n"); got != 8 {
			t.Errorf("repair %v: %d lines, want 8, one for each place changed or reported:\n%s", repair, got, text)
		}
	}
}

// TestWithin: a path is within a directory when it is the directory or
// lies in it, not when it merely shares a prefix.
func TestWithin(t *testing.T) {
	t.Parallel()

	cases := []struct {
		path, dir string
		want      bool
	}{
		{"/a/b/c", "/a/b", true},
		{"/a/b", "/a/b", true},
		{"/a/bc", "/a/b", false},
		{"/a", "/a/b", false},
		{"", "/a", false},
		{"/a", "", false},
	}

	for _, c := range cases {
		if got := within(c.path, c.dir); got != c.want {
			t.Errorf("within(%q, %q) = %v, want %v", c.path, c.dir, got, c.want)
		}
	}
}

// TestListedContainers checks that a multiuser start checks the modes of
// the containers containers.json lists, those that exist, and of none
// when the list can't be used.
func TestListedContainers(t *testing.T) {
	root := t.TempDir()
	have := filepath.Join(root, "have.dsk")

	if err := os.WriteFile(have, make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}

	list := filepath.Join(root, "containers.json")
	if err := os.WriteFile(list, []byte(`{"have": "have.dsk", "missing": "missing.dsk"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := listedContainers(root); len(got) != 1 || got[0] != have {
		t.Errorf("listedContainers = %v, want [%s]", got, have)
	}

	if err := os.WriteFile(list, []byte(`["have.dsk"]`), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := listedContainers(root); len(got) != 0 {
		t.Errorf("listedContainers of a list that can't be used = %v, want none", got)
	}

	if got := listedContainers(t.TempDir()); len(got) != 0 {
		t.Errorf("listedContainers with no list = %v, want none", got)
	}
}
