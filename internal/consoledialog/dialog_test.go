package consoledialog

import (
	"bytes"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeLine is a Line in memory: keys typed go to whoever has them, or
// are held; what is written is kept.
type fakeLine struct {
	mu   sync.Mutex
	keys func([]byte)
	held []byte
	out  bytes.Buffer
}

func (l *fakeLine) SetKeys(keys func([]byte), _ func()) {
	l.mu.Lock()
	l.keys = keys
	held := l.held
	l.held = nil
	l.mu.Unlock()

	if len(held) > 0 && keys != nil {
		keys(held)
	}
}

func (l *fakeLine) Detach() {
	l.mu.Lock()
	l.keys = nil
	l.mu.Unlock()
}

func (l *fakeLine) Unread(keys []byte) {
	l.mu.Lock()
	l.held = append(slices.Clone(keys), l.held...)
	l.mu.Unlock()
}

func (l *fakeLine) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.out.Write(p)
}

func (l *fakeLine) typeKeys(keys string) {
	l.mu.Lock()
	push := l.keys

	if push == nil {
		l.held = append(l.held, keys...)
	}
	l.mu.Unlock()

	if push != nil {
		push([]byte(keys))
	}
}

func (l *fakeLine) output() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.out.String()
}

// await waits for cond, five seconds at most.
func await(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}

		time.Sleep(2 * time.Millisecond)
	}
}

// TestReading: the dialog reports that it waits for a key at the waiting
// line, at Username:, and at Password:, and not while a session has the
// line; Config.Waiting is told each time it begins to wait.
func TestReading(t *testing.T) {
	t.Parallel()

	line := &fakeLine{}

	var waits atomic.Int32

	var loggedIn atomic.Bool

	d := New(line, Config{
		Announcement:  func() string { return "" },
		RetryLimit:    3,
		RetryTimeout:  20 * time.Second,
		Check:         func(username, password string) bool { return username == "ALICE" && password == "SECRET" },
		NeedsPassword: func(string) bool { return true },
		Login: func(string) error {
			loggedIn.Store(true)
			line.SetKeys(func([]byte) {}, nil)

			return nil
		},
		Waiting: func() { waits.Add(1) },
	})

	go d.Run(true)
	t.Cleanup(d.Stop)

	await(t, "the waiting line", d.Reading)

	line.typeKeys("\r")
	await(t, "Username:", func() bool { return d.Reading() && strings.HasSuffix(line.output(), "Username: ") })

	line.typeKeys("ALICE\r")
	await(t, "Password:", func() bool { return d.Reading() && strings.HasSuffix(line.output(), "Password: ") })

	line.typeKeys("SECRET\r")
	await(t, "the login", loggedIn.Load)

	if d.Reading() {
		t.Error("the dialog reads with a session at the line")
	}

	if n := waits.Load(); n < 3 {
		t.Errorf("Waiting told %d times, want 3 at least", n)
	}

	// The session's end: the dialog reads again.
	d.Released(0)
	await(t, "the waiting line after the release", d.Reading)

	// A message isn't the dialog waiting until it is shown.
	_, _ = d.Write([]byte("HELLO\n"))
	await(t, "the message shown", func() bool { return d.Reading() && strings.HasSuffix(line.output(), "\nHELLO\r") })
}
