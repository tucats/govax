package sshline

import (
	"math/rand/v2"
	"sync"
	"time"
)

// Break-in detection and evasion (docs/planning/PHASE-147 - SSH.md,
// Decision 5).
//
// Someone who wants into an account they have no password for can guess,
// over and over. VMS slows them with *break-in evasion* (the Guide to
// System Security, section 5.7): it counts failed logins by their source,
// and when one source fails too often, it refuses every login from it
// for a while, even with the right password, so that guessing right does
// the guesser no good. The rules, with the SYSGEN parameters that set
// them:
//
//   - A failure's source, for a network login, is the remote node and
//     the remote username: here, the client's address and the username.
//   - A source's first failure is remembered for LGI_BRK_TMO; each
//     further failure extends that by LGI_BRK_TMO again. If the time runs
//     out with no new failure, the source is forgiven. A successful login
//     doesn't reset the count.
//   - A source whose failures exceed LGI_BRK_LIM is refused for
//     LGI_HID_TIM times a random number from 1 to 1.5: evasion. The
//     random part keeps the guesser from timing it exactly.
//
// VMS counts the failures for usernames that don't exist together, per
// terminal, for alarms only. A network listener meets lists of usernames
// tried in turn, so govax counts them toward evasion too: one source per
// address, whose evasion refuses the whole address.

// BreakIn is the break-in rules' parameters (LGI_BRK_LIM, LGI_BRK_TMO,
// LGI_HID_TIM). A zero field is the default.
type BreakIn struct {
	Limit  int
	Window time.Duration
	Hide   time.Duration
}

// The parameters' defaults, the guide's (LGI_HID_TIM's unconfirmed).
const (
	DefaultBreakInLimit  = 5
	DefaultBreakInWindow = 300 * time.Second
	DefaultBreakInHide   = 300 * time.Second
)

// source is where failures come from: an address, and a username, or ""
// for every username that doesn't exist.
type source struct {
	address, username string
}

// suspect is what the database knows of a source.
type suspect struct {
	failures int
	expires  time.Time // when the failures are forgotten
	hidden   time.Time // until when the source is refused; zero if it isn't
}

// intrusions is the break-in database: the sources with failures
// remembered. Any connection's goroutine uses it, under mu.
type intrusions struct {
	rules BreakIn

	now    func() time.Time
	random func() float64 // from 0 to 1

	mu       sync.Mutex
	suspects map[source]*suspect
}

func newIntrusions(rules BreakIn) *intrusions {
	rules.Limit = orDefault(rules.Limit, DefaultBreakInLimit)
	rules.Window = orDefault(rules.Window, DefaultBreakInWindow)
	rules.Hide = orDefault(rules.Hide, DefaultBreakInHide)

	return &intrusions{rules: rules, now: time.Now, random: rand.Float64, suspects: map[source]*suspect{}}
}

// refused reports whether a login by username from address is refused
// now, the address or the pair being in evasion.
func (db *intrusions) refused(address, username string) bool {
	db.mu.Lock()
	defer db.mu.Unlock()

	now := db.now()

	for _, src := range []source{{address, username}, {address, ""}} {
		if s := db.suspects[src]; s != nil && now.Before(s.hidden) {
			return true
		}
	}

	return false
}

// fail records a failure for src, and reports whether it starts an
// evasion.
func (db *intrusions) fail(src source) bool {
	db.mu.Lock()
	defer db.mu.Unlock()

	now := db.now()
	db.forget(now)

	s := db.suspects[src]

	switch {
	case s == nil:
		s = &suspect{failures: 1, expires: now.Add(db.rules.Window)}
		db.suspects[src] = s
	default:
		s.failures++
		s.expires = s.expires.Add(db.rules.Window)
	}

	if s.failures > db.rules.Limit && !now.Before(s.hidden) {
		hide := time.Duration(float64(db.rules.Hide) * (1 + 0.5*db.random()))
		s.hidden = now.Add(hide)

		// The source is remembered at least as long as it is refused.
		if s.expires.Before(s.hidden) {
			s.expires = s.hidden
		}

		return true
	}

	return false
}

// forget drops the sources whose failures have expired and that are not
// refused. db.mu is held.
func (db *intrusions) forget(now time.Time) {
	for src, s := range db.suspects {
		if now.After(s.expires) && !now.Before(s.hidden) {
			delete(db.suspects, src)
		}
	}
}

// count is src's failures remembered now, for tests.
func (db *intrusions) count(src source) int {
	db.mu.Lock()
	defer db.mu.Unlock()

	db.forget(db.now())

	if s := db.suspects[src]; s != nil {
		return s.failures
	}

	return 0
}
