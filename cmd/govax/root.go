package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/hfs"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/hostpath"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmserrors"
)

// A profile's root (docs/planning/PHASE-173 - profile roots.md): the host
// directory that holds one govax system's own files, so that two systems
// one user runs, each from a profile of its own (--profile), never share
// a file. The root holds the system volume's container, the authorization
// file, the queue file, the SSH host key, and the prompt histories kept
// on the host, each unless a configuration key names another place for
// it. gopackages keeps the profiles themselves in the profile directory,
// ~/.govax, and they stay there.
//
// vax.root names the root; with none, it is PROFILE_root in the profile
// directory: ~/.govax/default_root for the default profile. ensureRoot
// finds it as govax starts, and makes it if it isn't there.

// rootKey is the configuration key that names a profile's root.
const rootKey = "vax.root"

// defaultProfileName is the default profile's name, gopackages' when
// --profile names none.
const defaultProfileName = "default"

// rootSuffix follows the profile's name in a root's default name.
const rootSuffix = "_root"

// rootDirMode is a root's mode: only its owner may use it, since the
// authorization file in it holds the password hashes.
const rootDirMode = 0o700

// rootLockName is the lock file, in the profile directory, that a start
// holds while it makes a root (and moves files into it), so that two
// sessions starting at once don't both make it (Decision 5).
const rootLockName = "root.lock"

// The names of the files a root holds by default.
const (
	hostKeyName        = "ssh_host_ed25519_key"
	consoleHistoryName = "history.txt"
)

// rootOverride, when set, is the root in place of vax.root's and the
// default: the tests' (TestMain), never the author's own.
var rootOverride string

// hostRoot is this run's root, as ensureRoot found it; "" until then.
var hostRoot string

// profileDirectory is the directory gopackages keeps the profiles in:
// ~/.govax.
func profileDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", vmserrors.Reason("the home directory isn't known")
	}

	return filepath.Join(home, settings.ProfileDirectory), nil
}

// rootName is the default root's name for profile: the profile's name,
// made safe as a file's name (profileFileName), then "_root".
func rootName(profile string) string {
	return profileFileName(profile) + rootSuffix
}

// rootPath is the root for profile given vax.root's value (setting) and
// the profile directory: the setting, a leading "~/" the home directory
// and a relative path from the profile directory, or, with no setting,
// the profile's default root in the profile directory.
func rootPath(setting, profileDir, profile string) (string, error) {
	setting = strings.TrimSpace(setting)
	if setting == "" {
		return filepath.Join(profileDir, rootName(profile)), nil
	}

	path, err := hostpath.Expand(setting)
	if err != nil {
		return "", vmserrors.Reason(err.Error())
	}

	if !filepath.IsAbs(path) {
		path = filepath.Join(profileDir, path)
	}

	return filepath.Clean(path), nil
}

// ensureRoot finds this run's root (rootOverride, vax.root, or the
// profile's default), makes it if it isn't there, and records it as
// hostRoot. A root it makes is announced on out (GOVAX-I-ROOT); one it
// can't make stops govax, its message (GOVAX-F-ROOTFAIL) shown on out.
func ensureRoot(out io.Writer) error {
	// A test's root (TestMain sets hostRoot to it as well, so that the
	// tests that run govax at once don't all write it).
	if rootOverride != "" {
		if hostRoot != rootOverride {
			hostRoot = rootOverride
		}

		return nil
	}

	profileDir, err := profileDirectory()
	if err != nil {
		return startupFailure(out, vmserrors.Wrap(vmserrors.GOVAX_ROOTFAIL, err, rms.QuoteHost("~/"+settings.ProfileDirectory)))
	}

	path, err := rootPath(settings.Get(rootKey), profileDir, settings.ProfileName)
	if err != nil {
		return startupFailure(out, vmserrors.Wrap(vmserrors.GOVAX_ROOTFAIL, err, rms.QuoteHost(settings.Get(rootKey))))
	}

	// The default profile's new root takes the system that was in the
	// profile directory before there were roots (rootmove.go).
	var from *rootSource
	if settings.ProfileName == defaultProfileName {
		from = &rootSource{dir: profileDir, setting: settings.Get}
	}

	if err := makeRoot(out, path, profileDir, from); err != nil {
		return startupFailure(out, err)
	}

	hostRoot = path

	return nil
}

// makeRoot makes the root at path, unless a directory is there already,
// and announces it on out. profileDir is the profile directory, where
// the lock that keeps two starts from both making it is. from, if not
// nil, is where the new root's files come from: they are moved into it,
// unless a running govax holds them, when no root is made (ROOTBUSY).
func makeRoot(out io.Writer, path, profileDir string, from *rootSource) error {
	if made, err := rootExists(path); made || err != nil {
		return err
	}

	// Another govax may be making it at this moment: the lock waits for
	// it, and then the root is found made.
	if err := os.MkdirAll(profileDir, rootDirMode); err != nil {
		return rootFailure(path, err)
	}

	lock, err := hostlock.Wait(filepath.Join(profileDir, rootLockName))
	if err != nil {
		return rootFailure(path, err)
	}

	defer func() { _ = lock.Close() }()

	if made, err := rootExists(path); made || err != nil {
		return err
	}

	var files []rootFile

	if from != nil {
		files = from.files()

		held, err := from.hold(files)
		if err != nil {
			return err
		}

		defer closeLocks(held)
	}

	if err := os.MkdirAll(path, rootDirMode); err != nil {
		return rootFailure(path, err)
	}

	fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_ROOT, rms.QuoteHost(path)).Error())

	if from != nil {
		from.move(out, path, files)
	}

	return nil
}

// rootExists reports whether the root at path is there: a directory is,
// nothing is not, and anything else is GOVAX-F-ROOTFAIL.
func rootExists(path string) (bool, error) {
	info, err := os.Stat(path)

	switch {
	case err == nil && info.IsDir():
		return true, nil
	case err == nil:
		return false, rootFailure(path, vmserrors.Reason("a file of that name is not a directory"))
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, rootFailure(path, err)
	}
}

// rootFailure is GOVAX-F-ROOTFAIL for the root at path, with why on its
// second line: a Reason as it is, a host error as RMS's condition.
func rootFailure(path string, why error) error {
	var reason vmserrors.Reason
	if !errors.As(why, &reason) {
		why = rms.Explain(why, true)
	}

	return vmserrors.Wrap(vmserrors.GOVAX_ROOTFAIL, why, rms.QuoteHost(path))
}

// startupFailure shows err, a message that stops govax as it starts, on
// out, and returns it marked as shown.
func startupFailure(out io.Writer, err error) error {
	fmt.Fprintln(out, "%"+err.Error())

	return vmserrors.InhibitMessage(err)
}

// fromRoot is a host path a configuration key gives, as govax uses it
// (Decision 8): a leading "~" a home directory (internal/hostpath), and
// a relative path from this run's root.
func fromRoot(path string) (string, error) {
	return hfs.FromRoot(hostRoot, path)
}

// profileFileName is the profile's name as a part of a host file's name:
// each character other than a letter, a digit, "-", "_", or "." made
// "_", so that the name can't reach another directory.
func profileFileName(profile string) string {
	var b strings.Builder

	for _, r := range profile {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}

	return b.String()
}

// inRoot is the host path of the file name in this run's root.
func inRoot(name string) string {
	return filepath.Join(hostRoot, name)
}

// The defaults, in the root, of the files a key may name elsewhere.
func defaultSystemFile() string        { return inRoot(dclcmd.SystemFileName) }
func defaultAuthorizationFile() string { return inRoot(uaf.DefaultName) }
func defaultQueueFile() string         { return inRoot(jobqueue.DefaultName) }
func defaultHostKey() string           { return inRoot(hostKeyName) }
