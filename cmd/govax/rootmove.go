package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmserrors"
)

// The move into the default profile's root (docs/planning/PHASE-173 -
// profile roots.md, Decisions 4 and 5). Before there were roots, every
// profile's system was in the profile directory itself, ~/.govax. When
// govax makes the default profile's root, it moves that system into it,
// so that a user's volume, accounts, queues, host key, and histories are
// where the new govax looks for them. Only the default profile's: it is
// the one whose system they were, and another profile starts with a new
// system of its own.

// rootFile is one file the default profile's new root takes from the
// profile directory.
type rootFile struct {
	// name is its name in both directories.
	name string

	// key is the configuration key that names another place for it: a
	// profile that sets the key never took this file by default, so it
	// isn't moved. "" for a file no key names.
	key string

	// locks are the suffixes of the empty lock files beside it, which
	// are deleted once it has moved (a new one is made beside it).
	locks []string

	// held is whether a running govax holds a lock on the file itself
	// (the system container) or on one of its lock files (the queue
	// manager's): if one does, nothing is moved.
	held []string
}

// rootFiles are the files the move takes, in order.
var rootFiles = []rootFile{
	{name: dclcmd.SystemFileName, key: "vax.default.system.file", held: []string{""}},
	{name: dclcmd.SystemFileName + ".old", key: "vax.default.system.file"},
	{name: uaf.DefaultName, key: "vax.authorization.file", locks: []string{".lock"}},
	{name: jobqueue.DefaultName, key: "vax.queue.file", locks: []string{".lock", ".manager"}, held: []string{".manager"}},
	{name: hostKeyName, key: hostKeyKey},
	{name: hostKeyName + ".pub", key: hostKeyKey},
	{name: consoleHistoryName},
	{name: "debug_history.txt"},
	{name: "asm_history.txt"},
}

// rootSource is where a new root's files come from: the profile
// directory, and the profile's settings, which say which files it took
// by default.
type rootSource struct {
	dir     string
	setting func(key string) string
}

// files are the files of rootFiles that the profile took by default and
// that are in the source directory.
func (s rootSource) files() []rootFile {
	var found []rootFile

	for _, f := range rootFiles {
		if f.key != "" && strings.TrimSpace(s.setting(f.key)) != "" {
			continue
		}

		if info, err := os.Lstat(filepath.Join(s.dir, f.name)); err == nil && info.Mode().IsRegular() {
			found = append(found, f)
		}
	}

	return found
}

// hold takes the locks that a running govax holds on files, and keeps
// them while the files move: ROOTBUSY if another session holds one, so
// that nothing moves under it (Decision 5). The caller closes the locks
// it returns.
func (s rootSource) hold(files []rootFile) ([]*hostlock.Lock, error) {
	var locks []*hostlock.Lock

	for _, f := range files {
		for _, suffix := range f.held {
			lock, err := hostlock.TryLock(filepath.Join(s.dir, f.name+suffix))

			switch {
			case err == nil:
				locks = append(locks, lock)

				continue
			case errors.Is(err, fs.ErrNotExist):
				continue
			}

			closeLocks(locks)

			if errors.Is(err, hostlock.ErrLocked) {
				return nil, vmserrors.New(vmserrors.GOVAX_ROOTBUSY, rms.QuoteHost(s.dir))
			}

			return nil, vmserrors.Wrap(vmserrors.GOVAX_ROOTNOTMOVED, rms.Explain(err, false),
				rms.QuoteHost(f.name), rms.QuoteHost(s.dir))
		}
	}

	return locks, nil
}

// closeLocks lets each of locks go.
func closeLocks(locks []*hostlock.Lock) {
	for _, l := range locks {
		_ = l.Close()
	}
}

// move moves files from the source directory into root, each announced
// on out (ROOTMOVED), or reported (ROOTNOTMOVED) and left where it was.
// A file's lock files are deleted once it has moved.
func (s rootSource) move(out io.Writer, root string, files []rootFile) {
	for _, f := range files {
		from := filepath.Join(s.dir, f.name)

		if err := moveFile(from, filepath.Join(root, f.name)); err != nil {
			fmt.Fprintln(out, "%"+vmserrors.Wrap(vmserrors.GOVAX_ROOTNOTMOVED, rms.Explain(err, true),
				rms.QuoteHost(f.name), rms.QuoteHost(s.dir)).Error())

			continue
		}

		fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_ROOTMOVED, rms.QuoteHost(f.name), rms.QuoteHost(s.dir)).Error())

		for _, suffix := range f.locks {
			_ = os.Remove(from + suffix)
		}
	}
}

// moveFile moves the file from to the path to: a rename, or, when to is
// on another file system, a copy, kept only once it is whole, and then
// from deleted. A move that fails leaves the file where it was.
func moveFile(from, to string) error {
	renameErr := os.Rename(from, to)
	if renameErr == nil {
		return nil
	}

	if err := copyFile(from, to); err != nil {
		_ = os.Remove(to)

		return renameErr
	}

	if err := os.Remove(from); err != nil {
		_ = os.Remove(to)

		return err
	}

	return nil
}

// copyFile copies the file from to a new file to, with from's mode.
func copyFile(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return err
	}

	defer func() { _ = src.Close() }()

	info, err := src.Stat()
	if err != nil {
		return err
	}

	dst, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}

	if _, err := io.Copy(dst, src); err != nil {
		_ = dst.Close()

		return err
	}

	if err := dst.Sync(); err != nil {
		_ = dst.Close()

		return err
	}

	return dst.Close()
}
