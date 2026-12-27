package multitest_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestLockSecurity207: a remote user, whatever their privileges and with
// every operator class enabled, learns that a container is in use and that
// the queue manager can't run, and nothing of the host: no path, no process,
// no profile, at the terminal or in OPERATOR.LOG. The system's console log
// gets all of it, once however often they ask (docs/planning/PHASE-207 -
// container locking.md, Decisions 11 to 14; docs/SECURITY.md, Survey 5).
func TestLockSecurity207(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	records := t.TempDir()
	hostlock.SetProcess(hostlock.Process{Directory: records, Profile: "secretprofile", Command: "console"})

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := secDir(t)
	s.C.HostRoot = dir

	writeList(t, dir, `{"Data": "one.dsk"}`)

	sys := s.C.RTL.System
	sys.HostReports = &hostdiag.Reporter{}

	var console []string

	sys.ConsoleLog = func(line string) { console = append(console, line) }

	queues := filepath.Join(dir, "qman.json")
	s.C.QueueFile = queues
	sys.SetQueueFile(queues)

	manager := jobqueue.ManagerPath(queues)
	if err := os.WriteFile(manager, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{filepath.Join(dir, "one.dsk"), manager} {
		lock, err := hostlock.TryLock(path)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = lock.Close() }()
	}

	carol := secLogin(t, s, "CAROL", "OPER")
	carol.Type("REPLY/ENABLE")

	remote := secLogin(t, s, "SYSTEM", "ALL")
	remote.Type("DEFINE/SYSTEM/EXECUTIVE_MODE SYS$MANAGER DUA1:[000000]", "REPLY/LOG", "REPLY/ENABLE")

	for range 5 {
		carol.Type(sysman("DUA2", "DATA"))
		remote.Type("START/QUEUE/MANAGER")
	}

	remote.Type(`REQUEST "for the log"`, "TYPE SYS$MANAGER:OPERATOR.LOG")
	secRun(t, s, carol, remote)

	if n := strings.Count(carol.Transcript(), "-SYSMAN-E-BUSY"); n != 5 {
		t.Errorf("%d refusals, want 5:\n%s", n, carol.Transcript())
	}

	if n := strings.Count(remote.Transcript(), "QMANNOTSTARTED"); n < 5 {
		t.Errorf("%d queue manager refusals, want 5:\n%s", n, remote.Transcript())
	}

	// The operator log is really there, with what operators are told.
	if log := after(remote.Transcript(), "TYPE SYS$MANAGER:OPERATOR.LOG"); !strings.Contains(log, "for the log") {
		t.Errorf("the operator log:\n%s", log)
	}

	for _, l := range []*multitest.Line{carol, remote} {
		for _, secret := range []string{dir, "HOSTLOCK", "HOLDER", "held by", "secretprofile", strconv.Itoa(os.Getpid())} {
			if strings.Contains(l.Transcript(), secret) {
				t.Errorf("a remote user was shown %q:\n%s", secret, l.Transcript())
			}
		}
	}

	told := strings.Join(console, "\n")
	for _, want := range []string{filepath.Join(dir, "one.dsk"), manager, "-GOVAX-I-HOLDER, held by"} {
		if !strings.Contains(told, want) {
			t.Errorf("the console's log lacks %q:\n%s", want, told)
		}
	}

	if n := strings.Count(told, "%GOVAX-I-HOSTLOCK"); n != 2 {
		t.Errorf("%d reports of two locks:\n%s", n, told)
	}
}
