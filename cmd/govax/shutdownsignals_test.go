//go:build darwin || linux

package main

import (
	"os/signal"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestSameSignalTwice: a shutdown signal repeated within sameSignal is the
// same request (a wrapper forwarding it to the process group), and one
// later is a second, which forces the exit. The test process signals
// itself, which catchShutdownSignals catches.
func TestSameSignalTwice(t *testing.T) {
	var requested, forced atomic.Int32

	stop := catchShutdownSignals(func() { requested.Add(1) }, func() { forced.Add(1) })
	defer stop()

	hangUp := func() {
		t.Helper()

		if err := syscall.Kill(syscall.Getpid(), syscall.SIGHUP); err != nil {
			t.Fatal(err)
		}
	}

	waitFor := func(what string, cond func() bool) {
		t.Helper()

		for deadline := time.Now().Add(5 * time.Second); !cond(); {
			if time.Now().After(deadline) {
				t.Fatalf("no %s: requested %d, forced %d", what, requested.Load(), forced.Load())
			}

			time.Sleep(time.Millisecond)
		}
	}

	hangUp()
	waitFor("request", func() bool { return requested.Load() == 1 })

	// The same signal again, 20 ms later.
	time.Sleep(20 * time.Millisecond)
	hangUp()
	time.Sleep(100 * time.Millisecond)

	if requested.Load() != 1 || forced.Load() != 0 {
		t.Fatalf("a repeat within %v: requested %d, forced %d", sameSignal, requested.Load(), forced.Load())
	}

	// A second signal, later.
	time.Sleep(sameSignal)
	hangUp()
	waitFor("forced exit", func() bool { return forced.Load() == 1 })
}

// TestSignalsKeptToExit: in a govax process the shutdown signals stay
// caught once govax has ended what they ask it to end, until the
// process exits. The same signal again, within sameSignal of the first,
// is still ignored, where it used to kill a govax that had finished its
// shutdown and not yet exited; any other forces the exit. The test
// process signals itself: with the signals let go, the first of them
// would end the test run.
func TestSignalsKeptToExit(t *testing.T) {
	// The signals are the test process's own again afterwards.
	t.Cleanup(func() { signal.Reset(syscall.SIGHUP) })

	hangUp := func() {
		t.Helper()

		if err := syscall.Kill(syscall.Getpid(), syscall.SIGHUP); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("the same signal twice", func(t *testing.T) {
		var requested, forced atomic.Int32

		ended := catchSignals(func() { requested.Add(1) }, func() { forced.Add(1) }, true, syscall.SIGHUP)

		hangUp()
		waitForCount(t, "request", &requested, 1)

		// govax has shut down, and the signal comes again.
		ended()
		hangUp()
		time.Sleep(100 * time.Millisecond)

		if requested.Load() != 1 || forced.Load() != 0 {
			t.Fatalf("a repeat within %v, after the end: requested %d, forced %d", sameSignal, requested.Load(), forced.Load())
		}

		// A second signal, later, while govax is still on its way out.
		time.Sleep(sameSignal)
		hangUp()
		waitForCount(t, "forced exit", &forced, 1)

		if requested.Load() != 1 {
			t.Errorf("requested %d times, want once", requested.Load())
		}
	})

	t.Run("the first signal after the end", func(t *testing.T) {
		var requested, forced atomic.Int32

		ended := catchSignals(func() { requested.Add(1) }, func() { forced.Add(1) }, true, syscall.SIGHUP)

		// govax ended on its own (a LOGOUT, the end of its input), and
		// is asked to end while on its way out: nothing is left to ask
		// for.
		ended()
		hangUp()
		waitForCount(t, "forced exit", &forced, 1)

		if requested.Load() != 0 {
			t.Errorf("requested %d times after the end, want none", requested.Load())
		}
	})
}

// waitForCount waits up to 5 seconds for n to reach want.
func waitForCount(t *testing.T, what string, n *atomic.Int32, want int32) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); n.Load() != want; {
		if time.Now().After(deadline) {
			t.Fatalf("no %s: the count is %d, want %d", what, n.Load(), want)
		}

		time.Sleep(time.Millisecond)
	}
}
