package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestExitAtLevelZero: EXIT at command level 0 of an interactive process
// has no effect but $STATUS (the DCL Dictionary, EXIT): neither a
// session nor a subprocess spawned at its terminal ends, and only LOGOUT
// ends each.
func TestExitAtLevelZero(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	owner := `WRITE SYS$OUTPUT "OWNER=<", F$GETJPI("","OWNER"), ">"`

	a.Type(
		"EXIT",
		`WRITE SYS$OUTPUT "SESSION STILL HERE"`,
		"SPAWN",
		"EXIT",
		owner,
		"LOGOUT",
		owner,
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	if !strings.Contains(got, "$ EXIT\n$ WRITE SYS$OUTPUT \"SESSION STILL HERE\"\nSESSION STILL HERE\n") {
		t.Errorf("EXIT at level 0 ended the session:\n%s", got)
	}

	// The subprocess has an owner, the session; after its LOGOUT the
	// session, which has none, reads the next line.
	sub := strings.Index(got, "OWNER=<0")
	back := strings.Index(got, "OWNER=<>")

	if sub < 0 || back < sub {
		t.Errorf("EXIT at level 0 ended the spawned subprocess, or LOGOUT didn't:\n%s", got)
	}

	if !a.Env.Deleted {
		t.Error("the session's LOGOUT didn't end it")
	}
}
