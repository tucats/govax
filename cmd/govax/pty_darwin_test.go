package main

import (
	"bytes"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// openPTY opens a pseudo-terminal: its master, which the test reads and
// types at, and the name of its slave, the terminal govax is given.
func openPTY() (*os.File, string, error) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, "", err
	}

	fd := int(master.Fd())

	if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		master.Close()

		return nil, "", err
	}

	if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		master.Close()

		return nil, "", err
	}

	// TIOCPTYGNAME fills a 128-byte buffer with the slave's name. x/sys
	// has no wrapper for it, so it is the ioctl itself.
	var name [128]byte

	//nolint:staticcheck // no libSystem wrapper exists for TIOCPTYGNAME
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), uintptr(unix.TIOCPTYGNAME), uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		master.Close()

		return nil, "", errno
	}

	return master, string(name[:bytes.IndexByte(name[:], 0)]), nil
}
