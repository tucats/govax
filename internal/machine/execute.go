package machine

import (
	"errors"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// Execute runs the CPU starting at the current PC (or startAddr, if
// non-nil) until it halts, hits a breakpoint, or an unhandled fault stops
// it — the console's GO/EXECUTE command.
//
// The run itself belongs to the debugger (docs/planning/PHASE-42 - debugger
// package.md, subtask 4): the breakpoints, the run loop, and the stop messages
// are in internal/debugger. With one installed, this starts a session and
// returns when the program ends or the debugger stops it (the DBG>
// prompt then follows). A bare Console with none, as many of this
// package's own tests use, runs the program to its end with no
// breakpoints.
func (m *Machine) Execute(startAddr *uint32) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if err := m.Hooks.ProcessOneOnly("GO"); err != nil {
		return err
	}

	if m.Debugger != nil {
		return m.Debugger.Start(Activation{Kind: ActivateGo, Addr: startAddr})
	}

	if err := m.ReturnToProcessOne(); err != nil {
		return err
	}

	if startAddr != nil {
		m.CPU.SetGPR(registers.PC, *startAddr)
	}

	m.Engine.BeginRun()
	defer m.Engine.EndRun()

	return m.RunPlain()
}

// Call invokes the procedure at addr with the given arguments (pushed
// right-to-left, as a real CALLS instruction does; see
// cpu.Engine.CallEntry) and runs it until it returns. RUN's IMAGE$INIT
// driver, the CHF's condition handlers, and the CALL command all come
// through here. With step true, only the routine's first instruction runs
// (CALL/STEP), which needs the debugger.
//
// As with Execute, a debugger, when installed, runs it (and so honors
// breakpoints, docs/planning/PHASE-42 - debugger package.md bug 1); a bare Console
// runs it to its end.
func (m *Machine) Call(addr uint32, step bool, args ...uint32) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if err := m.Hooks.ProcessOneOnly("CALL"); err != nil {
		return err
	}

	if m.Debugger != nil {
		return m.Debugger.Start(Activation{Kind: ActivateCall, Addr: &addr, Step: step, Args: args})
	}

	if step {
		return vmserrors.New(vmserrors.DBG_NOTAVAILABLE)
	}

	if err := m.ReturnToProcessOne(); err != nil {
		return err
	}

	if err := m.EnterRoutine(addr, args...); err != nil {
		return err
	}

	m.Engine.BeginRun()
	defer m.Engine.EndRun()

	return m.RunPlain()
}

// Step is the console's STEP command: the debugger does the stepping, and
// a STEP always leaves it stopped, so the session it starts stays open
// for the next command. mode is "", INTO, OVER, or RETURN ("" being the
// debugger's own default, SET STEP).
func (m *Machine) Step(startAddr *uint32, mode string) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if m.Debugger == nil {
		return vmserrors.New(vmserrors.DBG_NOTAVAILABLE)
	}

	return m.Debugger.Start(Activation{Kind: ActivateStep, Addr: startAddr, StepMode: mode})
}

// RunPlain runs the CPU until something ends the run, honoring no
// breakpoints: what GO and CALL do on a console without a debugger.
func (m *Machine) RunPlain() error {
	for {
		if err := m.BeginStep(); err != nil {
			return m.ReportStop(err)
		}

		if err := m.StepMachine(); err != nil {
			return m.ReportStop(err)
		}
	}
}

// BeginStep lets the scheduler switch processes now, if it's due to at
// this boundary, so that what a run loop looks at before the next
// instruction (its PC, for a breakpoint or the trace) is the process
// that will run it (cpu.Engine.SwitchIfDue). Run loops call it before
// those checks, then StepMachine.
//
// A process whose debugger session runs its image is held here while
// the session waits (processdebug.go).
func (m *Machine) BeginStep() error {
	if err := m.Engine.SwitchIfDue(); err != nil {
		return err
	}

	return m.holdDebugged()
}

// StepMachine executes one instruction of whichever process the CPU is
// running (Engine.Step), for the console's and the debugger's run loops.
// With several processes (docs/planning/PHASE-44 - scheduler.md, subtask 7), only
// process 1's image ending ends the run, as only process 1's image is the
// console's RUN, CALL, or GO: another process whose image ends (its main
// routine returning, or $EXIT, both of which reach Step as
// cpu.ErrConsoleCallReturned) is deleted (corevms.System.DeleteProcess,
// docs/planning/PHASE-45 - create and delete process.md), and the run goes on
// with the processes that are left. An error that is govax's own failure
// in something it did for another process's outer-mode code ends that
// process's image too (processFailure). Every other
// error, a HALT in another process included (HALT stops the machine,
// whoever runs it), is returned as Step returned it.
func (m *Machine) StepMachine() error {
	debugged := m.debuggedRunning()

	err := m.Engine.Step()

	// A debugged process's session hears of each instruction it runs
	// (processdebug.go). A failure of govax's own reaches it as the
	// image's end (debuggedFailure).
	if debugged != nil {
		err = m.debuggedFailure(debugged, err)

		// An exit that is the process's end too isn't the session's to
		// take: the process is deleted below, and its session with it.
		ends := err != nil && debugged.ExitDeletesProcess()

		if !ends && m.ProcessSteps.AfterInstruction(debugged, err) {
			return nil
		}
	}

	if err == nil {
		return nil
	}

	if env := m.RunningProcess(); env != m.processOne && errors.Is(err, cpu.ErrConsoleCallReturned) {
		// An image a subprocess's CLI ran has ended, and the CLI goes on
		// (subcli.go); otherwise the process's own run is over. It is
		// over too when the image deleted its process, or exited from
		// executive or kernel mode (corevms's ExitDeletesProcess).
		if env.ExitDeletesProcess() || !m.Hooks.CLIImageEnded(env) {
			env.DeleteProcess(env)
		}

		return nil
	}

	// A failure of govax's own while it did something for another
	// process's program ends that process's image, and the machine runs
	// on (processfailure.go).
	if env := m.RunningProcess(); env != nil && env != m.processOne && m.processFailure(env, err) {
		return nil
	}

	return err
}

// ReportStop handles every "the run stopped for a benign, expected
// reason" outcome Engine.Step can produce -- a HALT instruction, a Ctrl-C
// interrupt (see cpu.Engine.Attention), and this project's own
// -instruction-limit/-time-limit guards (docs/planning/PHASE-15 - host system
// ux.md's sub-phase 2) --
// by printing a matching console message and returning nil, so
// the debugger's run loops can just call this
// on any Step error. Any other error (an unhandled fault, a real Go error)
// is returned unchanged for the caller to propagate.
func (m *Machine) ReportStop(err error) error {
	switch {
	// A RET popping a console-initiated CallEntry frame (Console.Call,
	// whether or not /STEP) is clean, expected completion, not an error.
	// No message is printed here, matching Call's own pre-existing silent
	// return on this same condition.
	case errors.Is(err, cpu.ErrConsoleCallReturned):
		// A routine that was called while process 1's image was stopped
		// has returned: the image is as it was (imagecall.go).
		if m.returnToImage() {
			return nil
		}

		if m.imageActive {
			m.imageActive = false

			// The image's completion status, for RUN to report
			// (imageCompletion).
			if m.processOne != nil {
				m.imageStatus, m.imageEnded = m.processOne.Process.ExitStatus, true
			}

			// An image in user mode ends by $EXIT, which gives the
			// console its mode and stack back before this is reached.
			// Should a return reach here with the image still in user
			// mode, the console gets its mode and stack back now.
			if m.imageInUserMode {
				m.restoreConsole()
			}

			// RUN, when it is waiting to report the image's status,
			// finishes the rundown after the report (endImageRundown).
			if m.statusReported {
				m.endImageRundown()
			} else {
				m.ImageRundown()
			}
		}

		return nil

	case errors.Is(err, cpu.ErrHalted):
		// A HALT in a process other than process 1 is unusual enough to
		// report whatever the verbosity, naming the process.
		if note := m.ProcessNote(); note != "" {
			m.Printf("%%SYSTEM-S-HALT, cpu halted at PC = %08X%s\n", m.CPU.GPR(registers.PC), note)
		} else if m.Verbose {
			m.Printf("%%SYSTEM-S-HALT, cpu halted at PC = %08X\n", m.CPU.GPR(registers.PC))
		}

		return nil

	case errors.Is(err, cpu.ErrAttention):
		// A Ctrl/Y a command procedure acts on stops the image quietly
		// (dclcontroly.go).
		if m.Hooks.ControlYTaken() {
			return nil
		}

		// A Ctrl/C that stops the debugger's run of an image brings the
		// debugger's prompt back with no message, as VMS's debugger
		// does. With no image (the console's own session, on raw
		// machine code) the message says where the run stopped.
		if m.DebuggingImage() {
			return nil
		}

		m.Printf("%%GOVAX-I-ATTENTION, execution interrupted at PC = %08X%s\n", m.CPU.GPR(registers.PC), m.ProcessNote())

		return nil

	case errors.Is(err, cpu.ErrInstructionLimitExceeded):
		m.Printf("%%GOVAX-I-INSTRLIMIT, instruction limit reached at PC = %08X%s\n", m.CPU.GPR(registers.PC), m.ProcessNote())
		m.limitStop = err // a one-shot command fails on it (RunCommandLine)

		return nil

	case errors.Is(err, cpu.ErrTimeLimitExceeded):
		m.Printf("%%GOVAX-I-TIMELIMIT, time limit reached at PC = %08X%s\n", m.CPU.GPR(registers.PC), m.ProcessNote())
		m.limitStop = err // a one-shot command fails on it (RunCommandLine)

		return nil
	}

	// A fault whose SCB vector is kernel.asm's own "console$handler"
	// sentinel isn't a real Go-level error at all -- it's this port's cue to
	// run the VMS Condition Handling Facility search and, failing that,
	// report the exception natively and halt. Checked via errors.As, not
	// folded into the errors.Is switch above, matching the FaultBreak
	// check's own precedent just above it.
	var chf *cpu.ConsoleHandlerFault
	if errors.As(err, &chf) {
		return m.handleConsoleFault(chf)
	}

	return err
}
