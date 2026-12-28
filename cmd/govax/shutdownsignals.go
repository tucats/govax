package main

import (
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"
)

// catchShutdownSignals catches SIGTERM and SIGHUP, the host's ways of
// asking govax to end (a kill, a system's shutdown, the terminal window
// closed), in single-user and multiuser govax alike (docs/planning/
// PHASE-145 - the system loop.md, Decision 7). Uncaught, either would end
// govax at once, with no deferred call run, so that what the volumes had
// still to write never reached their containers.
//
// The first signal calls request, which asks govax to end as it ends
// for EXIT (attentionStdin's terminate) or a multiuser system to shut
// down (corevms's RequestShutdown); it must only ask, since it runs on
// the signal's goroutine, not the machine's. A second signal, while govax
// is still ending and at least sameSignal after the first, calls force,
// which exits at once. One that comes sooner is taken as the same request
// delivered twice, as a wrapper (timeout, a shell script, a service
// manager) that forwards a signal to its process group delivers it: an
// exit then would lose the volumes' writes. extra are further signals
// caught the same way (a headless system's SIGINT, there being no
// console for Ctrl/C).
//
// The returned func is called when govax has ended what the signals ask
// it to end. In a govax process (signalsKeptToExit) the signals stay
// caught after it, to the process's exit: see catchSignals.
func catchShutdownSignals(request, force func(), extra ...os.Signal) func() {
	return catchSignals(request, force, signalsKeptToExit, append([]os.Signal{syscall.SIGTERM, syscall.SIGHUP}, extra...)...)
}

// signalsKeptToExit is true in a process that is govax itself, which
// exits when run returns: main sets it. A test that calls run in its own
// process leaves it false, so that the signals are the test process's
// own again afterwards.
var signalsKeptToExit bool

// catchSignals is catchShutdownSignals for the signals given. keep says
// what the returned func does.
//
// With keep false it stops catching the signals, and the next one has
// the host's default effect, which is to kill the process.
//
// With keep true the signals stay caught. Between that call and the
// process's exit govax still has things to do (the listeners' close, the
// terminal put back as it was found), and a signal there must not kill
// it: the same signal delivered twice, 20 ms apart, to a system that
// shut down in less, killed a govax that had finished its shutdown, and
// its exit status said so (TestHeadless, 2026-12-27). So from that call
// on, a signal within sameSignal of the first is still the first again,
// and ignored; any other calls force, as a second signal does, since
// govax has nothing left to be asked for and whoever sends it wants the
// process gone.
func catchSignals(request, force func(), keep bool, signals ...os.Signal) func() {
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, signals...)

	// ended is set by the returned func.
	var ended atomic.Bool

	go func() {
		var first time.Time

		for range ch {
			switch {
			case first.IsZero() && ended.Load():
				first = time.Now()

				force()
			case first.IsZero():
				first = time.Now()

				request()
			case time.Since(first) >= sameSignal:
				force()
			}
		}
	}()

	return func() {
		if keep {
			ended.Store(true)

			return
		}

		signal.Stop(ch)
	}
}

// sameSignal is how soon after the first a shutdown signal is taken as
// the same one again, not a second asking govax to exit at once.
const sameSignal = time.Second
