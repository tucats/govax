package breakin

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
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

func newTestDB(rules Rules, random float64) (*database, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	db := newDatabase(rules)
	db.now = clock.now
	db.random = func() float64 { return random }

	return db, clock
}

func TestDefaults(t *testing.T) {
	t.Parallel()

	db, _ := newTestDB(Rules{}, 0)
	if db.rules != (Rules{Limit: 5, Window: 300 * time.Second, Hide: 300 * time.Second}) {
		t.Errorf("defaults %+v", db.rules)
	}
}

// The guide's example (5-34): failures 30 seconds apart extend the window
// by LGI_BRK_TMO each; the sixth within it starts evasion.
func TestEvasion(t *testing.T) {
	t.Parallel()

	db, clock := newTestDB(Rules{}, 0.5)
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

func TestForgiven(t *testing.T) {
	t.Parallel()

	db, clock := newTestDB(Rules{}, 0)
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

func TestUnknownUsers(t *testing.T) {
	t.Parallel()

	db, _ := newTestDB(Rules{Limit: 2}, 0)

	// Unknown usernames from one address count together, and their
	// evasion refuses the whole address.
	for range 3 {
		db.fail(source{"10.0.0.9", ""})
	}

	if !db.refused("10.0.0.9", "ALICE") || db.refused("10.0.0.8", "ALICE") {
		t.Error("an address trying unknown usernames isn't refused, or another is")
	}
}

// The Checker.

// passwords is an Authenticate over a fixed table: ALICE's password is
// "secret"; any other username has no account. It counts the checks.
type passwords struct{ checks atomic.Int32 }

func (p *passwords) authenticate(username, password string) Result {
	p.checks.Add(1)

	switch {
	case username != "ALICE":
		return UnknownUser
	case password != "secret":
		return WrongPassword
	}

	return OK
}

func newChecker(t *testing.T, cfg Config) (*Checker, *passwords) {
	t.Helper()

	p := &passwords{}
	cfg.Authenticate = p.authenticate

	if cfg.Delay == 0 {
		cfg.Delay = time.Millisecond
	}

	c, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return c, p
}

func TestNewNeedsAuthenticate(t *testing.T) {
	t.Parallel()

	if _, err := New(Config{}); err == nil {
		t.Error("a Checker with no Authenticate was made")
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()

	c, _ := newChecker(t, Config{})

	if !c.Check("ALICE", "10.0.0.1", "secret") || c.Check("ALICE", "10.0.0.1", "wrong") || c.Check("BOB", "10.0.0.1", "secret") {
		t.Error("the verdicts are wrong")
	}
}

func TestRefusedCounts(t *testing.T) {
	t.Parallel()

	// An account that may not log in counts against its pair, as VMS
	// counted a DISUSER account's logins (testdata/web180).
	c, err := New(Config{Delay: time.Millisecond, Authenticate: func(string, string) Result { return Refused }})
	if err != nil {
		t.Fatal(err)
	}

	for range DefaultLimit + 1 {
		c.Check("CAROL", "10.0.0.1", "secret")
	}

	if n := c.db.count(source{"10.0.0.1", "CAROL"}); n != DefaultLimit+1 {
		t.Errorf("%d failures counted, want %d", n, DefaultLimit+1)
	}

	if !c.db.refused("10.0.0.1", "CAROL") {
		t.Error("no evasion after the limit")
	}
}

func TestDelay(t *testing.T) {
	t.Parallel()

	c, _ := newChecker(t, Config{Delay: 200 * time.Millisecond})

	start := time.Now()

	if c.Check("ALICE", "10.0.0.1", "wrong") {
		t.Fatal("a wrong password passed")
	}

	if took := time.Since(start); took < 200*time.Millisecond {
		t.Errorf("a refusal came back in %v", took)
	}

	start = time.Now()

	if !c.Check("ALICE", "10.0.0.1", "secret") {
		t.Fatal("the right password failed")
	}

	if took := time.Since(start); took >= 200*time.Millisecond {
		t.Errorf("a good login waited %v", took)
	}
}

func TestOneCheckAtATime(t *testing.T) {
	t.Parallel()

	var running, most atomic.Int32

	c, err := New(Config{Authenticate: func(string, string) Result {
		n := running.Add(1)
		for {
			m := most.Load()
			if n <= m || most.CompareAndSwap(m, n) {
				break
			}
		}

		time.Sleep(20 * time.Millisecond)
		running.Add(-1)

		return OK
	}})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup

	for range 4 {
		wg.Go(func() { c.Check("ALICE", "10.0.0.1", "x") })
	}

	wg.Wait()

	if most.Load() != 1 {
		t.Errorf("%d checks ran at once, want 1", most.Load())
	}
}

// TestListenersCountTogether: the failures of two listeners sharing one
// Checker (here, two goroutines standing for SSH's and the web's) count
// toward one evasion, which then refuses the right password on either,
// without looking at it.
func TestListenersCountTogether(t *testing.T) {
	t.Parallel()

	c, p := newChecker(t, Config{Rules: Rules{Limit: 3}})

	for i := range 4 {
		done := make(chan struct{})

		go func() {
			defer close(done)

			c.Check("ALICE", "10.0.0.1", fmt.Sprintf("guess%d", i))
		}()

		<-done
	}

	before := p.checks.Load()

	if c.Check("ALICE", "10.0.0.1", "secret") {
		t.Fatal("logged in during evasion")
	}

	if p.checks.Load() != before {
		t.Error("the password was checked during evasion")
	}

	if !c.Check("ALICE", "10.0.0.2", "secret") {
		t.Error("another address was refused")
	}
}

// TestEvents: what Config.Event and Config.Alarm hear.
func TestEvents(t *testing.T) {
	t.Parallel()

	var (
		mu             sync.Mutex
		events, alarms []string
	)

	c, _ := newChecker(t, Config{
		Rules: Rules{Limit: 1},
		Event: func(text string) {
			mu.Lock()
			events = append(events, text)
			mu.Unlock()
		},
		Alarm: func(kind AlarmKind, username, address string) {
			mu.Lock()
			alarms = append(alarms, fmt.Sprintf("%d %s %s", kind, username, address))
			mu.Unlock()
		},
	})

	c.Check("ALICE", "10.0.0.1", "wrong")
	c.Check("ALICE", "10.0.0.1", "wrong")
	c.Check("ALICE", "10.0.0.1", "secret")
	c.Check("NOBODY", "10.0.0.3", "x")

	want := []string{
		"authentication failed for ALICE from 10.0.0.1",
		"authentication failed for ALICE from 10.0.0.1",
		"break-in evasion begins for ALICE from 10.0.0.1",
		"login refused for ALICE from 10.0.0.1: break-in evasion",
		"authentication failed for NOBODY from 10.0.0.3: no such user",
	}

	mu.Lock()
	defer mu.Unlock()

	if strings.Join(events, "\n") != strings.Join(want, "\n") {
		t.Errorf("events:\n%s\nwant:\n%s", strings.Join(events, "\n"), strings.Join(want, "\n"))
	}

	wantAlarms := fmt.Sprintf("%d ALICE 10.0.0.1|%d ALICE 10.0.0.1", AlarmEvasion, AlarmRefused)
	if got := strings.Join(alarms, "|"); got != wantAlarms {
		t.Errorf("alarms %q, want %q", got, wantAlarms)
	}
}

// TestLeaf: the package imports nothing of govax's (doc.go).
func TestLeaf(t *testing.T) {
	t.Parallel()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); strings.HasPrefix(p, "github.com/tucats/govax/") {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}

// TestRecords: the database as SHOW INTRUSION reads it. A suspect's
// failures expire LGI_BRK_TMO apart (the guide's 5-34); an intruder's
// expiration is its evasion's end, however long its failures had made
// it (the DCL Dictionary; testdata/fit184's I01). Delete forgets a
// source, ending its evasion.
func TestRecords(t *testing.T) {
	t.Parallel()

	db, clock := newTestDB(Rules{Limit: 2}, 0)
	start := clock.now()

	db.fail(source{"10.0.0.1", "ALICE"})
	clock.advance(time.Second)
	db.fail(source{"10.0.0.1", "ALICE"})

	for range 3 {
		db.fail(source{"10.0.0.9", ""})
	}

	got := map[source]Record{}
	for _, r := range db.records() {
		got[source{r.Address, r.Username}] = r
	}

	suspect, intruder := got[source{"10.0.0.1", "ALICE"}], got[source{"10.0.0.9", ""}]

	if len(got) != 2 || suspect.Failures != 2 || suspect.Intruder || !suspect.Expires.Equal(start.Add(600*time.Second)) {
		t.Errorf("the suspect %+v (of %d)", suspect, len(got))
	}

	// The third failure, at start+1s, began an evasion of LGI_HID_TIM
	// (the random number 0): its end is the record's expiration.
	if intruder.Failures != 3 || !intruder.Intruder || !intruder.Expires.Equal(start.Add(301*time.Second)) {
		t.Errorf("the intruder %+v", intruder)
	}

	if db.remove(source{"10.0.0.9", "ALICE"}) || !db.remove(source{"10.0.0.9", ""}) {
		t.Error("remove found the wrong sources")
	}

	if db.refused("10.0.0.9", "BOB") {
		t.Error("still refused after the record's deletion")
	}

	// The evasion's end forgets the intruder.
	for range 3 {
		db.fail(source{"10.0.0.9", ""})
	}

	clock.advance(302 * time.Second)

	if got := db.count(source{"10.0.0.9", ""}); got != 0 {
		t.Errorf("an intruder remembered past its evasion: %d", got)
	}
}

// TestCheckerRecords: the Checker's Records and Delete are the
// database's.
func TestCheckerRecords(t *testing.T) {
	t.Parallel()

	c, _ := newChecker(t, Config{})
	c.Check("ALICE", "10.0.0.1", "wrong")

	list := c.Records()
	if len(list) != 1 || list[0].Address != "10.0.0.1" || list[0].Username != "ALICE" || list[0].Failures != 1 {
		t.Fatalf("records %+v", list)
	}

	if !c.Delete("10.0.0.1", "ALICE") || len(c.Records()) != 0 || c.Delete("10.0.0.1", "ALICE") {
		t.Error("Delete")
	}
}
