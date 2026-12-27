package hostlock

import (
	"errors"
	"os"
	"time"
)

// ErrLocked is the error of TryLock and TryLockFile when another Lock
// holds the file in a way that excludes the one asked for.
var ErrLocked = errors.New("in use by another govax session")

// Mode is how a lock shares its file.
type Mode int

const (
	// Exclusive is a writer's lock: no other Lock on the file at all.
	Exclusive Mode = iota

	// Shared is a reader's lock: any number of Shared ones may be held at
	// once, but no Exclusive one beside them.
	Shared
)

// Lock is a lock held on a host file, until Close.
type Lock struct {
	f *os.File

	// borrowed is set when the file is the caller's (TryLockFile's), which
	// Close leaves open.
	borrowed bool

	// record is the file that names this process as the holder
	// (holders.go), "" for none.
	record string

	// path is the file's, for the trace.
	path string
}

// TryLock takes an exclusive lock on the existing file at path, without
// waiting: if another Lock holds it, it returns ErrLocked at once.
func TryLock(path string) (*Lock, error) { return tryLock(path, Exclusive) }

// TryLockShared is TryLock for a reader: refused only while a writer
// holds the file.
func TryLockShared(path string) (*Lock, error) { return tryLock(path, Shared) }

func tryLock(path string, mode Mode) (*Lock, error) {
	f, err := openToLock(path, false)
	if err != nil {
		return nil, err
	}

	lock, err := TryLockFile(f, path, mode)
	if err != nil {
		_ = f.Close()

		return nil, err
	}

	lock.borrowed = false

	return lock, nil
}

// TryLockFile takes a lock on f, which the caller has open and goes on
// owning, without waiting: ErrLocked if another Lock on the file excludes
// it. path is f's, for the record of the holder. The Lock's Close lets
// the lock go and leaves f open, so the caller closes the Lock first and
// then f; closing only f can leave the lock held for a moment (Close).
//
// A file system that has no locks is an error that Unsupported reports.
func TryLockFile(f *os.File, path string, mode Mode) (*Lock, error) {
	if err := lockFile(f, mode); err != nil {
		return nil, err
	}

	return newLock(f, path, mode, true), nil
}

// Guard runs do, which changes the file at path as a whole (empties it,
// deletes it, writes it over), while no other Lock is on the file:
// ErrLocked, and do isn't run, if there is one. A file that doesn't exist,
// or whose file system has no locks, is do's to deal with. The error is
// do's otherwise.
func Guard(path string, do func() error) error {
	lock, err := TryLock(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) && !Unsupported(err) {
		return err
	}

	defer func() { _ = lock.Close() }()

	return do()
}

// Wait takes an exclusive lock on the file at path, creating it (empty,
// mode 0600) if it doesn't exist, and waits for as long as another Lock
// holds it. It is for a short change many sessions may make, such as an
// update of the authorization file (internal/uaf), where waiting is
// right and mounting read-only isn't an answer. A wait of longWait is
// told to the function OnLongWait gave.
func Wait(path string) (*Lock, error) {
	f, err := openToLock(path, true)
	if err != nil {
		return nil, err
	}

	// AfterFunc calls the function on a goroutine of its own when the time
	// is up, unless Stop comes first: this goroutine is waiting in the
	// host's lock then, and can report nothing itself.
	timer := time.AfterFunc(longWait, func() { reportLongWait(path) })

	err = waitFile(f)

	timer.Stop()

	if err != nil {
		_ = f.Close()

		return nil, err
	}

	return newLock(f, path, Exclusive, false), nil
}

// newLock is the Lock for the lock just taken on f: recorded and traced.
func newLock(f *os.File, path string, mode Mode, borrowed bool) *Lock {
	if mode == Shared {
		trace("locked, shared,", path)
	} else {
		trace("locked", path)
	}

	return &Lock{f: f, borrowed: borrowed, path: path, record: writeRecord(f, path, mode)}
}

// openToLock opens the file at path to be locked: for writing where the
// host allows it, since some network file systems give an exclusive lock
// only on a file open for writing, else for reading. Nothing is written.
func openToLock(path string, create bool) (*os.File, error) {
	f, err := openFile(path, true, create)
	if errors.Is(err, os.ErrPermission) || isReadOnlySystem(err) {
		return openFile(path, false, false)
	}

	return f, err
}

// Close lets the lock go, and closes the file unless it is the caller's
// (TryLockFile). A nil Lock, or one already closed, is nothing to close.
func (l *Lock) Close() error {
	if l == nil || l.f == nil {
		return nil
	}

	f := l.f
	l.f = nil

	removeRecord(l.record)

	// Unlock before closing. Closing alone releases the lock only when no
	// other descriptor refers to the same open file, and a child process
	// this one is starting holds a copy of every descriptor from its fork
	// until it execs (close-on-exec closes them only then). A lock let go
	// by closing alone would stay held through that copy for as long, and a
	// session that mounted the volume again at that moment would find it in
	// use. Unlocking releases it whatever copies there are.
	unlockErr := unlockFile(f)

	trace("unlocked", l.path)

	if l.borrowed {
		return unlockErr
	}

	if err := f.Close(); err != nil {
		return err
	}

	return unlockErr
}
