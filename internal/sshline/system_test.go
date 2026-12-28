package sshline_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// SSH logins to a whole system (docs/planning/PHASE-147 - SSH.md,
// Decision 12): a multitest system in system mode, its loop run by the
// test's goroutine, and sshline's server in front of it, as cmd/govax
// sets them up. Clients are the ssh package's own, on goroutines of their
// own.

// The accounts, and their passwords.
var (
	alice = corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1}
	bob   = corevms.UserAccount{Name: "BOB", UIC: 0o200<<16 | 0o2}
)

const password = "secret"

// sshSystem is a booted system with an SSH server in front of it.
type sshSystem struct {
	t       *testing.T
	sys     *multitest.System
	console *multitest.Line
	srv     *sshline.Server
	addr    string

	// columns and rows, when not 0, are the window dial asks for in
	// place of 80 by 24.
	columns, rows int
}

// newSSHSystem boots a system with opts (in system mode, with alice and
// bob too, each account with the password "secret") and starts a server for it.
func newSSHSystem(t *testing.T, opts multitest.Options, cfg sshline.Config) *sshSystem {
	t.Helper()

	opts.System = true
	opts.Accounts = append(opts.Accounts, alice, bob)

	s := multitest.New(t, opts)
	sys := s.C.RTL.System

	// The operator's session, at the console, as a multiuser govax always
	// has: it waits at its prompt throughout.
	console, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	hash, err := uaf.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}

	if err := sys.UpdateAuthorization(func(f *uaf.File) error {
		// As AUTHORIZE's /PASSWORD/NOPWDEXPIRED: dated now, not
		// pre-expired, so no login asks for a new one.
		for _, a := range opts.Accounts {
			r, _ := f.Find(a.Name)
			r.SetPasswordHash(hash, sys.Now(), uaf.PasswordChange{})
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// The listener reads its own copy of the file: this one is in memory.
	f, err := sys.Authorization()
	if err != nil {
		t.Fatal(err)
	}

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	cfg.HostKey = key
	cfg.Authenticate = func(username, password string) sshline.AuthResult {
		switch corevms.CheckRemoteLogin(f, username, password, time.Now()) {
		case corevms.RemoteOK:
			return sshline.AuthOK
		case corevms.RemoteWrongPassword:
			return sshline.AuthWrongPassword
		case corevms.RemoteUnknownUser:
			return sshline.AuthUnknownUser
		}

		return sshline.AuthRefused
	}
	cfg.Login = func(l *sshline.Line) error { return sys.PostLogin(l, l.Username()) }
	cfg.Banner = sys.Announcement

	if cfg.FailureDelay == 0 {
		cfg.FailureDelay = time.Millisecond
	}

	srv, err := sshline.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = srv.Serve(l) }()

	t.Cleanup(func() {
		_ = srv.Close()
		sys.CloseLogins()
	})

	return &sshSystem{t: t, sys: s, console: console, srv: srv, addr: l.Addr().String()}
}

// client is an SSH user: their connection, session, and what the
// session has written.
type client struct {
	conn *ssh.Client
	sess *ssh.Session
	in   io.WriteCloser

	mu     sync.Mutex
	output strings.Builder
	ended  chan error
}

// dial connects as user with password, asks for an 80 by 24 VT100
// (unless noPTY), and starts the shell. It returns the client, or the
// error of any step.
func (ss *sshSystem) dial(user, pw string, noPTY bool) (*client, error) {
	conn, err := ssh.Dial("tcp", ss.addr, &ssh.ClientConfig{
		User: user, Auth: []ssh.AuthMethod{ssh.Password(pw)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
		Timeout:         10 * time.Second,
	})
	if err != nil {
		return nil, err
	}

	sess, err := conn.NewSession()
	if err != nil {
		conn.Close()

		return nil, err
	}

	if !noPTY {
		columns, rows := 80, 24
		if ss.columns != 0 {
			columns, rows = ss.columns, ss.rows
		}

		if err := sess.RequestPty("vt100", rows, columns, ssh.TerminalModes{}); err != nil {
			conn.Close()

			return nil, err
		}
	}

	in, _ := sess.StdinPipe()
	out, _ := sess.StdoutPipe()

	c := &client{conn: conn, sess: sess, in: in, ended: make(chan error, 1)}

	// read is closed when everything the session wrote is in c.output.
	read := make(chan struct{})

	go func() {
		defer close(read)

		buf := make([]byte, 4096)

		for {
			n, err := out.Read(buf)

			c.mu.Lock()
			c.output.Write(buf[:n])
			c.mu.Unlock()

			if err != nil {
				return
			}
		}
	}()

	if err := sess.Shell(); err != nil {
		conn.Close()

		return nil, err
	}

	// The session has ended, for a test, when its last output has been
	// read too: Wait returns when the server has closed the channel,
	// which is before the goroutine above has copied what the session
	// wrote last (LOGOUT's report), on a host that keeps it waiting.
	go func() {
		err := sess.Wait()

		<-read

		c.ended <- err
	}()

	ss.t.Cleanup(func() { conn.Close() })

	return c, nil
}

// text is what the session has written, its returns and NULs taken out:
// a NUL is fill, which a terminal shows as nothing (DCL's prompt has
// one, as VMS's DCL writes it).
func (c *client) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return strings.NewReplacer("\r", "", "\x00", "").Replace(c.output.String())
}

// has is a RunUntil condition: the session has written want, count
// times at least.
func (c *client) has(want string, count int) func() bool {
	return func() bool { return strings.Count(c.text(), want) >= count }
}

// send types keys at the client.
func (c *client) send(t *testing.T, keys string) {
	t.Helper()

	if _, err := c.in.Write([]byte(keys)); err != nil {
		t.Fatal(err)
	}
}

// run runs the system until cond, failing the test with what the
// session wrote if it doesn't come.
func (ss *sshSystem) run(c *client, cond func() bool) {
	ss.t.Helper()

	if err := ss.sys.RunUntil(cond); err != nil {
		text := ""
		if c != nil {
			text = c.text()
		}

		ss.t.Fatalf("%v; the session has:\n%s", err, text)
	}
}

// dialing dials on a goroutine of its own, while the test runs the
// system, which the login needs: it returns where the client comes.
func (ss *sshSystem) dialing(user, pw string, noPTY bool) <-chan dialed {
	ch := make(chan dialed, 1)

	go func() {
		c, err := ss.dial(user, pw, noPTY)
		ch <- dialed{c, err}
	}()

	return ch
}

type dialed struct {
	c   *client
	err error
}

// login dials as user and runs the system until the session's first
// prompt.
func (ss *sshSystem) login(user string) *client {
	ss.t.Helper()

	ch := ss.dialing(user, password, false)

	var d dialed

	got := false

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
		ss.t.Fatalf("login %s: %v", user, d.err)
	}

	return d.c
}

func TestSSHLogin(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	c := ss.login("alice")

	if !strings.Contains(c.text(), "Welcome to GOVAX") {
		t.Errorf("no welcome:\n%s", c.text())
	}

	c.send(t, "WRITE SYS$OUTPUT F$GETJPI(\"\",\"USERNAME\"), \" \", F$GETJPI(\"\",\"TERMINAL\"), \" \", F$MODE()\r")
	ss.run(c, c.has("$ ", 2))

	if !strings.Contains(c.text(), "ALICE        TTA0: INTERACTIVE") {
		t.Errorf("the session:\n%s", c.text())
	}

	c.send(t, "LOGOUT\r")
	ss.run(c, func() bool {
		select {
		case err := <-c.ended:
			if err != nil {
				t.Errorf("the session's end: %v", err)
			}

			return true
		default:
			return false
		}
	})

	if !strings.Contains(c.text(), "ALICE        logged out at") {
		t.Errorf("no LOGOUT report:\n%s", c.text())
	}
}

func TestSSHBannerAndSize(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ss := newSSHSystem(t, multitest.Options{}, sshline.Config{})

	if out := ss.sys.Dispatch(`DEFINE/SYSTEM/EXECUTIVE SYS$ANNOUNCE "Welcome to the test VAX"`); out != "" {
		t.Fatal(out)
	}

	// A user's own SYS$ANNOUNCE is not the banner.
	if out := ss.sys.Dispatch(`DEFINE SYS$ANNOUNCE "Not this"`); out != "" && !strings.Contains(out, "SUPERSEDE") {
		t.Fatal(out)
	}

	// The loop takes the announcement at its next look.
	ss.run(nil, func() bool { return ss.sys.C.RTL.System.Announcement() != "" })

	if got := ss.sys.C.RTL.System.Announcement(); got != "Welcome to the test VAX\n" {
		t.Fatalf("the announcement %q", got)
	}

	banners := make(chan string, 4)
	result := make(chan error, 1)

	var sess *ssh.Session

	go func() {
		conn, err := ssh.Dial("tcp", ss.addr, &ssh.ClientConfig{
			User: "bob", Auth: []ssh.AuthMethod{ssh.Password(password)},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
			BannerCallback:  func(message string) error { banners <- message; return nil },
		})
		if err != nil {
			result <- err

			return
		}

		t.Cleanup(func() { conn.Close() })

		if sess, err = conn.NewSession(); err == nil {
			if err = sess.RequestPty("xterm", 40, 132, ssh.TerminalModes{}); err == nil {
				err = sess.Shell()
			}
		}

		result <- err
	}()

	var err error

	done := false

	ss.run(nil, func() bool {
		if !done {
			select {
			case err = <-result:
				done = true
			default:
			}
		}

		return done && (err != nil || len(ss.sys.C.RTL.System.Units()) > 0 && ss.unitWidth("TTA0") == 132)
	})

	if err != nil {
		t.Fatal(err)
	}

	if got := <-banners; got != "Welcome to the test VAX\n" {
		t.Errorf("the banner %q", got)
	}

	if got := ss.sys.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("TTA0:","DEVBUFSIZ"), " ", F$GETDVI("TTA0:","TT_PAGE")`); got != "132 40\n" {
		t.Errorf("the unit's size: %q", got)
	}

	// A window change reaches the unit when its characteristics are next
	// looked at.
	if err := sess.WindowChange(30, 100); err != nil {
		t.Fatal(err)
	}

	ss.run(nil, func() bool { return ss.unitWidth("TTA0") == 100 })
}

// unitWidth is unit's width as $GETDVI reports it, or 0.
func (ss *sshSystem) unitWidth(unit string) int {
	out := strings.TrimSpace(ss.sys.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("` + unit + `:","DEVBUFSIZ")`))

	n := 0
	for _, r := range out {
		if r < '0' || r > '9' {
			return 0
		}

		n = n*10 + int(r-'0')
	}

	return n
}
