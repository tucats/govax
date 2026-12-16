//go:build darwin || linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A multiuser system whose console has no terminal runs headless with no
// --headless (docs/planning/PHASE-185 - console logins.md, D.10): govax
// started with nohup, by a service manager, or in the background at a
// terminal.

// awaitLog waits up to 30 seconds for want in out, the run's log.
func awaitLog(t *testing.T, out *lockedBuffer, want string) {
	t.Helper()

	deadline := time.Now().Add(30 * time.Second)

	for !strings.Contains(out.String(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("govax never wrote %q:\n%s", want, out.String())
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// startLogged starts cmd with its output in a log, and returns the log
// and a channel that gets its end; the cleanup kills it if it is still
// running.
func startLogged(t *testing.T, cmd *exec.Cmd) (*lockedBuffer, chan error) {
	t.Helper()

	out := &lockedBuffer{}

	if cmd.Stdout == nil {
		cmd.Stdout, cmd.Stderr = out, out
	}

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- cmd.Wait() }()

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})

	return out, done
}

// shutDownBySignal sends SIGTERM to process, and waits for done, the
// run's end, which must be a success with the log's last line.
func shutDownBySignal(t *testing.T, process *os.Process, out *lockedBuffer, done chan error) {
	t.Helper()

	if err := process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Fatal(err)
	}

	select {
	case err := <-done:
		done <- err

		if err != nil {
			t.Errorf("govax ended with %v:\n%s", err, out.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("govax didn't end:\n%s", out.String())
	}

	awaitLog(t, out, "the system is down")
}

// TestNoTerminalIsHeadless: --multiuser with standard input that isn't a
// terminal, as nohup on Linux leaves it, runs the system headless, its
// log on standard output, until a signal shuts it down.
func TestNoTerminalIsHeadless(t *testing.T) {
	t.Parallel()

	address := "127.0.0.1:" + strconv.Itoa(freePort(t))
	cmd := asGovax(t, "--multiuser", "--ssh", address)

	out, done := startLogged(t, cmd)

	awaitLog(t, out, "%GOVAX-I-LISTENING, listening for SSH logins at "+address)
	awaitLog(t, out, "the system is up, with no console")

	shutDownBySignal(t, cmd.Process, out, done)
}

// TestBackgroundIsHeadless: --multiuser started in the background at a
// terminal (a shell's "govax ... &", which macOS's nohup leaves at the
// terminal) runs headless too, rather than being stopped when it takes
// the terminal. The shell runs with job control (set -m), so that the
// job has a process group of its own, not the terminal's foreground one.
func TestBackgroundIsHeadless(t *testing.T) {
	t.Parallel()

	address := "127.0.0.1:" + strconv.Itoa(freePort(t))
	inner := asGovax(t, "--multiuser", "--ssh", address)

	// The shell starts the test binary as govax in the background, with
	// the environment asGovax made, and waits for it.
	cmd := exec.Command("/bin/sh", "-c", `set -m; "$0" & echo "pid $!"; wait`, inner.Path)
	cmd.Env = inner.Env

	g := startPTYCommand(t, cmd)

	g.expect("the system is up, with no console")

	// The shell said the job's PID; the signal goes to the job.
	text := g.text()
	at := strings.Index(text, "pid ")

	if at < 0 {
		t.Fatalf("no PID from the shell:\n%s", text)
	}

	fields := strings.Fields(text[at+4:])
	if len(fields) == 0 {
		t.Fatalf("no PID from the shell:\n%s", text)
	}

	pid, err := strconv.Atoi(fields[0])
	if err != nil {
		t.Fatalf("the shell's PID %q: %v", fields[0], err)
	}

	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	g.expect("the system is down")
}

// TestNoTerminalRefusals: with no terminal at the console, a multiuser
// system with no listener would have no users, and --user would have no one to log in; both are
// refused before anything boots.
func TestNoTerminalRefusals(t *testing.T) {
	t.Parallel()

	address := "127.0.0.1:" + strconv.Itoa(freePort(t))

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--multiuser"}, "a multiuser system with no listener would have no users"},
		{[]string{"--multiuser", "--ssh", address, "--user", "SYSTEM"}, "--user logs SYSTEM in at the console, but the console has no terminal"},
		{[]string{"--multiuser", "--ssh", address, "--headless", "--user", "SYSTEM"}, "the console has no terminal"},
	} {
		got, err := asGovax(t, tc.args...).CombinedOutput()

		var exit *exec.ExitError
		if !errors.As(err, &exit) || !strings.Contains(string(got), tc.want) {
			t.Errorf("%v: %v: %s", tc.args, err, got)
		}
	}
}
