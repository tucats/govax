//go:build !windows

package hostlock

import "os"

// openFile opens the file at path to be locked, created (mode 0600) if
// create is set and it doesn't exist.
func openFile(path string, write, create bool) (*os.File, error) {
	flags := os.O_RDONLY
	if write {
		flags = os.O_RDWR
	}

	if create {
		flags |= os.O_CREATE
	}

	return os.OpenFile(path, flags, 0o600)
}
