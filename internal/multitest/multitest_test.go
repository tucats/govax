package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestTwoLines logs two users in at once, each at a terminal of their
// own, and runs a script at each: each terminal shows its own user's
// commands and their output, and nothing of the other's.
func TestTwoLines(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{
		{Name: "ALICE", UIC: 0o200<<16 | 0o1},
		{Name: "BOB", UIC: 0o200<<16 | 0o2},
	}})

	alice, err := s.Login("TTA1", "ALICE")
	if err != nil {
		t.Fatal(err)
	}

	bob, err := s.Login("TTA2", "BOB")
	if err != nil {
		t.Fatal(err)
	}

	alice.Type(`WRITE SYS$OUTPUT "ALICE IS ", F$GETJPI("","USERNAME")`, `WRITE SYS$OUTPUT F$GETJPI("","TERMINAL")`, "LOGOUT")
	bob.Type(`WRITE SYS$OUTPUT "BOB IS ", F$GETJPI("","USERNAME")`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\nALICE:\n%s\nBOB:\n%s", err, alice.Transcript(), bob.Transcript())
	}

	a, b := alice.Transcript(), bob.Transcript()
	t.Logf("ALICE:\n%s\nBOB:\n%s", a, b)

	for _, want := range []string{"ALICE IS ALICE", "TTA1:", "ALICE", "logged out at"} {
		if !strings.Contains(a, want) {
			t.Errorf("ALICE's terminal lacks %q", want)
		}
	}

	if !strings.Contains(b, "BOB IS BOB") || strings.Contains(b, "ALICE") {
		t.Errorf("BOB's terminal is wrong:\n%s", b)
	}

	if n := len(s.C.RTL.Processes()); n != 1 {
		t.Errorf("%d processes are left, want process 1 alone", n)
	}
}

// TestScriptLeft is Run's report of a script its terminal no longer
// reads: lines typed after LOGOUT are left, and named.
func TestScriptLeft(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{{Name: "ALICE", UIC: 0o200<<16 | 0o1}}})

	alice, err := s.Login("TTA1", "ALICE")
	if err != nil {
		t.Fatal(err)
	}

	alice.Type("LOGOUT", "SHOW TIME")

	err = s.Run()
	if err == nil || !strings.Contains(err.Error(), `TTA1 "SHOW TIME"`) {
		t.Fatalf("Run: %v, want SHOW TIME left", err)
	}
}

// TestLoginRefused is Login's refusal of an account it can't log in.
func TestLoginRefused(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{})

	if _, err := s.Login("TTA1", "NOBODY"); err == nil {
		t.Fatal("NOBODY logged in")
	}
}
