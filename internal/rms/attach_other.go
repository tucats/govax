//go:build !(darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package rms

import "os"

// openContainerFile opens an attachment's file, for writing too if
// write.
func openContainerFile(path string, write bool) (*os.File, error) {
	flags := os.O_RDONLY
	if write {
		flags = os.O_RDWR
	}

	return os.OpenFile(path, flags, 0)
}
