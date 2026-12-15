package multitest_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The multiuser program's milestone, on virtual lines
// (docs/planning/PHASE-151 - multiuser close-out.md, subtask 2; the
// users, their scripts, and the checks are milestone.go's, which
// internal/sshline's TestSSHMilestone shares). Four users log in at once,
// as different accounts: each compiles, links, and runs a program; ALICE
// and BOB exchange messages through two mailboxes; all four append to
// one shared file under record locks; CAROL runs a CPU-bound image while
// DAVE types a command, which comes back before her quantum ends; DAVE
// mounts a private volume, which is gone when he logs out; and the
// operator, at the console, broadcasts a message, lists the users, and
// shuts the system down. Each session's output, the shared file, and the
// scratch volume's structure are checked.

// milestoneQuantum is the scheduler's quantum, in instructions, that
// multitest.New sets (vax.process.quantum).
const milestoneQuantum = 100_000

func TestMilestone(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{
		System:        true,
		ConsoleLogout: true,
		Homes:         true,
		Accounts:      multitest.MilestoneAccounts,
		Budget:        90 * time.Second,
	})

	s.SetUpMilestone()

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	lines := map[string]*multitest.Line{}

	for _, name := range multitest.MilestoneUsers {
		l, err := s.Login(name)
		if err != nil {
			t.Fatal(err)
		}

		l.Type(multitest.MilestoneScripts[name]...)
		lines[name] = l
	}

	c, d := lines["CAROL"], lines["DAVE"]

	// DAVE types SHOW TIME while CAROL's image runs, and the
	// instructions run from then until his next prompt are counted.
	// GOVAX_MILESTONE_DUMP set in the environment logs every transcript.
	var typedAt, doneAt int

	spinRunning := false
	engine := s.C.Engine

	d.TypeWhen(func() bool {
		if !d.Terminal().ReadArmed() || !strings.Contains(c.Transcript(), "SPIN STARTED") {
			return false
		}

		typedAt = engine.InstructionCount()

		return true
	}, "SHOW TIME")

	d.TypeWhen(func() bool {
		text := d.Transcript()

		i := strings.LastIndex(text, "$ SHOW TIME\n")
		if i < 0 || !d.Terminal().ReadArmed() || !strings.HasSuffix(text[i:], "\n$ ") {
			return false
		}

		doneAt = engine.InstructionCount()
		spinRunning = !strings.Contains(c.Transcript(), "SPIN DONE")

		return true
	}, "LOGOUT")

	// The operator acts once DAVE has logged out and the others are done.
	op.TypeWhen(func() bool {
		if !d.Env.Deleted {
			return false
		}

		for _, name := range []string{"ALICE", "BOB", "CAROL"} {
			l := lines[name]
			if !strings.Contains(l.Transcript(), multitest.MilestoneDone(name)) || !l.Terminal().ReadArmed() {
				return false
			}
		}

		return op.Terminal().ReadArmed()
	}, multitest.MilestoneOperator[0])
	op.Type(multitest.MilestoneOperator[1:]...)

	if err := s.Run(); err != nil {
		dumpMilestone(t, op, lines)
		t.Fatal(err)
	}

	if !s.C.RTL.System.ShutdownRequested() {
		dumpMilestone(t, op, lines)
		t.Fatal("no shutdown was asked for")
	}

	if err := s.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	if os.Getenv("GOVAX_MILESTONE_DUMP") != "" {
		dumpMilestone(t, op, lines)
	}

	for name, l := range lines {
		multitest.CheckMilestoneSession(t, name, l.Transcript())

		if !l.Env.Deleted || !l.Terminal().HungUp() {
			t.Errorf("%s: deleted %v, line hung up %v", name, l.Env.Deleted, l.Terminal().HungUp())
		}
	}

	multitest.CheckMilestoneConsole(t, op.Transcript())
	s.CheckMilestoneSystem()

	// DAVE's command came back promptly: his terminal read's boost let
	// him preempt CAROL's image, which was still running, and his DCL
	// went straight on to read his next command, all before her quantum
	// ended (D.3). The count is good to one burst of the system loop.
	if !spinRunning {
		t.Errorf("CAROL's SPIN was done before DAVE's SHOW TIME came back")
	}

	t.Logf("DAVE's SHOW TIME came back in %d instructions", doneAt-typedAt)

	if n := doneAt - typedAt; n >= milestoneQuantum {
		t.Errorf("DAVE's SHOW TIME took %d instructions to come back, a quantum (%d) or more", n, milestoneQuantum)
	}
}

// dumpMilestone logs every session's transcript, for a run that failed.
func dumpMilestone(t *testing.T, op *multitest.Line, lines map[string]*multitest.Line) {
	t.Helper()

	t.Logf("the console:\n%s", op.Transcript())

	for _, name := range multitest.MilestoneUsers {
		t.Logf("%s:\n%s", name, lines[name].Transcript())
	}
}
