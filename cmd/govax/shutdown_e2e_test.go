//go:build darwin || linux

package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/tucats/govax/internal/hostpty"
	"github.com/tucats/govax/internal/uaf"
)

// ptyGovax is govax running at a pseudo-terminal: what it has written so
// far, and the master to type at.
type ptyGovax struct {
	t      *testing.T
	cmd    *exec.Cmd
	master *os.File

	mu     sync.Mutex
	output bytes.Buffer
	seen   int // how much of output expect has passed over

	// done is closed when govax has ended, read when its output has all
	// been read.
	done chan struct{}
	read chan struct{}
	err  error
}

// startPTY runs this test binary as govax (asGovax) with args, its
// standard files the slave of a new pseudo-terminal, which is its
// controlling terminal. A host with no pseudo-terminals skips the test.
func startPTY(t *testing.T, args ...string) *ptyGovax {
	t.Helper()

	return startPTYCommand(t, asGovax(t, args...))
}

// startPTYCommand runs cmd, a command asGovax or asGovaxAt made, at a new
// pseudo-terminal, as startPTY does.
func startPTYCommand(t *testing.T, cmd *exec.Cmd) *ptyGovax {
	t.Helper()

	master, name, err := hostpty.Open()
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}

	slave, err := os.OpenFile(name, os.O_RDWR, 0)
	if err != nil {
		master.Close()
		t.Skipf("no pseudo-terminal: %v", err)
	}

	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}

	if err := cmd.Start(); err != nil {
		master.Close()
		slave.Close()
		t.Fatal(err)
	}

	slave.Close()

	g := &ptyGovax{t: t, cmd: cmd, master: master, done: make(chan struct{}), read: make(chan struct{})}

	go func() {
		defer close(g.read)

		buf := make([]byte, 4096)

		for {
			n, err := master.Read(buf)

			g.mu.Lock()
			g.output.Write(buf[:n])
			g.mu.Unlock()

			if err != nil {
				return
			}
		}
	}()

	go func() {
		g.err = cmd.Wait()
		close(g.done)
	}()

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-g.done
		master.Close()
	})

	return g
}

// text is everything govax has written, its carriage returns and NULs
// taken out: a NUL is fill, which a terminal shows as nothing (DCL's
// prompt has one, as VMS's DCL writes it).
func (g *ptyGovax) text() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return ptyText(g.output.String())
}

// ptyText is out without its carriage returns and NULs (ptyGovax.text).
func ptyText(out string) string {
	return strings.NewReplacer("\r", "", "\x00", "").Replace(out)
}

// expect waits, 30 seconds at most, for want in what govax writes after
// what the last expect found.
func (g *ptyGovax) expect(want string) {
	g.t.Helper()

	deadline := time.Now().Add(30 * time.Second)

	for time.Now().Before(deadline) {
		g.mu.Lock()
		out := ptyText(g.output.String())
		g.mu.Unlock()

		if g.seen <= len(out) {
			if i := strings.Index(out[g.seen:], want); i >= 0 {
				g.seen += i + len(want)

				return
			}
		}

		select {
		case <-g.done:
			// What govax wrote last may not have been read yet: once it
			// has, look once more.
			if g.drained(want) {
				return
			}

			g.t.Fatalf("govax ended (%v) before writing %q:\n%s", g.err, want, g.text())
		case <-time.After(20 * time.Millisecond):
		}
	}

	g.t.Fatalf("govax never wrote %q:\n%s", want, g.text())
}

// drained waits, a few seconds at most, for govax's output to have all
// been read, once it has ended, and reports whether want is in it after
// what the last expect found.
func (g *ptyGovax) drained(want string) bool {
	select {
	case <-g.read:
	case <-time.After(5 * time.Second):
	}

	out := g.text()
	if g.seen > len(out) {
		return false
	}

	i := strings.Index(out[g.seen:], want)
	if i < 0 {
		return false
	}

	g.seen += i + len(want)

	return true
}

// typeLine types text and Return.
func (g *ptyGovax) typeLine(text string) {
	g.t.Helper()

	if _, err := g.master.WriteString(text + "\r"); err != nil {
		g.t.Fatal(err)
	}
}

// signal sends govax sig.
func (g *ptyGovax) signal(sig os.Signal) {
	g.t.Helper()

	if err := g.cmd.Process.Signal(sig); err != nil {
		g.t.Fatal(err)
	}
}

// exitStatus waits, 30 seconds at most, for govax to end, and returns
// its exit status. It then waits, a few seconds at most, for govax's
// output to have all been read, so that what the test looks at
// afterwards (text, raw) is everything govax wrote: the reading
// goroutine may still be behind when the process ends, as it often is
// on a busy Linux host.
func (g *ptyGovax) exitStatus() int {
	g.t.Helper()

	select {
	case <-g.done:
	case <-time.After(30 * time.Second):
		g.t.Fatalf("govax didn't end:\n%s", g.text())
	}

	select {
	case <-g.read:
	case <-time.After(5 * time.Second):
	}

	var exit *exec.ExitError
	if errors.As(g.err, &exit) {
		return exit.ExitCode()
	}

	if g.err != nil {
		g.t.Fatal(g.err)
	}

	return 0
}

// raw is everything govax has written, as it wrote it.
func (g *ptyGovax) raw() string {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.output.String()
}

// TestMultiuserEndToEnd is govax --multiuser --stats at a terminal
// (docs/planning/PHASE-145 - the system loop.md, Decisions 7 and 8): it
// boots, the operator's session runs a command, LOGOUT asks to shut
// down, No goes back to the prompt, Yes shuts down, the statistics are
// written once the terminal is as govax found it (the host's own line
// ends), and govax ends with status 0.
func TestMultiuserEndToEnd(t *testing.T) {
	t.Parallel()

	g := startPTYCommand(t, logoutShutsDown(t, asGovax(t, "--multiuser", "--stats")))

	g.expect("Welcome to GOVAX")
	g.expect("$ ")
	g.typeLine("SHOW SYSTEM")
	g.expect("JOB_CONTROL")
	g.expect("$ ")
	g.typeLine("LOGOUT")
	g.expect("This will shut down the system and log out 1 user. Shut down? (Y or N) [N]: ")
	g.typeLine("N")
	g.expect("$ ")
	g.typeLine("LOGOUT")
	g.expect("Shut down? (Y or N) [N]: ")
	g.typeLine("Y")

	if status := g.exitStatus(); status != 0 {
		t.Errorf("exit status %d:\n%s", status, g.text())
	}

	if text := g.text(); strings.Contains(text, "logged out at") {
		t.Errorf("the console session wrote a LOGOUT report:\n%s", text)
	}

	// The terminal's own output processing makes each line's end a
	// return and a line feed: it is on again for the statistics.
	raw := g.raw()
	for _, want := range []string{"Emulation Statistics:\r\n", "    Null Process Time: "} {
		if !strings.Contains(raw, want) {
			t.Errorf("the statistics have no %q:\n%q", want, raw)
		}
	}
}

// TestMultiuserSignals: SIGTERM and SIGHUP shut a multiuser govax down
// without asking, with status 0.
func TestMultiuserSignals(t *testing.T) {
	t.Parallel()

	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()

			g := startPTY(t, "--multiuser", "--user", "SYSTEM")

			g.expect("Welcome to GOVAX")
			g.expect("$ ")
			g.signal(sig)

			if status := g.exitStatus(); status != 0 {
				t.Errorf("exit status %d:\n%s", status, g.text())
			}

			if text := g.text(); strings.Contains(text, "Shut down?") {
				t.Errorf("the signal's shutdown asked:\n%s", text)
			}
		})
	}
}

// TestMultiuserSignalsIdle: with no one logged in at the console
// (docs/planning/PHASE-185 - console logins.md), a Return there starts
// VMS's login dialog, and SIGTERM and SIGHUP still shut the system down,
// with status 0.
func TestMultiuserSignalsIdle(t *testing.T) {
	t.Parallel()

	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()

			g := startPTY(t, "--multiuser")

			g.pressReturnForDialog()
			g.signal(sig)

			if status := g.exitStatus(); status != 0 {
				t.Errorf("exit status %d:\n%s", status, g.text())
			}
		})
	}
}

// pressReturnForDialog presses Return at an idle console until the login
// dialog asks "Username: ", after what the test has seen: a Return typed
// before govax has taken the terminal raw is the host's line feed, which
// starts no dialog.
func (g *ptyGovax) pressReturnForDialog() {
	g.t.Helper()

	const prompt = "Username: "

	deadline := time.Now().Add(30 * time.Second)

	for {
		out := g.text()
		if g.seen <= len(out) {
			if i := strings.Index(out[g.seen:], prompt); i >= 0 {
				g.seen += i + len(prompt)

				return
			}
		}

		if time.Now().After(deadline) {
			g.t.Fatalf("no login dialog at the console:\n%s", out)
		}

		g.typeKeys("\r")
		time.Sleep(250 * time.Millisecond)
	}
}

// TestConsoleLogins: at an idle console (docs/planning/PHASE-185 -
// console logins.md), Return starts VMS's dialog, SYSTEM's open account
// logs in with no Password: prompt, LOGOUT leaves the system up, and the
// console logs in again.
func TestConsoleLogins(t *testing.T) {
	t.Parallel()

	g := startPTY(t, "--multiuser")

	for round := 1; round <= 2; round++ {
		g.pressReturnForDialog()
		g.typeLine("SYSTEM")
		g.expect("Welcome to GOVAX")
		g.expect("$ ")
		g.typeLine("LOGOUT")
		g.expect("logged out at")
	}

	if text := g.text(); strings.Contains(text, "Password:") {
		t.Errorf("an open account was asked its password:\n%s", text)
	}

	g.signal(syscall.SIGTERM)

	if status := g.exitStatus(); status != 0 {
		t.Errorf("exit status %d:\n%s", status, g.text())
	}
}

// TestConsoleDisabledSystem: SYSTEM with DISUSER logs in at the console
// with its password, and is told it is disabled (D.6).
func TestConsoleDisabledSystem(t *testing.T) {
	t.Parallel()

	hash, err := uaf.HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}

	cmd := withAuthorization(t, asGovax(t, "--multiuser"), func(r *uaf.Record) {
		r.Password, r.Flags = hash, r.Flags|uaf.FlagDISUSER
	})

	g := startPTYCommand(t, cmd)

	g.pressReturnForDialog()
	g.typeLine("SYSTEM")
	g.expect("Password: ")
	g.typeLine("wrong")
	g.expect("User authorization failure")
	g.pressReturnForDialog()
	g.typeLine("SYSTEM")
	g.expect("Password: ")
	g.typeLine("secret")
	g.expect("%GOVAX-W-DISUSER, SYSTEM is disabled and may log in only at the console")
	g.expect("$ ")
	g.signal(syscall.SIGTERM)

	if status := g.exitStatus(); status != 0 {
		t.Errorf("exit status %d:\n%s", status, g.text())
	}
}

// TestSingleUserSignals: SIGTERM and SIGHUP end single-user govax as
// EXIT does, without asking: the volumes are dismounted, so that what a
// command wrote reaches its container, and the exit status is 0. Without
// the signals caught, govax ended at once and the write was lost.
func TestSingleUserSignals(t *testing.T) {
	t.Parallel()

	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()

			container := filepath.Join(t.TempDir(), "sig.dsk")

			made := asGovax(t, `INITIALIZE/CONTAINER "`+container+`" /DEVICE=RX50 SIGTEST`)
			if out, err := made.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}

			g := startPTY(t, "--mount-write", "DUA1="+container)

			g.expect("$ ")
			g.typeLine("CREATE/DIRECTORY DUA1:[SIGDIR]")
			g.expect("$ ")
			g.signal(sig)

			if status := g.exitStatus(); status != 0 {
				t.Errorf("exit status %d:\n%s", status, g.text())
			}

			dir := asGovax(t, "--mount", "DUA1="+container, "DIRECTORY DUA1:[000000]")

			out, err := dir.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "SIGDIR.DIR") {
				t.Errorf("the directory didn't reach the container (%v):\n%s\n%s", err, out, g.text())
			}
		})
	}
}
