package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// docs/SECURITY.md's sixth survey (2026-12-27) was a reading of the guide
// against the code: none of its findings had a probe. Each test here is
// a finding's probe, written when the finding was worked, and held to
// the behavior the fix gave.

// TestSecurity6ShowEditor is finding S6-4: SHOW EDITOR showed every user
// the host editor's command line and its scratch directory, a host path,
// though F$CONFIG, the other way to the same configuration, needs SYSPRV
// in a multiuser system (S1-10). An unprivileged remote user is now
// shown which editor EDIT runs and no more; the operator, with SYSPRV,
// is shown all three lines, and so is every user when vax.sysprv.fconfig
// is false, the operator's own choice to open the configuration.
func TestSecurity6ShowEditor(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, c := range []struct {
		name     string
		settings map[string]string
		open     bool
	}{
		{"by default", nil, false},
		{"vax.sysprv.fconfig false", map[string]string{"vax.sysprv.fconfig": "false"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{
				System: true, Accounts: []corevms.UserAccount{alice}, Settings: c.settings,
			})

			op, err := s.LoginConsole("SYSTEM")
			if err != nil {
				t.Fatal(err)
			}

			remote, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			remote.Type("SHOW EDITOR", "LOGOUT")
			op.Type("SHOW EDITOR", "LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s\n%s", err, op.Transcript(), remote.Transcript())
			}

			const host = "Editor command:"

			user := security1Output(remote.Transcript(), "SHOW EDITOR")
			if !strings.Contains(user, "Default editor:     EDT") {
				t.Errorf("ALICE isn't shown the default editor:\n%s", user)
			}

			if shown := strings.Contains(user, host) && strings.Contains(user, "Scratch directory:"); shown != c.open {
				t.Errorf("ALICE is shown the host's lines: %v, want %v:\n%s", shown, c.open, user)
			}

			if !c.open && strings.Count(user, "\n") != 0 {
				t.Errorf("ALICE is shown more than the one line:\n%s", user)
			}

			system := security1Output(op.Transcript(), "SHOW EDITOR")
			if !strings.Contains(system, host) || !strings.Contains(system, "Scratch directory:") {
				t.Errorf("the operator isn't shown the host's lines:\n%s", system)
			}
		})
	}
}
