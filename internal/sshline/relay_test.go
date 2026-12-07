//go:build darwin || linux

package sshline

import (
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// ptySession logs in to ts as ALICE with a pty of 80 by 24 (TERM
// "xterm-256color") and returns the session, its input and output, and
// the server's Line.
func ptySession(t *testing.T, ts *testServer) (*ssh.Session, io.Writer, io.Reader, *Line) {
	t.Helper()

	client, err := ts.dial("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { client.Close() })

	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}

	if err := sess.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}

	in, _ := sess.StdinPipe()
	out, _ := sess.StdoutPipe()

	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the login", func() bool {
		ts.mu.Lock()
		defer ts.mu.Unlock()

		return len(ts.lines) == 1
	})

	return sess, in, out, ts.lines[0]
}

// running runs cmd at l on a goroutine of its own, and returns where its
// end comes.
func running(l *Line, cmd *exec.Cmd) <-chan error {
	ended := make(chan error, 1)

	go func() { ended <- l.RunHostProgram(cmd) }()

	return ended
}

func TestRunHostProgram(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")
	sess, in, out, l := ptySession(t, ts)

	if !l.CanRunHostProgram() {
		t.Fatal("a pty session can't run a host program")
	}

	ended := running(l, exec.Command("/bin/sh", "-c", `echo "TERM=$TERM"; stty size; read x; echo "got $x"; read y; stty size`))

	// One read can bring both lines, and readUntil keeps nothing past
	// what it waits for: so both are looked for in what it reads up to
	// the second.
	if got := readUntil(t, out, "24 80"); !strings.Contains(got, "TERM=xterm-256color") {
		t.Fatalf("read %q, want TERM=xterm-256color before the size", got)
	}

	// The keys are the program's: the line's own handler (which echoes
	// them once) doesn't see them; the program's terminal echoes them.
	_, _ = in.Write([]byte("abc\r"))
	readUntil(t, out, "got abc")

	// A window change reaches the program's terminal.
	if err := sess.WindowChange(40, 132); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the window change", func() bool { c, _ := l.Size(); return c == 132 })

	_, _ = in.Write([]byte("\r"))
	readUntil(t, out, "40 132")

	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("the program's end: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("RunHostProgram didn't return")
	}

	// The keys are the line's again.
	_, _ = in.Write([]byte("back\r"))
	readUntil(t, out, "back\r")
}

func TestHostProgramHangUp(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")
	_, _, out, l := ptySession(t, ts)

	ended := running(l, exec.Command("/bin/sh", "-c", `echo ready; sleep 30`))

	readUntil(t, out, "ready")

	start := time.Now()

	l.HangUp()

	select {
	case err := <-ended:
		if err == nil {
			t.Error("the program ended normally")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the hang-up didn't end the program")
	}

	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the program ended %v after the hang-up", took)
	}

	if err := l.RunHostProgram(exec.Command("/bin/true")); err == nil {
		t.Error("a program ran at a line that has hung up")
	}
}

func TestHostProgramLeavesChild(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")
	_, _, out, l := ptySession(t, ts)

	// The program leaves a child holding the terminal open: its end is
	// still the end of RunHostProgram.
	start := time.Now()
	ended := running(l, exec.Command("/bin/sh", "-c", `sleep 5 & echo started`))

	readUntil(t, out, "started")

	select {
	case <-ended:
	case <-time.After(4 * time.Second):
		t.Fatal("RunHostProgram waited for the program's child")
	}

	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("RunHostProgram took %v", took)
	}
}

func TestHostProgramNoPTY(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	client, err := ts.dial("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}

	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the login", func() bool {
		ts.mu.Lock()
		defer ts.mu.Unlock()

		return len(ts.lines) == 1
	})

	l := ts.lines[0]

	if l.CanRunHostProgram() {
		t.Error("a session with no pty can run a host program")
	}

	if err := l.RunHostProgram(exec.Command("/bin/true")); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("RunHostProgram: %v", err)
	}

}
