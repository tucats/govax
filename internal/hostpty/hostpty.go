package hostpty

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// ErrUnsupported is Open's and Start's error where the host has no
// pseudo-terminals govax can open.
var ErrUnsupported = errors.New("pseudo-terminals are not supported on this host")

// PTY is a program running on a pseudo-terminal: Start's.
type PTY struct {
	// Master is the pseudo-terminal's master: read it for what the
	// program writes; write it to type at the program.
	Master *os.File

	cmd  *exec.Cmd
	once sync.Once
}

// Start starts cmd on a new pseudo-terminal of columns by rows, in a
// session of its own with the slave its controlling terminal and its
// standard input, output, and error (whatever cmd had for them is
// replaced). The program's process leads its own process group, so that
// HangUp reaches whatever it starts in turn.
func Start(cmd *exec.Cmd, columns, rows int) (*PTY, error) {
	master, name, err := Open()
	if err != nil {
		return nil, err
	}

	slave, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		master.Close()

		return nil, err
	}

	// The size is set at the slave: macOS refuses it at a master whose
	// slave isn't open.
	if err := setSize(slave, columns, rows); err != nil {
		slave.Close()
		master.Close()

		return nil, err
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = sessionAttr()

	err = cmd.Start()

	// The program has its own copy of the slave; the parent's would keep
	// the master from reading the end of the program's output.
	slave.Close()

	if err != nil {
		master.Close()

		return nil, err
	}

	return &PTY{Master: master, cmd: cmd}, nil
}

// SetSize gives the pseudo-terminal a new size, which the program learns
// of by SIGWINCH. The master takes it while the program holds the slave
// open.
func (p *PTY) SetSize(columns, rows int) error { return setSize(p.Master, columns, rows) }

// Wait waits for the program to end, and returns cmd.Wait's error.
func (p *PTY) Wait() error { return p.cmd.Wait() }

// HangUp is the terminal's hang-up, as when a modem drops the line: the
// program's process group gets SIGHUP, and, if it is still there after
// grace, SIGKILL. It returns at once; the program's end is Wait's.
func (p *PTY) HangUp(grace time.Duration, done <-chan struct{}) {
	pid := p.cmd.Process.Pid

	_ = signalGroup(pid, syscall.SIGHUP)

	go func() {
		select {
		case <-done:
		case <-time.After(grace):
			_ = signalGroup(pid, syscall.SIGKILL)
		}
	}()
}

// Close closes the master, once the program has ended.
func (p *PTY) Close() error {
	var err error

	p.once.Do(func() { err = p.Master.Close() })

	return err
}
