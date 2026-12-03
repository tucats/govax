package cpu

import (
	"errors"
	"testing"
	"time"
)

// fakeClock is a host clock a test moves by hand.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// hardwareBusyEngine returns an engine on the hardware clock whose
// busy-time stopwatch reads the clock returned.
func hardwareBusyEngine() (*Engine, *fakeClock) {
	e := kernelEngine()
	e.SetHardwareClock(true)

	c := &fakeClock{t: time.Unix(1_000_000, 0)}
	e.SetBusyClock(c.now)

	return e, c
}

// ms is n milliseconds in VMS time units.
func ms(n uint64) uint64 { return n * vmsTicksPerMillisecond }

// TestBusyTimeQuantum: on the quantum clock busy time is the
// instructions run, a millisecond a quantum, and an idle jump moves the
// system time without moving it.
func TestBusyTimeQuantum(t *testing.T) {
	e := quantumEngine()
	e.SetQuantum(20)

	start := e.SystemTime()

	for range 65 { // three quanta and a part
		e.tickQuantum()
	}

	if got := e.BusyTime(); got != ms(3) {
		t.Fatalf("busy time %d after 65 instructions, want %d", got, ms(3))
	}

	if !e.IdleUntil(e.SystemTime()+ms(500), 0) {
		t.Fatal("IdleUntil didn't reach the time")
	}

	if got := e.BusyTime(); got != ms(3) {
		t.Errorf("busy time %d after an idle jump, want %d still", got, ms(3))
	}

	if got := e.SystemTime() - start; got != ms(503) {
		t.Errorf("system time moved %d, want %d", got, ms(503))
	}

	// Runs and pauses are nothing to the quantum clock.
	e.BeginRun()
	resume := e.PauseBusy()
	resume()
	e.EndRun()

	if got := e.BusyTime(); got != ms(3) {
		t.Errorf("busy time %d after an empty run, want %d", got, ms(3))
	}
}

// TestBusyTimeHardware: on the hardware clock busy time is the host's
// time inside a run, and none of it outside one.
func TestBusyTimeHardware(t *testing.T) {
	e, c := hardwareBusyEngine()

	c.advance(time.Second) // before any run: nobody's
	e.BeginRun()
	c.advance(30 * time.Millisecond)

	if got := e.BusyTime(); got != ms(30) {
		t.Fatalf("busy time %d mid-run, want %d", got, ms(30))
	}

	c.advance(20 * time.Millisecond)
	e.EndRun()
	c.advance(time.Hour) // the prompt waits

	if got := e.BusyTime(); got != ms(50) {
		t.Errorf("busy time %d after the run, want %d", got, ms(50))
	}

	e.BeginRun()
	c.advance(5 * time.Millisecond)
	e.EndRun()

	if got := e.BusyTime(); got != ms(55) {
		t.Errorf("busy time %d after a second run, want %d", got, ms(55))
	}

	// An EndRun with no run open changes nothing.
	e.EndRun()
	e.BeginRun()
	c.advance(time.Millisecond)
	e.EndRun()

	if got := e.BusyTime(); got != ms(56) {
		t.Errorf("busy time %d after a stray EndRun, want %d", got, ms(56))
	}
}

// TestBusyTimeNestedRuns: a run begun inside another doesn't stop the
// stopwatch when it ends; the outermost run's end does.
func TestBusyTimeNestedRuns(t *testing.T) {
	e, c := hardwareBusyEngine()

	e.BeginRun()
	c.advance(10 * time.Millisecond)
	e.BeginRun()
	c.advance(10 * time.Millisecond)
	e.EndRun()
	c.advance(10 * time.Millisecond)
	e.EndRun()
	c.advance(10 * time.Millisecond)

	if got := e.BusyTime(); got != ms(30) {
		t.Errorf("busy time %d, want %d", got, ms(30))
	}
}

// TestPauseBusy: a pause's time isn't busy time; pauses nest, may begin
// outside a run, and a resume called twice counts once.
func TestPauseBusy(t *testing.T) {
	e, c := hardwareBusyEngine()

	e.BeginRun()
	c.advance(10 * time.Millisecond)

	outer := e.PauseBusy()
	c.advance(time.Second)

	inner := e.PauseBusy()
	c.advance(time.Second)
	inner()
	inner() // nothing the second time

	c.advance(time.Second) // the outer pause still holds
	outer()

	c.advance(10 * time.Millisecond)
	e.EndRun()

	if got := e.BusyTime(); got != ms(20) {
		t.Fatalf("busy time %d, want %d", got, ms(20))
	}

	// A run begun inside a pause runs unpaused (an image's console
	// command, paused over, runs an image), and the pause holds again
	// after it, wherever its resume is called.
	e.BeginRun()
	resume := e.PauseBusy()
	c.advance(time.Second)

	e.BeginRun()
	c.advance(3 * time.Millisecond)
	e.EndRun()

	c.advance(time.Second)

	e.BeginRun()
	c.advance(2 * time.Millisecond)
	resume() // from inside the nested run: the outer run's pause ends
	e.EndRun()

	c.advance(5 * time.Millisecond) // the outer run, no longer paused
	e.EndRun()

	if got := e.BusyTime(); got != ms(30) {
		t.Errorf("busy time %d after runs inside a pause, want %d", got, ms(30))
	}

	// A pause that outlives its run charges nothing after the run.
	e.BeginRun()
	c.advance(5 * time.Millisecond)

	resume = e.PauseBusy()

	e.EndRun()
	c.advance(time.Second)
	resume()
	c.advance(time.Second)

	if got := e.BusyTime(); got != ms(35) {
		t.Errorf("busy time %d after a pause across a run's end, want %d", got, ms(35))
	}

	if e.busy.runs != 0 || e.busy.pauses != 0 || len(e.busy.outer) != 0 {
		t.Errorf("left runs %d, pauses %d, outer %v; want none", e.busy.runs, e.busy.pauses, e.busy.outer)
	}
}

// TestRunIsBusy: Engine.Run is a run of its own, ended however the
// loop ends: here by a HALT, the stopwatch stopped after it.
func TestRunIsBusy(t *testing.T) {
	e, c := hardwareBusyEngine()
	e.halted = true // Run returns at once

	if err := e.Run(); !errors.Is(err, ErrHalted) {
		t.Fatalf("Run: %v, want ErrHalted", err)
	}

	if e.busy.running() || e.busy.runs != 0 {
		t.Fatalf("after Run: running %v, runs %d; want stopped", e.busy.running(), e.busy.runs)
	}

	c.advance(time.Second)

	if got := e.BusyTime(); got != 0 {
		t.Errorf("busy time %d after Run ended, want 0", got)
	}
}
