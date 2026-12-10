//go:build windows

package hostprint

import (
	"os"
	"os/exec"
)

// ownProcessGroup leaves the command as exec starts it on Windows, where
// canceling it kills the PowerShell process.
func ownProcessGroup(*exec.Cmd) {}

// exitStatus is a command's exit code.
func exitStatus(state *os.ProcessState) int {
	if state == nil {
		return 0
	}

	return state.ExitCode()
}
