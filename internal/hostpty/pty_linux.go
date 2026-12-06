package hostpty

import (
	"os"
	"strconv"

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

	// Unlock the slave, and learn its number.
	var n int

	err = control(master, func(fd int) error {
		if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
			return err
		}

		var err error

		n, err = unix.IoctlGetInt(fd, unix.TIOCGPTN)

		return err
	})
	if err != nil {
		master.Close()

		return nil, "", err
	}

	return master, "/dev/pts/" + strconv.Itoa(n), nil
}
