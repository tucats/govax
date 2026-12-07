package uaf

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"
)

// Password and account expiration (docs/planning/PHASE-153 - password
// expiration.md, Decision 1).
//
// For readers new to VMS: an account's record says how long a password
// may be used (its lifetime, AUTHORIZE's /PWDLIFETIME; none means
// forever), how short a new one may be (/PWDMINIMUM, which SET PASSWORD
// enforces), and when the account itself stops working (/EXPIRATION). A
// password can also be "pre-expired" (/PWDEXPIRED): good for one login
// only, at which the user must choose a new one. That is how a new
// account starts, so that only its user knows its password. None of this
// touches a batch job, which logs in without a password.
//
// SET PASSWORD also refuses a password the account used before, from a
// list of the passwords it has had: the history list. VMS keeps the list
// in a file of its own (SYS$SYSTEM:VMS$PASSWORD_HISTORY.DATA); govax
// keeps it in the record (History), which no program can tell apart,
// since no service reads either.
//
// Each history entry is an Argon2id hash, as a password is (password.go),
// but every entry of one account has the same salt. One hash of a
// proposed password, made with that salt, can then be compared with every
// entry: with a salt each, checking 60 entries would take 60 hashes, over
// a second. An entry is made when the user chooses a password, while the
// password itself is at hand (SetPassword), and becomes part of the
// history when the password is replaced. A password AUTHORIZE gives an
// account has no entry: VMS 7.1 let the user go back to one.

// Lifetime is a password's lifetime, a VMS delta time; 0 is none.
type Lifetime time.Duration

// The longest lifetime a delta time can say: 9999 days and a little.
const maxLifetimeDays = 9999

// String is the lifetime as a VMS delta time, "90-00:00:00.00", as the
// file has it.
func (l Lifetime) String() string {
	d := time.Duration(l)
	days := d / (24 * time.Hour)
	d -= days * 24 * time.Hour
	hours := d / time.Hour
	d -= hours * time.Hour
	minutes := d / time.Minute
	d -= minutes * time.Minute
	seconds := d / time.Second
	d -= seconds * time.Second

	return fmt.Sprintf("%d-%02d:%02d:%02d.%02d", days, hours, minutes, seconds, d/(10*time.Millisecond))
}

// ParseLifetime reads a VMS delta time, "[dddd-][hh[:mm[:ss[.cc]]]]":
// "90-" is 90 days, "4-23:00" four days and 23 hours, "0-00:02" two
// minutes, "12:30" twelve and a half hours. A field left out is 0.
func ParseLifetime(text string) (Lifetime, error) {
	bad := func() (Lifetime, error) {
		return 0, &valueError{text: text, err: fmt.Errorf("%q is not a delta time ([dddd-][hh:mm:ss.cc])", text)}
	}

	text = strings.TrimSpace(text)
	if text == "" {
		return bad()
	}

	var days int64

	clock := text

	if before, after, found := strings.Cut(text, "-"); found {
		n, ok := deltaField(before, maxLifetimeDays)
		if !ok {
			return bad()
		}

		days, clock = n, after
	}

	var hundredths int64

	if before, after, found := strings.Cut(clock, "."); found {
		if len(after) > 2 || strings.Contains(before, ".") {
			return bad()
		}

		n, ok := deltaField(after, 99)
		if !ok {
			return bad()
		}

		if len(after) == 1 {
			n *= 10 // ".5" is half a second
		}

		hundredths, clock = n, before
	}

	parts := strings.Split(clock, ":")
	if len(parts) > 3 {
		return bad()
	}

	limits := []int64{23, 59, 59}
	units := []time.Duration{time.Hour, time.Minute, time.Second}

	d := time.Duration(days) * 24 * time.Hour

	for i, p := range parts {
		n, ok := deltaField(p, limits[i])
		if !ok {
			return bad()
		}

		d += time.Duration(n) * units[i]
	}

	return Lifetime(d + time.Duration(hundredths)*10*time.Millisecond), nil
}

// deltaField reads one field of a delta time: digits, at most max; ""
// is 0.
func deltaField(text string, limit int64) (int64, bool) {
	if text == "" {
		return 0, true
	}

	for _, ch := range text {
		if ch < '0' || ch > '9' {
			return 0, false
		}
	}

	n, err := strconv.ParseInt(text, 10, 64)

	return n, err == nil && n <= limit
}

// MarshalJSON writes the lifetime as its delta time.
func (l Lifetime) MarshalJSON() ([]byte, error) { return json.Marshal(l.String()) }

// UnmarshalJSON reads a delta time.
func (l *Lifetime) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return err
	}

	v, err := ParseLifetime(text)
	if err != nil {
		return err
	}

	*l = v

	return nil
}

// HistoryEntry is one password of an account's history list: its hash,
// made with the salt the account's entries share, and when it stopped
// being the password. The entry of the password the account has now,
// made when it was set, has no Replaced time.
type HistoryEntry struct {
	Hash     string    `json:"hash"`
	Replaced time.Time `json:"replaced,omitzero"`
}

// HistoryLimits are how much of the history list is kept: at most Count
// replaced passwords, none replaced longer than Age ago. VMS's are 60
// and 365 days, which the system logical names
// SYS$PASSWORD_HISTORY_LIMIT and SYS$PASSWORD_HISTORY_LIFETIME change.
type HistoryLimits struct {
	Count int
	Age   time.Duration
}

// DefaultHistoryLimits are VMS's limits (the security guide's Table 5-2).
var DefaultHistoryLimits = HistoryLimits{Count: 60, Age: 365 * 24 * time.Hour}

// The bounds Table 5-2 gives the two logical names: a limit of 1 to 2000
// passwords, a lifetime of 1 to 28000 days.
const (
	MaxHistoryCount = 2000
	MaxHistoryDays  = 28000
)

// AccountExpired reports whether the account has expired by now.
func (r *Record) AccountExpired(now time.Time) bool {
	return !r.Expiration.IsZero() && !now.Before(r.Expiration)
}

// PasswordExpires is when the password expires by its lifetime, and
// whether it does: an account with no password, or no lifetime, has
// nothing to expire. A pre-expired password with a lifetime is expired
// whatever this says (PasswordExpired).
func (r *Record) PasswordExpires() (time.Time, bool) {
	if r.Password == "" || r.PasswordLifetime == 0 {
		return time.Time{}, false
	}

	return r.PasswordChanged.Add(time.Duration(r.PasswordLifetime)), true
}

// PasswordExpired reports whether the password has expired by now:
// pre-expired, or past its lifetime. An account with no password, or no
// lifetime, has nothing to expire: VMS 7.1 let a pre-expired password
// with no lifetime log in with no change asked and no warning (the
// phase's probe, round 2, H01), as the security guide says ("valid only
// when a password expiration date is specified with /PWDLIFETIME").
func (r *Record) PasswordExpired(now time.Time) bool {
	if r.Password == "" || r.PasswordLifetime == 0 {
		return false
	}

	if r.PasswordPreExpired {
		return true
	}

	when, ok := r.PasswordExpires()

	return ok && !now.Before(when)
}

// PasswordChange says how SetPassword sets a password: pre-expired or
// not; whether the password goes into the history list (Remember), which
// is so for a password the user chose (SET PASSWORD, the forced change at
// login) and not for one AUTHORIZE gave (VMS 7.1 let SET PASSWORD go
// back to an AUTHORIZE password, the phase's probe, A07, and refused one
// the user had chosen, K01); and the history's limits.
type PasswordChange struct {
	PreExpired bool
	Remember   bool
	Limits     HistoryLimits
}

// SetPassword makes password the account's, changed at now, as how
// says: its hash, and, if it is to be remembered, its history entry. The
// password it replaces becomes part of the history, if its entry was
// made, and the history is held to the limits. An empty password leaves
// the account with none. The PWD_EXPIRED flag is the caller's to clear.
func (r *Record) SetPassword(password string, now time.Time, how PasswordChange) error {
	var hash, entry string

	if normalPassword(password) != "" {
		var err error

		if hash, err = HashPassword(password); err != nil {
			return err
		}

		if how.Remember {
			salt, err := r.historySalt()
			if err != nil {
				return err
			}

			entry = hashWith(password, salt, defaultParams)
		}
	}

	r.install(hash, entry, now, how)

	return nil
}

// SetPasswordHash is SetPassword for a password already hashed
// (HashPassword), "" for none: AUTHORIZE's, which hashes a password once
// for every account a command changes. It is never remembered in the
// history, which needs the password itself; how.Remember is ignored.
func (r *Record) SetPasswordHash(hash string, now time.Time, how PasswordChange) {
	r.install(hash, "", now, how)
}

// install makes hash the password, with entry its history entry ("" for
// none), as SetPassword describes.
func (r *Record) install(hash, entry string, now time.Time, how PasswordChange) {
	r.retireHistory(now)

	if entry != "" {
		r.History = append(r.History, HistoryEntry{Hash: entry})
	}

	r.pruneHistory(now, how.Limits)

	// The mark is kept with no password too: VMS 7.1's SHOW said
	// "(pre-expired)" after /NOPASSWORD (Phase 95's probe, case 46).
	r.Password, r.PasswordChanged, r.PasswordPreExpired = hash, now, how.PreExpired
	if hash == "" {
		r.PasswordChanged = time.Time{}
	}
}

// PasswordLength is a password's length as it is kept (case and blanks
// ignored), which a minimum is held against.
func PasswordLength(password string) int { return len(normalPassword(password)) }

// ForgetPassword takes the password and its history away, as AUTHORIZE's
// ADD, COPY, and RENAME do before they give the account its own: a new
// account doesn't inherit the history of the one it was copied from.
func (r *Record) ForgetPassword() {
	r.Password, r.PasswordChanged, r.History = "", time.Time{}, nil
}

// InHistory reports whether password is one the account had before, and
// replaced within limits' age of now. The password it has now is not
// counted: that is SET PASSWORD's "must be different" check.
func (r *Record) InHistory(password string, now time.Time, limits HistoryLimits) bool {
	if normalPassword(password) == "" {
		return false
	}

	// One hash for each salt and parameters the entries have: one, unless
	// the entries outlived a change of the parameters.
	computed := map[string][]byte{}

	for _, e := range r.History {
		if e.Replaced.IsZero() || now.Sub(e.Replaced) > limits.Age {
			continue
		}

		p, salt, want, ok := parsePHC(e.Hash)
		if !ok {
			continue
		}

		key := p.String() + "$" + base64.RawStdEncoding.EncodeToString(salt)

		got, done := computed[key]
		if !done {
			got = argon2.IDKey([]byte(normalPassword(password)), salt, p.passes, p.memory, p.lanes, uint32(len(want)))
			computed[key] = got
		}

		if equalBytes(got, want) {
			return true
		}
	}

	return false
}

// historySalt is the salt the account's history entries share: the
// entries', or a new one for an account with none.
func (r *Record) historySalt() ([]byte, error) {
	for _, e := range r.History {
		if _, salt, _, ok := parsePHC(e.Hash); ok {
			return salt, nil
		}
	}

	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}

	return salt, nil
}

// retireHistory marks the entry of the password now in use, if there is
// one, as replaced at now.
func (r *Record) retireHistory(now time.Time) {
	for i := range r.History {
		if r.History[i].Replaced.IsZero() {
			r.History[i].Replaced = now
		}
	}
}

// pruneHistory drops the replaced passwords limits don't keep: those
// replaced longer ago than Age, and the oldest past Count.
func (r *Record) pruneHistory(now time.Time, limits HistoryLimits) {
	r.History = slices.DeleteFunc(r.History, func(e HistoryEntry) bool {
		return !e.Replaced.IsZero() && now.Sub(e.Replaced) > limits.Age
	})

	replaced := 0

	for _, e := range r.History {
		if !e.Replaced.IsZero() {
			replaced++
		}
	}

	for drop := replaced - limits.Count; drop > 0; drop-- {
		oldest := -1

		for i, e := range r.History {
			if !e.Replaced.IsZero() && (oldest < 0 || e.Replaced.Before(r.History[oldest].Replaced)) {
				oldest = i
			}
		}

		r.History = slices.Delete(r.History, oldest, oldest+1)
	}

	if len(r.History) == 0 {
		r.History = nil
	}
}

// errNoHistorySalt is checkHistory's error for an entry that isn't a
// hash govax made.
var errNoHistorySalt = errors.New("a password history entry is not an Argon2id hash govax made")

// checkHistory reports a history entry that isn't an Argon2id hash, or
// more than one entry of the password in use.
func (r *Record) checkHistory() error {
	current := 0

	for _, e := range r.History {
		if _, _, _, ok := parsePHC(e.Hash); !ok {
			return errNoHistorySalt
		}

		if e.Replaced.IsZero() {
			current++
		}
	}

	if current > 1 {
		return errors.New("the password history has two entries for the password in use")
	}

	return nil
}
