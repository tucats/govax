//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly || windows

package hostlock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestTryLock checks that a second lock on a held file is refused, that
// closing the first lets a new one be taken, and that a missing file is
// an error.
func TestTryLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "volume.dsk")
	if err := os.WriteFile(path, []byte("blocks"), 0o644); err != nil {
		t.Fatal(err)
	}

	first, err := TryLock(path)
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}

	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock = %v, want ErrLocked", err)
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	if err := first.Close(); err != nil {
		t.Errorf("closing twice: %v", err)
	}

	again, err := TryLock(path)
	if err != nil {
		t.Fatalf("lock after the first was closed: %v", err)
	}

	_ = again.Close()

	if _, err := TryLock(filepath.Join(t.TempDir(), "missing.dsk")); err == nil || errors.Is(err, ErrLocked) {
		t.Errorf("lock of a missing file = %v", err)
	}

	var none *Lock
	if err := none.Close(); err != nil {
		t.Errorf("nil Lock's Close = %v", err)
	}
}

// TestWait checks that Wait makes a missing file, that a second Wait
// waits until the first lock goes, and that TryLock is refused meanwhile.
func TestWait(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sysuaf.json.lock")

	first, err := Wait(path)
	if err != nil {
		t.Fatalf("first Wait: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("Wait made no file: %v", err)
	}

	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("TryLock while held = %v, want ErrLocked", err)
	}

	got := make(chan error, 1)

	go func() {
		second, err := Wait(path)
		if err == nil {
			err = second.Close()
		}

		got <- err
	}()

	select {
	case err := <-got:
		t.Fatalf("second Wait returned (%v) while the first held the lock", err)
	case <-time.After(50 * time.Millisecond):
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-got:
		if err != nil {
			t.Fatalf("second Wait: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("second Wait never got the lock")
	}
}

// TestLockedFileIsUsable: a lock keeps no one from the file's bytes, and
// its holder can shorten, rename, and delete the file, which Windows
// refuses for a file opened the usual way.
func TestLockedFileIsUsable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("contents"), 0o600); err != nil {
		t.Fatal(err)
	}

	lock, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = lock.Close() }()

	if b, err := os.ReadFile(path); err != nil || string(b) != "contents" {
		t.Errorf("reading: %q, %v", b, err)
	}

	if err := os.Truncate(path, 4); err != nil {
		t.Errorf("shortening: %v", err)
	}

	if err := os.WriteFile(path, []byte("new"), 0o600); err != nil {
		t.Errorf("writing over: %v", err)
	}

	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatalf("renaming: %v", err)
	}

	if _, err := TryLock(path + ".old"); !errors.Is(err, ErrLocked) {
		t.Errorf("the renamed file's lock: %v", err)
	}

	if err := os.Remove(path + ".old"); err != nil {
		t.Errorf("deleting: %v", err)
	}
}

// TestGuard: the change is made, and the lock gone after it, unless the
// file is held.
func TestGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	remove := func() error { return os.Remove(path) }

	if err := Guard(path, remove); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no file: %v", err)
	}

	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	lock, err := TryLockShared(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := Guard(path, remove); !errors.Is(err, ErrLocked) {
		t.Errorf("a held file: %v", err)
	}

	_ = lock.Close()

	if err := Guard(path, remove); err != nil {
		t.Errorf("a free file: %v", err)
	}
}
