package corevms

import (
	"time"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// Giving the CPU up between DCL commands (docs/planning/PHASE-50, subtask 21).
//
// The command interpreter is Go, so a DCL command takes no instructions,
// and nothing but a process's own wait or quantum end would let another
// process run. Two things give the CPU up of their own accord:
//
//   - A subprocess's CLI, after each command it runs, yields from its
//     shim (Yield): the process stays computable, going to the back of
//     its priority's queue, and its shim's XFC runs again, with the next
//     command, when the scheduler next chooses it. Its DCL's WAIT waits
//     in the scheduler instead (WaitUntil).
//   - Process 1's DCL runs between machine runs, with the CPU stopped.
//     Between its commands, the console lends the CPU (LendCPU): process
//     1 yields, or waits for a WAIT's time, and the machine runs the
//     other processes until the scheduler chooses process 1 again, when
//     the console stops it, before process 1 runs anything, and goes on
//     with its next command. ReclaimCPU takes the CPU back early.

// Yield is a shim's way to give the CPU up while staying computable: it
// returns ErrWait, so the shim's XFC runs again when the process is next
// chosen, with no wait (see enterWait). Without the scheduler, the XFC
// simply runs again at the next instruction.
func (env *Environment) Yield() error {
	env.pendingWait = &waitCondition{yield: true}

	return ErrWait
}

// Again is a service's way to do a long piece of work a part at a time:
// it returns ErrWait, so the service's XFC is the process's next
// instruction, and the service goes on from where it kept its place. The
// process neither waits nor gives the CPU up; each part is an instruction
// like any other, counted in the process's quantum, with an AST
// delivered or the scheduler called before the next if one is due. Work
// whose length a program decides (the search of a chain of call frames
// that loops, condition.go's searchSlice) is done so, or the one
// instruction it was done in would never end, and nothing else in the
// system would run.
func (env *Environment) Again() error {
	env.pendingWait = &waitCondition{again: true}

	return ErrWait
}

// WaitUntil is a shim's way to wait until over reports true, in LEF,
// woken with a timer's boost. over is a test of the host's time (DCL's
// WAIT in a subprocess), which the scheduler waits in the host for. deadline, when not 0, is the system time
// (Clock) by which over is expected to be true, so the scheduler, with
// nothing to run, idles until then rather than retrying the wait at
// once.
func (env *Environment) WaitUntil(over func() bool, deadline uint64) error {
	env.waitDeadline = deadline

	err := env.waitOn(sched.StateLEF, sched.ResourceNone, sched.ClassTimer, over)
	env.pendingWait.hostTimed = true

	return err
}

// TimerWait is WaitUntil for DCL's WAIT command, which is a timer
// request on VMS: while the process waits, the wait holds one of its
// job's timer queue entries (quotause.go's outstandingTimers).
func (env *Environment) TimerWait(over func() bool, deadline uint64) error {
	err := env.WaitUntil(over, deadline)
	env.pendingWait.timer = true

	return err
}

// WaitFor is a shim's way to wait until over reports true, in LEF, woken
// with a timer's boost: a wait for something another process does, which
// the scheduler tests at each of its calls. deadline, when not 0, is the
// system time by which the shim gives up, so the scheduler, with nothing
// to run, moves time on to it; the shim runs again then (or when over is
// true) and decides. Unlike WaitUntil's, the wait isn't for the host's
// time.
func (env *Environment) WaitFor(over func() bool, deadline uint64) error {
	env.waitDeadline = deadline

	return env.waitOn(sched.StateLEF, sched.ResourceNone, sched.ClassTimer, func() bool {
		return over() || (deadline != 0 && env.Clock() >= deadline)
	})
}

// LendCPU makes env, the scheduler's current process, give the CPU up
// between instructions, while it runs nothing (process 1, between two of
// its DCL commands): it yields, staying computable, if over is nil, or
// else waits in LEF until over reports true, with deadline as
// WaitUntil's. The next instruction boundary chooses who runs. It
// reports false, changing nothing, when there is no scheduler or env
// isn't current.
func (sys *System) LendCPU(env *Environment, over func() bool, deadline uint64) bool {
	if sys.engine == nil {
		return false
	}

	if h, ok := sys.sched.Current(); !ok || h != handle(env) {
		return false
	}

	if over == nil {
		sys.sched.Yield()
		sys.requestReschedule()

		return true
	}

	env.waitDeadline = deadline

	// Process 1 runs nothing of its own while it lends the CPU, so an AST
	// queued to it doesn't end the wait: DCL's next run takes it.
	env.pendingWait = &waitCondition{state: sched.StateLEF, class: sched.ClassTimer, over: over, ignoreASTs: true, hostTimed: true}
	env.enterWait(true)

	return true
}

// Park takes env, the scheduler's current process, out of the way for
// good, while the system loop runs (docs/planning/PHASE-145 - the system
// loop.md, Decision 3): process 1 hibernates, in HIB, in a wait that no
// test ends, that the idle loop's retries pass over, and that ASTs don't
// end, so the scheduler never chooses it; only ReclaimCPU ends it. The
// wait isn't for the host's time. It reports false, changing nothing,
// when there is no scheduler or env isn't current.
func (sys *System) Park(env *Environment) bool {
	if sys.engine == nil {
		return false
	}

	if h, ok := sys.sched.Current(); !ok || h != handle(env) {
		return false
	}

	env.waitDeadline = 0
	env.pendingWait = &waitCondition{state: sched.StateHIB, class: hibernateBoost, over: func() bool { return false }, ignoreASTs: true, parked: true}
	env.enterWait(true)

	return true
}

// HostIdle is the console's idle time: wait blocks in the host, process
// 1's DCL waiting for a terminal line while every other process waits
// (docs/planning/PHASE-51, subtask 4). As with the scheduler's own idling
// (idle.go), the time it takes is no process's CPU time: the busy-time
// meter is paused over it. In
// quantum-clock mode, where emulated time counts instructions and so
// stands still meanwhile, the clock is moved on by the host time wait
// took, but no further than the next timer of any process, so that a
// timer comes due about when it would have with the host's clock. With
// no timer pending, the clock stays where it was, as it does while the
// prompt waits with no other process. Then the job controller looks at
// the time (pollQueueTimer), so a batch job held until a time that has
// come starts while process 1 waits alone.
func (sys *System) HostIdle(e *cpu.Engine, wait func()) {
	defer sys.PauseBusy()()

	start := time.Now()

	wait()

	if t, ok := sys.nextTimer(); ok && e != nil && !e.HardwareClock() {
		elapsed := uint64(time.Since(start) / (time.Second / vmsdef.TicksPerSecond))
		e.IdleUntil(min(t, e.SystemTime()+elapsed), 0)
	}

	sys.pollQueueTimer()
}

// ReclaimCPU gives env, which lent the CPU (LendCPU), the CPU back now,
// whoever holds it: a wait it lent the CPU for ends, and it becomes the
// current process, the one the CPU holds.
func (sys *System) ReclaimCPU(e *cpu.Engine, env *Environment) error {
	if env.waiting != nil {
		env.waitDeadline = 0
		env.endWait(sched.ClassNull)
	}

	if sys.Current() != env {
		return sys.SwitchCPU(e, env)
	}

	if h, ok := sys.sched.Current(); !ok || h != handle(env) {
		return sys.sched.Choose(handle(env))
	}

	return nil
}
