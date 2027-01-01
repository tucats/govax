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
// The user is warned first, a minute before the line closes (idleLead),
// by a broadcast of class URGENT: whatever is typed of a line stays, and
// any key starts the clock again. As with any broadcast, a terminal set
// NOBROADCAST, or with URGENT disabled (SET BROADCAST), doesn't get it;
// its line is closed all the same.
//
// The time is the host's: a person's absence, not the machine's.

// idleLookInterval is how often the System looks at its terminals for
// the idle timeout, at most.
const idleLookInterval = 100 * time.Millisecond

// idleWarning is how long before the idle timeout closes a line its user
// is warned.
const idleWarning = time.Minute

// idleTimeout is the System's idle limit and its last look.
type idleTimeout struct {
	limit    time.Duration
	lastLook time.Time
}

// SetIdleLimit sets the idle timeout to d, 0 for none (the default).
// The machine's.
func (sys *System) SetIdleLimit(d time.Duration) { sys.idleLogout.limit = d }

// idleLead is how long before the end of limit the warning is sent:
// idleWarning, or half of a limit too short for that (a limit of one
// minute warns 30 seconds before), so that there is always idle time
// before the warning and time to act after it.
func idleLead(limit time.Duration) time.Duration {
	return min(idleWarning, limit/2)
}

// idleTime is d in words, in minutes if it is a whole number of them, in
// seconds if not. The unit is singular for one ("1 minute"), as VMS's !%S
// makes it.
func idleTime(d time.Duration) string {
	n, unit := int64(d/time.Second), "second"
	if d >= time.Minute && d%time.Minute == 0 {
		n, unit = int64(d/time.Minute), "minute"
	}

	if n != 1 {
		unit += "s"
	}

	return fmt.Sprintf("%d %s", n, unit)
}

// idleMessage is what an idle terminal is sent before its line closes,
// after the limit d.
func idleMessage(d time.Duration) string {
	return "%GOVAX-W-IDLE, no input for " + idleTime(d) + " - connection closed"
}

// idleWarningMessage is the warning sent when an idle terminal's line has
// d left before it closes.
func idleWarningMessage(d time.Duration) string {
	return "%GOVAX-W-IDLEWARN, idle session closes in " + idleTime(d) + " - press any key to keep it"
}

// serviceIdle closes each session terminal that has been idle for the
// limit, and warns each that soon will be (see above). The machine's.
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

		lead := idleLead(limit)

		switch idle := now.Sub(since); {
		case idle >= limit:
			t.idleClosed = true
			t.write("\n" + idleMessage(limit) + "\n")
			d.closeLine(false)

		case idle < limit-lead:
			// A key came, or another read waits: the next idle time has a
			// warning of its own.
			t.idleWarned = false

		case !t.idleWarned:
			// Once, whether or not the terminal takes it.
			t.idleWarned = true
			sys.notice(t, "\a\a"+idleWarningMessage(lead)+"\r\n", BroadcastUrgent)
		}
	}
}
