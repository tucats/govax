package multitest_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The idle timeout (docs/planning/PHASE-147 - SSH.md, Decision 8): a
// session left at its prompt is closed, one running a long command is
// not, and the console never is.

func TestIdleTimeout(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})

	console, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	s.C.RTL.System.SetIdleLimit(400 * time.Millisecond)

	// ALICE runs a command longer than the limit: a wait, with no read
	// at her terminal. BOB leaves his prompt alone.
	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("WAIT 00:00:01", "WRITE SYS$OUTPUT \"done\"")

	start := time.Now()

	if err := s.RunUntil(func() bool { return b.Env.Deleted && strings.Contains(a.Transcript(), "done") }); err != nil {
		t.Fatalf("%v\nALICE:\n%s\nBOB:\n%s", err, a.Transcript(), b.Transcript())
	}

	if took := time.Since(start); took < 400*time.Millisecond {
		t.Errorf("BOB was closed after %v", took)
	}

	if !strings.Contains(b.Transcript(), "%GOVAX-W-IDLE, no input for 0 seconds") {
		t.Errorf("BOB's terminal:\n%s", b.Transcript())
	}

	if strings.Contains(a.Transcript(), "GOVAX-W-IDLE") || a.Env.Deleted {
		t.Errorf("ALICE was closed during her command:\n%s", a.Transcript())
	}

	// Now at her prompt, ALICE is closed too; the console never is.
	if err := s.RunUntil(func() bool { return a.Env.Deleted }); err != nil {
		t.Fatalf("%v\nALICE:\n%s", err, a.Transcript())
	}

	if console.Env.Deleted || strings.Contains(console.Transcript(), "GOVAX-W-IDLE") {
		t.Errorf("the console was closed:\n%s", console.Transcript())
	}

	// A hang-up: no LOGOUT report.
	if strings.Contains(b.Transcript(), "logged out") {
		t.Errorf("BOB's closed session wrote a logout report:\n%s", b.Transcript())
	}
}

func TestIdleKeysKeepSession(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	if _, err := s.LoginConsole("SYSTEM"); err != nil {
		t.Fatal(err)
	}

	s.C.RTL.System.SetIdleLimit(400 * time.Millisecond)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// Keys typed every 200 ms, none ending the line, keep the session.
	start := time.Now()
	last := time.Now()
	typed := 0

	if err := s.RunUntil(func() bool {
		if time.Since(last) >= 200*time.Millisecond {
			a.Feed("X")
			typed++
			last = time.Now()
		}

		return time.Since(start) > 1200*time.Millisecond || a.Env.Deleted
	}); err != nil {
		t.Fatal(err)
	}

	if a.Env.Deleted || typed < 4 {
		t.Errorf("typing ALICE was closed (%d keys):\n%s", typed, a.Transcript())
	}
}

// idleWarn is the start of the warning that comes before the idle timeout.
const idleWarn = "%GOVAX-W-IDLEWARN, idle session closes in"

// TestIdleWarning: an idle session is warned once before it is closed,
// its half-typed line kept; a key after the warning keeps the session,
// and the next idle time has a warning of its own.
func TestIdleWarning(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	console, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// A limit of 4 seconds warns after 2.
	s.C.RTL.System.SetIdleLimit(4 * time.Second)

	warnings := func() int { return strings.Count(a.Transcript(), idleWarn) }

	a.Feed("WRITE SYS$OUTPUT \"ke")

	if err := s.RunUntil(func() bool { return warnings() == 1 || a.Env.Deleted }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if a.Env.Deleted {
		t.Fatalf("ALICE was closed with no warning:\n%s", a.Transcript())
	}

	// The line being typed is written again after the warning, and the
	// rest of it, typed now, ends it.
	_, after, _ := strings.Cut(a.Transcript(), idleWarn)
	if !strings.Contains(after, "WRITE SYS$OUTPUT \"ke") {
		t.Errorf("the line being typed wasn't written again:\n%s", a.Transcript())
	}

	a.Type("pt\"")

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "\nkept") || a.Env.Deleted }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if a.Env.Deleted {
		t.Fatalf("ALICE was closed though she typed:\n%s", a.Transcript())
	}

	// Left alone now, she is warned again, once, and closed.
	if err := s.RunUntil(func() bool { return a.Env.Deleted }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	if n := warnings(); n != 2 {
		t.Errorf("%d warnings, want 2:\n%s", n, a.Transcript())
	}

	if warned, closed := strings.LastIndex(a.Transcript(), idleWarn), strings.Index(a.Transcript(), "%GOVAX-W-IDLE,"); closed < warned {
		t.Errorf("closed before the warning:\n%s", a.Transcript())
	}

	if strings.Contains(console.Transcript(), idleWarn) {
		t.Errorf("the console was warned:\n%s", console.Transcript())
	}
}

// TestIdleWarningRefused: a terminal that refuses the broadcast gets no
// warning, and is closed all the same.
func TestIdleWarningRefused(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})

	if _, err := s.LoginConsole("SYSTEM"); err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SET BROADCAST=NOURGENT", "WRITE SYS$OUTPUT \"set\"")
	b.Type("SET TERMINAL/NOBROADCAST", "WRITE SYS$OUTPUT \"set\"")

	if err := s.RunUntil(func() bool {
		return strings.Contains(a.Transcript(), "\nset") && strings.Contains(b.Transcript(), "\nset")
	}); err != nil {
		t.Fatalf("%v\nALICE:\n%s\nBOB:\n%s", err, a.Transcript(), b.Transcript())
	}

	s.C.RTL.System.SetIdleLimit(time.Second)

	if err := s.RunUntil(func() bool { return a.Env.Deleted && b.Env.Deleted }); err != nil {
		t.Fatalf("%v\nALICE:\n%s\nBOB:\n%s", err, a.Transcript(), b.Transcript())
	}

	for name, text := range map[string]string{"ALICE": a.Transcript(), "BOB": b.Transcript()} {
		if strings.Contains(text, idleWarn) || !strings.Contains(text, "%GOVAX-W-IDLE,") {
			t.Errorf("%s:\n%s", name, text)
		}
	}
}
