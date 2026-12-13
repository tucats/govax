package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestRun174Outlives: a detached process a user makes with RUN/DETACHED
// outlives the user's logout, where a RUN subprocess is deleted with the
// job (docs/planning/PHASE-174 - RUN process.md, subtask 5; VMS 7.1's
// TOUT ticked on after TESTER's batch job ended, and TSUB didn't,
// testdata/run174's T08). The detached process is the user's still, and
// SHOW SYSTEM lists it with no S.
func TestRun174Outlives(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}, System: true, SystemVolume: true})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("RUN/DETACHED/DELAY=1:00:00/PROCESS_NAME=ALICE_DET SYS$SYSTEM:TYPE")
	a.Type("RUN/DELAY=1:00:00/PROCESS_NAME=ALICE_SUB SYS$SYSTEM:TYPE")
	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if got := a.Transcript(); strings.Count(got, "%RUN-S-PROC_ID, identification of created process is ") != 2 {
		t.Errorf("ALICE's session:\n%s", got)
	}

	var names []string

	for _, env := range s.C.RTL.Processes() {
		if !env.Deleted {
			names = append(names, env.Process.Name+"/"+env.Process.Username)
		}
	}

	if len(names) != 2 || !strings.Contains(strings.Join(names, " "), "ALICE_DET/ALICE") {
		t.Errorf("processes after the logout: %v, want process 1 and ALICE_DET", names)
	}

	show := s.Dispatch("SHOW SYSTEM")

	var line string

	for _, l := range strings.Split(show, "\n") {
		if strings.Contains(l, "ALICE_DET") {
			line = l
		}
	}

	if line == "" || strings.HasSuffix(line, " S") || strings.Contains(show, "ALICE_SUB") {
		t.Errorf("SHOW SYSTEM:\n%s", show)
	}

	if n := s.C.DetachedProcesses(); n != 1 {
		t.Errorf("DetachedProcesses: %d, want 1", n)
	}
}
