//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package hostlock

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// flock calls flock(2) on f, again when a signal interrupts it.
func flock(f *os.File, how int) error {
	for {
		err := syscall.Flock(int(f.Fd()), how)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// lockFile takes flock(2)'s lock on f, without waiting (LOCK_NB):
// EWOULDBLOCK means another open file holds one that excludes it.
func lockFile(f *os.File, mode Mode) error {
	how := syscall.LOCK_EX
	if mode == Shared {
		how = syscall.LOCK_SH
	}

	err := flock(f, how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLocked
	}

	return err
}

// waitFile takes flock(2)'s exclusive lock on f, waiting while another
// open file holds it.
func waitFile(f *os.File) error { return flock(f, syscall.LOCK_EX) }

// unlockFile lets flock(2)'s lock on f go (LOCK_UN), for the open file
// itself, so that no copy of its descriptor keeps it held.
func unlockFile(f *os.File) error { return flock(f, syscall.LOCK_UN) }

// Unsupported reports whether err means that the file's file system has
// no locks, as some network file systems don't.
func Unsupported(err error) bool {
	return errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.EOPNOTSUPP) ||
		errors.Is(err, syscall.ENOLCK) || errors.Is(err, syscall.ENOSYS)
}

func isReadOnlySystem(err error) bool { return errors.Is(err, syscall.EROFS) }

// fileID names f's file whatever path it is opened by: its device and
// inode numbers.
func fileID(f *os.File) (string, error) {
	info, err := f.Stat()
	if err != nil {
		return "", err
	}

	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("the file has no inode number")
	}

	return fmt.Sprintf("%x-%x", st.Dev, st.Ino), nil
}

// processRuns reports whether process pid exists. Signal 0 sends nothing
// and only checks; EPERM is a process of another user's.
func processRuns(pid int) bool {
	err := syscall.Kill(pid, 0)

	return err == nil || errors.Is(err, syscall.EPERM)
}
