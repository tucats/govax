package machine

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// A process's failure is its own (docs/planning/PHASE-209 - a process's
// failure.md, Decision 4).
//
// Much of VMS in govax is Go: a system service, a run-time library
// routine, the search for a condition handler. Each is entered from the
// process's own VAX code, with arguments, registers, and a stack that
// the process controls, and each has returns written for what its
// author took to be impossible ("SYS$SRCHANDLER reached with no
// condition being dispatched"). A program can arrange the impossible:
// the one quoted takes a single JMP. The engine hands such an error
// back to whoever steps it, and for the system loop of a multiuser
// system an error it doesn't know is the system's failure, every user's
// session lost for one user's program.
//
// VMS draws the line by access mode (VAX/VMS Internals and Data
// Structures, 8.2.2.1): a fatal bugcheck in user or supervisor mode ends
// the image, with SS$_BUGCHECK as its final status, and control goes to
// the CLI for the next command; a process with only an image is deleted;
// and "neither user nor supervisor mode bugchecks cause the system to
// shut down". Only kernel and executive mode's bring the system down.
// govax's Go errors are its bugchecks, and processFailure draws the same
// line for them.
//
// One difference from VMS: the image's exit handlers aren't called
// (VMS calls $EXIT). What failed may be the very state that calling
// them needs, the condition dispatch for one, and an image that ends on
// an exception there's no stack to report ends without them too
// (corevms's lastChanceExit).
//
// Process 1 is left out. In single-user govax it is the console's own,
// and whoever is at the console is developing or debugging: the run
// stops there and the error is shown, as it always was (Decision 5). In
// a multiuser system process 1 never runs.

// ssBugCheck is SS$_BUGCHECK, "internal consistency failure": the final
// status of an image that govax's own failure ended.
var ssBugCheck = vmsdef.Symbols["SS$_BUGCHECK"]

// failureModes are the access modes as a failure's report names them.
var failureModes = [...]string{"kernel", "executive", "supervisor", "user"}

// processFailure looks at err, an error stepping env's process returned,
// and ends the process's image if it is a failure of govax's while
// carrying out something for the process's outer-mode code: it reports
// true, having ended the image (or, for a process with nothing to go
// back to, the process) with SS$_BUGCHECK and told the operator why.
// The other processes run on. It reports false, having done nothing, for
// one of the engine's own stops, which its caller acts on, and for any
// error in kernel or executive mode or on the interrupt stack, where a
// failure is the system's.
func (m *Machine) processFailure(env *corevms.Environment, err error) bool {
	report, end, failed := m.failImage(err, env)
	if !failed {
		return false
	}

	outcome := "the process was deleted"

	if errors.Is(end, cpu.ErrConsoleCallReturned) && m.Hooks.CLIImageEnded(env) {
		outcome = "its image was ended"
	} else {
		env.DeleteProcess(env)
	}

	report(outcome)

	return true
}

// debuggedFailure is processFailure for a process whose debugger session
// runs its image (processdebug.go), which is told of each step's result
// and acts on it: for a failure of govax's, the image is ended with
// SS$_BUGCHECK and the operator told, and the result returned for the
// session is the image's end, as after $EXIT, so the session shows the
// status and not the error's text, which is govax's own and the
// operator's to see. Any other err is returned as it is.
func (m *Machine) debuggedFailure(env *corevms.Environment, err error) error {
	if err == nil || env == m.processOne {
		return err
	}

	report, end, failed := m.failImage(err, env)
	if !failed {
		return err
	}

	report("its image was ended")

	return end
}

// failImage is the first half of processFailure: if err is a failure of
// govax's (as processFailure defines one), failed is true, env's image
// has been ended with SS$_BUGCHECK as its status, end is what ending it
// returned (cpu.ErrConsoleCallReturned, as an image's own exit gives),
// and report tells the operator, given what became of the process.
func (m *Machine) failImage(err error, env *corevms.Environment) (report func(outcome string), end error, failed bool) {
	psl := m.CPU.PSL()
	if psl.IS() || psl.CurMod() < registers.Supervisor || m.engineStop(err) {
		return nil, nil, false
	}

	pc, mode := m.Engine.InstructionPC(), failureModes[psl.CurMod()]

	// The engine stopped itself for a halt a service asked for: it runs
	// on.
	m.Engine.ClearHalted()

	env.Process.ExitStatus = ssBugCheck
	m.CPU.SetGPR(registers.R0, ssBugCheck)

	end = m.Engine.EndImage()

	return func(outcome string) {
		env.System.ReportProcessFailure(env, pc, outcome+" in "+mode+" mode with SS$_BUGCHECK", err)
	}, end, true
}

// engineStop reports whether err is one of the stops the engine and the
// machine make on purpose, which a run loop or the debugger acts on,
// rather than a failure: an image's end, a halt, the attention key, a
// limit, a fault the debugger asked to be stopped at, an exception with
// no handler in the machine's vectors, or the scheduler finding nothing
// to run.
//
// A halt is one of them except from the outer modes of a multiuser
// system. HALT itself faults there, and XFC's halts do (SECURITY.md,
// S1-2), so a halt reaching here was asked for by a service in Go, on a
// program's say (SYS$CLI given a request it doesn't know). A single-user
// govax stops for it, as its console expects; a multiuser system must
// not.
func (m *Machine) engineStop(err error) bool {
	if errors.Is(err, cpu.ErrHalted) || errors.Is(err, cpu.ErrHaltedSilent) {
		return !m.ConsoleClosed()
	}

	var (
		faultBreak *cpu.FaultBreak
		noHandler  *cpu.ConsoleHandlerFault
	)

	return errors.Is(err, cpu.ErrConsoleCallReturned) ||
		errors.Is(err, cpu.ErrAttention) ||
		errors.Is(err, cpu.ErrInstructionLimitExceeded) ||
		errors.Is(err, cpu.ErrTimeLimitExceeded) ||
		errors.Is(err, cpu.ErrNoExceptionHandler) ||
		errors.Is(err, cpu.ErrUnhandledVector) ||
		errors.Is(err, corevms.ErrNoComputableProcess) ||
		errors.As(err, &faultBreak) ||
		errors.As(err, &noHandler)
}
