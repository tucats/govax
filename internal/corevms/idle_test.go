package corevms

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/sched"
)

// The idle wait (docs/planning/PHASE-145 - the system loop.md, Decision 1):
// on the host's clock, a System with every process waiting waits on its
// wake-up and the next timer, and its waiters retry at most 20 times a
// second; on the instruction-count clock nothing changes.

// idleFixture is a fixture with the scheduler on an engine whose clock is
// the host's (hardware) or counts instructions, held for a run.
func idleFixture(t *testing.T, hardware bool) (*Environment, *cpu.Engine) {
	t.Helper()

	env, _ := fixture()

	e := cpu.NewEngine(env.cpu, env.mem)
	e.SetHardwareClock(hardware)
	env.Clock = e.SystemTime
	env.BootTime = e.SystemTime()
	env.InstallScheduler(e)

	e.BeginRun()
	t.Cleanup(e.EndRun)

	return env, e
}

// hibernate puts env's process in HIB, a wait nothing in the test ends.
func hibernate(t *testing.T, env *Environment) {
	t.Helper()

	_ = env.waitOn(sched.StateHIB, sched.ResourceNone, hibernateBoost, func() bool { return false })
	env.enterWait(true)
	wantState(t, env, sched.StateHIB, sched.ResourceNone)
}

// idleRounds is how many times a test that holds idle to the host's
// clock tries before it fails.
//
// idle's wait has a limit, idleWaitLimit, and the two tests below hold
// that something ends the wait before the limit: the wake-up, or a
// timer. Only the clock can tell, and on a loaded host the clock can be
// wrong about it: the test's goroutine is sometimes left waiting to run
// for longer than the limit, and idle then seems to have taken its whole
// limit when its wait ended in good time (a full run of govax's tests
// measured 124 ms where 20 was meant). So a round that takes the limit
// or longer shows nothing, and is run again. If the wait really isn't
// ended, every round takes the limit, and the test fails after
// idleRounds of them; a host that held back that many rounds in a row
// would be doing nothing else.
const idleRounds = 20

// TestIdleHost_wakeUp: a wait that something outside the machine ends
// ends when the wake-up is raised, at once, with no retry.
func TestIdleHost_wakeUp(t *testing.T) {
	t.Parallel()

	var took time.Duration

	for range idleRounds {
		env, e := idleFixture(t, true)

		var done atomic.Bool

		_ = env.WaitFor(done.Load, 0)
		env.enterWait(true)

		raised := make(chan struct{})

		go func() {
			defer close(raised)

			time.Sleep(5 * time.Millisecond)
			done.Store(true)
			env.System.Wake()
		}()

		start := time.Now()
		h, ok := env.idle(e)
		took = time.Since(start)

		// The next round starts with this one's wake-up raised and done.
		<-raised

		if took >= idleWaitLimit {
			continue // the host held the round back: it shows nothing
		}

		if !ok || h != handle(env) {
			t.Fatalf("idle returned %v, %v; want the process whose wait ended", h, ok)
		}

		if n := env.IdleRetries(); n != 0 {
			t.Errorf("%d rounds of retries, want none", n)
		}

		return
	}

	t.Errorf("idle took its limit of %v or longer in each of %d rounds (%v in the last), want the wake-up to end its wait well before that",
		idleWaitLimit, idleRounds, took)
}

// TestIdleHost_timer: with a timer pending, the wait ends when it is
// due: never before it, and before idle's limit (idleRounds).
func TestIdleHost_timer(t *testing.T) {
	t.Parallel()

	var took time.Duration

	for range idleRounds {
		env, e := idleFixture(t, true)

		deadline := e.SystemTime() + 20*ms
		_ = env.WaitFor(func() bool { return false }, deadline)
		env.enterWait(true)

		start := time.Now()
		h, ok := env.idle(e)
		took = time.Since(start)

		if !ok || h != handle(env) {
			t.Fatalf("idle returned %v, %v; want the process whose time ran out", h, ok)
		}

		// No host makes a wait end early.
		if took < 15*time.Millisecond {
			t.Fatalf("idle took %v, want the timer's 20 ms", took)
		}

		if took < idleWaitLimit {
			return
		}
	}

	t.Errorf("idle took its limit of %v or longer in each of %d rounds (%v in the last), want about the timer's 20 ms",
		idleWaitLimit, idleRounds, took)
}

// TestIdleHost_retryRate: a hibernating process with nothing to wake it
// retries its wait at most 20 times a second.
func TestIdleHost_retryRate(t *testing.T) {
	t.Parallel()

	env, e := idleFixture(t, true)

	const span = 300 * time.Millisecond

	start := time.Now()

	for time.Since(start) < span {
		hibernate(t, env)

		if _, ok := env.idle(e); !ok {
			t.Fatal("idle chose no process after its retries")
		}
	}

	limit := uint64(time.Since(start)/idleWaitLimit) + 1
	if n := env.IdleRetries(); n > limit || n == 0 {
		t.Errorf("%d rounds of retries in %v, want 1 to %d", n, time.Since(start), limit)
	}
}

// TestIdleQuantum_unchanged: on the instruction-count clock, a
// hibernating process with nothing to wake it retries at once, as it
// always has, and time does not move.
func TestIdleQuantum_unchanged(t *testing.T) {
	t.Parallel()

	env, e := idleFixture(t, false)

	before := e.SystemTime()
	start := time.Now()

	for range 100 {
		hibernate(t, env)

		if _, ok := env.idle(e); !ok {
			t.Fatal("idle chose no process after its retries")
		}
	}

	if took := time.Since(start); took >= idleWaitLimit {
		t.Errorf("100 idle calls took %v, want no waiting in the host", took)
	}

	if n := env.IdleRetries(); n != 100 {
		t.Errorf("%d rounds of retries, want one a call", n)
	}

	if after := e.SystemTime(); after != before {
		t.Errorf("the clock moved from %d to %d, want it to stand", before, after)
	}
}
