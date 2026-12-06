package multitest_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSystemMode runs every other test of the package again with the
// system loop (multitest.Options.System), process 1 parked, as a
// multiuser govax steps the machine (docs/planning/PHASE-145 - the system
// loop.md, Decision 9): Phase 144's tests hold in both modes. The run is
// this test binary again, with SystemModeVariable set.
func TestSystemMode(t *testing.T) {
	if testproc.InChild() || os.Getenv(multitest.SystemModeVariable) != "" {
		t.Skip("the run in system mode is made from the top-level test process")
	}

	t.Parallel()

	args := []string{"-test.run=^Test", "-test.skip=^TestSystemMode$", "-test.count=1"}

	if deadline, ok := t.Deadline(); ok {
		if left := time.Until(deadline) - 5*time.Second; left > 0 {
			args = append(args, "-test.timeout="+left.String())
		}
	}

	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), multitest.SystemModeVariable+"=1")

	var out bytes.Buffer

	cmd.Stdout = &out
	cmd.Stderr = &out

	if err := cmd.Run(); err != nil || !strings.Contains(out.String(), "PASS") {
		t.Fatalf("in system mode (%v):\n%s", err, out.String())
	}
}

// TestSystemModeLoop: in system mode, process 1 is JOB_CONTROL, a
// detached process with no terminal (JPI$_MODE OTHER), parked in HIB
// while the loop runs, as SHOW SYSTEM shows it; it has the CPU back
// afterward.
func TestSystemModeLoop(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	world, _ := corevms.PrivilegeMask("WORLD")
	oper := corevms.UserAccount{Name: "ALICE", UIC: alice.UIC, Privileges: world}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{oper}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	pid := fmt.Sprintf("%08X", s.C.ProcessOne().Process.PID)
	l.Type("SET PROCESS/PRIVILEGES=WORLD",
		`WRITE SYS$OUTPUT F$GETJPI("`+pid+`","STATE")`,
		`WRITE SYS$OUTPUT "<"+F$GETJPI("`+pid+`","PRCNAM")+"|"+F$GETJPI("`+pid+`","MODE")+"|"+F$GETJPI("`+pid+`","TERMINAL")+">"`,
		"SHOW SYSTEM",
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}

	got := l.Transcript()

	if !strings.Contains(got, "\nHIB\n") {
		t.Errorf("process 1's state while the loop ran isn't HIB:\n%s", got)
	}

	if !strings.Contains(got, "\n<JOB_CONTROL|OTHER|>\n") {
		t.Errorf("process 1 isn't JOB_CONTROL, detached, with no terminal:\n%s", got)
	}

	if !regexp.MustCompile(`(?m)^` + pid + ` JOB_CONTROL +HIB `).MatchString(got) {
		t.Errorf("SHOW SYSTEM has no line for JOB_CONTROL in HIB:\n%s", got)
	}

	if s.C.RunningProcess() != s.C.ProcessOne() {
		t.Error("process 1 doesn't have the CPU back after the loop")
	}
}
