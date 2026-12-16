package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// TestSecurity1FConfig: in a multiuser system, F$CONFIG needs SYSPRV
// unless the configuration says otherwise (docs/SECURITY.md, finding
// S1-10). With vax.sysprv.fconfig not given, ALICE, a remote user
// without SYSPRV, is refused, and the operator, SYSTEM, is answered;
// given false, as the operator may choose, ALICE is answered too.
func TestSecurity1FConfig(t *testing.T) {
	testproc.Parallel(t)

	for _, c := range []struct {
		name    string
		key     map[string]string
		refused bool
	}{
		{name: "default", refused: true},
		{name: "false", key: map[string]string{corevms.FConfigSYSPRVSetting: "false"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{System: true, Homes: true,
				Accounts: []corevms.UserAccount{alice}, Settings: c.key})

			op, err := s.LoginConsole("SYSTEM")
			if err != nil {
				t.Fatal(err)
			}

			remote, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			const read = `WRITE SYS$OUTPUT "Q=", F$CONFIG("vax.process.quantum")`

			remote.Type("SET NOON", read, "LOGOUT")
			op.Type("WAIT 0:00:01", read, "LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s\n%s", err, remote.Transcript(), op.Transcript())
			}

			got := security1Output(remote.Transcript(), read)
			if refused := strings.Contains(got, "NOPRIV"); refused != c.refused {
				t.Errorf("ALICE's F$CONFIG refused %v, want %v:\n%s", refused, c.refused, remote.Transcript())
			}

			if !c.refused && !strings.Contains(got, "Q=100000") {
				t.Errorf("ALICE's F$CONFIG wasn't answered:\n%s", remote.Transcript())
			}

			if got := security1Output(op.Transcript(), read); !strings.Contains(got, "Q=100000") {
				t.Errorf("the operator's F$CONFIG wasn't answered:\n%s", op.Transcript())
			}
		})
	}
}

// TestSecurity1PasswordDictionary: SET PASSWORD refuses a password found
// in the dictionary (%SYSTEM-F-PWDINDIC) and one made from the username
// (%SYSTEM-F-PWDWEAK), and takes a password neither, and the account
// with DISPWDDIC takes a dictionary word (docs/SECURITY.md, finding S1-9).
func TestSecurity1PasswordDictionary(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})
	setPasswords(t, s, map[string]string{"ALICE": "K7Q2ZX9W", "BOB": "M4R8TV2Q"})

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("BOB")
		r.Flags |= uaf.FlagDISPWDDIC

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type(
		"SET PASSWORD", "K7Q2ZX9W", "password1", "password1",
		"SET PASSWORD", "K7Q2ZX9W", "alice2026", "alice2026",
		"SET PASSWORD", "K7Q2ZX9W", "W9P3LMQ7", "W9P3LMQ7",
		"LOGOUT",
	)

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	b.Type("SET PASSWORD", "M4R8TV2Q", "password1", "password1", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := unwrapped(a.Transcript())

	for _, want := range []string{
		prompts() + "%SYSTEM-F-PWDINDIC, password found in system dictionary; please choose another string\n$ ",
		prompts() + "%SYSTEM-F-PWDWEAK, password is too easy to guess; please choose another string\n$ ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ALICE's transcript has no %q:\n%s", want, got)
		}
	}

	if !passwordIs(t, s, "ALICE", "W9P3LMQ7") {
		t.Errorf("ALICE's password wasn't changed to one in no dictionary:\n%s", got)
	}

	if !passwordIs(t, s, "BOB", "PASSWORD1") {
		t.Errorf("BOB, with DISPWDDIC, couldn't take a dictionary word:\n%s", b.Transcript())
	}
}
