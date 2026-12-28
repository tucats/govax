package debugger

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/machine"
)

// A debugger is a session and a target (docs/planning/PHASE-149 -
// debugger in any process.md, Decision 1). The session is the Debugger
// value: the commands and everything they keep (eventpoints, step
// defaults, display modes, the examined location, the log). The target is
// what the commands work on.
//
//   - The machine target is the machine debugger: the CPU and memory in
//     kernel mode, process 1's images, and the run loop over the whole
//     machine. Single-user govax's DEBUG and every SYSDEBUG use it. Only
//     SYSDEBUG's session has the machine's commands (machineCommands);
//     single-user DEBUG's refuses them, as a process's does.
//   - A process target is one process with a command interpreter: its
//     image's registers, its memory as the image reaches it, its own
//     images' symbols, and run control by resuming the process. DEBUG
//     uses it in every such process.
//
// Every command is one piece of code for both; where they differ, the
// command asks the target.

// Target is what a debugger session works on.
//
// Its run-control methods are the session's only ways of making the
// program run (runcontrol.go, step.go): the run loop and STEP are one
// piece of code for every target, and the target says what "one
// instruction" is and whose it is. The machine target steps the whole
// machine, every process scheduled; a process target hands its process's
// next instruction to the engine, which runs it when the scheduler gives
// the process the CPU, the other processes running meanwhile
// (docs/planning/PHASE-149 - debugger in any process.md, subtask 3).
type Target interface {
	// Process is the process debugged, or nil for the machine target,
	// whose process is process 1 (whichever Environment that is after a
	// VMINIT).
	Process() *corevms.Environment

	// System reports whether the target is the machine: the machine's
	// commands (SHOW TB, SET PSL, ASM, ...) work on it.
	System() bool

	// TakeCPU gives the CPU to the debugged process before a run that
	// isn't nested in another, if a stop left it in another process.
	TakeCPU() error

	// BeginRun starts a run of the program, for the CPU-time meter (every
	// cpu.Engine.BeginRun has its EndRun), and returns the call that ends
	// it.
	BeginRun() (end func())

	// FreezeForStep keeps the other processes from running while a STEP
	// runs, where the target does that, and returns the call that lets
	// them run again.
	FreezeForStep() (thaw func())

	// BeginStep lets a process switch due at this instruction boundary
	// happen, so that what the run loop looks at next (its PC, for a
	// breakpoint) is the process that will run the next instruction.
	BeginStep() error

	// StepMachine executes the next instruction.
	StepMachine() error

	// Mine reports whether the CPU holds the debugged process, whose
	// eventpoints these are: another process at the same address doesn't
	// reach them.
	Mine() bool

	// CallEntry calls the routine at addr with args, as a CALLS would, in
	// a frame whose RET ends the run (cpu.ErrConsoleCallReturned): CALL,
	// an image's start, and EXIT's exit handlers.
	CallEntry(addr uint32, args ...uint32) error

	// ReportStop deals with a run's end that StepMachine returned (a
	// call's return, the image's, a HALT, a limit), as
	// machine.Machine.ReportStop does, returning only a real error.
	ReportStop(err error) error

	// ImageActive reports whether the image the session debugs is
	// running, and a call's return now would be its end, not a CALL's.
	ImageActive() bool

	// ImagePresent reports whether the image the session debugs is in
	// the middle of its run: it hasn't ended, whether or not a routine
	// that CALL called is running in it now.
	ImagePresent() bool

	// ImageStatus is the status the image ended with, and whether it
	// ended, once it has.
	ImageStatus() (status uint32, ended bool)

	// EndImage ends the image when the session ends: one still running
	// (running) is ended where it stopped; one that ended is run down.
	EndImage(running bool) error

	// CommandStatus makes status the status of the command that ran the
	// image (RUN's).
	CommandStatus(status uint32) error

	// ExitRoutine is SYS$EXIT's address in the debugged process, which
	// EXIT calls to run the image's exit handlers.
	ExitRoutine() (uint32, error)

	// InCall reports whether a routine returning to the debugger now
	// (cpu.ErrConsoleCallReturned) is a CALL's, not the image's own end.
	InCall() bool
}

// machineTarget is the machine debugger's target, on m.
type machineTarget struct{ m *machine.Machine }

func (machineTarget) Process() *corevms.Environment { return nil }

func (machineTarget) System() bool { return true }

// TakeCPU: a run stopped in another process left the CPU there, and the
// machine debugger runs process 1 (docs/planning/PHASE-44 - scheduler.md,
// subtask 9).
func (t machineTarget) TakeCPU() error { return t.m.ReturnToProcessOne() }

func (t machineTarget) BeginRun() func() {
	t.m.Engine.BeginRun()

	return t.m.Engine.EndRun
}

// FreezeForStep: a step is of the debugged process alone, no other
// process running while it does (docs/planning/PHASE-43 - processes.md,
// Decision 11; docs/planning/PHASE-44 - scheduler.md, subtask 8). GO lets them
// run again.
func (t machineTarget) FreezeForStep() func() { return t.m.Engine.FreezeScheduling() }

func (t machineTarget) BeginStep() error { return t.m.BeginStep() }

func (t machineTarget) StepMachine() error {
	t.m.PollRun()

	return t.m.StepMachine()
}

// Mine: the machine debugger's eventpoints are process 1's
// (Machine.RunningProcessOne).
func (t machineTarget) Mine() bool { return t.m.RunningProcessOne() }

// CallEntry: RUN's driver is entered as the image's start, in user mode
// when the console starts its images there (machine.Machine's
// EnterRoutine).
func (t machineTarget) CallEntry(addr uint32, args ...uint32) error {
	return t.m.EnterRoutine(addr, args...)
}

func (t machineTarget) ReportStop(err error) error { return t.m.ReportStop(err) }

// InCall: a routine's return is a CALL's with no image active, and
// while a routine that was called with the image stopped hasn't returned
// (machine's imagecall.go).
func (t machineTarget) InCall() bool { return !t.m.ImageActive() || t.m.InImageCall() }

// ImageActive is false while such a routine runs: its return isn't the
// image's end.
func (t machineTarget) ImageActive() bool { return t.m.ImageActive() && !t.m.InImageCall() }

func (t machineTarget) ImagePresent() bool { return t.m.ImageActive() }

func (t machineTarget) ImageStatus() (uint32, bool) { return t.m.DebuggedImageStatus() }

// EndImage: an image still running is run down; one that exited left its
// memory, and the sections that hold its file, for the session to
// examine (corevms's KeepP0), which can go now.
func (t machineTarget) EndImage(running bool) error {
	if running {
		t.m.EndAbandonedImage()
	} else {
		t.m.ResetICBList()
	}

	return nil
}

func (t machineTarget) CommandStatus(status uint32) error { return t.m.Hooks.CommandStatus(status) }

func (t machineTarget) ExitRoutine() (uint32, error) { return t.m.EvalWholeIn(16, "SYS$EXIT") }

// MachineTarget is the machine debugger's target on m, the one New's
// session works on.
func MachineTarget(m *machine.Machine) Target { return machineTarget{m: m} }
