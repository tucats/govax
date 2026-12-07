package corevms

import (
	"testing"
	"time"

	"github.com/tucats/govax/internal/uaf"
)

func TestCheckRemoteLogin(t *testing.T) {
	t.Parallel()

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	f := uaf.Default()

	account := func(name string, flags uaf.Flags, password, cli string) {
		r := uaf.SystemRecord()
		r.Username, r.Flags, r.Password, r.CLI = name, flags, password, cli
		r.UIC = uaf.NewUIC(200, uint32(len(f.Accounts)+1))
		f.Put(r)
	}

	account("ALICE", 0, hash, "DCL")
	account("NOPASS", 0, "", "DCL")
	account("OFF", uaf.FlagDISUSER, hash, "DCL")
	account("AUTO", uaf.FlagAUTOLOGIN, hash, "DCL")
	account("OTHERCLI", 0, hash, "MCR")

	for _, c := range []struct {
		user, password string
		want           RemoteCheck
	}{
		{"ALICE", "secret", RemoteOK},
		{"ALICE", "SECRET", RemoteOK}, // passwords aren't case-sensitive
		{"ALICE", "wrong", RemoteWrongPassword},
		{"BOB", "secret", RemoteUnknownUser},
		{"NOPASS", "", RemoteRefused},
		{"NOPASS", "anything", RemoteRefused},
		{"OFF", "secret", RemoteRefused},
		{"AUTO", "secret", RemoteRefused},
		{"OTHERCLI", "secret", RemoteRefused},
	} {
		if got := CheckRemoteLogin(f, c.user, c.password, time.Now()); got != c.want {
			t.Errorf("%s/%s: %d, want %d", c.user, c.password, got, c.want)
		}
	}
}

// TestRemoteLoginPossible: a file is reachable remotely only once an
// account that may log in has a password; one with a password but
// DISUSER, AUTOLOGIN, or another CLI doesn't count.
func TestRemoteLoginPossible(t *testing.T) {
	t.Parallel()

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	f := uaf.Default()
	if RemoteLoginPossible(f, time.Now()) {
		t.Fatal("a new file, whose accounts have no passwords, allows a remote login")
	}

	for i, c := range []struct {
		flags uaf.Flags
		cli   string
	}{
		{uaf.FlagDISUSER, "DCL"},
		{uaf.FlagAUTOLOGIN, "DCL"},
		{0, "MCR"},
	} {
		r := uaf.SystemRecord()
		r.Username, r.Flags, r.Password, r.CLI = "NOTREMOTE"+string(rune('A'+i)), c.flags, hash, c.cli
		r.UIC = uaf.NewUIC(200, uint32(len(f.Accounts)+1))
		f.Put(r)

		if RemoteLoginPossible(f, time.Now()) {
			t.Errorf("%+v allows a remote login", c)
		}
	}

	r := uaf.SystemRecord()
	r.Username, r.Flags, r.Password, r.CLI = "ALICE", 0, hash, "DCL"
	r.UIC = uaf.NewUIC(200, uint32(len(f.Accounts)+1))
	f.Put(r)

	if !RemoteLoginPossible(f, time.Now()) {
		t.Error("an account with a password doesn't allow a remote login")
	}
}
