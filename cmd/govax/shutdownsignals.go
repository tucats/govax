package main

import (
	"os"
	"os/signal"
	"syscall"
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
// is still ending, calls force, which exits at once. The returned func
// stops catching them.
func catchShutdownSignals(request, force func()) func() {
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, syscall.SIGTERM, syscall.SIGHUP)

	go func() {
		asked := false

		for range ch {
			if asked {
				force()

				continue
			}

			asked = true

			request()
		}
	}()

	return func() { signal.Stop(ch) }
}
