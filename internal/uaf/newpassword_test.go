package uaf

import (
	"testing"
	"time"
)

// TestCheckPasswordForm holds a new password to the account's minimum,
// the maximum of 32, and VMS's characters; case and blanks don't count.
func TestCheckPasswordForm(t *testing.T) {
	t.Parallel()

	r := &Record{PasswordMinimum: 10}

	for _, c := range []struct {
		password string
		want     Refusal
	}{
		{"", RefusedLength},
		{"short1", RefusedLength},
		{"nine char", RefusedLength}, // NINECHAR, 8 kept
		{"ten chars 10", RefusedNone},
		{"Ten_$1234X", RefusedNone},
		{"ten-chars10", RefusedSyntax},
		{"ABCDEFGHIJKLMNOPQRSTUVWXYZ012345", RefusedNone},
		{"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456", RefusedLength},
	} {
		if got := r.CheckPasswordForm(c.password); got != c.want {
			t.Errorf("CheckPasswordForm(%q) = %d, want %d", c.password, got, c.want)
		}
	}

	// A minimum of 0 still wants a password.
	if got := (&Record{}).CheckPasswordForm("  "); got != RefusedLength {
		t.Errorf("an empty password with minimum 0: %d, want RefusedLength", got)
	}
}

// TestChangePassword: a change the user makes remembers the password,
// clears pre-expiry and PWD_EXPIRED, and the reuse checks then refuse the
// password now in use and the ones before it, unless DISPWDHIS.
func TestChangePassword(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	limits := DefaultHistoryLimits

	r := &Record{PasswordMinimum: 6, PasswordPreExpired: true, Flags: FlagPWD_EXPIRED}

	// A password AUTHORIZE gave isn't in the history (the probe's A07).
	r.SetPasswordHash(mustHash(t, "GIVEN1"), now, PasswordChange{PreExpired: true})

	if got := r.CheckPasswordReuse("given1", now, limits); got != RefusedNotDifferent {
		t.Errorf("the password in use: %d, want RefusedNotDifferent", got)
	}

	for i, pw := range []string{"CHOSENA", "CHOSENB"} {
		if err := r.ChangePassword(pw, now.Add(time.Duration(i+1)*time.Hour), limits); err != nil {
			t.Fatal(err)
		}
	}

	if r.PasswordPreExpired || r.Flags&FlagPWD_EXPIRED != 0 {
		t.Errorf("pre-expired %v, flags %#x: want both cleared", r.PasswordPreExpired, r.Flags)
	}

	if !r.PasswordChanged.Equal(now.Add(2 * time.Hour)) {
		t.Errorf("changed %v, want the second change's time", r.PasswordChanged)
	}

	later := now.Add(3 * time.Hour)

	for _, c := range []struct {
		password string
		want     Refusal
	}{
		{"chosenb", RefusedNotDifferent},
		{"chosen a", RefusedInHistory},
		{"given1", RefusedNone},
		{"chosenc", RefusedNone},
	} {
		if got := r.CheckPasswordReuse(c.password, later, limits); got != c.want {
			t.Errorf("CheckPasswordReuse(%q) = %d, want %d", c.password, got, c.want)
		}
	}

	r.Flags |= FlagDISPWDHIS
	if got := r.CheckPasswordReuse("chosena", later, limits); got != RefusedNone {
		t.Errorf("DISPWDHIS: %d, want RefusedNone", got)
	}

	if got := r.CheckPasswordReuse("chosenb", later, limits); got != RefusedNotDifferent {
		t.Errorf("DISPWDHIS, the password in use: %d, want RefusedNotDifferent", got)
	}
}

func mustHash(t *testing.T, pw string) string {
	t.Helper()

	h, err := HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}

	return h
}
