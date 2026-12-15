package sshline_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// The multiuser program's milestone over SSH (docs/planning/PHASE-151 -
// multiuser close-out.md, subtask 3): the milestone that multitest's
// TestMilestone runs on virtual lines, with the same users, scripts, and
// checks (multitest's milestone.go), but each user an SSH client of the
// ssh package's own, connected to sshline's server on the loopback, its
// keys reaching its terminal from the client's goroutines as a real
// user's do. The operator is the console session, on a virtual line, as
// in every test of this package.

// scripted is an SSH user typing a script: each line is sent once the
// session shows a new prompt after the last one sent.
type scripted struct {
	c     *client
	lines []string

	// mark is how much the session had written when the last line was
	// sent: the next prompt is after it.
	mark int
}

// atNewPrompt reports whether the session waits at a prompt written
// since the last line was sent.
func (s *scripted) atNewPrompt() bool {
	text := s.c.text()

	return len(text) > s.mark && strings.HasSuffix(text, "$ ")
}

// type sends line, then Return.
func (s *scripted) typeLine(t *testing.T, line string) {
	t.Helper()

	s.mark = len(s.c.text())
	s.c.send(t, line+"\r")
}

// step sends the script's next line if the session is at a new prompt.
func (s *scripted) step(t *testing.T) {
	t.Helper()

	if len(s.lines) > 0 && s.atNewPrompt() {
		line := s.lines[0]
		s.lines = s.lines[1:]

		s.typeLine(t, line)
	}
}

func TestSSHMilestone(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// newSSHSystem adds ALICE and BOB, with their passwords.
	ss := newSSHSystem(t, multitest.Options{
		Homes:         true,
		ConsoleLogout: true,
		Accounts:      multitest.MilestoneAccounts[2:],
		Budget:        3 * time.Minute,
	}, sshline.Config{})

	ss.sys.SetUpMilestone()

	// The four log in one at a time, as the listener lets at most three
	// connections from one address wait for their logins.
	users := map[string]*scripted{}

	for _, name := range multitest.MilestoneUsers {
		users[name] = &scripted{c: ss.login(strings.ToLower(name)), lines: multitest.MilestoneScripts[name]}
	}

	c, d := users["CAROL"], users["DAVE"]
	engine := ss.sys.C.Engine

	// DAVE's SHOW TIME, while CAROL's image runs, then his LOGOUT.
	var typedAt, doneAt int

	showSent, logoutSent, spinRunning := false, false, false

	dave := func() {
		switch {
		case len(d.lines) > 0 || logoutSent || !d.atNewPrompt():
		case !showSent:
			if strings.Contains(c.c.text(), "SPIN STARTED") {
				typedAt = engine.InstructionCount()
				showSent = true

				d.typeLine(t, "SHOW TIME")
			}
		default:
			doneAt = engine.InstructionCount()
			spinRunning = !strings.Contains(c.c.text(), "SPIN DONE")
			logoutSent = true

			d.typeLine(t, "LOGOUT")
		}
	}

	// DAVE's connection ends with his logout.
	var daveEnded error

	daveGone := false

	// The operator acts once DAVE is gone and the others are done.
	op := ss.console
	op.TypeWhen(func() bool {
		if !daveGone {
			return false
		}

		for _, name := range []string{"ALICE", "BOB", "CAROL"} {
			u := users[name]
			if len(u.lines) > 0 || !strings.Contains(u.c.text(), multitest.MilestoneDone(name)) || !u.atNewPrompt() {
				return false
			}
		}

		return op.Terminal().ReadArmed()
	}, multitest.MilestoneOperator[0])
	op.Type(multitest.MilestoneOperator[1:]...)

	sys := ss.sys.C.RTL.System

	err := ss.sys.RunUntil(func() bool {
		for _, name := range multitest.MilestoneUsers {
			users[name].step(t)
		}

		dave()

		if logoutSent && !daveGone {
			select {
			case daveEnded = <-d.c.ended:
				daveGone = true
			default:
			}
		}

		return sys.ShutdownRequested()
	})
	if err != nil {
		dumpSSHMilestone(t, op.Transcript(), users)
		t.Fatal(err)
	}

	// The order of cmd/govax's shutdown: the listener, the logins, then
	// the sessions.
	if err := ss.srv.Close(); err != nil {
		t.Fatal(err)
	}

	sys.CloseLogins()

	if err := ss.sys.ShutDown(op); err != nil {
		t.Fatal(err)
	}

	if status := exitStatus(daveEnded); status != 0 {
		t.Errorf("DAVE's exit status %d (%v)", status, daveEnded)
	}

	for _, name := range []string{"ALICE", "BOB", "CAROL"} {
		select {
		case err := <-users[name].c.ended:
			if status := exitStatus(err); status != 0 {
				t.Errorf("%s's exit status %d (%v)", name, status, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s's connection is still open:\n%s", name, users[name].c.text())
		}
	}

	if os.Getenv("GOVAX_MILESTONE_DUMP") != "" {
		dumpSSHMilestone(t, op.Transcript(), users)
	}

	for name, u := range users {
		multitest.CheckMilestoneSession(t, name, u.c.text())
	}

	multitest.CheckMilestoneConsole(t, op.Transcript())
	ss.sys.CheckMilestoneSystem()

	// DAVE's command came back while CAROL's image still ran. Over SSH
	// the keys and the output cross the host's network and goroutines,
	// which take the host's time while the machine goes on running
	// CAROL's image, so the count is logged, not bounded: multitest's
	// TestMilestone bounds the scheduler's part.
	if !spinRunning {
		t.Errorf("CAROL's SPIN was done before DAVE's SHOW TIME came back")
	}

	t.Logf("DAVE's SHOW TIME came back in %d instructions", doneAt-typedAt)
}

// dumpSSHMilestone logs every session's transcript, for a run that
// failed.
func dumpSSHMilestone(t *testing.T, console string, users map[string]*scripted) {
	t.Helper()

	t.Logf("the console:\n%s", console)

	for _, name := range multitest.MilestoneUsers {
		t.Logf("%s:\n%s", name, users[name].c.text())
	}
}
