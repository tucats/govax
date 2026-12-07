package sshline_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// TestSSHExpiredPassword (docs/planning/PHASE-153 - password
// expiration.md, Decision 4): an SSH user whose password has expired is
// let in, and changes it at the session's terminal before the login goes
// on; an expired account is refused at the session's start, with what
// VMS 7.1 told its user, when the listener's look at the file let it by.
func TestSSHExpiredPassword(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})
	sys := ss.sys.C.RTL.System

	// The listener's copy of the file was read before these changes: it
	// lets both in, and the login itself looks at the file as it is.
	if err := sys.UpdateAuthorization(func(f *uaf.File) error {
		a, _ := f.Find("ALICE")
		a.PasswordPreExpired, a.PasswordLifetime = true, uaf.Lifetime(90*24*time.Hour)

		b, _ := f.Find("BOB")
		b.Expiration = sys.Now().Add(-time.Minute)

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	ch := ss.dialing("alice", password, false)

	var d dialed

	got := false

	ss.run(nil, func() bool {
		if !got {
			select {
			case d = <-ch:
				got = true
			default:
				return false
			}
		}

		return d.err != nil || d.c.has("New password: ", 1)()
	})

	if d.err != nil {
		t.Fatal(d.err)
	}

	c := d.c

	c.send(t, "newpass01\r")
	ss.run(c, c.has("Verification: ", 1))
	c.send(t, "newpass01\r")
	ss.run(c, c.has("$ ", 1))

	text := c.text()
	if !strings.Contains(text, "Your password has expired; you must set a new password to log in") ||
		strings.Contains(strings.ToLower(text), "newpass01") {
		t.Errorf("ALICE's session:\n%s", text)
	}

	f, err := sys.Authorization()
	if err != nil {
		t.Fatal(err)
	}

	if r, _ := f.Find("ALICE"); r.PasswordPreExpired {
		t.Error("ALICE's password is still pre-expired")
	} else if ok, _ := uaf.CheckPassword(r.Password, "NEWPASS01"); !ok {
		t.Error("ALICE's password isn't NEWPASS01")
	}

	ch = ss.dialing("bob", password, false)

	var ended error

	got = false

	ss.run(nil, func() bool {
		if !got {
			select {
			case d = <-ch:
				got = true
			default:
				return false
			}
		}

		return d.err != nil || d.c.endedWith(&ended)()
	})

	if d.err != nil {
		t.Fatal(d.err)
	}

	if !strings.Contains(d.c.text(), "Your account has expired; contact your system manager") || exitStatus(ended) != 1 {
		t.Errorf("BOB's refusal (exit status %d):\n%s", exitStatus(ended), d.c.text())
	}
}
