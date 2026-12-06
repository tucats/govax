//go:build darwin || linux

package dclcmd

import (
	"errors"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"
)

// fakeOffload runs work at once with a baton whose nil call reports the
// command gone once gone is set.
func fakeOffload(gone *atomic.Bool) func(work func(baton func(call func()) error)) {
	return func(work func(baton func(call func()) error)) {
		work(func(call func()) error {
			if gone.Load() {
				return errors.New("gone")
			}

			if call != nil {
				call()
			}

			return nil
		})
	}
}

func TestOffloadHostProgram(t *testing.T) {
	t.Parallel()

	var gone atomic.Bool

	run := func(cmd *exec.Cmd) error { return cmd.Run() }

	// A program that ends ends the work.
	cmd, hangUp := HostCommand("/bin/sh", "-c", "exit 0")
	defer hangUp()

	if err := OffloadHostProgram(fakeOffload(&gone), run, cmd, hangUp); err != nil {
		t.Errorf("a program that ends: %v", err)
	}

	// No offload: the program runs at once.
	cmd, hangUp = HostCommand("/bin/sh", "-c", "exit 3")
	defer hangUp()

	if err := OffloadHostProgram(nil, run, cmd, hangUp); err == nil {
		t.Error("a failing program's error was lost")
	}

	// The command's process deleted: the program is hung up on.
	time.AfterFunc(200*time.Millisecond, func() { gone.Store(true) })

	start := time.Now()

	cmd, hangUp = HostCommand("/bin/sh", "-c", "sleep 30")
	defer hangUp()

	if err := OffloadHostProgram(fakeOffload(&gone), run, cmd, hangUp); err == nil {
		t.Error("a hung-up program ended normally")
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the program ran %v", took)
	}
}

func TestOffloadHostProgramKills(t *testing.T) {
	t.Parallel()

	var gone atomic.Bool

	gone.Store(true)

	// A program that ignores SIGHUP is killed after the grace.
	start := time.Now()

	cmd, hangUp := HostCommand("/bin/sh", "-c", `trap "" HUP; sleep 30 & wait`)
	defer hangUp()

	err := OffloadHostProgram(fakeOffload(&gone), func(cmd *exec.Cmd) error { return cmd.Run() }, cmd, hangUp)
	if err == nil {
		t.Error("a killed program ended normally")
	}

	if took := time.Since(start); took < hostProgramGrace || took > hostProgramGrace+5*time.Second {
		t.Errorf("the program ran %v, the grace being %v", took, hostProgramGrace)
	}
}
