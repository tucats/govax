package dclshell

import (
	"errors"
	"sync/atomic"
	"time"
)

// Offloading a long command's computation (docs/planning/PHASE-146 -
// commands in Go.md, Decisions 3 and 4).
//
// A compile is mostly computation that touches nothing of the machine's:
// the compiler and MACRO are plain Go. A yield point can't split it, so the
// command runs that part on a goroutine of its own, the work, and its
// process waits meanwhile as for I/O, in LEF: the other processes have the
// machine. When the work needs a file (an INCLUDE, a text library's
// module, STARLET.MLB), it asks for the baton: its call is handed to the
// command's own goroutine, the DCL's, which runs it when its process next
// has the CPU, so RMS only ever runs where it always has. The DCL's
// goroutine does nothing else meanwhile: it waits, serves a call, and waits
// again, until the work is done.
//
//   - A session's DCL waits by handing back yieldOffload: its shim waits
//     (WaitUntil) until the work is done or has a call. Process 1's DCL
//     lends the CPU with the same test, as it does between commands
//     (lendCPU).
//   - Either raises the System's wake-up, so that a scheduler idle with
//     every process waiting looks again at once.
//   - The work's time is the host's, charged to no process, as no DCL
//     command's is.
//   - With the instruction-count clock the work runs inline, as before, so
//     that a run is the same every time: offloading needs the host's clock
//     (unless a test asks for it: OffloadAlways).
//   - A Ctrl/Y doesn't end the wait: like any DCL command's, it is noted and
//     acted on when the command is done.
//   - The process's deletion does end it: the DCL unwinds as at any wait
//     (errCLIAborted), and the work is abandoned. It runs on, unobserved;
//     its next call for the baton returns errOffloadAbandoned without
//     running anything, so a compile that still needs a file stops soon,
//     and one that doesn't finishes in the background, touching nothing
//     shared. Its result is dropped.

// errOffloadAbandoned is a baton call's error from work whose command is
// gone: its process was deleted.
var errOffloadAbandoned = errors.New("the command's process has been deleted")

// offload is one command's offloaded work while it runs.
type offload struct {
	// pending is set when the work has a call for the baton or is done: the
	// DCL's wait test.
	pending atomic.Bool

	// done is set when the work has returned; failure is its panic, if it
	// panicked, which the DCL raises again.
	done    atomic.Bool
	failure any

	// calls carries a call for the baton to the DCL's goroutine.
	calls chan batonCall

	// abandoned is closed when the command is gone (see above).
	abandoned chan struct{}

	// wake raises the System's wake-up; signal, too, is given a value
	// then, for process 1's DCL when it waits in the host.
	wake   func()
	signal chan struct{}
}

// notify sets the DCL's wait test, and raises the wake-up.
func (o *offload) notify() {
	o.pending.Store(true)

	select {
	case o.signal <- struct{}{}:
	default:
	}

	o.wake()
}

// batonCall is one call for the baton: call, run on the DCL's goroutine,
// which closes ran after it.
type batonCall struct {
	call func()
	ran  chan struct{}
}

// baton runs call with the baton (see above), waiting until it has run. It
// is the work's, on any of the work's goroutines. A nil call runs nothing
// and doesn't wait: it reports, at once, whether the command is gone.
func (o *offload) baton(call func()) error {
	select {
	case <-o.abandoned:
		return errOffloadAbandoned
	default:
	}

	if call == nil {
		return nil
	}

	c := batonCall{call: call, ran: make(chan struct{})}

	select {
	case o.calls <- c:
	case <-o.abandoned:
		return errOffloadAbandoned
	}

	o.notify()

	select {
	case <-c.ran:
		return nil
	case <-o.abandoned:
		return errOffloadAbandoned
	}
}

// ready is the DCL's wait test: the work is done or has a call.
func (o *offload) ready() bool { return o.pending.Load() }

// canOffload reports whether the DCL running now may offload a command's
// work (see above): with the hardware clock or OffloadAlways, in a session's
// DCL, or in process 1's when it may lend the CPU; never inside a machine
// run.
func (c *Interpreter) canOffload() bool {
	switch {
	case c.RTL == nil, c.machine.Engine == nil, c.consoleCommands > 0, !c.Running():
		return false
	case !c.machine.Engine.HardwareClock() && !c.OffloadAlways:
		return false
	case c.subCLI != nil:
		return true
	}

	return c.canLend()
}

// CommandOffload runs work, a command's computation, on a goroutine of its
// own while the command's process waits and the machine runs the others
// (see above). work is given its baton: the call that runs a function of
// its own where RMS may be used. CommandOffload returns when work has; when
// it can't offload, it runs work at once, with a baton that calls
// directly. dclcmd's Context.Offload is it.
func (c *Interpreter) CommandOffload(work func(baton func(call func()) error)) {
	if !c.canOffload() {
		work(func(call func()) error {
			if call != nil {
				call()
			}

			return nil
		})

		return
	}

	o := &offload{
		calls: make(chan batonCall, 1), abandoned: make(chan struct{}),
		wake: c.RTL.System.Wake, signal: make(chan struct{}, 1),
	}

	finished := false

	// The process deleted while it waits: the DCL unwinds through here,
	// and the work is abandoned.
	defer func() {
		if !finished {
			close(o.abandoned)
		}
	}()

	go func() {
		defer func() {
			o.failure = recover()
			o.done.Store(true)
			o.notify()
		}()

		if c.OffloadGate != nil {
			c.OffloadGate()
		}

		work(o.baton)
	}()

	sh := c.Shell

	for {
		select {
		case call := <-o.calls:
			call.call()
			close(call.ran)

			continue
		default:
		}

		if o.done.Load() {
			finished = true

			if o.failure != nil {
				panic(o.failure)
			}

			return
		}

		// The test is cleared before the calls and the end are looked at
		// again, so that one that comes in between sets it again.
		o.pending.Store(false)

		if len(o.calls) > 0 || o.done.Load() {
			continue
		}

		if cli := sh.subCLI; cli != nil {
			cli.handBack(cliYield{kind: yieldOffload, over: o.ready})

			continue
		}

		if ran, stopped := c.lendCPU(o.ready, 0); !ran && !stopped && !o.ready() {
			// Nothing to lend the CPU to, or a key typed at the console
			// waits for DCL: the host waits for the work.
			c.RTL.HostIdle(c.machine.Engine, func() {
				select {
				case <-o.signal:
				case <-time.After(promptPoll):
				}
			})
		}
	}
}
