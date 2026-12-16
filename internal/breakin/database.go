package breakin

import (
	"math/rand/v2"
	"sync"
	"time"
)

// Rules is the break-in rules' parameters (LGI_BRK_LIM, LGI_BRK_TMO,
// LGI_HID_TIM; doc.go). A zero field is the default.
type Rules struct {
	Limit  int
	Window time.Duration
	Hide   time.Duration

	// AccountLimit, if not 0, is the failures an account may have from
	// every source together before its logins from the network are
	// refused, as a source's are after Limit: govax's, not VMS's
	// (docs/SECURITY.md, finding S1-9). It slows a guesser with many
	// addresses, at the cost of letting anyone who knows an account's
	// name keep it from logging in remotely for a while. 0, the default,
	// is VMS's way: no such limit.
	AccountLimit int
}

// The parameters' defaults, the Guide to System Security's (LGI_HID_TIM's
// unconfirmed: the guide gives none).
const (
	DefaultLimit  = 5
	DefaultWindow = 300 * time.Second
	DefaultHide   = 300 * time.Second
)

// source is where failures come from: an address, and a username, or ""
// for every username that doesn't exist. An account's failures from
// every address together (Rules.AccountLimit) are the source with the
// address "" (AnyAddress).
type source struct {
	address, username string
}

// AnyAddress is a Record's address for an account's failures from every
// address together (Rules.AccountLimit).
const AnyAddress = ""

// limit is the failures src may have before it is refused.
func (db *database) limit(src source) int {
	if src.address == AnyAddress {
		return db.rules.AccountLimit
	}

	return db.rules.Limit
}

// suspect is what the database knows of a source.
type suspect struct {
	failures int
	expires  time.Time // when the failures are forgotten
	hidden   time.Time // until when the source is refused; zero if it isn't
}

// database is the break-in database: the sources with failures
// remembered. Any listener's goroutines use it, under mu.
type database struct {
	rules Rules

	// now and random are the clock and the random numbers (from 0 to 1);
	// a test gives its own.
	now    func() time.Time
	random func() float64

	mu       sync.Mutex
	suspects map[source]*suspect
}

func newDatabase(rules Rules) *database {
	rules.Limit = orDefault(rules.Limit, DefaultLimit)
	rules.Window = orDefault(rules.Window, DefaultWindow)
	rules.Hide = orDefault(rules.Hide, DefaultHide)

	return &database{rules: rules, now: time.Now, random: rand.Float64, suspects: map[source]*suspect{}}
}

// refused reports whether a login by username from address is refused
// now, the address or the pair being in evasion.
func (db *database) refused(address, username string) bool {
	db.mu.Lock()
	defer db.mu.Unlock()

	now := db.now()

	for _, src := range []source{{address, username}, {address, ""}, {AnyAddress, username}} {
		if s := db.suspects[src]; s != nil && now.Before(s.hidden) {
			return true
		}
	}

	return false
}

// refusedPair reports whether a login by username at address is refused
// now by the pair's own source alone (CheckConsole): an evasion of the
// usernames with no account refuses no account there.
func (db *database) refusedPair(address, username string) bool {
	db.mu.Lock()
	defer db.mu.Unlock()

	s := db.suspects[source{address, username}]

	return s != nil && db.now().Before(s.hidden)
}

// fail records a failure for src, and reports whether it starts an
// evasion.
func (db *database) fail(src source) bool {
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

	if s.failures > db.limit(src) && !now.Before(s.hidden) {
		hide := time.Duration(float64(db.rules.Hide) * (1 + 0.5*db.random()))
		s.hidden = now.Add(hide)

		// An intruder is remembered as long as it is refused, and no
		// longer: its expiration is the evasion's end, as SHOW INTRUSION
		// shows it (the DCL Dictionary; VMS 7.1's intruders expired
		// LGI_HID_TIM after they became ones, whatever their failures had
		// added: testdata/fit184's I01, testdata/web180).
		s.expires = s.hidden

		return true
	}

	return false
}

// forget drops the sources whose failures have expired and that are not
// refused. db.mu is held.
func (db *database) forget(now time.Time) {
	for src, s := range db.suspects {
		if now.After(s.expires) && !now.Before(s.hidden) {
			delete(db.suspects, src)
		}
	}
}

// Record is one source in the break-in database, as SHOW INTRUSION
// shows it.
type Record struct {
	// Address is the client's host address, an IPv6 one's /64 network
	// (SourceAddress), or AnyAddress for an account's failures from
	// every address (Rules.AccountLimit); Username the username tried,
	// or "" for the usernames with no account, counted together.
	Address, Username string

	// Failures is the failures remembered.
	Failures int

	// Expires is when the failures are forgotten: for an intruder, when
	// its evasion ends.
	Expires time.Time

	// Intruder is true when the failures are more than LGI_BRK_LIM, so
	// that the source is refused (VMS's INTRUDER); otherwise it is a
	// SUSPECT.
	Intruder bool
}

// records is every source remembered now, in no order.
func (db *database) records() []Record {
	db.mu.Lock()
	defer db.mu.Unlock()

	db.forget(db.now())

	list := make([]Record, 0, len(db.suspects))
	for src, s := range db.suspects {
		list = append(list, Record{Address: src.address, Username: src.username,
			Failures: s.failures, Expires: s.expires, Intruder: s.failures > db.limit(src)})
	}

	return list
}

// remove forgets src, ending its evasion if it is in one, and reports
// whether it was remembered.
func (db *database) remove(src source) bool {
	db.mu.Lock()
	defer db.mu.Unlock()

	db.forget(db.now())

	if _, ok := db.suspects[src]; !ok {
		return false
	}

	delete(db.suspects, src)

	return true
}

// count is src's failures remembered now, for tests.
func (db *database) count(src source) int {
	db.mu.Lock()
	defer db.mu.Unlock()

	db.forget(db.now())

	if s := db.suspects[src]; s != nil {
		return s.failures
	}

	return 0
}

// orDefault is v, or def when v is 0.
func orDefault[T int | time.Duration](v, def T) T {
	if v == 0 {
		return def
	}

	return v
}
