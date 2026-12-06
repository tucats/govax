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

// TestIdleHost_wakeUp: a wait that something outside the machine ends
// ends when the wake-up is raised, at once, with no retry.
func TestIdleHost_wakeUp(t *testing.T) {
	t.Parallel()

	env, e := idleFixture(t, true)

	var done atomic.Bool

	_ = env.WaitFor(done.Load, 0)
	env.enterWait(true)

	go func() {
		time.Sleep(5 * time.Millisecond)
		done.Store(true)
		env.System.Wake()
	}()

	start := time.Now()

	h, ok := env.idle(e)
	if !ok || h != handle(env) {
		t.Fatalf("idle returned %v, %v; want the process whose wait ended", h, ok)
	}

	if took := time.Since(start); took >= idleWaitLimit {
		t.Errorf("idle took %v, want the wake-up to end its wait well before %v", took, idleWaitLimit)
	}

	if n := env.IdleRetries(); n != 0 {
		t.Errorf("%d rounds of retries, want none", n)
	}
}

// TestIdleHost_timer: with a timer pending, the wait ends when it is due.
func TestIdleHost_timer(t *testing.T) {
	t.Parallel()

	env, e := idleFixture(t, true)

	deadline := e.SystemTime() + 20*ms
	_ = env.WaitFor(func() bool { return false }, deadline)
	env.enterWait(true)

	start := time.Now()

	if h, ok := env.idle(e); !ok || h != handle(env) {
		t.Fatalf("idle returned %v, %v; want the process whose time ran out", h, ok)
	}

	if took := time.Since(start); took < 15*time.Millisecond || took >= idleWaitLimit {
		t.Errorf("idle took %v, want about the timer's 20 ms", took)
	}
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
