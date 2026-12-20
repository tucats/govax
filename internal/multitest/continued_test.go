package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestContinuedPrompt: a command line continued with a hyphen is read
// at "_$ ", written without the NUL DCL's "$ " has, at a user's terminal
// as at the console (VMS 7.1: testdata/bck196's E01, which
// TestBCK196Oracle holds at the console; docs/planning/PHASE-196 - save
// sets from elsewhere.md, subtask 9).
func TestContinuedPrompt(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type(`WRITE SYS$OUTPUT -`, `"joined"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	raw := a.RawOutput()
	if !strings.Contains(raw, "\r_$ ") || strings.Contains(raw, "\x00_$ ") {
		t.Errorf("the continued line's prompt: %q", raw)
	}

	if !strings.Contains(a.Transcript(), "joined\n") {
		t.Errorf("the continued command:\n%s", a.Transcript())
	}
}
