package sshline_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// The integration cases of docs/planning/PHASE-147 - SSH.md, Decision 12:
// real SSH clients, over the loopback, logged in to a whole system. Each
// runs in a process of its own (the system's settings are the
// process's); `go test -race` runs them under the race detector.

// ended is a RunUntil condition: c's session has ended, its error (nil
// for exit status 0) kept in *got.
func (c *client) endedWith(got *error) func() bool {
	done := false

	return func() bool {
		if done {
			return true
		}

		select {
		case *got = <-c.ended:
			done = true
		default:
		}

		return done
	}
}

// exitStatus is the exit status a session's end reports: 0 for nil, -1
// for an end that gave none.
func exitStatus(err error) int {
	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return exit.ExitStatus()
	}

	if err != nil {
		return -1
	}

	return 0
}

// sessions is how many sessions there are but the console's.
func (ss *sshSystem) sessions() int {
	return ss.sys.C.RTL.System.SessionsLeft(ss.console.Env)
}

func TestSSHWrongPassword(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	// The check needs no machine: the client is refused before any
	// session, and no login is posted.
	if c, err := ss.dial("alice", "not the password", false); err == nil {
		t.Fatalf("a wrong password logged in:\n%s", c.text())
	} else if !strings.Contains(err.Error(), "unable to authenticate") {
		t.Errorf("the refusal: %v", err)
	}

	if c, err := ss.dial("nobody", password, false); err == nil {
		t.Fatalf("an unknown user logged in:\n%s", c.text())
	} else if !strings.Contains(err.Error(), "unable to authenticate") {
		t.Errorf("an unknown user's refusal: %v", err)
	}

	if n := ss.sessions(); n != 0 {
		t.Errorf("%d sessions after the refusals", n)
	}

	// The right password still logs in.
	ss.login("alice")
}

func TestSSHSystemFull(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// One unit: the console's session is not counted.
	ss := newSSHSystem(t, multitest.Options{Limit: 1}, sshline.Config{})

	ss.login("alice")

	ch := ss.dialing("bob", password, false)

	var (
		d     dialed
		got   bool
		ended error
	)

	err := ss.sys.RunUntil(func() bool {
		if !got {
			select {
			case d = <-ch:
				got = true
			default:
				return false
			}
		}

		return d.err != nil || d.c.endedWith(&ended)()
	})
	if err != nil {
		t.Fatal(err)
	}

	if d.err != nil {
		t.Fatalf("the connection: %v", d.err)
	}

	if !strings.Contains(d.c.text(), "%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later") {
		t.Errorf("the refusal:\n%s", d.c.text())
	}

	if status := exitStatus(ended); status != 1 {
		t.Errorf("exit status %d (%v)", status, ended)
	}

	if n := ss.sessions(); n != 1 {
		t.Errorf("%d sessions, not ALICE's alone", n)
	}
}

func TestSSHHangUpMidCommand(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	c := ss.login("alice")

	c.send(t, "WAIT 00:00:30\r")
	ss.run(c, c.has("WAIT 00:00:30", 1))

	start := time.Now()

	c.conn.Close()
	ss.run(c, func() bool { return ss.sessions() == 0 })

	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the session went %v after its connection", took)
	}
}

func TestSSHTwoUsers(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	a := ss.login("alice")
	b := ss.login("bob")

	// ALICE's command waits; BOB's runs meanwhile.
	a.send(t, "WAIT 00:00:01\rWRITE SYS$OUTPUT \"alice done\"\r")
	b.send(t, "WRITE SYS$OUTPUT F$GETJPI(\"\",\"USERNAME\"), \" \", F$GETJPI(\"\",\"TERMINAL\")\r")

	ss.run(b, b.has("$ ", 2))

	if strings.Contains(a.text(), "alice done") {
		t.Error("BOB's command waited for ALICE's")
	}

	if !strings.Contains(b.text(), "BOB          TTA1:") {
		t.Errorf("BOB's session:\n%s", b.text())
	}

	ss.run(a, a.has("alice done", 2))

	if strings.Contains(b.text(), "alice") || strings.Contains(a.text(), "BOB") {
		t.Errorf("a session's output reached the other:\nALICE:\n%s\nBOB:\n%s", a.text(), b.text())
	}
}

func TestSSHStopID(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	c := ss.login("alice")

	c.send(t, "WRITE SYS$OUTPUT \"PID=\", F$GETJPI(\"\",\"PID\")\r")
	ss.run(c, c.has("$ ", 2))

	m := regexp.MustCompile(`PID=([0-9A-F]{8})`).FindStringSubmatch(c.text())
	if m == nil {
		t.Fatalf("no PID:\n%s", c.text())
	}

	if out := ss.sys.Dispatch("STOP/ID=" + m[1]); out != "" {
		t.Fatalf("STOP/ID: %s", out)
	}

	var ended error

	ss.run(c, c.endedWith(&ended))

	if status := exitStatus(ended); status != 0 {
		t.Errorf("exit status %d (%v)", status, ended)
	}

	if n := ss.sessions(); n != 0 {
		t.Errorf("%d sessions after STOP/ID", n)
	}
}

func TestSSHIdleAndKeepAlive(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// Keep-alives every 100 ms: a client that answers them is never
	// lost. Three may go unanswered, so that a test client stalled
	// under the whole suite's load isn't dropped (two at 20 ms were too
	// few: EOF, twice in full runs).
	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{KeepAliveInterval: 100 * time.Millisecond, KeepAliveMax: 3})

	c := ss.login("alice")

	// With no idle limit, a session at its prompt outlasts many
	// keep-alives' intervals.
	deadline := time.Now().Add(time.Second)
	ss.run(c, func() bool { return time.Now().After(deadline) })

	c.send(t, "WRITE SYS$OUTPUT \"still here\"\r")
	ss.run(c, c.has("still here", 2))

	// With a limit, the prompt left alone closes the connection.
	ss.sys.C.RTL.System.SetIdleLimit(300 * time.Millisecond)

	var ended error

	ss.run(c, c.endedWith(&ended))

	if !strings.Contains(c.text(), "%GOVAX-W-IDLE, no input for 0 seconds - connection closed") {
		t.Errorf("no idle message:\n%s", c.text())
	}

	if n := ss.sessions(); n != 0 {
		t.Errorf("%d sessions after the idle timeout", n)
	}
}

func TestSSHShutdownWithUsers(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	a := ss.login("alice")
	b := ss.login("bob")

	b.send(t, "WAIT 00:00:30\r")
	ss.run(b, b.has("WAIT 00:00:30", 1))

	// The order of cmd/govax's shutdown: the listener, the logins, then
	// the sessions.
	if err := ss.srv.Close(); err != nil {
		t.Fatal(err)
	}

	ss.sys.C.RTL.System.CloseLogins()

	if err := ss.sys.ShutDown(ss.console); err != nil {
		t.Fatal(err)
	}

	for _, c := range []*client{a, b} {
		select {
		case err := <-c.ended:
			if status := exitStatus(err); status != 0 {
				t.Errorf("exit status %d (%v)", status, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("a session's connection is still open:\n%s", c.text())
		}

		if !strings.Contains(c.text(), "%GOVAX-I-SHUTDOWN, the system is shutting down") {
			t.Errorf("no shutdown notice:\n%s", c.text())
		}
	}

	// No new connection.
	if _, err := ss.dial("alice", password, false); err == nil {
		t.Error("a login after the shutdown")
	}
}

func TestSSHNoPTY(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	ch := ss.dialing("alice", password, true)

	var (
		d   dialed
		got bool
	)

	ss.run(nil, func() bool {
		if !got {
			select {
			case d = <-ch:
				got = true
			default:
				return false
			}
		}

		return d.err != nil || d.c.has("$ ", 1)()
	})

	if d.err != nil {
		t.Fatal(d.err)
	}

	c := d.c

	// A script's lines end in LF, as `ssh -T host < script` sends them.
	c.send(t, "WRITE SYS$OUTPUT \"hello\"\nLOGOUT\n")

	var ended error

	ss.run(c, c.endedWith(&ended))

	text := c.text()

	// With no echo, the Return that ends a command isn't echoed either:
	// its output follows the prompt.
	if !strings.Contains(text, "$ hello\n") {
		t.Errorf("no output:\n%s", text)
	}

	if strings.Contains(text, "WRITE SYS$OUTPUT") {
		t.Errorf("the command was echoed:\n%s", text)
	}

	if !strings.Contains(text, "ALICE        logged out at") {
		t.Errorf("no LOGOUT report:\n%s", text)
	}

	if status := exitStatus(ended); status != 0 {
		t.Errorf("exit status %d (%v)", status, ended)
	}
}
