//go:build darwin

package forksafe

import (
	"errors"
	"net"
	"os"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

// Listener returns l with an Accept that no child process started at the
// same moment can inherit a connection from (the package's comment). A
// listener that isn't TCP's own type, or whose descriptor can't be
// reached, is returned as it is.
func Listener(l net.Listener) net.Listener {
	tl, ok := l.(*net.TCPListener)
	if !ok {
		return l
	}

	raw, err := tl.SyscallConn()
	if err != nil {
		return l
	}

	// Go's listener gives no way to wait on its descriptor (its raw
	// connection has only Control), so Accept waits on a copy of it: a
	// second descriptor of the same listening socket, made already marked
	// close-on-exec. The socket doesn't block, which the copy shares, so
	// the file is one the runtime can wait on.
	var (
		fd     int
		dupErr error
	)

	if err := raw.Control(func(listening uintptr) {
		fd, dupErr = unix.FcntlInt(listening, unix.F_DUPFD_CLOEXEC, 0)
	}); err != nil || dupErr != nil {
		return l
	}

	file := os.NewFile(uintptr(fd), "listener")

	waiting, err := file.SyscallConn()
	if err != nil {
		_ = file.Close()

		return l
	}

	return &listener{TCPListener: tl, file: file, waiting: waiting}
}

// listener is a TCP listener whose Accept and Close are its own; Addr
// and the rest are the TCPListener's.
type listener struct {
	*net.TCPListener

	// file is the copy of the listening socket's descriptor that Accept
	// waits on and accepts from, and waiting its raw connection.
	file    *os.File
	waiting syscall.RawConn

	closeOnce sync.Once
	closeErr  error
}

// Accept waits for the next connection and returns it, as the
// TCPListener's does, the connection marked close-on-exec before any
// fork can copy it.
func (l *listener) Accept() (net.Conn, error) {
	var (
		fd        int
		acceptErr error
	)

	// Read calls the function when the listener may have a connection
	// waiting, and again each time it becomes readable, until the
	// function returns true. The socket doesn't block, so the accept
	// returns at once either way, and the lock is held only for the two
	// calls.
	err := l.waiting.Read(func(listening uintptr) bool {
		for {
			syscall.ForkLock.RLock()

			fd, _, acceptErr = syscall.Accept(int(listening))
			if acceptErr == nil {
				syscall.CloseOnExec(fd)
			}

			syscall.ForkLock.RUnlock()

			switch {
			case errors.Is(acceptErr, syscall.EAGAIN):
				// None waiting: wait for the listener again.
				return false
			case errors.Is(acceptErr, syscall.EINTR), errors.Is(acceptErr, syscall.ECONNABORTED):
				// Interrupted, or the connection went before it was
				// accepted: try for the next at once, since the listener
				// reports only once that it has become readable.
				continue
			}

			return true
		}
	})
	if err != nil {
		// The file is closed: the listener is (Close).
		return nil, l.failure(net.ErrClosed)
	}

	if acceptErr != nil {
		return nil, l.failure(os.NewSyscallError("accept", acceptErr))
	}

	// The descriptor as a connection of Go's own. FileConn makes its
	// connection from a copy of the descriptor (a copy made marked
	// close-on-exec), sets it up as it does every TCP connection, and
	// leaves the file's descriptor to be closed here.
	f := os.NewFile(uintptr(fd), "")
	defer f.Close()

	conn, err := net.FileConn(f)
	if err != nil {
		return nil, l.failure(err)
	}

	return conn, nil
}

// failure is an Accept's error, in the form the TCPListener gives its
// own.
func (l *listener) failure(err error) error {
	return &net.OpError{Op: "accept", Net: "tcp", Addr: l.Addr(), Err: err}
}

// Close closes the listener: an Accept that is waiting, and every later
// one, fails with net.ErrClosed.
func (l *listener) Close() error {
	l.closeOnce.Do(func() {
		_ = l.file.Close()
		l.closeErr = l.TCPListener.Close()
	})

	return l.closeErr
}
