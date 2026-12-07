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

// fakeClock is a clock a test moves.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newTestDB(rules BreakIn, random float64) (*intrusions, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	db := newIntrusions(rules)
	db.now = clock.now
	db.random = func() float64 { return random }

	return db, clock
}

func TestBreakInDefaults(t *testing.T) {
	t.Parallel()

	db, _ := newTestDB(BreakIn{}, 0)
	if db.rules != (BreakIn{Limit: 5, Window: 300 * time.Second, Hide: 300 * time.Second}) {
		t.Errorf("defaults %+v", db.rules)
	}
}

// The guide's example (5-34): failures 30 seconds apart extend the window
// by LGI_BRK_TMO each; the sixth within it starts evasion.
func TestBreakInEvasion(t *testing.T) {
	t.Parallel()

	db, clock := newTestDB(BreakIn{}, 0.5)
	src := source{"10.0.0.1", "ALICE"}

	for i := range 5 {
		if db.fail(src) {
			t.Fatalf("failure %d started evasion", i+1)
		}

		clock.advance(30 * time.Second)
	}

	if db.refused("10.0.0.1", "ALICE") {
		t.Fatal("refused after five failures")
	}

	if !db.fail(src) {
		t.Fatal("the sixth failure didn't start evasion")
	}

	// Refused for LGI_HID_TIM times 1.25 (the random number 0.5): 375 s.
	// Other users from the address, and the user from elsewhere, aren't.
	if !db.refused("10.0.0.1", "ALICE") || db.refused("10.0.0.1", "BOB") || db.refused("10.0.0.2", "ALICE") {
		t.Error("evasion's reach is wrong")
	}

	clock.advance(374 * time.Second)

	if !db.refused("10.0.0.1", "ALICE") {
		t.Error("evasion ended early")
	}

	clock.advance(2 * time.Second)

	if db.refused("10.0.0.1", "ALICE") {
		t.Error("evasion didn't end")
	}
}

func TestBreakInForgiven(t *testing.T) {
	t.Parallel()

	db, clock := newTestDB(BreakIn{}, 0)
	src := source{"10.0.0.1", "ALICE"}

	// Two failures: remembered for 600 seconds from the first.
	db.fail(src)
	clock.advance(10 * time.Second)
	db.fail(src)

	clock.advance(580 * time.Second)

	if got := db.count(src); got != 2 {
		t.Fatalf("count %d before the window's end, want 2", got)
	}

	clock.advance(20 * time.Second)

	if got := db.count(src); got != 0 {
		t.Errorf("count %d after the window's end, want 0", got)
	}
}

func TestBreakInUnknownUsers(t *testing.T) {
	t.Parallel()

	db, _ := newTestDB(BreakIn{Limit: 2}, 0)

	// Unknown usernames from one address count together, and their
	// evasion refuses the whole address.
	for range 3 {
		db.fail(source{"10.0.0.9", ""})
	}

	if !db.refused("10.0.0.9", "ALICE") || db.refused("10.0.0.8", "ALICE") {
		t.Error("an address trying unknown usernames isn't refused, or another is")
	}
}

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
