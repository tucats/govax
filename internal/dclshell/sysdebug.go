package dclshell

import (
	"errors"
	"io"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmserrors"
)

// SYSDEBUG (docs/planning/PHASE-149 - debugger in any process.md,
// Decision 8).
//
// SYSDEBUG is the machine debugger: kernel mode, any address, the
// machine's commands, at the SYSDBG> prompt; DEBUG/SYSTEM is the same
// command (dcldispatch.go). In single-user govax it opens on the machine
// as it stands, as DEBUG does, but with the machine's commands, which
// DEBUG's session refuses. In a multiuser system it is the operator's, given at
// the console session, and the machine debugger runs where it always
// has, on process 1, which the system loop has parked:
//
//  1. The console session's SYSDEBUG asks the system loop for it
//     (CLISysDebug), and its process waits.
//  2. The loop stops stepping the machine, takes the CPU back for
//     process 1, and runs the session (runSysDebug, then the console's
//     SystemDebugger) with the operator's terminal as its input and
//     output. At its prompt the machine stands still; its GO, STEP, and
//     CALL run it, every process scheduled, the loop's polls made from
//     its run loop (Machine.RunPoll).
//  3. When the session ends, process 1 is parked again, the console
//     session's SYSDEBUG command completes, and the loop goes on.

// errSysDebug is stepSystem's when the console session has asked for
// SYSDEBUG: the loop runs the session before it steps again.
var errSysDebug = errors.New("SYSDEBUG asked for")

// sysDebugRequest is the console session's SYSDEBUG, waiting for the
// system loop: operator is the session's process, whose terminal the
// session uses, and done is set when the session has ended.
type sysDebugRequest struct {
	operator *corevms.Environment
	done     bool
}

// SysDebugAllowed is nil where SYSDEBUG may be given, else its refusal:
// GOVAX-E-NOTSUBPROC in a single-user subprocess, GOVAX-E-NOTOPER in a
// multiuser session other than the console's, and the privilege's
// failure (SS$_NOPRIV) without CMKRNL.
func (c *Interpreter) SysDebugAllowed() error {
	if cli := c.subCLI; cli != nil {
		if !c.Multiuser() {
			return vmserrors.New(vmserrors.GOVAX_NOTSUBPROC, "SYSDEBUG")
		}

		if err := c.OperatorOnly("SYSDEBUG"); err != nil {
			return err
		}
	}

	if c.RTL != nil {
		if st := c.RTL.CommandPrivilege("SYSDEBUG"); st != 0 {
			return vmserrors.New(st)
		}
	}

	return nil
}

// CLISysDebug is SYSDEBUG in a multiuser system's console session: it
// asks the system loop for the session and waits until the session has
// ended. handled is false in process 1's DCL, whose SYSDEBUG opens the
// machine debugger itself.
func (c *Interpreter) CLISysDebug() (handled bool, err error) {
	cli := c.subCLI
	if cli == nil {
		return false, nil
	}

	if c.SystemDebugger == nil {
		return true, vmserrors.New(vmserrors.DBG_NOTAVAILABLE)
	}

	req := &sysDebugRequest{operator: cli.env}
	c.sysDebug = req

	// What the command wrote goes out before the session's banner.
	_ = cli.flush()

	cli.sysDebugging = true
	defer func() { cli.sysDebugging = false }()

	for !req.done {
		cli.handBack(cliYield{kind: yieldOffload, over: func() bool { return req.done }})
	}

	return true, nil
}

// runSysDebug is the system loop's part of SYSDEBUG (see above): process
// 1 takes the CPU back, the session runs, and process 1 is parked again.
// asked is the loop's look at its caller (RunSystem's stop), which the
// session's waits make as the loop's idle does: its DBG> reads, and its
// runs' idles.
func (c *Interpreter) runSysDebug(asked func() bool) error {
	req := c.sysDebug
	sys := c.RTL.System
	eng := c.machine.Engine

	saved := sys.IdleHook
	sys.IdleHook = asked

	defer func() { sys.IdleHook = saved }()

	// The loop's run ends while the session has the machine; its runs
	// are its own.
	eng.EndRun()
	defer eng.BeginRun()

	if err := sys.ReclaimCPU(eng, c.RTL); err != nil {
		return err
	}

	// The session's runs make the loop's polls.
	c.machine.RunPoll = func() {
		sys.PollEvents()
		c.pollHostJobs()
	}

	c.SystemDebugger(req.operator)

	c.machine.RunPoll = nil

	// The time the machine stood still is no one's idle time.
	sys.RestartIdleClocks()

	c.sysDebug = nil
	req.done = true

	if !sys.Park(c.RTL) {
		return errors.New("process 1 can't be parked again after SYSDEBUG")
	}

	return nil
}

// UseOutput makes w the output of the DCL running now (and so the
// machine's messages', Machine.Printf), and returns the call that puts
// the one before it back.
func (c *Interpreter) UseOutput(w io.Writer) (restore func()) {
	saved := c.Out
	c.Out = w

	return func() { c.Out = saved }
}
