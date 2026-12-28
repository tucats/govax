package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostprint"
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

// modeFixture makes path, a file (or with dir a directory) of the given
// mode, with its parents.
func modeFixture(t *testing.T, path string, mode fs.FileMode, dir bool) string {
	t.Helper()

	if dir {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// Chmod, not the mode given to the call that made it: the umask
	// would take bits away.
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestCheckHostDirectories: a place's mode isn't the whole of who may
// change it (docs/SECURITY.md, finding S6-6). A directory above a place
// that the group or others may write lets them replace the place, a
// container of mode 0600 too, and is reported, and never changed, even
// with --repair-permissions; a sticky one (as /tmp is) and one only its
// owner may write are not.
func TestCheckHostDirectories(t *testing.T) {
	t.Parallel()

	account := thisAccount()
	if !account.known {
		t.Skip("this host has no user ids")
	}

	base := t.TempDir()
	root := modeFixture(t, filepath.Join(base, "root"), 0o700, true)

	open := modeFixture(t, filepath.Join(base, "open"), 0o777, true)
	sticky := modeFixture(t, filepath.Join(base, "sticky"), 0o777|fs.ModeSticky, true)
	closed := modeFixture(t, filepath.Join(base, "closed"), 0o755, true)

	inOpen := modeFixture(t, filepath.Join(open, "deep", "a.dsk"), 0o600, false)
	inSticky := modeFixture(t, filepath.Join(sticky, "b.dsk"), 0o600, false)
	inClosed := modeFixture(t, filepath.Join(closed, "c.dsk"), 0o600, false)
	second := modeFixture(t, filepath.Join(open, "deep", "d.dsk"), 0o600, false)

	for _, repair := range []bool{false, true} {
		var out bytes.Buffer

		checkHostModesAs(&out, hostModePlaces("", root, []string{inOpen, inSticky, inClosed, second}), repair, account)

		text := out.String()

		want := "%GOVAX-W-HOSTDIR, " + open + ", which holds " + inOpen + ", is 0777: other host accounts may replace what it holds\n"
		if text != want {
			t.Errorf("repair %v: the report is\n%s\nwant\n%s", repair, text, want)
		}

		if info, err := os.Stat(open); err != nil || info.Mode().Perm() != 0o777 {
			t.Errorf("repair %v: the directory, not govax's, was changed: %v, %v", repair, info.Mode(), err)
		}
	}
}

// TestCheckHostOwners: a place that belongs to another host account is
// that account's to change whatever its mode, and so is what a directory
// of another account's holds (finding S6-6). The test's files are its
// own, so it runs the check as the next user id, to whom they are
// another's: each place is reported, and the directory that holds them;
// the directories above that, root's or the test's own account's, are
// reported only when they are that account's.
func TestCheckHostOwners(t *testing.T) {
	t.Parallel()

	account := thisAccount()
	if !account.known {
		t.Skip("this host has no user ids")
	}

	base := t.TempDir()
	root := modeFixture(t, filepath.Join(base, "root"), 0o700, true)
	file := modeFixture(t, filepath.Join(root, "sysuaf.json"), 0o600, false)
	outside := modeFixture(t, filepath.Join(base, "elsewhere", "data.dsk"), 0o600, false)

	var out bytes.Buffer

	checkHostModesAs(&out, hostModePlaces("", root, []string{outside}), false, account)

	if out.Len() != 0 {
		t.Errorf("as the files' owner, the check reported:\n%s", &out)
	}

	out.Reset()

	other := hostAccount{uid: account.uid + 1, known: true}
	checkHostModesAs(&out, hostModePlaces("", root, []string{outside}), false, other)

	text := out.String()

	for _, path := range []string{root, file, outside} {
		want := fmt.Sprintf("%%GOVAX-W-HOSTOWNER, %s belongs to another host account (user id %d), which may change it", path, account.uid)
		if !strings.Contains(text, want) {
			t.Errorf("no %q:\n%s", want, text)
		}
	}

	// Run as root, the test's files are root's, which no directory is
	// reported for.
	if account.uid != 0 {
		want := fmt.Sprintf("%%GOVAX-W-HOSTDIR, %s, which holds %s, belongs to another host account (user id %d)",
			filepath.Dir(outside), outside, account.uid)
		if !strings.Contains(text, want) {
			t.Errorf("no %q:\n%s", want, text)
		}
	}

	// A host that doesn't tell owners is asked nothing.
	out.Reset()
	checkHostModesAs(&out, hostModePlaces("", root, []string{outside}), false, hostAccount{})

	if out.Len() != 0 {
		t.Errorf("with no user ids, the check reported:\n%s", &out)
	}
}

// TestHostModeTrees: a tree (the vault's directory) is checked at every
// depth, where a listed directory's own files alone are (a printer's
// queue directory).
func TestHostModeTrees(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	root := modeFixture(t, filepath.Join(base, "root"), 0o700, true)
	vault := modeFixture(t, filepath.Join(base, "vault"), 0o700, true)
	reel := modeFixture(t, filepath.Join(vault, "ALICE", "WEEK01.TAP"), 0o644, false)
	queue := modeFixture(t, filepath.Join(base, "queue"), 0o700, true)
	waiting := modeFixture(t, filepath.Join(queue, "job.txt"), 0o644, false)
	deeper := modeFixture(t, filepath.Join(queue, "kept", "old.txt"), 0o644, false)

	var out bytes.Buffer

	checkHostModesAs(&out, hostModePlaces("", root, []string{queue}, vault), false, thisAccount())

	text := out.String()

	for path, want := range map[string]bool{reel: true, waiting: true, deeper: false} {
		if got := strings.Contains(text, "%GOVAX-W-HOSTMODE, "+path+" is 0644"); got != want {
			t.Errorf("%s reported %v, want %v:\n%s", path, got, want, text)
		}
	}
}

// TestHostStartupProcedure: the startup procedure's host path, for the
// check: a host name from the root when it is relative, and nothing for
// a volume's file or no name.
func TestHostStartupProcedure(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "root")
	abs := filepath.Join(t.TempDir(), "site.com")

	for name, want := range map[string]string{
		"":                             "",
		"DUA0:[SYSTEM.SYSMGR]SITE.COM": "",
		"SYS$MANAGER:SITE.COM":         "",
		abs:                            abs,
		"site/startup.com":             filepath.Join(root, "site", "startup.com"),
	} {
		if got := hostStartupProcedure(root, name); got != want {
			t.Errorf("hostStartupProcedure(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestPrintQueueDirectories: every printer's queue directory is a place
// to check, one a key names and the defaults in the temporary directory.
func TestPrintQueueDirectories(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	named := filepath.Join(t.TempDir(), "lpa2")

	dirs := printQueueDirectories(corevms.PrintHost{
		Settings: func(key string) string {
			if key == hostprint.Key(2, hostprint.FieldQueue) {
				return named
			}

			return ""
		},
		Place: hostprint.Place{Root: root, Profile: "p"},
	})

	if len(dirs) != hostprint.Units || dirs[2] != named {
		t.Fatalf("the directories: %q", dirs)
	}

	if want := filepath.Join(os.TempDir(), hostprint.DefaultQueueName("p", 0)); dirs[0] != want {
		t.Errorf("LPA0's is %q, want %q", dirs[0], want)
	}
}

// TestHostHasModes: the check of modes is for the hosts whose files have
// them; on Windows the start reports once that there is none
// (docs/SECURITY.md, finding S6-7).
func TestHostHasModes(t *testing.T) {
	t.Parallel()

	for goos, want := range map[string]bool{"darwin": true, "linux": true, "freebsd": true, "windows": false} {
		if got := hostHasModes(goos); got != want {
			t.Errorf("hostHasModes(%q) = %v, want %v", goos, got, want)
		}
	}

	if !strings.HasPrefix(noModesNotice, "%GOVAX-I-NOMODECHECK, ") || strings.Contains(noModesNotice, "\n") {
		t.Errorf("the notice isn't one line of a message: %q", noModesNotice)
	}
}
