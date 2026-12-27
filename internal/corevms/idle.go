package corevms

import (
	"fmt"
	"math"
	"time"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// Idling (docs/planning/PHASE-44 - scheduler.md, subtask 5;
// docs/planning/PHASE-145 - the system loop.md, Decision 1). When no process is
// computable, VMS runs its "null process" until an interrupt makes one
// computable. What govax does then depends on the clock.
//
// With the host's clock (the interactive console's, and always in
// multiuser mode), the scheduler waits in one place (idleHost): a select
// on the System's wake-up (Wake) and a timer set for when the next timer
// of any process is due, at most idleWaitLimit away. The wake-up is
// raised by whatever outside the machine can end a wait: a line's keys
// or hang-up, an interrupt key, a driven terminal's output draining, a
// host program's end. After each wake the waits are tested (pollEvents);
// only after the whole wait does every waiter try its wait again
// (retryWaiters), so an idle system runs its waiters' XFCs at most 20
// times a second, not hundreds.
//
// With the instruction-count clock, where every oracle test runs, time
// is counted in instructions, so the scheduler moves it on to the next
// timer due (cpu.Engine.IdleUntil's jump), expires it, and tests the
// waiters again, until one can run. With no timer pending, nothing but
// CTRL/C (or another key's AST) can end a wait, unless a process waits
// for the host's time (DCL's WAIT, or process 1 lending the CPU between
// its commands): then the scheduler waits in the host, a while, testing
// the waits (hostWait). Otherwise, or after that while, every waiter is
// made to try its wait again (retryWaiters): each spins on its service's
// XFC, as a lone waiting process always has, and the engine checks for
// CTRL/C and the run's instruction and time limits between tries. A
// retry runs instructions, which in quantum-clock mode are emulated
// time, so before hostWait a subprocess's WAIT beside process 1's moved
// the clock on by about a millisecond a retry: WAIT 00:00:05 took 33
// emulated minutes.

// maxIdleJumps bounds the timers one idle call moves time past before
// going back to running instructions. Timers that end no wait (a
// repeating $SCHDWK for a process that isn't hibernating) could
// otherwise keep it jumping forever, never checking for CTRL/C.
const maxIdleJumps = 64

// idleWaitLimit is the longest one idle call sleeps in hardware-clock
// mode, or waits in the host for a host-time wait, before going back to
// running instructions.
const idleWaitLimit = 50 * time.Millisecond

// hostWaitPoll is how often hostWait tests the waits (the
// instruction-count clock's).
const hostWaitPoll = 2 * time.Millisecond

// HostWaitPending reports whether a process waits for something of the
// host's (hostTimedWaiter): its time, a terminal, or a command's offloaded
// work. A test harness that sees every process waiting waits a little
// then, rather than taking the machine to be idle for good.
func (sys *System) HostWaitPending() bool { return sys.hostTimedWaiter() }

// TimerPending reports whether any process has a timer to come or a
// wait with a time limit: an idle system will have something to do when
// it is due. A test harness that types when the system is idle waits for
// it rather than taking the system to be stuck.
func (sys *System) TimerPending() bool {
	_, ok := sys.nextTimer()

	return ok
}

// nextTimer returns when the next timer of any process is due, or a
// wait's time limit (Environment.waitDeadline) runs out, and false if
// no process has either.
func (sys *System) nextTimer() (uint64, bool) {
	next := uint64(math.MaxUint64)
	found := false

	for _, env := range sys.procs.slots {
		if env == nil {
			continue
		}

		for _, t := range env.timers {
			if t.expiry < next {
				next, found = t.expiry, true
			}
		}

		if d := env.waitDeadline; d != 0 && d < next {
			next, found = d, true
		}
	}

	if d, ok := sys.Locks.NextDeadlockCheck(); ok && d < next {
		next, found = d, true
	}

	// A timed terminal read (terminal.go).
	if d, ok := sys.nextTerminalDeadline(); ok && d < next {
		next, found = d, true
	}

	// A batch job held until a time (batch.go).
	if d, ok := sys.queues.nextJobTime(); ok && d < next {
		next, found = d, true
	}

	// The vault's next action (vault.go).
	if d, ok := sys.nextVaultTime(); ok && d < next {
		next, found = d, true
	}

	return next, found
}

// idle runs when the scheduler finds no computable process: it moves
// time on, timer by timer, until a process can run, and returns it (see
// this file's opening comment). If no timer brings one, every waiter
// retries, and the first is returned.
func (sys *System) idle(e *cpu.Engine) (sched.Handle, bool) {
	trace := sys.cpu.DebugEnabled(registers.DebugProcess)

	// The system loop looks first: it may stop, or type a line that ends
	// a wait.
	if hook := sys.IdleHook; hook != nil {
		if hook() {
			return 0, false
		}

		sys.pollEvents()

		if h, ok := sys.sched.Reschedule(); ok {
			return h, true
		}
	}

	// In quantum-clock mode a wait for the host's time is waited for in
	// the host, the clock following the host's up to the next timer, not
	// jumping to it: a timer comes due about when it would with the host's
	// clock, after a WAIT shorter than it is over.
	if e != nil && !e.HardwareClock() && sys.hostTimedWaiter() {
		if h, ok := sys.hostWait(e); ok {
			return h, true
		}

		sys.retryWaiters()

		return sys.sched.Reschedule()
	}

	if e != nil && e.HardwareClock() {
		return sys.idleHost(e)
	}

	for jumps := 0; e != nil && jumps < maxIdleJumps; jumps++ {
		t, ok := sys.nextTimer()
		if !ok {
			break
		}

		if trace {
			now := e.SystemTime()
			// The null process's time so far is in the trace too: the
			// idle time about to pass will be added to it.
			fmt.Fprintf(sys.cpu.DebugWriter(), "DEBUG(PROCESS): IDLE for %d ms; NULL has had %d ms\n",
				(max(t, now)-now)/10_000, sys.NullTime()/10_000)
		}

		// The idle time is the null process's: IdleUntil's jump moves the
		// system time alone, and its sleep pauses the busy-time meter.
		reached := e.IdleUntil(t, idleWaitLimit)

		sys.pollEvents()

		if h, ok := sys.sched.Reschedule(); ok {
			return h, true
		}

		if !reached {
			break
		}
	}

	if _, ok := sys.nextTimer(); !ok && !sys.idleSpinning {
		sys.idleSpinning = true

		if trace {
			fmt.Fprintln(sys.cpu.DebugWriter(), "DEBUG(PROCESS): IDLE: every process waits and no timer is due; waiting for CTRL/C")
		}
	}

	// A process waiting for a line: wait for the terminal, a while, in
	// the host rather than spinning, then look again.
	if _, ok := sys.nextTimer(); !ok && sys.waitForTerminalInput(idleWaitLimit) {
		sys.pollEvents()

		if h, ok := sys.sched.Reschedule(); ok {
			return h, true
		}
	}

	if _, ok := sys.nextTimer(); !ok {
		if h, ok := sys.hostWait(e); ok {
			return h, true
		}
	}

	sys.retryWaiters()

	return sys.sched.Reschedule()
}

// hostWait waits in the host, up to idleWaitLimit, while a process waits
// for the host's time and no other can run, testing the waits every
// hostWaitPoll, and returns the process that can run when one can. The
// time is the null process's. In quantum-clock mode the emulated clock is moved on
// by the host's time, no further than the next timer, as HostIdle moves
// it, and stays where it is with no timer pending, as it does while
// process 1 waits alone. It returns false at once when no process waits
// for the host's time.
func (sys *System) hostWait(e *cpu.Engine) (sched.Handle, bool) {
	if !sys.hostTimedWaiter() {
		return 0, false
	}

	defer sys.PauseBusy()()
	defer sys.markIdle()()

	start := time.Now()
	from := uint64(0)

	if e != nil {
		from = e.SystemTime()
	}

	for deadline := start.Add(idleWaitLimit); time.Now().Before(deadline); {
		if e != nil && e.AttentionRequested() {
			break
		}

		time.Sleep(hostWaitPoll)

		if t, ok := sys.nextTimer(); ok && e != nil && !e.HardwareClock() {
			elapsed := uint64(time.Since(start) / (time.Second / vmsdef.TicksPerSecond))
			e.IdleUntil(min(t, from+elapsed), 0)
		}

		sys.pollEvents()

		if h, ok := sys.sched.Reschedule(); ok {
			return h, true
		}
	}

	return 0, false
}

// idleHost is idle with the host's clock (see this file's opening
// comment): it waits for the wake-up or the next timer, testing the waits
// after each, for up to idleWaitLimit in all, and returns the process
// that can run when one can. The waiting is the null process's time.
// After the whole wait, or a key that asks for the engine's attention,
// every waiter tries its wait again.
func (sys *System) idleHost(e *cpu.Engine) (sched.Handle, bool) {
	trace := sys.cpu.DebugEnabled(registers.DebugProcess)
	limit := time.Now().Add(idleWaitLimit)

	for !e.AttentionRequested() {
		wait := time.Until(limit)
		if wait <= 0 {
			break
		}

		t, timed := sys.nextTimer()
		if timed {
			now := e.SystemTime()
			wait = min(wait, time.Duration(max(t, now)-now)*100) // VMS time is in 100 ns units
		} else if !sys.idleSpinning {
			sys.idleSpinning = true

			if trace {
				fmt.Fprintln(sys.cpu.DebugWriter(), "DEBUG(PROCESS): IDLE: every process waits and no timer is due; waiting for a wake-up")
			}
		}

		if trace && timed {
			fmt.Fprintf(sys.cpu.DebugWriter(), "DEBUG(PROCESS): IDLE for %d ms; NULL has had %d ms\n",
				wait/time.Millisecond, sys.NullTime()/10_000)
		}

		if wait > 0 {
			sys.idleWait(wait)
		}

		if hook := sys.IdleHook; hook != nil && hook() {
			return 0, false
		}

		sys.pollEvents()

		if h, ok := sys.sched.Reschedule(); ok {
			return h, true
		}

		// A timer or a wait's time limit that has come and ends no wait
		// (a $SCHDWK for a process that isn't hibernating) would have the
		// loop go round with nothing to wait for: the waiters retry.
		if wait <= 0 {
			break
		}
	}

	sys.retryWaiters()

	return sys.sched.Reschedule()
}

// idleWait waits in the host for d, or until the wake-up is raised, as
// the null process's time.
func (sys *System) idleWait(d time.Duration) {
	defer sys.PauseBusy()()
	defer sys.markIdle()()

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-sys.wakeup:
	case <-timer.C:
	}
}

// markIdle says the machine waits in the host with no process to run,
// until the function it returns is called: idleWait, hostWait, and
// waitForTerminalInput, the three places the machine's waits for the
// host come down to. It calls the idle notification, if one is set.
func (sys *System) markIdle() func() {
	sys.idleNow.Store(true)

	if notify := sys.idleNotify.Load(); notify != nil {
		(*notify)()
	}

	return func() { sys.idleNow.Store(false) }
}

// Idle reports whether the machine waits in the host now, with no process
// to run: every process waits, for a key, a timer, or the host. It is
// safe from any goroutine, and is what a script's WAIT INPUT asks of the
// machine (with the terminal's read armed and its output sent). It can
// say false for a moment between two of the idle loop's waits, never
// true while a process runs.
func (sys *System) Idle() bool { return sys.idleNow.Load() }

// SetIdleNotify gives the function called, on the machine's goroutine,
// each time the machine begins to wait in the host with no process to
// run; nil removes it. It must not call into the System: it signals a
// script engine on another goroutine.
func (sys *System) SetIdleNotify(notify func()) {
	if notify == nil {
		sys.idleNotify.Store(nil)

		return
	}

	sys.idleNotify.Store(&notify)
}

// IdleWait waits in the host for the wake-up, up to idleWaitLimit, as
// the null process's time: the system loop's wait when there is no
// process to schedule at all.
func (sys *System) IdleWait() { sys.idleWait(idleWaitLimit) }

// IdleRetries is how many rounds of retries (retryWaiters) the idle loop
// has made since the System began: a test holds an idle system to its
// rate.
func (sys *System) IdleRetries() uint64 { return sys.idleRetries.Load() }

// hostTimedWaiter reports whether a process waits for the host's time.
func (sys *System) hostTimedWaiter() bool {
	// A timed terminal read waits for someone to type: the host's time,
	// not a jump to its limit.
	if _, ok := sys.nextTerminalDeadline(); ok {
		return true
	}

	// A driven terminal's waiting $QIO write waits for its line to take
	// the output, or for a key that ends a read.
	if len(sys.writing) > 0 {
		return true
	}

	for _, env := range sys.procs.slots {
		if env != nil && env.waiting != nil && env.waiting.hostTimed && !env.suspended {
			return true
		}
	}

	return false
}
