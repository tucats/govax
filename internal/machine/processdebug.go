package machine

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/registers"
)

// The debugger in a process with a command interpreter
// (docs/planning/PHASE-149 - debugger in any process.md, subtask 4).
//
// A process's debugger session runs on its command interpreter's
// goroutine, where the process's DCL runs, and drives the image as a
// coroutine of the process: to run the image's next instruction it hands
// the CPU back to the engine, and the engine hands it back once that
// instruction has run, when the scheduler next gives the process the CPU.
// The other processes run meanwhile. While the session waits for a DBG>
// line, the process waits in the scheduler, its PC where the image
// stopped.
//
// Both halves of that meet here, at the instruction boundaries of a
// debugged process: BeginStep asks ProcessSteps whether the process may
// run its next instruction (or is held, waiting for its session), and
// StepMachine tells it of each instruction the process ran, which ends a
// step once the process is back at a boundary in user mode (Decision 4:
// code in the inner modes, a system service, is one step). Every loop
// that steps the engine goes through the two: the system loop, process
// 1's lending, and the machine debugger's run loop. With no process
// debugged, the check is one test per instruction.

// ProcessStepper is the command interpreters' side of the checks above
// (internal/dclshell).
type ProcessStepper interface {
	// BeforeInstruction is asked at env's instruction boundary, before
	// its next instruction, when env is debugged. hold is true when env
	// now waits for its session, its instruction not run.
	BeforeInstruction(env *corevms.Environment) (hold bool, err error)

	// AfterInstruction is told that env ran an instruction, and the
	// error the engine returned. handled is true when env's session took
	// the result, and StepMachine returns nil.
	AfterInstruction(env *corevms.Environment, err error) (handled bool)
}

// ProcessDebugHost is what a process's debugger session needs of the
// process's command interpreter: the image it runs, and the hand-offs of
// the coroutine (internal/dclshell implements it).
type ProcessDebugHost interface {
	// Process is the process.
	Process() *corevms.Environment

	// StartImage calls the image's IMAGE$INIT driver at driver as the
	// image's outermost call, as RUN does, and returns at the driver's
	// first instruction.
	StartImage(driver uint32) error

	// Step runs the image's next instruction, and any it runs in the
	// inner modes after it, and returns the result once the process is
	// back at an instruction boundary in user mode.
	Step() error

	// ImageActive reports whether the image the session debugs is
	// running: started and not ended.
	ImageActive() bool

	// ImageEnded records that the image has ended, with status, its
	// rundown left until the session ends; ImageStatus returns that
	// status, and whether it ended.
	ImageEnded(status uint32)
	ImageStatus() (status uint32, ended bool)

	// EndImage ends the image when the session ends: one still running
	// is unwound to its outermost frame first. It is run down, and the
	// command interpreter's registers are put back.
	EndImage(running bool) error

	// CommandStatus is the status of the RUN command that ran the image.
	CommandStatus(status uint32) error
}

// SetDebugged says whether env's session runs env's image now, which
// makes BeginStep and StepMachine check env's boundaries.
func (m *Machine) SetDebugged(env *corevms.Environment, on bool) {
	if !on {
		delete(m.debugged, env)

		return
	}

	if m.debugged == nil {
		m.debugged = map[*corevms.Environment]bool{}
	}

	m.debugged[env] = true
}

// debuggedRunning returns the process the CPU holds if its session runs
// its image, nil otherwise.
func (m *Machine) debuggedRunning() *corevms.Environment {
	if len(m.debugged) == 0 || m.ProcessSteps == nil {
		return nil
	}

	if env := m.RunningProcess(); m.debugged[env] {
		return env
	}

	return nil
}

// errHeldAlone is BeginStep's when a debugged process waits for its
// session and nothing else can have the CPU: the scheduler is off or
// frozen, so the process can't give it up.
var errHeldAlone = errors.New("machine: a debugged process waits for its session, and nothing else can run")

// holdDebugged is BeginStep's check of a debugged process (see above): it
// returns once the process the CPU holds may run its next instruction,
// switching away from each that is held.
func (m *Machine) holdDebugged() error {
	for {
		env := m.debuggedRunning()
		if env == nil {
			return nil
		}

		hold, err := m.ProcessSteps.BeforeInstruction(env)
		if err != nil || !hold {
			return err
		}

		// env waits now, and the scheduler has been asked to choose. With
		// no scheduler to ask, env would wait forever.
		if !m.Engine.Scheduling() {
			return errHeldAlone
		}

		// The choice may be env again: when no process could run, the
		// scheduler idles until one can, and env's line may be what came.
		// The check is then made again, at env's boundary.
		if err := m.Engine.SwitchIfDue(); err != nil {
			return err
		}
	}
}

// runPollInterval is how many instructions the machine debugger's runs
// step between RunPoll's calls: the system loop's burst.
const runPollInterval = 10_000

// PollRun is the machine debugger's call at each instruction it steps:
// every runPollInterval of them, RunPoll, if set.
func (m *Machine) PollRun() {
	if m.RunPoll == nil {
		return
	}

	if m.runPolls++; m.runPolls >= runPollInterval {
		m.runPolls = 0
		m.RunPoll()
	}
}

// AtUserBoundary reports whether the CPU is at an instruction boundary a
// process's debugger stops at: in user mode, off the interrupt stack.
func (m *Machine) AtUserBoundary() bool {
	psl := m.CPU.PSL()

	return psl.CurMod() == registers.User && !psl.IS()
}

// ProcessImageWarning is the warning that RUN shows for the image just
// activated in env when the image was to run under a debugger and its
// debug symbol table couldn't be read (debugSymbolsUnread), or nil.
func (m *Machine) ProcessImageWarning(env *corevms.Environment, choice RunDebug) error {
	if m.NewProcessDebugger == nil {
		return nil
	}

	return debugSymbolsUnread(m.ImageState(env).FindMainICB(), choice)
}

// ProcessImageDebug decides whether the image just activated in env, its
// driver at driver, runs under a debugger session, as RUN decides for
// process 1's (runsUnderDebugger), and returns the session's start: where
// the program first stops (its main routine's first instruction, after
// the entry mask), and the module and language of that routine, for
// %DEBUG-I-INITIAL.
func (m *Machine) ProcessImageDebug(env *corevms.Environment, driver uint32, choice RunDebug) (Activation, bool) {
	if m.NewProcessDebugger == nil {
		return Activation{}, false
	}

	main := m.ImageState(env).FindMainICB()
	if main == nil || main.Debug == nil {
		return Activation{}, false
	}

	switch choice {
	case DebugOff:
		return Activation{}, false
	case DebugDefault:
		if !main.LinkDebug {
			return Activation{}, false
		}
	}

	entry, ok := mainTransferAddress(main)
	if !ok {
		return Activation{}, false
	}

	stopAt := entry + 2

	a := Activation{Kind: ActivateImage, Addr: &driver, StopAt: &stopAt, Language: "MACRO"}

	if mod, ok := main.Debug.ModuleAt(entry); ok {
		a.Module = mod.Name
		a.Language = languageName(mod.Language)
	}

	return a, true
}
