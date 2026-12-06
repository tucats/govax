package corevms

import (
	"testing"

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
		if got := CheckRemoteLogin(f, c.user, c.password); got != c.want {
			t.Errorf("%s/%s: %d, want %d", c.user, c.password, got, c.want)
		}
	}
}
