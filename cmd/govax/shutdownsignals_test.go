//go:build darwin || linux

package main

import (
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
