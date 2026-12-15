//go:build darwin || linux

package main

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// TestHeadless is govax --multiuser 127.0.0.1:port --headless with no
// terminal (docs/planning/PHASE-147 - SSH.md, Decision 9): standard input
// is not read, standard output is a log of where it listens and the
// listener's events, a connection is answered as an SSH server, a wrong
// password is logged, and SIGTERM, delivered twice within a second, shuts
// the system down with status 0.
func TestHeadless(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	address := "127.0.0.1:" + strconv.Itoa(port)

	cmd := asGovax(t, "--multiuser", address, "--headless")

	var out lockedBuffer

	cmd.Stdout, cmd.Stderr = &out, &out

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- cmd.Wait() }()

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-done
	})

	expect := func(want string) {
		t.Helper()

		deadline := time.Now().Add(30 * time.Second)

		for !strings.Contains(out.String(), want) {
			if time.Now().After(deadline) {
				t.Fatalf("govax never wrote %q:\n%s", want, out.String())
			}

			time.Sleep(20 * time.Millisecond)
		}
	}

	expect("%GOVAX-I-LISTENING, listening for SSH logins at " + address)
	expect(noRemoteWarning) // a new authorization file's accounts have no passwords
	expect("the system is up, with no console")

	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	hello, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil || !strings.HasPrefix(hello, "SSH-2.0-govax") {
		t.Errorf("the server's identification: %q, %v", hello, err)
	}

	conn.Close()

	// A wrong password is refused, and logged.
	if c, err := ssh.Dial("tcp", address, &ssh.ClientConfig{
		User: "system", Auth: []ssh.AuthMethod{ssh.Password("not the password")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // the test's own govax
		Timeout:         20 * time.Second,
	}); err == nil {
		c.Close()
		t.Error("a wrong password logged in")
	}

	expect("authentication failed for SYSTEM from 127.0.0.1")

	// SIGTERM twice, 20 ms apart, as a wrapper that forwards a signal to
	// its process group delivers it: one shutdown, not an exit at once.
	// (Two sent together would merge into one in the kernel.)
	for i := range 2 {
		if i > 0 {
			time.Sleep(20 * time.Millisecond)
		}

		// The shutdown may be over by the second.
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Fatal(err)
		}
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

	if !strings.Contains(out.String(), "the system is down") {
		t.Errorf("no end in the log:\n%s", out.String())
	}
}

// TestHeadlessNeedsPort: --headless with --multiuser 0 is refused, as it
// would have no users.
func TestHeadlessNeedsPort(t *testing.T) {
	t.Parallel()

	cmd := asGovax(t, "--multiuser", "0", "--headless")
	got, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(string(got), "--headless needs a port") {
		t.Errorf("%v: %s", err, got)
	}
}

// TestHeadlessWebRefusals: a headless system's log has the web
// listener's refusal of an unknown host, as the listener's event, and
// with --verbose as govax's message (docs/planning/PHASE-185 - console
// logins.md, D.16).
func TestHeadlessWebRefusals(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		verbose bool
		want    string
	}{
		{"quiet", false, `request refused to 127.0.0.1: unknown host "evil.example"`},
		{"verbose", true, `%GOVAX-W-WEBHOST, web request for unknown host "evil.example" from 127.0.0.1`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			address := "127.0.0.1:" + strconv.Itoa(freePort(t))
			args := []string{"--webserver", address, "--headless"}

			if tc.verbose {
				args = append(args, "--verbose")
			}

			cmd := asGovax(t, args...)

			var out lockedBuffer

			cmd.Stdout, cmd.Stderr = &out, &out

			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)

			go func() { done <- cmd.Wait() }()

			t.Cleanup(func() {
				_ = cmd.Process.Kill()
				<-done
			})

			expect := func(want string) {
				t.Helper()

				deadline := time.Now().Add(30 * time.Second)

				for !strings.Contains(out.String(), want) {
					if time.Now().After(deadline) {
						t.Fatalf("govax never wrote %q:\n%s", want, out.String())
					}

					time.Sleep(20 * time.Millisecond)
				}
			}

			expect("the system is up, with no console")

			req, err := http.NewRequest(http.MethodGet, "http://"+address+"/", nil)
			if err != nil {
				t.Fatal(err)
			}

			req.Host = "evil.example"

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}

			resp.Body.Close()

			if resp.StatusCode != http.StatusForbidden {
				t.Errorf("an unknown host = %d, want 403", resp.StatusCode)
			}

			expect(tc.want)

			if tc.verbose {
				expect("-GOVAX-I-REASON, the host is not in vax.web.hosts")
			}

			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}

			expect("the system is down")
		})
	}
}

// TestVerboseNeedsWebserver: --verbose is the web listener's, and is
// refused without one.
func TestVerboseNeedsWebserver(t *testing.T) {
	t.Parallel()

	cmd := asGovax(t, "--multiuser", "0", "--verbose")
	got, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(string(got), "--verbose is for the web listener") {
		t.Errorf("%v: %s", err, got)
	}
}
