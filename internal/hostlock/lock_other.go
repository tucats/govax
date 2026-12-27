//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly || windows)

package hostlock

import (
	"errors"
	"os"
)

// lockFile locks nothing on a system without flock(2) or LockFileEx: every TryLock
// succeeds, so two sessions there can still both write one container.
func lockFile(*os.File, Mode) error { return nil }

// waitFile locks nothing, as lockFile doesn't.
func waitFile(*os.File) error { return nil }

// unlockFile has nothing to let go, as lockFile locks nothing.
func unlockFile(*os.File) error { return nil }

// Unsupported reports whether err means that the file's file system has
// no locks. lockFile never fails here.
func Unsupported(error) bool { return false }

func isReadOnlySystem(error) bool { return false }

// fileID is an error, so that no record is written for a lock that
// doesn't exist.
func fileID(*os.File) (string, error) { return "", errors.New("no locks on this host") }

func processRuns(int) bool { return true }
