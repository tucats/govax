//go:build !windows

package hostprint

import (
	"os"
	"os/exec"
	"syscall"
)

// ownProcessGroup puts the command's shell in a process group of its own
// and makes canceling it kill the whole group: the shell and what it
// started (lp, a pipeline), not the shell alone, which would leave them
// running.
func ownProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		// A negative process ID names the process group whose leader
		// that process is.
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// exitStatus is a command's exit status: its exit code, or, for one ended
// by a signal, 128 plus the signal's number, as a POSIX shell reports it.
func exitStatus(state *os.ProcessState) int {
	if state == nil {
		return 0
	}

	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}

	return state.ExitCode()
}
