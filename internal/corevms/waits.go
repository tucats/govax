package corevms

import (
	"errors"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/sched"
)

// Waiting with the scheduler (docs/planning/PHASE-44 - scheduler.md, subtask
// 4).
//
// A service that can't finish yet ($HIBER with no wakeup pending,
// $WAITFR on a clear flag, a $QIOW whose I/O hasn't completed) returns
// ErrWait: the engine backs PC up to the service's XFC instruction, so
// the call is made again later, and finishes then if its wait is over.
// Without the scheduler, "later" is the next instruction: the process
// spins on its XFC, delivering ASTs and expiring timers between tries.
//
// With the scheduler, a waiting process gives the CPU to another. The
// service says what it's waiting for before it returns ErrWait (waitOn):
// a VMS wait state (HIB, LEF, CEF, MWAIT and its resource), the priority
// boost class of the event that will end it, and a Go function that
// reports whether it has ended. SystemService hands that to the
// scheduler (enterWait), which marks the process waiting and asks the
// engine to reschedule. Each time the scheduler is about to choose
// (wakeWaiters), it tests every waiting process: one whose wait has
// ended, or that has an AST it could take, becomes computable, boosted,
// and when it next runs its XFC runs again and finishes (or, after an
// AST, waits again), exactly as before. Testing every waiter at each
// choice can't miss an event, and with a handful of processes it's cheap.
//
// An event that can end a wait is also reported when it happens
// (reportEvent, docs/planning/PHASE-46 - interprocess comm.md subtask 1): an I/O
// request completing, an attention AST, or a timer expiring makes its process
// computable at once, boosted by the event's own class, and may preempt the
// process that caused it, as on VMS. A flag set in a common event flag cluster,
// however it's set, is reported to every process associated with the
// cluster (postFlag, eventflags.go; subtask 4). The test at each choice remains for the
// events that aren't reported this way.

// waitCondition is what a waiting process waits for.
type waitCondition struct {
	// state is the VMS wait state ($GETJPI's JPI$_STATE, SHOW SYSTEM),
	// and resource, for StateMWAIT, which resource.
	state    sched.State
	resource sched.Resource

	// class is the priority boost the process gets when the wait ends:
	// the class of the event that ends it (internal/sched, Table 10-3).
	class sched.Class

	// over reports whether the wait has ended. nil means the service
	// can't tell from outside: the process is made computable at the
	// next choice and tries again (a yield, as the old spin did).
	over func() bool

	// ignoreASTs keeps a queued AST from ending the wait: a process
	// whose deletion waits for its subprocesses (delete.go) runs nothing
	// more of its own.
	ignoreASTs bool

	// parked is process 1's wait while the system loop runs (Park): no
	// test ends it, the retries pass it over, and only ReclaimCPU ends
	// it.
	parked bool

	// yield isn't a wait: the process gives up the CPU staying
	// computable (Environment.Yield, lend.go).
	yield bool

	// again isn't a wait either: the service's XFC is the process's next
	// instruction, with the CPU kept (Environment.Again, lend.go).
	again bool

	// hostTimed says over is a test of the host's time (DCL's WAIT, and
	// process 1 lending the CPU: lend.go), which every scheduling call
	// makes and nothing the process runs can change. The scheduler, with
	// nobody to run, waits in the host for it (idle.go's hostWait) rather
	// than having the process try again.
	hostTimed bool

	// timer says the wait is DCL's WAIT command, a subprocess's or a
	// session's (TimerWait). On VMS that is a timer request, which
	// holds a timer queue entry of the job's (quotause.go's
	// outstandingTimers).
	timer bool
}

// The boost classes govax gives the events that end each kind of wait.
// VMS's own come from whoever reports the event (a timer, an I/O
// completion, a $SETEF), which govax doesn't track; these are its
// choice, unconfirmed: a wakeup or a resource is the book's "Wake a
// Process" and "Resource Available" (3), and an event flag is an I/O
// completion's (2), the commonest reason to wait for one.
const (
	hibernateBoost = sched.ClassResourceAvailable
	eventFlagBoost = sched.ClassIOCompletion
	resourceBoost  = sched.ClassResourceAvailable
)

// waitOn records why the service now running must wait, and returns
// ErrWait for it to return. The scheduler, if installed, uses the
// record; without one it's ignored, and the process spins as before.
func (env *Environment) waitOn(state sched.State, resource sched.Resource, class sched.Class, over func() bool) error {
	env.pendingWait = &waitCondition{state: state, resource: resource, class: class, over: over}

	return ErrWait
}

// waitOnFlag is waitOn for an event flag wait: LEF for one of the
// process's own flags (0-63), CEF for a common cluster's (64-127).
func (env *Environment) waitOnFlag(efn uint32, over func() bool) error {
	state := sched.StateLEF
	if efn&0xFF >= 64 {
		state = sched.StateCEF
	}

	return env.waitOn(state, sched.ResourceNone, eventFlagBoost, over)
}

// InstallScheduler makes the System e's scheduling hook (cpu.Scheduler),
// preempting in the modes ProcessSettings.Preempt allows, and lets
// waiting services and events ask e to reschedule. The console calls it
// when vax.process.scheduler is on.
func (sys *System) InstallScheduler(e *cpu.Engine) {
	sys.engine = e

	// The console gives the System the engine's busy-time meter when it
	// sets its clock; a System that has none yet (a test's) gets e's.
	if sys.BusyTime == nil {
		sys.SetBusyTime(e.BusyTime, e.PauseBusy)
	}

	e.SetScheduler(sys, sys.ProcessSettings.Preempt.Modes())
}

// requestReschedule asks the engine to call the scheduler at the next
// instruction boundary: something has changed that may let a waiting
// process run (a $WAKE, ...), or the current one has started to wait.
// Without the scheduler it does nothing.
func (sys *System) requestReschedule() {
	if sys.engine != nil {
		sys.engine.RequestReschedule()
	}
}

// enterWait is SystemService's (and Shim's) step after a service: if it
// returned ErrWait and the scheduler is installed, the process enters
// the service's wait (see waitOn) in the scheduler, which is asked to
// reschedule. A service that waited without saying why waits for
// nothing in particular: it is retried at the next choice.
func (env *Environment) enterWait(waiting bool) {
	w := env.pendingWait
	env.pendingWait = nil

	// The process has run its service: it is no longer one shown in the
	// wait a retry found it in (retryWaiters).
	env.retried = nil

	if !waiting || env.engine == nil {
		return
	}

	if w != nil && w.again {
		return
	}

	if w != nil && w.yield {
		env.sched.Yield()
		env.requestReschedule()

		return
	}

	if w == nil {
		w = &waitCondition{state: sched.StateLEF}
	}

	if err := env.sched.Wait(handle(env), w.state, w.resource); err != nil {
		return // not in the scheduler: nothing to wait in
	}

	if env.waiting == nil {
		env.waiters++
	}

	env.waiting = w
	env.requestReschedule()
}

// endWait makes a waiting process computable, boosted by class. It
// reports whether the process's priority is now at least the current
// process's, so it may preempt it.
func (env *Environment) endWait(class sched.Class) bool {
	env.waiting = nil
	env.waiters--
	preempts, _ := env.sched.Ready(handle(env), class)

	return preempts
}

// reportEvent is an event reported to the scheduler for env's process:
// what VMS's SCH$RSE does when an I/O request completes for it, an AST
// is queued to it, or one of its timers expires (VAX/VMS Internals and
// Data Structures, section 10.2.3). The event matters only if the
// process is waiting: if its wait is now over, or it can now take an
// AST where it waits, it becomes computable at once, boosted by the
// event's class (section 10.2.4, Table 10-3), rather than when the
// scheduler next looks at its waiters (wakeWaiters). The engine is asked
// to reschedule when the process's new priority is at least the current
// one's, so it can preempt. A process that isn't waiting, or is
// suspended, ignores the event, as SCH$RSE ignores one that isn't
// significant for the process's state; and without the scheduler no
// process is ever waiting, so it does nothing.
func (env *Environment) reportEvent(class sched.Class) {
	w := env.waiting
	if w == nil || env.suspended {
		return
	}

	if w.over != nil && !w.over() && (w.ignoreASTs || !env.astDeliverable()) {
		return
	}

	if env.endWait(class) {
		env.requestReschedule()
	}
}

// pollEvents is what the scheduler does before each choice: every
// process's due timers expire (so a timer's event flag, wakeup, or AST
// happens on time whichever process it belongs to, not only when that
// process next runs), pending terminal reads whose lines have been
// typed complete (serviceTerminals), and then every waiting process is
// tested (wakeWaiters). A volume marked for dismount with no file open
// any more is dismounted.
func (sys *System) pollEvents() {
	for _, env := range sys.procs.slots {
		if env != nil {
			env.expireTimers()
		}
	}

	sys.checkDeadlocks()
	sys.serviceHangUps()
	sys.serviceResizes()
	sys.serviceTerminals()
	sys.offerInterrupts()
	sys.pollQueueTimer()
	sys.pollSyncWaits()
	sys.serviceLogins()
	sys.runHostTasks()
	sys.pollVault()
	sys.serviceIdle()

	// A volume marked for dismount goes when its last file has closed
	// and no image installed from it is left (internal/rms's marked.go).
	if sys.Mounts != nil {
		sys.Mounts.DismountMarked()
	}

	if sys.wakeWaiters() {
		sys.idleSpinning = false
	}
}

// PollEvents is pollEvents, for a front end that runs the machine itself
// between lendings: a test harness that types at terminals
// (internal/multitest) has the System look at what was typed, the
// interrupt keys among it, before it asks whether any process wants the
// CPU. The machine's.
func (sys *System) PollEvents() { sys.pollEvents() }

// wakeWaiters tests every waiting process (see this file's opening
// comment): one whose wait is over, or that has an AST it could take,
// becomes computable. It reports whether any did.
//
// When a process it wakes may preempt the current one (its boosted
// priority is at least the current process's), the engine is asked to
// reschedule at the next instruction boundary, as reportEvent asks. The
// scheduler calls this itself before each choice, where the request
// changes nothing; but the system loop and a command's yield points
// call it between the scheduler's calls too (PollEvents), and without
// the request a user whose terminal read had just completed would wait
// for the computing process's quantum to end before running, where VMS
// would preempt at once (VAX/VMS Internals and Data Structures, section
// 10.2.4).
func (sys *System) wakeWaiters() bool {
	if sys.waiters == 0 {
		return false
	}

	woke, preempts := false, false

	for _, env := range sys.procs.slots {
		if env == nil || env.waiting == nil || env.suspended {
			continue
		}

		w := env.waiting
		if w.over == nil || w.over() || (!w.ignoreASTs && env.astDeliverable()) {
			if env.endWait(w.class) {
				preempts = true
			}

			woke = true
		}
	}

	if preempts {
		sys.requestReschedule()
	}

	return woke
}

// retryWaiters makes every waiting process computable, without a boost,
// to try its wait again: what the idle loop falls back on when no timer
// can end a wait (idle.go). Each then spins on its XFC as it did before
// the scheduler, between instructions where CTRL/C and the run's limits
// are checked. A parked process (Park) is passed over.
//
// A retry is govax's own device, not an event: nothing has ended the
// wait, and on VMS the process would be waiting still. So each process
// remembers the wait it was in (retried), and is shown in it until it
// has the CPU for its try (shownState). Otherwise a process that runs
// first, a user's whose line has just been typed, say, would see the
// others computable: SHOW SYSTEM showed a batch job that waits for an
// operator's reply as COM now and then, where VMS shows LEF.
func (sys *System) retryWaiters() {
	sys.idleRetries.Add(1)

	for _, env := range sys.procs.slots {
		if env != nil && env.waiting != nil && !env.suspended && !env.waiting.parked {
			env.retried = env.waiting
			env.endWait(sched.ClassNull)
		}
	}
}

// shownState is the scheduling state, and for MWAIT the resource, that
// env's process is shown in, given info, the scheduler's record of it:
// what SHOW SYSTEM, $GETJPI's JPI$_STATE, and F$GETJPI's STATE report.
// It is the scheduler's, except for a process the idle loop made
// computable only to try its wait again (retryWaiters), which is shown
// in that wait until it has the CPU.
func (env *Environment) shownState(info sched.Info) (sched.State, sched.Resource) {
	if w := env.retried; w != nil && info.State == sched.StateCOM {
		return w.state, w.resource
	}

	return info.State, info.Resource
}

// savedPSL is the PSL env's process will run with: the CPU's, if it is
// the process the CPU holds, or else the one saved in its hardware PCB.
// ok is false if there is no PCB to read.
func (env *Environment) savedPSL() (registers.PSL, bool) {
	if env == env.Current() {
		return env.cpu.PSL(), true
	}

	if env.Stacks == nil || env.Stacks.PCB == 0 {
		return 0, false
	}

	pcb, err := cpu.ReadPCB(env.mem, env.Stacks.PCBB)
	if err != nil {
		return 0, false
	}

	return pcb.PSL, true
}

// astDeliverable reports whether env's process has a queued AST it
// could take where it is waiting (by NextAST's rules, at its saved PSL).
// A waiting process with one becomes computable, takes the AST, and,
// when the AST routine returns to its XFC, waits again if it must, as
// on VMS (VAX/VMS Internals and Data Structures, section 10.2.2.1).
func (env *Environment) astDeliverable() bool {
	if len(env.Process.ast.queue) == 0 {
		return false
	}

	psl, ok := env.savedPSL()
	if !ok {
		return false
	}

	_, i := env.Process.deliverableAST(psl)

	return i >= 0
}

// WaitAt makes env, the current process, wait for what err's service
// said it waits for (waitOn), between two of its instructions rather than
// in a service: a debugger session waiting for a DBG> line holds its
// process this way, its PC where the image stopped. An err that isn't a
// wait yields instead, the process staying computable.
func (env *Environment) WaitAt(err error) {
	if !errors.Is(err, ErrWait) {
		_ = env.Yield()
	}

	env.enterWait(true)
}
