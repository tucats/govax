package dclcmd

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// A host program run at the terminal, offloaded (docs/planning/PHASE-147 -
// SSH.md, Decision 10).
//
// EDIT's editor, and a SPAWN/HOST program that waits, run at the terminal
// (LendTerminal) as offloaded work: the command's process waits in the
// scheduler, and the machine runs the others meanwhile, for as long as
// the program runs. If the process is deleted while it waits (STOP/ID, or
// the system's shutdown), the program is told as a terminal's hang-up
// would tell it: SIGHUP, then, after hostProgramGrace, killed.

// hostProgramGrace is how long a program has after SIGHUP to end before
// it is killed.
const hostProgramGrace = 2 * time.Second

// abandonPoll is how often the work looks whether its process is gone.
const abandonPoll = 100 * time.Millisecond

// HostCommand returns a command to run name with args at the terminal
// (OffloadHostProgram), and hangUp, which tells its program its terminal
// has gone (see above) if it is running, and frees the command's context:
// call it once the command is done with.
func HostCommand(name string, args ...string) (cmd *exec.Cmd, hangUp func()) {
	ctx, cancel := context.WithCancel(context.Background())

	cmd = exec.CommandContext(ctx, name, args...)

	// exec calls Cancel, once the program has started, when ctx is done.
	cmd.Cancel = func() error {
		p := cmd.Process

		if err := p.Signal(syscall.SIGHUP); err != nil {
			return p.Kill()
		}

		// A program that has ended by then isn't signalled again.
		time.AfterFunc(hostProgramGrace, func() { _ = p.Kill() })

		return nil
	}

	return cmd, cancel
}

// OffloadHostProgram runs cmd, a HostCommand's, by run (a LendTerminal)
// as offloaded work by offload (Context.Offload, dclshell's
// CommandOffload), and returns run's error; if the command's process is
// deleted meanwhile, it calls hangUp, the HostCommand's. With no offload,
// it runs cmd at once. Nothing it does writes to the command's output.
func OffloadHostProgram(offload func(work func(baton func(call func()) error)), run func(*exec.Cmd) error, cmd *exec.Cmd, hangUp func()) error {
	if offload == nil {
		return run(cmd)
	}

	var err error

	offload(func(baton func(call func()) error) {
		finished := make(chan struct{})
		defer close(finished)

		go watchAbandoned(baton, hangUp, finished)

		err = run(cmd)
	})

	return err
}

// watchAbandoned calls hangUp if the command's process is deleted before
// finished is closed (see above). baton(nil) says whether it has been.
func watchAbandoned(baton func(call func()) error, hangUp func(), finished <-chan struct{}) {
	tick := time.NewTicker(abandonPoll)
	defer tick.Stop()

	for {
		select {
		case <-finished:
			return
		case <-tick.C:
		}

		if baton(nil) != nil {
			hangUp()

			return
		}
	}
}
