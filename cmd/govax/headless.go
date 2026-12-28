package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/tucats/govax/internal/console"
)

// A headless system (docs/planning/PHASE-147 - SSH.md, Decision 9).
//
// govax --multiuser --ssh [address:]port --headless (or --web
// [address:]port, or both) runs a multiuser system
// with no console session, for a server started in the background: its
// standard input is not read, no password is asked (no one logs in at the
// console), and its standard output is a log. The log has the boot's
// messages, where the listener listens, and the listener's events
// (logins, their refusals and ends, failed tries, break-in evasion), each
// with the time, and OPCOM's messages for the console. SIGTERM, SIGHUP, or SIGINT shuts the system down, as the
// operator's LOGOUT would, without asking; a second signal, a second or
// more after the first, ends govax at once (catchShutdownSignals). With no console there is no operator: the operator's commands
// are no one's.

// logTimeLayout is a log line's time: VMS's absolute time, to the second.
const logTimeLayout = "_2-Jan-2006 15:04:05"

// eventLog returns a function that writes one event to out, on a line
// of its own after the time. Safe for any goroutine.
//
// The log is read by people and by the host's tools (a rule that blocks
// an address after its failed logins, say), and some events hold text
// that a user chose. So the log keeps one rule whatever it is given
// (logText): only govax begins a line with a time.
func eventLog(out io.Writer) func(string) {
	var mu sync.Mutex

	return func(text string) {
		mu.Lock()
		defer mu.Unlock()

		fmt.Fprintf(out, "%s %s\n", strings.ToUpper(time.Now().Format(logTimeLayout)), logText(text))
	}
}

// logText is an event's text as the log holds it. An event of several
// lines (an OPCOM message) has each line after the first indented by
// four spaces at least, so no text can begin a line as an event does,
// with a time. (One space isn't enough: a time on the first nine days of
// a month begins with one.) Every other
// control character becomes "?", so nothing in the log commands the
// terminal of whoever reads it (docs/SECURITY.md, finding S6-1). The
// senders clean their own text too; this is the last place it passes.
func logText(text string) string {
	lines := strings.Split(text, "\n")

	for i, line := range lines {
		line = strings.Map(func(c rune) rune {
			if unicode.IsControl(c) {
				return '?'
			}

			return c
		}, strings.TrimSuffix(line, "\r"))

		if i > 0 && !strings.HasPrefix(line, "    ") {
			line = "    " + line
		}

		lines[i] = line
	}

	return strings.Join(lines, "\n")
}

// runHeadless is runMultiuser's part for a headless system, once process
// 1 is the job controller: the listener started, the system loop until a
// signal asks for the shutdown, and the shutdown.
func runHeadless(c *console.Console) error {
	sys := c.RTL.System
	log := eventLog(os.Stdout)

	// OPCOM's messages for the console are logged too: there is no console
	// terminal (docs/planning/PHASE-150 - operators and users.md, Decision
	// 7). The listener's events are logged as they are, no security alarm
	// besides (Decision 13).
	sys.ConsoleLog = log

	// One break-in database for both listeners: a guesser gains nothing
	// by moving from one to the other.
	checker, err := newChecker(sys, log, false)
	if err != nil {
		return err
	}

	var ls *listener

	if multiuser.port != 0 {
		if ls, err = startListener(sys, listenAddress(multiuser.host, multiuser.port), checker, os.Stdout, log); err != nil {
			return err
		}
	}

	defer ls.close()

	event, problem := headlessWebReports(log, multiuser.verbose)

	wl, err := startWebIfSet(sys, checker, os.Stdout, event, problem, webCertificateReports(sys, os.Stdout, log))
	if err != nil {
		return err
	}

	defer wl.close()

	stopSignals := catchShutdownSignals(sys.RequestShutdown, func() { os.Exit(1) }, os.Interrupt)
	defer stopSignals()

	log("the system is up, with no console; a signal (SIGTERM, SIGHUP, SIGINT) shuts it down")

	if err := c.RunSystem(sys.ShutdownRequested); err != nil {
		return fmt.Errorf("the system has failed: %w", err)
	}

	log("the system is shutting down")

	ls.close()
	wl.close()
	sys.CloseLogins()

	if err := c.ShutDown(nil); err != nil {
		return fmt.Errorf("the system has failed: %w", err)
	}

	ls.wait(2 * time.Second)
	wl.wait(2 * time.Second)
	log("the system is down")

	return nil
}
