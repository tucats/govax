package multitest_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// Password and account expiration at an interactive login
// (docs/planning/PHASE-153 - password expiration.md, Decision 3), as VMS
// 7.1 did it in the phase's probe (testdata/pwd153).

var (
	dave = corevms.UserAccount{Name: "DAVE", UIC: 0o200<<16 | 0o4}
	erin = corevms.UserAccount{Name: "ERIN", UIC: 0o200<<16 | 0o5}
)

// expirySystem is a system with ALICE, BOB, CAROL, DAVE, and ERIN, each
// with a password (setPasswords), and then changed by change.
func expirySystem(t *testing.T, change func(now time.Time, f *uaf.File)) *multitest.System {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob, carol, dave, erin}})
	setPasswords(t, s, map[string]string{
		"ALICE": "alicepw01", "BOB": "bobpass01", "CAROL": "carolpw01", "DAVE": "davepw001", "ERIN": "erinpw001",
	})

	now := s.C.RTL.System.Now()

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		change(now, f)

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	return s
}

// record is name's record as the authorization file has it now.
func record(t *testing.T, s *multitest.System, name string) uaf.Record {
	t.Helper()

	f, err := s.C.RTL.System.Authorization()
	if err != nil {
		t.Fatal(err)
	}

	r, ok := f.Find(name)
	if !ok {
		t.Fatalf("no account %s", name)
	}

	return *r
}

// The forced change's lines as a transcript shows them (the probe's A01
// to A06), the bells included.
const (
	forcedNotice = "\n\a\a\aYour password has expired; you must set a new password to log in\n\n\nNew password: \n"
	tryAgain     = "Please try again or press <CTRL/Y> to abort login\n\n\nNew password: \n"
)

// TestForcedPasswordChange: ALICE's pre-expired password is changed at
// her login. At the first, a password too short, with a verification
// that differs first, then her old one, then Ctrl/Z, then Ctrl/Y, which abandons
// the login and leaves the record as it was; at the second, the change.
func TestForcedPasswordChange(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := expirySystem(t, func(now time.Time, f *uaf.File) {
		r, _ := f.Find("ALICE")
		r.PasswordPreExpired = true
		r.PasswordLifetime = uaf.Lifetime(90 * 24 * time.Hour)
	})

	before := record(t, s, "ALICE")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("abcd1", "abcd2", "abcd1", "alicepw01", "alicepw01")
	a.Press("\x1a")
	a.Press("\x19")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	want := forcedNotice +
		"Verification: \nNew password verification error; please try again\nVerification: \n" +
		"Password length must be between 6 and 32 characters; password not changed\n" + tryAgain +
		"Verification: \nNew password must be different from current password\n" + tryAgain +
		tryAgain + "*INTERRUPT*\n"
	if !strings.Contains(got, want) {
		t.Errorf("the abandoned change's transcript has no %q:\n%q", want, got)
	}

	if strings.Contains(got, "$ ") || strings.Contains(got, "logged out") {
		t.Errorf("the abandoned login went on:\n%s", got)
	}

	if after := record(t, s, "ALICE"); !after.LastInteractive.Equal(before.LastInteractive) ||
		!after.PasswordPreExpired || after.Password != before.Password {
		t.Errorf("the abandoned login changed the record: last login %v (was %v), pre-expired %v",
			after.LastInteractive, before.LastInteractive, after.PasswordPreExpired)
	}

	// The second login: the change made, and the login goes on.
	a2, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a2.Type("newpass01", "newpass01", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a2.Transcript())
	}

	if want := forcedNotice + "Verification: \n$ LOGOUT"; !strings.Contains(a2.Transcript(), want) {
		t.Errorf("the change's transcript has no %q:\n%q", want, a2.Transcript())
	}

	after := record(t, s, "ALICE")
	if after.PasswordPreExpired || !passwordIs(t, s, "ALICE", "NEWPASS01") || after.LastInteractive.IsZero() {
		t.Errorf("the change wasn't made: pre-expired %v, last login %v", after.PasswordPreExpired, after.LastInteractive)
	}
}

// TestLoginPasswordRules: BOB's DISFORCE_PWD_CHANGE gives the last warning
// and sets PWD_EXPIRED, which refuses his next login (the probe's B01,
// B02); CAROL's LOCKPWD ends her login (L01); DAVE's password, four days
// and 23 hours from its expiry, is warned of (E01); ERIN's expired
// account is refused (C01); and a pre-expired password with no lifetime
// asks nothing (H01), which ALICE's shows.
func TestLoginPasswordRules(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	day := 24 * time.Hour

	var expires time.Time

	s := expirySystem(t, func(now time.Time, f *uaf.File) {
		lifetime := uaf.Lifetime(90 * day)

		for _, name := range []string{"BOB", "CAROL"} {
			r, _ := f.Find(name)
			r.PasswordPreExpired, r.PasswordLifetime = true, lifetime
		}

		b, _ := f.Find("BOB")
		b.Flags |= uaf.FlagDISFORCE_PWD_CHANGE

		c, _ := f.Find("CAROL")
		c.Flags |= uaf.FlagLOCKPWD

		d, _ := f.Find("DAVE")
		d.PasswordLifetime = uaf.Lifetime(10 * day)
		d.PasswordChanged = now.Add(-5*day - time.Hour)
		expires = d.PasswordChanged.Add(10 * day)

		e, _ := f.Find("ERIN")
		e.Expiration = now.Add(-time.Minute)

		a, _ := f.Find("ALICE")
		a.PasswordPreExpired, a.PasswordLifetime = true, 0
	})

	lines := map[string]*multitest.Line{}

	for _, name := range []string{"ALICE", "BOB", "CAROL", "DAVE"} {
		l, err := s.Login(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if name != "CAROL" {
			l.Type("LOGOUT")
		}

		lines[name] = l
	}

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]string{
		"ALICE": "OpenVMS 7.1\n$ LOGOUT",
		"BOB":   "OpenVMS 7.1\n\a\a\aWARNING - Your password has expired; update immediately with SET PASSWORD!\n$ LOGOUT",
		"CAROL": "OpenVMS 7.1\nYour password has expired; contact your system manager\n",
		"DAVE": "OpenVMS 7.1\n\a\aWARNING - Your password expires on " + expires.Format("Monday, ") +
			strings.ToUpper(expires.Format("_2-Jan-2006 15:04")) + "\n$ LOGOUT",
	} {
		if got := lines[name].Transcript(); !strings.Contains(got, want) {
			t.Errorf("%s's transcript has no %q:\n%q", name, want, got)
		}
	}

	if got := lines["CAROL"].Transcript(); strings.Contains(got, "$ ") {
		t.Errorf("CAROL's login went on:\n%s", got)
	}

	if r := record(t, s, "CAROL"); !r.LastInteractive.IsZero() {
		t.Errorf("CAROL's ended login was recorded: %v", r.LastInteractive)
	}

	if r := record(t, s, "BOB"); r.Flags&uaf.FlagPWD_EXPIRED == 0 {
		t.Error("BOB's last warning didn't set PWD_EXPIRED")
	}

	for name, says := range map[string]string{
		"BOB":  "Your password has expired; contact your system manager",
		"ERIN": "Your account has expired; contact your system manager",
	} {
		var le *corevms.LoginError
		if _, err := s.Login(name); !errors.As(err, &le) || le.Shown() != says {
			t.Errorf("%s's login: %v, want refused with %q", name, err, says)
		}
	}
}
