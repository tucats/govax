//go:build darwin || linux

package hostpty

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// setSize sets the size of the pseudo-terminal f is the master or the
// slave of.
func setSize(f *os.File, columns, rows int) error {
	ws := &unix.Winsize{Col: uint16(columns), Row: uint16(rows)} //nolint:gosec // a terminal's size fits

	return control(f, func(fd int) error { return unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, ws) })
}

// control runs op on f's descriptor. Unlike f.Fd, it leaves f
// non-blocking, so that closing f ends a Read waiting on it, and it is
// safe while another goroutine closes f (op then doesn't run).
func control(f *os.File, op func(fd int) error) error {
	rc, err := f.SyscallConn()
	if err != nil {
		return err
	}

	var opErr error

	if err := rc.Control(func(fd uintptr) { opErr = op(int(fd)) }); err != nil {
		return err
	}

	return opErr
}

// sessionAttr starts a program in a session of its own, its standard
// input (the slave) its controlling terminal.
func sessionAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
}

// signalGroup sends sig to the process group pid leads.
func signalGroup(pid int, sig syscall.Signal) error { return syscall.Kill(-pid, sig) }
