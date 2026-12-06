package multitest_test

import (
	"os"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestShowTranscript prints a session's transcript, for the author to
// look at by eye (the phase doc's hands-on checks): ALICE logs in at a
// terminal, her LOGIN.COM names the process, she runs SHOW USERS, SHOW
// PROCESS, and SHOW USERS/FULL, and logs out with LOGOUT/FULL. It runs
// only with MULTITEST_TRANSCRIPT set:
//
//	MULTITEST_TRANSCRIPT=1 go test ./internal/multitest -run TestShowTranscript -v
func TestShowTranscript(t *testing.T) {
	if os.Getenv("MULTITEST_TRANSCRIPT") == "" {
		t.Skip("set MULTITEST_TRANSCRIPT to print a session's transcript")
	}

	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.WriteFile("DUA1:[ALICE]LOGIN.COM",
		`$ SET PROCESS/NAME='F$EDIT(F$GETJPI("","USERNAME"),"TRIM")'_'F$GETJPI("","TERMINAL")'`)

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SHOW USERS", "SHOW PROCESS", "SHOW USERS/FULL", "LOGOUT/FULL")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	t.Logf("ALICE's terminal, TTA0:\n%s", a.Transcript())
}
