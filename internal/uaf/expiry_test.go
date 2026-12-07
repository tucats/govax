package uaf

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestLifetime reads VMS delta times as AUTHORIZE's /PWDLIFETIME takes
// them, writes them back as the file has them, and refuses what isn't
// one.
func TestLifetime(t *testing.T) {
	t.Parallel()

	day := 24 * time.Hour

	for _, c := range []struct {
		text, file string
		want       time.Duration
	}{
		{"90-", "90-00:00:00.00", 90 * day},
		{"30-0", "30-00:00:00.00", 30 * day},
		{"4-23:00", "4-23:00:00.00", 4*day + 23*time.Hour},
		{"0-00:02", "0-00:02:00.00", 2 * time.Minute},
		{"120-12:30:30", "120-12:30:30.00", 120*day + 12*time.Hour + 30*time.Minute + 30*time.Second},
		{"12:30", "0-12:30:00.00", 12*time.Hour + 30*time.Minute},
		{"0", "0-00:00:00.00", 0},
		{"1-::5.5", "1-00:00:05.50", day + 5500*time.Millisecond},
		{" 9999-23:59:59.99 ", "9999-23:59:59.99", 9999*day + 23*time.Hour + 59*time.Minute + 59*time.Second + 990*time.Millisecond},
	} {
		got, err := ParseLifetime(c.text)
		if err != nil || time.Duration(got) != c.want || got.String() != c.file {
			t.Errorf("ParseLifetime(%q) = %v (%s), %v; want %v (%s)", c.text, time.Duration(got), got, err, c.want, c.file)
		}

		if back, err := ParseLifetime(got.String()); err != nil || back != got {
			t.Errorf("%s read back as %v, %v", got, back, err)
		}
	}

	for _, bad := range []string{"", "FROB", "10000-", "1-24:00", "1-00:60", "1-00:00:60", "1:2:3:4", "1-2-3", "1.234", "1-00:00:01.2.3", "+5"} {
		if v, err := ParseLifetime(bad); err == nil {
			t.Errorf("ParseLifetime(%q) = %s, want an error", bad, v)
		}
	}
}

// TestUpgrade reads a version 1 file: its accounts keep working as they
// did, with no lifetime, expiration, or pre-expiry, and a minimum of 8,
// and it is written as version 2. DEFAULT, the template, takes a new
// file's rules, so the accounts added after expire as VMS's do.
func TestUpgrade(t *testing.T) {
	t.Parallel()

	f := Default()
	f.Version = 1

	for i := range f.Accounts {
		r := &f.Accounts[i]
		r.PasswordLifetime, r.PasswordMinimum, r.PasswordPreExpired = 0, 0, false
	}

	data, err := f.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	// What version 1 wrote: no field of version 2's, but the minimum,
	// which is always written, taken out.
	text := regexp.MustCompile(`,\s*"password_minimum": 0`).ReplaceAllString(string(data), "")
	if strings.Contains(text, "password_") {
		t.Fatalf("the version 1 text has a new field:\n%s", text)
	}

	back, err := Parse([]byte(text))
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, text)
	}

	if back.Version != Version {
		t.Errorf("version %d", back.Version)
	}

	def := DefaultRecord()

	for _, r := range back.Accounts {
		if r.Username == def.Username {
			if r.PasswordMinimum != 6 || r.PasswordLifetime != def.PasswordLifetime || !r.PasswordPreExpired {
				t.Errorf("DEFAULT = minimum %d, lifetime %s, pre-expired %v; want a new file's",
					r.PasswordMinimum, r.PasswordLifetime, r.PasswordPreExpired)
			}

			continue
		}

		if r.PasswordMinimum != 8 || r.PasswordLifetime != 0 || r.PasswordPreExpired || !r.Expiration.IsZero() {
			t.Errorf("%s = minimum %d, lifetime %s, pre-expired %v, expiration %v", r.Username,
				r.PasswordMinimum, r.PasswordLifetime, r.PasswordPreExpired, r.Expiration)
		}
	}
}

// TestNewFileExpiry checks a new file's values: DEFAULT's are VMS 7.1's;
// SYSTEM's minimum is VMS's, but it has no lifetime and isn't
// pre-expired (the phase's reviews).
func TestNewFileExpiry(t *testing.T) {
	t.Parallel()

	f := Default()

	def, _ := f.Find("DEFAULT")
	if def.PasswordLifetime.String() != "90-00:00:00.00" || def.PasswordMinimum != 6 || !def.PasswordPreExpired || !def.Expiration.IsZero() {
		t.Errorf("DEFAULT = lifetime %s, minimum %d, pre-expired %v, expiration %v",
			def.PasswordLifetime, def.PasswordMinimum, def.PasswordPreExpired, def.Expiration)
	}

	sys, _ := f.Find("SYSTEM")
	if sys.PasswordLifetime != 0 || sys.PasswordMinimum != 8 || sys.PasswordPreExpired || !sys.Expiration.IsZero() {
		t.Errorf("SYSTEM = lifetime %s, minimum %d, pre-expired %v, expiration %v",
			sys.PasswordLifetime, sys.PasswordMinimum, sys.PasswordPreExpired, sys.Expiration)
	}
}

// TestExpiry checks when an account and a password have expired.
func TestExpiry(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

	r := Record{Username: "SMITH"}
	if r.AccountExpired(now) {
		t.Error("an account with no expiration has expired")
	}

	r.Expiration = now
	if !r.AccountExpired(now) || r.AccountExpired(now.Add(-time.Second)) {
		t.Error("expiration: wrong side of the time")
	}

	// No password: nothing to expire, pre-expired or not.
	r.PasswordPreExpired, r.PasswordLifetime = true, Lifetime(time.Hour)
	if r.PasswordExpired(now) {
		t.Error("no password, expired")
	}

	if _, ok := r.PasswordExpires(); ok {
		t.Error("no password, an expiry")
	}

	r.Password = "$argon2id$..." // only its being there matters here
	if !r.PasswordExpired(now) {
		t.Error("pre-expired, not expired")
	}

	r.PasswordPreExpired = false
	r.PasswordChanged = now.Add(-59 * time.Minute)

	if r.PasswordExpired(now) {
		t.Error("expired before its lifetime ran out")
	}

	if when, ok := r.PasswordExpires(); !ok || !when.Equal(now.Add(time.Minute)) {
		t.Errorf("PasswordExpires = %v, %v", when, ok)
	}

	if !r.PasswordExpired(now.Add(time.Minute)) {
		t.Error("not expired when its lifetime ran out")
	}

	r.PasswordLifetime = 0
	if r.PasswordExpired(now.Add(1000 * time.Hour)) {
		t.Error("no lifetime, expired")
	}

	// Pre-expired with no lifetime: not expired (VMS 7.1, H01).
	r.PasswordPreExpired = true
	if r.PasswordExpired(now) {
		t.Error("pre-expired with no lifetime, expired")
	}
}

// TestPasswordHistory sets passwords one after another and checks the
// history list: the passwords replaced are in it, the one in use isn't,
// every entry has the account's one salt, and the limits hold. Each
// SetPassword makes two Argon2id hashes, so the test sets few.
func TestPasswordHistory(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	limits := HistoryLimits{Count: 2, Age: 10 * 24 * time.Hour}

	r := Record{Username: "SMITH", PasswordMinimum: 6}

	set := func(password string, at time.Time, preExpired bool) {
		t.Helper()

		if err := r.SetPassword(password, at, PasswordChange{PreExpired: preExpired, Remember: true, Limits: limits}); err != nil {
			t.Fatal(err)
		}

		if err := r.Check(); err != nil {
			t.Fatalf("after %s: %v", password, err)
		}
	}

	set("first pw1", now, true)

	if ok, _ := CheckPassword(r.Password, "FIRSTPW1"); !ok || !r.PasswordPreExpired || !r.PasswordChanged.Equal(now) {
		t.Fatalf("after the first: %+v", r)
	}

	if len(r.History) != 1 || !r.History[0].Replaced.IsZero() {
		t.Fatalf("history %+v", r.History)
	}

	if r.InHistory("FIRSTPW1", now, limits) {
		t.Error("the password in use counted as history")
	}

	set("SECONDPW", now.Add(time.Hour), false)
	set("THIRDPW3", now.Add(2*time.Hour), false)

	if r.PasswordPreExpired {
		t.Error("still pre-expired")
	}

	if !r.InHistory("firstpw1", now.Add(3*time.Hour), limits) || !r.InHistory("SECOND PW", now.Add(3*time.Hour), limits) {
		t.Error("a replaced password isn't in the history")
	}

	if r.InHistory("THIRDPW3", now.Add(3*time.Hour), limits) || r.InHistory("NEVERUSED", now.Add(3*time.Hour), limits) {
		t.Error("a password not replaced is in the history")
	}

	// One salt for every entry.
	_, salt, _, _ := parsePHC(r.History[0].Hash)
	for _, e := range r.History {
		if _, s, _, _ := parsePHC(e.Hash); string(s) != string(salt) {
			t.Errorf("entries have different salts: %+v", r.History)
		}
	}

	// A fourth: three replaced, the limit two, so the oldest goes.
	set("FOURTHPW", now.Add(3*time.Hour), false)

	if len(r.History) != 3 || r.InHistory("FIRSTPW1", now.Add(4*time.Hour), limits) || !r.InHistory("SECONDPW", now.Add(4*time.Hour), limits) {
		t.Errorf("after the fourth, history %+v", r.History)
	}

	// Past the age, an entry isn't counted, and the next change drops it.
	later := now.Add(10*24*time.Hour + 150*time.Minute) // SECONDPW replaced at +2h, THIRDPW3 at +3h
	if r.InHistory("SECONDPW", later, limits) || !r.InHistory("THIRDPW3", later, limits) {
		t.Error("the age limit")
	}

	set("", later, true)

	// The pre-expired mark stays, as VMS's SHOW showed it after
	// /NOPASSWORD; with no password, it expires nothing.
	if r.Password != "" || !r.PasswordChanged.IsZero() || !r.PasswordPreExpired || r.PasswordExpired(later) {
		t.Errorf("no password: %+v", r)
	}

	if len(r.History) != 2 || r.InHistory("SECONDPW", later, limits) || !r.InHistory("FOURTHPW", later, limits) {
		t.Errorf("after none, history %+v", r.History)
	}

	// A password AUTHORIZE gives isn't remembered, but the one it
	// replaces still is.
	set("FIFTHPW5", later, false)

	if err := r.SetPassword("ADMINPW6", later.Add(time.Minute), PasswordChange{Limits: limits}); err != nil {
		t.Fatal(err)
	}

	if !r.InHistory("FIFTHPW5", later.Add(2*time.Minute), limits) {
		t.Error("the password AUTHORIZE replaced isn't in the history")
	}

	set("SIXTHPW6", later.Add(2*time.Minute), false)

	if r.InHistory("ADMINPW6", later.Add(3*time.Minute), limits) {
		t.Error("AUTHORIZE's password is in the history")
	}

	r.ForgetPassword()

	if r.Password != "" || r.History != nil {
		t.Errorf("ForgetPassword left %+v", r)
	}
}
