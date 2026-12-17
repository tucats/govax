package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/containerlist"
)

// The modes of govax's host files (docs/SECURITY.md, finding S1-11).
//
// A multiuser system's host files hold what its users trust it with: the
// authorization file's password hashes, every file on a volume in its
// container, the SSH and web keys, the histories of what was typed. Any
// host account that may read them may read all of that, and one that may
// write them may change it. govax makes its files owner-only, but a file
// an older govax made, or one copied in, or a umask, can leave one open
// to the host's group or others.
//
// So a multiuser system checks at its start, before anyone can log in:
//
//   - the profile directory, ~/.govax, and the files in it (the profiles);
//   - the profile's root, and everything in it, at any depth;
//   - the authorization file, the queue file, and every container mounted
//     at the start (the system volume's among them), wherever they are.
//
// What govax keeps (the profile directory and the root, and what is in
// them) is govax's to repair: a directory that the group or others may
// use is made 0700, and a file 0600 (its owner's execute bit kept),
// and each repair is told to the operator. A file elsewhere, one the
// configuration names outside the root, may be shared on purpose, so it
// is only reported, unless the operator gives --repair-permissions,
// which repairs it too. Links are left alone, and so is what the host
// won't let govax change (another account's file): each is reported.

// repairPermissions is --repair-permissions's value.
var repairPermissions bool

// repairPermissionsOption is --repair-permissions's entry in the grammar.
var repairPermissionsOption = cli.Option{
	LongName:    "repair-permissions",
	Description: "In a multiuser system, make every host file it uses owner-only at its start, those outside its root too",
	OptionType:  cli.BooleanType,
	Action: func(c *cli.Context) error {
		repairPermissions = c.Boolean("repair-permissions")

		return nil
	},
}

// hostPlace is a host file or directory whose mode is checked.
type hostPlace struct {
	path string

	// tree is true for a directory whose contents are checked too, at
	// every depth; false for a directory whose files alone are, or for a
	// file.
	tree bool

	// own is true for govax's own places, repaired without being asked.
	own bool
}

// openBits are the mode bits that let the host's group or others use a
// file or directory.
const openBits fs.FileMode = 0o077

// checkHostModes checks each place in places (and, for a directory, what
// it holds) and writes what it finds to out: a %GOVAX-I-MODEFIXED line for
// each repair, a %GOVAX-W-HOSTMODE line for each place left open. repair
// is --repair-permissions: a place not govax's own is repaired too. A
// place that doesn't exist is passed over; one that is listed twice, or
// lies in another place, is checked once.
func checkHostModes(out io.Writer, places []hostPlace, repair bool) {
	seen := map[string]bool{}

	check := func(path string, info fs.FileInfo, own bool) {
		if seen[path] {
			return
		}

		seen[path] = true
		checkHostMode(out, path, info, own || repair)
	}

	for _, place := range places {
		path, err := filepath.Abs(place.path)
		if err != nil || place.path == "" {
			continue
		}

		info, err := os.Lstat(path)
		if err != nil {
			continue
		}

		check(path, info, place.own)

		if !info.IsDir() {
			continue
		}

		_ = filepath.WalkDir(path, func(inner string, d fs.DirEntry, err error) error {
			if err != nil || inner == path {
				return nil
			}

			if info, err := d.Info(); err == nil {
				check(inner, info, place.own)
			}

			// A directory in one whose files alone are checked is checked
			// itself, but not what it holds.
			if d.IsDir() && !place.tree {
				return filepath.SkipDir
			}

			return nil
		})
	}
}

// checkHostMode is checkHostModes' check of one place, path, whose
// Lstat is info, repairing it if repair is true.
func checkHostMode(out io.Writer, path string, info fs.FileInfo, repair bool) {
	mode := info.Mode()

	switch {
	case mode&fs.ModeSymlink != 0:
		// A link's own mode means nothing, and its target is checked
		// where it is listed, if it is.
		return
	case !mode.IsDir() && !mode.IsRegular():
		return
	case mode.Perm()&openBits == 0:
		return
	}

	want := wantedMode(mode)

	if !repair {
		fmt.Fprintf(out, "%%GOVAX-W-HOSTMODE, %s is %04o: other host accounts may use it; "+
			"make it %04o, or give --repair-permissions\n", path, mode.Perm(), want)

		return
	}

	if err := os.Chmod(path, want); err != nil {
		reason := err.Error()

		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			reason = pathErr.Err.Error()
		}

		fmt.Fprintf(out, "%%GOVAX-W-HOSTMODE, %s is %04o: other host accounts may use it, "+
			"and it can't be made %04o: %s\n", path, mode.Perm(), want, reason)

		return
	}

	fmt.Fprintf(out, "%%GOVAX-I-MODEFIXED, %s was %04o, and is now %04o\n", path, mode.Perm(), want)
}

// wantedMode is the owner-only mode for a place whose mode is mode: 0700
// for a directory, and a file's owner bits alone.
func wantedMode(mode fs.FileMode) fs.FileMode {
	if mode.IsDir() {
		return 0o700
	}

	return mode.Perm() &^ openBits
}

// hostModePlaces are a multiuser system's places to check (this file's
// opening comment): profileDir and root govax's own, the rest (the
// authorization file, the queue file, the mounted containers) its own
// when they are in one of those.
func hostModePlaces(profileDir, root string, files []string) []hostPlace {
	places := []hostPlace{
		{path: profileDir, own: true},
		{path: root, tree: true, own: true},
	}

	for _, file := range files {
		places = append(places, hostPlace{path: file, own: within(file, profileDir) || within(file, root)})
	}

	return places
}

// within reports whether path is dir or lies in it.
func within(path, dir string) bool {
	if path == "" || dir == "" {
		return false
	}

	p, errP := filepath.Abs(path)
	d, errD := filepath.Abs(dir)

	if errP != nil || errD != nil {
		return false
	}

	rel, err := filepath.Rel(d, p)

	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// multiuserHostFiles are c's host files besides the root's contents: the
// authorization file, the queue file, and the containers mounted now.
func multiuserHostFiles(c *console.Console) []string {
	sys := c.RTL.System
	files := []string{sys.AuthorizationFile()}

	if q := sys.QueueManager(); q != nil {
		files = append(files, q.Path())
	}

	if c.Mounts != nil {
		files = append(files, c.Mounts.ContainerPaths()...)
	}

	return append(files, listedContainers(c.HostRoot)...)
}

// listedContainers are the containers root's containers.json lists that
// exist (docs/planning/PHASE-191 - containers and devices.md, Decision
// 6), whose modes a multiuser start checks as it checks the mounted
// ones'; the list itself is in the root, checked with it. A list that
// can't be used is reported when it is used, not here.
func listedContainers(root string) []string {
	list, err := containerlist.Load(root)
	if err != nil {
		return nil
	}

	var files []string

	for _, e := range list.Entries() {
		if _, err := os.Stat(e.Path); err == nil {
			files = append(files, e.Path)
		}
	}

	return files
}

// profileDirectoryOrNone is profileDirectory, or "" when the home
// directory isn't known, or in a test (rootOverride set), whose profile
// directory is the user's own.
func profileDirectoryOrNone() string {
	if rootOverride != "" {
		return ""
	}

	dir, err := profileDirectory()
	if err != nil {
		return ""
	}

	return dir
}
