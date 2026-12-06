package hostpty

import (
	"bytes"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Supported reports whether the host has pseudo-terminals Open can open.
const Supported = true

// Open opens a pseudo-terminal: its master, and the name of its slave.
// The caller opens the slave by its name.
func Open() (*os.File, string, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}

	// Grant the slave to this process's user and unlock it, and learn its
	// name: TIOCPTYGNAME fills a 128-byte buffer with it. x/sys has no
	// wrapper for that one, so it is the ioctl itself.
	var name [128]byte

	err = control(master, func(fd int) error {
		if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
			return err
		}

		if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
			return err
		}

		//nolint:staticcheck // no libSystem wrapper exists for TIOCPTYGNAME
		if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
			return errno
		}

		return nil
	})
	if err != nil {
		master.Close()

		return nil, "", err
	}

	return master, string(name[:bytes.IndexByte(name[:], 0)]), nil
}
