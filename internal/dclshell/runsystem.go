package dclshell

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/registers"
)

// The system loop (docs/planning/PHASE-145 - the system loop.md,
// Decision 2).
//
// In single-user govax, process 1's DCL drives the machine: it runs
// commands, and between them lends the CPU to the other processes
// (dcllend.go). A multiuser system has no such driver. Once it has
// booted, the main goroutine calls RunSystem, which parks process 1 for
// good (corevms's Park) and steps the engine while any process is
// computable. When none is, the scheduler's idle waits, as the null
// process's time, for the System's wake-up or the next timer: a key, a
// hang-up, a host program's end.
//
// Nothing new hands the CPU over. Each session's DCL runs on a goroutine
// of its own and is entered from the engine, through its CLI's shim,
// which blocks until the DCL hands the CPU back (subcli.go). So whoever
// steps the engine runs every session's DCL as well, one thing at a time.
//
// Between bursts of instructions the loop asks its caller whether to
// stop, polls the System's events and the host programs, and goes on.
// The caller is asked too when no process is computable, before the
// scheduler waits (corevms's IdleHook): a test harness types its next
// line there, and a shutdown request is seen at once.

// systemBurst is how many instructions RunSystem steps between its looks
// at stop: at 10 to 20 million instructions a second, under a
// millisecond.
const systemBurst = 10_000

// RunSystem is the system loop (see above). It parks process 1, whose
// DCL this must be, and steps the engine until stop reports true, then
// gives process 1 the CPU back. stop is called between bursts and when
// no process is computable; it may type at terminals. An error is a stop
// of the engine inside the loop (a HALT in kernel mode, a machine
// check): a system failure, reported as a run's stop is, and returned.
func (c *Interpreter) RunSystem(stop func() bool) error {
	if c.subCLI != nil || c.RTL == nil || c.RTL != c.machine.ProcessOne() || c.machine.Engine == nil {
		return errors.New("the system loop runs only from process 1's DCL")
	}

	sys := c.RTL.System

	if !sys.Park(c.RTL) {
		return errors.New("process 1 can't be parked: the scheduler is off, or process 1 isn't current")
	}

	defer func() {
		if err := c.RTL.ReclaimCPU(c.machine.Engine, c.RTL); err != nil {
			c.Printf("%%%s\n", err)
		}
	}()

	var announce announceState

	stopped := false
	asked := func() bool {
		c.refreshAnnouncement(&announce)

		stopped = stopped || stop()

		return stopped
	}

	// SYSDEBUG asked for while every process waits ends the idle too.
	sys.IdleHook = func() bool { return asked() || c.sysDebug != nil }
	defer func() { sys.IdleHook = nil }()

	c.machine.Engine.BeginRun()
	defer c.machine.Engine.EndRun()

	for {
		// What happened since the last look (a line typed or hung up
		// while nothing ran) is seen before stop is asked.
		sys.PollEvents()
		c.pollHostJobs()

		// The console session's SYSDEBUG (sysdebug.go).
		if c.sysDebug != nil {
			if err := c.runSysDebug(asked); err != nil {
				return err
			}

			continue
		}

		if asked() {
			return nil
		}

		err := c.stepSystem(systemBurst)

		switch {
		case err == nil, errors.Is(err, errSysDebug):
		case errors.Is(err, corevms.ErrNoComputableProcess):
			// The loop was asked to stop while idle, or no process but
			// process 1 is left: wait for something to happen.
			if !stopped && c.sysDebug == nil {
				sys.IdleWait()
			}
		default:
			if msg := c.machine.ReportStop(err); msg != nil {
				c.Printf("%%%s\n", msg)
			}

			return err
		}
	}
}

// stepSystem steps the engine n instructions, whoever the scheduler
// chooses, and returns the first error.
func (c *Interpreter) stepSystem(n int) error {
	for range n {
		if err := c.machine.BeginStep(); err != nil {
			return err
		}

		if c.machine.RunningProcess() == c.RTL {
			return errors.New("the system loop chose process 1, which is parked")
		}

		finish := c.machine.TraceStep(c.machine.CPU.GPR(registers.PC), false)

		if err := c.machine.StepMachine(); err != nil {
			return err
		}

		finish()

		if c.sysDebug != nil {
			return errSysDebug
		}
	}

	return nil
}
