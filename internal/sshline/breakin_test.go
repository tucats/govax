package sshline

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// The break-in database's own tests are internal/breakin's; these are
// the server's side.

// The server's side: tries, the delay, one check at a time, evasion.

func TestThreeTries(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	wrong := ssh.RetryableAuthMethod(ssh.PasswordCallback(func() (string, error) { return "wrong", nil }), 10)

	_, err := ssh.Dial("tcp", ts.addr(), &ssh.ClientConfig{
		User: "alice", Auth: []ssh.AuthMethod{wrong},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
	})
	if err == nil {
		t.Fatal("logged in with a wrong password")
	}

	ts.mu.Lock()
	defer ts.mu.Unlock()

	if ts.tries != DefaultMaxAuthTries {
		t.Errorf("%d tries, want %d", ts.tries, DefaultMaxAuthTries)
	}
}

func TestKeyboardInteractive(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	var asked []string

	answer := ssh.KeyboardInteractive(func(name, instruction string, questions []string, echos []bool) ([]string, error) {
		asked = append(asked, questions...)

		if len(echos) != 1 || echos[0] {
			return nil, errors.New("the password would be echoed")
		}

		return []string{"secret"}, nil
	})

	client, err := ssh.Dial("tcp", ts.addr(), &ssh.ClientConfig{
		User: "alice", Auth: []ssh.AuthMethod{answer},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
	})
	if err != nil {
		t.Fatal(err)
	}

	client.Close()

	if len(asked) != 1 || asked[0] != "Password: " {
		t.Errorf("asked %q", asked)
	}
}

func TestFailureDelay(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{FailureDelay: 300 * time.Millisecond, MaxAuthTries: 1}, "")

	start := time.Now()

	if _, err := ts.dial("alice", "wrong"); err == nil {
		t.Fatal("logged in with a wrong password")
	}

	if took := time.Since(start); took < 300*time.Millisecond {
		t.Errorf("a failure was answered in %v", took)
	}
}

func TestOneCheckAtATime(t *testing.T) {
	t.Parallel()

	_, key, _ := newKey(t)

	var running, most atomic.Int32

	srv, err := New(Config{
		HostKey: key,
		Authenticate: func(string, string) AuthResult {
			n := running.Add(1)
			for {
				m := most.Load()
				if n <= m || most.CompareAndSwap(m, n) {
					break
				}
			}

			time.Sleep(20 * time.Millisecond)
			running.Add(-1)

			return AuthOK
		},
		Login: func(*Line) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}

	addr := serve(t, srv)

	var wg sync.WaitGroup

	for range 3 {
		wg.Go(func() {
			client, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
				User: "alice", Auth: []ssh.AuthMethod{ssh.Password("x")},
				HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
			})
			if err != nil {
				t.Error(err)

				return
			}

			client.Close()
		})
	}

	wg.Wait()

	if most.Load() != 1 {
		t.Errorf("%d checks ran at once, want 1", most.Load())
	}
}

func TestEvasionRefusesTheRightPassword(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{BreakIn: BreakIn{Limit: 1}}, "")

	// Two failures (one more than the limit), on two connections.
	for range 2 {
		if _, err := ts.dial("alice", "wrong"); err == nil {
			t.Fatal("logged in with a wrong password")
		}
	}

	ts.mu.Lock()
	before := ts.tries
	ts.mu.Unlock()

	if _, err := ts.dial("alice", "secret"); err == nil {
		t.Fatal("logged in during evasion")
	}

	ts.mu.Lock()
	defer ts.mu.Unlock()

	if ts.tries != before {
		t.Errorf("the password was checked during evasion (%d checks, %d before)", ts.tries, before)
	}
}

// TestEvasionAlarms: Config.Alarm hears of an evasion's start and of each
// login refused under it (docs/planning/PHASE-150 - operators and
// users.md, Decision 13), and of nothing else: not a failed password.
func TestEvasionAlarms(t *testing.T) {
	t.Parallel()

	var (
		mu     sync.Mutex
		alarms []string
	)

	alarm := func(kind AlarmKind, username, address string) {
		mu.Lock()
		defer mu.Unlock()

		alarms = append(alarms, fmt.Sprintf("%d %s %s", kind, username, address))
	}

	ts := startServer(t, Config{BreakIn: BreakIn{Limit: 1}, Alarm: alarm}, "")

	for range 2 {
		if _, err := ts.dial("alice", "wrong"); err == nil {
			t.Fatal("logged in with a wrong password")
		}
	}

	if _, err := ts.dial("alice", "secret"); err == nil {
		t.Fatal("logged in during evasion")
	}

	mu.Lock()
	defer mu.Unlock()

	// Each dial makes up to three tries: the evasion begins at the second
	// failure; every try after it is refused.
	if len(alarms) < 2 || alarms[0] != fmt.Sprintf("%d ALICE 127.0.0.1", AlarmEvasion) {
		t.Fatalf("alarms %q", alarms)
	}

	for _, a := range alarms[1:] {
		if a != fmt.Sprintf("%d ALICE 127.0.0.1", AlarmRefused) {
			t.Errorf("alarms %q: want only refusals after the first", alarms)
		}
	}
}
