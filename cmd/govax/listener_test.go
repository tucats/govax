package main

import (
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/uaf"
)

// TestListenAddress: --ssh's and --web's own address is used as given,
// an IPv6 one in brackets, and the loopback when they give none.
func TestListenAddress(t *testing.T) {
	t.Parallel()

	for host, want := range map[string]string{
		"0.0.0.0": "0.0.0.0:2222",
		"::1":     "[::1]:2222",
		"vax.lan": "vax.lan:2222",
		"":        "127.0.0.1:2222",
	} {
		if got := listenAddress(host, 2222); got != want {
			t.Errorf("%s: %s, want %s", host, got, want)
		}

		if got := webListenAddress(host, 2222); got != want {
			t.Errorf("web, %s: %s, want %s", host, got, want)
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

	check := authenticator(path, corevms.CheckRemoteLogin)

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

	if got := authenticator(filepath.Join(t.TempDir(), "missing"), corevms.CheckRemoteLogin)("ALICE", "secret"); got != sshline.AuthRefused {
		t.Errorf("no file: %d", got)
	}
}

// TestBreakinDisuser: under LGI_BRK_DISUSER, an evasion of an account's
// source disables the account; an evasion of the unknown usernames'
// source, or a refusal under one, changes nothing, and without the
// parameter nothing is disabled. newChecker gives the System the
// Checker as its intrusion database.
func TestBreakinDisuser(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "sysuaf.json")

	if err := uaf.Update(path, func(f *uaf.File) error {
		for _, name := range []string{"ALICE", "BOB"} {
			r := uaf.DefaultRecord()
			r.Username, r.UIC, r.Flags = name, uaf.NewUIC(0o200, 1), 0
			f.Put(r)
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	disabled := func(name string) bool {
		t.Helper()

		f, err := uaf.Load(path)
		if err != nil {
			t.Fatal(err)
		}

		r, _ := f.Find(name)

		return r.Flags&uaf.FlagDISUSER != 0
	}

	sys := &corevms.System{Sysgen: corevms.DefaultSysgen()}
	sys.SetAuthorizationFile(path)

	checkerAlarm(sys, false)(breakin.AlarmEvasion, "ALICE", "192.0.2.7")

	if disabled("ALICE") {
		t.Error("ALICE disabled without LGI_BRK_DISUSER")
	}

	sys.Sysgen.LGIBrkDisuser = true
	alarm := checkerAlarm(sys, false)
	alarm(breakin.AlarmRefused, "BOB", "192.0.2.7")
	alarm(breakin.AlarmEvasion, "", "192.0.2.7")
	alarm(breakin.AlarmEvasion, "ALICE", "192.0.2.7")

	if !disabled("ALICE") || disabled("BOB") {
		t.Errorf("under LGI_BRK_DISUSER: ALICE disabled %v, BOB %v", disabled("ALICE"), disabled("BOB"))
	}

	// A database with a record in it, which newChecker replaces with its
	// Checker, empty.
	sys.SetIntrusionDatabase(oneIntrusion{})

	if len(sys.Intrusions()) != 1 {
		t.Fatal("the fake database")
	}

	if _, err := newChecker(sys, nil, false); err != nil {
		t.Fatal(err)
	}

	if len(sys.Intrusions()) != 0 {
		t.Error("the System's intrusion database isn't the new Checker's")
	}
}

// oneIntrusion is an intrusion database with one record.
type oneIntrusion struct{}

func (oneIntrusion) Records() []breakin.Record {
	return []breakin.Record{{Address: "192.0.2.7", Username: "ALICE", Failures: 1}}
}

func (oneIntrusion) Delete(string, string) bool { return false }
