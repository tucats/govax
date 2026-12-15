package main

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/uaf"
)

// TestListenAddress: --multiuser's own address is used as given, an IPv6
// one in brackets.
func TestListenAddress(t *testing.T) {
	t.Parallel()

	for host, want := range map[string]string{
		"0.0.0.0": "0.0.0.0:2222",
		"::1":     "[::1]:2222",
		"vax.lan": "vax.lan:2222",
	} {
		if got := listenAddress(host, 2222); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}
	}
}

// TestAuthenticator: the listener's password check reads the
// authorization file at each try, and gives sshline the verdict.
func TestAuthenticator(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sysuaf.json")

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	if err := uaf.Update(path, func(f *uaf.File) error {
		r := uaf.SystemRecord()
		r.Username, r.UIC, r.Password = "ALICE", uaf.NewUIC(0o200, 1), hash
		f.Put(r)

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	check := authenticator(path)

	for _, c := range []struct {
		user, password string
		want           sshline.AuthResult
	}{
		{"ALICE", "secret", sshline.AuthOK},
		{"ALICE", "wrong", sshline.AuthWrongPassword},
		{"BOB", "secret", sshline.AuthUnknownUser},
		{"SYSTEM", "", sshline.AuthRefused}, // no password
	} {
		if got := check(c.user, c.password); got != c.want {
			t.Errorf("%s/%s: %d, want %d", c.user, c.password, got, c.want)
		}
	}

	// The wrong password was counted in ALICE's account; SYSTEM's refusal
	// in SYSTEM's; BOB has no account to count it in.
	failures := func(name string) uint32 {
		t.Helper()

		f, err := uaf.Load(path)
		if err != nil {
			t.Fatal(err)
		}

		r, ok := f.Find(name)
		if !ok {
			t.Fatalf("no %s", name)
		}

		return r.LoginFailures
	}

	if a, s := failures("ALICE"), failures("SYSTEM"); a != 1 || s != 1 {
		t.Errorf("login failures ALICE %d SYSTEM %d, want 1 and 1", a, s)
	}

	// A change to the file is seen at the next try.
	if err := uaf.Update(path, func(f *uaf.File) error {
		r, _ := f.Find("ALICE")
		r.Flags |= uaf.FlagDISUSER

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if got := check("ALICE", "secret"); got != sshline.AuthRefused {
		t.Errorf("a disabled account: %d", got)
	}

	// A disabled account's login is a failure even with the right
	// password (testdata/fit184's F03).
	if got := failures("ALICE"); got != 2 {
		t.Errorf("after DISUSER's refusal, ALICE's failures %d, want 2", got)
	}

	if got := authenticator(filepath.Join(t.TempDir(), "missing"))("ALICE", "secret"); got != sshline.AuthRefused {
		t.Errorf("no file: %d", got)
	}
}
