package sshline

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// The server's protocol, tested with the ssh package's own client over
// the loopback, with a fake Authenticate (the password is "secret") and a
// fake Login, which stands in for a terminal driver: it echoes each key
// back, and hangs the line up at "q".

// testServer is a Server listening on the loopback at a port the system
// chose, and what its fakes saw.
type testServer struct {
	t       *testing.T
	srv     *Server
	address string

	mu     sync.Mutex
	lines  []*Line
	hungUp int
	tries  int
}

// startServer starts a Server with cfg's limits and the fakes, and stops
// it at the test's end. refuse, if not empty, is every login's refusal.
func startServer(t *testing.T, cfg Config, refuse string) *testServer {
	t.Helper()

	_, key, _ := newKey(t)

	ts := &testServer{t: t}

	cfg.HostKey = key
	cfg.Authenticate = func(username, password string) AuthResult {
		ts.mu.Lock()
		ts.tries++
		ts.mu.Unlock()

		switch {
		case username != "ALICE":
			return AuthUnknownUser
		case password != "secret":
			return AuthWrongPassword
		}

		return AuthOK
	}
	cfg.FailureDelay = orDefault(cfg.FailureDelay, time.Millisecond)
	cfg.Login = func(l *Line) error {
		if refuse != "" {
			return errors.New(refuse)
		}

		ts.mu.Lock()
		ts.lines = append(ts.lines, l)
		ts.mu.Unlock()

		l.SetKeys(func(p []byte) {
			if bytes.IndexByte(p, 'q') >= 0 {
				_, _ = l.Write([]byte("bye\r\n"))
				l.HangUp()

				return
			}

			_, _ = l.Write(p)
		}, func() {
			ts.mu.Lock()
			ts.hungUp++
			ts.mu.Unlock()
		})

		return nil
	}

	srv, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	ts.srv = srv
	ts.address = serve(t, srv)

	return ts
}

// newKey makes an Ed25519 host key.
func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey, error) {
	t.Helper()

	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return pub, key, nil
}

// serve runs srv on the loopback, at a port the system chooses, until the
// test's end, and returns its address.
func serve(t *testing.T, srv *Server) string {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})

	go func() {
		defer close(done)

		if err := srv.Serve(l); err != nil {
			t.Errorf("Serve: %v", err)
		}
	}()

	t.Cleanup(func() {
		_ = srv.Close()
		<-done
	})

	return l.Addr().String()
}

func (ts *testServer) addr() string { return ts.address }

// dial connects and authenticates as user with password.
func (ts *testServer) dial(user, password string) (*ssh.Client, error) {
	return ssh.Dial("tcp", ts.addr(), &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
		Timeout:         5 * time.Second,
	})
}

// waitFor waits up to 5 seconds for cond.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// readUntil reads r until what it has read contains want.
func readUntil(t *testing.T, r io.Reader, want string) string {
	t.Helper()

	var got []byte

	buf := make([]byte, 256)
	deadline := time.Now().Add(5 * time.Second)

	for !strings.Contains(string(got), want) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out reading %q; read %q", want, got)
		}

		n, err := r.Read(buf)
		got = append(got, buf[:n]...)

		if err != nil {
			break
		}
	}

	if !strings.Contains(string(got), want) {
		t.Fatalf("read %q, want %q in it", got, want)
	}

	return string(got)
}

func TestLoginWithPTY(t *testing.T) {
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

	if err := sess.RequestPty("xterm-256color", 30, 100, ssh.TerminalModes{}); err != nil {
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

	l := ts.lines[0]

	if l.Username() != "ALICE" || l.Address() != "127.0.0.1" || l.Type() != "xterm-256color" || !l.Echo() {
		t.Errorf("line: %q %q %q echo %v", l.Username(), l.Address(), l.Type(), l.Echo())
	}

	if c, r := l.Size(); c != 100 || r != 30 {
		t.Errorf("size %dx%d, want 100x30", c, r)
	}

	if err := sess.WindowChange(40, 132); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the window change", func() bool { c, r := l.Size(); return c == 132 && r == 40 })

	_, _ = in.Write([]byte("hello\r"))
	readUntil(t, out, "hello\r")

	_, _ = in.Write([]byte("q"))
	readUntil(t, out, "bye\r\n")

	if err := sess.Wait(); err != nil {
		t.Errorf("the session's end: %v, want exit status 0", err)
	}

	if !l.HungUp() {
		t.Error("the line hasn't hung up")
	}
}

func TestWrongPassword(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	if _, err := ts.dial("alice", "wrong"); err == nil {
		t.Fatal("logged in with a wrong password")
	}

	if _, err := ts.dial("bob", "secret"); err == nil {
		t.Fatal("logged in as an unknown user")
	}
}

func TestRefusedLogin(t *testing.T) {
	t.Parallel()

	const refusal = "%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later"

	ts := startServer(t, Config{}, refusal)

	client, err := ts.dial("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}

	out, _ := sess.StdoutPipe()

	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}

	readUntil(t, out, refusal+"\r\n")

	var exit *ssh.ExitError
	if err := sess.Wait(); !errors.As(err, &exit) || exit.ExitStatus() != 1 {
		t.Errorf("the session's end: %v, want exit status 1", err)
	}
}

func TestNoPTY(t *testing.T) {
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

	in, _ := sess.StdinPipe()
	out, _ := sess.StdoutPipe()

	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}

	// A script's LF, and CR LF, are each one CR; the end of its input is
	// not a hang-up.
	_, _ = in.Write([]byte("one\ntwo\r\nthree\n"))
	_ = in.Close()

	readUntil(t, out, "one\rtwo\rthree\r")

	l := ts.lines[0]
	if l.Echo() || l.Type() != "" {
		t.Errorf("no pty: echo %v, type %q", l.Echo(), l.Type())
	}

	if c, r := l.Size(); c != 0 || r != 0 {
		t.Errorf("no pty: size %dx%d", c, r)
	}

	time.Sleep(50 * time.Millisecond)

	if l.HungUp() {
		t.Error("the end of a script's input hung the line up")
	}
}

func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	client, err := ts.dial("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	// A command, a subsystem, an environment variable.
	for name, try := range map[string]func(*ssh.Session) error{
		"exec":      func(s *ssh.Session) error { return s.Start("ls") },
		"subsystem": func(s *ssh.Session) error { return s.RequestSubsystem("sftp") },
		"env":       func(s *ssh.Session) error { return s.Setenv("LANG", "C") },
	} {
		sess, err := client.NewSession()
		if err != nil {
			t.Fatal(err)
		}

		if err := try(sess); err == nil {
			t.Errorf("%s was accepted", name)
		}

		_ = sess.Close()
	}

	// Port forwarding: a global request and a channel.
	if ok, _, err := client.SendRequest("tcpip-forward", true, ssh.Marshal(&struct {
		Addr string
		Port uint32
	}{"127.0.0.1", 0})); ok || err != nil {
		t.Errorf("tcpip-forward: ok %v, err %v", ok, err)
	}

	if _, err := client.Dial("tcp", "127.0.0.1:22"); err == nil {
		t.Error("direct-tcpip was accepted")
	}

	// A second session, once the first is logged in.
	first, err := client.NewSession()
	if err != nil {
		t.Fatal(err)
	}

	if err := first.Shell(); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the login", func() bool {
		ts.mu.Lock()
		defer ts.mu.Unlock()

		return len(ts.lines) == 1
	})

	if _, err := client.NewSession(); err == nil {
		t.Error("a second session was accepted")
	}
}

// TestServeAfterClose: a Serve that begins after Close returns nil, as
// one that Close ended does, and closes the listener it was given, which
// Close never saw. A server closed before the goroutine calling Serve
// had run used to return an error and leave the listener open.
func TestServeAfterClose(t *testing.T) {
	t.Parallel()

	_, key, _ := newKey(t)

	srv, err := New(Config{
		HostKey:      key,
		Authenticate: func(string, string) AuthResult { return AuthOK },
		Login:        func(*Line) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	_ = srv.Close()

	if err := srv.Serve(l); err != nil {
		t.Errorf("Serve after Close: %v", err)
	}

	// The listener is asked, not its address: a connection to a listener
	// just closed can still be made, and then reset, while this process
	// is starting another (this package's tests in processes of their
	// own). A forked child holds a copy of every socket until it
	// becomes its program, and the host keeps listening until then.
	if tcp, ok := l.(*net.TCPListener); ok {
		_ = tcp.SetDeadline(time.Now().Add(2 * time.Second))
	}

	if conn, err := l.Accept(); !errors.Is(err, net.ErrClosed) {
		if conn != nil {
			_ = conn.Close()
		}

		t.Errorf("the listener is still open after a Serve that came after Close: its Accept gave %v", err)
	}
}

func TestLoginGrace(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{LoginGrace: 100 * time.Millisecond}, "")

	conn, err := net.Dial("tcp", ts.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// The server's identification comes first; then nothing is sent, and
	// the server closes the connection when its time is up.
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	if _, err := io.ReadAll(conn); err != nil {
		t.Fatalf("the connection wasn't closed by the server: %v", err)
	}
}

func TestPendingLimits(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{MaxPendingPerAddress: 1}, "")

	// The first connection is pending, and stays so: it sends nothing.
	first, err := net.Dial("tcp", ts.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()

	readUntil(t, first, "SSH-2.0-govax")

	// A second from the same address is closed at once, before the
	// server says anything.
	second, err := net.Dial("tcp", ts.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()

	_ = second.SetReadDeadline(time.Now().Add(5 * time.Second))

	if got, err := io.ReadAll(second); err != nil || len(got) != 0 {
		t.Errorf("the second connection read %q, %v; want it closed at once", got, err)
	}

	// Once the first goes, another is let in.
	first.Close()

	waitFor(t, "the first connection's release", func() bool {
		ts.srv.mu.Lock()
		defer ts.srv.mu.Unlock()

		return len(ts.srv.pending) == 0
	})

	client, err := ts.dial("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}

	client.Close()
}

func TestClientGoes(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	client, err := ts.dial("alice", "secret")
	if err != nil {
		t.Fatal(err)
	}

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

	client.Close()

	waitFor(t, "the hang-up", func() bool {
		ts.mu.Lock()
		defer ts.mu.Unlock()

		return ts.hungUp == 1 && ts.lines[0].HungUp()
	})
}

func TestCloseLeavesSessions(t *testing.T) {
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

	in, _ := sess.StdinPipe()
	out, _ := sess.StdoutPipe()

	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}

	pending, err := net.Dial("tcp", ts.addr())
	if err != nil {
		t.Fatal(err)
	}
	defer pending.Close()

	readUntil(t, pending, "SSH-2.0-govax")

	if err := ts.srv.Close(); err != nil {
		t.Fatal(err)
	}

	// The pending connection is closed, new ones are refused, and the
	// session logged in goes on.
	_ = pending.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadAll(pending); err != nil {
		t.Errorf("the pending connection: %v", err)
	}

	if _, err := ts.dial("alice", "secret"); err == nil {
		t.Error("a connection after Close was accepted")
	}

	_, _ = in.Write([]byte("still here"))
	readUntil(t, out, "still here")

	_, _ = in.Write([]byte("q"))
	_ = sess.Wait()

	ts.srv.Wait()
}

func TestNewChecksConfig(t *testing.T) {
	t.Parallel()

	_, key, _ := ed25519.GenerateKey(rand.Reader)
	ok := func(string, string) AuthResult { return AuthOK }
	login := func(*Line) error { return nil }

	for name, cfg := range map[string]Config{
		"no key":          {Authenticate: ok, Login: login},
		"no Authenticate": {HostKey: key, Login: login},
		"no Login":        {HostKey: key, Authenticate: ok},
	} {
		if _, err := New(cfg); err == nil {
			t.Errorf("%s: New accepted it", name)
		}
	}
}

// freezer is a TCP proxy in front of a server, which can stop passing
// anything on while keeping both connections open: a network that has
// dropped a connection without telling either end.
type freezer struct {
	addr   string
	frozen atomic.Bool
}

func newFreezer(t *testing.T, target string) *freezer {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { l.Close() })

	f := &freezer{addr: l.Addr().String()}

	go func() {
		for {
			in, err := l.Accept()
			if err != nil {
				return
			}

			out, err := net.Dial("tcp", target)
			if err != nil {
				in.Close()

				return
			}

			t.Cleanup(func() { in.Close(); out.Close() })

			go f.pass(in, out)
			go f.pass(out, in)
		}
	}()

	return f
}

// pass copies from src to dst until the proxy freezes.
func (f *freezer) pass(src, dst net.Conn) {
	buf := make([]byte, 4096)

	for {
		n, err := src.Read(buf)
		if err != nil {
			return
		}

		if f.frozen.Load() {
			continue // swallowed
		}

		if _, err := dst.Write(buf[:n]); err != nil {
			return
		}
	}
}

func TestKeepAlive(t *testing.T) {
	t.Parallel()

	// The test makes the intervals' ends itself, and is told of each
	// answer. With a ticker's (200 ms, three of them to answer in) a
	// client that answered was hung up on a busy host, which had kept
	// its answer, or the proxy's goroutines, waiting that long
	// (2026-12-27; 50 ms intervals failed a Linux full run, 2026-12-19).
	// The server's real ticker is TestSSHIdleAndKeepAlive's.
	ticks := make(chan time.Time)

	var answers atomic.Int32

	ts := startServer(t, Config{
		KeepAliveMax:      3,
		keepAliveTicks:    ticks,
		keepAliveAnswered: func() { answers.Add(1) },
	}, "")
	f := newFreezer(t, ts.addr())

	client, err := ssh.Dial("tcp", f.addr, &ssh.ClientConfig{
		User: "alice", Auth: []ssh.AuthMethod{ssh.Password("secret")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
	})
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

	// tick ends an interval. The channel has no buffer, so a tick taken
	// is one the keep-alive is still there to take.
	tick := func(what string) {
		t.Helper()

		select {
		case ticks <- time.Now():
		case <-time.After(5 * time.Second):
			t.Fatalf("the keep-alive didn't take %s", what)
		}
	}

	hungUp := func() int {
		ts.mu.Lock()
		defer ts.mu.Unlock()

		return ts.hungUp
	}

	// A client that answers is kept, however many intervals pass: each
	// one's end asks again, the question before it answered.
	for i := 1; i <= 6; i++ {
		tick("an interval's end")
		waitFor(t, "the client's answer", func() bool { return int(answers.Load()) == i })
	}

	if hungUp() != 0 {
		t.Fatal("a client that answers was hung up")
	}

	// One that has gone silent is hung up at the third interval's end
	// after the question, and not before: the keep-alive takes the third.
	f.frozen.Store(true)

	tick("the interval that asks")
	tick("the first interval unanswered")
	tick("the second interval unanswered")

	if hungUp() != 0 {
		t.Fatal("a silent client was hung up before the third interval")
	}

	tick("the third interval unanswered")

	waitFor(t, "the hang-up", func() bool { return hungUp() == 1 })

	if n := answers.Load(); n != 6 {
		t.Errorf("%d answers, want 6: a frozen client answered", n)
	}
}

// TestNoInsecureAlgorithms: a client that offers only an algorithm the
// package calls insecure is refused at the key exchange (the security
// review).
func TestNoInsecureAlgorithms(t *testing.T) {
	t.Parallel()

	ts := startServer(t, Config{}, "")

	insecure := ssh.InsecureAlgorithms()

	for _, c := range []ssh.Config{
		{KeyExchanges: insecure.KeyExchanges},
		{MACs: insecure.MACs, Ciphers: []string{ssh.CipherAES128CTR}},
		{Ciphers: insecure.Ciphers},
	} {
		_, err := ssh.Dial("tcp", ts.addr(), &ssh.ClientConfig{
			Config: c,
			User:   "alice", Auth: []ssh.AuthMethod{ssh.Password("secret")},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
			Timeout:         5 * time.Second,
		})
		if err == nil || !strings.Contains(err.Error(), "no common algorithm") {
			t.Errorf("%+v: %v", c, err)
		}
	}
}
