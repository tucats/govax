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
