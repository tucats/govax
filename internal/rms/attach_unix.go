//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package rms

import (
	"os"
	"syscall"
)

// openContainerFile opens an attachment's file, for writing too if
// write. O_NONBLOCK keeps a named pipe put at the path after it was
// checked from waiting for a writer; a regular file ignores it.
func openContainerFile(path string, write bool) (*os.File, error) {
	flags := os.O_RDONLY
	if write {
		flags = os.O_RDWR
	}

	return os.OpenFile(path, flags|syscall.O_NONBLOCK, 0)
}
