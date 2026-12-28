package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/containerlist"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/hostowner"
	"github.com/tucats/govax/internal/hostprint"
	"github.com/tucats/govax/internal/rms"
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
//     at the start (the system volume's among them), wherever they are;
//   - the vault's directory and everything in it, the printers' queue
//     directories, a page file on the host, and a startup procedure on
//     the host, which runs as SYSTEM with the host open at every start
//     (finding S6-6).
//
// What govax keeps (the profile directory and the root, and what is in
// them) is govax's to repair: a directory that the group or others may
// use is made 0700, and a file 0600 (its owner's execute bit kept),
// and each repair is told to the operator. A file elsewhere, one the
// configuration names outside the root, may be shared on purpose, so it
// is only reported, unless the operator gives --repair-permissions,
// which repairs it too. Links are left alone, and so is what the host
// won't let govax change (another account's file): each is reported.
//
// A mode says what accounts other than the owner may do, so the check
// asks two more things (finding S6-6), where the host tells who owns a
// file (hostowner):
//
//   - Whose each place is. One that belongs to another host account is
//     that account's to change whatever its mode: %GOVAX-W-HOSTOWNER.
//   - Who may write the directories that hold each place, up to the top
//     of the file system. An account that may write a directory may
//     replace what it holds, a container of mode 0600 too:
//     %GOVAX-W-HOSTDIR for a directory that belongs to an account other
//     than govax's and root's, or that the group or others may write
//     (unless it is sticky, as /tmp is, where only a file's owner may
//     replace it). A directory that isn't govax's is never changed.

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

// hostAccount is the host account that govax's files should belong to:
// its user id, and whether the host has user ids at all.
type hostAccount struct {
	uid   int
	known bool
}

// thisAccount is the account govax runs as.
func thisAccount() hostAccount {
	uid, known := hostowner.User()

	return hostAccount{uid: uid, known: known}
}

// checkHostModes checks each place in places (and, for a directory, what
// it holds) and writes what it finds to out: a %GOVAX-I-MODEFIXED line for
// each repair, a %GOVAX-W-HOSTMODE line for each place left open, a
// %GOVAX-W-HOSTOWNER line for each that belongs to another account, and
// a %GOVAX-W-HOSTDIR line for each directory above a place that another
// account may write. repair is --repair-permissions: a place not govax's
// own is repaired too. A place that doesn't exist is passed over; one
// that is listed twice, or lies in another place, is checked once.
func checkHostModes(out io.Writer, places []hostPlace, repair bool) {
	if !hostHasModes(runtime.GOOS) {
		_, _ = io.WriteString(out, noModesNotice+"\n")

		return
	}

	checkHostModesAs(out, places, repair, thisAccount())
}

// noModesNotice is what a multiuser system's start reports in place of
// the check on a host whose files have no modes.
const noModesNotice = "%GOVAX-I-NOMODECHECK, this host's files have no modes: govax doesn't check who may use its host files; " +
	"protect them with the host's access controls"

// hostHasModes reports whether the files of the host that goos names
// (runtime.GOOS's values) have the owner, group, and others modes that
// the check reads and repairs. Windows' don't: Go reports every file
// that can be written as 0666 there, and its Chmod changes only the
// read-only attribute, so the check would tell of a repair of every file
// at every start and repair nothing (docs/SECURITY.md, finding S6-7).
// The check is skipped there, and the start says so in one line.
func hostHasModes(goos string) bool { return goos != "windows" }

// checkHostModesAs is checkHostModes for a govax that runs as account.
func checkHostModesAs(out io.Writer, places []hostPlace, repair bool, account hostAccount) {
	seen := map[string]bool{}

	check := func(path string, info fs.FileInfo, own bool) {
		if seen[path] {
			return
		}

		seen[path] = true
		checkHostMode(out, path, info, own || repair)
		checkHostOwner(out, path, info, account)
	}

	// The directories above the places are looked at after the places
	// themselves, so that one that is a place too (the profile directory
	// above the root) has been repaired first, and isn't told twice.
	var tops []string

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

		tops = append(tops, path)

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

	for _, path := range tops {
		checkHostAncestors(out, path, account, seen)
	}
}

// checkHostOwner reports a place, path, whose Lstat is info, that
// belongs to a host account other than account. A link is passed over,
// as its mode is.
func checkHostOwner(out io.Writer, path string, info fs.FileInfo, account hostAccount) {
	if !account.known || info.Mode()&fs.ModeSymlink != 0 {
		return
	}

	if owner, other := hostowner.Other(info, account.uid); other {
		fmt.Fprintf(out, "%%GOVAX-W-HOSTOWNER, %s belongs to another host account (user id %d), "+
			"which may change it; make it this account's\n", path, owner)
	}
}

// writableBits are the mode bits that let the host's group or others
// write a directory: make, remove, and rename what it holds.
const writableBits fs.FileMode = 0o022

// checkHostAncestors looks at each directory above path, to the top of
// the file system, and reports one whose contents an account other than
// account and root may replace: one that belongs to such an account, or
// that the group or others may write and that isn't sticky. seen are
// the paths already looked at, added to, so that a directory above
// several places is told once.
func checkHostAncestors(out io.Writer, path string, account hostAccount, seen map[string]bool) {
	for dir := filepath.Dir(path); !seen[dir]; dir = filepath.Dir(dir) {
		seen[dir] = true

		// Stat, not Lstat: a directory reached through a link (macOS's
		// /tmp) is the one the link names.
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			continue
		}

		mode := info.Mode()

		if owner, other := hostowner.Other(info, account.uid); account.known && other && owner != 0 {
			fmt.Fprintf(out, "%%GOVAX-W-HOSTDIR, %s, which holds %s, belongs to another host account (user id %d), "+
				"which may replace what it holds\n", dir, path, owner)
		} else if mode.Perm()&writableBits != 0 && mode&fs.ModeSticky == 0 {
			fmt.Fprintf(out, "%%GOVAX-W-HOSTDIR, %s, which holds %s, is %04o: other host accounts may replace what it holds\n",
				dir, path, mode.Perm())
		}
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
// authorization file, the queue file, the mounted containers, and trees,
// the directories checked at every depth) its own when they are in one
// of those.
func hostModePlaces(profileDir, root string, files []string, trees ...string) []hostPlace {
	places := []hostPlace{
		{path: profileDir, own: true},
		{path: root, tree: true, own: true},
	}

	own := func(path string) bool { return within(path, profileDir) || within(path, root) }

	for _, file := range files {
		places = append(places, hostPlace{path: file, own: own(file)})
	}

	for _, dir := range trees {
		places = append(places, hostPlace{path: dir, tree: true, own: own(dir)})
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
// authorization file, the queue file, the containers mounted now and
// those listed, the printers' queue directories (the files in each), a
// page file on the host, and a startup procedure on the host. Each may
// be anywhere the configuration puts it.
func multiuserHostFiles(c *console.Console) []string {
	sys := c.RTL.System
	files := []string{sys.AuthorizationFile()}

	if q := sys.QueueManager(); q != nil {
		files = append(files, q.Path())
	}

	if c.Mounts != nil {
		files = append(files, c.Mounts.ContainerPaths()...)
	}

	files = append(files, listedContainers(c.HostRoot)...)
	files = append(files, printQueueDirectories(sys.PrintHost)...)

	if path := hostPageFile(c, sys.Sysgen.PageFileName); path != "" {
		files = append(files, path)
	}

	if path := hostStartupProcedure(c.HostRoot, settings.Get(startupProcedureSetting)); path != "" {
		files = append(files, path)
	}

	return files
}

// multiuserHostTrees are c's host directories, besides the root, that
// are checked at every depth: the vault's, which holds a directory of
// reels and disks for each user.
func multiuserHostTrees(c *console.Console) []string {
	if dir := c.RTL.System.VaultConfig.Dir; dir != "" {
		return []string{dir}
	}

	return nil
}

// printQueueDirectories are the host directories in which the printers'
// files wait to print, one for each printer, whether a key names it or
// it is the default in the host's temporary directory. One that no
// print has made yet doesn't exist, and the check passes over it.
func printQueueDirectories(host corevms.PrintHost) []string {
	var dirs []string

	for unit := range hostprint.Units {
		if p, err := hostprint.Resolve(fmt.Sprintf("LPA%d", unit), host.Settings, host.Place); err == nil {
			dirs = append(dirs, p.Directory)
		}
	}

	return dirs
}

// startupProcedureSetting is the configuration key that names the
// operator's own startup procedure, which runs as SYSTEM at each start.
const startupProcedureSetting = "vax.startup.procedure"

// hostStartupProcedure is the host path of the startup procedure that
// name (startupProcedureSetting's value) names, or "" when name is empty
// or names a volume's file. The name's form decides, and a relative path
// is from root, the profile's root, as when the procedure is run.
func hostStartupProcedure(root, name string) string {
	if name == "" || rms.IsODSFileName(name) {
		return ""
	}

	if path, err := hfs.FromRoot(root, name); err == nil {
		return path
	}

	return name
}

// hostPageFile is the host path of the page file that name
// (vax.sysgen.paging.file's value) names, or "" when name is empty or
// names a volume's file, by the rule the page file is opened with
// (rms.Session.OpenPageFile): a name in quotes, or one that RMS takes
// for a host path.
func hostPageFile(c *console.Console, name string) string {
	text := strings.TrimSpace(name)
	quoted := len(text) >= 2 && text[0] == '"' && text[len(text)-1] == '"'

	if quoted {
		text = text[1 : len(text)-1]
	}

	if text == "" || c.ContainerSession == nil {
		return ""
	}

	loc, err := c.ContainerSession.Side(text, quoted)
	if err != nil || !loc.Host {
		return ""
	}

	return loc.Name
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
