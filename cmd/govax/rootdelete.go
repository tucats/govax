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
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// A profile's root when the profile is deleted (docs/planning/PHASE-173
// - profile roots.md, Decision 9). "govax config remove NAME" is
// gopackages' command; govax registers deleteProfileRoot to run before
// gopackages deletes the profile, while its settings can still be read.
// A root in its default place, ~/.govax/NAME_root, is the profile's own,
// made by govax for it, so it goes with the profile: its system volume,
// accounts, queues, and histories. A root that vax.root names is the
// user's choice of place, which may hold other things, so it is kept.
// Files that other keys name outside the root are kept either way.

// deleteProfileRoot is the hook "config remove" runs (settings.DeleteHook),
// its messages shown on out.
func deleteProfileRoot(out io.Writer) settings.DeleteHook {
	return func(name string, items map[string]string) error {
		profileDir, err := profileDirectory()
		if err != nil {
			return startupFailure(out, vmserrors.Wrap(vmserrors.GOVAX_ROOTNOTDEL, err, rms.QuoteHost(rootName(name))))
		}

		if err := removeRoot(out, name, items, profileDir); err != nil {
			return startupFailure(out, err)
		}

		return nil
	}
}

// removeRoot deletes the root of the profile name, whose settings are
// items, if it is in its default place in profileDir, saying so on out;
// a root vax.root names is kept (ROOTKEPT). One that a running govax is
// using is ROOTBUSY, and one that can't be deleted ROOTNOTDEL: either
// stops the profile's delete, so that it can be done again.
func removeRoot(out io.Writer, name string, items map[string]string, profileDir string) error {
	if setting := strings.TrimSpace(items[rootKey]); setting != "" {
		if path, err := rootPath(setting, profileDir, name); err == nil {
			fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_ROOTKEPT, rms.QuoteHost(path)).Error())
		}

		return nil
	}

	path := filepath.Join(profileDir, rootName(name))

	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		// No root, or something not a root that govax didn't make.
		return nil
	} else if err != nil {
		return vmserrors.Wrap(vmserrors.GOVAX_ROOTNOTDEL, rms.Explain(err, true), rms.QuoteHost(path))
	}

	// No govax may be starting on the root while it goes (makeRoot holds
	// this lock to make one), nor running on it.
	lock, err := hostlock.Wait(filepath.Join(profileDir, rootLockName))
	if err != nil {
		return vmserrors.Wrap(vmserrors.GOVAX_ROOTNOTDEL, rms.Explain(err, true), rms.QuoteHost(path))
	}

	defer func() { _ = lock.Close() }()

	held, err := holdRoot(path, items)
	if err != nil {
		return err
	}

	defer closeLocks(held)

	if err := os.RemoveAll(path); err != nil {
		return vmserrors.Wrap(vmserrors.GOVAX_ROOTNOTDEL, rms.Explain(err, true), rms.QuoteHost(path))
	}

	fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_ROOTDELETED, rms.QuoteHost(path)).Error())

	return nil
}

// holdRoot takes the locks a govax running on the profile whose root is
// root holds (its system container's and its queue manager's, wherever
// its settings, items, put them), and returns them to be kept while the
// root goes; ROOTBUSY if a session holds one.
func holdRoot(root string, items map[string]string) ([]*hostlock.Lock, error) {
	place := func(key, name string) string {
		if setting := strings.TrimSpace(items[key]); setting != "" {
			if path, err := hfs.FromRoot(root, setting); err == nil {
				return path
			}
		}

		return filepath.Join(root, name)
	}

	var locks []*hostlock.Lock

	for _, path := range []string{
		place("vax.default.system.file", dclcmd.SystemFileName),
		place("vax.queue.file", jobqueue.DefaultName) + ".manager",
	} {
		lock, err := hostlock.TryLock(path)

		switch {
		case err == nil:
			locks = append(locks, lock)
		case errors.Is(err, hostlock.ErrLocked):
			closeLocks(locks)

			return nil, vmserrors.New(vmserrors.GOVAX_ROOTBUSY, rms.QuoteHost(root))
		}
	}

	return locks, nil
}
