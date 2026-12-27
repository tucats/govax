package multitest_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestHostReportConsoleOnly: with another session running the queue
// manager, ALICE's repeated SUBMITs are told to the console once, with
// the locked file (docs/planning/PHASE-207 - container locking.md,
// Decision 12). ALICE sees only VMS's message, and CAROL, a remote
// operator enabled for every class, sees nothing.
func TestHostReportConsoleOnly(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, operAccount(t)}})

	queues := filepath.Join(t.TempDir(), "qman.json")

	if err := jobqueue.Update(queues, func(d *jobqueue.Database) error {
		d.Manager.State = jobqueue.ManagerStarted

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	other, err := jobqueue.LockManager(queues)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = other.Close() }()

	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	login := func(name string) *multitest.Line {
		l, err := s.Login(name)
		if err != nil {
			t.Fatal(err)
		}

		return l
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, c := login("ALICE"), login("CAROL")

	c.Type("SET PROCESS/PRIVILEGE=OPER", "REPLY/ENABLE")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, c.Transcript())
	}

	for range 20 {
		a.Type("SUBMIT NOFILE.COM", "SHOW QUEUE/BATCH", "SUBMIT SYS$SYSTEM:NOFILE")
	}

	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	c.Type("LOGOUT")
	op.Type("START/QUEUE/MANAGER", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	for name, l := range map[string]*multitest.Line{"ALICE": a, "CAROL": c} {
		if text := l.Transcript(); strings.Contains(text, "HOSTLOCK") || strings.Contains(text, queues) {
			t.Errorf("%s sees the report:\n%s", name, text)
		}
	}

	if text := op.Transcript(); strings.Count(text, "HOSTLOCK") != 1 || !strings.Contains(strings.ReplaceAll(text, "\n", ""), queues+".manager") {
		t.Errorf("the console:\n%s", text)
	}

	if text := op.Transcript(); !strings.Contains(text, "QMANNOTSTARTED") {
		t.Errorf("the console's own command:\n%s", text)
	}
}
