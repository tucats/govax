package multitest_test

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestHostJobOutputToOwner: a SPAWN/HOST/NOWAIT program's output appears
// at its owner's next command, on its owner's terminal, and nowhere else
// (docs/planning/PHASE-146 - commands in Go.md, Decision 9): not at
// another user's commands, and not on the system loop's output.
func TestHostJobOutputToOwner(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(`SPAWN/HOST/NOWAIT sh -c "echo FROM THE HOST"`)

	// ALICE types her next command once the program has ended, so that
	// its output is there to be shown; the operator types his next one
	// after hers is done, so that hers is the first DCL to look.
	a.Type("SHOW DEFAULT")
	a.TypeWhen(func() bool { return !s.C.HostJobsRunning() }, `WRITE SYS$OUTPUT "ALICE GOES ON"`)
	a.Type("LOGOUT")

	op.TypeWhen(func() bool { return strings.Contains(a.Transcript(), "\nALICE GOES ON\n") }, "SHOW DEFAULT")
	op.Type(`WRITE SYS$OUTPUT "OPERATOR GOES ON"`, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), a.Transcript())
	}

	if got := a.Transcript(); strings.Contains(got, "FROM THE HOST") {
		t.Errorf("ALICE was shown the operator's program's output:\n%s", got)
	}

	if got := op.Transcript(); !strings.Contains(got, "\nFROM THE HOST\n") {
		t.Errorf("the operator wasn't shown the program's output:\n%s", got)
	}
}

// TestHostJobKilledWithOwner: a SPAWN/HOST/NOWAIT program still running
// when its owner's process ends is killed (Decision 9), as a process's
// subprocesses end with it.
func TestHostJobKilledWithOwner(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	pidFile := filepath.Join(t.TempDir(), "pid")

	s := multitest.New(t, multitest.Options{System: true})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	// The shell writes its process id, then becomes a long sleep with it.
	op.Type(`SPAWN/HOST/NOWAIT sh -c "echo $$ > ` + pidFile + `; exec sleep 60"`)
	op.TypeWhen(func() bool {
		text, err := os.ReadFile(pidFile)

		return err == nil && strings.HasSuffix(string(text), "\n")
	}, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	text, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the program didn't start: %v\n%s", err, op.Transcript())
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil {
		t.Fatal(err)
	}

	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		_ = syscall.Kill(pid, syscall.SIGKILL)

		t.Errorf("the program, process %d, outlived its owner (%v)", pid, err)
	}

	if s.C.HostJobsRunning() {
		t.Error("a host job is still listed")
	}
}
