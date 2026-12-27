package hostlock

import (
	"errors"
	"fmt"
	"math"
	"os"

	"golang.org/x/sys/windows"
)

// lockedByte is the byte of a file that a Lock locks, one far past the end
// of any container. Windows' locks are mandatory: a locked byte can't be
// read or written through any other open file. A lock on the container's
// own bytes would stop the second session's reading of the system volume,
// and any copy of a container in use. A byte past the end may be locked,
// and nothing ever reads it.
func lockedByte() *windows.Overlapped {
	return &windows.Overlapped{OffsetHigh: math.MaxInt32}
}

// lockFileEx locks lockedByte of f by LockFileEx(flags).
func lockFileEx(f *os.File, flags uint32) error {
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, lockedByte())
}

// lockFile takes LockFileEx's lock on f, without waiting:
// ERROR_LOCK_VIOLATION means another open file holds one that excludes it.
func lockFile(f *os.File, mode Mode) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if mode == Exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}

	err := lockFileEx(f, flags)
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return ErrLocked
	}

	return err
}

// waitFile takes the exclusive lock on f, waiting while another open file
// holds it.
func waitFile(f *os.File) error { return lockFileEx(f, windows.LOCKFILE_EXCLUSIVE_LOCK) }

// unlockFile lets the lock on f go. Windows would let it go some time after
// the file is closed; unlocking it does so at once.
func unlockFile(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, lockedByte())
}

// openFile opens the file at path to be locked, created if create is set
// and it doesn't exist. os.OpenFile would do but for one thing: a file it
// has open can't be renamed or deleted on Windows, and a file is locked to
// be renamed or deleted safely (Guard). FILE_SHARE_DELETE allows both.
func openFile(path string, write, create bool) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}

	access := uint32(windows.GENERIC_READ)
	if write {
		access |= windows.GENERIC_WRITE
	}

	disposition := uint32(windows.OPEN_EXISTING)
	if create {
		disposition = windows.OPEN_ALWAYS
	}

	h, err := windows.CreateFile(name, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, disposition, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}

	return os.NewFile(uintptr(h), path), nil
}

// Unsupported reports whether err means that the file's file system has
// no locks, as some network file systems don't.
func Unsupported(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.ERROR_CALL_NOT_IMPLEMENTED) ||
		errors.Is(err, windows.ERROR_INVALID_FUNCTION)
}

func isReadOnlySystem(err error) bool { return errors.Is(err, windows.ERROR_WRITE_PROTECT) }

// fileID names f's file whatever path it is opened by: its volume's serial
// number and its index there.
func fileID(f *os.File) (string, error) {
	var info windows.ByHandleFileInformation

	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info); err != nil {
		return "", err
	}

	return fmt.Sprintf("%x-%x%08x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow), nil
}

// processRuns reports whether process pid exists. A process that has ended
// can still be opened while anything has it open, but waiting for it then
// returns at once. ERROR_ACCESS_DENIED is a process of another user's.
func processRuns(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}

	defer func() { _ = windows.CloseHandle(h) }()

	event, err := windows.WaitForSingleObject(h, 0)

	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}
