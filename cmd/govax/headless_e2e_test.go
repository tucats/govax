//go:build darwin || linux

package main

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
	"golang.org/x/crypto/ssh"
)

// TestHeadless is govax --multiuser --ssh 127.0.0.1:port --headless with no
// terminal (docs/planning/PHASE-147 - SSH.md, Decision 9): standard input
// is not read, standard output is a log of where it listens and the
// listener's events, a connection is answered as an SSH server, a wrong
// password is logged, and SIGTERM, delivered twice within a second, shuts
// the system down with status 0.
func TestHeadless(t *testing.T) {
	t.Parallel()

	port := freePort(t)
	address := "127.0.0.1:" + strconv.Itoa(port)

	cmd := asGovax(t, "--multiuser", "--ssh", address, "--headless")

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

// TestHeadlessNeedsPort: --headless with no listener is refused, as it
// would have no users.
func TestHeadlessNeedsPort(t *testing.T) {
	t.Parallel()

	cmd := asGovax(t, "--multiuser", "--headless")
	got, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(string(got), "--headless needs a listener") {
		t.Errorf("%v: %s", err, got)
	}
}

// TestServerProfile: a profile's keys alone, with no options, start a
// headless server listening for SSH, for browsers, or both
// (docs/planning/PHASE-187 - starting a multiuser system.md, the
// author's request): vax.multiuser.default, the listeners' keys, and
// vax.multiuser.headless. The system starts in the background, with no
// terminal, as a service manager starts it.
func TestServerProfile(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		ssh, web bool
	}{
		{"ssh", true, false},
		{"web", false, true},
		{"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			keys := map[string]string{defaultKey: "true", headlessKey: "true"}

			var want []string

			if tc.ssh {
				address := "127.0.0.1:" + strconv.Itoa(freePort(t))
				keys[sshKey] = address
				want = append(want, "%GOVAX-I-LISTENING, listening for SSH logins at "+address)
			}

			if tc.web {
				address := "127.0.0.1:" + strconv.Itoa(freePort(t))
				keys[webKey] = address
				want = append(want, "http://"+address+"/")
			}

			cmd := withSettings(t, asGovax(t), keys)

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

			for _, line := range want {
				expect(line)
			}

			expect("the system is up, with no console")

			if !tc.ssh && strings.Contains(out.String(), "listening for SSH") {
				t.Errorf("an SSH listener with no SSH key:\n%s", out.String())
			}

			if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}

			expect("the system is down")
		})
	}
}

// TestRetiredOptions: a command line written for the options before
// Phase 187 is refused with what replaced them, before anything boots;
// a profile's retired keys are told as a run starts, with the keys
// that would start the same system.
func TestRetiredOptions(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--multiuser", "2222"}, "govax: --multiuser takes no value: for SSH logins at 2222, give --multiuser --ssh 2222"},
		{[]string{"--webserver", "8080", "--headless"}, "govax: --webserver is now --web, for a multiuser system: give --multiuser --web 8080"},
		{[]string{"--ssh", "2222"}, "govax: --ssh is for a multiuser system: give --multiuser too"},
	} {
		got, err := asGovax(t, tc.args...).CombinedOutput()

		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || !strings.Contains(string(got), tc.want) {
			t.Errorf("%q: %v: %s", tc.args, err, got)
		}
	}

	cmd := withSettings(t, asGovax(t, "SHOW TIME"), map[string]string{"vax.multiuser.port": "2222"})

	got, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, got)
	}

	for _, want := range []string{
		"%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.port is retired",
		"%GOVAX-I-KEYSET, the same system needs vax.multiuser.ssh=2222",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("no %q:\n%s", want, got)
		}
	}

	if strings.Contains(string(got), "unrecognized config") {
		t.Errorf("the retired key was listed again at the end:\n%s", got)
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
			args := []string{"--multiuser", "--web", address, "--headless"}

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

	cmd := asGovax(t, "--multiuser", "--verbose")
	got, err := cmd.CombinedOutput()

	var exit *exec.ExitError
	if !errors.As(err, &exit) || !strings.Contains(string(got), "--verbose is for the web listener") {
		t.Errorf("%v: %s", err, got)
	}
}

// TestSecurity6StartupProcedureMode is finding S6-6's probe
// (docs/SECURITY.md): the startup procedure a key names runs as SYSTEM,
// with the host open, at every start, and the check of the host files'
// modes passed it over when it was outside the root. One that other host
// accounts may write, in a directory they may write, is now reported at
// the start, the file and the directory each.
func TestSecurity6StartupProcedureMode(t *testing.T) {
	t.Parallel()

	// /tmp, not the test's temporary directory: the path has to be one
	// that RMS takes for the host's, as an operator would give it.
	site, err := os.MkdirTemp("/tmp", "s6site")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(site) })

	procedure := filepath.Join(site, "startup.com")
	if err := os.WriteFile(procedure, []byte("$ WRITE SYS$OUTPUT \"SITE STARTUP RAN\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for path, mode := range map[string]os.FileMode{procedure: 0o666, site: 0o777} {
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}

	// The paths as govax names them, links resolved by neither.
	procedure, _ = filepath.Abs(procedure)

	address := "127.0.0.1:" + strconv.Itoa(freePort(t))
	cmd := withSettings(t, asGovax(t, "--multiuser", "--ssh", address, "--headless"),
		map[string]string{startupProcedureSetting: procedure})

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

	deadline := time.Now().Add(30 * time.Second)

	for !strings.Contains(out.String(), "the system is up, with no console") {
		if time.Now().After(deadline) {
			t.Fatalf("govax never came up:\n%s", out.String())
		}

		time.Sleep(20 * time.Millisecond)
	}

	text := out.String()

	for _, want := range []string{
		"SITE STARTUP RAN",
		"%GOVAX-W-HOSTMODE, " + procedure + " is 0666: other host accounts may use it",
		"%GOVAX-W-HOSTDIR, " + filepath.Dir(procedure) + ", which holds " + procedure + ", is 0777: other host accounts may replace what it holds",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in the log:\n%s", want, text)
		}
	}
}

// TestSecurity6UnprivilegedListener is finding S6-2's key through a
// whole govax: with vax.multiuser.unprivileged true, the SSH listener
// refuses SYSTEM the right password, and the start says why no one may
// log in. Without the key the same login is let in.
func TestSecurity6UnprivilegedListener(t *testing.T) {
	t.Parallel()

	for _, unprivileged := range []bool{true, false} {
		t.Run("unprivileged "+strconv.FormatBool(unprivileged), func(t *testing.T) {
			t.Parallel()

			// SYSTEM, the one account, with a password.
			hash, err := uaf.HashPassword("secret")
			if err != nil {
				t.Fatal(err)
			}

			path := filepath.Join(t.TempDir(), "sysuaf.json")

			f := uaf.Default()
			if r, ok := f.Find("SYSTEM"); ok {
				r.Password = hash
			}

			if err := f.Save(path); err != nil {
				t.Fatal(err)
			}

			address := "127.0.0.1:" + strconv.Itoa(freePort(t))
			cmd := withSettings(t, asGovax(t, "--multiuser", "--ssh", address, "--headless"), map[string]string{
				"vax.authorization.file":             path,
				corevms.MultiuserUnprivilegedSetting: strconv.FormatBool(unprivileged),
			})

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

			deadline := time.Now().Add(30 * time.Second)

			for !strings.Contains(out.String(), "the system is up, with no console") {
				if time.Now().After(deadline) {
					t.Fatalf("govax never came up:\n%s", out.String())
				}

				time.Sleep(20 * time.Millisecond)
			}

			start := out.String()

			for _, line := range []string{noUnprivilegedWarning, unprivilegedNotice} {
				if got := strings.Contains(start, line); got != unprivileged {
					t.Errorf("the start has %q: %v, want %v\n%s", line, got, unprivileged, start)
				}
			}

			if strings.Contains(start, noRemoteWarning) {
				t.Errorf("the start says that no account has a password:\n%s", start)
			}

			c, err := ssh.Dial("tcp", address, &ssh.ClientConfig{
				User: "system", Auth: []ssh.AuthMethod{ssh.Password("secret")},
				HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // the test's own govax
				Timeout:         20 * time.Second,
			})
			if err == nil {
				c.Close()
			}

			if refused := err != nil; refused != unprivileged {
				t.Errorf("SYSTEM's login with the right password: refused %v (%v), want %v\n%s", refused, err, unprivileged, out.String())
			}
		})
	}
}
