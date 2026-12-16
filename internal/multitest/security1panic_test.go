package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSecurity1CommandPanic: in a multiuser system a Go panic in one of
// DCL's commands ends that command alone (docs/SECURITY.md, finding
// S1-7). The user sees %GOVAX-F-CMDPANIC naming the verb and goes on at
// the prompt, a procedure that ran the command is ended as a failed
// command ends it, the operator is told which process failed and where,
// and every other session goes on. Without the guard the panic would end
// govax, and the test with it.
func TestSecurity1CommandPanic(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	// SHOW QUOTA stands for a command with a bug that input can reach.
	s.C.Grammar.Bind("SHOW_QUOTA", func(*dcl.Result) error {
		panic("index out of range [7] with length 3\x1b[2J")
	})

	s.WriteFile("DUA1:[ALICE]FAILS.COM", "$ WRITE SYS$OUTPUT \"BEFORE\"", "$ SHOW QUOTA", "$ WRITE SYS$OUTPUT \"AFTER\"")

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("SHOW QUOTA", "SHOW SYMBOL $STATUS", "@FAILS", "SHOW TIME", "LOGOUT")
	op.Type("WAIT 0:00:01", "SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got := remote.Transcript()

	if out := security1Output(got, "SHOW QUOTA"); !strings.Contains(out, "%GOVAX-F-CMDPANIC, internal error in the command SHOW, which was ended") {
		t.Errorf("SHOW QUOTA gave:\n%s", out)
	}

	if out := security1Output(got, "SHOW SYMBOL $STATUS"); !strings.Contains(out, "%X") || strings.Contains(out, "%X00000001") {
		t.Errorf("$STATUS after the panic:\n%s", out)
	}

	if out := security1Output(got, "@FAILS"); !strings.Contains(out, "BEFORE") || !strings.Contains(out, "CMDPANIC") || strings.Contains(out, "AFTER") {
		t.Errorf("the procedure wasn't ended at the failing command:\n%s", out)
	}

	if !strings.Contains(got, "$ SHOW TIME\n  ") {
		t.Errorf("ALICE's session didn't go on:\n%s", got)
	}

	ops := op.Transcript()
	if !strings.Contains(ops, "$ SHOW TIME\n  ") {
		t.Errorf("the operator's session didn't go on:\n%s", ops)
	}

	for _, want := range []string{"OPCOM", "CMDPANIC", "user ALICE: index out of range [7] with lengt", "-GOVAX-I-REASON, at "} {
		if !strings.Contains(ops, want) {
			t.Errorf("the operator wasn't told %q:\n%s", want, ops)
		}
	}

	if strings.Contains(ops, "\x1b[2J") {
		t.Error("the panic's text reached the operator's terminal unfiltered")
	}
}

// TestSecurity1CommandPanicBatch: the same in a batch job, whose login
// procedure and job file each run the failing command. Each is ended
// there as a failing command ends it, the job runs to its end, and the
// system goes on.
func TestSecurity1CommandPanicBatch(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	s.C.Grammar.Bind("SHOW_QUOTA", func(*dcl.Result) error {
		panic("a bug in SHOW QUOTA")
	})

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	s.WriteFile("DUA1:[ALICE]LOGIN.COM", "$ WRITE SYS$OUTPUT \"LOGIN BEFORE\"", "$ SHOW QUOTA", "$ WRITE SYS$OUTPUT \"LOGIN AFTER\"")
	s.WriteFile("DUA1:[ALICE]FAILS.COM", "$ WRITE SYS$OUTPUT \"JOB BEFORE\"", "$ SET NOON", "$ SHOW QUOTA", "$ WRITE SYS$OUTPUT \"JOB AFTER\"")

	for _, cmd := range []string{
		"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START S17_Q",
		"SUBMIT/QUEUE=S17_Q/NOPRINTER/USER=ALICE/LOG=DUA1:[ALICE]FAILS.LOG DUA1:[ALICE]FAILS.COM",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	if err := s.RunUntil(func() bool { return s.C.RTL.System.ExecutingJobs() == 0 }); err != nil {
		t.Fatal(err)
	}

	log := s.Dispatch("TYPE DUA1:[ALICE]FAILS.LOG")

	// LOGIN.COM is ended at the failure (ON ERROR's EXIT), the job
	// file, with SET NOON, goes on past it.
	for _, want := range []string{"LOGIN BEFORE", "%GOVAX-F-CMDPANIC, internal error in the command SHOW", "JOB BEFORE", "JOB AFTER"} {
		if !strings.Contains(log, want) {
			t.Errorf("the job's log hasn't %q:\n%s", want, log)
		}
	}

	if strings.Contains(log, "LOGIN AFTER") {
		t.Errorf("LOGIN.COM went on past the failure:\n%s", log)
	}

	if out := s.Dispatch("SHOW TIME"); !strings.Contains(out, "-") {
		t.Errorf("the system didn't go on: %q", out)
	}
}
