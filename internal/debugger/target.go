package debugger

import "github.com/tucats/govax/internal/corevms"

// A debugger is a session and a target (docs/planning/PHASE-149 -
// debugger in any process.md, Decision 1). The session is the Debugger
// value: the commands and everything they keep (eventpoints, step
// defaults, display modes, the examined location, the log). The target is
// what the commands work on.
//
//   - The machine target is the machine debugger: the CPU and memory in
//     kernel mode, process 1's images, and the run loop over the whole
//     machine. Single-user govax's DEBUG and the operator's SYSDEBUG use
//     it, and only it has the machine's commands (machineCommands).
//   - A process target is one process with a command interpreter: its
//     image's registers, its memory as the image reaches it, its own
//     images' symbols, and run control by resuming the process. DEBUG
//     uses it in every such process.
//
// Every command is one piece of code for both; where they differ, the
// command asks the target.

// Target is what a debugger session works on.
type Target interface {
	// Process is the process debugged, or nil for the machine target,
	// whose process is process 1 (whichever Environment that is after a
	// VMINIT).
	Process() *corevms.Environment

	// System reports whether the target is the machine: the machine's
	// commands (SHOW TB, SET PSL, ASM, ...) work on it.
	System() bool
}

// machineTarget is the machine debugger's target.
type machineTarget struct{}

func (machineTarget) Process() *corevms.Environment { return nil }

func (machineTarget) System() bool { return true }

// MachineTarget is the machine debugger's target, the one New's session
// works on.
func MachineTarget() Target { return machineTarget{} }
