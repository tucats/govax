package corevms

import (
	"fmt"
	"time"
)

// The idle timeout (docs/planning/PHASE-147 - SSH.md, Decision 8, as the
// review changed it).
//
// A multiuser system may close the connection of a user who has left
// their terminal: vax.multiuser.idle minutes, 0 for never. VMS has no
// such rule of its own (sites ran programs for it), so this one is
// govax's.
//
// A session is idle only while a read waits at its terminal (DCL's
// prompt, or a program's read) and no key comes. A program that runs,
// computing or writing, is never idle, however long it takes; the clock
// starts again when the next read waits. When the time is up, the
// terminal is sent a message, and its line is closed once the message has
// gone out: a hang-up, so the session's processes are deleted as for any
// lost connection (hangup.go). The console is never closed.
//
// The time is the host's: a person's absence, not the machine's.

// idleLookInterval is how often the System looks at its terminals for
// the idle timeout, at most.
const idleLookInterval = 100 * time.Millisecond

// idleTimeout is the System's idle limit and its last look.
type idleTimeout struct {
	limit    time.Duration
	lastLook time.Time
}

// SetIdleLimit sets the idle timeout to d, 0 for none (the default).
// The machine's.
func (sys *System) SetIdleLimit(d time.Duration) { sys.idleLogout.limit = d }

// idleMessage is what an idle terminal is sent before its line closes.
// The unit is singular for one ("1 minute"), as VMS's !%S makes it.
func idleMessage(d time.Duration) string {
	n, unit := int64(d/time.Second), "second"
	if d >= time.Minute && d%time.Minute == 0 {
		n, unit = int64(d/time.Minute), "minute"
	}

	if n != 1 {
		unit += "s"
	}

	return fmt.Sprintf("%%GOVAX-W-IDLE, no input for %d %s - connection closed", n, unit)
}

// serviceIdle closes each session terminal that has been idle for the
// limit (see above). The machine's.
func (sys *System) serviceIdle() {
	limit := sys.idleLogout.limit
	if limit <= 0 {
		return
	}

	now := time.Now()
	if now.Sub(sys.idleLogout.lastLook) < idleLookInterval {
		return
	}

	sys.idleLogout.lastLook = now

	for _, t := range sys.terminals {
		d := t.drv
		if d == nil || t.device == sys.ConsoleDevice() || t.idleClosed || t.hangUpSeen {
			continue
		}

		d.mu.Lock()
		waiting, lastKey := d.armed != nil && !d.hung && !d.closing, d.lastKey
		d.mu.Unlock()

		if !waiting {
			t.idleSince = time.Time{}

			continue
		}

		if t.idleSince.IsZero() {
			t.idleSince = now

			continue
		}

		since := t.idleSince
		if lastKey.After(since) {
			since = lastKey
		}

		if now.Sub(since) >= limit {
			t.idleClosed = true
			t.write("\n" + idleMessage(limit) + "\n")
			d.closeLine(false)
		}
	}
}
