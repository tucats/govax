package corevms

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/jobqueue"
)

// TestHostReport: a queue manager that can't run for a lock is told to the
// console once however often a user asks, whatever OPCOM classes the
// console has enabled, and isn't an OPCOM message; with no one logged in
// there it goes to the idle console, and with no console to its log.
func TestHostReport(t *testing.T) {
	env, out, _, _, _ := operatorFixture(t)
	sys := env.System
	env.Operator.console = 0 // no class: OPCOM would show nothing

	path := filepath.Join(t.TempDir(), "qman.json")

	other, err := jobqueue.LockManager(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = other.Close() }()

	refuse := func() {
		t.Helper()
		sys.SetQueueManager(NewQueueManager(path))

		for range 50 {
			if st, err := sys.startHere(); st != jbcQmanNotStarted || err != nil {
				t.Fatalf("startHere: %#x, %v", st, err)
			}
		}

		sys.serviceLogins()
	}

	check := func(where, got string) {
		t.Helper()

		if strings.Count(got, "%GOVAX-I-HOSTLOCK") != 1 || !strings.Contains(got, path+".manager") || strings.Contains(got, "OPCOM") {
			t.Errorf("%s: %q", where, got)
		}
	}

	refuse()

	if out.Len() != 0 {
		t.Errorf("with no reporter: %q", out.String())
	}

	sys.HostReports = &hostdiag.Reporter{}
	refuse()
	check("at a console session", out.String())

	delete(sys.terminals, terminalName(sys.ConsoleDevice()))
	env.Process.Job.controller = true

	idle := &strings.Builder{}
	sys.SetIdleConsole(idle)

	sys.HostReports = &hostdiag.Reporter{}
	refuse()
	check("at the idle console", idle.String())

	var logged []string

	sys.SetIdleConsole(nil)
	sys.ConsoleLog = func(text string) { logged = append(logged, text) }
	sys.HostReports = &hostdiag.Reporter{}
	refuse()
	check("with no console", strings.Join(logged, "\n"))

	// Obtained, and lost again to another session: news again.
	_ = other.Close()
	logged = nil

	if _, err := sys.startHere(); err != nil || !sys.queues.Running() {
		t.Fatalf("the lock isn't obtained: %v", err)
	}

	sys.queues.Close()

	if other, err = jobqueue.LockManager(path); err != nil {
		t.Fatal(err)
	}

	if _, err := sys.startHere(); err != nil {
		t.Fatal(err)
	}

	sys.serviceLogins()
	check("after it was obtained", strings.Join(logged, "\n"))

	if hostlock.Holders(path) != nil {
		t.Error("a test's locks have records")
	}
}
