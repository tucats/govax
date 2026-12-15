package corevms

import (
	"testing"
	"time"

	"github.com/tucats/govax/internal/uaf"
)

// TestCheckConsoleLogin: the console's rules (docs/planning/PHASE-185 -
// console logins.md, D.6 and D.7): an open account logs in with no
// password, SYSTEM with DISUSER logs in with its password, and every
// other refusal is a remote login's.
func TestCheckConsoleLogin(t *testing.T) {
	t.Parallel()

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	f := uaf.Default()

	account := func(name string, flags uaf.Flags, password string) {
		r := uaf.SystemRecord()
		r.Username, r.Flags, r.Password = name, flags, password
		r.UIC = uaf.NewUIC(200, uint32(len(f.Accounts)+1))
		f.Put(r)
	}

	account("ALICE", 0, hash)
	account("NOPASS", 0, "")
	account("OFF", uaf.FlagDISUSER, hash)
	account("OFFOPEN", uaf.FlagDISUSER, "")
	account("AUTO", uaf.FlagAUTOLOGIN, hash)

	system, _ := f.Find("SYSTEM")
	system.Password, system.Flags = hash, system.Flags|uaf.FlagDISUSER

	for _, c := range []struct {
		user, password string
		want           RemoteCheck
	}{
		{"ALICE", "secret", RemoteOK},
		{"ALICE", "wrong", RemoteWrongPassword},
		{"BOB", "secret", RemoteUnknownUser},
		{"NOPASS", "", RemoteOK},
		{"OFF", "secret", RemoteRefused},
		{"OFFOPEN", "", RemoteRefused},
		{"AUTO", "secret", RemoteRefused},
		{"SYSTEM", "secret", RemoteOK},
		{"SYSTEM", "wrong", RemoteWrongPassword},
	} {
		if got := CheckConsoleLogin(f, c.user, c.password, time.Now()); got != c.want {
			t.Errorf("%s/%q: %d, want %d", c.user, c.password, got, c.want)
		}
	}

	// The remote rules are left as they were: SYSTEM with DISUSER is
	// refused there.
	if got := CheckRemoteLogin(f, "SYSTEM", "secret", time.Now()); got != RemoteRefused {
		t.Errorf("a remote login of a disabled SYSTEM: %d, want refused", got)
	}

	for user, want := range map[string]bool{"ALICE": true, "NOPASS": false, "OFFOPEN": false, "BOB": true} {
		if got := ConsoleNeedsPassword(f, user); got != want {
			t.Errorf("ConsoleNeedsPassword(%s) = %v, want %v", user, got, want)
		}
	}
}

// TestConsoleLoginRecord: SYSTEM's record comes back with its DISUSER
// flag, the flag waived; another account's DISUSER, and SYSTEM's other
// refusals, stand.
func TestConsoleLoginRecord(t *testing.T) {
	t.Parallel()

	f := uaf.Default()
	system, _ := f.Find("SYSTEM")
	system.Flags |= uaf.FlagDISUSER

	r, err := ConsoleLoginRecord(f, "system", time.Now())
	if err != nil || r.Flags&uaf.FlagDISUSER == 0 {
		t.Errorf("SYSTEM with DISUSER at the console: %v, flags %v", err, r.Flags)
	}

	if _, err := LoginRecord(f, "SYSTEM", time.Now()); err == nil {
		t.Error("LoginRecord let a disabled SYSTEM in")
	}

	system.Expiration = time.Now().Add(-time.Hour)

	if _, err := ConsoleLoginRecord(f, "SYSTEM", time.Now()); err == nil {
		t.Error("an expired SYSTEM was let in at the console")
	}
}
