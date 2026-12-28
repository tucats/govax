package breakin

import (
	"errors"
	"fmt"
	"time"
)

// Result is Config.Authenticate's verdict on a username and password. The
// client is told only whether it may log in; the kind of refusal is for
// break-in detection.
type Result int

const (
	// OK lets the client in.
	OK Result = iota

	// WrongPassword is a wrong password for an account that exists: a
	// failure counted against the address and the username.
	WrongPassword

	// UnknownUser is a username with no account: a failure counted
	// against the address.
	UnknownUser

	// Refused is an account that may not log in remotely whatever the
	// password (disabled, or with none): a failure counted against the
	// address and the username, as a wrong password is.
	Refused
)

// AlarmKind is the kind of event Config.Alarm is told of.
type AlarmKind int

// The events an alarm is raised for.
const (
	// AlarmEvasion is an evasion beginning.
	AlarmEvasion AlarmKind = iota

	// AlarmRefused is a login refused under an evasion.
	AlarmRefused
)

// DefaultDelay is how long a refused try waits before it is reported
// (govax's choice).
const DefaultDelay = 2 * time.Second

// Config is what a Checker is given.
type Config struct {
	// Rules are the break-in rules' parameters.
	Rules Rules

	// Authenticate checks a password for username (uppercased). It is
	// called for one try at a time, across every listener the Checker
	// serves.
	Authenticate func(username, password string) Result

	// ConsoleAuthenticate is Authenticate for a try at the console
	// (CheckConsole), by the console's rules; nil for Authenticate.
	ConsoleAuthenticate func(username, password string) Result

	// ConsoleExempt, if not nil, reports whether username is never
	// refused under evasion at the console (CheckConsole): the SYSTEM
	// account.
	ConsoleExempt func(username string) bool

	// Delay is how long a refused try waits before Check returns; 0 for
	// DefaultDelay.
	Delay time.Duration

	// Event, if not nil, is told of failed tries and evasions, a line of
	// text each. It is called on listeners' goroutines, and must be safe
	// for that.
	Event func(text string)

	// Alarm, if not nil, is told of an evasion beginning (AlarmEvasion)
	// and of each login refused under one (AlarmRefused), with the
	// username ("" for an evasion of every user from the address) and the
	// address. It is called on listeners' goroutines, and must be safe
	// for that.
	Alarm func(kind AlarmKind, username, address string)
}

// Checker checks login tries against the break-in rules (doc.go). One
// Checker serves every listener; its methods are safe to call from any
// goroutine.
type Checker struct {
	cfg Config
	db  *database

	// checking holds a token while Authenticate runs: one at a time.
	checking chan struct{}
}

// New makes a Checker.
func New(cfg Config) (*Checker, error) {
	if cfg.Authenticate == nil {
		return nil, errors.New("breakin: no Authenticate function")
	}

	if cfg.Delay == 0 {
		cfg.Delay = DefaultDelay
	}

	return &Checker{cfg: cfg, db: newDatabase(cfg.Rules), checking: make(chan struct{}, 1)}, nil
}

// Check is one try at logging in as username (uppercased) from address,
// with password: refused at once while its source is in evasion;
// otherwise Config.Authenticate's verdict, one try at a time, a failure
// counted against its source. A refusal waits Config.Delay before Check
// returns false.
//
// The failures are counted under SourceAddress(address), an IPv6
// address's /64 network, and, with Rules.AccountLimit, under the account
// from every address; the events and alarms name address itself, so
// that a log watcher can block it.
func (c *Checker) Check(username, address, password string) bool {
	username = SafeUsername(username)

	if !c.db.refused(SourceAddress(address), username) {
		return c.authenticate(c.cfg.Authenticate, username, address, password, true)
	}

	c.event("login refused for %s from %s: break-in evasion", username, address)
	c.alarm(AlarmRefused, username, address)
	time.Sleep(c.cfg.Delay)

	return false
}

// authenticate is Check's and CheckConsole's try past the evasion:
// authenticate's verdict, one try at a time, a failure counted against
// its source, a refusal waiting Config.Delay. network is true for a try
// from a listener (Check): its source is SourceAddress(address), and an
// account's failure is counted under the account too.
func (c *Checker) authenticate(authenticate func(string, string) Result, username, address, password string, network bool) bool {
	c.checking <- struct{}{}
	result := authenticate(username, password)
	<-c.checking

	key := address
	if network {
		key = SourceAddress(address)
	}

	switch result {
	case OK:
		return true
	case WrongPassword:
		c.event("authentication failed for %s from %s", username, address)
		c.failAccount(username, address, key, network)
	case UnknownUser:
		c.event("authentication failed for %s from %s: no such user", username, address)

		if c.db.fail(source{key, ""}) {
			c.event("break-in evasion begins for every user from %s", address)
			c.alarm(AlarmEvasion, "", address)
		}
	case Refused:
		// An account that may not log in (DISUSER, expired, no
		// password) is a failure of the pair as a wrong password is:
		// VMS counted a DISUSER account's logins with the right
		// password (testdata/web180, docs/planning/PHASE-180 - web
		// login dialog.md).
		c.event("authentication failed for %s from %s: the account may not log in", username, address)
		c.failAccount(username, address, key, network)
	}

	time.Sleep(c.cfg.Delay)

	return false
}

// failAccount counts a failure of username from address, counted under
// key, its source's address: against the pair, and from a listener
// (network), with Rules.AccountLimit, against the account from every
// address.
func (c *Checker) failAccount(username, address, key string, network bool) {
	if c.db.fail(source{key, username}) {
		c.event("break-in evasion begins for %s from %s", username, address)
		c.alarm(AlarmEvasion, username, address)
	}

	if network && c.db.rules.AccountLimit > 0 && c.db.fail(source{AnyAddress, username}) {
		c.event("break-in evasion begins for %s from every address", username)
		c.alarm(AlarmEvasion, username, AnyAddress)
	}
}

// CheckConsole is Check for a try at a system's console, address its
// terminal ("_OPA0:"), by VMS's rules there (docs/planning/PHASE-185 -
// console logins.md, D.5; testdata/opa185's E01 to E03):
//
//   - Only the username's own source (address and username, VMS's
//     TERM_USER) refuses it under evasion; the terminal's source for
//     usernames with no account (TERMINAL) refuses no account there.
//   - Config.ConsoleExempt's account (SYSTEM) is never refused under
//     evasion, so that a guesser can't keep the system manager out.
//   - A try refused under evasion is counted in its source, as VMS
//     counted one at the console (E01: seven failures after six wrong
//     passwords and the refused try).
//
// Every other rule is Check's: Config.ConsoleAuthenticate's verdict, one
// try at a time, a failure counted against its source, and a refusal's
// delay.
func (c *Checker) CheckConsole(username, address, password string) bool {
	username = SafeUsername(username)
	exempt := c.cfg.ConsoleExempt != nil && c.cfg.ConsoleExempt(username)

	if !exempt && c.db.refusedPair(address, username) {
		c.event("login refused for %s at %s: break-in evasion", username, address)
		c.alarm(AlarmRefused, username, address)
		c.db.fail(source{address, username})
		time.Sleep(c.cfg.Delay)

		return false
	}

	authenticate := c.cfg.ConsoleAuthenticate
	if authenticate == nil {
		authenticate = c.cfg.Authenticate
	}

	return c.authenticate(authenticate, username, address, password, false)
}

// Records returns the break-in database: every source with failures
// remembered now, in no order (SHOW INTRUSION).
func (c *Checker) Records() []Record { return c.db.records() }

// Delete forgets the source of address and username ("" for the
// usernames with no account), ending its evasion, and reports whether
// there was one (DELETE/INTRUSION_RECORD).
func (c *Checker) Delete(address, username string) bool {
	return c.db.remove(source{address, username})
}

// MaxUsername is the longest username a try keeps, as the login
// dialog keeps (internal/logindialog): a VMS username is at most 12
// characters, so nothing longer names an account.
const MaxUsername = 32

// SafeUsername is username as the Checker keeps it, counts it, and
// reports it, in its events, its alarms, and SHOW INTRUSION's records:
// a username comes from the client before any login (an SSH client's
// may hold any bytes at all), and a control character or an escape
// sequence written to the operator's terminal, OPCOM, or a headless
// system's log would forge lines there or command the terminal
// (docs/SECURITY.md, Survey 1, finding S1-6). Each byte that isn't a
// printable ASCII character becomes "?", and a username longer than
// MaxUsername is cut to it with "..." added. A space becomes "?" too, so
// that a username is one word wherever it is reported: an event reads
// "authentication failed for USER from ADDRESS", and a username of
// "X FROM 10.0.0.9" would put a second address in the line for a rule on
// the host to take as the source (finding S6-1). A VMS username has only
// letters, digits, "_", and "$", so no change can make a username that
// names an account: the try fails as for any unknown username.
func SafeUsername(username string) string {
	b := []byte(username)
	long := len(b) > MaxUsername

	if long {
		b = b[:MaxUsername]
	}

	for i, c := range b {
		if c <= ' ' || c > '~' {
			b[i] = '?'
		}
	}

	if long {
		b = append(b, "..."...)
	}

	return string(b)
}

// event tells Config.Event of an event.
func (c *Checker) event(format string, args ...any) {
	if c.cfg.Event != nil {
		c.cfg.Event(fmt.Sprintf(format, args...))
	}
}

// alarm tells Config.Alarm of an event.
func (c *Checker) alarm(kind AlarmKind, username, address string) {
	if c.cfg.Alarm != nil {
		c.cfg.Alarm(kind, username, address)
	}
}
