//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package rms

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
)

// TestAttach_namedPipe checks that a named pipe is refused, and that the
// attach doesn't wait for a writer, read-only or not.
func TestAttach_namedPipe(t *testing.T) {
	t.Parallel()

	fifo := filepath.Join(t.TempDir(), "pipe.dsk")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}

	mt := NewMountTable()

	var notRegular *NotRegularError
	for _, locked := range []bool{false, true} {
		if _, err := mt.Attach("DUA1", AttachOptions{Path: fifo, WriteLocked: locked}); !errors.As(err, &notRegular) {
			t.Errorf("Attach of a named pipe (write-locked %v) = %v, want a *NotRegularError", locked, err)
		}
	}

	// The check before the open is what keeps it from waiting; the
	// open itself mustn't wait either, should the path change between
	// the two (O_NONBLOCK).
	for _, write := range []bool{false, true} {
		f, err := openContainerFile(fifo, write)
		if err == nil {
			_ = f.Close()
		}
	}
}
